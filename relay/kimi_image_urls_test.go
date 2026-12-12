package relay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestKimiChatStringImageURLAtUpstream(t *testing.T) {
	const body = `{"model":"kimi-k3.1-pro","messages":[{"role":"user","content":[{"type":"text","text":"See image_url, please."},{"type":"image_url","image_url":"https://images.example/a?x=1\u0026y=2","tag":"preserved"},{"type":"image_url","image_url":"data:image/png;base64,iVBORw0KGgo="},{"type":"image_url","image_url":{"url":"https://images.example/b","detail":"low","vendor":true}}]},{"role":"assistant","tool_calls":[{"id":"id","type":"function","function":{"name":"read","arguments":"{\"image_url\":\"https://tool.example\"}"}}]},{"role":"tool","tool_call_id":"id","content":"https://tool.example"}]}`
	want := strings.Replace(body, `"https://images.example/a?x=1\u0026y=2"`, `{"url":"https://images.example/a?x=1\u0026y=2"}`, 1)
	want = strings.Replace(want, `"data:image/png;base64,iVBORw0KGgo="`, `{"url":"data:image/png;base64,iVBORw0KGgo="}`, 1)
	require.Equal(t, want, string(normalizeKimiChatImageURLs([]byte(body))))
	require.Equal(t, want, string(normalizeKimiChatImageURLs([]byte(want))))
	settings := model_setting.GetGlobalSettings()
	previous := settings.PassThroughRequestEnabled
	t.Cleanup(func() { settings.PassThroughRequestEnabled = previous })
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprint("passthrough=", passthrough), func(t *testing.T) {
			settings.PassThroughRequestEnabled = passthrough
			captured := make(chan string, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				captured <- string(data)
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"fixture complete"}}`)
			}))
			defer upstream.Close()
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeSub2API)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
			request, err := helper.GetAndValidateRequest(c, types.RelayFormatOpenAI)
			require.NoError(t, err)
			info := &relaycommon.RelayInfo{Request: request, OriginModelName: "kimi-k3.1-pro", RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions, RequestURLPath: "/v1/chat/completions"}
			require.NotNil(t, TextHelper(c, info))
			select {
			case data := <-captured:
				if passthrough {
					require.Equal(t, want, data)
				}
				for _, key := range []string{"messages.0.content", "messages.1.tool_calls", "messages.2.content"} {
					require.JSONEq(t, gjson.Get(want, key).Raw, gjson.Get(data, key).Raw)
				}
			default:
				t.Fatal("the fixture upstream received no request")
			}
		})
	}
}

func TestKimiChannel20InlinesSinglePublicImageURL(t *testing.T) {
	channelInfo := func(channelType, channelID int, model string) *relaycommon.RelayInfo {
		return &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: channelType, ChannelId: channelID, UpstreamModelName: model,
		}}
	}
	info := channelInfo(constant.ChannelTypeNewAPI, 20, "kimi-k3.1-pro")
	require.True(t, isKimiChannel20ImageFallback(info))
	require.True(t, shouldInlineKimiImageCount(info, 1))
	require.True(t, shouldInlineKimiImageCount(info, kimiImageBatchMax))
	require.False(t, shouldInlineKimiImageCount(info, kimiImageBatchMax+1))
	require.False(t, isKimiChannel20ImageFallback(channelInfo(constant.ChannelTypeNewAPI, 21, "kimi-k3.1-pro")))
	otherChannel := channelInfo(constant.ChannelTypeNewAPI, 21, "kimi-k3.1-pro")
	require.False(t, isKimiChannel20ImageFallback(otherChannel))
	require.False(t, shouldInlineKimiImageCount(otherChannel, 1))
	require.False(t, shouldInlineKimiImageCount(channelInfo(constant.ChannelTypeSub2API, 20, "kimi-k3.1-pro"), 1))
	require.True(t, shouldInlineKimiImageCount(channelInfo(constant.ChannelTypeSub2API, 20, "kimi-k3.1-pro"), kimiImageBatchStart))
	require.False(t, isKimiChannel20ImageFallback(channelInfo(constant.ChannelTypeNewAPI, 20, "other-model")))

	body := []byte(`{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://images.example/p.png"}}]}]}`)
	refs := kimiImageURLs(body)
	require.Len(t, refs, 1)
	fetched := 0
	out, err := inlineKimiImageURLs(context.Background(), body, refs, 1<<20, func(_ context.Context, rawURL string) (string, string, error) {
		fetched++
		require.Equal(t, "https://images.example/p.png", rawURL)
		return "image/png", "aGVsbG8=", nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, fetched)
	require.Contains(t, string(out), `"url":"data:image/png;base64,aGVsbG8="`)
}

func TestKimiImagePair1024JPEG(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 1024, 768))
	for y := range 768 {
		for x := range 1024 {
			pic.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x >> 3), 255})
		}
	}
	var data bytes.Buffer
	require.NoError(t, jpeg.Encode(&data, pic, nil))
	raw := data.Bytes()
	source, err := jpeg.Decode(bytes.NewReader(raw))
	require.NoError(t, err)
	href := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw)
	result, err := kimiImagePair(href, href, 1199)
	require.NoError(t, err)
	encoded, err := base64.StdEncoding.DecodeString(result)
	require.NoError(t, err)
	require.EqualValues(t, 8, encoded[24]) // PNG IHDR bit depth
	joined, err := png.Decode(bytes.NewReader(encoded))
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 2050, 784), joined.Bounds())
	for _, off := range []int{0, 1026} {
		for _, point := range []image.Point{{0, 0}, {512, 333}, {1023, 767}} {
			want := color.RGBAModel.Convert(source.At(point.X, point.Y))
			got := color.RGBAModel.Convert(joined.At(off+point.X, 16+point.Y))
			require.Equal(t, want, got)
		}
	}
}

