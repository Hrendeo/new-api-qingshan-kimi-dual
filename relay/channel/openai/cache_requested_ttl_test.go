package openai

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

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
		{"nested legacy measurement", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50},"billing_usage":{"openai_usage":{"claude_cache_creation_1_h_tokens":50}}}`, "", 50, true, false},
		{"write TTL measurement", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_1h_tokens":50}}}`, "", 50, true, false},
		{"invalid negative header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "-5", 0, false, false},
		{"invalid fractional header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "2.5", 0, false, false},
		{"inconsistent header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":50}}`, "60", 0, false, false},
		{"aggregate only", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":50}`, "", 0, false, false},
		{"aggregate zero", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":0}`, "", 0, true, false},
		{"aggregate zero and zero header", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"cache_creation_input_tokens":0}`, "0", 0, true, false},
		{"nested aggregate zero", `{"prompt_tokens":80,"completion_tokens":1,"total_tokens":81,"prompt_tokens_details":{"cache_write_tokens":0}}`, "", 0, true, false},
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
				if tc.header != "" {
					response.Header.Set(mshCacheWrite1h, tc.header)
				}
				var returned1h int
				var reported bool
				if stream {
					usage, err := OaiStreamHandler(c, info, response)
					require.Nil(t, err)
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
				if tc.name == "aggregate zero" || tc.name == "nested aggregate zero" || tc.name == "aggregate zero and zero header" {
					require.Contains(t, recorder.Body.String(), `"ephemeral_5m_input_tokens":0`)
					require.Contains(t, recorder.Body.String(), `"ephemeral_1h_input_tokens":0`)
					require.Contains(t, recorder.Body.String(), `"source":"upstream_aggregate_zero"`)
					require.Contains(t, recorder.Body.String(), `"derived":true`)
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
