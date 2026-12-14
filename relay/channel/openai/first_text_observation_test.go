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
	t.Run("native", func(t *testing.T) { checkKimiFirstText(t, false) })
	t.Run("sidecar", func(t *testing.T) { checkKimiFirstText(t, true) })
}

func checkKimiFirstText(t *testing.T, sidecar bool) {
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
	info.ShouldIncludeUsage = false
	if sidecar {
		t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
		t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
		t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11,19,20")
		info.OriginModelName = "kimi-k3.1-pro"
		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
		common.SetContextKey(c, constant.ContextKeyChannelId, 19)
		common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
		info.InitChannelMeta(c)
		info.ReadKimiPromptCacheBody([]byte(`{"stream":true}`))
		require.True(t, info.KimiSidecarRealtime(""))
	}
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
				`data: {"id":"kimi-1","choices":[],"usage":{"prompt_tokens":80,"completion_tokens":3,"total_tokens":83,"completion_tokens_details":{"reasoning_tokens":2},"cached_tokens":64,"vendor_usage":"kept"}}`,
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
			if includeUsage {
				assert.Equal(t, "80", recorder.Header().Get("X-Msh-Usage-Prompt-Tokens"))
				assert.Equal(t, "64", recorder.Header().Get("X-Msh-Usage-Cached-Tokens"))
			}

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
			assert.Equal(t, "64", ojson.Get(frames[2], "choices.0.usage.prompt_tokens_details.cached_tokens").Raw)
			assert.False(t, ojson.Get(frames[2], "usage").Exists())
			if includeUsage {
				assert.Equal(t, `[]`, ojson.Get(frames[3], "choices").Raw)
				assert.Equal(t, int64(83), ojson.Get(frames[3], "usage.total_tokens").Int())
			}
			assert.Equal(t, 1, strings.Count(recorder.Body.String(), "[DONE]"))
		})
	}
}

func TestKimiDisabledThinkingFiltersClientResponseAfterMetering(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const usage = `{"prompt_tokens":40,"completion_tokens":12,"total_tokens":52,"completion_tokens_details":{"reasoning_tokens":8}}`
	const msg = `{"role":"assistant","content":"answer","reasoning":"private","reasoning_details":[{"text":"private"}],"reasoning_content":"private","tool_calls":[{"index":0,"id":"upstream","type":"function","function":{"name":"lookup","arguments":"{}"}}]}`
	for _, stream := range []bool{false, true} {
		for _, thinking := range []string{"enabled", "disabled"} {
			t.Run(fmt.Sprintf("stream=%t/%s", stream, thinking), func(t *testing.T) {
				body := `{"choices":[{"index":0,"message":` + msg + `,"internal_content":[{"token_ids":[987654321]}],"finish_reason":"tool_calls"}],"usage":` + usage + `}`
				if stream {
					// The first increment carries valid native reasoning annotations.
					// The mixed terminal frame has no probabilities or token-to-field alignment.
					body = "data: " + `{"choices":[{"index":0,"delta":{"reasoning_content":"think"},"internal_content":[{"token_ids":[39964],"logprobs":[-0.75]}]}]}` + "\n\n" +
						"data: " + `{"choices":[{"index":0,"delta":` + msg + `,"internal_content":[{"token_ids":[987654321]}],"finish_reason":"tool_calls"}]}` + "\n\n" +
						"data: " + `{"choices":[],"usage":` + usage + `}` + "\n\ndata: [DONE]\n\n"
				}
				c, recorder, response, info := newResponsesChatTestContext(t, body, stream)
				info.ChannelType = constant.ChannelTypeOpenAI
				info.UpstreamModelName = "kimi-k3.1-pro"
				info.RelayMode = relayconstant.RelayModeChatCompletions
				info.Request = &dto.GeneralOpenAIRequest{THINKING: []byte(`{"type":"` + thinking + `"}`)}
				handler := OpenaiHandler
				if stream {
					handler = OaiStreamHandler
				}
				used, apiErr := handler(c, info, response)
				require.Nil(t, apiErr)
				require.Equal(t, 52, used.TotalTokens)
				require.Equal(t, 8, used.CompletionTokenDetails.ReasoningTokens)
				out := recorder.Body.String()
				require.Contains(t, out, "answer")
				require.Contains(t, out, "lookup")
				if thinking == "disabled" {
					require.NotContains(t, out, "private")
					require.NotContains(t, out, "987654321")
					require.NotContains(t, out, "39964")
				} else {
					require.Contains(t, out, "private")
					if stream {
						require.Contains(t, out, `"token_ids":[39964]`)
						require.Contains(t, out, `"logprobs":[-0.75]`)
						require.NotContains(t, out, "987654321")
					} else {
						require.Contains(t, out, "987654321")
					}
				}
			})
		}
	}
}

