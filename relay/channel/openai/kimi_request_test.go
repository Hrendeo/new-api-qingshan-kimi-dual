package openai

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	kitreasoning "github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKimiThinkingRequestNormalization(t *testing.T) {
	for _, test := range []struct {
		name, body, want, effort, errorText string
	}{
		{name: "default", body: `{}`, want: `{"type":"enabled","keep":"all","effort":"max"}`, effort: "max"},
		{name: "compatibility effort", body: `{"reasoning_effort":"high"}`, want: `{"type":"enabled","keep":"all","effort":"high"}`, effort: "high"},
		{name: "compatibility none", body: `{"reasoning_effort":"none"}`, want: `{"type":"disabled"}`, effort: "none"},
		{name: "compatibility none ignores keep", body: `{"reasoning_effort":"none","thinking":{"keep":"all"}}`, want: `{"type":"disabled"}`, effort: "none"},
		{name: "native enabled wins over none", body: `{"reasoning_effort":"none","thinking":{"type":"enabled"}}`, want: `{"type":"enabled","keep":"all","effort":"max"}`, effort: "max"},
		{name: "native effort wins over none", body: `{"reasoning_effort":"none","thinking":{"effort":"low"}}`, want: `{"type":"enabled","keep":"all","effort":"low"}`, effort: "low"},
		{name: "native disabled wins over high", body: `{"reasoning_effort":"high","thinking":{"type":"disabled","effort":"invalid","keep":"none"}}`, want: `{"type":"disabled"}`, effort: "none"},
		{name: "native effort wins", body: `{"reasoning_effort":"high","thinking":{"effort":"low"}}`, want: `{"type":"enabled","keep":"all","effort":"low"}`, effort: "low"},
		{name: "interleaved", body: `{"thinking":{"type":"enabled","keep":"interleaved","effort":"high"}}`, want: `{"type":"enabled","effort":"high"}`, effort: "high"},
		{name: "disabled ignores controls", body: `{"thinking":{"type":"disabled","keep":"none","effort":"high"}}`, want: `{"type":"disabled"}`, effort: "none"},
		{name: "invalid effort", body: `{"thinking":{"effort":"invalid"}}`, errorText: "thinking.effort"},
		{name: "invalid keep", body: `{"thinking":{"keep":"none"}}`, errorText: "thinking.keep"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var request dto.GeneralOpenAIRequest
			require.NoError(t, common.Unmarshal([]byte(test.body), &request))
			request.Model = "kimi-k3.1-pro"
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: request.Model}, RelayFormat: types.RelayFormatOpenAI}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			adaptor := &Adaptor{}
			_, err := adaptor.ConvertOpenAIRequest(c, info, &request)
			if test.errorText != "" {
				require.ErrorContains(t, err, test.errorText)
				return
			}
			require.NoError(t, err)
			assert.JSONEq(t, test.want, string(request.THINKING))
			assert.Empty(t, request.ReasoningEffort)
			assert.Equal(t, test.effort, info.ReasoningEffort)
		})
	}
}

func TestKimiRequestPreservesCombinedFeatures(t *testing.T) {
	body := `{"model":"kimi-k3.1-pro","thinking":{"type":"enabled","keep":"all","effort":"high"},"messages":[{"role":"system","tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}]},{"role":"assistant","reasoning_content":"previous","tool_calls":[{"id":"lookup_0","type":"function","function":{"name":"lookup","arguments":"{}"}}]},{"role":"tool","tool_call_id":"lookup_0","content":"ok"},{"role":"user","content":"Return JSON"}],"tools":[{"type":"function","function":{"name":"check","parameters":{"type":"object"}}}],"response_format":{"type":"json_schema","json_schema":{"name":"answer","schema":{"type":"object"}}}}`
	var request dto.GeneralOpenAIRequest
	require.NoError(t, common.Unmarshal([]byte(body), &request))
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: request.Model}, RelayFormat: types.RelayFormatOpenAI}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	adaptor := &Adaptor{}
	result, err := adaptor.ConvertOpenAIRequest(c, info, &request)
	require.NoError(t, err)
	encoded, err := common.Marshal(result)
	require.NoError(t, err)
	var actual map[string]any
	require.NoError(t, common.Unmarshal(encoded, &actual))
	assert.Len(t, actual["tools"], 1)
	assert.Equal(t, "json_schema", actual["response_format"].(map[string]any)["type"])
	messages := actual["messages"].([]any)
	assert.Contains(t, messages[0], "tools")
	assert.NotContains(t, messages[0], "content")
	assert.Contains(t, messages[1], "tool_calls")
	assert.Contains(t, messages[1], "reasoning_content")
	assert.Equal(t, "lookup_0", messages[2].(map[string]any)["tool_call_id"])
}

func TestNormalizeKimiRequestProxyChannelCoverage(t *testing.T) {
	for _, channelType := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeNewAPI, constant.ChannelTypeSub2API, constant.ChannelTypeMoonshot} {
		request := &dto.GeneralOpenAIRequest{Model: "kimi-k3.1-pro"}
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{ChannelType: channelType, UpstreamModelName: request.Model},
			RelayFormat: types.RelayFormatOpenAI,
			RelayMode:   relayconstant.RelayModeChatCompletions,
		}
		require.NoError(t, NormalizeKimiRequest(info, request))
		assert.JSONEq(t, `{"type":"enabled","keep":"all","effort":"max"}`, string(request.THINKING))
	}
	request := &dto.GeneralOpenAIRequest{Model: "another-model"}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: request.Model}}
	require.NoError(t, NormalizeKimiRequest(info, request))
	assert.Empty(t, request.THINKING)
}

func TestKimiRejectsMalformedFormatAndToolHistory(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"response_format":{"type":"bogus"}}`, "response_format.type"},
		{`{"messages":[{"role":"tool","content":"result"}]}`, "messages[0].tool_call_id"},
		{`{"messages":[{"role":"system","tools":[{"type":"function","function":{"name":"lookup"}}]},{"role":"system","tools":[{"type":"function","function":{"name":"lookup"}}]}]}`, "duplicate dynamic tool name"},
	} {
		var request dto.GeneralOpenAIRequest
		require.NoError(t, common.Unmarshal([]byte(tc.body), &request))
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatOpenAI}
		require.ErrorContains(t, NormalizeKimiRequest(info, &request), tc.want)
	}
}

func TestKimiRejectsUnsupportedMultipleChoices(t *testing.T) {
	for _, tc := range []struct {
		name string
		n    int
	}{
		{name: "two choices", n: 2},
		{name: "many choices", n: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := &dto.GeneralOpenAIRequest{Model: "kimi-k3.1-pro", N: &tc.n}
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: request.Model,
			}}
			err := NormalizeKimiRequest(info, request)
			require.ErrorContains(t, err, "supports n=1 only")
			assert.True(t, kitreasoning.IsClientError(err))
		})
	}

	request := &dto.GeneralOpenAIRequest{Model: "kimi-k3.1-pro", N: common.GetPointer(1)}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: request.Model,
	}}
	require.NoError(t, NormalizeKimiRequest(info, request))
}
