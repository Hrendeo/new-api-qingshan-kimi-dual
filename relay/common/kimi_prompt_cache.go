package common

import (
	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func (info *RelayInfo) IsKimiPromptCacheChannel() bool {
	if info == nil || info.ChannelMeta == nil || (info.UpstreamModelName != "kimi-k3" && info.UpstreamModelName != "kimi-k3.1-pro") {
		return false
	}
	switch info.ChannelType {
	case constant.ChannelTypeOpenAI:
		return true
	case constant.ChannelTypeSub2API, constant.ChannelTypeNewAPI, constant.ChannelTypeMoonshot:
		// Claude Messages is converted to an OpenAI Chat request for these channels.
		return (info.RelayFormat == types.RelayFormatOpenAI && info.RelayMode == relayconstant.RelayModeChatCompletions) ||
			(info.RelayFormat == types.RelayFormatClaude && info.RelayMode == relayconstant.RelayModeChatCompletions) ||
			(info.RelayFormat == types.RelayFormatOpenAIResponses && info.RelayMode == relayconstant.RelayModeResponses)
	default:
		return false
	}
}

// Called on the final outbound JSON, after the channel's parameter overrides.
func (info *RelayInfo) ReadKimiPromptCacheBody(body []byte) {
	if !info.IsKimiPromptCacheChannel() {
		return
	}
	info.ReadKimiPromptCacheOptions([]byte(ojson.GetBytes(body, "prompt_cache_options").Raw))
}

func (info *RelayInfo) ReadKimiPromptCacheOptions(options []byte) {
	info.KimiCacheOptionsOmitted = len(options) == 0 && (info.RelayFormat == types.RelayFormatOpenAI || info.RelayFormat == types.RelayFormatOpenAIResponses)
	info.PromptCacheRequestedTTL = ""
	ttl := ojson.GetBytes(options, "ttl").String()
	if (ttl == "1h" || ttl == "5m") && ojson.GetBytes(options, "mode").String() == "implicit" {
		info.PromptCacheRequestedTTL = ttl
	}
}
