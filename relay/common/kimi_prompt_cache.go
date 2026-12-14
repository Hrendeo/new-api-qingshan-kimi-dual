package common

import (
	"bytes"
	"fmt"
	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"os"
	"strconv"
	"strings"
)

// Native proxies may only honor TTL on explicit content breakpoints. On the
// final cacheable message block, an explicit breakpoint covers the same prefix
// as Messages' top-level automatic breakpoint.
func (info *RelayInfo) MaterializeKimiMessagesCacheControl(body []byte) ([]byte, error) {
	if !info.IsKimiStructuredRequestChannel() || info.GetFinalRequestRelayFormat() != types.RelayFormatClaude {
		return body, nil
	}
	root := ojson.ParseBytes(body)
	control := root.Get("cache_control")
	// The sidecar reads a single request-level lifetime. Preserve all explicit
	// breakpoints and mirror the TTL only when every declaration agrees.
	if info.IsKimiSidecarChannel() {
		if !control.Exists() {
			if ttl := kimiMessagesCacheTTL(body); ttl != "" {
				return ojson.SetRawBytes(body, "cache_control", []byte(`{"type":"ephemeral","ttl":"`+ttl+`"}`))
			}
		}
		return body, nil
	}
	if control.Exists() && control.Get("type").String() != "ephemeral" {
		return body, nil
	}
	messages := root.Get("messages").Array()
	if len(messages) == 0 {
		return body, nil
	}
	blocks := messages[len(messages)-1].Get("content").Array()
	if len(blocks) == 0 {
		return body, nil
	}
	last := blocks[len(blocks)-1]
	switch last.Get("type").String() {
	case "text", "image", "document", "tool_result", "tool_use":
	default:
		return body, nil
	}
	explicit := last.Get("cache_control")
	if !control.Exists() {
		// The native root control and a sole terminal breakpoint cover the
		// same prefix. Some backends read only the root control.
		ttl := explicit.Get("ttl")
		if explicit.Get("type").String() == "ephemeral" && (!ttl.Exists() || ttl.String() == "5m" || ttl.String() == "1h") && kimiMessagesBlockControlCount(root) == 1 {
			return ojson.SetRawBytes(body, "cache_control", []byte(explicit.Raw))
		}
		return body, nil
	}
	if explicit.Exists() {
		return body, nil
	}
	path := fmt.Sprintf("messages.%d.content.%d.cache_control", len(messages)-1, len(blocks)-1)
	updated, err := ojson.SetRawBytes(body, path, []byte(control.Raw))
	if err != nil {
		return nil, err
	}
	if kimiMessagesBlockControlCount(root) == 0 {
		return updated, nil
	}
	return ojson.DeleteBytes(updated, "cache_control")
}

func kimiMessagesBlockControlCount(root ojson.Result) int {
	count := 0
	countBlocks := func(blocks ojson.Result) {
		if blocks.IsArray() {
			blocks.ForEach(func(_, block ojson.Result) bool {
				if block.Get("cache_control").Exists() {
					count++
				}
				return true
			})
		}
	}
	countBlocks(root.Get("tools"))
	countBlocks(root.Get("system"))
	root.Get("messages").ForEach(func(_, message ojson.Result) bool {
		countBlocks(message.Get("content"))
		return true
	})
	return count
}

func (info *RelayInfo) IsKimiPromptCacheChannel() bool {
	if info == nil || info.ChannelMeta == nil || (info.UpstreamModelName != "kimi-k3" && info.UpstreamModelName != "kimi-k3.1-pro") {
		return false
	}
	switch info.ChannelType {
	case constant.ChannelTypeOpenAI:
		return true
	case constant.ChannelTypeSub2API, constant.ChannelTypeNewAPI, constant.ChannelTypeMoonshot:
		if info.RelayFormat != types.RelayFormatOpenAI && info.RelayFormat != types.RelayFormatClaude && info.RelayFormat != types.RelayFormatOpenAIResponses {
			return false
		}
		format := info.GetFinalRequestRelayFormat()
		return (info.RelayMode == relayconstant.RelayModeChatCompletions && (format == types.RelayFormatOpenAI || format == types.RelayFormatClaude)) ||
			(info.RelayMode == relayconstant.RelayModeResponses && (format == types.RelayFormatOpenAIResponses ||
				(format == types.RelayFormatOpenAI && info.IsKimiSidecarChannel())))
	default:
		return false
	}
}

