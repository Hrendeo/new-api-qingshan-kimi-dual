package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/tokenkit"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type kimiFixtureRoundTripper func(*http.Request) (*http.Response, error)

func (f kimiFixtureRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKimiImageResolverRotatesResolvedAddresses(t *testing.T) {
	resolver := &rotatingKimiImageResolver{resolver: staticSSRFResolver{
		"images.example": {
			{IP: net.ParseIP("203.0.113.10")},
			{IP: net.ParseIP("203.0.113.11")},
			{IP: net.ParseIP("203.0.113.12")},
		},
	}}
	first, err := resolver.LookupIPAddr(context.Background(), "images.example")
	require.NoError(t, err)
	second, err := resolver.LookupIPAddr(context.Background(), "images.example")
	require.NoError(t, err)
	third, err := resolver.LookupIPAddr(context.Background(), "images.example")
	require.NoError(t, err)
	require.Equal(t, "203.0.113.10", first[0].IP.String())
	require.Equal(t, "203.0.113.11", second[0].IP.String())
	require.Equal(t, "203.0.113.12", third[0].IP.String())
}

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
	requests := 0
	kimiImageClient.Transport = kimiFixtureRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests++
		require.Empty(t, req.Header.Get("Authorization"))
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(payload)), Header: make(http.Header), ContentLength: int64(len(payload))}, nil
	})
	mime, data, err := FetchKimiImage(context.Background(), "https://images.example/foo?signature=private")
	require.NoError(t, err)
	require.Equal(t, "image/png", mime)
	require.Equal(t, base64.StdEncoding.EncodeToString(wire), data)
	code = 404
	requests = 0
	// A successful response for the same URL is intentionally cached. Use a
	// distinct URL to exercise the origin error and retry behavior.
	_, _, err = FetchKimiImage(context.Background(), "https://images.example/missing?signature=private")
	require.ErrorContains(t, err, "404")
	require.Equal(t, 2, requests)
	require.NotContains(t, err.Error(), "signature")
	code = 200
	payload = []byte("not raster data")
	_, _, err = FetchKimiImage(context.Background(), "https://images.example/p")
	require.Error(t, err)
}

func TestKimiImageFetchRetriesOneTransientNetworkError(t *testing.T) {
	attempts := 0
	resp, err := fetchKimiImageResponse(context.Background(), "https://images.example/p.png", func(req *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return nil, errors.New("temporary connection failure")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader([]byte("ok"))), Header: make(http.Header)}, nil
	})
	require.NoError(t, err)
	require.Equal(t, 2, attempts)
	resp.Body.Close()
}

func TestKimiImageURLCacheAvoidsRepeatedOriginFetches(t *testing.T) {
	original := kimiImageClient.Transport
	t.Cleanup(func() { kimiImageClient.Transport = original })
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	require.NoError(t, err)
	requests := 0
	kimiImageClient.Transport = kimiFixtureRoundTripper(func(req *http.Request) (*http.Response, error) {
		requests++
		return &http.Response{
			StatusCode:    http.StatusOK,
			Body:          io.NopCloser(bytes.NewReader(data)),
			Header:        make(http.Header),
			ContentLength: int64(len(data)),
		}, nil
	})
	imageURL := "https://cache-test-" + fmt.Sprint(time.Now().UnixNano()) + ".example/image.png"
	firstMime, firstData, err := FetchKimiImage(context.Background(), imageURL)
	require.NoError(t, err)
	secondMime, secondData, err := FetchKimiImage(context.Background(), imageURL)
	require.NoError(t, err)
	require.Equal(t, firstMime, secondMime)
	require.Equal(t, firstData, secondData)
	require.Equal(t, 1, requests)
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

func TestTypedImageURLTokenEstimateDoesNotDownloadWhenSizeIsUnused(t *testing.T) {
	previous := constant.GetMediaToken
	constant.GetMediaToken = true
	t.Cleanup(func() { constant.GetMediaToken = previous })

	const body = `{"model":"kimi-public-alias","stream":true,"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://should-not-resolve.invalid/image.jpg","detail":"auto"}}]}]}`
	var request dto.GeneralOpenAIRequest
	require.NoError(t, common.Unmarshal([]byte(body), &request))
	meta := request.GetTokenCountMeta()
	require.Len(t, meta.Files, 1)
	require.Equal(t, types.FileTypeImage, meta.Files[0].FileType)
	require.True(t, meta.Files[0].IsURL())

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, request.Model)
	info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAI, IsStream: true, OriginModelName: request.Model}

	count, err := CountRequestToken(c, meta, info)
	require.NoError(t, err)
	want := tokenkit.Count(request.Model, meta.CombineText) + 3 + meta.MessagesCount*3 +
		tokenkit.ImageTokens(request.Model, tokenkit.Image{Detail: "auto"})
	require.Equal(t, want, count)
}
