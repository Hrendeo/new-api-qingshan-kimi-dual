package common

import (
	"encoding/json"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

func TestKimiResponsesCalls(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	info := &RelayInfo{UserId: 3, TokenId: 17, RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: "kimi-k3.1-pro"}}
	first := &dto.OpenAIResponsesRequest{Input: json.RawMessage(`[{"type":"function_call","call_id":"previous_8_aaaa0000","name":"previous"}]`)}
	require.NoError(t, PrepareKimiResponsesCalls(info, first))
	s := info.KimiResponsesCalls
	item := `{"type":"function_call","id":"fc_unique","name":"weather","call_id":"weather_0_12345678"}`
	for _, event := range []string{"response.output_item.added", "response.output_item.done"} {
		frame, err := s.PatchEvent(`{"item":`+item+`}`, event)
		require.NoError(t, err)
		require.Equal(t, "weather_9", ojson.Get(frame, "item.call_id").String())
		require.Equal(t, "fc_unique", ojson.Get(frame, "item.id").String())
	}
	follow := `{"item_id":"fc_unique","delta":"{}"}`
	frame, err := s.PatchEvent(follow, "response.function_call_arguments.delta")
	require.NoError(t, err)
	require.Equal(t, follow, frame)
	body := `{"id":"resp_multitest","output":[` + item + `,{"type":"custom_tool_call","id":"ct_unique","name":"render","call_id":"customopaque"}]}`
	last, err := s.PatchEvent(`{"response":`+body+`}`, "response.completed")
	require.NoError(t, err)
	require.Equal(t, "weather_9", ojson.Get(last, "response.output.0.call_id").String())
	require.Equal(t, "render_10", ojson.Get(last, "response.output.1.call_id").String())
	result := `[{"type":"function_call_output","call_id":"weather_9","output":"sunny"},{"type":"custom_tool_call_output","call_id":"render_10","output":"ok"}]`
	next := &dto.OpenAIResponsesRequest{PreviousResponseID: "resp_multitest", Input: json.RawMessage(result)}
	require.NoError(t, PrepareKimiResponsesCalls(info, next))
	require.Equal(t, "weather_0_12345678", ojson.GetBytes(next.Input, "0.call_id").String())
	require.Equal(t, "customopaque", ojson.GetBytes(next.Input, "1.call_id").String())
	plain, err := info.KimiResponsesCalls.PatchResponse([]byte(body), "", false)
	require.NoError(t, err)
	require.Equal(t, "weather_11", ojson.GetBytes(plain, "output.0.call_id").String())
	info.TokenId++
	next.Input = json.RawMessage(result)
	require.NoError(t, PrepareKimiResponsesCalls(info, next))
	require.Equal(t, result, string(next.Input))
	info.UpstreamModelName = "other"
	require.NoError(t, PrepareKimiResponsesCalls(info, next))
	unchanged, err := info.KimiResponsesCalls.PatchResponse([]byte(body), "", true)
	require.NoError(t, err)
	require.Equal(t, body, string(unchanged))
}
