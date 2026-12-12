package newapi

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// Keep the original response readable even if it cannot be used for negotiation.
type peekableResponseBody struct {
	*bufio.Reader
	io.Closer
}

func kimiUnsupportedOption(resp *http.Response) string {
	if resp == nil || resp.StatusCode != http.StatusBadRequest || resp.Body == nil {
		return ""
	}
	// Upstream error envelopes can include substantial diagnostic detail. Only
	// inspect a complete JSON body within this bound; peek keeps the body
	// readable for normal relay error handling when it is rejected or unmatched.
	const limit = 64 << 10
	reader := bufio.NewReaderSize(resp.Body, limit)
	resp.Body = &peekableResponseBody{reader, resp.Body}
	raw, err := reader.Peek(limit)
	if err != io.EOF || !json.Valid(raw) {
		return ""
	}
	root := ojson.ParseBytes(raw)
	envelope := len(root.Map()) == 1 || len(root.Map()) == 2 && root.Get("type").String() == "error"
	if !envelope || root.Get("error.type").String() != "invalid_request_error" {
		return ""
	}
	param, message := root.Get("error.param").String(), root.Get("error.message").String()
	if strings.Contains(message, "unknown field `type`, expected `ttl` at line ") && strings.HasPrefix(message, "Failed to deserialize the JSON body into the target type:") {
		return "cache_control.type"
	}
	if strings.HasPrefix(message, "cache_control.ttl is not supported by this deployment") {
		return "cache_control.ttl"
	}
	if param == "top_p" && message == "top_p is fixed at 0.95 for this model" ||
		param == "prompt_cache_options.mode" && message == `prompt_cache_options.mode only supports "implicit"` {
		return param
	}
	if (param == "" || param == "reasoning_effort") && message == "kimi-k3.1-pro does not support reasoning_effort=medium." {
		return "reasoning_effort"
	}
	return ""
}

// An explicit cache reference or breakpoint cannot be represented on an
// implicit-only channel. Limit fallback to ordinary text conversations without
// resource references, cache lifetimes, tools, or extensions.
func markerlessExplicitChat(raw []byte) bool {
	root := ojson.ParseBytes(raw)
	opts := root.Get("prompt_cache_options")
	if !opts.IsObject() || len(opts.Map()) != 1 || opts.Get("mode").String() != "explicit" {
		return false
	}
	for key := range root.Map() {
		switch key {
		case "model", "messages", "prompt_cache_options", "max_tokens", "max_completion_tokens", "temperature", "top_p", "n", "stream", "stream_options", "reasoning_effort", "thinking", "stop", "user":
		default:
			return false
		}
	}
	messages := root.Get("messages").Array()
	if len(messages) == 0 {
		return false
	}
	for _, msg := range messages {
		if !msg.IsObject() || len(msg.Map()) != 2 || msg.Get("content").Type != ojson.String {
			return false
		}
		switch msg.Get("role").String() {
		case "user", "system", "assistant", "developer":
		default:
			return false
		}
	}
	return true
}

