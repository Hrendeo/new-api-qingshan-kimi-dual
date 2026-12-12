package relay

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/requestpatch"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func prepareKimiVideoFrames(c *gin.Context, info *relaycommon.RelayInfo, body []byte) ([]byte, *types.NewAPIError) {
	if !info.IsKimiStructuredRequestChannel() ||
		(info.RelayFormat != types.RelayFormatOpenAI && info.RelayFormat != types.RelayFormatClaude) ||
		(info.RelayFormat == types.RelayFormatOpenAI &&
			info.RelayMode != relayconstant.RelayModeChatCompletions && info.RelayMode != relayconstant.RelayModeResponses) {
		return body, nil
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 100*time.Second)
	defer cancel()
	updated, err := rewriteKimiVideoParts(ctx, body, info.GetFinalRequestRelayFormat(), requestpatch.MaxBodyBytes(), service.FetchKimiVideoFrames)
	if err == nil {
		return updated, nil
	}
	status := http.StatusBadRequest
	if errors.Is(err, common.ErrRequestBodyTooLarge) {
		status = http.StatusRequestEntityTooLarge
	}
	if errors.Is(err, context.DeadlineExceeded) {
		status = http.StatusGatewayTimeout
	}
	return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, status, types.ErrOptionWithSkipRetry())
}

// Replace only video blocks. In particular do not re-encode tool schemas,
// numeric arguments or vendor fields outside those blocks.
func rewriteKimiVideoParts(ctx context.Context, body []byte, format types.RelayFormat, maxBytes int64, fetch func(context.Context, string) ([]service.KimiVideoFrame, error)) ([]byte, error) {
	key := "messages"
	if format == types.RelayFormatOpenAIResponses {
		key = "input"
	}
	var out bytes.Buffer
	cursor := 0
	size := int64(len(body))
	for i, msg := range gjson.GetBytes(body, key).Array() {
		if msg.Get("role").String() != "user" {
			continue
		}
		for j, part := range msg.Get("content").Array() {
			switch part.Get("type").String() {
			case "video", "video_url", "input_video":
			case "image", "document":
				if !strings.HasPrefix(part.Get("source.media_type").String(), "video/") {
					continue
				}
			default:
				continue
			}
			var block map[string]any
			if err := common.Unmarshal([]byte(part.Raw), &block); err != nil {
				return nil, err
			}
			source, ok := kimiVideoSource(block)
			if !ok || source == "" {
				return nil, fmt.Errorf("%s[%d].content[%d]: missing video URL or base64 video", key, i, j)
			}
			// Only the file owner/provider can resolve its private ms:// identifier.
			if strings.HasPrefix(source, "ms://") {
				continue
			}
			frames, err := fetch(ctx, source)
			if err != nil {
				return nil, fmt.Errorf("%s[%d].content[%d]: %w", key, i, j, err)
			}
			if len(frames) == 0 {
				return nil, fmt.Errorf("%s[%d].content[%d]: video yielded no frames", key, i, j)
			}
			size -= int64(len(part.Raw))
			out.Write(body[cursor:part.Index])
			for n, frame := range frames {
				if n > 0 {
					out.WriteByte(',')
					size++
				}
				dataURL := "data:image/jpeg;base64," + frame.Data
				text := map[string]any{"type": "text", "text": "Video frame at " + frame.Timestamp}
				image := map[string]any{"type": "image_url", "image_url": map[string]any{"url": dataURL}}
				switch format {
				case types.RelayFormatOpenAIResponses:
					text["type"] = "input_text"
					image = map[string]any{"type": "input_image", "image_url": dataURL}
				case types.RelayFormatClaude:
					image = map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/jpeg", "data": frame.Data}}
				}
				encoded, err := common.Marshal([]any{text, image})
				if err != nil {
					return nil, err
				}
				size += int64(len(encoded) - 2)
				if size > maxBytes {
					return nil, common.ErrRequestBodyTooLarge
				}
				out.Write(encoded[1 : len(encoded)-1])
			}
			cursor = part.Index + len(part.Raw)
		}
	}
	if cursor == 0 {
		return body, nil
	}
	out.Write(body[cursor:])
	return out.Bytes(), nil
}

func kimiVideoSource(part map[string]any) (string, bool) {
	kind, _ := part["type"].(string)
	source, _ := part["source"].(map[string]any)
	mime, _ := source["media_type"].(string)
	if kind != "video_url" && kind != "input_video" && kind != "video" && !((kind == "document" || kind == "image") && strings.HasPrefix(mime, "video/")) {
		return "", false
	}
	switch value := part["video_url"].(type) {
	case string:
		return value, true
	case map[string]any:
		url, _ := value["url"].(string)
		return url, true
	}
	if source, ok := part["source"].(map[string]any); ok {
		url, _ := source["url"].(string)
		if url != "" {
			return url, true
		}
		if source["type"] == "base64" {
			data, _ := source["data"].(string)
			mediaType, _ := source["media_type"].(string)
			if data != "" && strings.HasPrefix(mediaType, "video/") {
				if strings.HasPrefix(data, "data:") {
					return data, true
				}
				return "data:" + mediaType + ";base64," + data, true
			}
		}
	}
	url, _ := part["url"].(string)
	return url, true
}
