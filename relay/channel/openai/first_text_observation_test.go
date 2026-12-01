package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHasVisibleTextDeltaIgnoresRoleReasoningAndEmptyContent(t *testing.T) {
	for _, frame := range []string{
		`{"choices":[{"delta":{"role":"assistant"}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"thinking"}}]}`,
		`{"choices":[{"delta":{"content":""}}]}`,
	} {
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(frame, &chunk))
		require.False(t, hasVisibleTextDelta(&chunk), "frame %s is not visible answer text", frame)
	}

	var visible dto.ChatCompletionsStreamResponse
	require.NoError(t, common.UnmarshalJsonStr(`{"choices":[{"delta":{"content":"first"}}]}`, &visible))
	require.True(t, hasVisibleTextDelta(&visible))
	require.False(t, hasVisibleTextDelta(nil))
}

func TestSlowKimiFirstTextUsesWaitForText(t *testing.T) {
	start := time.Unix(200, 0)
	end := start.Add(20 * time.Second)
	require.False(t, slowKimiFirstText(start, start.Add(time.Second), end))
	require.True(t, slowKimiFirstText(start, start.Add(10*time.Second), end))
	require.True(t, slowKimiFirstText(start, time.Time{}, end))
	require.False(t, slowKimiFirstText(start, time.Time{}, start.Add(9*time.Second)))
	require.False(t, slowKimiFirstText(time.Time{}, time.Time{}, end))
}

