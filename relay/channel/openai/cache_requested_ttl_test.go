package openai

import (
	"encoding/json"
	"fmt"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"net/http"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

func TestKimiCompleteNativeWriteCountsSupplyMissingAggregate(t *testing.T) {
	for _, tc := range []struct {
		name, details string
		want          int
	}{
		{"complete", `{"ttl_5m_tokens":20,"ttl_1h_tokens":12}`, 32},
		{"reported zero tier", `{"ttl_5m_tokens":0,"ttl_1h_tokens":12}`, 12},
		{"partial", `{"ttl_5m_tokens":20}`, 0},
		{"other tier", `{"ttl_5m_tokens":20,"ttl_1h_tokens":12,"ttl_12h_tokens":7}`, 0},
		{"over input", `{"ttl_5m_tokens":90,"ttl_1h_tokens":90}`, 0},
	} {
		for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatOpenAIResponses} {
			t.Run(tc.name+string(format), func(t *testing.T) {
				count, details, mode := "prompt_tokens", "prompt_tokens_details", relayconstant.RelayModeChatCompletions
				if format == types.RelayFormatOpenAIResponses {
					count, details, mode = "input_tokens", "input_tokens_details", relayconstant.RelayModeResponses
				}
				raw := fmt.Sprintf(`{"%s":100,"%s":{"cache_write_tokens_details":%s}}`, count, details, tc.details)
				var u dto.Usage
				require.NoError(t, json.Unmarshal([]byte(raw), &u))
				info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: format, RelayMode: mode}
				body := normalizeKimiResponseUsage(info, nil, &u, []byte(`{"usage":`+raw+"}"), "usage")
				value := ojson.GetBytes(body, "usage."+details+".cache_write_tokens")
				require.Equal(t, tc.want > 0, value.Exists())
				require.Equal(t, tc.want, int(value.Int()))
				d := &u.PromptTokensDetails
				if format == types.RelayFormatOpenAIResponses {
					d = u.InputTokensDetails
				}
				require.Equal(t, tc.want, d.CacheCreationTokensTotal())
			})
		}
	}
}

func TestKimiMeasuredHeaderWritesSupplyAggregate(t *testing.T) {
	for _, tc := range []struct {
		name, five, hour string
		read, want       int
	}{
		{"native headers", "0", "64", 16, 64},
		{"partial headers", "", "64", 16, 0},
		{"reads overlap writes", "0", "64", 64, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatOpenAI}
			raw := []byte(fmt.Sprintf(`{"usage":{"prompt_tokens":100,"prompt_tokens_details":{"cached_tokens":%d}}}`, tc.read))
			h := http.Header{}
			for key, value := range map[string]string{mshCacheWrite5m: tc.five, mshCacheWrite1h: tc.hour} {
				if value != "" {
					h.Set(key, value)
				}
			}
			u := dto.Usage{PromptTokens: 100}
			got := normalizeKimiResponseUsage(info, h, &u, raw, "usage")
			count := ojson.GetBytes(got, "usage.prompt_tokens_details.cache_write_tokens")
			require.Equal(t, tc.want > 0, count.Exists(), string(got))
			require.Equal(t, tc.want, int(count.Int()))
			require.Equal(t, tc.want, u.PromptTokensDetails.CacheWriteTokens)
		})
	}
}

func TestKimiChatStreamWriteTTLOnCandidateAndSummary(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []struct {
		name, ttl, upstream1h, source string
		want5m, want1h                int
		summary                       bool
	}{
		{"five minute candidate and summary", "5m", "", "requested_ttl", 384, 0, true},
		{"one hour candidate only", "1h", "", "requested_ttl", 0, 384, false},
		{"upstream split overrides request", "5m", "384", "upstream_split_total", 0, 384, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"prompt_tokens":493,"completion_tokens":5,"total_tokens":498,"prompt_tokens_details":{"cached_tokens":0,"cache_write_tokens":384}}`
			body := "data: " + `{"choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop","usage":` + raw + `}]}` + "\n\n"
			if tc.summary {
				body += "data: " + `{"choices":[],"usage":` + raw + `}` + "\n\n"
			}
			body += "data: [DONE]\n\n"
			c, recorder, upstream, info := newResponsesChatTestContext(t, body, true)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeSub2API, 11, "kimi-k3.1-pro"
			info.RelayMode, info.ShouldIncludeUsage = relayconstant.RelayModeChatCompletions, true
			info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"` + tc.ttl + `"}}`))
			if tc.upstream1h != "" {
				upstream.Header.Set(mshCacheWrite1h, tc.upstream1h)
			}
			upstream.Header.Set(kimiPromptUsageHeader, "493")
			upstream.Header.Set(kimiCachedUsageHeader, "0")
			usage, relayErr := OaiStreamHandler(c, info, upstream)
			require.Nil(t, relayErr)
			require.Equal(t, 384, usage.PromptTokensDetails.CacheCreationTokensTotal())
			split, ok := usage.ReportedCacheCreation()
			require.True(t, ok)
			require.Equal(t, tc.want5m, split.Ephemeral5mInputTokens)
			require.Equal(t, tc.want1h, split.Ephemeral1hInputTokens)
			headers := recorder.Result().Header
			require.Equal(t, tc.ttl, headers.Get("X-Prompt-Cache-Requested-TTL"))
			require.Equal(t, fmt.Sprint(tc.want5m), headers.Get(mshCacheWrite5m))
			require.Equal(t, fmt.Sprint(tc.want1h), headers.Get(mshCacheWrite1h))
			count := 0
			for line := range strings.SplitSeq(recorder.Body.String(), "\n") {
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				for _, path := range []string{"usage", "choices.0.usage"} {
					u := ojson.Get(data, path)
					if !u.IsObject() {
						continue
					}
					count++
					require.Equal(t, tc.ttl, u.Get("prompt_cache_requested_ttl").String())
					require.Equal(t, tc.source, u.Get("cache_creation.source").String())
					require.Equal(t, fmt.Sprint(tc.want5m), u.Get("cache_creation.ephemeral_5m_input_tokens").Raw)
					require.Equal(t, fmt.Sprint(tc.want1h), u.Get("cache_creation.ephemeral_1h_input_tokens").Raw)
				}
			}
			require.Equal(t, 2, count)
		})
	}
}

