package openai

import (
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type r78ResponsesRecorder struct {
	*httptest.ResponseRecorder
	flushed chan string
}

func (w *r78ResponsesRecorder) Flush() {
	w.ResponseRecorder.Flush()
	select {
	case w.flushed <- w.Body.String():
	default:
	}
}

func TestKimiSidecarRealtimeResponsesNoWaitForTerminal(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "")
	t.Setenv("KIMI_REFERENCE_COUNT_URL", "")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	for _, bridge := range []bool{false, true} {
		t.Run(fmt.Sprint("bridge=", bridge), func(t *testing.T) {
			_, w, resp, info := newResponsesChatTestContext(t, "", true)
			output := &r78ResponsesRecorder{ResponseRecorder: w, flushed: make(chan string, 20)}
			c, _ := gin.CreateTestContext(output)
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			c.Set(common.RequestIdKey, "r78-responses-test")
			info.OriginModelName = "kimi-k3.1-pro"
			info.RelayMode, info.RelayFormat = relayconstant.RelayModeResponses, types.RelayFormatOpenAIResponses
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
			common.SetContextKey(c, constant.ContextKeyChannelId, 19)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
			info.InitChannelMeta(c)
			info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`))
			require.True(t, info.KimiSidecarRealtime("buffered"))
			reader, writer := io.Pipe()
			resp.Body = reader
			defer writer.Close()
			finished := make(chan error, 1)
			go func() {
				if bridge {
					info.FinalRequestRelayFormat = types.RelayFormatOpenAI
					_, e := OaiChatToResponsesStreamHandler(c, info, resp)
					if e != nil {
						finished <- e
					} else {
						finished <- nil
					}
				} else {
					_, e := OaiResponsesStreamHandler(c, info, resp)
					if e != nil {
						finished <- e
					} else {
						finished <- nil
					}
				}
			}()
			first := `{"type":"response.reasoning_summary_text.delta","delta":"first reasoning"}`
			last := `{"type":"response.completed","response":{"id":"r78","status":"completed","usage":{"input_tokens":80,"output_tokens":1,"total_tokens":81,"input_tokens_details":{"cached_tokens":0,"cache_write_tokens":0}}}}`
			marker := "first reasoning"
			if bridge {
				first = `{"id":"r78","model":"kimi-k3.1-pro","choices":[{"index":0,"delta":{"content":"first text"}}]}`
				last = `{"id":"r78","model":"kimi-k3.1-pro","choices":[],"usage":{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":0,"cache_write_tokens":0}}}`
				marker = "first text"
			}
			_, err := fmt.Fprintf(writer, "data: %s\n\n", first)
			require.NoError(t, err)
			deadline := time.NewTimer(750 * time.Millisecond)
			defer deadline.Stop()
			delivered := false
			for !delivered {
				select {
				case text := <-output.flushed:
					delivered = strings.Contains(text, marker)
				case <-deadline.C:
					t.Fatal("live delta waited for final usage")
				}
			}
			if bridge {
				_, err = fmt.Fprint(writer, "data: {\"id\":\"r78\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
				require.NoError(t, err)
			}
			_, err = fmt.Fprintf(writer, "data: %s\n\ndata: [DONE]\n\n", last)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			select {
			case err := <-finished:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("stream did not finish")
			}
			require.Equal(t, "realtime", w.Result().Header.Get("X-Kimi-Stream-Mode"))
			require.Empty(t, w.Result().Header.Get(kimiPromptUsageHeader))
			require.Equal(t, "80", w.Result().Trailer.Get(kimiPromptUsageHeader))
			require.Equal(t, "0", w.Result().Trailer.Get(kimiCachedUsageHeader))
			require.Equal(t, "0", w.Result().Trailer.Get(mshCacheWrite1h))
			require.Equal(t, "0", w.Result().Trailer.Get(mshCacheWrite5m))
			terminalFound := false
			for line := range strings.SplitSeq(w.Body.String(), "\n") {
				raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if ojson.Get(raw, "type").String() == "response.completed" {
					terminalFound = true
					require.JSONEq(t, ojson.Get(raw, "response.usage").Raw, ojson.Get(raw, "usage").Raw)
					require.EqualValues(t, 80, ojson.Get(raw, "usage.input_tokens").Int())
				}
			}
			require.True(t, terminalFound, w.Body.String())
		})
	}
}
