package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeSiteThemeConfigAcceptsSupportedValues(t *testing.T) {
	raw := `{"font":"editorial","language":"en","mode":"system","preset":"atelier-ink"}`

	normalized, err := normalizeSiteThemeConfig(raw)

	require.NoError(t, err)
	assert.JSONEq(t, raw, normalized)
}

func TestNormalizeSiteThemeConfigAcceptsAuroraWhitePro(t *testing.T) {
	raw := `{"font":"microsoft-yahei","language":"zh-CN","mode":"light","preset":"aurora-white-pro"}`

	normalized, err := normalizeSiteThemeConfig(raw)

	require.NoError(t, err)
	assert.JSONEq(t, raw, normalized)
}

func TestNormalizeSiteThemeConfigPreservesPublishedRevision(t *testing.T) {
	raw := `{"font":"system-cjk","language":"zh-CN","mode":"light","preset":"aurora-white-pro","revision":"4657ef86d7f745d185197b3ad0bb55f"}`

	normalized, err := normalizeSiteThemeConfig(raw)

	require.NoError(t, err)
	assert.JSONEq(t, raw, normalized)
}

func TestNormalizeSiteThemeConfigRejectsUnknownAndMalformedValues(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "unknown preset", raw: `{"preset":"untrusted","mode":"light","language":"zh-CN","font":"default"}`},
		{name: "unsupported language", raw: `{"preset":"default","mode":"light","language":"fr","font":"default"}`},
		{name: "unknown field", raw: `{"preset":"default","mode":"light","language":"zh-CN","font":"default","css":"body{}"}`},
		{name: "wrong field type", raw: `{"preset":1,"mode":"light","language":"zh-CN","font":"default"}`},
		{name: "oversized input", raw: strings.Repeat("x", 1025)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := normalizeSiteThemeConfig(tt.raw)
			assert.Error(t, err)
		})
	}
}

func TestGetStatusFallsBackForMissingOrInvalidSiteThemeConfig(t *testing.T) {
	originalOptionMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = originalOptionMap })

	for _, value := range []string{"", `{"preset":"bad"}`} {
		common.OptionMap["SiteThemeConfig"] = value
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)

		GetStatus(context)

		var payload struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
		assert.JSONEq(t, defaultSiteThemeConfig, payload.Data["site_theme_config"].(string))
	}
}

func TestGetStatusReturnsValidatedSiteThemeConfig(t *testing.T) {
	originalOptionMap := common.OptionMap
	common.OptionMap = map[string]string{
		"SiteThemeConfig": `{"preset":"nocturne-jade","mode":"dark","language":"en","font":"system-cjk"}`,
	}
	t.Cleanup(func() { common.OptionMap = originalOptionMap })

	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)

	GetStatus(context)

	var payload struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
	assert.JSONEq(t, common.OptionMap["SiteThemeConfig"], payload.Data["site_theme_config"].(string))
}

func TestUpdateOptionRejectsInvalidSiteThemeConfig(t *testing.T) {
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(
		`{"key":"SiteThemeConfig","value":"{\"preset\":\"bad\",\"mode\":\"light\",\"language\":\"zh-CN\",\"font\":\"default\"}"}`,
	))

	UpdateOption(context)

	assert.Equal(t, http.StatusBadRequest, response.Code)
	var payload struct {
		Success bool `json:"success"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
	assert.False(t, payload.Success)
}
