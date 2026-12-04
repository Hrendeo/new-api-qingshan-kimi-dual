package service

import (
	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// Each element is one independent upstream call, never a stream snapshot.
// No usage means no settlement. The caller refunds its outstanding reservation.
func PostKimiCandidateQuota(c *gin.Context, info *relaycommon.RelayInfo, usages []*dto.Usage) *dto.Usage {
	total, parts := kimiCandidateUsage(usages)
	if len(parts) != 0 {
		postTextConsumeQuota(c, info, total, nil, parts)
	}
	return total
}

func kimiCandidateUsage(usages []*dto.Usage) (*dto.Usage, []*dto.Usage) {
	total := &dto.Usage{}
	var parts []*dto.Usage
	var five, hour int
	allFive, allHour := true, true
	for _, raw := range usages {
		u := effectiveBillingUsage(raw)
		if u == nil || u.PromptTokens == 0 && u.CompletionTokens == 0 {
			continue
		}
		parts = append(parts, u)
		total.PromptTokens += u.PromptTokens
		total.CompletionTokens += u.CompletionTokens
		total.InputTokens += u.InputTokens
		total.OutputTokens += u.OutputTokens
		d, sum := u.PromptTokensDetails, &total.PromptTokensDetails
		sum.CachedTokens += max(d.CachedTokens, u.PromptCacheHitTokens)
		sum.CacheWriteTokens += d.CacheCreationTokensTotal()
		sum.TextTokens += d.TextTokens
		sum.AudioTokens += d.AudioTokens
		sum.ImageTokens += d.ImageTokens
		if d.CacheWriteTokensDetails != nil {
			if sum.CacheWriteTokensDetails == nil {
				sum.CacheWriteTokensDetails = &dto.CacheWriteTokenDetails{}
			}
			sum.CacheWriteTokensDetails.TTL30mTokens += d.CacheWriteTokensDetails.TTL30mTokens
			sum.CacheWriteTokensDetails.TTL12hTokens += d.CacheWrite12hTokens()
		}
		out := u.CompletionTokenDetails
		total.CompletionTokenDetails.TextTokens += out.TextTokens
		total.CompletionTokenDetails.ImageTokens += out.ImageTokens
		total.CompletionTokenDetails.AudioTokens += out.AudioTokens
		total.CompletionTokenDetails.ReasoningTokens += out.ReasoningTokens
		split, ok := u.ReportedCacheCreation()
		if !ok {
			split, ok = raw.ReportedCacheCreation()
		}
		five += split.Ephemeral5mInputTokens
		hour += split.Ephemeral1hInputTokens
		allFive = allFive && ok && split.Has5m
		allHour = allHour && ok && split.Has1h
	}
	if len(parts) != 0 && (allFive || allHour) {
		total.CacheCreation = &dto.ClaudeCacheCreationUsage{Has5m: allFive, Has1h: allHour, Source: "candidate_usage_sum"}
		if allFive {
			total.CacheCreation.Ephemeral5mInputTokens = five
		}
		if allHour {
			total.CacheCreation.Ephemeral1hInputTokens = hour
		}
	}
	total.TotalTokens = total.PromptTokens + total.CompletionTokens
	return total, parts
}

// Evaluate the length tier against each actual model context. A sum of
// separate prompts is not the context seen by any candidate.
func kimiCandidateTierQuota(info *relaycommon.RelayInfo, parts []*dto.Usage, used map[string]bool) (int, []int) {
	snap := info.TieredBillingSnapshot
	quota := decimal.Zero
	fixedCharged := 0
	breakdown := make([]int, 0, len(parts))
	for _, part := range parts {
		params := BuildTieredTokenParams(part, false, used)
		_, cost, result := TryTieredSettle(info, params)
		if result == nil {
			// The request reservation covers every candidate; this fallback
			// is for one call only.
			cost = snap.EstimatedQuotaAfterGroup
		}
		// A fixed tariff applies once to the incoming request. If an
		// expression selects several fixed prices, charge only the highest.
		if isFixedPriceSettlement(info, result) {
			fixedPrice := cost
			cost = max(0, fixedPrice-fixedCharged)
			fixedCharged = max(fixedCharged, fixedPrice)
		}
		breakdown = append(breakdown, cost)
		quota = quota.Add(decimal.NewFromInt(int64(cost)))
	}
	sum, clamp := common.QuotaFromDecimalChecked(quota)
	noteQuotaClamp(info, clamp)
	return sum, breakdown
}
