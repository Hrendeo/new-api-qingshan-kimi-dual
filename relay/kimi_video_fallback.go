package relay

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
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
