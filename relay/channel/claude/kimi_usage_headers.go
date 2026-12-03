package claude

import (
	"net/http"
	"strconv"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func nativeKimiMessages(info *relaycommon.RelayInfo) bool {
	return info != nil && info.ChannelMeta != nil && info.RelayFormat == types.RelayFormatClaude &&
		(info.ChannelType == constant.ChannelTypeNewAPI || info.ChannelType == constant.ChannelTypeSub2API || info.ChannelType == constant.ChannelTypeMoonshot || info.ChannelType == constant.ChannelTypeOpenAI) &&
		(info.UpstreamModelName == "kimi-k3" || info.UpstreamModelName == "kimi-k3.1-pro")
}

// Messages reports uncached input, cache reads, and cache writes separately.
// Deltas may omit unchanged counters from message_start.
type kimiMessagesUsageHeaders struct {
	input, read, write, five, hour *int
}

// Both non-negative lifetime counters are zero when a native Messages
// response reports zero total writes. A delta may inherit that measurement
// from message_start; a missing counter on its own provides no measurement.
func kimiMessagesZeroWriteSplit(data, path string, previous *kimiMessagesUsageHeaders) string {
	u := ojson.Get(data, path)
	if !u.IsObject() {
		return data
	}
	total := u.Get("cache_creation_input_tokens")
	explicitZero := total.Raw == "0"
	if !explicitZero && (total.Exists() || previous == nil || previous.write == nil || *previous.write != 0) {
		return data
	}
	if u.Get("cache_creation").Exists() || u.Get("claude_cache_creation_5_m_tokens").Exists() || u.Get("claude_cache_creation_1_h_tokens").Exists() {
		return data
	}
	updated, err := ojson.SetRaw(data, path+".cache_creation", `{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}`)
	if err != nil {
		return data
	}
	return updated
}

func (h *kimiMessagesUsageHeaders) observe(usage ojson.Result) {
	update := func(path string, dest **int) {
		if value := usage.Get(path); value.Exists() {
			*dest = nil
			if n, err := strconv.Atoi(value.Raw); err == nil && n >= 0 {
				*dest = &n
			}
		}
	}
	update("input_tokens", &h.input)
	update("cache_read_input_tokens", &h.read)
	update("cache_creation_input_tokens", &h.write)
	update("cache_creation.ephemeral_5m_input_tokens", &h.five)
	update("cache_creation.ephemeral_1h_input_tokens", &h.hour)
}

func (h *kimiMessagesUsageHeaders) apply(header http.Header) {
	if h.read != nil {
		header.Set("X-Msh-Usage-Cached-Tokens", strconv.Itoa(*h.read))
	}
	if h.input != nil && h.read != nil && h.write != nil {
		header.Set("X-Msh-Usage-Prompt-Tokens", strconv.FormatUint(uint64(*h.input)+uint64(*h.read)+uint64(*h.write), 10))
	}
	if h.write == nil {
		return
	}
	five, hour := h.five, h.hour
	zero := 0
	if five == nil && (hour != nil && *hour == *h.write || *h.write == 0) {
		five = &zero
	}
	if hour == nil && (five != nil && *five == *h.write || *h.write == 0) {
		hour = &zero
	}
	if five != nil && hour != nil && *five <= *h.write && *hour == *h.write-*five {
		header.Set("Msh-Usage-Cache-Write-Tokens-5m", strconv.Itoa(*five))
		header.Set("Msh-Usage-Cache-Write-Tokens-1h", strconv.Itoa(*hour))
	}
}
