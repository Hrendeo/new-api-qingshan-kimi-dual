package helper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MoeForge/moego/ojson"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

const prefixSource = "gateway-tokenizer-prefix-v1"
const prefixKey = "kimi_stream_prefix_snapshot"

type localKey struct{}
type localRequest struct {
	scope, ttl string
	channel    *relaycommon.ChannelMeta
	result     *prefixSnapshot
	ticket     string
	commit     func(context.Context, string) bool
}
type blockUsage struct {
	Source string
	TTL    string
	Ticket string `json:"ticket"`
	Read   *int
	Short  *int `json:"write_5m"`
	Long   *int `json:"write_1h"`
}
type prefixSnapshot struct {
	channel              *relaycommon.ChannelMeta
	n, read, short, long int
}

// A worker owns this context until it closes the done channel. No request
// credentials or prompt text are passed as cache identifiers.
func WithPrefixMeter(ctx context.Context, info *relaycommon.RelayInfo) context.Context {
	if info == nil || !info.KimiSidecarRealtime("") || info.UserId <= 0 || info.TokenId <= 0 || info.ChannelId <= 0 || info.OriginModelName != "kimi-k3.1-pro" {
		return ctx
	}
	ttl := info.PromptCacheRequestedTTL
	if info.KimiMessagesCacheTTL != "" {
		ttl = info.KimiMessagesCacheTTL
	}
	if ttl == "" {
		ttl = "5m"
	}
	if ttl != "1h" && ttl != "5m" {
		return ctx
	}
	key := fmt.Sprintf("%d/%d/%d/%v/%q/%q/%q/%q", info.UserId, info.TokenId, info.ChannelId, info.RelayFormat, info.UpstreamModelName, info.KimiOutboundEffort, ttl, KimiReferenceRevision)
	return context.WithValue(ctx, localKey{}, &localRequest{scope: fmt.Sprintf("%x", sha256.Sum256([]byte(key))), ttl: ttl, channel: info.ChannelMeta})
}
func (l *localRequest) accept(n int, u *blockUsage) {
	if l == nil || n <= 0 || u == nil || u.Source != prefixSource || u.TTL != l.ttl || u.Read == nil || u.Short == nil || u.Long == nil {
		return
	}
	r, a, b := *u.Read, *u.Short, *u.Long
	for _, v := range []int{r, a, b} {
		if v < 0 || v > n || v%512 != 0 {
			return
		}
	}
	if r+a+b != n/512*512 || l.ttl == "1h" && a != 0 || l.ttl == "5m" && b != 0 {
		return
	}
	if len(u.Ticket) != 64 {
		return
	}
	if _, err := hex.DecodeString(u.Ticket); err != nil {
		return
	}
	l.ticket = u.Ticket
	l.result = &prefixSnapshot{l.channel, n, r, a, b}
}

// Called only after the worker's done signal, never waiting for it.
func PublishPrefix(c *gin.Context, info *relaycommon.RelayInfo, ctx context.Context, n int) bool {
	if ctx == nil || ctx.Err() != nil || n <= 0 || c.Writer.Written() {
		return false
	}
	l, _ := ctx.Value(localKey{}).(*localRequest)
	if l == nil || l.result == nil || l.result.n != n || l.channel != info.ChannelMeta {
		return false
	}
	c.Set(prefixKey, l.result)
	c.Set(prefixCommitKey, l)
	l.result.headers(c.Writer.Header())
	return true
}

const prefixCommitKey = "kimi_stream_prefix_commit"

// CommitKimiPrefix is called only after the relay has completed successfully.
// The local tokenizer cache is a preview until this one-use ticket is settled.
func CommitKimiPrefix(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if c == nil || info == nil || info.StreamStatus == nil || c.Request == nil || c.Request.Context().Err() != nil || streamClientContext(c).Err() != nil {
		return false
	}
	v, _ := c.Get(prefixCommitKey)
	l, _ := v.(*localRequest)
	if l == nil || l.channel != info.ChannelMeta || l.commit == nil || l.ticket == "" || l.result == nil || l.result.n < 512 {
		return false
	}
	st := info.StreamStatus
	if !st.IsNormalEnd() || st.EndError != nil || st.HasErrors() || st.ResponseOutcome() != string(relaycommon.ResponseOutcomeCompleted) ||
		info.PerformanceBusinessRejection || c.Writer.Status() != http.StatusOK || !c.Writer.Written() {
		return false
	}
	// A complete terminal event, and a clean transport. Never credit an
	// interrupted attempt on a different channel or retry a consumed ticket.
	c.Set(prefixCommitKey, nil)
	ctx, cancel := context.WithTimeout(streamClientContext(c), 150*time.Millisecond)
	defer cancel()
	return l.commit(ctx, l.ticket)
}

