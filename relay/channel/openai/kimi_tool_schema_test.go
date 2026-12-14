package openai

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	kitreasoning "github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiToolSchemaFiniteArguments(t *testing.T) {
	for _, tc := range []struct {
		name, schema string
		loop         bool
	}{
		{"required", `{"type":"object","properties":{"x":{"$ref":"#"}},"required":["x"]}`, true},
		{"optional", `{"type":"object","properties":{"x":{"$ref":"#"}}}`, false},
		{"mandatory subtree", `{"properties":{"x":{"$ref":"#/$defs/X"}},"$defs":{"X":{"properties":{"n":{"$ref":"#/$defs/X"}},"required":["n"]}}}`, true},
		{"unreachable", `{"type":"object","$defs":{"X":{"$ref":"#/$defs/X"}}}`, false},
		{"mutual", `{"$defs":{"X":{"properties":{"inner":{"$ref":"#/$defs/Y"}},"required":["inner"]},"Y":{"items":{"$ref":"#/$defs/X"},"minItems":1}},"$ref":"#/$defs/X"}`, true},
		{"empty list", `{"type":"array","items":{"$ref":"#"}}`, false},
		{"nonempty list", `{"type":"array","minItems":1,"items":{"$ref":"#"}}`, true},
		{"union", `{"type":["object","null"],"properties":{"n":{"$ref":"#"}},"required":["n"]}`, false},
		{"finite alternative", `{"anyOf":[{"$ref":"#"},{"type":"string"}]}`, false},
		{"permutation", `{"anyOf":[{"type":"string"},{"$ref":"#"}]}`, false},
		{"no alternatives", `{"anyOf":[{"$ref":"#"},{"items":{"$ref":"#"},"minItems":1}]}`, true},
		{"one of", `{"oneOf":[{"$ref":"#"},{"type":"number"}]}`, false},
		{"all of", `{"allOf":[{"$ref":"#"},{"type":"number"}]}`, true},
		{"escaped name", `{"$defs":{"N/~":{"$ref":"#/$defs/N~1~0"}},"$ref":"#/$defs/N~1~0"}`, true},
		{"opaque", `{"description":"required $ref", "enum":[{"$ref":"#"}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := dto.FunctionRequest{Parameters: []byte(tc.schema), Strict: common.GetPointer(true)}
			require.Equal(t, tc.loop, kimiToolSchemaLoops(fn))
			require.Equal(t, tc.schema, string(fn.Parameters))
			fn.Strict = common.GetPointer(false)
			require.False(t, kimiToolSchemaLoops(fn))
		})
	}
}

func TestKimiSidecarToolValidationScope(t *testing.T) {
	t.Setenv("KIMI_SIDECAR_CHANNEL_ID", "")
	t.Setenv("KIMI_SIDECAR_ROUTES", `{"42":{"origin":"https://example.invalid","target":"http://kimi-cache-nexaxis:8080"}}`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "kimi-k3.1-pro")
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeNewAPI)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.invalid")
	const tool = `{"type":"function","function":{"name":"plan","strict":true,"parameters":{"properties":{"next":{"$ref":"#"}},"required":["next"]}}}`
	for _, tc := range []struct{ body, reason string }{
		{`{"tools":[` + tool + `]}`, "tools[0].function.parameters schema"},
		{`{"messages":[{"role":"system","tools":[` + tool + `]}]}`, "messages[0].tools[0].function.parameters schema"},
		{`{"messages":[{"role":"assistant","tool_calls":[{"type":"function","function":{"name":"lookup"}},{"type":"function","function":{"arguments":"{}"}}]}]}`, "messages[0].tool_calls[1].function.name"},
		{`{"messages":[{"role":"assistant","tool_calls":[{"type":"function","function":{"name":" "}}]}]}`, "messages[0].tool_calls[0].function.name"},
		{`{"messages":[{"role":"assistant","tool_calls":[{"type":"custom","custom":{"name":"plan"}}]}]}`, ""},
		{`{"messages":[{"role":"assistant","tool_calls":[{"type":"function","function":{"name":"plan","arguments":"not json"}}]}]}`, ""},
	} {
		for _, id := range []int{42, 43} {
			var request dto.GeneralOpenAIRequest
			require.NoError(t, common.UnmarshalJsonStr(tc.body, &request))
			common.SetContextKey(c, constant.ContextKeyChannelId, id)
			info := &relaycommon.RelayInfo{RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeChatCompletions}
			info.InitChannelMeta(c)
			require.Equal(t, id == 42, info.IsKimiSidecarChannel())
			err := NormalizeKimiRequest(info, &request)
			if id == 42 && tc.reason != "" {
				require.ErrorContains(t, err, tc.reason)
				require.True(t, kitreasoning.IsClientError(err))
			} else {
				require.NoError(t, err)
			}
		}
	}
}
