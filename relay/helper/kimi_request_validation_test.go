package helper

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKimiMessagesCacheControlValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, model := range []string{"kimi-k3", "kimi-k3.1-pro", "claude-sonnet-4"} {
		for _, location := range []string{"root", "system", "messages", "tools"} {
			for _, tc := range []struct {
				name, control, param, allowed string
			}{
				{"readonly", `{"type":"readonly"}`, "cache_control.type", "ephemeral"},
				{"invalid TTL", `{"type":"ephemeral","ttl":"30m"}`, "cache_control.ttl", `"5m" or "1h"`},
				{"missing type", `{"ttl":"1h"}`, "cache_control.type", "ephemeral"},
				{"non-string TTL", `{"type":"ephemeral","ttl":30}`, "cache_control.ttl", `"5m" or "1h"`},
				{"non-object control", `"readonly"`, "cache_control", "ephemeral"},
				{"default TTL", `{"type":"ephemeral"}`, "", ""},
				{"five minutes", `{"type":"ephemeral","ttl":"5m"}`, "", ""},
				{"one hour", `{"type":"ephemeral","ttl":"1h"}`, "", ""},
			} {
				t.Run(model+"/"+location+"/"+tc.name, func(t *testing.T) {
					var control any
					require.NoError(t, common.UnmarshalJsonStr(tc.control, &control))
					request := map[string]any{"model": model, "max_tokens": 32, "messages": []any{map[string]any{"role": "user", "content": "Hi"}}}
					block := map[string]any{"type": "text", "text": "Hi", "cache_control": control}
					switch location {
					case "root":
						request["cache_control"] = control
					case "system":
						request["system"] = []any{block}
					case "messages":
						request["messages"] = []any{map[string]any{"role": "user", "content": []any{block}}}
					case "tools":
						request["tools"] = []any{map[string]any{"name": "lookup", "input_schema": map[string]any{"type": "object"}, "cache_control": control}}
					}
					body, err := common.Marshal(request)
					require.NoError(t, err)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
					c.Request.Header.Set("Content-Type", "application/json")
					parsed, err := GetAndValidateRequest(c, types.RelayFormatClaude)
					if tc.param == "" || model == "claude-sonnet-4" {
						require.NoError(t, err)
						require.NotNil(t, parsed)
						return
					}
					require.Error(t, err)
					apiErr := types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
					assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
					native := apiErr.ToClaudeError()
					assert.Equal(t, "invalid_request_error", native.Type)
					assert.Equal(t, tc.param, native.Param)
					assert.Contains(t, native.Message, tc.allowed)
					assert.Equal(t, tc.param, apiErr.ToOpenAIError().Param)
					encoded, err := common.Marshal(native)
					require.NoError(t, err)
					assert.Contains(t, string(encoded), `"param":"`+tc.param+`"`)
				})
			}
		}
	}
}

func TestKimiMessagesCacheControlIgnoresToolInputAndSchema(t *testing.T) {
	body := []byte(`{"model":"kimi-k3.1-pro","messages":[{"role":"assistant","content":[{"type":"tool_use","name":"test","id":"tool_0","input":{"cache_control":{"type":"readonly"}}}]}],"tools":[{"name":"test","input_schema":{"type":"object","properties":{"cache_control":{"type":"string"}}}}]}`)
	require.Nil(t, validateKimiMessagesCacheControls(body))
}

func TestKimiResponsesToolChoiceValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, model := range []string{"kimi-k3", "kimi-k3.1-pro", "gpt-4o"} {
		for _, stream := range []bool{false, true} {
			for _, withTools := range []bool{false, true} {
				for _, tc := range []struct {
					name   string
					choice any
					valid  bool
				}{
					{"required", "required", false},
					{"none", "none", false},
					{"other string", "unsupported", false},
					{"auto", "auto", true},
					{"omitted", nil, true},
					{"custom", map[string]any{"type": "custom", "name": "apply_patch"}, true},
					{"function", map[string]any{"type": "function", "name": "lookup"}, true},
				} {
					t.Run(model+"/"+tc.name, func(t *testing.T) {
						request := map[string]any{"model": model, "input": "Hi", "stream": stream}
						if tc.choice != nil {
							request["tool_choice"] = tc.choice
						}
						if withTools {
							request["tools"] = []any{map[string]any{"type": "function", "name": "lookup", "parameters": map[string]any{"type": "object"}}}
						}
						body, err := common.Marshal(request)
						require.NoError(t, err)
						c, _ := gin.CreateTestContext(httptest.NewRecorder())
						c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
						c.Request.Header.Set("Content-Type", "application/json")
						parsed, err := GetAndValidateRequest(c, types.RelayFormatOpenAIResponses)
						if tc.valid || model == "gpt-4o" {
							require.NoError(t, err)
							require.NotNil(t, parsed)
							return
						}
						require.Error(t, err)
						apiErr := types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
						assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
						native := apiErr.ToOpenAIError()
						assert.Equal(t, "invalid_request_error", native.Type)
						assert.Equal(t, "tool_choice", native.Param)
						assert.Contains(t, native.Message, `"auto"`)
						assert.Equal(t, "tool_choice", apiErr.ToClaudeError().Param)
					})
				}
			}
		}
	}
}
