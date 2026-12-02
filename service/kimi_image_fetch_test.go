package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type kimiFixtureRoundTripper func(*http.Request) (*http.Response, error)

func (f kimiFixtureRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKimiImageFetchPolicy(t *testing.T) {
	for _, u := range []string{"http://127.0.0.1/p", "http://100.64.0.1/p", "http://[::1]/p", "file:///p", "https://user:pwd@images.example/p"} {
		_, _, err := FetchKimiImage(context.Background(), u)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "pwd")
	}
}

func TestKimiImageReaderPreservesBytes(t *testing.T) {
	original := kimiImageClient.Transport
	t.Cleanup(func() { kimiImageClient.Transport = original })
	wire, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	require.NoError(t, err)
	var code = 200
	var payload = wire
	kimiImageClient.Transport = kimiFixtureRoundTripper(func(req *http.Request) (*http.Response, error) {
		require.Empty(t, req.Header.Get("Authorization"))
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(payload)), Header: make(http.Header), ContentLength: int64(len(payload))}, nil
	})
	mime, data, err := FetchKimiImage(context.Background(), "https://images.example/foo?signature=private")
	require.NoError(t, err)
	require.Equal(t, "image/png", mime)
	require.Equal(t, base64.StdEncoding.EncodeToString(wire), data)
	code = 404
	_, _, err = FetchKimiImage(context.Background(), "https://images.example/foo?signature=private")
	require.ErrorContains(t, err, "404")
	require.NotContains(t, err.Error(), "signature")
	code = 200
	payload = []byte("not raster data")
	_, _, err = FetchKimiImage(context.Background(), "https://images.example/p")
	require.Error(t, err)
}

func TestKimiBulkURLTokenCountNeedsNoDownload(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
	original := constant.GetMediaToken
	t.Cleanup(func() { constant.GetMediaToken = original })
	constant.GetMediaToken = true
	meta := &types.TokenCountMeta{}
	for range 1200 {
		meta.Files = append(meta.Files, types.NewImageFileMeta(types.NewURLFileSource("https://should-not-resolve.invalid/t.png"), "high"))
	}
	info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAI, IsStream: true}
	count, err := CountRequestToken(c, meta, info)
	require.NoError(t, err)
	require.Equal(t, 1200*520+3, count)
}
