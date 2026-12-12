package newapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiNativeTopPProbe(t *testing.T) {
	const rejection = `{"error":{"type":"invalid_request_error","param":"top_p","message":"top_p is fixed at 0.95 for this model"}}`
	const success = `{"id":"r","usage":{"input_tokens":4,"output_tokens":2,"total_tokens":6}}`
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		override map[string]any
		written  bool
		want     []float64
	}{
		{"native", 200, success, nil, false, []float64{0}},
		{"explicit error", 400, rejection, nil, false, []float64{0, 0.95}},
		{"fixed setting", 400, rejection, map[string]any{"top_p": 0}, false, []float64{0}},
		{"unrelated setting", 400, rejection, map[string]any{"temperature": 1}, false, []float64{0, 0.95}},
		{"other status", 429, rejection, nil, false, []float64{0}},
		{"other error", 400, `{"error":{"type":"invalid_request_error","param":"other","message":"invalid"}}`, nil, false, []float64{0}},
		{"usage present", 400, `{"usage":{"input_tokens":1},"error":{"type":"invalid_request_error","param":"top_p","message":"top_p is fixed at 0.95 for this model"}}`, nil, false, []float64{0}},
		{"committed response", 400, rejection, nil, true, []float64{0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []float64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				v := ojson.GetBytes(data, "top_p")
				require.Equal(t, ojson.Number, v.Type)
				calls = append(calls, v.Float())
				w.Header().Set("Content-Type", "application/json")
				if len(calls) == 1 {
					w.WriteHeader(tc.status)
					io.WriteString(w, tc.body)
					return
				}
				io.WriteString(w, success)
			}))
			defer srv.Close()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/responses", strings.NewReader("{}"))
			if tc.written {
				c.Writer.WriteHeaderNow()
			}
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 11, ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro", ChannelBaseUrl: srv.URL, ParamOverride: tc.override}, RelayFormat: types.RelayFormatOpenAIResponses, RequestURLPath: "/v1/responses", KimiNativeTopPZero: true}
			payload := []byte(`{"top_p":0,"temperature":1}`)
			info.ReadKimiPromptCacheBody(payload)
			reader, closer, err := relaycommon.NewOutboundJSONBody(payload)
			require.NoError(t, err)
			defer closer.Close()
			resp, err := (&Adaptor{}).doKimiRequest(c, info, reader)
			require.NoError(t, err)
			defer resp.Body.Close()
			result, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, tc.want, calls)
			require.Equal(t, calls[len(calls)-1], *info.KimiEffectiveTopP)
			if len(tc.want) == 2 {
				require.Equal(t, success, string(result))
			} else {
				require.Equal(t, tc.body, string(result))
			}
		})
	}
}

