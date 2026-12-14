package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestKimiTransparentPNGChessboardReference(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "19")
	t.Setenv("KIMI_SIDECAR_ROUTES", `{"28":{"origin":"https://vision.example","target":"http://kimi-cache-nexaxis:8080"}}`)
	raw, err := os.ReadFile("testdata/kimi_transparent_448.png")
	require.NoError(t, err)
	require.Equal(t, "c5d8793e29526478d9ad666fa73f10d698dbda79e9bd7627a7149f54a40aebea", sha256Hex(raw))
	for _, tc := range []struct{ path, root, part, key string }{
		{"/v1/chat/completions", "messages", `{"type":"image_url","image_url":{"url":"data:image/png;base64,%s","detail":"auto"}}`, "image_url.url"},
		{"/v1/messages", "messages", `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"%s"}}`, "source.data"},
		{"/v1/responses", "input", `{"type":"input_image","image_url":"data:image/png;base64,%s"}`, "image_url"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			original := base64.StdEncoding.EncodeToString(raw)
			body := []byte(fmt.Sprintf(`{"%s":[{"role":"user","content":[{"type":"text","text":"%s"},%s]}],"tools":[{"name":"a","content":[%s]}],"prompt_cache_options":{"ttl":"1h"}}`, tc.root, original, fmt.Sprintf(tc.part, original), fmt.Sprintf(tc.part, original)))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, nil)
			common.SetContextKey(c, constant.ContextKeyChannelId, 28)
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://vision.example")
			info := &relaycommon.RelayInfo{OriginModelName: "kimi-k3.1-pro"}
			info.InitChannelMeta(c)
			require.True(t, info.IsKimiSidecarChannel())
			t.Setenv("KIMI_VISION_CHESSBOARD_CHANNELS", "128")
			unchanged, apiErr := prepareKimiBatchImages(c, info, body)
			require.Nil(t, apiErr)
			require.Equal(t, body, unchanged)
			t.Setenv("KIMI_VISION_CHESSBOARD_CHANNELS", "19, 28")
			out, apiErr := prepareKimiBatchImages(c, info, body)
			require.Nil(t, apiErr)
			encoded := strings.TrimPrefix(gjson.GetBytes(out, tc.root+".0.content.1."+tc.key).Str, kimiPNGPrefix)
			result, err := base64.StdEncoding.DecodeString(encoded)
			require.NoError(t, err)
			require.Equal(t, "04816b4a24dd80b6ed3295ed6f7445e6b2d86b06d16f323708e9e04e6c569667", pngRGBHash(t, result))
			require.Equal(t, string(body), strings.Replace(string(out), encoded, original, 1))
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://other.example")
			info.InitChannelMeta(c)
			require.False(t, info.IsKimiSidecarChannel())
			unchanged, apiErr = prepareKimiBatchImages(c, info, body)
			require.Nil(t, apiErr)
			require.Equal(t, body, unchanged)
		})
	}
}

func TestKimiTransparentPNGInvalidOrExcessUntouched(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"image_url","image_url":"data:image/png;base64,not-a-png"},{"type":"text","text":"data:image/png;base64: preserve"}]}]}`)
	require.Equal(t, string(body), string(kimiCompositeEmbeddedPNGs(context.Background(), body)))
	raw, err := os.ReadFile("testdata/kimi_transparent_448.png")
	require.NoError(t, err)
	encoded := base64.StdEncoding.EncodeToString(raw)
	budget := 448*448 - 1
	require.Nil(t, kimiCompositePNG(encoded, &budget))
	budget = kimiVisionMaxPixels
	animated := append(bytes.Clone(raw[:33]), []byte("\x00\x00\x00\x00acTL\x00\x00\x00\x00")...)
	animated = append(animated, raw[33:]...)
	require.Nil(t, kimiCompositePNG(base64.StdEncoding.EncodeToString(animated), &budget))
	require.Equal(t, kimiVisionMaxPixels, budget)
	part := `{"type":"image_url","image_url":"data:image/png;base64,` + encoded + `"}`
	body = []byte(`{"messages":[{"role":"user","content":[` + strings.Repeat(part+",", kimiVisionMaxImages) + part + `]}]}`)
	require.Equal(t, body, kimiCompositeEmbeddedPNGs(context.Background(), body))
}

func sha256Hex(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func pngRGBHash(t *testing.T, value []byte) string {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(value))
	require.NoError(t, err)
	bounds := img.Bounds()
	rgb := make([]byte, 0, bounds.Dx()*bounds.Dy()*3)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			rgb = append(rgb, byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}
	return sha256Hex(rgb)
}
