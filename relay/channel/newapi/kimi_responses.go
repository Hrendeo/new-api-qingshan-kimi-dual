package newapi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type kimiResponseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (body *kimiResponseBody) Close() error {
	defer body.cancel()
	return body.ReadCloser.Close()
}

// Collect one upstream generation, preserving the terminal provider response
// and its native usage. Never replay tool requests after a partial response.
func collectKimiCustomResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage *dto.Usage, apiErr *types.NewAPIError) {
	defer func() {
		if apiErr != nil {
			types.ErrOptionWithSkipRetry()(apiErr)
		}
	}()
	if resp == nil || resp.Body == nil {
		return nil, types.NewErrorWithStatusCode(fmt.Errorf("missing upstream custom-tool response"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return openai.OaiResponsesHandler(c, info, resp)
	}
	defer service.CloseResponseBodyGracefully(resp)
	scanner := helper.NewStreamScanner(resp.Body)
	var terminal []byte
	failed := false
	for scanner.Scan() {
		if err := c.Request.Context().Err(); err != nil {
			return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeReadResponseBodyFailed, http.StatusBadGateway)
		}
		line := scanner.Bytes()
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		data := bytes.TrimSpace(line[len("data:"):])
		switch ojson.GetBytes(data, "type").String() {
		case "response.completed", "response.incomplete", "response.failed":
			response := ojson.GetBytes(data, "response")
			if !response.IsObject() {
				return nil, types.NewErrorWithStatusCode(fmt.Errorf("upstream terminal event has no response object"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
			}
			terminal = []byte(response.Raw)
			failed = ojson.GetBytes(data, "type").String() == "response.failed"
		case "error":
			return nil, service.RelayErrorHandler(c.Request.Context(), &http.Response{
				StatusCode: http.StatusBadGateway, Header: resp.Header,
				Body: io.NopCloser(bytes.NewReader(data)),
			}, false)
		}
		if terminal != nil {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeReadResponseBodyFailed, http.StatusBadGateway)
	}
	if terminal == nil {
		return nil, types.NewErrorWithStatusCode(fmt.Errorf("upstream custom-tool stream ended without a terminal response"), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	converted := *resp
	if failed {
		return nil, service.RelayErrorHandler(c.Request.Context(), &http.Response{
			StatusCode: http.StatusBadGateway, Header: resp.Header,
			Body: io.NopCloser(bytes.NewReader(terminal)),
		}, false)
	}
	converted.Header = resp.Header.Clone()
	converted.Header.Set("Content-Type", "application/json")
	converted.Header.Del("Content-Length")
	converted.Header.Del("Content-Encoding")
	converted.TransferEncoding = nil
	converted.ContentLength = int64(len(terminal))
	converted.Body = io.NopCloser(bytes.NewReader(terminal))
	return openai.OaiResponsesHandler(c, info, &converted)
}
