package openai

import (
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/stretchr/testify/require"
)

func TestKimiReasoningAliasOnWireAndInSettlement(t *testing.T) {
	previous := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = previous })
	const usage = `{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17,"reasoning_tokens":3}`
	for _, mode := range []string{"plain", "stream-aggregate", "stream-choice"} {
		t.Run(mode, func(t *testing.T) {
			stream := mode != "plain"
			body := `{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":` + usage + "}"
			if stream {
				terminal := `{"index":0,"delta":{},"finish_reason":"stop"}`
				if mode == "stream-choice" {
					terminal = strings.TrimSuffix(terminal, "}") + `,"usage":` + usage + "}"
				}
				body = "data: " + `{"choices":[` + terminal + "]}\n\n"
				if mode == "stream-aggregate" {
					body += "data: " + `{"choices":[],"usage":` + usage + "}\n\n"
				}
				body += "data: [DONE]\n\n"
			}
			c, recorder, resp, info := newResponsesChatTestContext(t, body, stream)
			info.ChannelType = constant.ChannelTypeSub2API
			info.UpstreamModelName = "kimi-k3.1-pro"
			info.RelayMode = relayconstant.RelayModeChatCompletions
			handler := OpenaiHandler
			if stream {
				handler = OaiStreamHandler
			}
			used, apiErr := handler(c, info, resp)
			require.Nil(t, apiErr)
			require.Equal(t, 3, used.CompletionTokenDetails.ReasoningTokens)
			require.Contains(t, recorder.Body.String(), `"completion_tokens_details":{"reasoning_tokens":3}`)
		})
	}
}

func TestKimiReasoningAliasBoundaries(t *testing.T) {
	for _, tc := range []struct{ usage, want string }{
		{`{"completion_tokens":4}`, ""},
		{`{"completion_tokens":4,"reasoning_tokens":0}`, "0"},
		{`{"completion_tokens":4,"reasoning_tokens":9}`, ""},
		{`{"completion_tokens":4,"reasoning_tokens":-1}`, ""},
		{`{"completion_tokens":4,"reasoning_tokens":"2"}`, ""},
		{`{"completion_tokens":4,"reasoning_tokens":3,"completion_tokens_details":{"reasoning_tokens":2}}`, "2"},
	} {
		body := normalizeKimiReasoningCounters([]byte(`{"usage":` + tc.usage + "}"))
		require.Equal(t, tc.want, ojson.GetBytes(body, "usage.completion_tokens_details.reasoning_tokens").Raw)
	}
}

func TestKimiVisibleReasoningWireFallback(t *testing.T) {
	previous := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = previous })
	const usage = `{"prompt_tokens":12,"completion_tokens":24,"total_tokens":36}`
	for _, stream := range []bool{false, true} {
		body := `{"choices":[{"index":0,"message":{"role":"assistant","reasoning_content":"hello","content":"ok"},"finish_reason":"stop"}],"usage":` + usage + "}"
		if stream {
			body = "data: " + `{"choices":[{"index":0,"delta":{"reasoning_content":"hel"}}]}` + "\n\n" +
				"data: " + `{"choices":[{"index":0,"delta":{"reasoning_content":"lo"}}]}` + "\n\n" +
				"data: " + `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
				"data: " + `{"choices":[],"usage":` + usage + "}\n\ndata: [DONE]\n\n"
		}
		c, recorder, resp, info := newResponsesChatTestContext(t, body, stream)
		info.ChannelType = constant.ChannelTypeSub2API
		info.UpstreamModelName = "kimi-k3.1-pro"
		info.RelayMode = relayconstant.RelayModeChatCompletions
		handler := OpenaiHandler
		if stream {
			handler = OaiStreamHandler
		}
		used, apiErr := handler(c, info, resp)
		require.Nil(t, apiErr)
		require.Equal(t, 24, used.CompletionTokens)
		require.Equal(t, 0, used.CompletionTokenDetails.ReasoningTokens)
		require.Contains(t, recorder.Body.String(), `"reasoning_tokens":1`)
		require.Contains(t, recorder.Body.String(), `"reasoning_tokens_source":"gateway_reencoded_visible_text"`)
	}
}

func TestKimiVisibleReasoningPreservesProviderValues(t *testing.T) {
	var meter kimiVisibleReasoning
	meter.add("hello world")
	for _, raw := range []string{
		`{"completion_tokens":1}`,
		`{"completion_tokens":9,"completion_tokens_details":{"reasoning_tokens":0}}`,
		`{"completion_tokens":9,"reasoning_tokens":4}`,
		`{"completion_tokens":9,"completion_tokens_details":null}`,
		`{}`,
	} {
		require.Equal(t, raw, string(meter.annotate([]byte(raw))))
	}
}
