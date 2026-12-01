package controller

import (
	"bytes"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSiteContactConfigValidationAndStatus(t *testing.T) {
	valid := `{"enabled":true,"items":[{"id":"wechat-1","type":"wechat","label":"微信客服","value":"support","imageUrl":"/api/site-contact/image/12345678-1234-1234-1234-123456789abc.png"}]}`
	normalized, err := normalizeSiteContactConfig(valid)
	require.NoError(t, err)
	assert.JSONEq(t, valid, normalized)
	for _, raw := range []string{
		`null`, `{}`, `{"enabled":true,"items":null}`, `{"enabled":"true","items":[]}`,
		strings.Replace(valid, "wechat-1", "../bad", 1),
		strings.Replace(valid, `"type":"wechat"`, `"type":"script"`, 1),
		strings.Replace(valid, "support", strings.Repeat("长", 201), 1),
		strings.Replace(valid, "/api/site-contact/image/12345678-1234-1234-1234-123456789abc.png", "javascript:alert(1)", 1),
		`{"enabled":true,"items":[{"id":"a","type":"phone","value":"1"},{"id":"a","type":"phone","value":"2"}]}`,
	} {
		_, err := normalizeSiteContactConfig(raw)
		assert.Error(t, err, raw)
	}
	original := common.OptionMap
	t.Cleanup(func() { common.OptionMap = original })
	for _, raw := range []string{valid, "invalid"} {
		common.OptionMap = map[string]string{"SiteContactConfig": raw}
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
		GetStatus(ctx)
		var payload struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
		expected := valid
		if raw == "invalid" {
			expected = defaultSiteContactConfig
		}
		assert.JSONEq(t, expected, payload.Data["site_contact_config"].(string))
	}
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"SiteContactConfig","value":"invalid"}`))
	UpdateOption(ctx)
	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestSiteContactImageUploadAndRead(t *testing.T) {
	original := siteContactImageDirectory
	siteContactImageDirectory = t.TempDir()
	t.Cleanup(func() { siteContactImageDirectory = original })
	var pngData bytes.Buffer
	require.NoError(t, png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	for _, tc := range []struct {
		name   string
		data   []byte
		status int
	}{
		{"valid image", pngData.Bytes(), http.StatusOK},
		{"svg disguised as png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), http.StatusBadRequest},
		{"oversized file", bytes.Repeat([]byte("a"), maxSiteContactImageBytes+1), http.StatusBadRequest},
		{"truncated image", pngData.Bytes()[:33], http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "../../untrusted.png")
			require.NoError(t, err)
			_, err = part.Write(tc.data)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/api/option/site-contact/image", &body)
			ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
			UploadSiteContactImage(ctx)
			require.Equal(t, tc.status, response.Code)
			if tc.status != http.StatusOK {
				return
			}
			var payload struct {
				Data struct {
					URL string `json:"url"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
			response = httptest.NewRecorder()
			ctx, _ = gin.CreateTestContext(response)
			ctx.Request = httptest.NewRequest(http.MethodGet, payload.Data.URL, nil)
			ctx.Params = gin.Params{{Key: "filename", Value: filepath.Base(payload.Data.URL)}}
			GetSiteContactImage(ctx)
			assert.Equal(t, http.StatusOK, response.Code)
			assert.Equal(t, "image/png", response.Header().Get("Content-Type"))
			assert.Equal(t, "nosniff", response.Header().Get("X-Content-Type-Options"))
			assert.Equal(t, tc.data, response.Body.Bytes())
		})
	}
	response := httptest.NewRecorder()
	router := gin.New()
	router.GET("/api/site-contact/image/:filename", GetSiteContactImage)
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/site-contact/image/app.env", nil))
	assert.Equal(t, http.StatusNotFound, response.Code)
}
