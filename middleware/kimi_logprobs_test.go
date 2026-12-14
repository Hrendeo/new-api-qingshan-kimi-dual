package middleware

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiLogprobsRequest(t *testing.T) {
	for _, tc := range []struct {
		extra, path string
		want        bool
	}{
		{`"logprobs":true,"top_logprobs":5`, "chat/completions", false},
		{`"logprobs":true,"top_logprobs":6`, "chat/completions", true},
		{`"logprobs":true,"top_logprobs":20,"stream":true`, "chat/completions", true},
		{`"logprobs":true,"top_logprobs":21`, "chat/completions", false},
		{`"logprobs":false,"top_logprobs":20`, "chat/completions", false},
		{`"logprobs":true,"top_logprobs":"20"`, "chat/completions", false},
		{`"logprobs":true,"top_logprobs":20,"top_logprobs":1`, "chat/completions", false},
		{`"logprobs":true,"top_logprobs":20`, "responses", false},
		{`"nested":{"logprobs":true,"top_logprobs":20}`, "chat/completions", false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		body := `{"model":"kimi-k3.1-pro",` + tc.extra + "}"
		c.Request = httptest.NewRequest("POST", "/v1/"+tc.path, strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		_, err := getModelFromJSONBody(c)
		require.NoError(t, err)
		require.Equal(t, tc.want, c.GetBool(kimiLargeLogprobsKey), body)
		data, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		require.Equal(t, body, string(data))
		require.NoError(t, c.Request.Body.Close())
	}
}

func TestKimiLogprobsRoute(t *testing.T) {
	for _, tc := range []string{"enabled", "same_group", "not_configured", "cross_disabled", "strict", "pin", "no_ability", "channel_disabled", "key_disabled", "wrong_model", "wrong_source"} {
		t.Run(tc, func(t *testing.T) {
			t.Setenv("KIMI_TOP_LOGPROBS_ROUTES", "23:11")
			t.Setenv("KIMI_TOP_LOGPROBS_ALLOW_CROSS_GROUP", "true")
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			common.SetContextKey(c, constant.ContextKeyUsingGroup, "source")
			source := &model.Channel{Id: 23, Status: common.ChannelStatusEnabled}
			target := &model.Channel{Id: 11, Status: common.ChannelStatusEnabled, Group: "dest", Models: kimiLogprobsModel, Key: "test"}
			switch tc {
			case "not_configured":
				t.Setenv("KIMI_TOP_LOGPROBS_ROUTES", "")
			case "cross_disabled", "same_group":
				t.Setenv("KIMI_TOP_LOGPROBS_ALLOW_CROSS_GROUP", "")
			case "strict":
				service.RequestPolicy(c).SessionMode = "strict"
			case "pin":
				service.GetChannelConstraints(c).AddPin(dto.ChannelPin{ChannelId: 23, Source: dto.PinSourceToken})
			case "channel_disabled":
				target.Status = common.ChannelStatusManuallyDisabled
			case "key_disabled":
				target.ChannelInfo.IsMultiKey = true
				target.ChannelInfo.MultiKeyStatusList = map[int]int{0: common.ChannelStatusManuallyDisabled}
			case "wrong_model":
				target.Models = "other"
			case "wrong_source":
				source.Id = 99
			}
			enabled := func(group, name string, id int) bool {
				return (id == 23 && group == "source") || (id == 11 && tc != "no_ability" && (group == "dest" || tc == "same_group"))
			}
			channel := kimiLogprobsChannel(c, source, kimiLogprobsModel, func(id int) (*model.Channel, error) { return target, nil }, enabled)
			if tc == "enabled" || tc == "same_group" {
				require.Same(t, target, channel)
				require.Equal(t, 11, service.RequestPolicy(c).Events()[0].ChannelID)
			} else {
				require.Same(t, source, channel)
			}
			require.Equal(t, "source", common.GetContextKeyString(c, constant.ContextKeyUsingGroup))
		})
	}
	for _, config := range []string{"23:0", "23:23", "23:abc", "23:11,23:12", "xx,23:11"} {
		require.Zero(t, kimiLogprobsTarget(config, 23))
	}
}