func TestKimiImagePairingFor1200(t *testing.T) {
	urlFor := func(c color.NRGBA) string {
		img := image.NewNRGBA(image.Rect(0, 0, 2, 3))
		img.SetNRGBA(0, 0, c)
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, img))
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	}
	red, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	left, right := urlFor(red), urlFor(blue)
	for _, protocol := range []string{"chat", "responses", "claude"} {
		key := "messages"
		if protocol == "responses" {
			key = "input"
		}
		parts := make([]any, 1200)
		for i := range parts {
			href := left
			if i%2 != 0 {
				href = right
			}
			switch protocol {
			case "chat":
				parts[i] = map[string]any{"type": "image_url", "image_url": map[string]any{"url": href, "detail": "high"}}
			case "responses":
				parts[i] = map[string]any{"type": "input_image", "image_url": href, "detail": "high"}
			case "claude":
				parts[i] = map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": strings.TrimPrefix(href, "data:image/png;base64,")}}
			}
		}
		raw, err := json.Marshal(map[string]any{key: []any{map[string]any{"role": "user", "content": parts}}})
		require.NoError(t, err)
		out, err := packKimiImages(context.Background(), raw, 1000, 2<<20)
		require.NoError(t, err)
		wire := gjson.GetBytes(out, key+".0.content").Array()
		require.Len(t, wire, 1000)
		path := "image_url.url"
		if protocol == "responses" {
			path = "image_url"
		} else if protocol == "claude" {
			path = "source.data"
		}
		for i := range 800 {
			want := left
			if i%2 != 0 {
				want = right
			}
			if protocol == "claude" {
				want = strings.TrimPrefix(want, "data:image/png;base64,")
			}
			require.Equal(t, want, wire[i].Get(path).Str)
		}
		for _, i := range []int{800, 999} {
			data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(wire[i].Get(path).Str, "data:image/png;base64,"))
			require.NoError(t, err)
			img, err := png.Decode(bytes.NewReader(data))
			require.NoError(t, err)
			require.Equal(t, red, color.NRGBAModel.Convert(img.At(0, 16)))
			require.Equal(t, blue, color.NRGBAModel.Convert(img.At(42, 16)))
		}
	}
}

