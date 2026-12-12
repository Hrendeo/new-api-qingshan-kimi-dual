package dto

import (
	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

// PromptCacheTTL returns a uniform ephemeral policy. Mixed or invalid
// breakpoints cannot be represented by one implicit cache lifetime.
func (c *ClaudeRequest) PromptCacheTTL() string {
	if c == nil {
		return ""
	}
	ttl := ""
	valid := true
	visit := func(control ojson.Result) {
		if !control.Exists() || control.Type == ojson.Null {
			return
		}
		value := control.Get("ttl")
		lifetime := "5m"
		if value.Exists() {
			lifetime = value.String()
		}
		if !control.IsObject() || control.Get("type").String() != "ephemeral" ||
			(lifetime != "5m" && lifetime != "1h") || (ttl != "" && ttl != lifetime) {
			valid = false
			return
		}
		ttl = lifetime
	}
	if len(c.CacheControl) != 0 {
		visit(ojson.ParseBytes(c.CacheControl))
	}
	inspect := func(content any) {
		raw, err := kitutil.Marshal(content)
		if err != nil {
			valid = false
			return
		}
		parts := ojson.ParseBytes(raw)
		if parts.IsArray() {
			parts.ForEach(func(_, part ojson.Result) bool {
				visit(part.Get("cache_control"))
				return valid
			})
		}
	}
	inspect(c.System)
	for _, message := range c.Messages {
		inspect(message.Content)
	}
	inspect(c.Tools)
	if !valid {
		return ""
	}
	return ttl
}

// RequestsOneHourPromptCache preserves the explicit one-hour query used by
// existing callers.
func (c *ClaudeRequest) RequestsOneHourPromptCache() bool {
	return c.PromptCacheTTL() == "1h"
}