func TestKimiChatNativeWriteTierPresence(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []struct{ name, details, want5, want1 string }{
		{"explicit zeros", `"cache_write_tokens_details":{"ttl_5m_tokens":0,"ttl_1h_tokens":0}`, "0", "0"},
		{"one hour with explicit five minute zero", `"cache_write_tokens_details":{"ttl_5m_tokens":0,"ttl_1h_tokens":32}`, "0", "32"},
		{"one measured zero", `"cache_write_tokens_details":{"ttl_5m_tokens":0}`, "0", ""},
		{"sidecar five minute", `"cache_write_tokens":32,"ephemeral_5m_input_tokens":32,"ephemeral_1h_input_tokens":0`, "32", "0"},
		{"sidecar one hour", `"cache_write_tokens":32,"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":32`, "0", "32"},
		{"sidecar reported zeroes", `"cache_write_tokens":0,"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0`, "0", "0"},
		{"conflicting aliases", `"cache_write_tokens":32,"ephemeral_5m_input_tokens":32,"cache_write_tokens_details":{"ttl_5m_tokens":0,"ttl_1h_tokens":32}`, "", ""},
		{"unreported", `"cached_tokens":0`, "", ""},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", tc.name, stream), func(t *testing.T) {
				u := `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{` + tc.details + `}}`
				raw := `{"model":"kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":` + u + `}`
				if stream {
					raw = "data: " + `{"choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop","usage":` + u + `}]}` + "\n\ndata: [DONE]\n\n"
				}
				c, w, resp, info := newResponsesChatTestContext(t, raw, stream)
				info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeNewAPI, 11, "kimi-k3.1-pro"
				info.RelayMode, info.RelayFormat = relayconstant.RelayModeChatCompletions, types.RelayFormatOpenAI
				info.PromptCacheRequestedTTL = "1h"
				var payload []byte
				path := "usage.cache_creation."
				if stream {
					_, relayErr := OaiStreamHandler(c, info, resp)
					require.Nil(t, relayErr)
					for line := range strings.SplitSeq(w.Body.String(), "\n") {
						if frame, ok := strings.CutPrefix(line, "data: "); ok && ojson.Get(frame, "choices.0.usage").IsObject() {
							payload = []byte(frame)
						}
					}
					require.NotEmpty(t, payload)
					path = "choices.0." + path
				} else {
					_, relayErr := OpenaiHandler(c, info, resp)
					require.Nil(t, relayErr)
					payload = w.Body.Bytes()
				}
				require.Equal(t, tc.want5, w.Result().Header.Get(mshCacheWrite5m))
				require.Equal(t, tc.want1, w.Result().Header.Get(mshCacheWrite1h))
				require.Equal(t, tc.want5, ojson.GetBytes(payload, path+"ephemeral_5m_input_tokens").Raw)
				require.Equal(t, tc.want1, ojson.GetBytes(payload, path+"ephemeral_1h_input_tokens").Raw)
			})
		}
	}
}

