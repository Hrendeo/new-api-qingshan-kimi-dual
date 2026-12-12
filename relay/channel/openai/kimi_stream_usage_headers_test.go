package openai

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiProtocolDefaultCachedTokens(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const missing = `{"prompt_tokens":22,"completion_tokens":2,"total_tokens":24}`
	const measured = `{"prompt_tokens":22,"completion_tokens":2,"total_tokens":24,"cached_tokens":12}`
	const invalid = `{"prompt_tokens":22,"total_tokens":24,"cached_tokens":-1}`
	for _, tc := range []struct {
		name                      string
		channel                   int
		stream                    bool
		first, last, want, source string
	}{
		{"sync default", 11, false, "", missing, "0", "protocol-default"},
		{"stream default", 11, true, "", missing, "0", "protocol-default"},
		{"other channel sync", 9, false, "", missing, "", ""},
		{"other channel stream", 9, true, "", missing, "", ""},
		{"sync upstream measured", 11, false, "", measured, "12", ""},
		{"stream late measurement", 11, true, missing, measured, "12", ""},
		{"sync malformed", 11, false, "", invalid, "", ""},
		{"previous invalid forbids default", 11, true, invalid, missing, "", ""},
		{"incomplete final", 11, true, "", `{"prompt_tokens":22}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":%s}`, tc.last)
			if tc.stream {
				body = ""
				if tc.first != "" {
					body = fmt.Sprintf("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}],\"usage\":%s}\n\n", tc.first)
				}
				body += fmt.Sprintf("data: {\"choices\":[],\"usage\":%s}\n\ndata: [DONE]\n\n", tc.last)
			}
			c, recorder, upstream, info := newResponsesChatTestContext(t, body, tc.stream)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeSub2API, tc.channel, "kimi-k3.1-pro"
			info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, true
			if tc.stream {
				_, relayErr := OaiStreamHandler(c, info, upstream)
				if tc.channel == 11 && tc.want == "" {
					require.NotNil(t, relayErr)
					require.Equal(t, http.StatusBadGateway, relayErr.StatusCode)
					require.False(t, c.Writer.Written())
					return
				}
				require.Nil(t, relayErr)
			} else {
				_, relayErr := OpenaiHandler(c, info, upstream)
				require.Nil(t, relayErr)
			}
			require.Equal(t, tc.want, recorder.Result().Header.Get(kimiCachedUsageHeader))
			require.Equal(t, tc.source, recorder.Result().Header.Get(kimiCachedSourceHeader))
			if !tc.stream && tc.source != "" {
				for _, path := range []string{"usage.cached_tokens", "usage.prompt_tokens_details.cached_tokens"} {
					require.Equal(t, "0", ojson.Get(recorder.Body.String(), path).Raw)
				}
			}
		})
	}
}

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

func TestKimiSingleTerminalChoiceUsageSettlement(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const terminal = "data: " + `{"choices":[{"index":0,"delta":{},"finish_reason":"stop","usage":{"prompt_tokens":82,"completion_tokens":3,"total_tokens":85,"cached_tokens":17}}]}` + "\n\n"
	const aggregate = "data: " + `{"choices":[],"usage":{"prompt_tokens":82,"completion_tokens":8,"total_tokens":90,"cached_tokens":17}}` + "\n\n"
	for _, tc := range []struct {
		name, tail    string
		n, completion int
		localEstimate bool
	}{
		{"choice only", "", 1, 3, false},
		{"aggregate wins", aggregate, 1, 8, false},
		{"only one of two requested choices", "", 2, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := terminal + tc.tail + "data: [DONE]\n\n"
			c, recorder, upstream, info := newResponsesChatTestContext(t, body, true)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeSub2API, 11, "kimi-k3.1-pro"
			info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, true
			info.Request = &dto.GeneralOpenAIRequest{N: &tc.n}
			usage, relayErr := OaiStreamHandler(c, info, upstream)
			require.Nil(t, relayErr)
			require.Equal(t, tc.localEstimate, common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens))
			if tc.localEstimate {
				return
			}
			require.Equal(t, 82, usage.PromptTokens)
			require.Equal(t, 17, usage.PromptTokensDetails.CachedTokens)
			require.Equal(t, tc.completion, usage.CompletionTokens)
			require.Equal(t, 82+tc.completion, usage.TotalTokens)
			require.Equal(t, "82", recorder.Header().Get(kimiPromptUsageHeader))
			require.Equal(t, "17", recorder.Header().Get(kimiCachedUsageHeader))
			require.Contains(t, recorder.Body.String(), `"choices":[]`)
		})
	}
}

