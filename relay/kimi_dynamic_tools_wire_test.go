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
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type replayDynamicToolRequest func(*http.Request) (*http.Response, error)

func (f replayDynamicToolRequest) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKimiDynamicToolsWireBodyAndReplay(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	const body = `{"model":"kimi-k3.1-pro","stream":true,"service_tier":"auto","messages":[{"role":"system","content":"Use tools."},{"role":"user","content":"Weather?"},{"role":"system","content":"","tools":[{"type":"function","function":{"name":"weather","strict":false,"parameters":{"type":"object","properties":{"service_tier":{"type":"string"}}}}}]}]}`
	type received struct {
		length int64
		data   []byte
	}
	attempts := make(chan received, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		attempts <- received{r.ContentLength, data}
		http.Error(w, `{"error":{"message":"stop before billing"}}`, http.StatusBadRequest)
	}))
	defer server.Close()
	client, err := service.GetHttpClientWithProxySettings("", dto.ChannelSettings{})
	require.NoError(t, err)
	original := client.Transport
	t.Cleanup(func() { client.Transport = original })
	transport := server.Client().Transport
	client.Transport = replayDynamicToolRequest(func(r *http.Request) (*http.Response, error) {
		first, err := transport.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		first.Body.Close()
		require.NotNil(t, r.GetBody)
		replayed := r.Clone(r.Context())
		replayed.Body, err = r.GetBody()
		if err != nil {
			return nil, err
		}
		return transport.RoundTrip(replayed)
	})
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeSub2API)
	common.SetContextKey(c, constant.ContextKeyChannelId, 11)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, server.URL)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
	var input dto.GeneralOpenAIRequest
	require.NoError(t, common.Unmarshal([]byte(body), &input))
	info := &relaycommon.RelayInfo{Request: &input, OriginModelName: input.Model, RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions, IsStream: true, RequestURLPath: "/v1/chat/completions"}
	require.NotNil(t, TextHelper(c, info))
	require.Len(t, attempts, 2)
	first, second := <-attempts, <-attempts
	require.Equal(t, first, second)
	require.Equal(t, int64(len(first.data)), first.length)
	out := ojson.ParseBytes(first.data)
	require.False(t, out.Get("service_tier").Exists())
	require.JSONEq(t, `[{"role":"system","content":"Use tools."},{"role":"user","content":"Weather?"}]`, out.Get("messages").Raw)
	require.Equal(t, "weather", out.Get("tools.0.function.name").String())
	require.Equal(t, "false", out.Get("tools.0.function.strict").Raw)
	require.Equal(t, "string", out.Get("tools.0.function.parameters.properties.service_tier.type").String())
}
