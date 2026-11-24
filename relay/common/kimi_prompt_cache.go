package common

import (
	"bytes"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
)

func (info *RelayInfo) IsKimiPromptCacheChannel() bool {
	if info == nil || info.ChannelMeta == nil || info.ChannelType != constant.ChannelTypeOpenAI {
		return false
	}
	return info.UpstreamModelName == "kimi-k3" || info.UpstreamModelName == "kimi-k3.1-pro"
}

// Called on the final outbound JSON, after the channel's parameter overrides.
func (info *RelayInfo) ReadKimiPromptCacheBody(body []byte) {
	if !info.IsKimiPromptCacheChannel() || !bytes.Contains(body, []byte("prompt_cache_options")) {
		return
	}
	info.ReadKimiPromptCacheOptions([]byte(ojson.GetBytes(body, "prompt_cache_options").Raw))
}

func (info *RelayInfo) ReadKimiPromptCacheOptions(options []byte) {
	ttl := ojson.GetBytes(options, "ttl").String()
	if (ttl == "1h" || ttl == "5m") && ojson.GetBytes(options, "mode").String() == "implicit" {
		info.PromptCacheRequestedTTL = ttl
	}
}
