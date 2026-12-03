package openai

import (
	"encoding/json"
	"fmt"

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
	if request.N != nil && *request.N > 1 {
		return kitreasoning.AsClientError(fmt.Errorf("this Kimi upstream supports n=1 only; n>1 is not supported"))
	}
	if request.ResponseFormat != nil {
		switch request.ResponseFormat.Type {
		case "text", "json_object", "json_schema":
		default:
			return kitreasoning.AsClientError(fmt.Errorf("response_format.type must be text, json_object, or json_schema"))
		}
	}
	declared := make(map[string]struct{})
	for i, message := range request.Messages {
		if message.Role == "tool" && message.ToolCallId == "" {
			return kitreasoning.AsClientError(fmt.Errorf("messages[%d].tool_call_id is required for a tool message", i))
		}
		if len(message.Tools) == 0 {
			continue
		}
		var tools []dto.ToolCallRequest
		if err := common.Unmarshal(message.Tools, &tools); err != nil {
			return kitreasoning.AsClientError(fmt.Errorf("messages[%d].tools must be an array of tool definitions", i))
		}
		for _, tool := range tools {
			name := tool.Function.Name
			if _, exists := declared[name]; name != "" && exists {
				return kitreasoning.AsClientError(fmt.Errorf("messages[%d].tools contains duplicate dynamic tool name %q", i, name))
			}
			declared[name] = struct{}{}
		}
	}
	return kitreasoning.AsClientError(normalizeKimiThinking(info, request))
}

func normalizeKimiThinking(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) error {
	// The native Chat endpoint renders an explicit reasoning_effort differently
	// from its thinking object, which changes the actual prompt token count.
	if len(request.THINKING) == 0 && info.RelayFormat == types.RelayFormatOpenAI &&
		info.RelayMode == relayconstant.RelayModeChatCompletions && info.IsKimiStructuredRequestChannel() {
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
