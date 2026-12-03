package claude

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNativeKimiMessagesCacheWrite(t *testing.T) {
	for _, tc := range []struct {
		name, startUsage, deltaUsage string
		wantStart, wantDelta         string
	}{
		{"delta cold", `{}`, `{"cache_creation_input_tokens":8320,"cache_read_input_tokens":0}`, "", "8320"},
		{"start cold", `{"cache_creation_input_tokens":8320,"cache_read_input_tokens":0}`, `{"output_tokens":12}`, "8320", "8320"},
		{"measured five minute", `{}`, `{"cache_creation_input_tokens":8320,"cache_creation":{"ephemeral_5m_input_tokens":8320}}`, "", ""},
		{"no write", `{}`, `{"cache_read_input_tokens":8320,"cache_creation_input_tokens":0}`, "", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude}
			info.ReadKimiPromptCacheBody([]byte(`{"system":[{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"1h"}}]}`))
			require.Equal(t, "1h", info.KimiMessagesCacheTTL)
			state := &ClaudeResponseInfo{Usage: &dto.Usage{}}
			for _, frame := range []string{`{"type":"message_start","message":{"model":"kimi-k3.1-pro","usage":` + tc.startUsage + `}}`, `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":` + tc.deltaUsage + `}`} {
				require.Nil(t, HandleStreamResponseData(c, info, state, frame))
			}
			var counters []string
			for _, line := range strings.Split(w.Body.String(), "\n") {
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				u := ojson.Get(data, "usage")
				if !u.Exists() {
					u = ojson.Get(data, "message.usage")
				}
				counter := u.Get("cache_creation.ephemeral_1h_input_tokens").Raw
				if counter != "" {
					if counter != "0" {
						require.Equal(t, "requested_ttl", u.Get("cache_creation.source").String())
					}
					require.Zero(t, u.Get("cache_creation.ephemeral_5m_input_tokens").Int())
				}
				counters = append(counters, counter)
			}
			require.Equal(t, []string{tc.wantStart, tc.wantDelta}, counters)
		})
	}
}

func TestKimiMessagesZeroWriteSplit(t *testing.T) {
	var prior kimiMessagesUsageHeaders
	prior.observe(ojson.Parse(`{"cache_creation_input_tokens":0}`))
	for _, tc := range []struct {
		body  string
		state *kimiMessagesUsageHeaders
		want  string
	}{
		{`{"usage":{"cache_creation_input_tokens":0}}`, nil, "0"},
		{`{"usage":{"output_tokens":10}}`, nil, ""},
		{`{"usage":{"output_tokens":10}}`, &prior, "0"},
		{`{"usage":{"cache_creation_input_tokens":7}}`, &prior, ""},
		{`{"usage":{"cache_creation_input_tokens":null}}`, &prior, ""},
		{`{"usage":{"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":5}}}`, nil, ""},
	} {
		out := kimiMessagesZeroWriteSplit(tc.body, "usage", tc.state)
		require.Equal(t, tc.want, ojson.Get(out, "usage.cache_creation.ephemeral_1h_input_tokens").Raw)
		if tc.want == "0" {
			require.Equal(t, "0", ojson.Get(out, "usage.cache_creation.ephemeral_5m_input_tokens").Raw)
		}
	}
}

func TestNativeKimiMixedTTL(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude}
	info.ReadKimiPromptCacheBody([]byte(`{"cache_control":{"type":"ephemeral","ttl":"1h"},"tools":[{"name":"a","cache_control":{"type":"ephemeral"}}]}`))
	require.Empty(t, info.KimiMessagesCacheTTL)
}

func TestNativeKimiMessagesInitialHeaders(t *testing.T) {
	t.Setenv("KIMI_STREAM_USAGE_HEADER_CHANNELS", "11")
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []struct {
		ttl        string
		five, hour int
	}{
		{"5m", 50, 0},
		{"1h", 0, 50},
		{"1h", 0, 0},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%d/%d/stream=%v", tc.ttl, tc.five, tc.hour, stream), func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
				info := &relaycommon.RelayInfo{
					ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: "kimi-k3.1-pro"},
					RelayFormat: types.RelayFormatClaude, IsStream: stream, DisablePing: true,
				}
				info.ReadKimiPromptCacheBody([]byte(`{"system":[{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"` + tc.ttl + `"}}]}`))
				usage := fmt.Sprintf(`{"input_tokens":11,"cache_read_input_tokens":7,"cache_creation_input_tokens":%d,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":%d},"output_tokens":1}`, tc.five+tc.hour, tc.five, tc.hour)
				body := `{"type":"message","model":"kimi-k3.1-pro","usage":` + usage + `}`
				contentType := "application/json"
				if stream {
					contentType = "text/event-stream"
					body = "data: " + `{"type":"message_start","message":{"model":"kimi-k3.1-pro","usage":{"input_tokens":2,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}}` + "\n\n" +
						"data: " + `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":` + usage + "}\n\n" +
						"data: " + `{"type":"message_stop"}` + "\n\n"
				}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(body))}
				handler := ClaudeHandler
				if stream {
					handler = ClaudeStreamHandler
				}
				_, relayErr := handler(c, resp, info)
				require.Nil(t, relayErr)
				headers := w.Result().Header
				require.Equal(t, fmt.Sprint(18+tc.five+tc.hour), headers.Get("X-Msh-Usage-Prompt-Tokens"))
				require.Equal(t, "7", headers.Get("X-Msh-Usage-Cached-Tokens"))
				require.Equal(t, fmt.Sprint(tc.five), headers.Get("Msh-Usage-Cache-Write-Tokens-5m"))
				require.Equal(t, fmt.Sprint(tc.hour), headers.Get("Msh-Usage-Cache-Write-Tokens-1h"))
				if stream {
					require.Contains(t, w.Body.String(), "message_stop")
				}
			})
		}
	}
}
