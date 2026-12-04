package relay

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel/sub2api"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type kimiPairTestAdaptor struct {
	sub2api.Adaptor
	t                *testing.T
	calls            int
	failSecond       bool
	cancelAfterFirst context.CancelFunc
}

func (a *kimiPairTestAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (any, error) {
	raw, err := io.ReadAll(body)
	require.NoError(a.t, err)
	require.Equal(a.t, int64(1), ojson.GetBytes(raw, "n").Int())
	a.calls++
	if a.failSecond && a.calls == 2 {
		return &http.Response{StatusCode: 503, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"type":"server_error","message":"unavailable"}}`))}, nil
	}
	h := make(http.Header)
	h.Set("X-Msh-Usage-Prompt-Tokens", "5")
	h.Set("X-Msh-Usage-Cached-Tokens", "0")
	usage := `{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6,"prompt_tokens_details":{"cached_tokens":0},"completion_tokens_details":{"reasoning_tokens":0}}`
	result := fmt.Sprintf(`{"id":"id%d","object":"chat.completion","created":%d,"model":"kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","content":"answer%d"},"finish_reason":"stop"}],"usage":%s}`, a.calls, a.calls, a.calls, usage)
	if info.IsStream {
		h.Set("Content-Type", "text/event-stream")
		head := fmt.Sprintf(`{"id":"id%d","object":"chat.completion.chunk","created":%d,"model":"kimi-k3.1-pro",`, a.calls, a.calls)
		result = "data: " + head + `"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n" +
			"data: " + head + fmt.Sprintf(`"choices":[{"index":0,"delta":{"content":"answer%d"},"finish_reason":null}]}`, a.calls) + "\n\n" +
			"data: " + head + `"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
			"data: " + head + `"choices":[],"usage":` + usage + "}\n\ndata: [DONE]\n\n"
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(result))}, nil
}

func (a *kimiPairTestAdaptor) DoResponse(c *gin.Context, r *http.Response, info *relaycommon.RelayInfo) (any, *types.NewAPIError) {
	u, e := a.Adaptor.DoResponse(c, r, info)
	if e == nil {
		require.Equal(a.t, 5, u.(*dto.Usage).PromptTokens)
		if a.cancelAfterFirst != nil {
			a.cancelAfterFirst()
		}
	}
	// This transport fixture has no account. The billing suite tests measured
	// usage settlement with a database.
	return &dto.Usage{}, e
}

func TestKimiCandidatePairThroughAdaptor(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []struct {
		name                          string
		stream, summary, fail, cancel bool
	}{
		{"json", false, false, false, false}, {"sse", true, true, false, false}, {"sse-no-summary", true, false, false, false},
		{"second-error", true, true, true, false}, {"cancelled", false, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil).WithContext(ctx)
			n := 1
			req := &dto.GeneralOpenAIRequest{Model: "kimi-k3.1-pro", N: &n}
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: req.Model}, RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions, IsStream: tc.stream, ShouldIncludeUsage: tc.summary, Request: req, StartTime: time.Now()}
			info.PriceData.FreeModel = true
			a := &kimiPairTestAdaptor{t: t, failSecond: tc.fail}
			a.Init(info)
			if tc.cancel {
				a.cancelAfterFirst = cancel
			}
			body, closer, e := relaycommon.NewOutboundJSONBody([]byte(fmt.Sprintf(`{"n":1,"stream":%t}`, tc.stream)))
			require.NoError(t, e)
			defer closer.Close()
			apiErr := kimiCandidatePair(c, info, a, req, body)
			if tc.fail || tc.cancel {
				require.NotNil(t, apiErr)
				require.True(t, types.IsSkipRetryError(apiErr))
				require.Empty(t, w.Body.String())
				if tc.cancel {
					require.Equal(t, 1, a.calls)
				}
				return
			}
			require.Nil(t, apiErr)
			require.Equal(t, 2, a.calls)
			require.Equal(t, "10", w.Header().Get("X-Msh-Usage-Prompt-Tokens"))
			wire := w.Body.String()
			if tc.stream {
				require.Equal(t, 1, strings.Count(wire, "data: [DONE]"))
				require.Equal(t, 2, strings.Count(wire, `"finish_reason":"stop"`))
				require.Contains(t, wire, `"index":1`)
				require.NotContains(t, wire, `"id":"id2"`)
				require.Equal(t, tc.summary, strings.Contains(wire, `"choices":[]`))
				require.Contains(t, w.Header().Get("Content-Type"), "text/event-stream")
				if tc.summary {
					require.Contains(t, wire, `"prompt_tokens":10`)
				}
			} else {
				require.Equal(t, "answer1", ojson.Get(wire, "choices.0.message.content").String())
				require.Equal(t, "answer2", ojson.Get(wire, "choices.1.message.content").String())
				require.Equal(t, int64(10), ojson.Get(wire, "usage.prompt_tokens").Int())
			}
		})
	}
}

func TestKimiCandidateCacheTrailerHeaders(t *testing.T) {
	p := [2]http.Header{make(http.Header), make(http.Header)}
	out := make(http.Header)
	p[0].Set(http.TrailerPrefix+"Msh-Usage-Cache-Write-Tokens-1h", "7")
	p[1].Set("Msh-Usage-Cache-Write-Tokens-1h", "3")
	p[0].Set("Msh-Usage-Cache-Write-Tokens-5m", "0")
	setKimiPairHeaders(out, p)
	require.Equal(t, "10", out.Get("Msh-Usage-Cache-Write-Tokens-1h"))
	require.Empty(t, out.Get("Msh-Usage-Cache-Write-Tokens-5m"))
}