func TestKimiDisabledThinkingPreservesVisibleStreamLogprobs(t *testing.T) {
	const scores = `[{"token":"Hi","bytes":[72,105],"logprob":-0.08,"top_logprobs":[{"token":"Hi","bytes":[72,105],"logprob":-0.08}]}]`
	const mixed = `{"choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"hidden","content":"Hi"},"logprobs":{"reasoning_content":[{"token":"hidden"}],"content":` + scores + `},"finish_reason":null}]}`
	for _, requested := range []bool{false, true} {
		t.Run(fmt.Sprint(requested), func(t *testing.T) {
			c, recorder, _, info := newResponsesChatTestContext(t, "", true)
			info.Request = &dto.GeneralOpenAIRequest{THINKING: []byte(`{"type":"disabled"}`), LogProbs: &requested}
			state := &kimiChatStream{choices: make(map[int]struct{}), internalThinkingType: "disabled"}
			var chunk dto.ChatCompletionsStreamResponse
			require.NoError(t, common.UnmarshalJsonStr(mixed, &chunk))
			require.NoError(t, state.forward(c, info, mixed, &chunk))
			wire := recorder.Body.String()
			require.NotContains(t, wire, "hidden")
			visible := false
			for _, line := range strings.Split(wire, "\n") {
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				choice := ojson.Get(strings.TrimPrefix(line, "data: "), "choices.0")
				p := choice.Get("logprobs")
				if choice.Get("delta.content").String() == "Hi" {
					visible = true
					if requested {
						require.JSONEq(t, scores, p.Get("content").Raw)
						continue
					}
				}
				require.False(t, p.Exists())
			}
			require.True(t, visible)
		})
	}
}

