package middleware

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const (
	kimiLogprobsModel    = "kimi-k3.1-pro"
	kimiLargeLogprobsKey = "kimi_large_top_logprobs"
)

// Each configured pair is a direct source:target ID. Never follow chains.
func kimiLogprobsTarget(config string, source int) int {
	target := 0
	for rule := range strings.SplitSeq(config, ",") {
		from, to, ok := strings.Cut(rule, ":")
		a, errA := strconv.Atoi(strings.TrimSpace(from))
		b, errB := strconv.Atoi(strings.TrimSpace(to))
		if !ok || errA != nil || errB != nil || a <= 0 || b <= 0 || a == b {
			return 0
		}
		if a == source {
			if target != 0 {
				return 0
			}
			target = b
		}
	}
	return target
}

// Keep the original authorized group and pricing. Only the selected provider
// changes. Target authorization across groups requires a separate opt-in.
func kimiLogprobsChannel(c *gin.Context, source *model.Channel, name string, lookup func(int) (*model.Channel, error), enabled func(string, string, int) bool) *model.Channel {
	if source == nil || name != kimiLogprobsModel || source.Status != common.ChannelStatusEnabled || c.GetString("expected_task_plugin_key") != "" {
		return source
	}
	id := kimiLogprobsTarget(os.Getenv("KIMI_TOP_LOGPROBS_ROUTES"), source.Id)
	group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	if id == 0 || group == "" || group == "auto" || service.RequestPolicy(c).SessionMode == "strict" {
		return source
	}
	constraints := service.GetChannelConstraints(c)
	if _, pinned, _ := constraints.ResolvedPin(); pinned || !enabled(group, name, source.Id) {
		return source
	}
	target, err := lookup(id)
	if err != nil || target == nil || target.Id != id || target.Status != common.ChannelStatusEnabled ||
		!slices.Contains(target.GetModels(), name) || !hasKimiLogprobsKey(target) {
		return source
	}
	if !enabled(group, name, id) {
		if os.Getenv("KIMI_TOP_LOGPROBS_ALLOW_CROSS_GROUP") != "true" || !slices.ContainsFunc(target.GetGroups(), func(g string) bool {
			return g != "" && enabled(g, name, id)
		}) {
			return source
		}
	}
	if ok, _ := model.ChannelSatisfiesFilters(target, name, constraints.Filters); !ok {
		return source
	}
	service.RequestPolicy(c).AddEvent(service.PolicyEvent{
		Group: group, ChannelID: target.Id,
		Decision: service.PolicyDecision{Action: "route", Reason: "top_logprobs_6_20", Source: "channel_" + strconv.Itoa(source.Id)},
	})
	return target
}

func hasKimiLogprobsKey(ch *model.Channel) bool {
	if !ch.ChannelInfo.IsMultiKey {
		return strings.TrimSpace(ch.Key) != ""
	}
	lock := model.GetChannelPollingLock(ch.Id)
	lock.Lock()
	defer lock.Unlock()
	for i, key := range ch.GetKeys() {
		if state, ok := ch.ChannelInfo.MultiKeyStatusList[i]; (!ok || state == common.ChannelStatusEnabled) && strings.TrimSpace(key) != "" {
			return true
		}
	}
	return false
}
