package dto

import (
	"encoding/json"
	"testing"
)

func TestKimiPromptCacheExplicitClaudeTTL(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"system", `{"system":[{"type":"text","text":"abc","cache_control":{"type":"ephemeral","ttl":"1h"}}]}`, true},
		{"messages", `{"messages":[{"role":"user","content":[{"type":"text","text":"hello","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`, true},
		{"tools", `{"tools":[{"name":"lookup","cache_control":{"type":"ephemeral","ttl":"1h"}}]}`, true},
		{"root", `{"cache_control":{"type":"ephemeral","ttl":"1h"}}`, true},
		{"no marker", `{"system":"cache_control 1h"}`, false},
		{"mixed", `{"cache_control":{"type":"ephemeral","ttl":"1h"},"tools":[{"name":"a","cache_control":{"type":"ephemeral"}}]}`, false},
	} {
		var req ClaudeRequest
		if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
			t.Fatal(err)
		}
		if req.RequestsOneHourPromptCache() != tc.want {
			t.Error(tc.name)
		}
	}
}
