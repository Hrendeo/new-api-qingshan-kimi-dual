package newapi

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// Keep the original response readable even if it cannot be used for negotiation.
type peekableResponseBody struct {
	*bufio.Reader
	io.Closer
}

func fixedTopPValidationError(resp *http.Response) bool {
	if resp == nil || resp.StatusCode != http.StatusBadRequest || resp.Body == nil {
		return false
	}
	const limit = 8192
	reader := bufio.NewReaderSize(resp.Body, limit)
	resp.Body = &peekableResponseBody{reader, resp.Body}
	raw, err := reader.Peek(limit)
	if err != io.EOF || !json.Valid(raw) {
		return false
	}
	root := ojson.ParseBytes(raw)
	return len(root.Map()) == 1 && root.Get("error.type").String() == "invalid_request_error" &&
		root.Get("error.param").String() == "top_p" &&
		root.Get("error.message").String() == "top_p is fixed at 0.95 for this model"
}

func (a *Adaptor) doKimiRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (*http.Response, error) {
	resp, err := channel.DoApiRequest(a, c, info, body)
	if err != nil || !info.KimiNativeTopPZero || info.KimiEffectiveTopP == nil || *info.KimiEffectiveTopP != 0 ||
		c.Writer.Written() || c.Request.Context().Err() != nil || len(info.RequestPluginSteps) != 0 || !fixedTopPValidationError(resp) {
		return resp, err
	}
	replay, ok := body.(common.ReplayableBody)
	if !ok {
		return resp, nil
	}
	source, err := replay.NewReader()
	if err != nil {
		return resp, nil
	}
	original, err := io.ReadAll(source)
	source.Close()
	if err != nil {
		return resp, nil
	}
	originalSampler := ojson.GetBytes(original, "top_p")
	if originalSampler.Type != ojson.Number || originalSampler.Float() != 0 {
		return resp, nil
	}
	next, err := ojson.SetBytes(original, "top_p", 0.95)
	if err != nil {
		return resp, nil
	}
	if len(info.ParamOverride) > 0 {
		// Evaluate the candidate against the channel's body and header policy.
		// Non-idempotent transformations cannot safely be replayed here.
		ctx := relaycommon.BuildParamOverrideContext(info)
		originalCtx := relaycommon.BuildParamOverrideContext(info)
		checked, err := relaycommon.ApplyParamOverride(bytes.Clone(next), info.ParamOverride, ctx)
		if err != nil || !bytes.Equal(checked, next) || !reflect.DeepEqual(ctx, originalCtx) {
			return resp, nil
		}
	}
	resp.Body.Close()
	value := 0.95
	info.KimiEffectiveTopP = &value
	info.KimiResponsesTopPDefaulted = true
	return channel.DoApiRequest(a, c, info, bytes.NewReader(next))
}
