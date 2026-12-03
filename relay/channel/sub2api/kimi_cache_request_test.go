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
