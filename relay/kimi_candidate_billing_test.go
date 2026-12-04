package relay

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
)

func TestKimiCandidateReservationBeforeSubmit(t *testing.T) {
	held := &imageReservation{held: 10, limit: 40}
	info := &relaycommon.RelayInfo{Billing: held}
	info.PriceData.QuotaToPreConsume = 10
	require.Nil(t, reserveKimiCandidates(nil, info, 3))
	require.Equal(t, 30, held.held)
	require.Nil(t, reserveKimiCandidates(nil, info, 3)) // retry retains reservation
	require.Equal(t, 30, held.held)
	require.NotNil(t, reserveKimiCandidates(nil, info, 5))
	require.Equal(t, 30, held.held)
	info.PriceData.QuotaToPreConsume = common.MaxQuota
	require.NotNil(t, reserveKimiCandidates(nil, info, 2))
	require.NotNil(t, reserveKimiCandidates(nil, info, 0))
}
