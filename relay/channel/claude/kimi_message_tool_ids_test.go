package claude

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiMessagesToolIDsNative(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	for _, stream := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		var req dto.ClaudeRequest
		require.NoError(t, common.UnmarshalJsonStr(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"older_9_08b1c27b","name":"older","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"older_9_08b1c27b","content":"ok"}]}]}`, &req))
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 11, ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude, Request: &req, IsStream: stream}
		ci := &ClaudeResponseInfo{Usage: &dto.Usage{}}
		b1 := `{"type":"tool_use","name":"get_weather","id":"random1","input":{},"vendor":1234}`
		b2 := `{"type":"tool_use","name":"get_time","id":"random2","input":{}}`
		if stream {
			for _, event := range []string{`{"type":"content_block_start","index":4,"content_block":` + b1 + `}`, `{"type":"content_block_delta","index":4,"delta":{"type":"input_json_delta","partial_json":"{}"}}`, `{"type":"content_block_start","index":6,"content_block":` + b2 + `}`} {
				require.Nil(t, HandleStreamResponseData(c, info, ci, event))
			}
		} else {
			resp := &http.Response{Header: make(http.Header), StatusCode: 200}
			require.Nil(t, HandleClaudeResponseData(c, info, ci, resp, []byte(`{"type":"message","content":[`+b1+","+b2+`],"usage":{"input_tokens":4,"output_tokens":2}}`)))
		}
		wire := rec.Body.String()
		require.Contains(t, wire, `"id":"get_weather_10"`)
		require.Contains(t, wire, `"id":"get_time_11"`)
		require.Contains(t, wire, `"vendor":1234`)
		require.NotContains(t, wire, "random")
		require.Equal(t, 2, strings.Count(wire, `"id":`))
	}
}
