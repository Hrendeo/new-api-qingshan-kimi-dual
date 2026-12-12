package relay

import (
	"context"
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
)

func prepareKimiVideoFrames(c *gin.Context, info *relaycommon.RelayInfo, body []byte) ([]byte, *types.NewAPIError) {
	if !info.IsKimiStructuredRequestChannel() || info.RelayFormat != types.RelayFormatOpenAI ||
		info.RelayMode != relayconstant.RelayModeChatCompletions && info.RelayMode != relayconstant.RelayModeResponses {
		return body, nil
	}
	var request map[string]any
	if err := common.Unmarshal(body, &request); err != nil || request == nil {
		return nil, types.NewErrorWithStatusCode(fmt.Errorf("invalid Kimi multimodal request"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	key := "messages"
	if _, ok := request[key]; !ok {
		key = "input"
	}
	messages, ok := request[key].([]any)
	if !ok {
		return body, nil
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 100*time.Second)
	defer cancel()
	changed := false
	frameBytes := int64(0)
	for messageIndex, value := range messages {
		message, ok := value.(map[string]any)
		if !ok {
			continue
		}
		parts, ok := message["content"].([]any)
		if !ok {
			continue
		}
		out := make([]any, 0, len(parts))
		for partIndex, value := range parts {
			part, ok := value.(map[string]any)
			if !ok {
				out = append(out, value)
				continue
			}
			source, isVideo := kimiVideoSource(part)
			if !isVideo {
				out = append(out, value)
				continue
			}
			frames, err := service.FetchKimiVideoFrames(ctx, source)
			if err != nil {
				status := http.StatusBadRequest
				if ctx.Err() != nil {
					status = http.StatusGatewayTimeout
				}
				cause := fmt.Errorf("messages[%d].content[%d]: %w", messageIndex, partIndex, err)
				return nil, types.NewErrorWithStatusCode(cause, types.ErrorCodeInvalidRequest, status, types.ErrOptionWithSkipRetry())
			}
			for _, frame := range frames {
				frameBytes += int64(len(frame.Data))
				if frameBytes > requestpatch.MaxBodyBytes()-int64(len(body)) {
					return nil, types.NewErrorWithStatusCode(common.ErrRequestBodyTooLarge, types.ErrorCodeInvalidRequest, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
				}
				out = append(out, map[string]any{"type": "text", "text": "Video frame at " + frame.Timestamp})
				out = append(out, map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/jpeg;base64," + frame.Data, "detail": "auto"}})
			}
			changed = true
		}
		message["content"] = out
	}
	if !changed {
		return body, nil
	}
	updated, err := common.Marshal(request)
	if err != nil {
		return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if int64(len(updated)) > requestpatch.MaxBodyBytes() {
		return nil, types.NewErrorWithStatusCode(common.ErrRequestBodyTooLarge, types.ErrorCodeInvalidRequest, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
	}
	return updated, nil
}

func kimiVideoSource(part map[string]any) (string, bool) {
	kind, _ := part["type"].(string)
	if kind != "video_url" && kind != "input_video" && kind != "video" {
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