func TestKimiSidecarMeasuredInitialHeaders(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "true")
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11,20")
	t.Setenv("KIMI_REFERENCE_COUNT_URL", "")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	const chatUsage = `{"prompt_tokens":5762,"completion_tokens":1,"total_tokens":5763,"prompt_tokens_details":{"cached_tokens":0,"cache_write_tokens":5632}}`
	const chatStream = "data: " + `{"choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop","usage":` + chatUsage + `}]}` + "\n\ndata: [DONE]\n\n"
	const responses = `{"id":"resp_1","model":"kimi-k3.1-pro","status":"completed","usage":{"input_tokens":5762,"output_tokens":1,"total_tokens":5763,"input_tokens_details":{"cached_tokens":0,"cache_write_tokens":5632}}}`
	for _, route := range []string{"chat", "responses", "responses-stream", "responses-via-chat"} {
		t.Run(route, func(t *testing.T) {
			body := chatStream
			if route == "responses" {
				body = responses
			} else if route == "responses-stream" {
				body = "data: " + `{"type":"response.output_text.delta","delta":"ok"}` + "\n\ndata: " + `{"type":"response.completed","response":` + responses + "}\n\n"
			}
			c, w, resp, info := newResponsesChatTestContext(t, body, route != "responses")
			info.OriginModelName = "kimi-k3.1-pro"
			info.RelayMode = relayconstant.RelayModeChatCompletions
			if route != "chat" {
				c.Request.URL.Path = "/v1/responses"
				info.RelayMode, info.RelayFormat = relayconstant.RelayModeResponses, types.RelayFormatOpenAIResponses
			}
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
			common.SetContextKey(c, constant.ContextKeyChannelId, 19)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
			info.InitChannelMeta(c)
			require.True(t, info.IsKimiSidecarChannel())
			handler := OaiStreamHandler
			switch route {
			case "responses":
				handler = OaiResponsesHandler
			case "responses-stream":
				handler = OaiResponsesStreamHandler
			case "responses-via-chat":
				info.FinalRequestRelayFormat = types.RelayFormatOpenAI
				handler = OaiChatToResponsesStreamHandler
			}
			info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`))
			require.Equal(t, "1h", info.PromptCacheRequestedTTL)
			resp.Header.Set(mshCacheWrite5m, "999")
			resp.Header.Set(mshCacheWrite1h, "0")
			resp.Header.Set(kimiPromptUsageHeader, "999")
			resp.Header.Set(kimiCachedUsageHeader, "999")
			_, relayErr := handler(c, info, resp)
			require.Nil(t, relayErr)
			headers := w.Result().Header
			require.Equal(t, "5762", headers.Get(kimiPromptUsageHeader))
			require.Equal(t, "0", headers.Get(kimiCachedUsageHeader))
			require.Equal(t, "0", headers.Get(mshCacheWrite5m))
			require.Equal(t, "5632", headers.Get(mshCacheWrite1h))
			require.Contains(t, w.Body.String(), `"ephemeral_1h_input_tokens":5632`)
			if route == "chat" {
				require.Contains(t, w.Body.String(), `"ttl_5m_tokens":0`)
				require.Contains(t, w.Body.String(), `"ttl_1h_tokens":5632`)
			}
		})
	}
}

func TestKimiSidecarResponsesPartialHit(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "true")
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []struct {
		ttl, five, hour string
	}{
		{"1h", "0", "1536"}, {"5m", "1536", "0"},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", tc.ttl, stream), func(t *testing.T) {
				body := `{"id":"resp_1","model":"kimi-k3.1-pro","status":"completed","usage":{"input_tokens":18061,"output_tokens":16,"total_tokens":18077,"input_tokens_details":{"cached_tokens":16384,"cache_write_tokens":1536}}}`
				handler := OaiResponsesHandler
				if stream {
					handler = OaiResponsesStreamHandler
					body = "data: " + `{"type":"response.output_text.delta","delta":"ok"}` + "\n\ndata: " + `{"type":"response.completed","response":` + body + "}\n\n"
				}
				c, w, resp, info := newResponsesChatTestContext(t, body, stream)
				c.Request.URL.Path = "/v1/responses"
				info.OriginModelName = "kimi-k3.1-pro"
				info.RelayMode, info.RelayFormat = relayconstant.RelayModeResponses, types.RelayFormatOpenAIResponses
				common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
				common.SetContextKey(c, constant.ContextKeyChannelId, 19)
				common.SetContextKey(c, constant.ContextKeyOriginalModel, info.OriginModelName)
				common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
				info.InitChannelMeta(c)
				info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"` + tc.ttl + `"}}`))
				resp.Header.Set(mshCacheWrite5m, "17920")
				resp.Header.Set(mshCacheWrite1h, "0")
				_, relayErr := handler(c, info, resp)
				require.Nil(t, relayErr)
				h := w.Result().Header
				require.Equal(t, "18061", h.Get(kimiPromptUsageHeader))
				require.Equal(t, "16384", h.Get(kimiCachedUsageHeader))
				require.Equal(t, tc.five, h.Get(mshCacheWrite5m))
				require.Equal(t, tc.hour, h.Get(mshCacheWrite1h))
				require.Contains(t, w.Body.String(), `"ttl_5m_tokens":`+tc.five)
				require.Contains(t, w.Body.String(), `"ttl_1h_tokens":`+tc.hour)
				for _, invalid := range []string{
					`{"input_tokens":18061,"input_tokens_details":{"cached_tokens":16384,"cache_write_tokens":17920}}`,
					`{"input_tokens":18061,"input_tokens_details":{"cached_tokens":16384}}`,
					`{"input_tokens":18061,"cached_tokens":22,"input_tokens_details":{"cached_tokens":16384,"cache_write_tokens":1536}}`,
					`{"input_tokens_details":{"cached_tokens":16384,"cache_write_tokens":1536}}`,
				} {
					split, ok := normalizeKimiCacheWriteSplit(&dto.Usage{}, nil, []byte(`{"usage":`+invalid+`}`), info)
					require.False(t, ok, invalid)
					require.Nil(t, split)
				}
			})
		}
	}
}

func TestNativeKimiResponsesStreamInitialHeaders(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []struct {
		ttl         string
		five, hour  int
		interrupted bool
	}{
		{"5m", 50, 0, false},
		{"1h", 0, 50, false},
		{"1h", 0, 0, true},
	} {
		t.Run(fmt.Sprintf("%s/interrupted=%v", tc.ttl, tc.interrupted), func(t *testing.T) {
			body := "data: " + `{"type":"response.output_text.delta","delta":"hello"}` + "\n\n"
			if !tc.interrupted {
				usage := fmt.Sprintf(`{"input_tokens":80,"output_tokens":1,"total_tokens":81,"input_tokens_details":{"cached_tokens":7,"cache_write_tokens":50},"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":%d}}`, tc.five, tc.hour)
				body += "data: " + `{"type":"response.completed","response":{"model":"kimi-k3.1-pro","status":"completed","usage":` + usage + "}}\n\n"
			}
			c, w, resp, info := newResponsesChatTestContext(t, body, true)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeSub2API, 11, "kimi-k3.1-pro"
			info.RelayMode, info.RelayFormat, info.PromptCacheRequestedTTL = relayconstant.RelayModeResponses, types.RelayFormatOpenAIResponses, tc.ttl
			_, relayErr := OaiResponsesStreamHandler(c, info, resp)
			if tc.interrupted {
				require.NotNil(t, relayErr)
				require.Equal(t, http.StatusBadGateway, relayErr.StatusCode)
				require.Empty(t, w.Body.String())
				return
			}
			require.Nil(t, relayErr)
			headers := w.Result().Header
			require.Equal(t, "80", headers.Get("X-Msh-Usage-Prompt-Tokens"))
			require.Equal(t, "7", headers.Get("X-Msh-Usage-Cached-Tokens"))
			require.Equal(t, fmt.Sprint(tc.five), headers.Get(mshCacheWrite5m))
			require.Equal(t, fmt.Sprint(tc.hour), headers.Get(mshCacheWrite1h))
			require.Contains(t, w.Body.String(), "hello")
			require.Contains(t, w.Body.String(), "response.completed")
		})
	}
}

