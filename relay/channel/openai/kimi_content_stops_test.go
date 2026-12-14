package openai

import (
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

func TestKimiContentStopWire(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_ROUTES", `{"23":{"origin":"https://example.invalid","target":"http://kimi-cache-nexaxis:8080"}}`)
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "")
	t.Setenv("KIMI_REFERENCE_COUNT_URL", "")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 15
	t.Cleanup(func() { constant.StreamingTimeout = old })
	const measured = `{"prompt_tokens":15,"completion_tokens":28,"total_tokens":43,"prompt_tokens_details":{"cached_tokens":0}}`
	for _, stream := range []bool{true, false} {
		body := `{"id":"id","choices":[{"index":0,"message":{"role":"assistant","reasoning_content":"想结束再说","content":"回答结束尾部"},"finish_reason":"length"}],"usage":` + measured + `}`
		if stream {
			body = strings.Join([]string{
				`data: {"id":"id","choices":[{"index":0,"delta":{"reasoning_content":"想结束再说"}}]}`,
				`data: {"id":"id","choices":[{"index":0,"delta":{"content":"回答结"}}]}`,
				`data: {"id":"id","choices":[{"index":0,"delta":{"content":"束尾部"}}]}`,
				`data: {"id":"id","choices":[{"index":0,"delta":{"content":"不应出现"}}]}`,
				`data: {"id":"id","choices":[{"index":0,"delta":{},"finish_reason":"length","usage":` + measured + `}]}`,
				`data: [DONE]`, ""}, "\n\n")
		}
		c, w, r, info := newResponsesChatTestContext(t, body, stream)
		info.RelayMode = relayconstant.RelayModeChatCompletions
		info.OriginModelName = "kimi-k3.1-pro"
		info.Request = &dto.GeneralOpenAIRequest{Model: info.OriginModelName, Stop: "unmodified"}
		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
		common.SetContextKey(c, constant.ContextKeyChannelId, 23)
		common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
		info.InitChannelMeta(c)
		require.True(t, info.IsKimiSidecarChannel())
		for _, invalid := range []string{`{"stop":null}`, `{"stop":["",1]}`, `{"stop":""}`, `{"stop":[]}`, `{"stop":["a","b","c","d","e"]}`} {
			out, err := info.PrepareKimiContentStops([]byte(invalid))
			require.NoError(t, err)
			require.Equal(t, invalid, string(out))
			require.Empty(t, info.KimiContentStops)
		}
		_, err := info.PrepareKimiContentStops([]byte(`{"stop":"结束"}`))
		require.NoError(t, err)
		require.Equal(t, []string{"结束"}, info.KimiContentStops)
		out, err := info.PrepareKimiContentStops([]byte(`{"messages":[{"role":"user","content":"结束"}],"stop":["结束","尾部"]}`))
		require.NoError(t, err)
		require.JSONEq(t, `{"messages":[{"role":"user","content":"结束"}]}`, string(out))
		require.Equal(t, "unmodified", info.Request.(*dto.GeneralOpenAIRequest).Stop)
		handler := OpenaiHandler
		if stream {
			handler = OaiStreamHandler
		}
		u, e := handler(c, info, r)
		require.Nil(t, e)
		require.Equal(t, 43, u.TotalTokens)
		got := w.Body.String()
		require.Contains(t, got, "想结束再说")
		require.Contains(t, got, `"content":"回答"`)
		require.Contains(t, got, `"finish_reason":"stop"`)
		require.NotContains(t, got, "尾部")
		require.NotContains(t, got, "不应出现")
		require.Contains(t, got, `"total_tokens":43`)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://different.invalid")
		info.InitChannelMeta(c)
		unchanged, err := info.PrepareKimiContentStops([]byte(`{"stop":"abc"}`))
		require.NoError(t, err)
		require.Equal(t, `{"stop":"abc"}`, string(unchanged))
		require.Empty(t, info.KimiContentStops)
	}
}
func TestKimiContentStopPreservesToolCalls(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"content":"abcdef","tool_calls":[{"function":{"arguments":"abcdef"}}]},"finish_reason":"tool_calls"}]}`)
	out, err := applyKimiPlainStops(body, []string{"cd", "bcde"})
	require.NoError(t, err)
	require.Equal(t, "a", ojson.GetBytes(out, "choices.0.message.content").String())
	require.Equal(t, "abcdef", ojson.GetBytes(out, "choices.0.message.tool_calls.0.function.arguments").String())
	require.Equal(t, "tool_calls", ojson.GetBytes(out, "choices.0.finish_reason").String())
}
