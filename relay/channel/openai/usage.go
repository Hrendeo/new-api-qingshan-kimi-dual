package openai

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

// Some Chat backends return reasoning_tokens directly on usage. Normalize
// the measured value before either the wire response or accounting reads it.
func normalizeKimiReasoningCounters(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"reasoning_tokens"`)) {
		return body
	}
	promote := func(usage ojson.Result, path string) {
		alias := usage.Get("reasoning_tokens")
		if !alias.Exists() {
			return
		}
		count, err := strconv.ParseUint(alias.Raw, 10, 31)
		if err != nil {
			return
		}
		if details := usage.Get("completion_tokens_details"); details.Exists() &&
			(!details.IsObject() || details.Get("reasoning_tokens").Exists()) {
			return
		}
		if total := usage.Get("completion_tokens"); total.Exists() {
			n, err := strconv.ParseUint(total.Raw, 10, 31)
			if err != nil || count > n {
				return
			}
		}
		if normalized, err := ojson.SetRawBytes(body, path+".completion_tokens_details.reasoning_tokens", []byte(alias.Raw)); err == nil {
			body = normalized
		}
	}
	root := ojson.ParseBytes(body)
	promote(root.Get("usage"), "usage")
	root.Get("choices").ForEach(func(index, choice ojson.Result) bool {
		if usage := choice.Get("usage"); usage.IsObject() {
			promote(usage, "choices."+strconv.FormatInt(index.Int(), 10)+".usage")
		}
		return true
	})
	return body
}

const (
	kimiPromptUsageHeader  = "X-Msh-Usage-Prompt-Tokens"
	kimiCachedUsageHeader  = "X-Msh-Usage-Cached-Tokens"
	kimiCachedSourceHeader = "X-Msh-Usage-Cached-Tokens-Source"
	mshCacheWrite5m        = "Msh-Usage-Cache-Write-Tokens-5m"
	mshCacheWrite1h        = "Msh-Usage-Cache-Write-Tokens-1h"
)

// Only a single, non-negative upstream counter is safe to publish.
func validKimiUsageHeader(h http.Header, name string) bool {
	values := h.Values(name)
	if len(values) == 1 {
		if _, err := strconv.ParseUint(values[0], 10, 31); err == nil {
			return true
		}
	}
	h.Del(name)
	return false
}

// After SSE output starts, net/http's TrailerPrefix sends late measurements
// as trailers. Input counts come exclusively from the upstream payload.
func writeKimiStreamUsage(w gin.ResponseWriter, frame []byte) {
	set := func(name string, value int, known bool) {
		if !known {
			return
		}
		if w.Written() {
			if w.Header().Get(name) != "" {
				return
			}
			name = http.TrailerPrefix + name
		}
		w.Header().Set(name, strconv.Itoa(value))
	}
	prompt, hasPrompt := kimiCacheCounter(frame, []string{"usage.prompt_tokens", "usage.input_tokens"})
	cached, hasCached := kimiCacheReadTotal(frame)
	set(kimiPromptUsageHeader, prompt, hasPrompt)
	set(kimiCachedUsageHeader, cached, hasCached)
}

// Read upstream response headers only. A missing or malformed counter cannot
// establish a cache lifetime; zero is a valid upstream measurement.
func mshCacheWriteSplit(header http.Header) *dto.ClaudeCacheCreationUsage {
	split := dto.ClaudeCacheCreationUsage{Source: "upstream_headers"}
	found := false
	for _, name := range [...]string{mshCacheWrite5m, mshCacheWrite1h} {
		values := header.Values(name)
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 {
			return nil
		}
		n, err := strconv.ParseUint(values[0], 10, 31)
		if err != nil {
			return nil
		}
		found = true
		if name == mshCacheWrite1h {
			split.Ephemeral1hInputTokens = int(n)
			split.Has1h = true
		} else {
			split.Ephemeral5mInputTokens = int(n)
			split.Has5m = true
		}
	}
	if !found {
		return nil
	}
	return &split
}

// Preserve body counters when both sources report a split. Only attach
// headers when the split is consistent with the body's total cache writes.
func normalizeKimiCacheWriteSplit(usage *dto.Usage, header http.Header, rawBody []byte, info *relaycommon.RelayInfo) (*dto.ClaudeCacheCreationUsage, bool) {
	if usage == nil {
		return nil, false
	}
	// Responses SSE nests the provider response under response.
	if response := ojson.GetBytes(rawBody, "response"); response.Exists() {
		rawBody = []byte(response.Raw)
	}
	// Preserve aggregate aliases in the accounting DTO before protocol conversion.
	for _, path := range [...]string{"usage.cache_creation_input_tokens", "usage.cache_write_tokens", "usage.cached_creation_tokens"} {
		raw := ojson.GetBytes(rawBody, path)
		if n, err := strconv.ParseUint(raw.Raw, 10, 31); err == nil {
			usage.PromptTokensDetails.CacheCreationInputTokens = max(usage.PromptTokensDetails.CacheCreationInputTokens, int(n))
			if usage.InputTokensDetails == nil && ojson.GetBytes(rawBody, "usage.input_tokens").Exists() {
				usage.InputTokensDetails = &dto.InputTokenDetails{}
			}
			if usage.InputTokensDetails != nil {
				usage.InputTokensDetails.CacheCreationInputTokens = max(usage.InputTokensDetails.CacheCreationInputTokens, int(n))
			}
		}
	}
	total, measured := kimiCacheWriteTotal(rawBody)
	if total < 0 {
		return nil, false
	}
	// The local sidecar estimates stream headers before it knows the input
	// count. Responses can also inherit the upstream's *pre-sidecar* tier.
	// Only classify the actual write measurement from this cache layer.
	if info.IsKimiSidecarChannel() && (info.IsStream || info.RelayFormat == types.RelayFormatOpenAIResponses && measured) {
		header = nil
	}
	// The typed OpenAI fields collapse zero and absence. Keep the presence
	// of each native tier before converting either Chat or Responses usage.
	if usage.CacheCreation == nil {
		p := "usage.prompt_tokens_details."
		if ojson.GetBytes(rawBody, "usage.input_tokens").Exists() {
			p = "usage.input_tokens_details."
		}
		// Some bridges report ephemeral_* directly in the details object.
		// Preserve explicit zeroes, and never pick one of two conflicting aliases.
		five, hasFive := kimiCacheCounter(rawBody, []string{p + "cache_write_tokens_details.ttl_5m_tokens", p + "ephemeral_5m_input_tokens"})
		hour, hasHour := kimiCacheCounter(rawBody, []string{p + "cache_write_tokens_details.ttl_1h_tokens", p + "ephemeral_1h_input_tokens"})
		if five < 0 || hour < 0 {
			clearKimiCacheCreation(usage)
			return nil, false
		}
		sum := int64(five) + int64(hour)
		if (hasFive || hasHour) && five >= 0 && hour >= 0 && (!measured ||
			sum == int64(total) || sum < int64(total) && (!hasFive || !hasHour)) {
			usage.CacheCreation = &dto.ClaudeCacheCreationUsage{
				Ephemeral5mInputTokens: five, Ephemeral1hInputTokens: hour, Has5m: hasFive, Has1h: hasHour,
			}
		}
	}
	if measured && total == 0 {
		bodySplit, hasSplit := usage.ReportedCacheCreation()
		clearKimiCacheCreation(usage)
		// A measured zero total bounds both nonnegative write tiers to zero,
		// independently of whether the provider reported a read or a miss.
		if kimiBodyHasCacheCreationSplit(rawBody) || ojson.GetBytes(rawBody, "usage.billing_usage").Exists() {
			if !hasSplit || bodySplit.Ephemeral5mInputTokens != 0 || bodySplit.Ephemeral1hInputTokens != 0 {
				return nil, false
			}
		}
		if len(header.Values(mshCacheWrite5m))+len(header.Values(mshCacheWrite1h)) != 0 {
			h := mshCacheWriteSplit(header)
			if h == nil || h.Ephemeral5mInputTokens != 0 || h.Ephemeral1hInputTokens != 0 {
				return nil, false
			}
		}
		usage.CacheCreation = &dto.ClaudeCacheCreationUsage{Has5m: true, Has1h: true, Source: "upstream_zero_total", Derived: true}
		return usage.CacheCreation, true
	}
	if split, ok := usage.ReportedCacheCreation(); ok {
		usage.CacheCreation = &split
		return &split, true
	}
	if kimiBodyHasCacheCreationSplit(rawBody) {
		return nil, false
	}
	if len(header.Values(mshCacheWrite5m))+len(header.Values(mshCacheWrite1h)) > 0 {
		usage.CacheCreation = mshCacheWriteSplit(header)
		if split, ok := usage.ReportedCacheCreation(); ok {
			sum := int64(split.Ephemeral5mInputTokens) + int64(split.Ephemeral1hInputTokens)
			input, hasInput := kimiCacheCounter(rawBody, []string{"usage.prompt_tokens", "usage.input_tokens"})
			read, _ := kimiCacheReadTotal(rawBody)
			if read < 0 || hasInput && sum+int64(read) > int64(input) ||
				measured && split.Has5m && split.Has1h && sum != int64(total) {
				usage.CacheCreation = nil
				return nil, false
			}
			usage.CacheCreation = &split
			return &split, true
		}
		usage.CacheCreation = nil
		return nil, false
	}
	requestedTTL, source := info.PromptCacheRequestedTTL, "requested_ttl"
	// Kimi locks the TTL on the first write. A cache hit can retain an older TTL.
	hits, readMeasured := kimiCacheReadTotal(rawBody)
	if hits != 0 {
		// The routed sidecar allocates only newly written blocks to this
		// request's tier. Responses can omit that split while still reporting
		// the measured write aggregate. Never reclassify a previously read
		// block or infer writes from the remaining unprocessed input.
		if !info.IsKimiSidecarChannel() || !readMeasured || hits < 0 || !measured || total <= 0 ||
			(requestedTTL != "1h" && requestedTTL != "5m") {
			return nil, false
		}
		input, known := kimiCacheCounter(rawBody, []string{"usage.input_tokens", "usage.prompt_tokens"})
		if !known || hits > input || total > input-hits {
			return nil, false
		}
		source = "sidecar_incremental_write"
	}
	// OpenAI-compatible Kimi usage can omit cached_tokens while reporting
	// newly written tokens in the same details object. Classify those writes
	// by the provider default without adding an unreported read counter.
	detailedWrites := ojson.GetBytes(rawBody, "usage.prompt_tokens_details.cache_write_tokens").Exists() ||
		ojson.GetBytes(rawBody, "usage.input_tokens_details.cache_write_tokens").Exists()
	if info.KimiCacheOptionsOmitted && (readMeasured || detailedWrites) {
		requestedTTL, source = "5m", "provider_default"
	}
	if measured && total > 0 && (requestedTTL == "1h" || requestedTTL == "5m") {
		split := &dto.ClaudeCacheCreationUsage{Has5m: true, Has1h: true, Source: source, Derived: true}
		if requestedTTL == "1h" {
			split.Ephemeral1hInputTokens = total
		} else {
			split.Ephemeral5mInputTokens = total
		}
		usage.CacheCreation = split
		return split, true
	}
	return nil, false
}

// Publish the same split to raw passthrough output and the DTO used by protocol
// bridges. The cache_creation field retains the source of inferred TTLs.
func addKimiOpenAIWriteBreakdown(body []byte, path string, usage *dto.Usage, split *dto.ClaudeCacheCreationUsage) []byte {
	return addKimiWriteDetails(body, path, usage, split, false)
}

func addKimiWriteDetails(body []byte, path string, usage *dto.Usage, split *dto.ClaudeCacheCreationUsage, includeZero bool) []byte {
	details := &usage.PromptTokensDetails
	name := ".prompt_tokens_details"
	if ojson.GetBytes(body, path+".input_tokens").Exists() || usage.InputTokensDetails != nil {
		if usage.InputTokensDetails == nil {
			usage.InputTokensDetails = &dto.InputTokenDetails{}
		}
		details = usage.InputTokensDetails
		name = ".input_tokens_details"
	}
	includeZero = includeZero || name == ".input_tokens_details"
	if split.Ephemeral1hInputTokens == 0 && split.Ephemeral5mInputTokens == 0 &&
		(!includeZero || (!split.Has5m && !split.Has1h)) {
		return body
	}
	writePath := path + name + ".cache_write_tokens_details"
	original := body
	for _, sub := range [...]struct {
		field    string
		count    int
		reported bool
	}{
		{"ttl_5m_tokens", split.Ephemeral5mInputTokens, split.Has5m}, {"ttl_1h_tokens", split.Ephemeral1hInputTokens, split.Has1h},
	} {
		key := writePath + "." + sub.field
		if existing := ojson.GetBytes(body, key); existing.Exists() {
			n, err := strconv.ParseUint(existing.Raw, 10, 31)
			if err != nil || int(n) != sub.count {
				return original
			}
		} else if sub.count > 0 || includeZero && sub.reported {
			updated, err := ojson.SetBytes(body, key, sub.count)
			if err != nil {
				return original
			}
			body = updated
		}
	}
	if details.CacheWriteTokensDetails == nil {
		details.CacheWriteTokensDetails = &dto.CacheWriteTokenDetails{}
	}
	details.CacheWriteTokensDetails.TTL5mTokens = split.Ephemeral5mInputTokens
	details.CacheWriteTokensDetails.TTL1hTokens = split.Ephemeral1hInputTokens
	// Some backends report exactly the two native TTL counters without an
	// aggregate. Derive it only from complete raw counters for this response.
	rawUsage := ojson.GetBytes(original, path)
	snapshot := []byte(`{"usage":` + rawUsage.Raw + "}")
	if split.Has5m && split.Has1h && !split.Derived {
		total, hasTotal := kimiCacheWriteTotal(snapshot)
		tiers := rawUsage.Get(name[1:] + ".cache_write_tokens_details")
		fiveKey, hourKey := "ttl_5m_tokens", "ttl_1h_tokens"
		if !tiers.Exists() {
			tiers = rawUsage.Get("cache_creation")
			fiveKey, hourKey = "ephemeral_5m_input_tokens", "ephemeral_1h_input_tokens"
		}
		sum := split.Ephemeral5mInputTokens + split.Ephemeral1hInputTokens
		input, hasInput := kimiCacheCounter(snapshot, []string{"usage.input_tokens", "usage.prompt_tokens"})
		reads, _ := kimiCacheReadTotal(snapshot)
		completeSplit := len(tiers.Map()) == 2 &&
			tiers.Get(fiveKey).Raw == strconv.Itoa(split.Ephemeral5mInputTokens) &&
			tiers.Get(hourKey).Raw == strconv.Itoa(split.Ephemeral1hInputTokens)
		// Both official duration headers can be the sole write measurements.
		// Bound their sum by the input left after measured cache reads.
		completeHeaders := split.Source == "upstream_headers" && !tiers.Exists()
		if !hasTotal && total == 0 && hasInput && reads >= 0 && reads <= input &&
			sum <= input-reads && (completeHeaders || sum > 0 && completeSplit) {
			if updated, err := ojson.SetBytes(body, path+name+".cache_write_tokens", sum); err == nil {
				details.CacheWriteTokens = sum
				body = updated
			}
		}
	}
	return body
}

func kimiBodyHasCacheCreationSplit(body []byte) bool {
	for _, path := range [...]string{
		"usage.cache_creation",
		"usage.prompt_tokens_details.cache_creation",
		"usage.input_tokens_details.cache_creation",
		"usage.claude_cache_creation_5_m_tokens",
		"usage.claude_cache_creation_1_h_tokens",
		"usage.prompt_tokens_details.ephemeral_5m_input_tokens",
		"usage.prompt_tokens_details.ephemeral_1h_input_tokens",
		"usage.input_tokens_details.ephemeral_5m_input_tokens",
		"usage.input_tokens_details.ephemeral_1h_input_tokens",
		"usage.prompt_tokens_details.cache_write_tokens_details",
		"usage.input_tokens_details.cache_write_tokens_details",
	} {
		if ojson.GetBytes(body, path).Exists() {
			return true
		}
	}
	return false
}

// Apply the same cache measurements before forwarding or converting any
// supported protocol. path identifies the usage object on the wire.
func normalizeKimiResponseUsage(info *relaycommon.RelayInfo, header http.Header, usage *dto.Usage, body []byte, path string) []byte {
	if !info.IsKimiPromptCacheChannel() {
		return body
	}
	split, patch := normalizeKimiCacheWriteSplit(usage, header, body, info)
	if patch {
		if info.RelayFormat == types.RelayFormatOpenAI || info.RelayFormat == types.RelayFormatOpenAIResponses {
			body = addKimiWriteDetails(body, path, usage, split, info.IsKimiSidecarChannel())
		}
		if updated, err := ojson.SetBytes(body, path+".cache_creation", split); err == nil {
			return updated
		}
	}
	rawBody := body
	if response := ojson.GetBytes(body, "response"); response.Exists() {
		rawBody = []byte(response.Raw)
	}
	if hasExplicitZeroCacheWrites(rawBody) {
		for _, suffix := range [...]string{
			"prompt_cache_requested_ttl",
			"cache_creation",
			"claude_cache_creation_5_m_tokens",
			"claude_cache_creation_1_h_tokens",
			"input_tokens_details.cache_creation",
			"prompt_tokens_details.cache_creation",
			"input_tokens_details.ephemeral_5m_input_tokens",
			"input_tokens_details.ephemeral_1h_input_tokens",
			"prompt_tokens_details.ephemeral_5m_input_tokens",
			"prompt_tokens_details.ephemeral_1h_input_tokens",
			"input_tokens_details.cache_write_tokens_details.ttl_5m_tokens",
			"input_tokens_details.cache_write_tokens_details.ttl_1h_tokens",
			"prompt_tokens_details.cache_write_tokens_details.ttl_5m_tokens",
			"prompt_tokens_details.cache_write_tokens_details.ttl_1h_tokens",
		} {
			if ojson.GetBytes(body, path+"."+suffix).Exists() {
				if updated, err := ojson.DeleteBytes(body, path+"."+suffix); err == nil {
					body = updated
				}
			}
		}
		for _, suffix := range [...]string{
			"billing_usage.openai_usage.claude_cache_creation_5_m_tokens",
			"billing_usage.openai_usage.claude_cache_creation_1_h_tokens",
			"billing_usage.openai_usage.cache_creation",
			"billing_usage.openai_usage.prompt_tokens_details.cache_creation",
			"billing_usage.openai_usage.input_tokens_details.cache_creation",
		} {
			if ojson.GetBytes(body, path+"."+suffix).Exists() {
				if updated, err := ojson.DeleteBytes(body, path+"."+suffix); err == nil {
					body = updated
				}
			}
		}
	}
	return body
}

func kimiCacheWriteTotal(body []byte) (int, bool) {
	return kimiCacheCounter(body, []string{
		"usage.cache_creation_input_tokens", "usage.cache_write_tokens", "usage.cached_creation_tokens",
		"usage.prompt_tokens_details.cache_creation_input_tokens", "usage.prompt_tokens_details.cache_write_tokens", "usage.prompt_tokens_details.cached_creation_tokens",
		"usage.input_tokens_details.cache_creation_input_tokens", "usage.input_tokens_details.cache_write_tokens", "usage.input_tokens_details.cached_creation_tokens",
	})
}

func kimiCacheReadTotal(body []byte) (int, bool) {
	return kimiCacheCounter(body, []string{"usage.cached_tokens", "usage.prompt_tokens_details.cached_tokens",
		"usage.input_tokens_details.cached_tokens", "usage.prompt_cache_hit_tokens", "usage.cache_read_input_tokens"})
}

// A completed choice can account for the whole request only for n=1. Some
// providers put the cache counters there and only the totals in the summary.
// Keep the original JSON to distinguish an explicit zero from a missing field.
func kimiCandidateUsage(aggregate, candidate ojson.Result) []byte {
	if !candidate.IsObject() {
		return nil
	}
	frame := []byte(`{"usage":` + candidate.Raw + `}`)
	prompt, hasPrompt := kimiCacheCounter(frame, []string{"usage.prompt_tokens", "usage.input_tokens"})
	read, hasRead := kimiCacheReadTotal(frame)
	write, hasWrite := kimiCacheWriteTotal(frame)
	if !hasPrompt || !candidate.Get("prompt_tokens").Exists() || read < 0 || write < 0 || read > prompt || write > prompt-read {
		return nil
	}
	for _, usage := range []ojson.Result{candidate, aggregate} {
		if details := usage.Get("prompt_tokens_details"); details.Exists() && !details.IsObject() {
			return nil
		}
	}
	var split *dto.ClaudeCacheCreationUsage
	if kimiBodyHasCacheCreationSplit(frame) {
		var usage dto.Usage
		if common.Unmarshal([]byte(candidate.Raw), &usage) != nil {
			return nil
		}
		// Parse native zero tiers from the raw JSON before DTO conversion.
		var ok bool
		split, ok = normalizeKimiCacheWriteSplit(&usage, nil, frame, &relaycommon.RelayInfo{})
		if !ok || split == nil {
			return nil
		}
		sum := split.Ephemeral5mInputTokens + split.Ephemeral1hInputTokens
		if sum > prompt-read || hasWrite && sum != write {
			return nil
		}
		if split.Has5m && split.Has1h {
			write, hasWrite = sum, true
		}
	}
	if !aggregate.Exists() || aggregate.Raw == "null" {
		completion, present := kimiCacheCounter(frame, []string{"usage.completion_tokens"})
		total, measured := kimiCacheCounter(frame, []string{"usage.total_tokens"})
		if !present || total < 0 || measured && total-prompt != completion {
			return nil
		}
		var usage dto.Usage
		if common.Unmarshal([]byte(candidate.Raw), &usage) != nil {
			return nil
		}
		return []byte(ojson.GetBytes(kimiChatCacheAliases(frame), "usage").Raw)
	}
	body := []byte(`{"usage":` + aggregate.Raw + `}`)
	input, known := kimiCacheCounter(body, []string{"usage.prompt_tokens", "usage.input_tokens"})
	if !known || input != prompt || !aggregate.Get("prompt_tokens").Exists() {
		return nil
	}
	currentRead, readKnown := kimiCacheReadTotal(body)
	currentWrite, writeKnown := kimiCacheWriteTotal(body)
	if currentRead < 0 || currentWrite < 0 || hasRead && readKnown && currentRead != read || hasWrite && writeKnown && currentWrite != write {
		return nil
	}
	if max(currentRead, read) > input-max(currentWrite, write) {
		return nil
	}
	copyRead := hasRead && !readKnown
	hasSplit := kimiBodyHasCacheCreationSplit(body)
	copyWrite := hasWrite && !writeKnown && !hasSplit
	copySplit := split != nil && hasWrite && !hasSplit
	if !copyRead && !copyWrite && !copySplit {
		return nil
	}
	var err error
	if copyRead {
		body, err = ojson.SetBytes(body, "usage.prompt_tokens_details.cached_tokens", read)
		if err != nil {
			return nil
		}
	}
	if copyWrite {
		body, err = ojson.SetBytes(body, "usage.prompt_tokens_details.cache_write_tokens", write)
		if err != nil {
			return nil
		}
	}
	if copySplit {
		body, err = ojson.SetBytes(body, "usage.cache_creation", split)
		if err != nil {
			return nil
		}
	}
	return []byte(ojson.GetBytes(kimiChatCacheAliases(body), "usage").Raw)
}

// The client's Chat protocol defines an omitted cached_tokens as zero.
// Only a complete upstream usage object is eligible for this wire default.
func kimiCanDefaultCachedTokens(frame []byte) bool {
	if count, found := kimiCacheReadTotal(frame); found || count < 0 {
		return false
	}
	for _, path := range []string{"usage.input_tokens_details", "usage.prompt_tokens_details"} {
		if details := ojson.GetBytes(frame, path); details.Exists() && !details.IsObject() {
			return false
		}
	}
	// Unknown auxiliary billing or uncached counters need their own interpretation.
	for _, path := range []string{"usage.billing_usage", "usage.prompt_cache_miss_tokens", "usage.uncached_tokens"} {
		if ojson.GetBytes(frame, path).Exists() {
			return false
		}
	}
	prompt, present := kimiCacheCounter(frame, []string{"usage.prompt_tokens", "usage.input_tokens"})
	completion, hasCompletion := kimiCacheCounter(frame, []string{"usage.completion_tokens", "usage.output_tokens"})
	total, hasTotal := kimiCacheCounter(frame, []string{"usage.total_tokens"})
	return present && completion >= 0 && total >= 0 && (hasCompletion || hasTotal) &&
		(!hasTotal || total >= prompt) && (!hasTotal || !hasCompletion || total-prompt == completion)
}

func kimiCacheCounter(body []byte, paths []string) (int, bool) {
	total, has := 0, false
	for _, path := range paths {
		raw := ojson.GetBytes(body, path)
		if !raw.Exists() {
			continue
		}
		n, err := strconv.ParseUint(raw.Raw, 10, 31)
		if err != nil || has && int(n) != total {
			// Distinguish inconsistent aliases from an absent aggregate.
			return -1, false
		}
		total, has = int(n), true
	}
	return total, has
}

func clearKimiCacheCreation(usage *dto.Usage) {
	usage.CacheCreation = nil
	usage.ClaudeCacheCreation1hTokens, usage.ClaudeCacheCreation5mTokens = 0, 0
	detailsList := []*dto.InputTokenDetails{&usage.PromptTokensDetails, usage.InputTokensDetails}
	if usage.BillingUsage != nil && usage.BillingUsage.OpenAIUsage != nil {
		native := usage.BillingUsage.OpenAIUsage
		native.ClaudeCacheCreation1hTokens, native.ClaudeCacheCreation5mTokens = 0, 0
		native.CacheCreation = nil
		detailsList = append(detailsList, &native.PromptTokensDetails, native.InputTokensDetails)
	}
	for _, details := range detailsList {
		if details != nil {
			details.CacheCreation = nil
			details.Ephemeral1hInputTokens = 0
			if details.CacheWriteTokensDetails != nil {
				details.CacheWriteTokensDetails.TTL5mTokens = 0
				details.CacheWriteTokensDetails.TTL1hTokens = 0
			}
		}
	}
}

// A reported aggregate of zero determines both TTL counters without guessing
// the requested lifetime. Missing or conflicting measurements remain unknown.
func hasExplicitZeroCacheWrites(body []byte) bool {
	n, ok := kimiCacheWriteTotal(body)
	return ok && n == 0
}

func kimiCacheResponseHeaders(resp *http.Response, usage *dto.Usage, requestedTTL string, positiveWrite bool, body []byte) {
	if resp.Header == nil {
		resp.Header = make(http.Header)
	}
	// Only publish counters present in the provider's response, before any
	// local token-estimation fallback has been applied.
	if prompt, measured := kimiCacheCounter(body, []string{"usage.prompt_tokens", "usage.input_tokens"}); measured {
		resp.Header.Set("X-Msh-Usage-Prompt-Tokens", strconv.Itoa(prompt))
		if cached, reported := kimiCacheReadTotal(body); reported {
			resp.Header.Set("X-Msh-Usage-Cached-Tokens", strconv.Itoa(cached))
		}
	}
	resp.Header.Del("X-Prompt-Cache-Requested-TTL")
	resp.Header.Del(mshCacheWrite5m)
	resp.Header.Del(mshCacheWrite1h)
	if split, ok := usage.ReportedCacheCreation(); ok {
		if split.Has5m {
			resp.Header.Set(mshCacheWrite5m, strconv.Itoa(split.Ephemeral5mInputTokens))
		}
		if split.Has1h {
			resp.Header.Set(mshCacheWrite1h, strconv.Itoa(split.Ephemeral1hInputTokens))
		}
	}
	if requestedTTL != "" && positiveWrite {
		resp.Header.Set("X-Prompt-Cache-Requested-TTL", requestedTTL)
	}
}

// Chat clients use both nested and top-level cache counters. Publish aliases
// only when every reported counter agrees; absence is not a measured zero.
func kimiChatCacheAliases(body []byte) []byte {
	details := ojson.GetBytes(body, "usage.prompt_tokens_details")
	read, readKnown := kimiCacheReadTotal(body)
	written, writeKnown := kimiCacheWriteTotal(body)
	for _, counter := range []struct {
		value int
		known bool
		paths []string
	}{
		{read, readKnown, []string{"usage.cached_tokens", "usage.prompt_tokens_details.cached_tokens"}},
		{written, writeKnown, []string{"usage.prompt_tokens_details.cache_write_tokens"}},
	} {
		if !counter.known {
			continue
		}
		for _, path := range counter.paths {
			if ojson.GetBytes(body, path).Exists() || strings.Contains(path, ".prompt_tokens_details.") && details.Exists() && !details.IsObject() {
				continue
			}
			if updated, err := ojson.SetBytes(body, path, counter.value); err == nil {
				body = updated
			}
		}
	}
	return body
}

func applyUsagePostProcessing(info *relaycommon.RelayInfo, usage *dto.Usage, responseBody []byte) {
	if info == nil || usage == nil {
		return
	}
	if info.IsKimiPromptCacheChannel() {
		if cached, measured := kimiCacheReadTotal(responseBody); measured {
			usage.PromptTokensDetails.CachedTokens = cached
		}
	}

	switch info.ChannelType {
	case constant.ChannelTypeDeepSeek:
		if usage.PromptTokensDetails.CachedTokens == 0 && usage.PromptCacheHitTokens != 0 {
			usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
		}
	case constant.ChannelTypeZhipu_v4:
		// 智普的cached_tokens在标准位置: usage.prompt_tokens_details.cached_tokens
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if usage.InputTokensDetails != nil && usage.InputTokensDetails.CachedTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
			} else if cachedTokens, ok := extractCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if usage.PromptCacheHitTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
			}
		}
	case constant.ChannelTypeMoonshot:
		if info.IsKimiPromptCacheChannel() && info.RelayFormat == types.RelayFormatOpenAI {
			// Chat already validated candidate counts against the aggregate.
			return
		}
		// Moonshot的cached_tokens在非标准位置: choices[].usage.cached_tokens
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if usage.InputTokensDetails != nil && usage.InputTokensDetails.CachedTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
			} else if cachedTokens, ok := extractMoonshotCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if cachedTokens, ok := extractCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if usage.PromptCacheHitTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
			}
		}
	case constant.ChannelTypeOpenAI:
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if cachedTokens, ok := extractLlamaCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			}
		}
	}
}

func extractCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Usage struct {
			PromptTokensDetails struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			CachedTokens         *int `json:"cached_tokens"`
			PromptCacheHitTokens *int `json:"prompt_cache_hit_tokens"`
		} `json:"usage"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	if payload.Usage.PromptTokensDetails.CachedTokens != nil {
		return *payload.Usage.PromptTokensDetails.CachedTokens, true
	}
	if payload.Usage.CachedTokens != nil {
		return *payload.Usage.CachedTokens, true
	}
	if payload.Usage.PromptCacheHitTokens != nil {
		return *payload.Usage.PromptCacheHitTokens, true
	}
	return 0, false
}

// extractMoonshotCachedTokensFromBody 从Moonshot的非标准位置提取cached_tokens
// Moonshot的流式响应格式: {"choices":[{"usage":{"cached_tokens":111}}]}
func extractMoonshotCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Choices []struct {
			Usage struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"usage"`
		} `json:"choices"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	// 遍历choices查找cached_tokens
	for _, choice := range payload.Choices {
		if choice.Usage.CachedTokens != nil && *choice.Usage.CachedTokens > 0 {
			return *choice.Usage.CachedTokens, true
		}
	}

	return 0, false
}

// extractLlamaCachedTokensFromBody 从llama.cpp的非标准位置提取cache_n
func extractLlamaCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Timings struct {
			CachedTokens *int `json:"cache_n"`
		} `json:"timings"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	if payload.Timings.CachedTokens == nil {
		return 0, false
	}
	return *payload.Timings.CachedTokens, true
}