func TestKimiConfiguredDefaultStreamReleasesOnMeasurement(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "9, 11, 128")
	require.False(t, helper.KimiChannelRequiresUsageHeaders(1))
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

func TestKimiChatWithInitialMeasurementsStreamsBeforeFinalUsage(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	_, _, upstream, info := newResponsesChatTestContext(t, "", true)
	info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeNewAPI, 11, "kimi-k3.1-pro"
	info.RelayMode = relayconstant.RelayModeChatCompletions
	info.ReadKimiPromptCacheBody([]byte(`{"stream":true,"stream_options":{"include_usage":true}}`))
	upstream.Header.Set(kimiPromptUsageHeader, "22")
	upstream.Header.Set(kimiCachedUsageHeader, "7")
	reader, producer := io.Pipe()
	upstream.Body = reader
	done := make(chan *types.NewAPIError, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := gin.CreateTestContext(w)
		c.Request = r
		_, err := OaiStreamHandler(c, info, upstream)
		done <- err
	}))
	defer server.Close()
	defer producer.Close()
	go func() {
		_, _ = io.WriteString(producer, "data: "+`{"choices":[{"index":0,"delta":{"content":"hello"}}]}`+"\n\n")
	}()
	client := server.Client()
	client.Timeout = 5 * time.Second
	resp, err := client.Get(server.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	body := bufio.NewReader(resp.Body)
	require.Equal(t, "22", resp.Header.Get(kimiPromptUsageHeader))
	require.Equal(t, "7", resp.Header.Get(kimiCachedUsageHeader))
	for {
		line, err := body.ReadString('\n')
		require.NoError(t, err)
		if strings.Contains(line, `"content":"hello"`) {
			break
		}
	}
	_, err = io.WriteString(producer, "data: "+`{"choices":[],"usage":{"prompt_tokens":22,"completion_tokens":1,"total_tokens":23,"cached_tokens":7}}`+"\n\ndata: [DONE]\n\n")
	require.NoError(t, err)
	end, err := io.ReadAll(body)
	require.NoError(t, err)
	require.Contains(t, string(end), `"prompt_tokens":22`)
	require.Contains(t, string(end), `"cached_tokens":7`)
	require.Contains(t, string(end), "[DONE]")
	require.Nil(t, <-done)
}

