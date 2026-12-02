package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiStreamMeasuredUsageOnWire(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const delta = "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\n"
	const measured = "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":82,\"cached_tokens\":7,\"total_tokens\":83,\"completion_tokens\":1}}\n\n"
	const done = "data: [DONE]\n\n"
	for _, tc := range []struct {
		name, body              string
		headers                 http.Header
		summary                 bool
		prompt, cached, trailer string
	}{
		{"default late usage", delta + measured + done, nil, false, "", "", "7"},
		{"early usage before first frame", measured + delta, nil, false, "82", "7", ""},
		{"buffered measured usage", delta + measured + done, nil, true, "82", "7", ""},
		{"interrupted without measurement", delta, nil, true, "", "", ""},
		{"upstream headers survive interruption", delta, http.Header{kimiPromptUsageHeader: {"82"}, kimiCachedUsageHeader: {"7"}}, false, "82", "7", ""},
		{"invalid and duplicate counters", delta, http.Header{kimiPromptUsageHeader: {"-1"}, kimiCachedUsageHeader: {"7", "5"}}, false, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, upstream, info := newResponsesChatTestContext(t, tc.body, true)
			info.ChannelType, info.UpstreamModelName = constant.ChannelTypeOpenAI, "kimi-k3.1-pro"
			info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, tc.summary
			for k, v := range tc.headers {
				upstream.Header[k] = v
			}
			result := make(chan error, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c, _ := gin.CreateTestContext(w)
				c.Request = r
				_, err := OaiStreamHandler(c, info, upstream)
				if err != nil {
					result <- err
				} else {
					result <- nil
				}
			}))
			defer server.Close()
			resp, err := server.Client().Get(server.URL)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, tc.prompt, resp.Header.Get(kimiPromptUsageHeader))
			require.Equal(t, tc.cached, resp.Header.Get(kimiCachedUsageHeader))
			_, err = io.Copy(io.Discard, resp.Body)
			require.NoError(t, err)
			require.Equal(t, tc.trailer, resp.Trailer.Get(kimiCachedUsageHeader))
			if tc.trailer != "" {
				require.Equal(t, "82", resp.Trailer.Get(kimiPromptUsageHeader))
			}
			require.NoError(t, <-result)
		})
	}
}
