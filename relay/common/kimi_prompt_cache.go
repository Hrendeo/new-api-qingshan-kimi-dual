package common

import (
	"bytes"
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
	if info != nil && info.ChannelMeta != nil && info.RelayFormat == types.RelayFormatClaude &&
		info.GetFinalRequestRelayFormat() == types.RelayFormatClaude &&
		(info.ChannelType == constant.ChannelTypeSub2API || info.ChannelType == constant.ChannelTypeNewAPI) &&
		(info.UpstreamModelName == "kimi-k3" || info.UpstreamModelName == "kimi-k3.1-pro") {
		info.KimiMessagesCacheTTL = kimiMessagesCacheTTL(body)
	}
	if !info.IsKimiPromptCacheChannel() {
		return
	}
	if info.RelayFormat == types.RelayFormatOpenAI && info.GetFinalRequestRelayFormat() == types.RelayFormatOpenAI {
		// The caller sends these serialized bytes after plugins and parameter overrides.
		thinking := ojson.GetBytes(body, "thinking")
		effort := thinking.Get("effort").String()
		if !thinking.Exists() && info.IsKimiStructuredRequestChannel() {
			effort = ojson.GetBytes(body, "reasoning_effort").String()
		}
		switch effort {
		case "low", "high", "max":
			info.KimiOutboundEffort = effort
		default:
			info.KimiOutboundEffort = ""
		}
	}
	info.ReadKimiPromptCacheOptions([]byte(ojson.GetBytes(body, "prompt_cache_options").Raw))
}

// Native Messages can express multiple cache breakpoints. An aggregate write
// can only be attributed to a requested TTL when all breakpoints agree.
func kimiMessagesCacheTTL(body []byte) string {
	if !bytes.Contains(body, []byte(`"cache_control"`)) {
		return ""
	}
	var ttl string
	valid := true
	visit := func(block ojson.Result) bool {
		control := block.Get("cache_control")
		if !control.Exists() {
			return true
		}
		lifetime := control.Get("ttl")
		value := "5m"
		if lifetime.Exists() {
			value = lifetime.String()
		}
		if control.Get("type").String() != "ephemeral" || (value != "5m" && value != "1h") || (ttl != "" && ttl != value) {
			valid = false
			return false
		}
		ttl = value
		return true
	}
	root := ojson.ParseBytes(body)
	visit(root)
	blocks := func(parts ojson.Result) {
		if valid && parts.IsArray() {
			parts.ForEach(func(_, part ojson.Result) bool { return visit(part) })
		}
	}
	blocks(root.Get("system"))
	blocks(root.Get("tools"))
	root.Get("messages").ForEach(func(_, msg ojson.Result) bool {
		blocks(msg.Get("content"))
		return valid
	})
	if valid {
		return ttl
	}
	return ""
}

func (info *RelayInfo) ReadKimiPromptCacheOptions(options []byte) {
	info.KimiCacheOptionsOmitted = len(options) == 0 && (info.RelayFormat == types.RelayFormatOpenAI || info.RelayFormat == types.RelayFormatOpenAIResponses)
	info.PromptCacheRequestedTTL = ""
	ttl := ojson.GetBytes(options, "ttl").String()
	if (ttl == "1h" || ttl == "5m") && ojson.GetBytes(options, "mode").String() == "implicit" {
		info.PromptCacheRequestedTTL = ttl
	}
}
