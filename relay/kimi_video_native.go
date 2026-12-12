package relay

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/requestpatch"
	relaychannel "github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func doKimiVideoNativeFirst(c *gin.Context, info *relaycommon.RelayInfo, adaptor relaychannel.Adaptor, body []byte) (*http.Response, error, *types.NewAPIError) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 100*time.Second)
	defer cancel()
	var pluginErr *types.NewAPIError
	finalize := func(data []byte) ([]byte, error) {
		pluginErr = requestplugin.Egress(c, info, data)
		if pluginErr != nil {
			return nil, errors.New("video fallback blocked by egress policy")
		}
		return data, nil
	}
	send := func(data []byte) (*http.Response, error) {
		replay, closer, err := relaycommon.NewOutboundJSONBody(data)
		if err != nil {
			return nil, err
		}
		defer closer.Close()
		value, err := adaptor.DoRequest(c, info, replay)
		if err != nil {
			return nil, err
		}
		if value == nil {
			return nil, nil
		}
		resp, ok := value.(*http.Response)
		if !ok {
			return nil, errors.New("upstream adaptor returned a non-HTTP response")
		}
		return resp, nil
	}
	_, resp, err := sendKimiVideoWithNativeFallback(ctx, body, info.GetFinalRequestRelayFormat(), requestpatch.MaxBodyBytes(), service.FetchKimiVideoFrames, finalize, send)
	if pluginErr != nil {
		return nil, nil, pluginErr
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, types.NewErrorWithStatusCode(ctx.Err(), types.ErrorCodeInvalidRequest, http.StatusGatewayTimeout, types.ErrOptionWithSkipRetry())
		}
		status := http.StatusBadRequest
		if errors.Is(err, common.ErrRequestBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		return nil, nil, types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, status, types.ErrOptionWithSkipRetry())
	}
	if resp == nil {
		return nil, nil, nil
	}
	return resp, nil, nil
}
