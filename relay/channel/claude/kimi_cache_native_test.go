package claude

import (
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
		{"no write", `{}`, `{"cache_read_input_tokens":8320,"cache_creation_input_tokens":0}`, "", ""},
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
					require.Equal(t, "requested_ttl", u.Get("cache_creation.source").String())
					require.Zero(t, u.Get("cache_creation.ephemeral_5m_input_tokens").Int())
				}
				counters = append(counters, counter)
			}
			require.Equal(t, []string{tc.wantStart, tc.wantDelta}, counters)
		})
	}
}

func TestNativeKimiMixedTTL(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude}
	info.ReadKimiPromptCacheBody([]byte(`{"cache_control":{"type":"ephemeral","ttl":"1h"},"tools":[{"name":"a","cache_control":{"type":"ephemeral"}}]}`))
	require.Empty(t, info.KimiMessagesCacheTTL)
}
