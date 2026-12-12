package relay

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestKimiVideoSource(t *testing.T) {
	for _, test := range []struct {
		name    string
		part    map[string]any
		want    string
		isVideo bool
	}{
		{name: "object URL", part: map[string]any{"type": "video_url", "video_url": map[string]any{"url": "https://media.example/video.mp4"}}, want: "https://media.example/video.mp4", isVideo: true},
		{name: "data URL", part: map[string]any{"type": "input_video", "source": map[string]any{"type": "base64", "media_type": "video/mp4", "data": "AAAA"}}, want: "data:video/mp4;base64,AAAA", isVideo: true},
		{name: "image remains unchanged", part: map[string]any{"type": "image_url", "image_url": "https://media.example/image.jpg"}, isVideo: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, isVideo := kimiVideoSource(test.part)
			require.Equal(t, test.isVideo, isVideo)
			require.Equal(t, test.want, got)
		})
	}
}

func TestKimiVideoWireFormats(t *testing.T) {
	for _, tc := range []struct {
		format           types.RelayFormat
		key, text, image string
	}{
		{types.RelayFormatOpenAI, "messages", "text", "image_url"},
		{types.RelayFormatClaude, "messages", "text", "image"},
		{types.RelayFormatOpenAIResponses, "input", "input_text", "input_image"},
	} {
		t.Run(string(tc.format), func(t *testing.T) {
			body := []byte(`{"ext": 9007199254740993, "` + tc.key + `":[{"role":"user","content":[{"type":"text","text":"before"},{"type":"video_url","video_url":{"url":"https://example.com/v.mp4"}},{"type":"text","text":"after"}]}]}`)
			n := 0
			result, err := rewriteKimiVideoParts(context.Background(), body, tc.format, 4096, func(ctx context.Context, src string) ([]service.KimiVideoFrame, error) {
				require.Equal(t, "https://example.com/v.mp4", src)
				n++
				return []service.KimiVideoFrame{{Timestamp: "0s", Data: "abc"}, {Timestamp: "1s", Data: "def"}}, nil
			})
			require.NoError(t, err)
			require.Equal(t, 1, n)
			require.Contains(t, string(result), `"ext": 9007199254740993`)
			parts := gjson.GetBytes(result, tc.key+".0.content").Array()
			require.Len(t, parts, 6)
			require.Equal(t, "before", parts[0].Get("text").String())
			require.Equal(t, tc.text, parts[1].Get("type").String())
			require.Equal(t, tc.image, parts[2].Get("type").String())
			require.True(t, strings.Contains(parts[2].Raw, "abc"))
			require.Equal(t, "after", parts[5].Get("text").String())
		})
	}
}

func TestKimiVideoNativeFallbackOnlyForExplicitUnsupported(t *testing.T) {
	ctx := context.Background()
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"video_url","video_url":{"url":"https://example.com/v.mp4"}}]}]}`)
	calls, fetches := 0, 0
	send := func([]byte) (*http.Response, error) {
		calls++
		message := `{"error":"video input is not supported"}`
		status := 400
		if calls > 1 {
			message = `{"ok":true}`
			status = 200
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(message))}, nil
	}
	actual, resp, err := sendKimiVideoWithNativeFallback(ctx, body, types.RelayFormatOpenAI, 4096,
		func(ctx context.Context, source string) ([]service.KimiVideoFrame, error) {
			fetches++
			return []service.KimiVideoFrame{{Timestamp: "0s", Data: "abc"}}, nil
		}, func(data []byte) ([]byte, error) { return data, nil }, send)
	require.NoError(t, err)
	require.Equal(t, 2, calls)
	require.Equal(t, 1, fetches)
	require.Equal(t, 200, resp.StatusCode)
	require.NotEqual(t, string(body), string(actual))
}

func TestKimiVideoFallbackLeavesOtherErrorsAlone(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"video_url","video_url":{"url":"https://example.com/v.mp4"}}]}]}`)
	calls, fetches := 0, 0
	send := func([]byte) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":"invalid model"}`))}, nil
	}
	actual, resp, err := sendKimiVideoWithNativeFallback(context.Background(), body, types.RelayFormatOpenAI, 4096,
		func(context.Context, string) ([]service.KimiVideoFrame, error) { fetches++; return nil, nil }, func(data []byte) ([]byte, error) { return data, nil }, send)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.Zero(t, fetches)
	require.Equal(t, 400, resp.StatusCode)
	require.Equal(t, body, actual)
}

func TestUnsupportedVideoResponseBodyIsRestored(t *testing.T) {
	message := `{"error":"video input is not supported"}`
	resp := &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(message))}
	require.True(t, isUnsupportedKimiVideoResponse(resp))
	restored, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, message, string(restored))
}

func TestMSVideoReferenceIsNotEligibleForFallback(t *testing.T) {
	part := gjson.Parse(`{"type":"video_url","video_url":{"url":"ms://file-123"}}`)
	require.True(t, isKimiMSVideoReference(part))
}

func TestKimiVideoFallbackGateLeavesMSReferencesNative(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS","20")
	info:=&relaycommon.RelayInfo{
		ChannelMeta:&relaycommon.ChannelMeta{ChannelType:constant.ChannelTypeNewAPI,ChannelId:20,UpstreamModelName:"kimi-k3.1-pro"},
		RelayFormat:types.RelayFormatOpenAI,RelayMode:relayconstant.RelayModeChatCompletions,
	}
	body:=[]byte(`{"messages":[{"role":"user","content":[{"type":"video_url","video_url":{"url":"https://example.com/a.mp4"}},{"type":"video_url","video_url":{"url":"ms://native-id"}}]}]}`)
	require.False(t,kimiVideoFallbackEnabled(info,body))
}
