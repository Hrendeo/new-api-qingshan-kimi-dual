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

func TestKimiCustomToolSynchronousResponse(t *testing.T) {
	const terminal = `{"id":"resp_1","object":"response","status":"completed","model":"kimi-k3.1-pro","output":[{"id":"ct_1","type":"custom_tool_call","call_id":"apply_patch_0","name":"apply_patch","input":"hello"}],"usage":{"input_tokens":241,"output_tokens":12,"total_tokens":253,"input_tokens_details":{"cached_tokens":0}}}`
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro"},
		RelayFormat: types.RelayFormatOpenAIResponses, RelayMode: relayconstant.RelayModeResponses,
	}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	request := dto.OpenAIResponsesRequest{Model: "kimi-k3.1-pro", Tools: []byte(`[{"type":"custom","name":"apply_patch","format":{"type":"grammar","syntax":"lark","definition":"start: \"hello\""}}]`)}
	converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, request)
	require.NoError(t, err)
	outgoing := converted.(dto.OpenAIResponsesRequest)
	require.NotNil(t, outgoing.Stream)
	require.True(t, *outgoing.Stream)
	require.False(t, info.IsStream)
	require.JSONEq(t, string(request.Tools), string(outgoing.Tools))
	headers := make(http.Header)
	require.NoError(t, adaptor.SetupRequestHeader(c, &headers, info))
	require.Equal(t, "text/event-stream", headers.Get("Accept"))
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader("event: response.created\ndata: {\"type\":\"response.created\"}\n\nevent: response.completed\ndata: {\"type\":\"response.completed\",\"response\":" + terminal + "}\n\n"))}
	usage, apiErr := adaptor.DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	require.Equal(t, 241, usage.(*dto.Usage).PromptTokens)
	require.Equal(t, 12, usage.(*dto.Usage).CompletionTokens)
	require.Equal(t, "application/json", recorder.Header().Get("Content-Type"))
	require.JSONEq(t, terminal, recorder.Body.String())
	adaptor.Init(info)
	require.False(t, adaptor.collectCustomResponse)
}

func TestKimiCustomResponseRejectsBrokenStream(t *testing.T) {
	for _, body := range []string{
		"data: {\"type\":\"response.created\"}\n\n",
		"data: {\"type\":\"response.completed\"}\n\n",
		"data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"type\":\"invalid_request_error\",\"message\":\"grammar rejected\",\"param\":\"tools[0].format\"}}}\n\n",
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}
		_, apiErr := collectKimiCustomResponse(c, resp, &relaycommon.RelayInfo{})
		require.NotNil(t, apiErr)
		require.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		require.True(t, types.IsSkipRetryError(apiErr))
		require.Empty(t, recorder.Body.String())
		if strings.Contains(body, "grammar rejected") {
			require.Contains(t, apiErr.Error(), "grammar rejected")
		}
	}
}

func TestKimiCustomCollectionLeavesOtherRequestsUnchanged(t *testing.T) {
	for _, test := range []struct {
		model  string
		stream bool
		tools  string
	}{
		{"kimi-k3.1-pro", true, `[{"type":"custom"}]`},
		{"gpt-4.1", false, `[{"type":"custom"}]`},
		{"kimi-k3.1-pro", false, `[{"type":"function"}]`},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: test.model},
			RelayFormat: types.RelayFormatOpenAIResponses, RelayMode: relayconstant.RelayModeResponses, IsStream: test.stream,
		}
		adaptor := &Adaptor{}
		request := dto.OpenAIResponsesRequest{Model: test.model, Stream: &test.stream, Tools: []byte(test.tools)}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, request)
		require.NoError(t, err)
		require.False(t, adaptor.collectCustomResponse)
		encoded, err := common.Marshal(converted)
		require.NoError(t, err)
		expected, err := common.Marshal(request)
		require.NoError(t, err)
		require.JSONEq(t, string(expected), string(encoded))
	}
}
