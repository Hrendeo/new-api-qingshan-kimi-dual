package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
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

func TestKimiConfiguredDefaultStreamReleasesOnMeasurement(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "9, 11, 128")
	require.False(t, kimiChannelRequiresUsageHeaders(1))
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	_, _, upstream, info := newResponsesChatTestContext(t, "", true)
	info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeOpenAI, 11, "kimi-k3.1-pro"
	info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, false
	reader, producer := io.Pipe()
	upstream.Body = reader
	done := make(chan *types.NewAPIError, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := gin.CreateTestContext(w)
		c.Request = r
		_, relayErr := OaiStreamHandler(c, info, upstream)
		done <- relayErr
	}))
	defer server.Close()
	defer producer.Close()
	response := make(chan *http.Response, 1)
	go func() {
		resp, _ := server.Client().Get(server.URL)
		response <- resp
	}()
	_, err := io.WriteString(producer, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\n")
	require.NoError(t, err)
	_, err = io.WriteString(producer, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\",\"usage\":{\"prompt_tokens\":22,\"cached_tokens\":0}}]}\n\n")
	require.NoError(t, err)
	var resp *http.Response
	select {
	case resp = <-response:
	case <-time.After(2 * time.Second):
		t.Fatal("client did not receive the measured initial headers until the stream ended")
	}
	require.NotNil(t, resp)
	defer resp.Body.Close()
	require.Equal(t, "22", resp.Header.Get(kimiPromptUsageHeader))
	require.Equal(t, "0", resp.Header.Get(kimiCachedUsageHeader))
	_, err = io.WriteString(producer, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":22,\"cached_tokens\":0,\"completion_tokens\":1,\"total_tokens\":23}}\n\ndata: [DONE]\n\n")
	require.NoError(t, err)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(raw), `"content":"hello"`))
	require.NotContains(t, string(raw), `"choices":[]`)
	require.Contains(t, string(raw), "[DONE]")
	require.Nil(t, <-done)
}

func TestKimiConfiguredStreamRejectsInterruptedResponseBeforeMeasurement(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	c, recorder, upstream, info := newResponsesChatTestContext(t, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"}}]}\n\n", true)
	info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeOpenAI, 11, "kimi-k3.1-pro"
	info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, false
	_, relayErr := OaiStreamHandler(c, info, upstream)
	require.NotNil(t, relayErr)
	require.Equal(t, http.StatusBadGateway, relayErr.StatusCode)
	require.True(t, types.IsSkipRetryError(relayErr))
	require.False(t, c.Writer.Written())
	require.Empty(t, recorder.Body.String())
	require.Empty(t, recorder.Header().Get(kimiPromptUsageHeader))
	require.Empty(t, recorder.Header().Get(kimiCachedUsageHeader))
}
