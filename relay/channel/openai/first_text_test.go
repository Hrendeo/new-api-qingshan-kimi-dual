package openai

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type firstTextRecorder struct {
	*httptest.ResponseRecorder
	visible chan struct{}
	once    sync.Once
}

func TestOaiStreamUsageVisibilityPreservesChoices(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const usageJSON = `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10},"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}}`
	for _, tc := range []struct {
		name         string
		choices      string
		intermediate bool
	}{
		{"usage only", `[]`, false},
		{"stop", `[{"index":0,"delta":{},"finish_reason":"stop"}]`, false},
		{"tool", `[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}]`, false},
		{"intermediate content", `[{"index":0,"delta":{"content":"with usage"}}]`, true},
	} {
		for _, includeUsage := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/include_usage=%v", tc.name, includeUsage), func(t *testing.T) {
				body := "data: " + `{"id":"chat-1","choices":` + tc.choices + `,"usage":` + usageJSON + "}\n\n"
				if tc.intermediate {
					body += "data: " + `{"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n"
				}
				body += "data: [DONE]\n\n"
				c, recorder, response, info := newResponsesChatTestContext(t, body, true)
				info.RelayMode = relayconstant.RelayModeChatCompletions
				info.ShouldIncludeUsage = includeUsage
				usage, relayErr := OaiStreamHandler(c, info, response)
				require.Nil(t, relayErr)
				require.NotNil(t, usage)
				assert.Equal(t, 81, usage.TotalTokens)
				assert.Equal(t, 10, usage.PromptTokensDetails.CachedTokens)
				require.NotNil(t, usage.CacheCreation)
				assert.Zero(t, usage.CacheCreation.Ephemeral1hInputTokens)
				output := recorder.Body.String()
				assert.Equal(t, 1, strings.Count(output, "[DONE]"))
				if tc.choices != `[]` {
					assert.Contains(t, output, `"choices":`+tc.choices)
				}
				if !includeUsage {
					assert.NotContains(t, output, `"usage"`)
					return
				}
				var clientUsage *dto.Usage
				for line := range strings.SplitSeq(output, "\n") {
					data, ok := strings.CutPrefix(line, "data: ")
					if !ok || data == "[DONE]" {
						continue
					}
					var chunk dto.ChatCompletionsStreamResponse
					require.NoError(t, common.UnmarshalJsonStr(data, &chunk))
					if chunk.Usage != nil {
						clientUsage = chunk.Usage
					}
				}
				require.NotNil(t, clientUsage)
				require.NotNil(t, clientUsage.CacheCreation)
				assert.Equal(t, 10, clientUsage.PromptTokensDetails.CachedTokens)
				assert.Contains(t, output, `"ephemeral_5m_input_tokens":0`)
				assert.Contains(t, output, `"ephemeral_1h_input_tokens":0`)
			})
		}
	}
}

func (r *firstTextRecorder) Flush() {
	r.ResponseRecorder.Flush()
	if strings.Contains(r.Body.String(), `"content":"first"`) {
		r.once.Do(func() { close(r.visible) })
	}
}

func TestOaiStreamFirstTextBeforeNextEvent(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const role = `{"choices":[{"delta":{"role":"assistant"}}]}`
	const first = `{"choices":[{"delta":{"content":"first"}}]}`
	const stop = `{"choices":[{"delta":{},"finish_reason":"stop"}]}`
	const usageFrame = `{"choices":[],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}}`
	const usageWithContentFrame = `{"choices":[{"delta":{"content":"final"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5}}`
	const done = "data: [DONE]\n\n"

	for _, tc := range []struct {
		name          string
		tail          string
		includeUsage  bool
		terminalUsage bool
		finalContent  bool
	}{
		{"usage requested", "data: " + stop + "\n\ndata: " + usageFrame + "\n\n" + done, true, true, false},
		{"usage hidden", "data: " + stop + "\n\ndata: " + usageFrame + "\n\n" + done, false, true, false},
		{"usage hidden from final content chunk", "data: " + usageWithContentFrame + "\n\n" + done, false, true, true},
		{"text is last chunk", done, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original, rr, resp, info := newResponsesChatTestContext(t, "", true)
			rec := &firstTextRecorder{ResponseRecorder: rr, visible: make(chan struct{})}
			c, _ := gin.CreateTestContext(rec)
			c.Request = original.Request
			info.RelayMode = relayconstant.RelayModeChatCompletions
			info.ShouldIncludeUsage = tc.includeUsage
			reader, writer := io.Pipe()
			resp.Body = reader
			type result struct {
				total  int
				failed bool
			}
			resultCh := make(chan result, 1)
			go func() {
				usage, err := OaiStreamHandler(c, info, resp)
				out := result{failed: err != nil}
				if usage != nil {
					out.total = usage.TotalTokens
				}
				resultCh <- out
			}()
			defer writer.Close()
			_, err := fmt.Fprintf(writer, "data: %s\n\ndata: %s\n\n", role, first)
			require.NoError(t, err)
			early := false
			select {
			case <-rec.visible:
				early = true
			case <-time.After(750 * time.Millisecond):
			}
			_, err = io.WriteString(writer, tc.tail)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			var got result
			select {
			case got = <-resultCh:
			case <-time.After(5 * time.Second):
				t.Fatal("stream handler did not finish")
			}
			require.True(t, early, "first text was withheld until another upstream event")
			require.False(t, got.failed)
			body := rr.Body.String()
			requireOrderedSubstrings(t, body, role, first, "[DONE]")
			require.Equal(t, 1, strings.Count(body, first))
			require.Equal(t, 1, strings.Count(body, "[DONE]"))
			require.Equal(t, http.StatusOK, rr.Code)
			if tc.terminalUsage {
				require.Equal(t, 5, got.total)
				if tc.includeUsage {
					require.Contains(t, body, usageFrame)
				} else {
					require.NotContains(t, body, `"usage"`)
				}
				if !tc.finalContent {
					require.Equal(t, 1, strings.Count(body, stop))
				}
			}
			if tc.finalContent {
				require.Contains(t, body, `"content":"final"`)
				require.Equal(t, 1, strings.Count(body, `"finish_reason":"stop"`))
			}
		})
	}
}
