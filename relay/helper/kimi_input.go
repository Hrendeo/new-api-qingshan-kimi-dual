package helper

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

const KimiReferenceSource = "kimi-k3.1-pro-public-template"
const KimiReferenceRevision = "80aff651e9b2d2f5b9f70f92a0a7a77054418e16"

// NewKimiReferenceCounter permits only a local, revision-pinned tokenizer.
// The caller owns the reader. No downstream request headers are forwarded.
func NewKimiReferenceCounter(endpoint string) func(context.Context, io.ReadCloser, int64) int {
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil
	}
	transport := &http.Transport{DisableKeepAlives: true}
	if u.Scheme == "unix" && u.Host == "" && strings.HasPrefix(u.Path, "/") {
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", u.Path)
		}
		endpoint = "http://localhost/count"
	} else if u.Scheme != "http" || !net.ParseIP(u.Hostname()).IsLoopback() {
		return nil
	}

	return func(ctx context.Context, reader io.ReadCloser, size int64) int {
		if size <= 0 || size > common.ReferenceOriginalBodyLimit || ctx.Err() != nil {
			return 0
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, reader)
		if err != nil {
			return 0
		}
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/json")
		local, _ := ctx.Value(localKey{}).(*localRequest)
		if local != nil {
			req.Header.Set("X-Local-Scope", local.scope)
			req.Header.Set("X-Local-TTL", local.ttl)
		}
		client := http.Client{Timeout: 1500 * time.Millisecond, Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Do(req)
		if err != nil {
			return 0
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return 0
		}
		var result struct {
			Count            int `json:"reference_input_tokens"`
			Source, Revision string
			Cache            *blockUsage `json:"gateway_cache"`
		}
		if common.DecodeJson(io.LimitReader(resp.Body, 2048), &result) != nil || result.Source != KimiReferenceSource ||
			result.Revision != KimiReferenceRevision || result.Count <= 0 || result.Count > 16<<20 {
			return 0
		}
		local.accept(result.Count, result.Cache)
		if local != nil && local.result != nil {
			// Reuse the already validated loopback/Unix transport, never the
			// downstream URL. A ticket has no authority outside this counter.
			local.commit = func(ctx context.Context, ticket string) bool {
				u := *req.URL
				u.Path = "/commit"
				u.RawPath = ""
				payload, err := common.Marshal(map[string]string{"ticket": ticket})
				if err != nil {
					return false
				}
				r, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
				if err != nil {
					return false
				}
				r.Header.Set("Content-Type", "application/json")
				reply, err := client.Do(r)
				if err != nil {
					return false
				}
				defer reply.Body.Close()
				return reply.StatusCode == http.StatusNoContent
			}
		}
		return result.Count
	}
}

const kimiInputPending = "kimi_sidecar_reference_input"

var kimiInputSlots = make(chan struct{}, 4)

type kimiInputTask struct {
	channel *relaycommon.ChannelMeta
	ctx     context.Context
	done    chan struct{}
	count   int
}

// PrefetchKimiInput counts an independent copy of the normalized outbound
// request while the sidecar connects. It never changes the body or settlement.
func PrefetchKimiInput(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) context.CancelFunc {
	if c == nil || c.Request == nil || c.Request.Context().Err() != nil || info == nil ||
		!info.KimiSidecarRealtime("") || info.OriginModelName != "kimi-k3.1-pro" || info.UpstreamModelName != "kimi-k3.1-pro" ||
		(info.RelayFormat != types.RelayFormatClaude && info.RelayFormat != types.RelayFormatOpenAIResponses) {
		return nil
	}
	format := info.GetFinalRequestRelayFormat()
	if format != types.RelayFormatClaude && format != types.RelayFormatOpenAIResponses && format != types.RelayFormatOpenAI {
		return nil
	}
	replay, ok := body.(common.ReplayableBody)
	if !ok || replay.Size() <= 0 || replay.Size() > common.ReferenceOriginalBodyLimit {
		return nil
	}
	fetch := NewKimiReferenceCounter(os.Getenv("KIMI_REFERENCE_COUNT_URL"))
	if fetch == nil {
		return nil
	}
	select {
	case kimiInputSlots <- struct{}{}:
	default:
		return nil
	}
	size := replay.Size()
	reader, err := replay.NewReader()
	if err != nil {
		<-kimiInputSlots
		return nil
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	ctx = WithPrefixMeter(ctx, info)
	task := &kimiInputTask{channel: info.ChannelMeta, ctx: ctx, done: make(chan struct{})}
	c.Set(kimiInputPending, task)
	go func() {
		defer close(task.done)
		defer func() { <-kimiInputSlots }()
		defer reader.Close()
		if format == types.RelayFormatOpenAI {
			task.count = fetch(ctx, reader, size)
			return
		}
		payload := kimiInputChatBody(ctx, reader, format)
		if len(payload) > 0 && ctx.Err() == nil {
			task.count = fetch(ctx, io.NopCloser(bytes.NewReader(payload)), int64(len(payload)))
		}
	}()
	return cancel
}

// The pinned tokenizer understands Chat only. Convert in isolation without
// mutable request metadata. Reject unsupported conversions and partial inputs.
func kimiInputChatBody(ctx context.Context, reader io.Reader, format types.RelayFormat) []byte {
	var request any
	switch format {
	case types.RelayFormatClaude:
		request = new(dto.ClaudeRequest)
	case types.RelayFormatOpenAIResponses:
		request = new(dto.OpenAIResponsesRequest)
	default:
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(reader, common.ReferenceOriginalBodyLimit+1))
	if err != nil || len(data) > common.ReferenceOriginalBodyLimit || ctx.Err() != nil || common.Unmarshal(data, request) != nil {
		return nil
	}
	converted, err := relayconvert.ConvertRequest(ctx, nil, types.RelayFormatOpenAI, request)
	if err != nil || converted == nil {
		return nil
	}
	for _, diagnostic := range converted.Diagnostics {
		if diagnostic.Severity == types.ConversionDiagnosticError {
			return nil
		}
	}
	chat, ok := converted.Value.(*dto.GeneralOpenAIRequest)
	if !ok || chat == nil || len(chat.Messages) == 0 || chat.Model != "kimi-k3.1-pro" {
		return nil
	}
	payload, err := common.Marshal(chat)
	if err != nil || len(payload) > common.ReferenceOriginalBodyLimit {
		return nil
	}
	return payload
}

// KimiInputCount is a nonblocking snapshot for initial response headers.
// A missing count is not zero measured usage. Never derive cache counters from it.
func KimiInputCount(c *gin.Context, info *relaycommon.RelayInfo) int {
	if c == nil || info == nil || !info.KimiSidecarRealtime("") {
		return 0
	}
	v, _ := c.Get(kimiInputPending)
	task, _ := v.(*kimiInputTask)
	if task == nil || task.channel != info.ChannelMeta || task.ctx.Err() != nil {
		return 0
	}
	select {
	case <-task.done:
		return task.count
	default:
		return 0
	}
}
