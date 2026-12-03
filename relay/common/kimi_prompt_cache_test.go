package common

import (
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func TestKimiMessagesAutomaticCacheBreakpoint(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude}
	for _, ttl := range []string{"5m", "1h"} {
		body := []byte(`{"cache_control":{"type":"ephemeral","ttl":"` + ttl + `"},"messages":[{"role":"user","content":[{"type":"text","text":"x"},{"type":"text","text":"question","extra":"preserved"}]}]}`)
		out, err := info.MaterializeKimiMessagesCacheControl(body)
		if err != nil || ojson.GetBytes(out, "cache_control").Exists() || ojson.GetBytes(out, "messages.0.content.0.cache_control").Exists() ||
			ojson.GetBytes(out, "messages.0.content.1.cache_control.ttl").String() != ttl ||
			ojson.GetBytes(out, "messages.0.content.1.extra").String() != "preserved" {
			t.Fatalf("wrong outbound breakpoint %s: %s, %v", ttl, out, err)
		}
		info.ReadKimiPromptCacheBody(out)
		if info.KimiMessagesCacheTTL != ttl {
			t.Fatalf("outgoing TTL %q, want %q", info.KimiMessagesCacheTTL, ttl)
		}
	}
	const conflict = `{"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"content":[{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"5m"}}]}]}`
	out, err := info.MaterializeKimiMessagesCacheControl([]byte(conflict))
	if err != nil || string(out) != conflict {
		t.Fatalf("existing explicit control changed: %s, %v", out, err)
	}
}

func TestKimiPromptCacheMultiProtocolChannels(t *testing.T) {
	for _, channel := range []int{constant.ChannelTypeSub2API, constant.ChannelTypeNewAPI, constant.ChannelTypeMoonshot} {
		for _, tc := range []struct {
			model     string
			format    types.RelayFormat
			mode      int
			supported bool
		}{
			{"kimi-k3.1-pro", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, true},
			{"kimi-k3.1-pro", types.RelayFormatClaude, relayconstant.RelayModeChatCompletions, true},
			{"kimi-k3", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, true},
			{"gpt-4o", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, false},
			{"gpt-4o", types.RelayFormatClaude, relayconstant.RelayModeChatCompletions, false},
			{"kimi-k3", types.RelayFormatClaude, relayconstant.RelayModeResponses, false},
			{"kimi-k3", types.RelayFormatGemini, relayconstant.RelayModeChatCompletions, false},
			{"kimi-k3", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponsesCompact, false},
			{"kimi-k3", types.RelayFormatOpenAI, relayconstant.RelayModeEmbeddings, false},
		} {
			info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: channel, UpstreamModelName: tc.model}, RelayFormat: tc.format, RelayMode: tc.mode}
			info.ReadKimiPromptCacheBody([]byte(`{"prompt_cache_options":{"mode":"implicit","ttl":"1h"}}`))
			if got := info.PromptCacheRequestedTTL == "1h"; got != tc.supported {
				t.Fatalf("channel %d, model %s, format %s, mode %d: got TTL %q", channel, tc.model, tc.format, tc.mode, info.PromptCacheRequestedTTL)
			}
		}
	}
}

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