func TestKimiChatStreamDoesNotInventPerChoiceUsage(t *testing.T) {
	for _, test := range []struct {
		name   string
		n      int
		frames []string
		want   []int64
	}{
		{"multiple candidates aggregate only", 2, []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"},{"index":1,"delta":{},"finish_reason":"stop"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":80,"completion_tokens":6,"total_tokens":86}}`,
		}, nil},
		{"requested multiple but only one observed", 2, []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":80,"completion_tokens":6,"total_tokens":86}}`,
		}, nil},
		{"provider candidate counts", 2, []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop","usage":{"prompt_tokens":80,"completion_tokens":2,"total_tokens":82}},{"index":1,"delta":{},"finish_reason":"stop","usage":{"prompt_tokens":80,"completion_tokens":4,"total_tokens":84}}]}`,
			`{"choices":[],"usage":{"prompt_tokens":80,"completion_tokens":6,"total_tokens":86}}`,
		}, []int64{82, 84}},
		{"missing usage", 1, []string{
			`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, recorder, _, info := newResponsesChatTestContext(t, "", true)
			info.ShouldIncludeUsage = false
			info.Request = &dto.GeneralOpenAIRequest{N: &test.n}
			state := &kimiChatStream{choices: make(map[int]struct{})}
			for _, frame := range test.frames {
				var chunk dto.ChatCompletionsStreamResponse
				require.NoError(t, common.UnmarshalJsonStr(frame, &chunk))
				require.NoError(t, state.forward(c, info, frame, &chunk))
			}
			openings := recorder.Body.String()
			require.NotContains(t, openings, `"usage"`)
			require.Equal(t, len(state.choices), strings.Count(openings, `"role":"assistant"`))
			require.NoError(t, state.finish(c, info))
			seen := make(map[int64]bool)
			for line := range strings.SplitSeq(strings.TrimPrefix(recorder.Body.String(), openings), "\n") {
				frame, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				choices := ojson.Get(frame, "choices").Array()
				require.Len(t, choices, 1)
				index := choices[0].Get("index").Int()
				require.False(t, seen[index])
				seen[index] = true
				require.Equal(t, "stop", choices[0].Get("finish_reason").String())
				require.False(t, ojson.Get(frame, "usage").Exists())
				if test.want == nil {
					assert.False(t, choices[0].Get("usage").Exists())
				} else {
					require.GreaterOrEqual(t, index, int64(0))
					require.Less(t, index, int64(len(test.want)))
					assert.Equal(t, test.want[index], choices[0].Get("usage.total_tokens").Int())
				}
			}
			require.Len(t, seen, len(state.choices))
		})
	}
}

func TestCompleteKimiChatUsageDetails(t *testing.T) {
	usage, err := completeKimiChatUsageDetails([]byte(`{"prompt_tokens":80,"completion_tokens":3,"total_tokens":83,"vendor_usage":"kept"}`))
	require.NoError(t, err)
	require.Equal(t, "0", ojson.GetBytes(usage, "prompt_tokens_details.cached_tokens").Raw)
	require.Equal(t, "0", ojson.GetBytes(usage, "completion_tokens_details.reasoning_tokens").Raw)
	require.Equal(t, "kept", ojson.GetBytes(usage, "vendor_usage").String())

	usage, err = completeKimiChatUsageDetails([]byte(`{"prompt_tokens":80,"completion_tokens":3,"total_tokens":83,"prompt_tokens_details":{"cached_tokens":12},"completion_tokens_details":{"reasoning_tokens":2}}`))
	require.NoError(t, err)
	require.Equal(t, int64(12), ojson.GetBytes(usage, "prompt_tokens_details.cached_tokens").Int())
	require.Equal(t, int64(2), ojson.GetBytes(usage, "completion_tokens_details.reasoning_tokens").Int())

	usage, err = completeKimiChatUsageDetails([]byte(`{"prompt_tokens":80,"completion_tokens":3,"total_tokens":83,"prompt_tokens_details":{"cache_write_tokens":50}}`))
	require.NoError(t, err)
	require.False(t, ojson.GetBytes(usage, "prompt_tokens_details.cached_tokens").Exists())
}

func TestKimiStopSequenceFiltersAcrossChunks(t *testing.T) {
	state := &kimiChatStream{
		stopSequences: []string{"STOPWORD", "終止"},
		stopPending:   make(map[int]string), stopMatched: make(map[int]bool),
	}
	first, matched := state.filterStopContent(0, "hello STOP", false)
	require.False(t, matched)
	second, matched := state.filterStopContent(0, "WORD world", false)
	require.True(t, matched)
	assert.Equal(t, "hello ", first+second)
	_, matched = state.filterStopContent(0, " ignored", true)
	require.True(t, matched)

	state = &kimiChatStream{stopSequences: []string{"STOPWORD"}, stopPending: make(map[int]string), stopMatched: make(map[int]bool)}
	partial, matched := state.filterStopContent(0, "hello ST", false)
	require.False(t, matched)
	last, matched := state.filterStopContent(0, "ill here", true)
	require.False(t, matched)
	assert.Equal(t, "hello STill here", partial+last)

	request := &dto.GeneralOpenAIRequest{Stop: []any{"STOPWORD", ""}}
	assert.Equal(t, []string{"STOPWORD"}, kimiRequestStopSequences(request))
}

func TestKimiToolIDsContinueHistoryWithoutChangingRequests(t *testing.T) {
	for _, test := range []struct {
		name    string
		history string
		want    []string
	}{
		{"new conversation", `[]`, []string{"weather_0", "time_1"}},
		{"compacted cross function history", `[{"role":"assistant","tool_calls":[{"id":"weather_2","type":"function","function":{"name":"weather","arguments":"{}"}},{"id":"weather_1","type":"function","function":{"name":"weather","arguments":"{}"}}]},{"role":"tool","tool_call_id":"weather_2","content":"ok"}]`, []string{"weather_3", "time_4"}},
		{"tool result and malformed suffixes", `[{"role":"tool","tool_call_id":"another_8","content":"ok"},{"role":"tool","tool_call_id":"wrong_-10","content":"ok"},{"role":"tool","tool_call_id":"wrong_12x","content":"ok"}]`, []string{"weather_9", "time_10"}},
		{"large suffix does not overflow", `[{"role":"tool","tool_call_id":"another_18446744073709551615","content":"ok"}]`, []string{"weather_18446744073709551616", "time_18446744073709551617"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `{"id":"kimi-tool","model":"kimi-k3.1-pro","vendor":{"large":9007199254740993},"choices":[{"index":0,"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call-a","type":"function","function":{"name":"weather","arguments":"{\"city\":\"BJ\"}"},"vendor":"kept"},{"id":"call-b","type":"function","function":{"name":"time","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16}}`
			c, recorder, response, info := newResponsesChatTestContext(t, body, false)
			info.ChannelType = constant.ChannelTypeOpenAI
			info.UpstreamModelName = "kimi-k3.1-pro"
			info.RelayMode = relayconstant.RelayModeChatCompletions
			request := &dto.GeneralOpenAIRequest{}
			require.NoError(t, common.UnmarshalJsonStr(`{"messages":`+test.history+`}`, request))
			info.Request = request
			before, err := common.Marshal(request)
			require.NoError(t, err)
			usage, relayErr := OpenaiHandler(c, info, response)
			require.Nil(t, relayErr)
			assert.Equal(t, 16, usage.TotalTokens)
			result := recorder.Body.String()
			for i, want := range test.want {
				assert.Equal(t, want, ojson.Get(result, fmt.Sprintf("choices.0.message.tool_calls.%d.id", i)).String())
			}
			assert.Contains(t, result, `9007199254740993`)
			assert.Equal(t, "kept", ojson.Get(result, "choices.0.message.tool_calls.0.vendor").String())
			assert.Equal(t, `{"city":"BJ"}`, ojson.Get(result, "choices.0.message.tool_calls.0.function.arguments").String())
			after, err := common.Marshal(request)
			require.NoError(t, err)
			assert.Equal(t, before, after)
		})
	}
}

func TestKimiStreamToolIDsAssembleNamesKeepIndexesAndArguments(t *testing.T) {
	frames := []string{
		`{"choices":[{"index":0,"delta":{"role":"assistant","content":"ready","tool_calls":[{"index":0,"id":"call-a","type":"function","function":{"name":"get_","arguments":""},"vendor":{"large":9007199254740993}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"call-b","type":"function","function":{"name":"get_time","arguments":""}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"function":{"arguments":"{}"}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"weather","arguments":"{\"city\":"}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call-a","function":{"arguments":"\"BJ\"}"}}]}}]}`,
		`{"choices":[{"index":1,"delta":{"tool_calls":[{"index":0,"id":"call-c","type":"function","function":{"name":"ping","arguments":""}}]}}]}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"},{"index":1,"delta":{},"finish_reason":"tool_calls"}]}`,
	}
	c, recorder, _, info := newResponsesChatTestContext(t, "", true)
	info.ShouldIncludeUsage = false
	request := &dto.GeneralOpenAIRequest{}
	require.NoError(t, common.UnmarshalJsonStr(`{"messages":[{"role":"tool","tool_call_id":"old_2","content":"ok"}]}`, request))
	info.Request = request
	state := &kimiChatStream{choices: make(map[int]struct{})}
	for i, frame := range frames {
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(frame, &chunk))
		require.NoError(t, state.forward(c, info, frame, &chunk))
		if i == 0 {
			assert.Contains(t, recorder.Body.String(), `"content":"ready"`)
			assert.NotContains(t, recorder.Body.String(), `"tool_calls"`)
		}
	}
	require.NoError(t, state.finish(c, info))
	ids := map[[2]int]string{{0, 0}: "get_weather_3", {0, 1}: "get_time_4", {1, 0}: "ping_5"}
	arguments := make(map[[2]int]string)
	names := make(map[[2]int]string)
	counts := make(map[[2]int]int)
	for line := range strings.SplitSeq(recorder.Body.String(), "\n") {
		frame, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		for _, choice := range ojson.Get(frame, "choices").Array() {
			choiceIndex := int(choice.Get("index").Int())
			for _, call := range choice.Get("delta.tool_calls").Array() {
				key := [2]int{choiceIndex, int(call.Get("index").Int())}
				if counts[key] == 0 {
					assert.Equal(t, ids[key], call.Get("id").String())
					assert.Equal(t, "", call.Get("function.arguments").String())
				} else {
					assert.False(t, call.Get("id").Exists())
					assert.False(t, call.Get("type").Exists())
					assert.False(t, call.Get("function.name").Exists())
				}
				arguments[key] += call.Get("function.arguments").String()
				names[key] += call.Get("function.name").String()
				counts[key]++
			}
		}
	}
	assert.Equal(t, map[[2]int]string{{0, 0}: `{"city":"BJ"}`, {0, 1}: `{}`, {1, 0}: ""}, arguments)
	assert.Equal(t, map[[2]int]string{{0, 0}: "get_weather", {0, 1}: "get_time", {1, 0}: "ping"}, names)
	assert.Equal(t, map[[2]int]int{{0, 0}: 3, {0, 1}: 2, {1, 0}: 1}, counts)
	assert.Contains(t, recorder.Body.String(), `9007199254740993`)
}

func TestNonKimiToolIDsStayUpstreamIDs(t *testing.T) {
	body := `{"id":"tool","model":"gpt-test","choices":[{"index":0,"message":{"role":"assistant","tool_calls":[{"id":"call-original","type":"function","function":{"name":"weather","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16}}`
	c, recorder, response, info := newResponsesChatTestContext(t, body, false)
	_, relayErr := OpenaiHandler(c, info, response)
	require.Nil(t, relayErr)
	assert.Equal(t, "call-original", ojson.Get(recorder.Body.String(), "choices.0.message.tool_calls.0.id").String())
}

func TestKimiStreamKeepsMetadataAndRemovesEmptyToolContent(t *testing.T) {
	frames := []string{
		`{"id":"chatcmpl-upstream","object":"chat.completion.chunk","created":123,"model":"kimi-k3.1-pro","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`,
		`{"id":"chatcmpl-upstream","created":124,"choices":[{"index":0,"delta":{"content":"","reasoning_content":"think"}}]}`,
		`{"id":"chatcmpl-upstream","created":125,"choices":[{"index":0,"delta":{"content":"","tool_calls":[{"index":0,"id":"call-a","type":"function","function":{"name":"weather","arguments":"{}"}}]}}]}`,
		`{"id":"chatcmpl-upstream","created":126,"choices":[{"index":0,"delta":{"role":"assistant","content":"","function_call":null}}]}`,
		`{"id":"chatcmpl-upstream","created":127,"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		`{"id":"chatcmpl-upstream","created":128,"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`,
	}
	c, recorder, _, info := newResponsesChatTestContext(t, "", true)
	info.ShouldIncludeUsage = true
	state := &kimiChatStream{choices: make(map[int]struct{})}
	for _, frame := range frames {
		var chunk dto.ChatCompletionsStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(frame, &chunk))
		require.NoError(t, state.forward(c, info, frame, &chunk))
	}
	require.NoError(t, state.finish(c, info))
	var emitted []ojson.Result
	for line := range strings.SplitSeq(recorder.Body.String(), "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			emitted = append(emitted, ojson.Parse(data))
		}
	}
	require.Len(t, emitted, 7)
	id := emitted[0].Get("id").String()
	require.Regexp(t, `^chatcmpl-[0-9a-f]{24}$`, id)
	for _, frame := range emitted {
		require.Equal(t, id, frame.Get("id").String())
		require.Equal(t, int64(123), frame.Get("created").Int())
		require.Equal(t, "kimi-k3.1-pro", frame.Get("model").String())
	}
	require.False(t, emitted[1].Get("choices.0.delta.content").Exists())
	require.False(t, emitted[1].Get("choices.0.delta.role").Exists())
	require.False(t, emitted[2].Get("choices.0.delta.content").Exists())
	require.Equal(t, "", emitted[2].Get("choices.0.delta.reasoning_content").String())
	require.True(t, emitted[2].Get("choices.0.delta.reasoning_content").Exists())
	require.Equal(t, "", emitted[3].Get("choices.0.delta.tool_calls.0.function.arguments").String())
	require.Equal(t, "{}", emitted[4].Get("choices.0.delta.tool_calls.0.function.arguments").String())
}