func PublishKimiInput(c *gin.Context, info *relaycommon.RelayInfo) {
	if n := KimiInputCount(c, info); n > 0 {
		v, _ := c.Get(kimiInputPending)
		if task, ok := v.(*kimiInputTask); ok {
			PublishPrefix(c, info, task.ctx, n)
		}
	}
}
func (s *prefixSnapshot) headers(h http.Header) {
	h.Set("X-Msh-Usage-Prompt-Tokens", strconv.Itoa(s.n))
	h.Set("X-Msh-Usage-Prompt-Tokens-Source", KimiReferenceSource)
	h.Set("X-Msh-Usage-Cached-Tokens", strconv.Itoa(s.read))
	h.Set("X-Msh-Usage-Cached-Tokens-Source", prefixSource)
	h.Set("Msh-Usage-Cache-Write-Tokens-5m", strconv.Itoa(s.short))
	h.Set("Msh-Usage-Cache-Write-Tokens-1h", strconv.Itoa(s.long))
	h.Set("X-Kimi-Usage-Source", prefixSource)
	h.Set("X-Kimi-Usage-Availability", "initial-headers-and-final-event")
}

// Only alter the serialized client view after settlement has read the original.
// Keep upstream counters accessible when the gateway tokenizer cache differs.
func KimiPrefixWire(c *gin.Context, info *relaycommon.RelayInfo, data, format string) string {
	if !strings.Contains(data, `"usage"`) {
		return data
	}
	v, _ := c.Get(prefixKey)
	s, _ := v.(*prefixSnapshot)
	if s == nil || info == nil || s.channel != info.ChannelMeta {
		return data
	}
	if !c.Writer.Written() {
		s.headers(c.Writer.Header())
	}
	paths := []string{"usage"}
	switch format {
	case "messages":
		paths = append(paths, "message.usage")
	case "responses":
		paths = append(paths, "response.usage")
	case "chat":
		for i := range ojson.Get(data, "choices").Array() {
			paths = append(paths, "choices."+strconv.Itoa(i)+".usage")
		}
	}
	for _, p := range paths {
		u := ojson.Get(data, p)
		if !u.IsObject() {
			continue
		}
		raw := s.patch(u, format)
		if next, err := ojson.SetRaw(data, p, raw); err == nil {
			data = next
		}
	}
	return data
}
func (s *prefixSnapshot) patch(u ojson.Result, format string) string {
	raw := u.Raw
	var err error
	set := func(k string, v any) {
		if err == nil {
			raw, err = ojson.Set(raw, k, v)
		}
	}
	existing := func(k string, v any) {
		if u.Get(k).Exists() {
			set(k, v)
		}
	}
	// Preserve the incoming numeric values in their own namespace, including
	// aliases that differ in shape between Messages and OpenAI endpoints.
	for _, key := range []string{"prompt_tokens", "input_tokens", "total_tokens", "cache_read_input_tokens", "cache_creation_input_tokens", "cached_tokens", "cache_write_tokens", "prompt_cache_hit_tokens", "prompt_cache_miss_tokens", "cache_creation", "prompt_tokens_details", "input_tokens_details"} {
		if old := u.Get(key); old.Exists() && !u.Get("upstream_"+key).Exists() && err == nil {
			raw, err = ojson.SetRaw(raw, "upstream_"+key, old.Raw)
		}
	}
	written := s.short + s.long
	set("usage_source", prefixSource)
	set("cached_tokens_source", prefixSource)
	set("prompt_tokens_source", KimiReferenceSource)
	existing("prompt_cache_hit_tokens", s.read)
	existing("prompt_cache_miss_tokens", s.n-s.read)
	existing("cache_write_tokens", written)
	existing("cache_read_input_tokens", s.read)
	existing("cache_creation_input_tokens", written)
	existing("cached_tokens", s.read)
	existing("prompt_tokens", s.n)
	existing("input_tokens", s.n)
	if format == "messages" {
		set("input_tokens", s.n-s.read-written)
		set("cache_read_input_tokens", s.read)
		set("cache_creation_input_tokens", written)
	} else if format == "chat" {
		set("prompt_tokens", s.n)
		set("cached_tokens", s.read)
	} else {
		set("input_tokens", s.n)
	}
	if format == "messages" || u.Get("cache_creation").IsObject() {
		set("cache_creation.ephemeral_5m_input_tokens", s.short)
		set("cache_creation.ephemeral_1h_input_tokens", s.long)
	}
	for _, base := range []string{"prompt_tokens_details", "input_tokens_details"} {
		if !u.Get(base).IsObject() && !(base == "prompt_tokens_details" && format == "chat" || base == "input_tokens_details" && format == "responses") {
			continue
		}
		set(base+".cached_tokens", s.read)
		set(base+".cache_write_tokens", written)
		set(base+".ephemeral_5m_input_tokens", s.short)
		set(base+".ephemeral_1h_input_tokens", s.long)
		set(base+".cache_write_tokens_details.ttl_5m_tokens", s.short)
		set(base+".cache_write_tokens_details.ttl_1h_tokens", s.long)
	}
	output := u.Get("completion_tokens")
	if !output.Exists() {
		output = u.Get("output_tokens")
	}
	if count, e := strconv.ParseUint(output.Raw, 10, 32); e == nil && (format != "messages" || u.Get("total_tokens").Exists()) {
		set("total_tokens", count+uint64(s.n))
	}
	if err != nil {
		return u.Raw
	}
	return raw
}