func TestKimiSingleChoiceCacheCounters(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	const candidate = `{"prompt_tokens":2644,"completion_tokens":3,"total_tokens":2647,"cached_tokens":128,"prompt_tokens_details":{"cache_write_tokens":2304,"cache_write_tokens_details":{"ttl_5m_tokens":0,"ttl_1h_tokens":2304}}}`
	const summary = `{"prompt_tokens":2644,"completion_tokens":5,"total_tokens":2649,"completion_tokens_details":{"reasoning_tokens":1}}`
	for _, tc := range []struct {
		name                         string
		stream, include, withSummary bool
	}{
		{"plain choice only", false, false, false},
		{"plain totals", false, false, true},
		{"stream totals", true, true, true},
		{"stream hidden totals", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"},"usage":` + candidate + `}]}`
			if tc.stream {
				body = "data: " + strings.Replace(body, `"message"`, `"delta"`, 1) + "\n\ndata: " + `{"choices":[],"usage":` + summary + `}` + "\n\ndata: [DONE]\n\n"
			} else if tc.withSummary {
				body = strings.TrimSuffix(body, "}") + `,"usage":` + summary + `}`
			}
			c, recorder, upstream, info := newResponsesChatTestContext(t, body, tc.stream)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeSub2API, 11, "kimi-k3.1-pro"
			info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, tc.include
			info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`))
			handler := OpenaiHandler
			if tc.stream {
				handler = OaiStreamHandler
			}
			usage, relayErr := handler(c, info, upstream)
			require.Nil(t, relayErr)
			require.Equal(t, 128, usage.PromptTokensDetails.CachedTokens)
			require.Equal(t, 2304, usage.PromptTokensDetails.CacheCreationTokensTotal())
			require.Equal(t, 2644, usage.PromptTokens)
			if tc.withSummary {
				require.Equal(t, 5, usage.CompletionTokens)
				require.Equal(t, 2649, usage.TotalTokens)
				require.Equal(t, 1, usage.CompletionTokenDetails.ReasoningTokens)
			}
			headers := recorder.Result().Header
			require.Equal(t, "128", headers.Get(kimiCachedUsageHeader))
			require.Equal(t, "2304", headers.Get(mshCacheWrite1h))
			require.Equal(t, "0", headers.Get(mshCacheWrite5m))
			response := recorder.Body.String()
			if tc.stream {
				require.Equal(t, tc.include, strings.Contains(response, `"choices":[]`))
				if !tc.include {
					return
				}
				for line := range strings.SplitSeq(response, "\n") {
					if strings.Contains(line, `"choices":[]`) {
						response = strings.TrimPrefix(line, "data: ")
					}
				}
			}
			require.Equal(t, "128", ojson.Get(response, "usage.cached_tokens").Raw)
			require.Equal(t, "2304", ojson.Get(response, "usage.prompt_tokens_details.cache_write_tokens").Raw)
			require.Equal(t, "2304", ojson.Get(response, "usage.prompt_tokens_details.cache_write_tokens_details.ttl_1h_tokens").Raw)
		})
	}
}

func TestKimiRejectInconsistentChoiceCache(t *testing.T) {
	const candidate = `{"prompt_tokens":100,"completion_tokens":3,"cached_tokens":30,"cache_write_tokens":60}`
	for _, tc := range []struct{ name, aggregate, choice string }{
		{"explicit zero", `{"prompt_tokens":100,"cached_tokens":0,"cache_write_tokens":0}`, candidate},
		{"prompt mismatch", `{"prompt_tokens":101}`, candidate},
		{"read exceeds input", `{"prompt_tokens":100}`, `{"prompt_tokens":100,"cached_tokens":101}`},
		{"read plus write exceeds input", `{"prompt_tokens":100,"cached_tokens":50}`, `{"prompt_tokens":100,"cache_write_tokens":60}`},
		{"conflicting aliases", `{"prompt_tokens":100}`, `{"prompt_tokens":100,"cached_tokens":30,"prompt_tokens_details":{"cached_tokens":31}}`},
		{"negative", `{"prompt_tokens":100}`, `{"prompt_tokens":100,"cache_write_tokens":-1}`},
		{"tiers exceed input", `null`, `{"prompt_tokens":100,"completion_tokens":3,"cache_creation":{"ephemeral_5m_input_tokens":101}}`},
		{"tiers disagree with total", `{"prompt_tokens":100}`, `{"prompt_tokens":100,"cache_write_tokens":90,"cache_creation":{"ephemeral_5m_input_tokens":40,"ephemeral_1h_input_tokens":45}}`},
		{"wrong total", `null`, `{"prompt_tokens":100,"completion_tokens":3,"total_tokens":110}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Nil(t, kimiCandidateUsage(ojson.Parse(tc.aggregate), ojson.Parse(tc.choice)))
		})
	}
}

func TestKimiPlainChoiceCacheRespectsAggregate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		n      int
		fields string
	}{
		{"explicit zero", 1, `,"cached_tokens":0,"cache_write_tokens":0`},
		{"one of two requested choices", 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"},"usage":{"prompt_tokens":100,"completion_tokens":3,"cached_tokens":30,"cache_write_tokens":60}}],"usage":{"prompt_tokens":100,"completion_tokens":3,"total_tokens":103` + tc.fields + `}}`
			c, _, upstream, info := newResponsesChatTestContext(t, body, false)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeMoonshot, 11, "kimi-k3.1-pro"
			info.RelayMode = relayconstant.RelayModeChatCompletions
			info.Request = &dto.GeneralOpenAIRequest{N: &tc.n}
			usage, relayErr := OpenaiHandler(c, info, upstream)
			require.Nil(t, relayErr)
			require.Zero(t, usage.PromptTokensDetails.CachedTokens)
			require.Zero(t, usage.PromptTokensDetails.CacheCreationTokensTotal())
		})
	}
}
