package openai

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

func TestKimiStrictToolCanonical(t *testing.T) {
	for _, tc := range []struct{ name, original, want string }{
		{"partial", `{"properties":{"a":{"type":"number"}},"required":["a","b",""]}`, `{"properties":{"a":{"type":"number"}},"required":["a"]}`},
		{"empty", `{"type":"object","required":["x"]}`, `{"type":"object"}`},
		{"defs", `{"$defs":{"St":{"type":"string","enum":[null,"x",3]}}}`, `{"$defs":{"St":{"type":"string","enum":["x"]}}}`},
		{"enum empty", `{"anyOf":[{"type":["null"],"enum":[false]}]}`, `{"anyOf":[{"type":["null"]}]}`},
		{"numeric", `{"items":{"type":"integer","enum":[1.2,"42",9223372036854775899]}}`, `{"items":{"type":"integer","enum":[9223372036854775899]}}`},
		{"nested", `{"type":"string","anyOf":[{"type":"integer"},{"minLength":1}]}`, `{"type":"string","anyOf":[{"minLength":1,"type":"string"}]}`},
		{"range", `{"minLength":20,"maxLength":25,"anyOf":[{"type":"string","minLength":10,"maxLength":50}]}`, `{"minLength":20,"maxLength":25,"anyOf":[{"type":"string","minLength":20,"maxLength":25}]}`},
		{"type conflict", `{"type":"string","anyOf":[{"type":"integer"}]}`, `{}`},
		{"ordered", `{"properties":{"z":{"const":12345678901234567890},"a.b":{"type":"number","enum":[1,"a"]}}}`, `{"properties":{"z":{"const":12345678901234567890},"a.b":{"type":"number","enum":[1]}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := dto.ToolCallRequest{Type: "function", Function: dto.FunctionRequest{Name: "foo", Parameters: []byte(tc.original), Strict: common.GetPointer(true)}}
			req := &dto.GeneralOpenAIRequest{Tools: []dto.ToolCallRequest{tool}}
			out := CanonicalizeKimiStrictTools(req)
			require.NotSame(t, req, out)
			require.Equal(t, tc.original, string(req.Tools[0].Function.Parameters))
			require.Equal(t, tc.want, string(out.Tools[0].Function.Parameters))
			require.Same(t, out, CanonicalizeKimiStrictTools(out))
			req.Tools[0].Function.Strict = common.GetPointer(false)
			require.Same(t, req, CanonicalizeKimiStrictTools(req))
			req.Tools[0].Function.Strict = nil
			require.Same(t, req, CanonicalizeKimiStrictTools(req))
		})
	}
}
