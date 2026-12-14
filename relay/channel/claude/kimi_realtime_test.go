package claude

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type kimiRealtimeMessageRecorder struct {
	*httptest.ResponseRecorder
	flushed chan string
}

func (w *kimiRealtimeMessageRecorder) Flush() {
	w.ResponseRecorder.Flush()
	select {
	case w.flushed <- w.Body.String():
	default:
	}
}

func TestKimiSidecarMessagesRealtimeReasoningAndInitialUsage(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	w := &kimiRealtimeMessageRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan string, 20)}
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
	c.Set(common.RequestIdKey, "r78-messages-test")
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
	common.SetContextKey(c, constant.ContextKeyChannelId, 19)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
	info := &relaycommon.RelayInfo{OriginModelName: "kimi-k3.1-pro", IsStream: true, DisablePing: true, RelayMode: relayconstant.RelayModeChatCompletions, RelayFormat: types.RelayFormatClaude}
	info.InitChannelMeta(c)
	info.ReadKimiPromptCacheBody([]byte(`{"system":[{"text":"x","type":"text","cache_control":{"ttl":"1h"}}]}`))
	require.True(t, info.IsKimiSidecarChannel())
	reader, writer := io.Pipe()
	resp := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: reader}
	finished := make(chan error, 1)
	go func() {
		_, e := ClaudeStreamHandler(c, resp, info)
		if e != nil {
			finished <- e
		} else {
			finished <- nil
		}
	}()
	defer writer.Close()
	_, err := fmt.Fprint(writer, "data: "+`{"type":"message_start","message":{"id":"m1","type":"message","role":"assistant","model":"kimi-k3.1-pro","content":[],"usage":{"input_tokens":80,"cache_read_input_tokens":10,"cache_creation_input_tokens":0,"output_tokens":0}}}`+"\n\n"+
		"data: "+`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"first reasoning"}}`+"\n\n")
	require.NoError(t, err)
	delivered := false
	deadline := time.NewTimer(750 * time.Millisecond)
	defer deadline.Stop()
	for !delivered {
		select {
		case text := <-w.flushed:
			delivered = strings.Contains(text, "first reasoning")
		case <-deadline.C:
			t.Fatal("reasoning waited for message_stop")
		}
	}
	_, err = fmt.Fprint(writer, "data: "+`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`+"\n\n"+"data: "+`{"type":"message_stop"}`+"\n\n")
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	select {
	case e := <-finished:
		require.NoError(t, e)
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not finish")
	}
	require.Equal(t, "realtime", w.Result().Header.Get("X-Kimi-Stream-Mode"))
	require.Equal(t, "90", w.Result().Header.Get("X-Msh-Usage-Prompt-Tokens"))
	require.Equal(t, "10", w.Result().Header.Get("X-Msh-Usage-Cached-Tokens"))
	require.Equal(t, "0", w.Result().Header.Get("Msh-Usage-Cache-Write-Tokens-5m"))
	require.Equal(t, "0", w.Result().Header.Get("Msh-Usage-Cache-Write-Tokens-1h"))
	require.Contains(t, w.Body.String(), `"output_tokens":2`)
}