func TestCacheRequestedTTLInSyncResponse(t *testing.T) {
	const body = `{"id":"chat-1","model":"kimi-k3","object":"chat.completion","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"extra":"passthrough","usage":{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":50}}`
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude} {
		for _, ttl := range []string{"", "1h"} {
			t.Run(string(format)+"/"+ttl, func(t *testing.T) {
				c, recorder, response, info := newResponsesChatTestContext(t, body, false)
				info.RelayFormat = format
				info.PromptCacheRequestedTTL = ttl
				response.Header.Set("Content-Type", "application/json")
				_, relayErr := OpenaiHandler(c, info, response)
				require.Nil(t, relayErr)
				payload := recorder.Body.Bytes()
				marker := ojson.GetBytes(payload, "usage.prompt_cache_requested_ttl")
				require.Equal(t, ttl != "", marker.Exists())
				require.Equal(t, ttl, marker.String())
				require.Zero(t, ojson.GetBytes(payload, "usage.cache_creation.ephemeral_1h_input_tokens").Int())
				if format == types.RelayFormatOpenAI {
					require.Equal(t, "passthrough", ojson.GetBytes(payload, "extra").String())
				}
			})
		}
	}
}

func TestKimiCacheMeasurementsInResponses(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	for _, tc := range []struct {
		name       string
		usage      string
		header     string
		want1h     int64
		wantMarker bool
		wantCached bool
	}{
		{"header only", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":50}}`, "50", 50, true, true},
		{"body only", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":50},"cache_creation":{"ephemeral_1h_input_tokens":50}}`, "", 50, true, true},
		{"body has priority", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50},"cache_creation":{"ephemeral_1h_input_tokens":30}}`, "50", 30, true, false},
		{"top level cache read", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cached_tokens":10}`, "", 0, false, true},
		{"nested legacy measurement", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50},"billing_usage":{"openai_usage":{"claude_cache_creation_1_h_tokens":50}}}`, "", 50, true, false},
		{"write TTL measurement", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_1h_tokens":50}}}`, "", 50, true, false},
		{"invalid negative header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "-5", 0, false, false},
		{"invalid fractional header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "2.5", 0, false, false},
		{"inconsistent header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "60", 0, false, false},
		{"aggregate only", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":50}`, "", 50, true, false},
		{"aggregate only explicit five minute request", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":50}`, "", 0, true, false},
		{"aggregate zero", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":0}`, "", 0, true, false},
		{"aggregate zero and zero header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":0}`, "0", 0, true, false},
		{"nested aggregate zero", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":0}}`, "", 0, true, false},
		{"hit zero write", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":0}}`, "", 0, true, true},
		{"hit explicit zero split", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":0},"cache_creation":{"ephemeral_1h_input_tokens":0}}`, "", 0, true, true},
		{"hit contradictory body", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":0},"cache_creation":{"ephemeral_1h_input_tokens":5}}`, "", 0, false, true},
		{"hit contradictory header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":0},"cache_creation":{"ephemeral_1h_input_tokens":0}}`, "5", 0, false, true},
		{"default cold", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":0,"cache_write_tokens":50}}`, "", 0, true, false},
		{"default omitted read", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "", 0, true, false},
		{"default partial hit", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":50}}`, "", 0, false, true},
		{"hit and partial write", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cached_tokens":10,"cache_write_tokens":50}}`, "", 0, false, true},
		{"missing aggregate", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81}`, "", 0, false, false},
		{"conflicting aggregate", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":0,"prompt_tokens_details":{"cache_write_tokens":50}}`, "", 0, false, false},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%v", tc.name, stream), func(t *testing.T) {
				body := `{"id":"chat-1","model":"kimi-k3","object":"chat.completion","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":` + tc.usage + "}"
				if stream {
					body = "data: " + `{"id":"chat-1","choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":` + tc.usage + "}\n\ndata: [DONE]\n\n"
				}
				c, recorder, response, info := newResponsesChatTestContext(t, body, stream)
				info.ChannelType = constant.ChannelTypeOpenAI
				info.UpstreamModelName = "kimi-k3"
				info.RelayMode = relayconstant.RelayModeChatCompletions
				info.PromptCacheRequestedTTL = "1h"
				if strings.HasPrefix(tc.name, "default ") {
					info.ReadKimiPromptCacheBody([]byte(`{"model":"kimi-k3"}`))
				}
				if tc.name == "aggregate only explicit five minute request" {
					info.PromptCacheRequestedTTL = "5m"
				}
				if tc.header != "" {
					response.Header.Set(mshCacheWrite1h, tc.header)
				}
				var returned1h int
				var reported bool
				if stream {
					usage, err := OaiStreamHandler(c, info, response)
					require.Nil(t, err)
					if tc.name == "top level cache read" {
						require.Equal(t, 10, usage.PromptTokensDetails.CachedTokens)
					}
					split, ok := usage.ReportedCacheCreation()
					returned1h, reported = split.Ephemeral1hInputTokens, ok
					require.Contains(t, recorder.Body.String(), "[DONE]")
					if tc.wantMarker {
						require.Contains(t, recorder.Body.String(), fmt.Sprintf(`"ephemeral_1h_input_tokens":%d`, tc.want1h))
					}
				} else {
					response.Header.Set("Content-Type", "application/json")
					usage, err := OpenaiHandler(c, info, response)
					require.Nil(t, err)
					if tc.name == "top level cache read" {
						require.Equal(t, 10, usage.PromptTokensDetails.CachedTokens)
						require.Equal(t, "10", ojson.GetBytes(recorder.Body.Bytes(), "usage.prompt_tokens_details.cached_tokens").Raw)
					}
					split, ok := usage.ReportedCacheCreation()
					returned1h, reported = split.Ephemeral1hInputTokens, ok
					require.Equal(t, tc.wantMarker, ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation").Exists())
					if tc.wantMarker {
						require.Equal(t, fmt.Sprint(tc.want1h), recorder.Header().Get(mshCacheWrite1h))
					}
				}
				require.Equal(t, http.StatusOK, recorder.Code)
				require.Equal(t, int(tc.want1h), returned1h)
				require.Equal(t, tc.wantMarker, reported)
				if tc.want1h == 0 && !tc.wantMarker {
					require.NotContains(t, recorder.Body.String(), `"ephemeral_1h_input_tokens":0`)
					require.NotContains(t, recorder.Header().Get(mshCacheWrite1h), "0")
				}
				if tc.name == "default cold" || tc.name == "default omitted read" {
					require.Contains(t, recorder.Body.String(), `"source":"provider_default"`)
					require.Contains(t, recorder.Body.String(), `"ephemeral_5m_input_tokens":50`)
				}
				if tc.name == "default omitted read" {
					require.NotContains(t, recorder.Body.String(), `"cached_tokens"`)
				}
				if tc.name == "hit zero write" {
					require.Contains(t, recorder.Body.String(), `"ephemeral_5m_input_tokens":0`)
					require.Contains(t, recorder.Body.String(), `"source":"upstream_zero_total"`)
				}
				if tc.wantCached {
					require.Contains(t, recorder.Body.String(), `"cached_tokens":10`)
					if !stream {
						require.Equal(t, int64(10), ojson.GetBytes(recorder.Body.Bytes(), "usage.cached_tokens").Int())
					}
				}
				if !stream && tc.name == "aggregate only" {
					require.Equal(t, int64(50), ojson.GetBytes(recorder.Body.Bytes(), "usage.prompt_tokens_details.cache_write_tokens").Int())
				}
			})
		}
	}
}

func TestExplicitZeroCacheWrites(t *testing.T) {
	for _, raw := range []string{"null", `"0"`, "0.0", "-1", "1", "false"} {
		t.Run(raw, func(t *testing.T) {
			body := []byte(`{"usage":{"cache_creation_input_tokens":` + raw + `}}`)
			require.False(t, hasExplicitZeroCacheWrites(body))
		})
	}
	require.True(t, hasExplicitZeroCacheWrites([]byte(`{"usage":{"cache_creation_input_tokens":0}}`)))
	require.False(t, hasExplicitZeroCacheWrites([]byte(`{"usage":{}}`)))
}

func TestKimiCacheHeaderSplitValidation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		headers  http.Header
		want5m   int
		want1h   int
		reported bool
	}{
		{"both durations", http.Header{http.CanonicalHeaderKey(mshCacheWrite5m): {"20"}, http.CanonicalHeaderKey(mshCacheWrite1h): {"30"}}, 20, 30, true},
		{"explicit zero", http.Header{http.CanonicalHeaderKey(mshCacheWrite1h): {"0"}}, 0, 0, true},
		{"missing", nil, 0, 0, false},
		{"overflow", http.Header{http.CanonicalHeaderKey(mshCacheWrite1h): {"99999999999999999999999"}}, 0, 0, false},
		{"duplicate", http.Header{http.CanonicalHeaderKey(mshCacheWrite1h): {"20", "30"}}, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const body = `{"model":"kimi-k3","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":1,"total_tokens":101,"prompt_tokens_details":{"cache_write_tokens":50}}}`
			c, recorder, response, info := newResponsesChatTestContext(t, body, false)
			info.ChannelType = constant.ChannelTypeOpenAI
			info.UpstreamModelName = "kimi-k3"
			response.Header = tc.headers
			usage, err := OpenaiHandler(c, info, response)
			require.Nil(t, err)
			split, reported := usage.ReportedCacheCreation()
			require.Equal(t, tc.reported, reported)
			require.Equal(t, tc.want5m, split.Ephemeral5mInputTokens)
			require.Equal(t, tc.want1h, split.Ephemeral1hInputTokens)
			require.Equal(t, tc.reported, ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation").Exists())
		})
	}
}

func TestKimiCacheMeasurementsConvertedToMessages(t *testing.T) {
	const body = `{"model":"kimi-k3.1-pro","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":1,"total_tokens":101,"prompt_tokens_details":{"cache_write_tokens":50}}}`
	c, recorder, response, info := newResponsesChatTestContext(t, body, false)
	info.RelayFormat = types.RelayFormatClaude
	info.ChannelType = constant.ChannelTypeOpenAI
	info.UpstreamModelName = "kimi-k3.1-pro"
	response.Header.Set(mshCacheWrite5m, "20")
	response.Header.Set(mshCacheWrite1h, "30")
	usage, err := OpenaiHandler(c, info, response)
	require.Nil(t, err)
	split, ok := usage.ReportedCacheCreation()
	require.True(t, ok)
	require.Equal(t, 30, split.Ephemeral1hInputTokens)
	require.Equal(t, int64(30), ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation.ephemeral_1h_input_tokens").Int())
	require.Equal(t, int64(20), ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation.ephemeral_5m_input_tokens").Int())
	require.Equal(t, int64(50), ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation_input_tokens").Int())
}

// Exercise actual response handlers and their client wire output together with
// the returned accounting facts for both upstream protocols and all clients.
func TestKimiCacheProtocolMatrix(t *testing.T) {
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	for _, tc := range []struct {
		name   string
		total  int
		split  string
		header string
		want5m string
		want1h string
	}{
		{"nested wins legacy zero", 256, `,"cache_creation":{"ephemeral_1h_input_tokens":256},"claude_cache_creation_1_h_tokens":0`, "", "0", "256"},
		{"header one hour", 256, "", "256", "0", "256"},
		{"aggregate only", 256, "", "", "0", "256"},
		{"top aggregate only", 256, `,"cache_creation_input_tokens":256`, "", "0", "256"},
		{"explicit five minute", 256, `,"cache_creation":{"ephemeral_5m_input_tokens":256}`, "", "256", "0"},
		{"aggregate zero", 0, "", "", "0", "0"},
		{"partial one hour", 256, `,"cache_creation":{"ephemeral_1h_input_tokens":100}`, "", "", "100"},
		{"explicit zero", 256, `,"cache_creation":{"ephemeral_1h_input_tokens":0}`, "", "", "0"},
		{"explicit pair", 256, `,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":256}`, "", "0", "256"},
	} {
		for _, upstreamResponses := range []bool{false, true} {
			for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude, types.RelayFormatOpenAIResponses} {
				for _, stream := range []bool{false, true} {
					name := fmt.Sprintf("%s/upstreamResponses=%v/%s/stream=%v", tc.name, upstreamResponses, format, stream)
					t.Run(name, func(t *testing.T) {
						details, input, output := "prompt_tokens_details", "prompt_tokens", "completion_tokens"
						if upstreamResponses {
							details, input, output = "input_tokens_details", "input_tokens", "output_tokens"
						}
						rawUsage := fmt.Sprintf(`{"%s":538,"%s":256,"total_tokens":794,"%s":{"cached_tokens":0,"cache_write_tokens":%d}%s}`, input, output, details, tc.total, tc.split)
						if tc.name == "top aggregate only" {
							rawUsage = fmt.Sprintf(`{"%s":538,"%s":256,"total_tokens":794,"cache_creation_input_tokens":256}`, input, output)
						}
						body := `{"id":"cache-matrix","model":"kimi-k3","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":` + rawUsage + `}`
						if upstreamResponses {
							body = `{"id":"cache-matrix","model":"kimi-k3","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":` + rawUsage + `}`
						}
						if stream {
							if upstreamResponses {
								body = "data: " + `{"type":"response.output_text.delta","delta":"ok"}` + "\n\ndata: " + `{"type":"response.completed","response":` + body + `}` + "\n\ndata: [DONE]\n\n"
							} else {
								body = "data: " + `{"id":"cache-matrix","model":"kimi-k3","choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":` + rawUsage + "}\n\ndata: [DONE]\n\n"
							}
						}
						c, w, resp, info := newResponsesChatTestContext(t, body, stream)
						info.ChannelType, info.UpstreamModelName = constant.ChannelTypeOpenAI, "kimi-k3"
						info.RelayFormat = format
						info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}
						info.RelayMode = relayconstant.RelayModeChatCompletions
						info.PromptCacheRequestedTTL = "1h"
						if tc.header != "" {
							resp.Header.Set(mshCacheWrite1h, tc.header)
						}
						var usage *dto.Usage
						var relayErr *types.NewAPIError
						switch {
						case upstreamResponses && format == types.RelayFormatOpenAIResponses && stream:
							usage, relayErr = OaiResponsesStreamHandler(c, info, resp)
						case upstreamResponses && format == types.RelayFormatOpenAIResponses:
							usage, relayErr = OaiResponsesHandler(c, info, resp)
						case upstreamResponses && stream:
							usage, relayErr = OaiResponsesToChatStreamHandler(c, info, resp)
						case upstreamResponses:
							usage, relayErr = OaiResponsesToChatHandler(c, info, resp)
						case format == types.RelayFormatOpenAIResponses && stream:
							usage, relayErr = OaiChatToResponsesStreamHandler(c, info, resp)
						case format == types.RelayFormatOpenAIResponses:
							usage, relayErr = OaiChatToResponsesHandler(c, info, resp)
						case stream:
							usage, relayErr = OaiStreamHandler(c, info, resp)
						default:
							usage, relayErr = OpenaiHandler(c, info, resp)
						}
						require.Nil(t, relayErr)
						require.NotNil(t, usage)
						require.Equal(t, 538, usage.PromptTokens)
						totalWrites := usage.PromptTokensDetails.CacheCreationTokensTotal()
						if usage.InputTokensDetails != nil {
							totalWrites = max(totalWrites, usage.InputTokensDetails.CacheCreationTokensTotal())
						}
						require.Equal(t, tc.total, totalWrites)
						var clientUsage []byte
						if stream {
							for line := range strings.SplitSeq(w.Body.String(), "\n") {
								if !strings.HasPrefix(line, "data:") {
									continue
								}
								payload := []byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
								path := "usage"
								if format == types.RelayFormatOpenAIResponses {
									path = "response.usage"
								}
								if got := ojson.GetBytes(payload, path); got.Exists() && got.Raw != "null" {
									clientUsage = []byte(got.Raw)
								}
							}
						} else {
							clientUsage = []byte(ojson.GetBytes(w.Body.Bytes(), "usage").Raw)
						}
						require.NotEmpty(t, clientUsage, w.Body.String())
						for key, want := range map[string]string{"ephemeral_5m_input_tokens": tc.want5m, "ephemeral_1h_input_tokens": tc.want1h} {
							value := ojson.GetBytes(clientUsage, "cache_creation."+key)
							require.Equal(t, want != "", value.Exists(), string(clientUsage))
							if want != "" {
								require.Equal(t, want, value.Raw, string(clientUsage))
							}
						}
						if format == types.RelayFormatOpenAI || format == types.RelayFormatOpenAIResponses {
							writeDetails := "prompt_tokens_details.cache_write_tokens_details"
							if format == types.RelayFormatOpenAIResponses {
								writeDetails = "input_tokens_details.cache_write_tokens_details"
							}
							for key, want := range map[string]string{"ttl_5m_tokens": tc.want5m, "ttl_1h_tokens": tc.want1h} {
								value := ojson.GetBytes(clientUsage, writeDetails+"."+key)
								wantPresent := want != "" && (want != "0" || upstreamResponses && format == types.RelayFormatOpenAIResponses)
								require.Equal(t, wantPresent, value.Exists(), string(clientUsage))
								if wantPresent {
									require.Equal(t, want, value.Raw, string(clientUsage))
								}
							}
						} else {
							require.False(t, ojson.GetBytes(clientUsage, "prompt_tokens_details.cache_write_tokens_details").Exists(), string(clientUsage))
							require.False(t, ojson.GetBytes(clientUsage, "input_tokens_details.cache_write_tokens_details").Exists(), string(clientUsage))
						}
						if format == types.RelayFormatClaude {
							require.Equal(t, int64(538-tc.total), ojson.GetBytes(clientUsage, "input_tokens").Int())
							require.Equal(t, int64(tc.total), ojson.GetBytes(clientUsage, "cache_creation_input_tokens").Int())
							require.Equal(t, int64(256), ojson.GetBytes(clientUsage, "output_tokens").Int())
							require.True(t, ojson.GetBytes(clientUsage, "billing_usage.openai_usage").Exists())
						} else {
							require.Equal(t, int64(538), ojson.GetBytes(clientUsage, inputForFormat(format)).Int())
						}
					})
				}
			}
		}
	}
}

func TestKimiOpenAIWriteBreakdownPreservesConflicts(t *testing.T) {
	var upstream dto.Usage
	require.NoError(t, json.Unmarshal([]byte(`{"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_5m_tokens":20,"ttl_1h_tokens":30}}}`), &upstream))
	reported, ok := upstream.ReportedCacheCreation()
	require.True(t, ok)
	require.Equal(t, 20, reported.Ephemeral5mInputTokens)
	require.Equal(t, 30, reported.Ephemeral1hInputTokens)
	split := dto.ClaudeCacheCreationUsage{Ephemeral5mInputTokens: 20, Ephemeral1hInputTokens: 30}
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"adds positive TTL writes", `{"usage":{"prompt_tokens_details":{"cache_write_tokens":50}}}`, `{"usage":{"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_5m_tokens":20,"ttl_1h_tokens":30}}}}`},
		{"preserves matching upstream TTL", `{"usage":{"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_1h_tokens":30}}}}`, `{"usage":{"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_5m_tokens":20,"ttl_1h_tokens":30}}}}`},
		{"preserves conflicting upstream TTL", `{"usage":{"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_1h_tokens":25}}}}`, `{"usage":{"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_1h_tokens":25}}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := addKimiOpenAIWriteBreakdown([]byte(tc.body), "usage", &dto.Usage{}, &split)
			require.JSONEq(t, tc.want, string(got))
		})
	}
	zero := addKimiOpenAIWriteBreakdown([]byte(`{"usage":{"prompt_tokens_details":{"cache_write_tokens":50}}}`), "usage", &dto.Usage{}, &dto.ClaudeCacheCreationUsage{})
	require.NotContains(t, string(zero), "ttl_1h_tokens")
	if total, measured := kimiCacheWriteTotal([]byte(`{"usage":{"cache_write_tokens":50,"prompt_tokens_details":{"cache_write_tokens":0}}}`)); measured || total >= 0 {
		t.Fatalf("conflicting aggregate aliases must stay unknown, got total=%d measured=%v", total, measured)
	}
}

func TestKimiResponsesTerminalWriteMeasurements(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	for _, tc := range []struct{ name, initial, header5, header1, want5, want1 string }{
		{"headers only", "", "6656", "0", "6656", "0"},
		{"earlier usage", `,"cache_write_tokens":6656,"cache_write_tokens_details":{"ttl_5m_tokens":0,"ttl_1h_tokens":6656}`, "", "", "0", "6656"},
		{"unreported", "", "", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := `{"input_tokens":6800,"output_tokens":1,"total_tokens":6801,"input_tokens_details":{"cached_tokens":0%s}}`
			event := func(kind, fields string) string {
				return "data: " + fmt.Sprintf(`{"type":"response.%s","response":{"id":"resp-one","status":"%s","usage":%s}}`, kind, kind, fmt.Sprintf(usage, fields)) + "\n\n"
			}
			c, w, resp, info := newResponsesChatTestContext(t, event("in_progress", tc.initial)+event("completed", "")+"data: [DONE]\n\n", true)
			info.ChannelType, info.ChannelId, info.UpstreamModelName = constant.ChannelTypeNewAPI, 11, "kimi-k3.1-pro"
			info.RelayMode, info.RelayFormat = relayconstant.RelayModeResponses, types.RelayFormatOpenAIResponses
			info.PromptCacheRequestedTTL = "1h"
			if tc.header5 != "" {
				resp.Header.Set(mshCacheWrite5m, tc.header5)
				resp.Header.Set(mshCacheWrite1h, tc.header1)
			}
			_, err := OaiResponsesStreamHandler(c, info, resp)
			require.Nil(t, err)
			require.Equal(t, tc.want5, w.Result().Header.Get(mshCacheWrite5m))
			require.Equal(t, tc.want1, w.Result().Header.Get(mshCacheWrite1h))
			found := false
			for line := range strings.SplitSeq(w.Body.String(), "\n") {
				raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if ojson.Get(raw, "type").String() == "response.completed" {
					found = true
					require.JSONEq(t, ojson.Get(raw, "response.usage").Raw, ojson.Get(raw, "usage").Raw)
					const p = "response.usage.input_tokens_details.cache_write_tokens_details."
					require.Equal(t, tc.want5, ojson.Get(raw, p+"ttl_5m_tokens").Raw)
					require.Equal(t, tc.want1, ojson.Get(raw, p+"ttl_1h_tokens").Raw)
				}
			}
			require.True(t, found)
		})
	}
}

func TestKimiMultiChannelChatCacheColdWrite(t *testing.T) {
	const body = `{"model":"kimi-k3.1-pro","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":300,"completion_tokens":3,"total_tokens":303,"prompt_tokens_details":{"cache_write_tokens":128}}}`
	for _, channel := range []int{constant.ChannelTypeSub2API, constant.ChannelTypeMoonshot} {
		t.Run(fmt.Sprintf("channel=%d", channel), func(t *testing.T) {
			c, w, resp, info := newResponsesChatTestContext(t, body, false)
			info.ChannelType, info.UpstreamModelName = channel, "kimi-k3.1-pro"
			info.RelayFormat, info.RelayMode = types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions
			info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`))
			_, err := OpenaiHandler(c, info, resp)
			require.Nil(t, err)
			require.Equal(t, "128", w.Header().Get(mshCacheWrite1h))
			require.Equal(t, "requested_ttl", ojson.GetBytes(w.Body.Bytes(), "usage.cache_creation.source").String())
			require.Equal(t, int64(128), ojson.GetBytes(w.Body.Bytes(), "usage.prompt_tokens_details.cache_write_tokens_details.ttl_1h_tokens").Int())
		})
	}
}

