package sub2api

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

// Kimi's native Messages contract uses the top-level cache_control. Keep it
// present through the native NewAPI/Sub2API adapter and JSON serialization;
// moving it onto system or message blocks would change the provider contract.
func TestKimiMessagesPreservesTopLevelCacheControl(t *testing.T) {
	for _, model := range []string{"kimi-k3", "kimi-k3.1-pro"} {
		for _, control := range []string{`{"type":"ephemeral"}`, `{"type":"ephemeral","ttl":"5m"}`, `{"type":"ephemeral","ttl":"1h"}`} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/stream=%t", model, control, stream), func(t *testing.T) {
					maxTokens := uint(64)
					request := &dto.ClaudeRequest{
						Model: model, MaxTokens: &maxTokens, Stream: &stream,
						CacheControl: json.RawMessage(control),
						System:       "A stable system prefix.",
						Messages:     []dto.ClaudeMessage{{Role: "user", Content: "Hello"}},
					}
					info := &relaycommon.RelayInfo{
						ChannelMeta:     &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: model},
						OriginModelName: model, RelayFormat: types.RelayFormatClaude, IsStream: stream,
					}
					converted, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, request)
					require.NoError(t, err)
					require.Same(t, request, converted)
					body, err := json.Marshal(converted)
					require.NoError(t, err)
					var fields map[string]json.RawMessage
					require.NoError(t, json.Unmarshal(body, &fields))
					require.JSONEq(t, control, string(fields["cache_control"]))
					require.JSONEq(t, `"A stable system prefix."`, string(fields["system"]))
					require.JSONEq(t, `[{"role":"user","content":"Hello"}]`, string(fields["messages"]))
					info.ReadKimiPromptCacheBody(body)
					wantTTL := "5m"
					if control == `{"type":"ephemeral","ttl":"1h"}` {
						wantTTL = "1h"
					}
					require.Equal(t, wantTTL, info.KimiMessagesCacheTTL)
				})
			}
		}
	}
}

func TestKimiMessagesStructuredCacheAcceptsStringContent(t *testing.T) {
	t.Setenv("KIMI_STRUCTURED_REQUEST_CHANNELS", "11")
	for _, tc := range []struct {
		name, control, system, user string
		channel                     int
	}{
		{"cache shorthand", `{"type":"ephemeral","ttl":"1h"}`, `[{"type":"text","text":"sys"}]`, `[{"type":"text","text":"user"}]`, 11},
		{"uncached shorthand", "", `"sys"`, `"user"`, 11},
		{"other channel", `{"type":"ephemeral"}`, `"sys"`, `"user"`, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const blocks = `[{"type":"text","text":"kept","cache_control":{"type":"ephemeral","ttl":"5m"}}]`
			request := &dto.ClaudeRequest{Model: "kimi-k3.1-pro", System: "sys", CacheControl: json.RawMessage(tc.control),
				Messages: []dto.ClaudeMessage{{Role: "user", Content: "user"}, {Role: "assistant", Content: json.RawMessage(blocks)}}}
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: tc.channel, ChannelType: constant.ChannelTypeSub2API, UpstreamModelName: request.Model}, RelayFormat: types.RelayFormatClaude}
			_, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, request)
			require.NoError(t, err)
			system, err := json.Marshal(request.System)
			require.NoError(t, err)
			require.JSONEq(t, tc.system, string(system))
			user, err := json.Marshal(request.Messages[0].Content)
			require.NoError(t, err)
			require.JSONEq(t, tc.user, string(user))
			require.Equal(t, tc.control, string(request.CacheControl))
			require.Equal(t, json.RawMessage(blocks), request.Messages[1].Content)
		})
	}
}
