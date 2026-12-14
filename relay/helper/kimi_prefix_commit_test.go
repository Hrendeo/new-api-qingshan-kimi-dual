package helper

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiPrefixOnlySuccessfulAttemptCommits(t *testing.T) {
	var commits atomic.Int32
	ticket := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/count":
			fmt.Fprintf(w, `{"source":%q,"revision":%q,"reference_input_tokens":530,"gateway_cache":{"source":%q,"ttl":"5m","ticket":%q,"read":0,"write_5m":512,"write_1h":0}}`, KimiReferenceSource, KimiReferenceRevision, prefixSource, ticket)
		case "/commit":
			if string(b) != `{"ticket":"`+ticket+`"}` {
				w.WriteHeader(422)
				return
			}
			commits.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for _, sc := range []string{"cancel", "detached_cancel", "failed", "retry", "no_terminal", "timeout", "stream_error", "status", "success"} {
		t.Run(sc, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			reqctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c.Request = httptest.NewRequest("POST", "/", nil).WithContext(reqctx)
			st := relaycommon.NewStreamStatus()
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 23}, StreamStatus: st}
			local := &localRequest{ttl: "5m", channel: info.ChannelMeta}
			ctx := context.WithValue(reqctx, localKey{}, local)
			n := NewKimiReferenceCounter(server.URL+"/count")(ctx, io.NopCloser(strings.NewReader("{}")), 2)
			require.Equal(t, 530, n)
			require.True(t, PublishPrefix(c, info, ctx, n))
			require.Equal(t, "512", c.Writer.Header().Get("Msh-Usage-Cache-Write-Tokens-5m"))
			require.Zero(t, commits.Load())
			if sc == "status" {
				c.Writer.WriteHeader(429)
			}
			c.Writer.WriteHeaderNow()
			if sc != "no_terminal" {
				st.MarkCompleted()
			}
			switch sc {
			case "retry":
				info.ChannelMeta = &relaycommon.ChannelMeta{ChannelId: 23}
			case "detached_cancel":
				defer ContinueTextStreamAfterDisconnect(c)()
				cancel()
				require.NoError(t, c.Request.Context().Err())
			case "cancel":
				cancel()
			case "failed":
				st.MarkFailed("failed", "error", 500)
			case "timeout":
				st.SetEndReason(relaycommon.StreamEndReasonTimeout, nil)
			case "stream_error":
				st.RecordError("write error")
			}
			st.SetEndReason(relaycommon.StreamEndReasonDone, nil)
			require.Equal(t, sc == "success", CommitKimiPrefix(c, info))
			require.False(t, CommitKimiPrefix(c, info))
		})
	}
	require.EqualValues(t, 1, commits.Load())
}
