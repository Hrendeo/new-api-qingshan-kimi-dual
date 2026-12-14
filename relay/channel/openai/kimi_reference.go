package openai

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

const referenceSource = "kimi-k3.1-pro-public-template"
const referenceRevision = "80aff651e9b2d2f5b9f70f92a0a7a77054418e16"
const referenceContext = "kimi_wire_reference_input"

var referenceSlots = make(chan struct{}, 8)

// A plugin may have replaced body storage before the upstream attempt.
func kimiReferenceCount(c *gin.Context, info *relaycommon.RelayInfo) int {
	endpoint := os.Getenv("KIMI_REFERENCE_COUNT_URL")
	if endpoint == "" || info == nil || !info.IsKimiPromptCacheChannel() ||
		info.OriginModelName != "kimi-k3.1-pro" || info.RelayFormat != types.RelayFormatOpenAI {
		return 0
	}

	channelID := strconv.Itoa(info.ChannelId)
	configured := false
	for id := range strings.SplitSeq(os.Getenv("KIMI_REFERENCE_COUNT_CHANNELS"), ",") {
		if strings.TrimSpace(id) == channelID {
			configured = true
			break
		}
	}
	// A routed sidecar normalizes dynamic tools before forwarding. Tokenize
	// the client's original message boundaries even if the channel list lags.
	if !configured && !info.IsKimiSidecarChannel() {
		return 0
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return 0
	}
	transport := &http.Transport{DisableKeepAlives: true}
	if u.Scheme == "unix" && u.Host == "" && strings.HasPrefix(u.Path, "/") {
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", u.Path)
		}
		endpoint = "http://localhost/count"
	} else if u.Scheme != "http" || !net.ParseIP(u.Hostname()).IsLoopback() {
		return 0
	}
	select {
	case referenceSlots <- struct{}{}:
		defer func() { <-referenceSlots }()
	default:
		return 0
	}
	var reader io.ReadCloser
	var size int64
	if raw, replaced := c.Get(common.KeyReferenceOriginalBody); replaced {
		data, _ := raw.([]byte)
		if len(data) == 0 || len(data) > common.ReferenceOriginalBodyLimit {
			return 0
		}
		reader, size = io.NopCloser(bytes.NewReader(data)), int64(len(data))
	} else {
		raw, _ := c.Get(common.KeyBodyStorage)
		body, ok := raw.(common.BodyStorage)
		if !ok || body.Size() <= 0 || body.Size() > common.ReferenceOriginalBodyLimit {
			return 0
		}
		reader, err = body.NewReader()
		if err != nil {
			return 0
		}
		size = body.Size()
	}
	defer reader.Close()
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint, reader)
	if err != nil {
		return 0
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/json")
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
	}
	if common.DecodeJson(io.LimitReader(resp.Body, 2048), &result) != nil || result.Source != referenceSource ||
		result.Revision != referenceRevision || result.Count <= 0 || result.Count > 16<<20 {
		return 0
	}
	return result.Count
}

func referenceHeaders(h http.Header, n int) {
	if n <= 0 {
		return
	}
	h.Set(kimiPromptUsageHeader, strconv.Itoa(n))
	h.Set("X-Msh-Usage-Prompt-Tokens-Source", referenceSource)
}

func kimiReferenceWire(data string, n int) string {
	if n <= 0 || !strings.Contains(data, `"usage"`) {
		return data
	}
	update := func(path string) {
		u := ojson.Get(data, path)
		p := u.Get("prompt_tokens")
		input, err := strconv.ParseUint(p.Raw, 10, 32)
		if err != nil {
			return
		}
		patch := func(k string, v any) { data, _ = ojson.Set(data, path+"."+k, v) }
		patch("upstream_prompt_tokens", input)
		patch("prompt_tokens", n)
		patch("prompt_tokens_source", referenceSource)
		if total, err := strconv.ParseUint(u.Get("total_tokens").Raw, 10, 32); err == nil && total >= input {
			patch("upstream_total_tokens", total)
			patch("total_tokens", uint64(n)+total-input)
		}
	}
	update("usage")
	for i := range ojson.Get(data, "choices").Array() {
		update("choices." + strconv.Itoa(i) + ".usage")
	}
	return data
}
