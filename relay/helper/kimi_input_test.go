package helper

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiInputSnapshots(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://example.invalid")
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "")
	for _, tc := range []struct {
		name, path    string
		format, final types.RelayFormat
		raw           string
	}{
		{"messages", "/v1/messages", types.RelayFormatClaude, types.RelayFormatClaude, `{"model":"kimi-k3.1-pro","system":"preface","messages":[{"role":"user","content":"hello"}],"stream":true}`},
		{"responses", "/v1/responses", types.RelayFormatOpenAIResponses, types.RelayFormatOpenAIResponses, `{"model":"kimi-k3.1-pro","instructions":"preface","input":"hello","stream":true}`},
		{"bridged", "/v1/responses", types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, `{"model":"kimi-k3.1-pro","messages":[{"role":"system","content":"preface"},{"role":"user","content":"hello"}],"stream":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan string, 2)
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				started <- string(data)
				select {
				case <-release:
					fmt.Fprintf(w, `{"reference_input_tokens":36,"source":%q,"revision":%q}`, KimiReferenceSource, KimiReferenceRevision)
				case <-r.Context().Done():
				}
			}))
			defer server.Close()
			t.Setenv("KIMI_REFERENCE_COUNT_URL", server.URL+"/count")
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", tc.path, nil)
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
			common.SetContextKey(c, constant.ContextKeyChannelId, 19)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
			info := &relaycommon.RelayInfo{OriginModelName: "kimi-k3.1-pro", IsStream: true, RelayFormat: tc.format}
			info.InitChannelMeta(c)
			info.FinalRequestRelayFormat = tc.final
			storage, err := common.CreateBodyStorage([]byte(tc.raw))
			require.NoError(t, err)
			defer storage.Close()
			body := common.NewReplayableBodyReader(storage)
			cancel := PrefetchKimiInput(c, info, body)
			require.NotNil(t, cancel)
			defer cancel()
			select {
			case got := <-started:
				require.Contains(t, got, `"messages":`)
				require.Contains(t, got, `"preface"`)
				require.Contains(t, got, `"hello"`)
				require.NotContains(t, got, `"instructions":`)
			case <-time.After(2 * time.Second):
				t.Fatal("tokenizer did not receive chat request")
			}
			before := time.Now()
			require.Zero(t, KimiInputCount(c, info))
			require.Less(t, time.Since(before), 200*time.Millisecond)
			untouched, err := io.ReadAll(body)
			require.NoError(t, err)
			require.Equal(t, tc.raw, string(untouched))
			close(release)
			require.Eventually(t, func() bool { return KimiInputCount(c, info) == 36 }, time.Second, time.Millisecond)
			info.InitChannelMeta(c)
			info.FinalRequestRelayFormat = tc.final
			require.Zero(t, KimiInputCount(c, info))
			retryCancel := PrefetchKimiInput(c, info, body)
			require.NotNil(t, retryCancel)
			defer retryCancel()
			cancel()
			require.Eventually(t, func() bool { return KimiInputCount(c, info) == 36 }, time.Second, time.Millisecond)
			retryCancel()
			require.Zero(t, KimiInputCount(c, info))
			info.IsStream = false
			require.Nil(t, PrefetchKimiInput(c, info, body))
			info.IsStream = true
			info.OriginModelName = "other"
			require.Nil(t, PrefetchKimiInput(c, info, body))
			info.OriginModelName = "kimi-k3.1-pro"
			require.Nil(t, PrefetchKimiInput(c, info, strings.NewReader(tc.raw)))
			common.SetContextKey(c, constant.ContextKeyChannelId, 20)
			info.InitChannelMeta(c)
			require.Nil(t, PrefetchKimiInput(c, info, body))
		})
	}
}
