package newapi

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// Preserve schema key order (and therefore the prompt prefix) of every
// supplied tool. Server tools such as web_search have their own schema.
func kimiDefaultToolSchemas(request *dto.ClaudeRequest) error {
	raw, ok := request.Tools.(json.RawMessage)
	if !ok {
		b, err := common.Marshal(request.Tools)
		if err != nil {
			return err
		}
		raw = b
	}
	for i, tool := range ojson.ParseBytes(raw).Array() {
		kind := tool.Get("type").String()
		if (kind != "" && kind != "custom") || tool.Get("name").String() == "" || tool.Get("input_schema").Type != ojson.Null {
			continue
		}
		patched, err := ojson.SetRawBytes(raw, strconv.Itoa(i)+".input_schema", []byte(`{"type":"object","properties":{}}`))
		if err != nil {
			return err
		}
		raw = patched
		request.Tools = raw
	}
	return nil
}

// The sidecar's Responses translation cannot preserve a tool call and its
// output. Use its Chat route for stateless tool conversations only. Requests
// requiring the provider's stored state stay on the Responses endpoint.
func kimiNeedsToolBridge(request dto.OpenAIResponsesRequest) bool {
	if request.PreviousResponseID != "" || ojson.ParseBytes(request.Conversation).Type != ojson.Null ||
		ojson.ParseBytes(request.Prompt).Type != ojson.Null {
		return false
	}
	tools := ojson.ParseBytes(request.Tools).Array()
	for _, tool := range tools {
		switch tool.Get("type").String() {
		case "function", "custom":
		default:
			return false
		}
	}
	if len(tools) != 0 {
		return true
	}
	for _, item := range ojson.ParseBytes(request.Input).Array() {
		switch item.Get("type").String() {
		case "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output":
			return true
		}
	}
	return false
}

func kimiResponsesToolsToChat(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (*dto.GeneralOpenAIRequest, error) {
	for i, item := range ojson.ParseBytes(request.Input).Array() {
		if item.Get("type").String() != "function_call" || item.Get("arguments").Type != ojson.Null {
			continue
		}
		data, err := ojson.SetBytes(request.Input, strconv.Itoa(i)+".arguments", "{}")
		if err != nil {
			return nil, err
		}
		request.Input = data
	}
	// Chat receives the entire supplied history, without provider-managed
	// context compaction. Never discard an input message to meet a threshold.
	request.ContextManagement = nil
	converted, err := service.ConvertRequest(c, info, types.RelayFormatOpenAI, &request)
	if err != nil {
		return nil, err
	}
	chat, ok := converted.Value.(*dto.GeneralOpenAIRequest)
	if !ok {
		return nil, fmt.Errorf("expected a chat request, got %T", converted.Value)
	}
	chat.MaxTokens, chat.MaxCompletionTokens = chat.MaxCompletionTokens, nil
	if info.IsStream {
		chat.StreamOptions = &dto.StreamOptions{IncludeUsage: true}
	}
	if err := openai.NormalizeKimiRequest(info, chat); err != nil {
		return nil, err
	}
	if err := normalizeKimiChatContent(chat); err != nil {
		return nil, err
	}
	return chat, nil
}
