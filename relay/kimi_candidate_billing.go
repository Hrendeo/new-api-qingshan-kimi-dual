package relay

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func reserveKimiCandidates(c *gin.Context, info *relaycommon.RelayInfo, count int) *types.NewAPIError {
	if count < 1 {
		return types.NewErrorWithStatusCode(errors.New("n must be positive"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if info.PriceData.FreeModel {
		return nil
	}
	perCall := info.PriceData.QuotaToPreConsume
	if snap := info.TieredBillingSnapshot; snap != nil {
		perCall = snap.EstimatedQuotaAfterGroup
		if snap.EstimatedBillingUnit == billingexpr.BillingUnitRequest {
			count = 1
		}
	} else if info.PriceData.UsePrice {
		count = 1
	}
	if perCall < 0 || perCall > common.MaxQuota/count {
		return types.NewErrorWithStatusCode(errors.New("candidate reservation exceeds quota range"), types.ErrorCodeModelPriceError, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if perCall == 0 {
		return nil
	}
	return service.PreConsumeBilling(c, perCall*count, info)
}

func settleKimiCandidates(c *gin.Context, info *relaycommon.RelayInfo, usages []*dto.Usage) *dto.Usage {
	return service.PostKimiCandidateQuota(c, info, usages)
}
