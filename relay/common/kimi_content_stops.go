package common

import (
	"github.com/MoeForge/moego/ojson"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// Nexaxis matches stop sequences in reasoning too. Extract the final values
// after overrides, keeping them on this attempt only. Leave malformed or
// unsupported stop options intact for upstream validation.
func (info *RelayInfo) PrepareKimiContentStops(body []byte) ([]byte, error) {
	if !info.IsKimiSidecarChannel() || info.ChannelBaseUrl != "http://kimi-cache-nexaxis:8080" ||
		info.RelayFormat != types.RelayFormatOpenAI || info.RelayMode != relayconstant.RelayModeChatCompletions {
		return body, nil
	}
	info.KimiContentStops = nil
	stop := ojson.GetBytes(body, "stop")
	if stop.Type != ojson.String && !stop.IsArray() {
		return body, nil
	}
	values := stop.Array()
	if len(values) < 1 || len(values) > 4 {
		return body, nil
	}
	sequences := make([]string, 0, len(values))
	for _, v := range values {
		if v.Type != ojson.String || v.String() == "" || len(v.String()) > 1024 {
			return body, nil
		}
		sequences = append(sequences, v.String())
	}
	out, err := ojson.DeleteBytes(body, "stop")
	if err != nil {
		return nil, err
	}
	info.KimiContentStops = sequences
	return out, nil
}
