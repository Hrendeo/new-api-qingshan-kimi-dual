package service

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestKimiCandidatePartialSettlementDebitsOriginatingTokenOnce(t *testing.T) {
	truncate(t)
	const user, token, channel, untouchedToken = 603, 604, 605, 606
	const starting = 10000
	seedUser(t, user, starting)
	seedToken(t, token, user, "candidate-test", starting)
	seedToken(t, untouchedToken, user, "another-token", starting)
	seedChannel(t, channel)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	info := makeRelayInfo(`tier("default", p*2 + c*4)`, 1, 100, 0)
	info.UserId, info.TokenId, info.TokenKey = user, token, "candidate-test"
	info.UserSetting.BillingPreference, info.ForcePreConsume = "wallet_only", true
	info.ChannelMeta = &relaycommon.ChannelMeta{ChannelId: channel}
	info.OriginModelName, info.RelayFormat, info.StartTime = "kimi-k3.1-pro", types.RelayFormatOpenAI, time.Now()
	require.Nil(t, PreConsumeBilling(ctx, 200, info))
	require.Equal(t, starting-200, getTokenRemainQuota(t, token))
	summed := PostKimiCandidateQuota(ctx, info, []*dto.Usage{{PromptTokens: 100, CompletionTokens: 4}, nil})
	require.Equal(t, 104, summed.TotalTokens)
	info.Billing.Refund(ctx)
	require.False(t, info.Billing.NeedsRefund())
	const charged = 108
	require.Equal(t, starting-charged, getUserQuota(t, user))
	require.Equal(t, starting-charged, getTokenRemainQuota(t, token))
	require.Equal(t, starting, getTokenRemainQuota(t, untouchedToken))
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", user, model.LogTypeConsume).Find(&logs).Error)
	require.Len(t, logs, 1)
	require.Equal(t, token, logs[0].TokenId)
	require.Equal(t, channel, logs[0].ChannelId)
	require.Equal(t, charged, logs[0].Quota)
	require.Equal(t, 100, logs[0].PromptTokens)
	require.Equal(t, 4, logs[0].CompletionTokens)
}

func TestKimiCandidateUsageCountsEachNativePromptOnce(t *testing.T) {
	first := &dto.Usage{PromptTokens: 100, CompletionTokens: 3,
		PromptTokensDetails: dto.InputTokenDetails{CacheWriteTokens: 12, CacheCreationInputTokens: 12},
		CacheCreation:       &dto.ClaudeCacheCreationUsage{Ephemeral5mInputTokens: 12, Has5m: true, Has1h: true}}
	second := &dto.Usage{PromptTokens: 190, BillingUsage: &dto.BillingUsage{Source: dto.BillingUsageSourceOAIChat, OpenAIUsage: &dto.Usage{
		PromptTokens: 100, CompletionTokens: 6, PromptTokensDetails: dto.InputTokenDetails{CachedTokens: 12},
		CompletionTokenDetails: dto.OutputTokenDetails{ReasoningTokens: 2}}}}
	total, parts := kimiCandidateUsage([]*dto.Usage{first, nil, second})
	require.Len(t, parts, 2)
	require.Equal(t, 200, total.PromptTokens)
	require.Equal(t, 209, total.TotalTokens)
	require.Equal(t, 12, total.PromptTokensDetails.CacheCreationTokensTotal())
	require.Equal(t, 12, total.PromptTokensDetails.CachedTokens)
	require.Equal(t, 2, total.CompletionTokenDetails.ReasoningTokens)
	require.Nil(t, total.CacheCreation) // second call did not report a full split
	part, list := kimiCandidateUsage([]*dto.Usage{first, nil})
	require.Len(t, list, 1)
	require.Equal(t, 103, part.TotalTokens)
	require.Equal(t, 12, part.CacheCreation.Ephemeral5mInputTokens)
	require.Empty(t, PostKimiCandidateQuota(nil, nil, []*dto.Usage{nil}).TotalTokens)
}

func TestKimiCandidateTierPricesEachPromptIndividually(t *testing.T) {
	info := makeRelayInfo(`len > 150 ? tier("long", p*10) : tier("short", p)`, 1, 100, 5)
	calls := []*dto.Usage{{PromptTokens: 100}, {PromptTokens: 100}}
	total, costs := kimiCandidateTierQuota(info, calls, nil)
	require.Equal(t, []int{50, 50}, costs)
	require.Equal(t, 100, total)
	info = makeRelayInfo(`tier("per_request", fixed(0.01))`, 1, 100, 5)
	total, costs = kimiCandidateTierQuota(info, calls, nil)
	require.Equal(t, []int{5000, 0}, costs)
	require.Equal(t, 5000, total)
}
