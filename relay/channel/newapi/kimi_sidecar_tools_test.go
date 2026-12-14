package newapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func kimiToolSidecarInfo(t *testing.T) *relaycommon.RelayInfo {
	t.Helper()
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11,20")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://origin.example")
	info := &relaycommon.RelayInfo{
		OriginModelName: "kimi-k3.1-pro", RelayFormat: types.RelayFormatOpenAIResponses, RelayMode: relayconstant.RelayModeResponses, RequestURLPath: "/v1/responses",
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, info.RequestURLPath, nil)
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
	common.SetContextKey(c, constant.ContextKeyChannelId, 19)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://origin.example")
	info.InitChannelMeta(c)
	require.True(t, info.IsKimiSidecarChannel())
	return info
}

func TestKimiSidecarResponsesSampler(t *testing.T) {
	for _, want := range []float64{0, 0.7, 0.95} {
		info := kimiToolSidecarInfo(t)
		request := dto.OpenAIResponsesRequest{TopP: &want}
		converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(nil, info, request)
		require.NoError(t, err)
		expected := want
		if want == 0 {
			expected = 0.95
		}
		require.Equal(t, expected, *converted.(dto.OpenAIResponsesRequest).TopP)
		require.Equal(t, want, *request.TopP)
		require.False(t, info.KimiNativeTopPZero)
	}
}

func TestKimiSidecarMessagesSchemasAndIDs(t *testing.T) {
	info := kimiToolSidecarInfo(t)
	info.RelayFormat, info.RelayMode, info.RequestURLPath = types.RelayFormatClaude, relayconstant.RelayModeChatCompletions, "/v1/messages"
	var request dto.ClaudeRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"kimi-k3.1-pro","max_tokens":60,"tools":[{"name":"lookup"},{"name":"ping","input_schema":null},{"name":"a","input_schema":{"type":"object","properties":{"z":{},"b":{}}}},{"type":"web_search_20250305","name":"web_search"}],"messages":[{"role":"assistant","content":[{"type":"tool_use","name":"lookup","id":"lookup_6"}]}]}`, &request))
	info.Request = &request
	a := &Adaptor{}
	a.Init(info)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, info.RequestURLPath, nil)
	converted, err := a.ConvertClaudeRequest(c, info, &request)
	require.NoError(t, err)
	data, err := common.Marshal(converted)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"object","properties":{}}`, ojson.GetBytes(data, "tools.0.input_schema").Raw)
	require.Equal(t, "object", ojson.GetBytes(data, "tools.1.input_schema.type").String())
	require.Equal(t, `{"z":{},"b":{}}`, ojson.GetBytes(data, "tools.2.input_schema.properties").Raw)
	require.False(t, ojson.GetBytes(data, "tools.3.input_schema").Exists())
	require.Equal(t, "get_weather_7", info.NextKimiMessageToolID(&dto.ClaudeMediaMessage{Type: "tool_use", Name: "get_weather"}))
	info.ChannelMeta = &relaycommon.ChannelMeta{ChannelId: 20, ChannelType: constant.ChannelTypeNewAPI, ChannelBaseUrl: "https://provider.example", UpstreamModelName: info.OriginModelName}
	require.Empty(t, info.NextKimiMessageToolID(&dto.ClaudeMediaMessage{Type: "tool_use", Name: "get_weather"}))
}

