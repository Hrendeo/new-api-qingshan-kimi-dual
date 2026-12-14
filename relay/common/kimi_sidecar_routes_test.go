package common

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKimiSidecarRoutes(t *testing.T) {
	const (
		primary = "http://kimi-cache-sidecar:8080"
		nexaxis = "http://kimi-cache-nexaxis:8080"
		model   = "kimi-k3.1-pro"
		kind    = constant.ChannelTypeNewAPI
		chat    = "/v1/chat/completions"
	)
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "")
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ORIGIN", "https://old.example")
	t.Setenv("KIMI_SIDECAR_ROUTES", `{
		"19":{"origin":"https://other.example","target":"http://kimi-cache-nexaxis:8080"},
		"23":{"origin":"http://kimi-cache-nexaxis:8080","target":"http://kimi-cache-nexaxis:8080"},
		"24":{"origin":"https://other.example","target":"http://kimi-cache-sidecar:8080"}
	}`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: true})
	// Reuse one RelayInfo to exercise retries across providers.
	info := &RelayInfo{}
	for _, tc := range []struct {
		name                        string
		id, channelType             int
		origin, path, model, target string
	}{
		{"legacy", 19, kind, "https://old.example/", chat, model, primary},
		{"chat", 23, kind, nexaxis, chat, model, nexaxis},
		{"messages", 23, kind, nexaxis, "/v1/messages?beta=true", model, nexaxis},
		{"responses", 23, kind, nexaxis, "/v1/responses", model, nexaxis},
		{"different channel", 20, kind, nexaxis, chat, model, ""},
		{"wrong origin", 23, kind, nexaxis + "/v1", chat, model, ""},
		{"wrong type", 23, constant.ChannelTypeSub2API, nexaxis, chat, model, ""},
		{"wrong model", 23, kind, nexaxis, chat, "other", ""},
		{"wrong endpoint", 23, kind, nexaxis, "/v1/embeddings", model, ""},
		{"other mapped origin", 24, kind, "https://other.example", chat, model, primary},
		{"legacy pin cannot be overridden", 19, kind, "https://other.example", chat, model, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, nil)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, tc.model)
			common.SetContextKey(c, constant.ContextKeyChannelId, tc.id)
			common.SetContextKey(c, constant.ContextKeyChannelType, tc.channelType)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, tc.origin)
			info.InitChannelMeta(c)
			require.Equal(t, tc.target != "", info.IsKimiSidecarChannel())
			assert.Equal(t, tc.target == "", info.ChannelSetting.PassThroughBodyEnabled)
			if tc.target == "" {
				assert.Equal(t, tc.origin, info.ChannelBaseUrl)
			} else {
				assert.Equal(t, tc.target, info.ChannelBaseUrl)
			}
		})
	}
}

func TestKimiSidecarInvalidRoutes(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
	common.SetContextKey(c, constant.ContextKeyChannelId, 23)
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://origin.example")
	for _, routes := range []string{
		"", "{", `{"23":null}`,
		`{"23":{"origin":"https://origin.example","target":"http://kimi-cache-nexaxis:8080@other.example"}}`,
		`{"23":{"origin":"https://origin.example","target":"http://kimi-cache-sidecar:8888"}}`,
		`{"23":{"origin":"https://origin.example","target":"https://kimi-cache-nexaxis:8080"}}`,
		`{"23":{"origin":"https://origin.example","target":"http://kimi-cache-sidecar:8080/v1"}}`,
	} {
		t.Setenv("KIMI_SIDECAR_ROUTES", routes)
		info := &RelayInfo{}
		info.InitChannelMeta(c)
		require.False(t, info.IsKimiSidecarChannel(), routes)
		assert.Equal(t, "https://origin.example", info.ChannelBaseUrl)
	}
}
