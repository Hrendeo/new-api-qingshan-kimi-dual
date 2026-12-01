package openai

import (
	"encoding/json"
	"maps"
	"math/big"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

type kimiToolCallIDs struct {
	next  big.Int
	calls map[[2]int]*kimiStreamToolCall
	order [][2]int
}

type kimiStreamToolCall struct {
	sequence string
	id       string
	name     string
	pending  map[string]json.RawMessage
	function map[string]json.RawMessage
}

func newKimiToolCallIDs(info *relaycommon.RelayInfo) *kimiToolCallIDs {
	ids := &kimiToolCallIDs{calls: make(map[[2]int]*kimiStreamToolCall)}
	request, ok := info.Request.(*dto.GeneralOpenAIRequest)
	if !ok || request == nil {
		return ids
	}
	for _, message := range request.Messages {
		ids.observeHistory(message.ToolCallId)
		for _, call := range message.ParseToolCalls() {
			ids.observeHistory(call.ID)
		}
	}
	return ids
}

func (ids *kimiToolCallIDs) observeHistory(id string) {
	i := strings.LastIndexByte(id, '_')
	if i <= 0 || i == len(id)-1 {
		return
	}
	for i, ch := range id[:i] {
		if ch != '_' && !(ch >= 'a' && ch <= 'z') && !(ch >= 'A' && ch <= 'Z') && !(i > 0 && ch >= '0' && ch <= '9') {
			return
		}
	}
	for _, ch := range id[i+1:] {
		if ch < '0' || ch > '9' {
			return
		}
	}
	var suffix big.Int
	if _, ok := suffix.SetString(id[i+1:], 10); ok && suffix.Cmp(&ids.next) >= 0 {
		ids.next.Add(&suffix, big.NewInt(1))
	}
}

func (ids *kimiToolCallIDs) reserve() string {
	sequence := ids.next.String()
	ids.next.Add(&ids.next, big.NewInt(1))
	return sequence
}

func (ids *kimiToolCallIDs) response(body []byte) ([]byte, error) {
	var frame map[string]json.RawMessage
	if err := common.Unmarshal(body, &frame); err != nil {
		return nil, err
	}
	var choices []map[string]json.RawMessage
	if err := common.Unmarshal(frame["choices"], &choices); err != nil {
		return body, nil
	}
	changed := false
	for _, choice := range choices {
		var message map[string]json.RawMessage
		if raw := choice["message"]; len(raw) == 0 || string(raw) == "null" {
			continue
		} else if err := common.Unmarshal(raw, &message); err != nil {
			return nil, err
		}
		var calls []map[string]json.RawMessage
		if raw := message["tool_calls"]; len(raw) == 0 || string(raw) == "null" {
			continue
		} else if err := common.Unmarshal(raw, &calls); err != nil {
			return nil, err
		}
		for _, call := range calls {
			var function struct {
				Name string `json:"name"`
			}
			if err := common.Unmarshal(call["function"], &function); err != nil {
				return nil, err
			}
			if function.Name == "" {
				continue
			}
			encoded, err := common.Marshal(function.Name + "_" + ids.reserve())
			if err != nil {
				return nil, err
			}
			call["id"] = encoded
			changed = true
		}
		encoded, err := common.Marshal(calls)
		if err != nil {
			return nil, err
		}
		message["tool_calls"] = encoded
		encoded, err = common.Marshal(message)
		if err != nil {
			return nil, err
		}
		choice["message"] = encoded
	}
	if !changed {
		return body, nil
	}
	encoded, err := common.Marshal(choices)
	if err != nil {
		return nil, err
	}
	frame["choices"] = encoded
	return common.Marshal(frame)
}

// Hold only tool-name fragments until arguments begin. Text and reasoning still
// flush normally, and indexes retain the upstream response-local numbering.
func (ids *kimiToolCallIDs) stream(choiceIndex int, delta map[string]json.RawMessage, final bool) error {
	var incoming []map[string]json.RawMessage
	if raw := delta["tool_calls"]; len(raw) > 0 && string(raw) != "null" {
		if err := common.Unmarshal(raw, &incoming); err != nil {
			return err
		}
	}
	var outgoing []map[string]json.RawMessage
	for _, call := range incoming {
		var index int
		if err := common.Unmarshal(call["index"], &index); err != nil {
			return err
		}
		key := [2]int{choiceIndex, index}
		state := ids.calls[key]
		if state == nil {
			state = &kimiStreamToolCall{sequence: ids.reserve(), pending: make(map[string]json.RawMessage), function: make(map[string]json.RawMessage)}
			ids.calls[key] = state
			ids.order = append(ids.order, key)
		}
		var function map[string]json.RawMessage
		if raw := call["function"]; len(raw) > 0 && string(raw) != "null" {
			if err := common.Unmarshal(raw, &function); err != nil {
				return err
			}
		}
		if state.pending == nil {
			delete(call, "id")
			delete(call, "type")
			// Function names describe the first delta; replaying one would make
			// clients concatenate a second copy to the already assembled name.
			delete(function, "name")
			if function != nil {
				encoded, err := common.Marshal(function)
				if err != nil {
					return err
				}
				call["function"] = encoded
			}
			outgoing = append(outgoing, call)
			continue
		}
		maps.Copy(state.pending, call)
		for field, raw := range function {
			if field == "name" || field == "arguments" {
				var fragment, previous string
				if err := common.Unmarshal(raw, &fragment); err != nil {
					return err
				}
				if field == "name" {
					if fragment != state.name {
						if strings.HasPrefix(fragment, state.name) {
							state.name = fragment
						} else {
							state.name += fragment
						}
					}
					fragment = state.name
				} else if previousRaw := state.function[field]; len(previousRaw) > 0 {
					if err := common.Unmarshal(previousRaw, &previous); err != nil {
						return err
					}
					fragment = previous + fragment
				}
				encoded, err := common.Marshal(fragment)
				if err != nil {
					return err
				}
				state.function[field] = encoded
			} else {
				state.function[field] = raw
			}
		}
		var arguments string
		if raw := state.function["arguments"]; len(raw) > 0 {
			if err := common.Unmarshal(raw, &arguments); err != nil {
				return err
			}
		}
		if state.name != "" && arguments != "" {
			ready, err := state.flush()
			if err != nil {
				return err
			}
			outgoing = append(outgoing, ready)
		}
	}
	if final {
		for _, key := range ids.order {
			state := ids.calls[key]
			if key[0] == choiceIndex && state.pending != nil {
				ready, err := state.flush()
				if err != nil {
					return err
				}
				outgoing = append(outgoing, ready)
			}
		}
	}
	if len(outgoing) == 0 {
		delete(delta, "tool_calls")
		return nil
	}
	encoded, err := common.Marshal(outgoing)
	if err != nil {
		return err
	}
	delta["tool_calls"] = encoded
	return nil
}

func (call *kimiStreamToolCall) flush() (map[string]json.RawMessage, error) {
	if call.name != "" {
		call.id = call.name + "_" + call.sequence
		encoded, err := common.Marshal(call.id)
		if err != nil {
			return nil, err
		}
		call.pending["id"] = encoded
	}
	encoded, err := common.Marshal(call.function)
	if err != nil {
		return nil, err
	}
	call.pending["function"] = encoded
	ready := call.pending
	call.pending = nil
	call.function = nil
	return ready, nil
}

// Announce each complete tool name before its first actual argument delta.
func kimiToolOpenings(delta map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	if len(delta["tool_calls"]) == 0 {
		return nil, nil
	}
	var calls []map[string]json.RawMessage
	if err := common.Unmarshal(delta["tool_calls"], &calls); err != nil {
		return nil, err
	}
	var openings, continuation []map[string]json.RawMessage
	for _, call := range calls {
		if len(call["id"]) == 0 {
			continuation = append(continuation, call)
			continue
		}
		var function map[string]json.RawMessage
		if err := common.Unmarshal(call["function"], &function); err != nil {
			return nil, err
		}
		arguments := function["arguments"]
		opening := maps.Clone(call)
		function = maps.Clone(function)
		function["arguments"] = json.RawMessage(`""`)
		encoded, err := common.Marshal(function)
		if err != nil {
			return nil, err
		}
		opening["function"] = encoded
		openings = append(openings, opening)
		if len(arguments) > 0 && string(arguments) != `""` {
			encoded, err = common.Marshal(map[string]json.RawMessage{"arguments": arguments})
			if err != nil {
				return nil, err
			}
			continuation = append(continuation, map[string]json.RawMessage{"index": call["index"], "function": encoded})
		}
	}
	if len(continuation) == 0 {
		delete(delta, "tool_calls")
	} else {
		encoded, err := common.Marshal(continuation)
		if err != nil {
			return nil, err
		}
		delta["tool_calls"] = encoded
	}
	return openings, nil
}
