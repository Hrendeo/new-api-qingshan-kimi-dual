package openai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	kitreasoning "github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// NormalizeKimiRequest applies the same Kimi controls across native and proxy channels.
func NormalizeKimiRequest(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) error {
	if !info.IsKimiPromptCacheChannel() {
		return nil
	}
	NormalizeKimiTopP(info, &request.TopP)
	request.ToolChoice = normalizeKimiChatToolChoice(request.ToolChoice)
	if request.N != nil && *request.N > 1 {
		return kitreasoning.AsClientError(fmt.Errorf("this Kimi upstream supports n=1 only; n>1 is not supported"))
	}
	if request.ResponseFormat != nil {
		switch request.ResponseFormat.Type {
		case "text", "json_object":
		case "json_schema":
			schema := ojson.ParseBytes(request.ResponseFormat.JsonSchema)
			if !schema.IsObject() {
				return kitreasoning.AsClientError(fmt.Errorf("response_format.json_schema must be an object"))
			}
			if name := schema.Get("name"); name.Type != ojson.String || strings.TrimSpace(name.String()) == "" {
				return kitreasoning.AsClientError(fmt.Errorf("response_format.json_schema.name must be a non-empty string"))
			}
			if !schema.Get("schema").IsObject() {
				return kitreasoning.AsClientError(fmt.Errorf("response_format.json_schema.schema must be an object"))
			}
			if strict := schema.Get("strict"); strict.Exists() && strict.Type != ojson.True && strict.Type != ojson.False {
				return kitreasoning.AsClientError(fmt.Errorf("response_format.json_schema.strict must be a boolean"))
			}
		default:
			return kitreasoning.AsClientError(fmt.Errorf("response_format.type must be text, json_object, or json_schema"))
		}
	}
	if err := validateKimiChatTools(request, info.RelayFormat == types.RelayFormatOpenAI, info.IsKimiSidecarChannel()); err != nil {
		return kitreasoning.AsClientError(err)
	}
	return kitreasoning.AsClientError(normalizeKimiThinking(info, request))
}

// Kimi fixes top_p at 0.95. Treat an explicit zero as the provider default so
// otherwise valid OpenAI-compatible requests do not fail upstream validation.
func NormalizeKimiTopP(info *relaycommon.RelayInfo, topP **float64) {
	if info == nil || topP == nil || *topP == nil || **topP != 0 {
		return
	}
	if info.IsKimiStructuredRequestChannel() {
		// The local sidecar ultimately serves Chat for all three protocols.
		// Its fixed sampler rejects zero before generation. Replace only this
		// request's pointer so the original Responses value remains available.
		if info.IsKimiSidecarChannel() {
			value := 0.95
			*topP = &value
			return
		}
		info.KimiNativeTopPZero = true
		return
	}
	isKimiRequest := info.IsKimiPromptCacheChannel()
	if !isKimiRequest && info.RelayFormat == types.RelayFormatClaude && info.IsKimiStructuredRequestChannel() {
		// Native Messages requests use a different relay mode from Chat
		// Completions, but the configured Kimi proxy still fixes top_p at 0.95.
		isKimiRequest = true
	}
	if !isKimiRequest {
		return
	}
	value := 0.95
	*topP = &value
}

func normalizeKimiChatToolChoice(choice any) any {
	selector, ok := choice.(map[string]any)
	if !ok || len(selector) != 1 {
		return choice
	}
	name, ok := selector["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return choice
	}
	return map[string]any{
		"type":     "function",
		"function": map[string]any{"name": name},
	}
}

func normalizeKimiResponsesRequest(info *relaycommon.RelayInfo, request *dto.OpenAIResponsesRequest) {
	if info == nil || request == nil || !info.IsKimiPromptCacheChannel() {
		return
	}
	NormalizeKimiTopP(info, &request.TopP)
	var selector map[string]any
	if err := common.Unmarshal(request.ToolChoice, &selector); err != nil || len(selector) != 1 {
		return
	}
	name, ok := selector["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return
	}
	request.ToolChoice, _ = common.Marshal(map[string]any{"type": "function", "name": name})
}

