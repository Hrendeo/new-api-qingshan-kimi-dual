package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestNormalizeSiteThemeConfigAcceptsSupportedValues(t *testing.T) {
	raw := `{"font":"editorial","language":"en","mode":"system","preset":"atelier-ink"}`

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
		{name: "empty revision", raw: `{"preset":"default","mode":"light","language":"zh-CN","font":"default","revision":""}`},
		{name: "wrong revision type", raw: `{"preset":"default","mode":"light","language":"zh-CN","font":"default","revision":1}`},
		{name: "invalid revision characters", raw: `{"preset":"default","mode":"light","language":"zh-CN","font":"default","revision":"bad revision"}`},
		{name: "oversized revision", raw: `{"preset":"default","mode":"light","language":"zh-CN","font":"default","revision":"` + strings.Repeat("x", 65) + `"}`},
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
		"SiteThemeConfig": `{"preset":"nocturne-jade","mode":"dark","language":"en","font":"system-cjk","revision":"published-123"}`,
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

func TestStudioPresetsAndLocalFontsAreAccepted(t *testing.T) {
	for _, preset := range []string{"aurora-studio", "rose-cloud", "orbit-pro", "aurora-white-pro"} {
		for _, font := range []string{"microsoft-yahei", "simsun", "songti", "kaiti", "fangsong"} {
			raw := `{"preset":"` + preset + `","font":"` + font + `","mode":"light","language":"zh-CN"}`
			normalized, err := normalizeSiteThemeConfig(raw)
			require.NoError(t, err)
			assert.JSONEq(t, raw, normalized)
		}
	}
}

func TestUpdateSiteThemeConfigPublishesNewRevisionForUnchangedDefaults(t *testing.T) {
	database, err := gorm.Open(sqlite.Open(t.TempDir()+"/theme.db"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	require.NoError(t, database.AutoMigrate(&model.Option{}, &model.SystemTask{}, &model.AuditLog{}, &model.User{}))
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousOptions := common.OptionMap
	previousRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	model.DB, model.LOG_DB = database, database
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.OptionMap = previousOptions
		common.RedisEnabled = previousRedisEnabled
		require.NoError(t, sqlDB.Close())
	})

	previousRevision := "client-supplied"
	for range 2 {
		body, err := common.Marshal(OptionUpdateRequest{
			Key:   "SiteThemeConfig",
			Value: `{"preset":"default","mode":"light","language":"zh-CN","font":"default","revision":"` + previousRevision + `"}`,
		})
		require.NoError(t, err)
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(string(body)))
		UpdateOption(context)
		require.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, `{"success":true,"message":""}`, response.Body.String())

		var saved model.Option
		require.NoError(t, database.Where("key = ?", "SiteThemeConfig").First(&saved).Error)
		var published map[string]string
		require.NoError(t, common.UnmarshalJsonStr(saved.Value, &published))
		assert.Equal(t, "default", published["preset"])
		assert.Len(t, published["revision"], 32)
		assert.NotEqual(t, previousRevision, published["revision"], "even saving unchanged defaults must publish a fresh server revision")
		assert.Equal(t, saved.Value, common.OptionMap["SiteThemeConfig"])

		statusResponse := httptest.NewRecorder()
		statusContext, _ := gin.CreateTestContext(statusResponse)
		statusContext.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
		GetStatus(statusContext)
		var status struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, common.Unmarshal(statusResponse.Body.Bytes(), &status))
		assert.JSONEq(t, saved.Value, status.Data["site_theme_config"].(string))
		previousRevision = published["revision"]
	}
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
