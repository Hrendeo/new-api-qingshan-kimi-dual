package newapi

import (
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

func TestKimiChatContentCompatibility(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	for _, tc := range []struct {
		name, fields, path, expected string
		bad                          bool
	}{
		{"prediction parts", `"prediction":{"type":"content","content":[{"type":"text","text":"Hello, "},{"type":"text","text":"world!"}]}`, "prediction.content", "Hello, world!", false},
		{"prediction string", `"prediction":{"type":"content","content":"Hello"}`, "prediction.content", "Hello", false},
		{"malformed prediction part", `"prediction":{"type":"content","content":[{"type":"audio","text":"ignored"}]}`, "", "", true},
		{"tool with omitted schema", `"tools":[{"type":"function","function":{"name":"get_weather","description":"weather"}}]`, "tools.0.function.parameters.type", "object", false},
		{"client schema", `"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object","properties":{"city":{"type":"string"}}}}}]`, "tools.0.function.parameters.properties.city.type", "string", false},
		{"missing text", `"messages":[{"role":"user","content":[{"type":"text"}]}]`, "", "", true},
		{"null text", `"messages":[{"role":"user","content":[{"type":"text","text":null}]}]`, "", "", true},
		{"empty text", `"messages":[{"role":"user","content":[{"type":"text","text":""}]}]`, "messages.0.content.0.text", "", false},
		{"medium", `"reasoning_effort":"medium"`, "reasoning_effort", "high", false},
		{"unexpected effort", `"reasoning_effort":"other"`, "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var r dto.GeneralOpenAIRequest
			require.NoError(t, common.UnmarshalJsonStr(`{"model":"kimi-k3.1-pro",`+tc.fields+"}", &r))
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: r.Model}, RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions}
			value, err := (&Adaptor{}).ConvertOpenAIRequest(nil, info, &r)
			if tc.bad {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			raw, err := common.Marshal(value)
			require.NoError(t, err)
			result := ojson.GetBytes(raw, tc.path)
			require.True(t, result.Exists())
			require.Equal(t, tc.expected, result.String())
			if tc.name == "medium" {
				info.ReadKimiPromptCacheBody(raw)
				require.Equal(t, "high", info.KimiOutboundEffort)
				require.Equal(t, "high", info.ReasoningEffort)
				require.Equal(t, "medium", info.KimiReasoningEffortFallbackFrom)
				require.Equal(t, "high", info.KimiReasoningEffortFallbackTo)
			}
		})
	}
}

func TestKimiDynamicToolsAreFlattenedForNewAPIProxy(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "20")
	var request dto.GeneralOpenAIRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"kimi-k3.1-pro","tools":[{"type":"function","function":{"name":"core","parameters":{"type":"object","properties":{}}}}],"messages":[{"role":"system","content":"keep"},{"role":"user","content":"calculate"},{"role":"system","tools":[{"type":"function","function":{"name":"calculator","description":"math","parameters":{"type":"object","properties":{}}}}]}]}`, &request))
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeNewAPI, ChannelId: 20, UpstreamModelName: request.Model}, RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions}
	outbound, err := (&Adaptor{}).ConvertOpenAIRequest(nil, info, &request)
	require.NoError(t, err)
	raw, err := common.Marshal(outbound)
	require.NoError(t, err)
	require.Equal(t, 2, len(ojson.GetBytes(raw, "tools").Array()))
	require.Equal(t, 2, len(ojson.GetBytes(raw, "messages").Array()))
	require.Equal(t, "keep", ojson.GetBytes(raw, "messages.0.content").String())
	require.Equal(t, "calculate", ojson.GetBytes(raw, "messages.1.content").String())
	require.Equal(t, 3, len(request.Messages))
}

func TestKimiDynamicToolNameConflictIsRejected(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "20")
	var request dto.GeneralOpenAIRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"kimi-k3.1-pro","tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],"messages":[{"role":"system","tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}]}]}`, &request))
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeNewAPI, ChannelId: 20, UpstreamModelName: request.Model}, RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions}
	_, err := (&Adaptor{}).ConvertOpenAIRequest(nil, info, &request)
	require.ErrorContains(t, err, "duplicate dynamic tool name")
}