var kimiFunctionName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,255}$`)

func validateKimiChatTools(request *dto.GeneralOpenAIRequest, chat, sidecar bool) error {
	declared := make(map[string]struct{})
	if chat {
		for i, tool := range request.Tools {
			if tool.Type == "function" {
				if sidecar && kimiToolSchemaLoops(tool.Function) {
					return fmt.Errorf("tools[%d].function.parameters schema has non-terminating recursion", i)
				}
				declared[tool.Function.Name] = struct{}{}
			}
		}
	}
	for i, message := range request.Messages {
		if chat && sidecar && message.Role == "assistant" && len(message.ToolCalls) != 0 {
			for j, call := range ojson.ParseBytes(message.ToolCalls).Array() {
				if kind := call.Get("type").String(); kind != "" && kind != "function" {
					continue
				}
				if name := call.Get("function.name"); name.Type != ojson.String || strings.TrimSpace(name.String()) == "" {
					return fmt.Errorf("messages[%d].tool_calls[%d].function.name is required for a function call", i, j)
				}
			}
		}
		if message.Role == "tool" && message.ToolCallId == "" {
			return fmt.Errorf("messages[%d].tool_call_id is required for a tool message", i)
		}
		if len(message.Tools) == 0 {
			continue
		}
		var tools []dto.ToolCallRequest
		if err := common.Unmarshal(message.Tools, &tools); err != nil {
			return fmt.Errorf("messages[%d].tools must be an array of tool definitions", i)
		}
		if chat && tools != nil {
			if message.Role != "system" {
				return fmt.Errorf("messages[%d].tools is only supported on a system message", i)
			}
			if !emptyKimiToolMessageContent(message.Content) {
				return fmt.Errorf("messages[%d].content must be empty when declaring dynamic tools", i)
			}
		}
		for j, tool := range tools {
			name := tool.Function.Name
			if chat && (tool.Type != "function" || !kimiFunctionName.MatchString(name)) {
				return fmt.Errorf("messages[%d].tools[%d] must have type function and a valid function.name", i, j)
			}
			if chat && sidecar && kimiToolSchemaLoops(tool.Function) {
				return fmt.Errorf("messages[%d].tools[%d].function.parameters schema has non-terminating recursion", i, j)
			}
			if _, exists := declared[name]; name != "" && exists {
				return fmt.Errorf("messages[%d].tools contains duplicate dynamic tool name %q", i, name)
			}
			declared[name] = struct{}{}
		}
	}
	if choice, ok := request.ToolChoice.(string); chat && ok {
		switch choice {
		case "auto", "none":
		case "required":
			if len(declared) == 0 && len(request.Tools) == 0 {
				return fmt.Errorf("tool_choice required needs at least one tool")
			}
		default:
			return fmt.Errorf("tool_choice must be auto, none, required, or a tool selector object")
		}
	}
	return nil
}

func emptyKimiToolMessageContent(content any) bool {
	switch value := content.(type) {
	case nil:
		return true
	case string:
		return value == ""
	case []any:
		return len(value) == 0
	case []dto.MediaContent:
		return len(value) == 0
	default:
		return false
	}
}

func normalizeKimiThinking(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) error {
	// The native Chat endpoint renders an explicit reasoning_effort differently
	// from its thinking object, which changes the actual prompt token count.
	if len(request.THINKING) == 0 && info.RelayFormat == types.RelayFormatOpenAI &&
		info.RelayMode == relayconstant.RelayModeChatCompletions && info.IsKimiStructuredRequestChannel() {
		if request.ReasoningEffort == "medium" && info.ChannelId == 11 {
			request.ReasoningEffort = "high"
			info.SetReasoningEffort("high")
			info.KimiOutboundEffort = "high"
			info.KimiReasoningEffortFallbackFrom = "medium"
			info.KimiReasoningEffortFallbackTo = "high"
			return nil
		}
		switch request.ReasoningEffort {
		case "none", "low", "high", "max":
			info.SetReasoningEffort(request.ReasoningEffort)
			return nil
		}
	}
	thinking := make(map[string]json.RawMessage)
	if len(request.THINKING) > 0 {
		if err := common.Unmarshal(request.THINKING, &thinking); err != nil || thinking == nil {
			return fmt.Errorf("thinking must be an object")
		}
	}
	typeValue := "enabled"
	effort := request.ReasoningEffort
	if effort == "none" {
		if _, nativeEffort := thinking["effort"]; !nativeEffort {
			typeValue = "disabled"
		}
		effort = ""
	}
	if raw, exists := thinking["type"]; exists {
		if err := common.Unmarshal(raw, &typeValue); err != nil || (typeValue != "enabled" && typeValue != "disabled") {
			return fmt.Errorf("thinking.type must be enabled or disabled")
		}
	}
	thinking["type"], _ = common.Marshal(typeValue)
	if typeValue == "disabled" {
		delete(thinking, "keep")
		delete(thinking, "effort")
		request.ReasoningEffort = ""
		info.SetReasoningEffort("none")
	} else {
		keep := "all"
		if raw, exists := thinking["keep"]; exists {
			if err := common.Unmarshal(raw, &keep); err != nil || (keep != "all" && keep != "interleaved") {
				return fmt.Errorf("thinking.keep must be all or interleaved")
			}
		}
		if keep == "interleaved" {
			delete(thinking, "keep")
		} else {
			thinking["keep"] = json.RawMessage(`"all"`)
		}
		if raw, exists := thinking["effort"]; exists {
			if err := common.Unmarshal(raw, &effort); err != nil {
				return fmt.Errorf("thinking.effort must be low, high, or max")
			}
		}
		if effort == "" {
			effort = "max"
		}
		if effort != "low" && effort != "high" && effort != "max" {
			return fmt.Errorf("thinking.effort or reasoning_effort must be low, high, or max")
		}
		thinking["effort"], _ = common.Marshal(effort)
		request.ReasoningEffort = ""
		info.SetReasoningEffort(effort)
	}
	encoded, err := common.Marshal(thinking)
	if err != nil {
		return err
	}
	request.THINKING = encoded
	return nil
}
