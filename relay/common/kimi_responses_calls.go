package common

import (
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/MoeForge/moego/ojson"
	appcommon "github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/samber/hot"
)

// Stored response chains need the provider's call_id when a client submits a
// function_call_output using previous_response_id. Store IDs only, scoped to
// the credential, channel and response. Never modify item.id or item_id.
type kimiStoredCalls struct {
	Next    string            `json:"next"`
	Pending map[string]string `json:"pending,omitempty"`
}

const kimiCallTTL = 30 * 24 * time.Hour

var kimiResponsesCallCache = sync.OnceValue(func() *cachex.HybridCache[kimiStoredCalls] {
	return cachex.NewHybridCache(cachex.HybridCacheConfig[kimiStoredCalls]{
		Namespace: "kimi:responses:calls:v1", Redis: appcommon.RDB,
		RedisEnabled: func() bool { return appcommon.RedisEnabled },
		RedisCodec:   cachex.JSONCodec[kimiStoredCalls]{},
		Memory: func() *hot.HotCache[string, kimiStoredCalls] {
			return hot.NewHotCache[string, kimiStoredCalls](hot.LRU, 16384).WithTTL(kimiCallTTL).WithJanitor().Build()
		},
	})
})

type KimiResponsesCalls struct {
	seq            KimiToolSequence
	keyPrefix      string
	store          bool
	saved          kimiStoredCalls
	publicByNative map[string]string
}

func PrepareKimiResponsesCalls(info *RelayInfo, request *dto.OpenAIResponsesRequest) error {
	info.KimiResponsesCalls = nil
	if !info.IsKimiStructuredRequestChannel() || info.RelayFormat != types.RelayFormatOpenAIResponses || len(request.Conversation) > 0 && string(request.Conversation) != "null" {
		// Provider-managed conversation resources also expose their stored items
		// directly. Preserve their native IDs throughout that API.
		return nil
	}
	state := &KimiResponsesCalls{
		keyPrefix:      fmt.Sprintf("%d:%d:%d:%d:", info.UserId, info.TokenId, info.ChannelId, info.ChannelMultiKeyIndex),
		store:          string(request.Store) != "false",
		publicByNative: make(map[string]string),
	}
	if request.PreviousResponseID != "" {
		saved, found, err := kimiResponsesCallCache().Get(state.keyPrefix + request.PreviousResponseID)
		if err != nil {
			return fmt.Errorf("read Responses tool associations: %w", err)
		}
		if found {
			state.saved.Pending = maps.Clone(saved.Pending)
			if _, valid := state.seq.next.SetString(saved.Next, 10); !valid || state.seq.next.Sign() < 0 {
				return fmt.Errorf("invalid stored Responses tool sequence")
			}
		}
	}
	calls := 0
	for index, item := range ojson.ParseBytes(request.Input).Array() {
		id := item.Get("call_id").String()
		kind := item.Get("type").String()
		switch kind {
		case "function_call", "custom_tool_call", "function_call_output", "custom_tool_call_output":
			state.seq.observeMessageID(id)
			if kind == "function_call" || kind == "custom_tool_call" {
				calls++
			}
			if native, ok := state.saved.Pending[id]; ok {
				var err error
				request.Input, err = ojson.SetBytes(request.Input, fmt.Sprintf("%d.call_id", index), native)
				if err != nil {
					return err
				}
				if kind == "function_call_output" || kind == "custom_tool_call_output" {
					delete(state.saved.Pending, id)
				}
			}
		}
	}
	if calls > 0 {
		state.seq.ObserveID(fmt.Sprintf("tool_%d", calls-1))
	}
	info.KimiResponsesCalls = state
	return nil
}

func (s *KimiResponsesCalls) patchItem(body []byte, path string, item ojson.Result) ([]byte, error) {
	kind, name, native := item.Get("type").String(), item.Get("name").String(), item.Get("call_id").String()
	if (kind != "function_call" && kind != "custom_tool_call") || name == "" || native == "" {
		return body, nil
	}
	id, ok := s.publicByNative[native]
	if !ok {
		id = s.seq.NextID(name)
		s.publicByNative[native] = id
		if id != native && s.store {
			if s.saved.Pending == nil {
				s.saved.Pending = make(map[string]string)
			}
			s.saved.Pending[id] = native
		}
	}
	return ojson.SetBytes(body, path+"call_id", id)
}

func (s *KimiResponsesCalls) PatchResponse(body []byte, prefix string, terminal bool) ([]byte, error) {
	if s == nil {
		return body, nil
	}
	output := ojson.GetBytes(body, prefix+"output")
	for index, item := range output.Array() {
		var err error
		body, err = s.patchItem(body, fmt.Sprintf("%soutput.%d.", prefix, index), item)
		if err != nil {
			return nil, err
		}
	}
	if terminal && s.store && s.seq.next.Sign() > 0 {
		if id := ojson.GetBytes(body, prefix+"id").String(); id != "" {
			s.saved.Next = s.seq.next.String()
			if err := kimiResponsesCallCache().SetWithTTL(s.keyPrefix+id, s.saved, kimiCallTTL); err != nil {
				return nil, fmt.Errorf("store Responses tool associations: %w", err)
			}
		}
	}
	return body, nil
}

func (s *KimiResponsesCalls) PatchEvent(data string, event string) (string, error) {
	if s == nil {
		return data, nil
	}
	var body []byte
	var err error
	switch event {
	case "response.output_item.added", "response.output_item.done":
		body, err = s.patchItem([]byte(data), "item.", ojson.Get(data, "item"))
	case "response.created", "response.in_progress", "response.queued":
		body, err = s.PatchResponse([]byte(data), "response.", false)
	case "response.completed", "response.done", "response.incomplete", "response.failed":
		body, err = s.PatchResponse([]byte(data), "response.", true)
	default:
		return data, nil
	}
	return string(body), err
}
