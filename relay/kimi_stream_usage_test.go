package relay

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiTextHelperStreamUsageSelection(t *testing.T) {
	for _, channel := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeSub2API, constant.ChannelTypeNewAPI, constant.ChannelTypeMoonshot} {
		for i, explicit := range []*dto.StreamOptions{nil, {IncludeUsage: false}, {IncludeUsage: true}} {
			t.Run(fmt.Sprintf("channel_%d_options_%d", channel, i), func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
				common.SetContextKey(c, constant.ContextKeyChannelType, channel)
				common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
				stream := true
				request := &dto.GeneralOpenAIRequest{
					Model: "kimi-k3.1-pro", Stream: &stream, StreamOptions: explicit,
					THINKING: []byte(`{"type":"invalid"}`),
				}
				info := &relaycommon.RelayInfo{
					Request: request, OriginModelName: request.Model,
					RelayFormat: types.RelayFormatOpenAI,
					RelayMode:   relayconstant.RelayModeChatCompletions,
				}
				// Stop at request validation so the real entry point runs without billing or network calls.
				apiErr := TextHelper(c, info)
				require.NotNil(t, apiErr)
				require.Contains(t, apiErr.Error(), "thinking.type")
				require.Equal(t, explicit != nil && explicit.IncludeUsage, info.ShouldIncludeUsage)
			})
		}
	}
}

func TestKimiResponsesCacheOptionsPreserved(t *testing.T) {
	for _, ttl := range []string{"5m", "1h"} {
		t.Run(ttl, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeSub2API)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
			request := &dto.OpenAIResponsesRequest{
				Model: "kimi-k3.1-pro", Input: []byte(`"hello"`),
				PromptCacheOptions: []byte(fmt.Sprintf(`{"mode":"implicit","ttl":%q}`, ttl)),
			}
			info := &relaycommon.RelayInfo{
				Request: request, OriginModelName: request.Model,
				RelayFormat: types.RelayFormatOpenAIResponses,
				RelayMode:   relayconstant.RelayModeResponses,
			}
			_, body, closer, apiErr := PrepareResponsesRequest(c, info, request)
			require.Nil(t, apiErr)
			defer closer.Close()
			raw, err := io.ReadAll(body)
			require.NoError(t, err)
			var outbound dto.OpenAIResponsesRequest
			require.NoError(t, common.Unmarshal(raw, &outbound))
			require.JSONEq(t, string(request.PromptCacheOptions), string(outbound.PromptCacheOptions))
			require.Equal(t, ttl, info.PromptCacheRequestedTTL)
		})
	}
}

func TestKimiTextHelperPreservesInternalContentOption(t *testing.T) {
	previous := constant.ForceStreamOption
	constant.ForceStreamOption = true
	t.Cleanup(func() { constant.ForceStreamOption = previous })
	for _, requested := range []bool{false, true} {
		t.Run(fmt.Sprint(requested), func(t *testing.T) {
			var outbound dto.GeneralOpenAIRequest
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer r.Body.Close()
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, common.Unmarshal(body, &outbound))
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"fixture stops before billing"}}`)
			}))
			defer server.Close()
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeSub2API)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, server.URL)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
			stream := true
			request := &dto.GeneralOpenAIRequest{Model: "kimi-k3.1-pro", Stream: &stream,
				StreamOptions: &dto.StreamOptions{IncludeInternalContent: &requested}}
			info := &relaycommon.RelayInfo{Request: request, OriginModelName: request.Model,
				RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions,
				IsStream: true, RequestURLPath: "/v1/chat/completions"}
			require.NotNil(t, TextHelper(c, info))
			require.NotNil(t, outbound.StreamOptions)
			require.NotNil(t, outbound.StreamOptions.IncludeInternalContent)
			require.Equal(t, requested, *outbound.StreamOptions.IncludeInternalContent)
			require.True(t, outbound.StreamOptions.IncludeUsage)
			require.False(t, info.ShouldIncludeUsage)
		})
	}
}
