package relay

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/tidwall/gjson"
)

// sendKimiVideoWithNativeFallback first submits the exact native video request.
// It samples frames only after a recognized upstream rejection specifically
// identifies video input as unsupported. Other failures retain their original
// status and body and never cause duplicate upstream inference.
func sendKimiVideoWithNativeFallback(
	ctx context.Context,
	body []byte,
	format types.RelayFormat,
	maxBytes int64,
	fetch func(context.Context, string) ([]service.KimiVideoFrame, error),
	finalize func([]byte) ([]byte, error),
	send func([]byte) (*http.Response, error),
) ([]byte, *http.Response, error) {
	resp, err := send(body)
	if err != nil || resp == nil || !isUnsupportedKimiVideoResponse(resp) {
		return body, resp, err
	}

	fallback, err := rewriteKimiVideoParts(ctx, body, format, maxBytes, fetch)
	if err != nil {
		resp.Body.Close()
		return nil, nil, err
	}
	if bytes.Equal(fallback, body) {
		return body, resp, nil
	}
	if finalize != nil {
		fallback, err = finalize(fallback)
		if err != nil {
			resp.Body.Close()
			return nil, nil, err
		}
	}
	resp.Body.Close()
	resp, err = send(fallback)
	if err != nil {
		return nil, nil, err
	}
	return fallback, resp, nil
}

func isUnsupportedKimiVideoResponse(resp *http.Response) bool {
	if resp == nil || resp.StatusCode != http.StatusBadRequest || resp.Body == nil {
		return false
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if contentType != "" && !strings.Contains(contentType, "json") && !strings.Contains(contentType, "text/") {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), resp.Body))
	if err != nil {
		return false
	}
	message := strings.ToLower(string(body))
	if !strings.Contains(message, "video") {
		return false
	}
	return strings.Contains(message, "not supported") ||
		strings.Contains(message, "unsupported") ||
		strings.Contains(message, "does not support") ||
		strings.Contains(message, "not accept") ||
		strings.Contains(message, "unknown variant")
}

func kimiVideoFallbackEnabled(info *relaycommon.RelayInfo, body []byte) bool {
	if info == nil || !info.IsKimiStructuredRequestChannel() || info.UpstreamModelName != "kimi-k3.1-pro" {
		return false
	}
	format := info.GetFinalRequestRelayFormat()
	if format != types.RelayFormatOpenAI && format != types.RelayFormatOpenAIResponses && format != types.RelayFormatClaude {
		return false
	}
	key := "messages"
	if format == types.RelayFormatOpenAIResponses {
		key = "input"
	}
	if !gjson.GetBytes(body, key).IsArray() {
		return false
	}
	found := false
	hasMSReference := false
	gjson.GetBytes(body, key).ForEach(func(_, message gjson.Result) bool {
		if message.Get("role").String() != "user" {
			return true
		}
		message.Get("content").ForEach(func(_, part gjson.Result) bool {
			switch part.Get("type").String() {
			case "video", "video_url", "input_video":
				if isKimiMSVideoReference(part) {
					hasMSReference = true
					return false
				}
				found = true
				return true
			case "image", "document":
				if strings.HasPrefix(part.Get("source.media_type").String(), "video/") {
					if isKimiMSVideoReference(part) {
						hasMSReference = true
						return false
					}
					found = true
					return true
				}
			}
			return !hasMSReference
		})
		return !hasMSReference
	})
	return found && !hasMSReference
}

func isKimiMSVideoReference(part gjson.Result) bool {
	url := part.Get("video_url.url").String()
	if url == "" {
		url = part.Get("video_url").String()
	}
	if url == "" {
		url = part.Get("url").String()
	}
	if url == "" {
		url = part.Get("source.url").String()
	}
	return strings.HasPrefix(url, "ms://")
}