func TestKimiMediumEffortFallbackRequiresExactUpstreamRejection(t *testing.T) {
	const rejected = `{"error":{"type":"invalid_request_error","param":"reasoning_effort","message":"kimi-k3.1-pro does not support reasoning_effort=medium."}}`
	const success = `{"id":"r","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":1,"total_tokens":5}}`
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	for _, tc := range []struct {
		name, path, body, firstResponse string
		override                        map[string]any
		wantCalls                       int
		wantFallback                    bool
	}{
		{"exact rejection", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","messages":[{"role":"user","content":"ok"}]}`, rejected, nil, 2, true},
		{"exact rejection without param", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","messages":[{"role":"user","content":"ok"}]}`, strings.ReplaceAll(rejected, `"param":"reasoning_effort",`, `"param":"",`), nil, 2, true},
		{"wrong message", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","messages":[{"role":"user","content":"ok"}]}`, strings.ReplaceAll(rejected, "does not support", "unsupported"), nil, 1, false},
		{"wrong parameter", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","messages":[{"role":"user","content":"ok"}]}`, strings.ReplaceAll(rejected, `"param":"reasoning_effort"`, `"param":"other"`), nil, 1, false},
		{"other effort", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"high","messages":[{"role":"user","content":"ok"}]}`, rejected, nil, 1, false},
		{"nested thinking", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","thinking":{"type":"enabled"},"messages":[{"role":"user","content":"ok"}]}`, rejected, nil, 1, false},
		{"wrong route", "/v1/responses", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","input":"ok"}`, rejected, nil, 1, false},
		{"channel override changes body", "/v1/chat/completions", `{"model":"kimi-k3.1-pro","reasoning_effort":"medium","messages":[{"role":"user","content":"ok"}]}`, rejected, map[string]any{"temperature": 0.5}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent [][]byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				sent = append(sent, data)
				if len(sent) == 1 {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = io.WriteString(w, tc.firstResponse)
					return
				}
				_, _ = io.WriteString(w, success)
			}))
			defer srv.Close()

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, nil)
			info := &relaycommon.RelayInfo{
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelId: 11, ChannelType: constant.ChannelTypeSub2API,
					UpstreamModelName: "kimi-k3.1-pro", ChannelBaseUrl: srv.URL,
					ParamOverride: tc.override,
				},
				RelayFormat: types.RelayFormatOpenAI, RequestURLPath: tc.path,
			}
			body, closer, err := relaycommon.NewOutboundJSONBody([]byte(tc.body))
			require.NoError(t, err)
			defer closer.Close()

			resp, err := (&Adaptor{}).doKimiRequest(c, info, body)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Len(t, sent, tc.wantCalls)
			if tc.wantFallback {
				require.Equal(t, http.StatusOK, resp.StatusCode)
				require.Equal(t, "medium-to-high", recorder.Header().Get("X-Kimi-Reasoning-Effort-Fallback"))
				require.Equal(t, "high", recorder.Header().Get("X-Kimi-Effective-Reasoning-Effort"))
				require.Equal(t, "high", info.KimiOutboundEffort)
				require.Equal(t, "medium", info.KimiReasoningEffortFallbackFrom)
				require.Equal(t, "high", info.KimiReasoningEffortFallbackTo)
				require.Equal(t, "high", ojson.GetBytes(sent[1], "reasoning_effort").String())
				require.Equal(t, "medium", ojson.GetBytes(sent[0], "reasoning_effort").String())
				result, readErr := io.ReadAll(resp.Body)
				require.NoError(t, readErr)
				require.Equal(t, success, string(result))
				return
			}
			require.Empty(t, recorder.Header().Get("X-Kimi-Reasoning-Effort-Fallback"))
			if tc.name == "wrong route" || tc.name == "other effort" || tc.name == "nested thinking" || tc.name == "channel override changes body" {
				require.Equal(t, http.StatusBadRequest, resp.StatusCode)
			}
		})
	}
}

func TestKimiUnsupportedOptionReadsLargeCompleteErrorAndPreservesBody(t *testing.T) {
	for _, tc := range []struct {
		name    string
		padding int
		want    string
	}{
		{"large complete error", 16 << 10, "reasoning_effort"},
		{"over bound", (64 << 10) + 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"error":{"type":"invalid_request_error","param":"reasoning_effort","message":"kimi-k3.1-pro does not support reasoning_effort=medium.","details":"` + strings.Repeat("x", tc.padding) + `"}}`
			resp := &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(body))}
			require.Equal(t, tc.want, kimiUnsupportedOption(resp))
			remaining, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, body, string(remaining))
		})
	}
}

func TestKimiExplicitCacheNegotiation(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	const denied = `{"error":{"message":"prompt_cache_options.mode only supports \"implicit\"","param":"prompt_cache_options.mode","type":"invalid_request_error","code":null}}`
	const model = `"model":"kimi-k3.1-pro"`
	const short = `"messages":[{"role":"user","content":"OK?"}]`
	const opts = `"prompt_cache_options":{"mode":"explicit"}`
	for _, tc := range []struct {
		name, messages, options string
		native                  bool
		expect                  []string
	}{
		{"native", short, opts, true, []string{"explicit"}},
		{"markerless", short, opts, false, []string{"explicit", "implicit"}},
		{"ttl", short, `"prompt_cache_options":{"mode":"explicit","ttl":"1h"}`, false, []string{"explicit"}},
		{"reference", `"messages":[{"role":"cache","content":"cache-id"}]`, opts, false, []string{"explicit"}},
		{"breakpoint", `"messages":[{"role":"user","content":[{"type":"text","text":"x","cache_control":{"type":"ephemeral"}}]}]`, opts, false, []string{"explicit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				mode := ojson.GetBytes(b, "prompt_cache_options.mode").String()
				calls = append(calls, mode)
				if mode == "explicit" && !tc.native {
					w.WriteHeader(400)
					io.WriteString(w, denied)
					return
				}
				io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"}}],"usage":{"prompt_tokens":7,"completion_tokens":1}}`)
			}))
			defer srv.Close()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 11, ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro", ChannelBaseUrl: srv.URL},
				RelayFormat: types.RelayFormatOpenAI, RequestURLPath: "/v1/chat/completions"}
			data := []byte("{" + strings.Join([]string{model, tc.messages, tc.options}, ",") + "}")
			reader, cl, err := relaycommon.NewOutboundJSONBody(data)
			require.NoError(t, err)
			defer cl.Close()
			resp, err := (&Adaptor{}).doKimiRequest(c, info, reader)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, tc.expect, calls)
			if len(calls) == 2 {
				require.Equal(t, 200, resp.StatusCode)
				require.Equal(t, "implicit", w.Header().Get("X-Kimi-Effective-Prompt-Cache-Mode"))
			} else {
				require.Empty(t, w.Header().Get("X-Kimi-Effective-Prompt-Cache-Mode"))
				if !tc.native {
					require.Equal(t, 400, resp.StatusCode)
				}
			}
		})
	}
}

