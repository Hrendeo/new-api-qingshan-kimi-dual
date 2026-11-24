package openai

import (
	"net/http"
	"strconv"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

const (
	mshCacheWrite5m = "Msh-Usage-Cache-Write-Tokens-5m"
	mshCacheWrite1h = "Msh-Usage-Cache-Write-Tokens-1h"
)

// Read upstream response headers only. A missing or malformed counter cannot
// establish a cache lifetime; zero is a valid upstream measurement.
func mshCacheWriteSplit(header http.Header) *dto.ClaudeCacheCreationUsage {
	var split dto.ClaudeCacheCreationUsage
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
func normalizeKimiCacheWriteSplit(usage *dto.Usage, headerSplit *dto.ClaudeCacheCreationUsage, rawBody []byte) (*dto.ClaudeCacheCreationUsage, bool) {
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
	if split, ok := usage.ReportedCacheCreation(); ok {
		if hasExplicitZeroCacheWrites(rawBody) && split.Ephemeral5mInputTokens == 0 && split.Ephemeral1hInputTokens == 0 && (!split.Has5m || !split.Has1h) {
			split.Has5m, split.Has1h = true, true
			split.Source, split.Derived = "upstream_aggregate_zero", true
		}
		usage.CacheCreation = &split
		return &split, true
	}
	if usage.CacheCreation != nil || usage.PromptTokensDetails.CacheCreation != nil || usage.InputTokensDetails != nil && usage.InputTokensDetails.CacheCreation != nil {
		return nil, false
	}
	if hasExplicitZeroCacheWrites(rawBody) && (headerSplit == nil ||
		headerSplit.Ephemeral5mInputTokens == 0 && headerSplit.Ephemeral1hInputTokens == 0) {
		headerSplit = &dto.ClaudeCacheCreationUsage{Source: "upstream_aggregate_zero", Derived: true}
	}
	if headerSplit == nil {
		return nil, false
	}
	usage.CacheCreation = headerSplit
	split, ok := usage.ReportedCacheCreation()
	if !ok {
		usage.CacheCreation = nil
		return nil, false
	}
	usage.CacheCreation = &split
	return &split, true
}

// Apply the same cache measurements before forwarding or converting any
// supported protocol. path identifies the usage object on the wire.
func normalizeKimiResponseUsage(info *relaycommon.RelayInfo, header http.Header, usage *dto.Usage, body []byte, path string) []byte {
	if !info.IsKimiPromptCacheChannel() {
		return body
	}
	split, patch := normalizeKimiCacheWriteSplit(usage, mshCacheWriteSplit(header), body)
	if patch {
		if updated, err := ojson.SetBytes(body, path+".cache_creation", split); err == nil {
			body = updated
		}
	}
	return body
}

// A reported aggregate of zero determines both TTL counters without guessing
// the requested lifetime. Missing or conflicting measurements remain unknown.
func hasExplicitZeroCacheWrites(body []byte) bool {
	found := false
	for _, path := range [...]string{
		"usage.cache_creation_input_tokens",
		"usage.cache_write_tokens",
		"usage.cached_creation_tokens",
		"usage.prompt_tokens_details.cache_creation_input_tokens",
		"usage.prompt_tokens_details.cache_write_tokens",
		"usage.prompt_tokens_details.cached_creation_tokens",
		"usage.input_tokens_details.cache_creation_input_tokens",
		"usage.input_tokens_details.cache_write_tokens",
		"usage.input_tokens_details.cached_creation_tokens",
	} {
		value := ojson.GetBytes(body, path)
		if !value.Exists() {
			continue
		}
		if value.Raw != "0" {
			return false
		}
		found = true
	}
	return found
}

// Some Chat clients read cache hits from usage.cached_tokens. Copy only a
// numeric value explicitly present in the upstream response.
func kimiChatCacheAliases(body []byte) []byte {
	cached := ojson.GetBytes(body, "usage.prompt_tokens_details.cached_tokens")
	_, cachedErr := strconv.ParseUint(cached.Raw, 10, 31)
	if cachedErr == nil && !ojson.GetBytes(body, "usage.cached_tokens").Exists() {
		if updated, err := ojson.SetRawBytes(body, "usage.cached_tokens", []byte(cached.Raw)); err == nil {
			body = updated
		}
	}
	written := ojson.GetBytes(body, "usage.cache_creation_input_tokens")
	_, writtenErr := strconv.ParseUint(written.Raw, 10, 31)
	if writtenErr == nil && !ojson.GetBytes(body, "usage.prompt_tokens_details.cache_write_tokens").Exists() {
		if updated, err := ojson.SetRawBytes(body, "usage.prompt_tokens_details.cache_write_tokens", []byte(written.Raw)); err == nil {
			body = updated
		}
	}
	return body
}

func applyUsagePostProcessing(info *relaycommon.RelayInfo, usage *dto.Usage, responseBody []byte) {
	if info == nil || usage == nil {
		return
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