func TestKimiClaudeMessagesOneHourCacheWrite(t *testing.T) {
	const body = `{"id":"chat-1","model":"kimi-k3.1-pro","object":"chat.completion","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":300,"completion_tokens":3,"total_tokens":303,"cache_creation_input_tokens":128}}`
	c, recorder, response, info := newResponsesChatTestContext(t, body, false)
	info.ChannelType = constant.ChannelTypeSub2API
	info.UpstreamModelName = "kimi-k3.1-pro"
	info.RelayFormat = types.RelayFormatClaude
	info.RelayMode = relayconstant.RelayModeChatCompletions
	info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`))

	_, relayErr := OpenaiHandler(c, info, response)
	require.Nil(t, relayErr)
	require.Equal(t, "1h", info.PromptCacheRequestedTTL)
	require.Equal(t, int64(128), ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation.ephemeral_1h_input_tokens").Int())
	require.Zero(t, ojson.GetBytes(recorder.Body.Bytes(), "usage.cache_creation.ephemeral_5m_input_tokens").Int())
}

func inputForFormat(format types.RelayFormat) string {
	if format == types.RelayFormatOpenAIResponses {
		return "input_tokens"
	}
	return "prompt_tokens"
}

func TestKimiUsageHeadersUseProviderCounters(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		prompt string
		cached string
	}{
		{"chat usage", `{"usage":{"prompt_tokens":120,"prompt_tokens_details":{"cached_tokens":64}}}`, "120", "64"},
		{"responses usage", `{"usage":{"input_tokens":90,"input_tokens_details":{"cached_tokens":0}}}`, "90", "0"},
		{"unknown cache", `{"usage":{"prompt_tokens":90}}`, "90", ""},
		{"estimated usage", `{"usage":{}}`, "", ""},
		{"conflicting prompt", `{"usage":{"prompt_tokens":90,"input_tokens":91,"cached_tokens":0}}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{Header: make(http.Header)}
			kimiCacheResponseHeaders(resp, &dto.Usage{PromptTokens: 999}, "", false, []byte(tc.body))
			require.Equal(t, tc.prompt, resp.Header.Get("X-Msh-Usage-Prompt-Tokens"))
			require.Equal(t, tc.cached, resp.Header.Get("X-Msh-Usage-Cached-Tokens"))
		})
	}
}