func TestKimiMessagesCacheFallbackOnlyRemovesProtocolControls(t *testing.T) {
	input := []byte(`{"cache_control":{"type":"ephemeral","ttl":"1h"},"tools":[{"name":"f","cache_control":{"type":"ephemeral","ttl":"1h"},"input_schema":{"properties":{"cache_control":{"type":"string"}}}}],"messages":[{"role":"user","content":[{"type":"text","text":"question","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`)
	got, err := removeKimiMessagesCacheControls(input)
	require.NoError(t, err)
	require.False(t, ojson.GetBytes(got, "cache_control").Exists())
	require.False(t, ojson.GetBytes(got, "tools.0.cache_control").Exists())
	require.True(t, ojson.GetBytes(got, "tools.0.input_schema.properties.cache_control").Exists())
	require.False(t, ojson.GetBytes(got, "messages.0.content.0.cache_control").Exists())
	require.Equal(t, "question", ojson.GetBytes(got, "messages.0.content.0.text").String())
}

func TestKimiMessagesRetriesOnlyUnsupportedCacheFields(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "20")
	t.Setenv("KIMI_MESSAGES_TTL_ONLY_CHANNELS", "20")
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		switch calls {
		case 1:
			require.Equal(t, "ephemeral", ojson.GetBytes(body, "cache_control.type").String())
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "{\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"message\":\"Failed to deserialize the JSON body into the target type: unknown field `type`, expected `ttl` at line 1 column 100\"}}")
		case 2:
			require.False(t, ojson.GetBytes(body, "cache_control.type").Exists())
			require.Equal(t, "1h", ojson.GetBytes(body, "cache_control.ttl").String())
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"cache_control.ttl is not supported by this deployment"}}`)
		case 3:
			require.False(t, ojson.GetBytes(body, "cache_control").Exists())
			_, _ = io.WriteString(w, `{"type":"message","id":"m","role":"assistant","content":[{"type":"text","text":"OK"}],"usage":{"input_tokens":3,"output_tokens":1}}`)
		}
	}))
	defer server.Close()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 20, ChannelType: constant.ChannelTypeNewAPI,
			UpstreamModelName: "kimi-k3.1-pro", ChannelBaseUrl: server.URL, ApiKey: "test"},
		RelayFormat: types.RelayFormatClaude, RelayMode: relayconstant.RelayModeChatCompletions,
		RequestURLPath: "/v1/messages", RequestPluginSteps: []relaycommon.RequestPluginStep{{}},
	}
	input := []byte(`{"model":"kimi-k3.1-pro","max_tokens":8,"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":"question"}]}`)
	body, closer, err := relaycommon.NewOutboundJSONBody(input)
	require.NoError(t, err)
	defer closer.Close()
	resp, err := (&Adaptor{}).doKimiRequest(c, info, body)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 3, calls)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "upstream-cache-control-unsupported", recorder.Header().Get("X-Kimi-Cache-Fallback"))
	require.Empty(t, info.PromptCacheRequestedTTL)
}
