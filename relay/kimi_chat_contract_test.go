package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiChatFixedParametersWire(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	wire := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		wire <- raw
		http.Error(w, `{"error":{"message":"test stops before settlement"}}`, http.StatusServiceUnavailable)
	}))
	defer server.Close()
	for _, tc := range []struct {
		name                            string
		channel                         int
		fields, optIn, wantKey, wantRaw string
		reject                          bool
	}{
		{name: "temperature below fixed", channel: 11, fields: `"temperature":0.99`, reject: true},
		{name: "temperature above fixed", channel: 11, fields: `"temperature":1.01`, reject: true},
		{name: "fixed temperature", channel: 11, fields: `"temperature":1.0`, wantKey: "temperature", wantRaw: "1"},
		{name: "temperature omitted", channel: 11, fields: `"n":1`, wantKey: "temperature", wantRaw: ""},
		{name: "cap minus one", channel: 11, fields: `"max_completion_tokens":1048575`, wantKey: "max_completion_tokens", wantRaw: "1048575"},
		{name: "at cap", channel: 11, fields: `"max_completion_tokens":1048576`, wantKey: "max_completion_tokens", wantRaw: "1048576"},
		{name: "cap plus one", channel: 11, fields: `"max_completion_tokens":1048577`, wantKey: "max_completion_tokens", wantRaw: "1048576"},
		{name: "standard n2", channel: 11, fields: `"n":2`, reject: true},
		{name: "invalid opt-in ignored", channel: 11, fields: `"n":2`, optIn: "true", reject: true},
		{name: "explicit plain n2", channel: 11, fields: `"n":2`, optIn: "1", wantKey: "n", wantRaw: "1"},
		{name: "stream n2", channel: 11, fields: `"n":2,"stream":true`, wantKey: "n", wantRaw: "1"},
		{name: "above candidate limit", channel: 11, fields: `"n":3,"stream":true`, reject: true},
		{name: "other channel keeps budget", channel: 12, fields: `"max_completion_tokens":1048577`, wantKey: "max_completion_tokens", wantRaw: "1048577"},
		{name: "other channel keeps temperature", channel: 12, fields: `"temperature":0.5`, wantKey: "temperature", wantRaw: "0.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"model":"kimi-k3.1-pro","messages":[{"role":"user","content":"ok"}],` + tc.fields + "}"
			var req dto.GeneralOpenAIRequest
			require.NoError(t, common.UnmarshalJsonStr(body, &req))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			if tc.optIn != "" {
				c.Request.Header.Set("X-Kimi-Multi-Candidate", tc.optIn)
			}
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeSub2API)
			common.SetContextKey(c, constant.ContextKeyChannelId, tc.channel)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, server.URL)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, req.Model)
			info := &relaycommon.RelayInfo{Request: &req, OriginModelName: req.Model, RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions, RequestURLPath: "/v1/chat/completions", IsStream: req.Stream != nil && *req.Stream}
			info.PriceData.FreeModel = true
			apiErr := TextHelper(c, info)
			require.NotNil(t, apiErr)
			if tc.reject {
				require.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
				require.True(t, types.IsSkipRetryError(apiErr))
				select {
				case data := <-wire:
					t.Fatalf("invalid request reached upstream: %s", data)
				default:
				}
				return
			}
			require.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
			select {
			case data := <-wire:
				require.Equal(t, tc.wantRaw, ojson.GetBytes(data, tc.wantKey).Raw)
			default:
				t.Fatal("no outbound body")
			}
			if tc.name == "cap plus one" {
				require.Equal(t, uint(1048577), *req.MaxCompletionTokens)
			}
		})
	}
}
