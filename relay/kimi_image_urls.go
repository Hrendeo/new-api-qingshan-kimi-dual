package relay

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/requestpatch"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"golang.org/x/sync/errgroup"
)

const kimiImageBatchStart = 128
const kimiImageBatchMax = 1200

var kimiImageBatchSlots = make(chan struct{}, 2)

type kimiImageURL struct {
	token  gjson.Result
	url    string
	claude bool
	job    *kimiImageDownload
}

type kimiImageDownload struct {
	url         string
	first       int
	occurrences int
	mime, data  string
}

// Keep JSON outside user image parts byte-for-byte intact, including large
// tool arguments and vendor extensions. JSON string tokens already contain
// the correct escapes and can be wrapped without decoding the image again.
func normalizeKimiChatImageURLs(body []byte) []byte {
	var out bytes.Buffer
	cursor := 0
	gjson.GetBytes(body, "messages").ForEach(func(_, message gjson.Result) bool {
		if message.Get("role").Str != "user" {
			return true
		}
		content := message.Get("content")
		if !content.IsArray() {
			return true
		}
		content.ForEach(func(_, part gjson.Result) bool {
			if part.Get("type").Str != "image_url" {
				return true
			}
			image := part.Get("image_url")
			if image.Type != gjson.String || !(strings.HasPrefix(image.Str, "http://") ||
				strings.HasPrefix(image.Str, "https://") || strings.HasPrefix(image.Str, "data:image/")) {
				return true
			}
			if cursor == 0 {
				out.Grow(len(body))
			}
			out.Write(body[cursor:image.Index])
			out.WriteString(`{"url":`)
			out.Write(body[image.Index : image.Index+len(image.Raw)])
			out.WriteByte('}')
			cursor = image.Index + len(image.Raw)
			return true
		})
		return true
	})
	if cursor == 0 {
		return body
	}
	out.Write(body[cursor:])
	return out.Bytes()
}

// Only inspect protocol image parts in message content. Ignore user text,
// tool arguments and tool schemas even if they contain matching field names.
func kimiImageURLs(body []byte) []kimiImageURL {
	if !bytes.Contains(body, []byte("http")) {
		return nil
	}
	root := gjson.ParseBytes(body)
	messages := root.Get("messages")
	if !messages.IsArray() {
		messages = root.Get("input")
	}
	var refs []kimiImageURL
	messages.ForEach(func(_, message gjson.Result) bool {
		content := message.Get("content")
		if !content.IsArray() {
			return true
		}
		content.ForEach(func(_, part gjson.Result) bool {
			var token gjson.Result
			var url string
			var claude bool
			switch part.Get("type").Str {
			case "image_url", "input_image":
				token = part.Get("image_url")
				if token.IsObject() {
					token = token.Get("url")
				}
				url = token.Str
			case "image":
				token = part.Get("source")
				if token.Get("type").Str == "url" {
					url, claude = token.Get("url").Str, true
				}
			}
			if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
				refs = append(refs, kimiImageURL{token: token, url: url, claude: claude})
			}
			return len(refs) <= kimiImageBatchMax
		})
		return len(refs) <= kimiImageBatchMax
	})
	return refs
}

func prepareKimiBatchImages(c *gin.Context, info *relaycommon.RelayInfo, body []byte) ([]byte, *types.NewAPIError) {
	if info != nil && info.IsKimiSidecarChannel() && kimiVisionChessboardEnabled(info.ChannelId) {
		body = kimiCompositeEmbeddedPNGs(c.Request.Context(), body)
	}
	if info == nil || info.ChannelMeta == nil ||
		(info.ChannelType != constant.ChannelTypeSub2API && !isKimiChannel20ImageFallback(info)) ||
		(info.UpstreamModelName != "kimi-k3" && info.UpstreamModelName != "kimi-k3.1-pro") {
		return body, nil
	}
	refs := kimiImageURLs(body)
	if !shouldInlineKimiImageCount(info, len(refs)) {
		return body, nil
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 180*time.Second)
	defer cancel()
	select {
	case kimiImageBatchSlots <- struct{}{}:
		defer func() { <-kimiImageBatchSlots }()
	case <-ctx.Done():
		return nil, types.NewErrorWithStatusCode(ctx.Err(), types.ErrorCodeDoRequestFailed, http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
	}
	out, err := inlineKimiImageURLs(ctx, body, refs, requestpatch.MaxBodyBytes(), service.FetchKimiImage)
	if err == nil && len(refs) > 1000 {
		out, err = packKimiImages(ctx, out, 1000, requestpatch.MaxBodyBytes())
	}
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, common.ErrRequestBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		} else if errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusGatewayTimeout
		}
		return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, status, types.ErrOptionWithSkipRetry())
	}
	return out, nil
}