func TestKimiSidecarResponsesFunctionHistory(t *testing.T) {
	info := kimiToolSidecarInfo(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, info.RequestURLPath, nil)
	var request dto.OpenAIResponsesRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"kimi-k3.1-pro","input":[{"role":"user","content":"check weather"},{"type":"function_call","name":"get_weather","arguments":null,"call_id":"weather_3"},{"type":"function_call_output","call_id":"weather_3","output":"clear"}],"tools":[{"type":"function","name":"get_weather"}],"context_management":[{"type":"compaction","compact_threshold":10000}],"max_output_tokens":123}`, &request))
	a := &Adaptor{}
	a.Init(info)
	out, err := a.ConvertOpenAIResponsesRequest(c, info, request)
	require.NoError(t, err)
	require.True(t, a.responsesToolsViaChat)
	data, err := common.Marshal(out)
	require.NoError(t, err)
	require.Equal(t, "get_weather", ojson.GetBytes(data, "tools.0.function.name").String())
	require.Equal(t, "object", ojson.GetBytes(data, "tools.0.function.parameters.type").String())
	require.Equal(t, "{}", ojson.GetBytes(data, "messages.1.tool_calls.0.function.arguments").String())
	require.Equal(t, "weather_3", ojson.GetBytes(data, "messages.2.tool_call_id").String())
	require.Equal(t, "clear", ojson.GetBytes(data, "messages.2.content").String())
	require.Equal(t, "123", ojson.GetBytes(data, "max_tokens").String())
	require.Equal(t, "null", ojson.GetBytes(request.Input, "1.arguments").Raw)
	a.Init(info)
	request.PreviousResponseID = "resp_native"
	_, err = a.ConvertOpenAIResponsesRequest(c, info, request)
	require.NoError(t, err)
	require.False(t, a.responsesToolsViaChat)
}

func TestKimiSidecarResponsesToolRoundTrip(t *testing.T) {
	timeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = timeout })
	for _, mode := range []string{"stream", "plain"} {
		for _, kind := range []string{"function", "custom"} {
			t.Run(kind+"-"+mode, func(t *testing.T) {
				info := kimiToolSidecarInfo(t)
				info.IsStream = mode == "stream"
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, info.RequestURLPath, nil)
				request := dto.OpenAIResponsesRequest{Model: info.OriginModelName, Input: []byte(`"run tool"`), Store: []byte("false"), Stream: &info.IsStream, Tools: []byte(`[{"type":"custom","name":"format_line","format":{"type":"grammar","syntax":"lark","definition":"start: \"abc\""}}]`)}
				if kind == "function" {
					request.Tools = []byte(`[{"type":"function","name":"format_line","parameters":{"type":"object","properties":{"input":{"type":"string"}}}}]`)
				}
				info.Request = &request
				a := &Adaptor{}
				a.Init(info)
				require.NoError(t, relaycommon.PrepareKimiResponsesCalls(info, &request))
				out, err := a.ConvertOpenAIResponsesRequest(c, info, request)
				require.NoError(t, err)
				url, err := a.GetRequestURL(info)
				require.NoError(t, err)
				require.Equal(t, "http://kimi-cache-sidecar:8080/v1/chat/completions", url)
				chat := out.(*dto.GeneralOpenAIRequest)
				if kind == "custom" {
					require.Contains(t, chat.Tools[0].Function.Description, `start: "abc"`)
				}
				require.Equal(t, "format_line", chat.Tools[0].Function.Name)
				require.True(t, info.IsKimiPromptCacheChannel())
				const call = `{"index":0,"id":"call_8a5","type":"function","function":{"name":"format_line","arguments":"{\"input\":\"abc\"}"}}`
				const usage = `{"prompt_tokens":30,"completion_tokens":10,"total_tokens":40}`
				body := `{"id":"chatcmpl_test","object":"chat.completion","model":"kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","tool_calls":[` + call + `]},"finish_reason":"tool_calls"}],"usage":` + usage + `}`
				contentType := "application/json"
				if info.IsStream {
					require.True(t, chat.StreamOptions.IncludeUsage)
					contentType = "text/event-stream"
					body = `data: {"id":"chatcmpl_test","object":"chat.completion.chunk","model":"kimi-k3.1-pro","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[` + call + `]},"finish_reason":"tool_calls"}]}` + "\n\n" + `data: {"choices":[],"usage":` + usage + `}` + "\n\ndata: [DONE]\n\n"
				}
				resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body))}
				result, apiErr := a.DoResponse(c, resp, info)
				require.Nil(t, apiErr)
				require.Equal(t, 30, result.(*dto.Usage).PromptTokens)
				output := rec.Body.String()
				if kind == "custom" {
					require.Contains(t, output, `"type":"custom_tool_call"`)
					require.Contains(t, output, `"input":"abc"`)
				} else {
					require.Contains(t, output, `"type":"function_call"`)
					require.Contains(t, output, `"arguments":"{\"input\":\"abc\"}"`)
				}
				require.Contains(t, output, `"call_id":"format_line_0"`)
				require.NotContains(t, output, `"call_id":"call_8a5"`)
				if info.IsStream {
					if kind == "custom" {
						require.Contains(t, output, "event: response.custom_tool_call_input.done")
					} else {
						require.Contains(t, output, "event: response.function_call_arguments.done")
					}
					require.Contains(t, output, "event: response.completed")
				}
			})
		}
	}
}
