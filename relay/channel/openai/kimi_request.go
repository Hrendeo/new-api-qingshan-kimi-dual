package openai

import (
	"encoding/json"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	kitreasoning "github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
)

// NormalizeKimiRequest applies the same Kimi controls across native and proxy channels.
func NormalizeKimiRequest(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) error {
	if !info.IsKimiPromptCacheChannel() {
		return nil
	}
	return kitreasoning.AsClientError(normalizeKimiThinking(info, request))
}

func normalizeKimiThinking(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) error {
	thinking := make(map[string]json.RawMessage)
	if len(request.THINKING) > 0 {
		if err := common.Unmarshal(request.THINKING, &thinking); err != nil || thinking == nil {
			return fmt.Errorf("thinking must be an object")
		}
	}
	typeValue := "enabled"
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
		effort := request.ReasoningEffort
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