func (info *RelayInfo) IsKimiMessagesTTLOnlyChannel() bool {
	if info == nil || info.ChannelMeta == nil || info.ChannelType != constant.ChannelTypeNewAPI ||
		(info.UpstreamModelName != "kimi-k3" && info.UpstreamModelName != "kimi-k3.1-pro") || info.ChannelId <= 0 {
		return false
	}
	want := strconv.Itoa(info.ChannelId)
	for id := range strings.SplitSeq(os.Getenv("KIMI_MESSAGES_TTL_ONLY_CHANNELS"), ",") {
		if strings.TrimSpace(id) == want {
			return true
		}
	}
	return false
}

// The configured Microsoft proxy accepts cache_control.ttl but rejects the
// Kimi-specific type field. Keep the public request format unchanged.
func (info *RelayInfo) NormalizeKimiMessagesTTLOnly(body []byte) ([]byte, error) {
	if !info.IsKimiMessagesTTLOnlyChannel() {
		return body, nil
	}
	return NormalizeKimiMessagesCacheControlTypes(body)
}

// NormalizeKimiMessagesCacheControlTypes adapts protocol cache controls for
// upstreams that accept TTL-only policies. Tool schemas remain untouched.
func NormalizeKimiMessagesCacheControlTypes(body []byte) ([]byte, error) {
	root := ojson.ParseBytes(body)
	var err error
	removeType := func(path string, control ojson.Result) {
		if err != nil || !control.IsObject() || control.Get("type").String() != "ephemeral" {
			return
		}
		lifetime := control.Get("ttl")
		if lifetime.Exists() && lifetime.String() != "5m" && lifetime.String() != "1h" {
			return
		}
		if !lifetime.Exists() {
			body, err = ojson.SetBytes(body, path+".ttl", "5m")
			if err != nil {
				return
			}
		}
		errValue, setErr := ojson.DeleteBytes(body, path+".type")
		if setErr != nil {
			err = setErr
			return
		}
		body = errValue
	}
	removeType("cache_control", root.Get("cache_control"))
	for index, block := range root.Get("system").Array() {
		removeType(fmt.Sprintf("system.%d.cache_control", index), block.Get("cache_control"))
	}
	for index, block := range root.Get("tools").Array() {
		removeType(fmt.Sprintf("tools.%d.cache_control", index), block.Get("cache_control"))
	}
	root.Get("messages").ForEach(func(index, message ojson.Result) bool {
		message.Get("content").ForEach(func(partIndex, part ojson.Result) bool {
			removeType(fmt.Sprintf("messages.%d.content.%d.cache_control", index.Int(), partIndex.Int()), part.Get("cache_control"))
			return err == nil
		})
		return err == nil
	})
	return body, err
}

// Called on the final outbound JSON, after the channel's parameter overrides.
func (info *RelayInfo) ReadKimiPromptCacheBody(body []byte) {
	if info != nil && info.KimiNativeTopPZero {
		info.KimiEffectiveTopP = nil
		if topP := ojson.GetBytes(body, "top_p"); topP.Type == ojson.Number {
			value := topP.Float()
			info.KimiEffectiveTopP = &value
		}
	}
	if info != nil && info.ChannelMeta != nil && info.RelayFormat == types.RelayFormatClaude &&
		info.GetFinalRequestRelayFormat() == types.RelayFormatClaude &&
		(info.ChannelType == constant.ChannelTypeSub2API || info.ChannelType == constant.ChannelTypeNewAPI) &&
		(info.UpstreamModelName == "kimi-k3" || info.UpstreamModelName == "kimi-k3.1-pro") {
		info.KimiMessagesCacheTTL = kimiMessagesCacheTTL(body)
		info.kimiHasCacheControl = bytes.Contains(body, []byte(`"cache_control"`))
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
		case "low", "medium", "high", "max":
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
		if !control.IsObject() || (!control.Get("type").Exists() && !lifetime.Exists()) ||
			(control.Get("type").Exists() && control.Get("type").String() != "ephemeral") ||
			(value != "5m" && value != "1h") || (ttl != "" && ttl != value) {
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
