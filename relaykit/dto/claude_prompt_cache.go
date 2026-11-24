package dto

import (
	"encoding/json"

	"github.com/MoeForge/moego/ojson"
)

// RequestsOneHourPromptCache detects a uniform explicit 1h policy for Kimi's
// implicit caching API. Mixed breakpoints cannot be represented by one TTL.
func (c *ClaudeRequest) RequestsOneHourPromptCache() bool {
	seen := false
	valid := true
	visit := func(raw []byte) {
		if len(raw) == 0 || string(raw) == "null" {
			return
		}
		seen = true
		if ojson.GetBytes(raw, "type").String() != "ephemeral" || ojson.GetBytes(raw, "ttl").String() != "1h" {
			valid = false
		}
	}
	visit(c.CacheControl)
	inspect := func(content any) {
		switch parts := content.(type) {
		case []ClaudeMediaMessage:
			for _, part := range parts {
				visit(part.CacheControl)
			}
		case []any:
			for _, part := range parts {
				if obj, ok := part.(map[string]any); ok && obj["cache_control"] != nil {
					raw, err := json.Marshal(obj["cache_control"])
					if err != nil {
						valid = false
						continue
					}
					visit(raw)
				}
			}
		}
	}
	inspect(c.System)
	for _, message := range c.Messages {
		inspect(message.Content)
	}
	switch tools := c.Tools.(type) {
	case json.RawMessage:
		ojson.ParseBytes(tools).ForEach(func(_, tool ojson.Result) bool {
			visit([]byte(tool.Get("cache_control").Raw))
			return valid
		})
	default:
		inspect(tools)
	}
	return seen && valid
}
