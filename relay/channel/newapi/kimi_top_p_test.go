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