func TestKimiChatCacheAliasesPreserveMeasurements(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		cached  string
		written string
	}{
		{"top level read", `{"usage":{"cached_tokens":64}}`, "64", ""},
		{"reported zero", `{"usage":{"prompt_cache_hit_tokens":0}}`, "0", ""},
		{"input details", `{"usage":{"input_tokens_details":{"cached_tokens":64,"cache_write_tokens":32}}}`, "64", "32"},
		{"read and write aliases", `{"usage":{"cache_read_input_tokens":64,"cached_creation_tokens":32}}`, "64", "32"},
		{"unknown", `{"usage":{"prompt_tokens":80}}`, "", ""},
		{"conflicting read", `{"usage":{"cached_tokens":64,"cache_read_input_tokens":32}}`, "", ""},
		{"negative read", `{"usage":{"cached_tokens":-1}}`, "", ""},
		{"conflicting write", `{"usage":{"cache_creation_input_tokens":64,"cache_write_tokens":32}}`, "", ""},
		{"malformed details", `{"usage":{"cached_tokens":64,"prompt_tokens_details":"original"}}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := kimiChatCacheAliases([]byte(tc.body))
			require.Equal(t, tc.cached, ojson.GetBytes(body, "usage.prompt_tokens_details.cached_tokens").Raw)
			require.Equal(t, tc.written, ojson.GetBytes(body, "usage.prompt_tokens_details.cache_write_tokens").Raw)
			if tc.cached == "" && tc.written == "" {
				require.JSONEq(t, tc.body, string(body))
			}
		})
	}
}