func TestKimiFirstTextStillFlushesBeforeNextUpstreamEvent(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	original, recorder, response, info := newResponsesChatTestContext(t, "", true)
	firstRecorder := &firstTextRecorder{ResponseRecorder: recorder, visible: make(chan struct{})}
	c, _ := gin.CreateTestContext(firstRecorder)
	c.Request = original.Request
	c.Set(common.RequestIdKey, "kimi-first-text-test")
	info.ChannelType = constant.ChannelTypeOpenAI
	info.ChannelId = 11
	info.ChannelMeta.UpstreamModelName = "kimi-k3.1-pro"
	info.UpstreamModelName = "kimi-k3.1-pro"
	info.RelayFormat = types.RelayFormatOpenAI
	info.RelayMode = relayconstant.RelayModeChatCompletions
	info.StartTime = time.Now().Add(-11 * time.Second)

	reader, writer := io.Pipe()
	response.Body = reader
	resultCh := make(chan error, 1)
	go func() {
		_, relayErr := OaiStreamHandler(c, info, response)
		resultCh <- relayErr
	}()
	defer writer.Close()

	_, err := fmt.Fprint(writer,
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"thinking\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
	require.NoError(t, err)

	select {
	case <-firstRecorder.visible:
	case <-time.After(750 * time.Millisecond):
		t.Fatal("first visible text was withheld until another upstream event")
	}

	_, err = io.WriteString(writer, "data: [DONE]\n\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	select {
	case relayErr := <-resultCh:
		require.Nil(t, relayErr)
	case <-time.After(5 * time.Second):
		t.Fatal("stream handler did not finish")
	}
	body := recorder.Body.String()
	requireOrderedSubstrings(t, body, `"role":"assistant"`, `"reasoning_content":"thinking"`, `"content":"first"`, "[DONE]")
	require.Equal(t, 1, strings.Count(body, `"content":"first"`))
	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestKimiChatStreamTerminalUsageAndExtensions(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	for _, includeUsage := range []bool{false, true} {
		t.Run(fmt.Sprintf("include_usage=%v", includeUsage), func(t *testing.T) {
			body := strings.Join([]string{
				`data: {"id":"kimi-1","vendor":{"large":9007199254740993},"choices":[{"index":0,"delta":{"role":"assistant","content":""},"vendor_choice":"kept"}]}`,
				`data: {"id":"kimi-1","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop","internal_content":[{"token_ids":[23],"logprobs":[-9999]}],"vendor_choice":"terminal"}]}`,
				`data: {"id":"kimi-1","choices":[],"usage":{"prompt_tokens":80,"completion_tokens":3,"total_tokens":83,"completion_tokens_details":{"reasoning_tokens":2},"prompt_tokens_details":{"cached_tokens":64},"vendor_usage":"kept"}}`,
				`data: [DONE]`, "",
			}, "\n\n")
			c, recorder, response, info := newResponsesChatTestContext(t, body, true)
			info.ChannelType = constant.ChannelTypeOpenAI
			info.UpstreamModelName = "kimi-k3.1-pro"
			info.RelayMode = relayconstant.RelayModeChatCompletions
			info.ShouldIncludeUsage = includeUsage
			usage, relayErr := OaiStreamHandler(c, info, response)
			require.Nil(t, relayErr)
			require.Equal(t, 83, usage.TotalTokens)
			require.Equal(t, 64, usage.PromptTokensDetails.CachedTokens)

			var frames []string
			for line := range strings.SplitSeq(recorder.Body.String(), "\n") {
				if value, ok := strings.CutPrefix(line, "data: "); ok && value != "[DONE]" {
					frames = append(frames, value)
				}
			}
			expected := 3
			if includeUsage {
				expected++
			}
			require.Len(t, frames, expected)
			assert.Contains(t, frames[0], `9007199254740993`)
			assert.Equal(t, "kept", ojson.Get(frames[0], "choices.0.vendor_choice").String())
			assert.Equal(t, "null", ojson.Get(frames[0], "choices.0.finish_reason").Raw)
			assert.Equal(t, "ok", ojson.Get(frames[1], "choices.0.delta.content").String())
			assert.Equal(t, "null", ojson.Get(frames[1], "choices.0.finish_reason").Raw)
			assert.Equal(t, int64(23), ojson.Get(frames[1], "choices.0.internal_content.0.token_ids.0").Int())
			assert.Equal(t, `{}`, ojson.Get(frames[2], "choices.0.delta").Raw)
			assert.Equal(t, "stop", ojson.Get(frames[2], "choices.0.finish_reason").String())
			assert.False(t, ojson.Get(frames[2], "choices.0.internal_content").Exists())
			assert.Equal(t, "terminal", ojson.Get(frames[2], "choices.0.vendor_choice").String())
			for name, want := range map[string]int64{"prompt_tokens": 80, "completion_tokens": 3, "total_tokens": 83, "reasoning_tokens": 2, "cached_tokens": 64} {
				assert.Equal(t, want, ojson.Get(frames[2], "choices.0.usage."+name).Int())
			}
			assert.Equal(t, "kept", ojson.Get(frames[2], "choices.0.usage.vendor_usage").String())
			assert.False(t, ojson.Get(frames[2], "usage").Exists())
			if includeUsage {
				assert.Equal(t, `[]`, ojson.Get(frames[3], "choices").Raw)
				assert.Equal(t, int64(83), ojson.Get(frames[3], "usage.total_tokens").Int())
			}
			assert.Equal(t, 1, strings.Count(recorder.Body.String(), "[DONE]"))
		})
	}
}

func TestKimiChatStreamDoesNotInventPerChoiceUsage(t *testing.T) {
	for _, test := range []struct {
		name   string
		frames []string
		want   []int64
	}{
		{"multiple candidates aggregate only", []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"},{"index":1,"delta":{},"finish_reason":"stop"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":80,"completion_tokens":6,"total_tokens":86}}`,
		}, nil},
		{"provider candidate counts", []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop","usage":{"prompt_tokens":80,"completion_tokens":2,"total_tokens":82}},{"index":1,"delta":{},"finish_reason":"stop","usage":{"prompt_tokens":80,"completion_tokens":4,"total_tokens":84}}]}`,
			`{"choices":[],"usage":{"prompt_tokens":80,"completion_tokens":6,"total_tokens":86}}`,
		}, []int64{82, 84}},
		{"missing usage", []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, recorder, _, info := newResponsesChatTestContext(t, "", true)
			info.ShouldIncludeUsage = false
			state := &kimiChatStream{choices: make(map[int]struct{})}
			for _, frame := range test.frames {
				var chunk dto.ChatCompletionsStreamResponse
				require.NoError(t, common.UnmarshalJsonStr(frame, &chunk))
				require.NoError(t, state.forward(c, info, frame, &chunk))
			}
			require.Empty(t, recorder.Body.String())
			require.NoError(t, state.finish(c, info))
			frame := strings.TrimSpace(strings.TrimPrefix(recorder.Body.String(), "data: "))
			if test.want == nil {
				assert.NotContains(t, frame, `"usage"`)
				return
			}
			for i, expected := range test.want {
				assert.Equal(t, expected, ojson.Get(frame, fmt.Sprintf("choices.%d.usage.total_tokens", i)).Int())
			}
		})
	}
}