func TestKimiImagePairPreservesMessageAndTextBoundaries(t *testing.T) {
	part := `{"type":"image_url","image_url":{"url":"data:image/png;base64,AA=="}}`
	for _, body := range []string{
		`{"messages":[{"role":"user","content":[` + part + `]},{"role":"user","content":[` + part + `]}]}`,
		`{"messages":[{"role":"user","content":[` + part + `,{"type":"text","text":"next"},` + part + `]}]}`,
	} {
		_, err := packKimiImages(context.Background(), []byte(body), 1, 2<<20)
		require.ErrorContains(t, err, "adjacent compatible image pairs")
	}
}

func TestKimiInline1200ImageURLs(t *testing.T) {
	for _, protocol := range []string{"chat", "responses", "messages"} {
		t.Run(protocol, func(t *testing.T) {
			var parts []any
			for i := 0; i < 1200; i++ {
				url := fmt.Sprintf("https://images.example/%d?x=1&y=2", i)
				var p any
				switch protocol {
				case "chat":
					p = map[string]any{"type": "image_url", "image_url": map[string]any{"url": url, "detail": "high"}}
				case "responses":
					p = map[string]any{"type": "input_image", "image_url": url, "detail": "high"}
				case "messages":
					p = map[string]any{"type": "image", "source": map[string]any{"type": "url", "url": url}}
				}
				parts = append(parts, p)
			}
			field := "messages"
			if protocol == "responses" {
				field = "input"
			}
			source, err := json.Marshal(map[string]any{field: []any{map[string]any{"role": "user", "content": parts}}, "metadata": map[string]any{"source": "https://images.example/untouched"}})
			require.NoError(t, err)
			refs := kimiImageURLs(source)
			require.Len(t, refs, 1200)
			var fetched atomic.Int64
			out, err := inlineKimiImageURLs(context.Background(), source, refs, 2<<20, func(_ context.Context, u string) (string, string, error) {
				fetched.Add(1)
				return "image/png", base64.StdEncoding.EncodeToString([]byte(u)), nil
			})
			require.NoError(t, err)
			require.True(t, json.Valid(out))
			require.EqualValues(t, 1200, fetched.Load())
			doc := gjson.ParseBytes(out)
			require.Equal(t, "https://images.example/untouched", doc.Get("metadata.source").Str)
			wire := doc.Get(field + ".0.content").Array()
			require.Len(t, wire, 1200)
			for i, part := range wire {
				want := base64.StdEncoding.EncodeToString([]byte(refs[i].url))
				switch protocol {
				case "chat":
					require.Equal(t, "data:image/png;base64,"+want, part.Get("image_url.url").Str)
					require.Equal(t, "high", part.Get("image_url.detail").Str)
				case "responses":
					require.Equal(t, "data:image/png;base64,"+want, part.Get("image_url").Str)
					require.Equal(t, "high", part.Get("detail").Str)
				case "messages":
					require.Equal(t, "base64", part.Get("source.type").Str)
					require.Equal(t, want, part.Get("source.data").Str)
					require.Equal(t, "image/png", part.Get("source.media_type").Str)
				}
			}
		})
	}
}

func TestKimiImageDedupAndLimit(t *testing.T) {
	part := `{"type":"image_url","image_url":{"url":"https://images.example/p"}}`
	body := []byte(`{"messages":[{"role":"user","content":[` + strings.TrimSuffix(strings.Repeat(part+",", 1200), ",") + `]}]}`)
	fetches := 0
	fetch := func(_ context.Context, u string) (string, string, error) { fetches++; return "image/png", "AA==", nil }
	out, err := inlineKimiImageURLs(context.Background(), body, kimiImageURLs(body), 2<<20, fetch)
	require.NoError(t, err)
	require.Equal(t, 1, fetches)
	require.Equal(t, 1200, strings.Count(string(out), "data:image/png;base64,AA=="))
	out, err = inlineKimiImageURLs(context.Background(), body, kimiImageURLs(body), 80000, fetch)
	require.ErrorIs(t, err, common.ErrRequestBodyTooLarge)
	require.Nil(t, out)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out, err = inlineKimiImageURLs(ctx, body, kimiImageURLs(body), 2<<20, fetch)
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, out)
}
