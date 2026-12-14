package common

import (
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

func TestKimiSidecarControlFromSystemBlock(t *testing.T) {
	info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeNewAPI, ChannelId: 19, UpstreamModelName: "kimi-k3.1-pro", kimiSidecar: true}, RelayFormat: types.RelayFormatClaude}
	for _, tt := range []struct{ body, want string }{
		{`{"system":[{"type":"text","text":"long","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":"question"}]}`, "1h"},
		{`{"tools":[{"name":"weather","cache_control":{"type":"ephemeral"}}]}`, "5m"},
		{`{"system":[{"cache_control":{"ttl":"1h"}}],"messages":[{"content":[{"cache_control":{"ttl":"5m"}}]}]}`, ""},
		{`{"system":[{"cache_control":{"ttl":"10h"}}]}`, ""},
	} {
		out, err := info.MaterializeKimiMessagesCacheControl([]byte(tt.body))
		require.NoError(t, err)
		require.Equal(t, tt.want, ojson.GetBytes(out, "cache_control.ttl").String())
		again, err := info.MaterializeKimiMessagesCacheControl(out)
		require.NoError(t, err)
		require.Equal(t, out, again)
		original, err := ojson.DeleteBytes(out, "cache_control")
		require.NoError(t, err)
		require.JSONEq(t, tt.body, string(original))
	}
}

func TestKimiSidecarStreamingModes(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "")
	info := &RelayInfo{ChannelMeta: &ChannelMeta{kimiSidecar: true, ChannelType: constant.ChannelTypeNewAPI, ChannelId: 19, UpstreamModelName: "kimi-k3.1-pro"}, IsStream: true, RelayFormat: types.RelayFormatOpenAI}
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatOpenAIResponses, types.RelayFormatClaude} {
		info.RelayFormat = format
		for _, usage := range []bool{false, true} {
			info.ShouldIncludeUsage = usage
			for _, ttl := range []string{"", "5m", "1h"} {
				info.PromptCacheRequestedTTL, info.KimiMessagesCacheTTL = ttl, ttl
				info.kimiHasCacheControl = ttl != ""
				for _, mode := range []string{"", "realtime", "buffered", "invalid"} {
					require.True(t, info.KimiSidecarRealtime(mode), "format=%s usage=%t ttl=%s mode=%s", format, usage, ttl, mode)
				}
			}
		}
	}
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "true")
	require.False(t, info.KimiSidecarRealtime("realtime"), "client cannot override the server rollback switch")
	t.Setenv("KIMI_SIDECAR_STREAM_BUFFERED", "")
	info.IsStream = false
	require.False(t, info.KimiSidecarRealtime("realtime"))
	info.IsStream, info.kimiSidecar = true, false
	require.False(t, info.KimiSidecarRealtime("realtime"))
}

func TestKimiMessagesAutomaticCacheBreakpoint(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude}
	for _, ttl := range []string{"5m", "1h"} {
		body := []byte(`{"cache_control":{"type":"ephemeral","ttl":"` + ttl + `"},"messages":[{"role":"user","content":[{"type":"text","text":"x"},{"type":"text","text":"question","extra":"preserved"}]}]}`)
		out, err := info.MaterializeKimiMessagesCacheControl(body)
		if err != nil || ojson.GetBytes(out, "cache_control.ttl").String() != ttl || ojson.GetBytes(out, "messages.0.content.0.cache_control").Exists() ||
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

func TestKimiMessagesTTLOnlyProviderCompatibility(t *testing.T) {
	t.Setenv("KIMI_MESSAGES_TTL_ONLY_CHANNELS", "20")
	info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeNewAPI, ChannelId: 20, UpstreamModelName: "kimi-k3.1-pro"}}
	input := []byte(`{"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"content":[{"cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`)
	got, err := info.NormalizeKimiMessagesTTLOnly(input)
	if err != nil || ojson.GetBytes(got, "cache_control.ttl").String() != "1h" ||
		ojson.GetBytes(got, "cache_control.type").Exists() || ojson.GetBytes(got, "messages.0.content.0.cache_control.type").Exists() {
		t.Fatalf("TTL-only compatibility did not normalize cache controls: %s, %v", got, err)
	}
	info.ChannelMeta.ChannelType = constant.ChannelTypeOpenAI
	got, err = info.NormalizeKimiMessagesTTLOnly(input)
	if err != nil || string(got) != string(input) {
		t.Fatalf("non-selected channel was changed: %s, %v", got, err)
	}
}

func TestKimiMessagesTerminalCacheControl(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	info := &RelayInfo{ChannelMeta: &ChannelMeta{ChannelType: constant.ChannelTypeSub2API, ChannelId: 11, UpstreamModelName: "kimi-k3.1-pro"}, RelayFormat: types.RelayFormatClaude}
	const hour = `{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"1h"}}`
	const five = `{"type":"text","text":"x","cache_control":{"type":"ephemeral","ttl":"5m"}}`
	const text = `{"type":"text","text":"tail"}`
	for _, tc := range []struct {
		name, extra, blocks string
		promote             bool
	}{
		{"single", "", hour, true},
		{"mixed", "", five + "," + hour, false},
		{"earlier", "", hour + "," + text, false},
		{"four", "", strings.Repeat(hour+",", 3) + hour, false},
		{"system", `"system":[` + hour + `],`, hour, false},
		{"tool", `"tools":[{"name":"f","cache_control":{"type":"ephemeral"}}],`, hour, false},
		{"five", "", five, true},
		{"default", "", `{"type":"text","text":"x","cache_control":{"type":"ephemeral"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{` + tc.extra + `"messages":[{"role":"user","content":[` + tc.blocks + `]}]}`)
			out, err := info.MaterializeKimiMessagesCacheControl(body)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.promote {
				if string(out) != string(body) {
					t.Fatalf("changed breakpoints: %s", out)
				}
				return
			}
			want := ojson.GetBytes(body, "messages.0.content.0.cache_control").Raw
			if ojson.GetBytes(out, "cache_control").Raw != want || ojson.GetBytes(out, "messages.0.content.0.cache_control").Raw != want {
				t.Fatalf("wrong outbound controls: %s", out)
			}
			again, err := info.MaterializeKimiMessagesCacheControl(out)
			if err != nil || string(again) != string(out) {
				t.Fatalf("second serialization changed controls: %s, %v", again, err)
			}
		})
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
