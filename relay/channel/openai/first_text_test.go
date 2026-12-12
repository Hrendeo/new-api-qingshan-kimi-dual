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

	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type firstTextRecorder struct {
	*httptest.ResponseRecorder
	visible chan struct{}
	flushed chan string
	once    sync.Once
}

func (r *firstTextRecorder) Flush() {
	r.ResponseRecorder.Flush()
	body := r.Body.String()
	select {
	case r.flushed <- body:
	default:
	}
	if strings.Contains(body, `"content":"first"`) {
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
	const done = "data: [DONE]\n\n"

	for _, tc := range []struct {
		name          string
		tail          string
		includeUsage  bool
		terminalUsage bool
	}{
		{"usage requested", "data: " + stop + "\n\ndata: " + usageFrame + "\n\n" + done, true, true},
		{"usage hidden", "data: " + stop + "\n\ndata: " + usageFrame + "\n\n" + done, false, true},
		{"text is last chunk", done, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original, rr, resp, info := newResponsesChatTestContext(t, "", true)
			rec := &firstTextRecorder{ResponseRecorder: rr, visible: make(chan struct{}), flushed: make(chan string, 32)}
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
				require.Equal(t, tc.includeUsage, strings.Contains(body, usageFrame))
				require.Equal(t, 1, strings.Count(body, stop))
			}
		})
	}
}

func TestOaiChatStreamForwardsEveryFrameBeforeNextEvent(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })

	original, rr, resp, info := newResponsesChatTestContext(t, "", true)
	rec := &firstTextRecorder{ResponseRecorder: rr, visible: make(chan struct{}), flushed: make(chan string, 32)}
	c, _ := gin.CreateTestContext(rec)
	c.Request = original.Request
	info.RelayMode = relayconstant.RelayModeChatCompletions
	info.ShouldIncludeUsage = false
	reader, writer := io.Pipe()
	resp.Body = reader
	resultCh := make(chan *types.NewAPIError, 1)
	go func() {
		_, err := OaiStreamHandler(c, info, resp)
		resultCh <- err
	}()
	defer writer.Close()

	frames := []struct {
		data string
		want string
	}{
		{`{"choices":[{"delta":{"role":"assistant"}}]}`, `"role":"assistant"`},
		{`{"choices":[{"delta":{"content":"part-one"}}]}`, `"content":"part-one"`},
		{`{"choices":[{"delta":{"content":"part-two"}}]}`, `"content":"part-two"`},
		{`{"choices":[{"delta":{"reasoning_content":"reasoning"}}]}`, `"reasoning_content":"reasoning"`},
		{`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{"}}]}}]}`, `"name":"lookup"`},
		{`{"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5},"vendor_extension":"kept"}`, `"finish_reason":"stop"`},
	}
	for _, frame := range frames {
		_, err := fmt.Fprintf(writer, "data: %s\n\n", frame.data)
		require.NoError(t, err)
		select {
		case body := <-rec.flushed:
			require.Contains(t, body, frame.want, "frame was not flushed before the next upstream event")
		case <-time.After(time.Second):
			t.Fatalf("frame %s was not flushed before the next upstream event", frame.want)
		}
	}
	_, err := io.WriteString(writer, "data: [DONE]\n\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	select {
	case streamErr := <-resultCh:
		require.Nil(t, streamErr)
	case <-time.After(5 * time.Second):
		t.Fatal("stream handler did not finish")
	}
	body := rr.Body.String()
	require.Contains(t, body, `"vendor_extension":"kept"`)
	require.NotContains(t, body, `"usage"`)
	require.Equal(t, 1, strings.Count(body, "[DONE]"))
}