// Channel 20 is configured as a NewAPI Kimi compatibility route whose
// upstream rejects public image URLs. Inline even a single remote image there.
// Keep the existing bulk threshold for other Sub2API channels.
func isKimiChannel20ImageFallback(info *relaycommon.RelayInfo) bool {
	return info != nil && info.ChannelMeta != nil &&
		info.ChannelType == constant.ChannelTypeNewAPI && info.ChannelId == 20 &&
		(info.UpstreamModelName == "kimi-k3" || info.UpstreamModelName == "kimi-k3.1-pro")
}

func shouldInlineKimiImageCount(info *relaycommon.RelayInfo, count int) bool {
	if count > kimiImageBatchMax {
		return false
	}
	if isKimiChannel20ImageFallback(info) {
		return count > 0
	}
	return info != nil && info.ChannelMeta != nil && info.ChannelType == constant.ChannelTypeSub2API &&
		(info.UpstreamModelName == "kimi-k3" || info.UpstreamModelName == "kimi-k3.1-pro") && count >= kimiImageBatchStart
}

func inlineKimiImageURLs(ctx context.Context, body []byte, refs []kimiImageURL, maxBytes int64, fetch func(context.Context, string) (string, string, error)) ([]byte, error) {
	byURL := make(map[string]*kimiImageDownload)
	var jobs []*kimiImageDownload
	var size atomic.Int64
	size.Store(int64(len(body)))
	for i := range refs {
		ref := &refs[i]
		job := byURL[ref.url]
		if job == nil {
			job = &kimiImageDownload{url: ref.url, first: i}
			byURL[ref.url] = job
			jobs = append(jobs, job)
		}
		ref.job = job
		job.occurrences++
		// Cover every placeholder with the larger Claude JSON envelope.
		size.Add(int64(64 - len(ref.token.Raw)))
	}
	var next atomic.Int64
	group, ctx := errgroup.WithContext(ctx)
	for range min(12, len(jobs)) {
		group.Go(func() error {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(jobs) {
					return nil
				}
				job := jobs[i]
				mime, data, err := fetch(ctx, job.url)
				if err != nil {
					return fmt.Errorf("image URL %d: %w", job.first+1, err)
				}
				if size.Add(int64(job.occurrences)*int64(len(mime)+len(data))) > maxBytes {
					return common.ErrRequestBodyTooLarge
				}
				job.mime, job.data = mime, data
			}
			return ctx.Err()
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	// Copy only the image string (or Claude source object). Other JSON fields,
	// order, repeated occurrences, MIME and original pixels are preserved.
	var out bytes.Buffer
	out.Grow(int(size.Load()))
	cursor := 0
	for _, ref := range refs {
		out.Write(body[cursor:ref.token.Index])
		j := ref.job
		if ref.claude {
			out.WriteString(`{"type":"base64","media_type":"` + j.mime + `","data":"`)
		} else {
			out.WriteString(`"data:` + j.mime + ";base64,")
		}
		out.WriteString(j.data)
		out.WriteByte('"')
		if ref.claude {
			out.WriteByte('}')
		}
		cursor = ref.token.Index + len(ref.token.Raw)
	}
	out.Write(body[cursor:])
	return out.Bytes(), nil
}