func (a *Adaptor) doKimiRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (*http.Response, error) {
	resp, err := channel.DoApiRequest(a, c, info, body)
	if err != nil || resp == nil || resp.StatusCode != http.StatusBadRequest ||
		(!info.KimiNativeTopPZero && !info.IsKimiStructuredRequestChannel() && !(info.IsKimiPromptCacheChannel() && c.Request.URL.Path == "/v1/messages")) ||
		c.Writer.Written() || c.Request.Context().Err() != nil {
		return resp, err
	}
	option := kimiUnsupportedOption(resp)
	if option == "" {
		return resp, nil
	}
	if len(info.RequestPluginSteps) != 0 && option != "cache_control.type" && option != "cache_control.ttl" {
		return resp, nil
	}
	replay, ok := body.(common.ReplayableBody)
	if !ok {
		return resp, nil
	}
	source, err := replay.NewReader()
	if err != nil {
		return resp, nil
	}
	original, err := io.ReadAll(source)
	source.Close()
	if err != nil {
		return resp, nil
	}
	usedImplicit := false
	usedEffortFallback := false
	for attempt := 0; attempt < 3; attempt++ {
		var next []byte
		switch option {
		case "cache_control.ttl":
			if !info.IsKimiMessagesTTLOnlyChannel() || c.Request.URL.Path != "/v1/messages" {
				return resp, nil
			}
			next, err = removeKimiMessagesCacheControls(original)
		case "cache_control.type":
			control := ojson.GetBytes(original, "cache_control")
			ttl := control.Get("ttl").String()
			if !info.IsKimiPromptCacheChannel() || c.Request.URL.Path != "/v1/messages" || len(control.Map()) != 2 ||
				control.Get("type").String() != "ephemeral" || (ttl != "5m" && ttl != "1h") {
				return resp, nil
			}
			next, err = ojson.DeleteBytes(original, "cache_control.type")
		case "top_p":
			originalSampler := ojson.GetBytes(original, "top_p")
			if !info.KimiNativeTopPZero || info.KimiEffectiveTopP == nil || *info.KimiEffectiveTopP != 0 || originalSampler.Type != ojson.Number || originalSampler.Float() != 0 {
				return resp, nil
			}
			next, err = ojson.SetBytes(original, "top_p", 0.95)
		case "prompt_cache_options.mode":
			if !info.IsKimiStructuredRequestChannel() || c.Request.URL.Path != "/v1/chat/completions" || !markerlessExplicitChat(original) {
				return resp, nil
			}
			next, err = ojson.SetBytes(original, "prompt_cache_options.mode", "implicit")
		case "reasoning_effort":
			if !info.IsKimiStructuredRequestChannel() || info.ChannelId != 11 || c.Request.URL.Path != "/v1/chat/completions" ||
				ojson.GetBytes(original, "reasoning_effort").String() != "medium" || ojson.GetBytes(original, "thinking").Exists() {
				return resp, nil
			}
			next, err = ojson.SetBytes(original, "reasoning_effort", "high")
		default:
			return resp, nil
		}
		if err != nil || c.Writer.Written() || c.Request.Context().Err() != nil {
			return resp, nil
		}
		if len(info.ParamOverride) > 0 {
			// Evaluate the candidate against the channel's body and header policy.
			// Non-idempotent transformations cannot safely be replayed here.
			ctx := relaycommon.BuildParamOverrideContext(info)
			originalCtx := relaycommon.BuildParamOverrideContext(info)
			checked, err := relaycommon.ApplyParamOverride(bytes.Clone(next), info.ParamOverride, ctx)
			if err != nil || !bytes.Equal(checked, next) || !reflect.DeepEqual(ctx, originalCtx) {
				return resp, nil
			}
		}
		resp.Body.Close()
		if option == "top_p" {
			value := 0.95
			info.KimiEffectiveTopP = &value
			info.KimiResponsesTopPDefaulted = true
		} else {
			if option == "prompt_cache_options.mode" {
				usedImplicit = true
			} else if option == "reasoning_effort" {
				usedEffortFallback = true
				info.KimiReasoningEffortFallbackFrom = "medium"
				info.KimiReasoningEffortFallbackTo = "high"
				info.KimiOutboundEffort = "high"
				info.SetReasoningEffort("high")
			}
		}
		resp, err = channel.DoApiRequest(a, c, info, bytes.NewReader(next))
		if err != nil || resp == nil {
			return resp, err
		}
		if resp.StatusCode != http.StatusBadRequest {
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if usedImplicit {
					c.Header("X-Kimi-Effective-Prompt-Cache-Mode", "implicit")
				}
				if option == "cache_control.ttl" {
					info.PromptCacheRequestedTTL = ""
					info.KimiMessagesCacheTTL = ""
					c.Header("X-Kimi-Cache-Fallback", "upstream-cache-control-unsupported")
				}
				if usedEffortFallback {
					c.Header("X-Kimi-Reasoning-Effort-Fallback", "medium-to-high")
					c.Header("X-Kimi-Effective-Reasoning-Effort", "high")
				}
			}
			return resp, nil
		}
		option = kimiUnsupportedOption(resp)
		original = next
	}
	return resp, nil
}

func removeKimiMessagesCacheControls(body []byte) ([]byte, error) {
	root := ojson.ParseBytes(body)
	if !root.IsObject() {
		return nil, errors.New("invalid Kimi Messages request")
	}
	var err error
	deleteControl := func(path string, value ojson.Result) {
		if err != nil || !value.Exists() {
			return
		}
		body, err = ojson.DeleteBytes(body, path)
	}
	deleteControl("cache_control", root.Get("cache_control"))
	for i, block := range root.Get("system").Array() {
		deleteControl(fmt.Sprintf("system.%d.cache_control", i), block.Get("cache_control"))
	}
	for i, tool := range root.Get("tools").Array() {
		deleteControl(fmt.Sprintf("tools.%d.cache_control", i), tool.Get("cache_control"))
	}
	root.Get("messages").ForEach(func(i, message ojson.Result) bool {
		message.Get("content").ForEach(func(j, block ojson.Result) bool {
			deleteControl(fmt.Sprintf("messages.%d.content.%d.cache_control", i.Int(), j.Int()), block.Get("cache_control"))
			return err == nil
		})
		return err == nil
	})
	return body, err
}
