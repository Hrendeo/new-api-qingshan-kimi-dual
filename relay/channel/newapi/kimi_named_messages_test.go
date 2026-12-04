package newapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiNamedMessagesUsesNamedChatFunction(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req := &dto.ClaudeRequest{}
	require.NoError(t, common.Unmarshal([]byte(`{"model":"kimi-k3.1-pro","max_tokens":80,"tool_choice":{"name":"lookup"},"tools":[{"name":"lookup","input_schema":{"type":"object","properties":{}}}],"messages":[{"role":"user","content":"hi"}]}`), req))
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, ChannelBaseUrl: "https://upstream.example", UpstreamModelName: req.Model},
		RelayFormat: types.RelayFormatClaude, RelayMode: relayconstant.RelayModeChatCompletions,
		OriginModelName: req.Model, RequestURLPath: "/v1/messages", Request: req,
	}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	converted, err := adaptor.ConvertClaudeRequest(c, info, req)
	require.NoError(t, err)
	out, ok := converted.(*dto.GeneralOpenAIRequest)
	require.True(t, ok)
	choice, err := common.Marshal(out.ToolChoice)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"function","function":{"name":"lookup"}}`, string(choice))
	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "https://upstream.example/v1/chat/completions", url)
	relaycommon.AppendRequestConversionFromRequest(info, converted)
	resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"chat-1","model":"kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":100,"completion_tokens":8,"total_tokens":108}}`))}
	usage, apiErr := adaptor.DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	require.Equal(t, 100, usage.(*dto.Usage).PromptTokens)
	var reply map[string]any
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &reply))
	require.Equal(t, "tool_use", reply["stop_reason"])
	blocks := reply["content"].([]any)
	require.Equal(t, "lookup", blocks[len(blocks)-1].(map[string]any)["name"])
	require.Equal(t, map[string]any{"name": "lookup"}, req.ToolChoice)
	adaptor.Init(info)
	req.ToolChoice = map[string]any{"name": "unknown"}
	_, err = adaptor.ConvertClaudeRequest(c, info, req)
	require.NoError(t, err)
	url, err = adaptor.GetRequestURL(info)
	require.NoError(t, err)
	require.Equal(t, "https://upstream.example/v1/messages", url)
}
