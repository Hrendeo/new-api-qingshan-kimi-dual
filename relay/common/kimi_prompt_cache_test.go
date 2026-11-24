package common

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
)

func TestKimiPromptCacheFinalOptions(t *testing.T) {
	for _, tc := range []struct {
		model string
		body  string
		want  string
	}{
		{"kimi-k3", `{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`, "1h"},
		{"kimi-k3.1-pro", `{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`, "1h"},
		{"kimi-k3", `{"prompt_cache_options":{"mode":"implicit","ttl":"5m"}}`, "5m"},
		{"kimi-k3", `{"messages":[{"content":"prompt_cache_options"}]}`, ""},
		{"gpt-4o", `{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`, ""},
		{"kimi-k3", `{"prompt_cache_options":{"mode":"disabled","ttl":"1h"}}`, ""},
	} {
		info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: tc.model}}
		info.ReadKimiPromptCacheBody([]byte(tc.body))
		if info.PromptCacheRequestedTTL != tc.want {
			t.Errorf("%s %s: got %q want %q", tc.model, tc.body, info.PromptCacheRequestedTTL, tc.want)
		}
	}
}
