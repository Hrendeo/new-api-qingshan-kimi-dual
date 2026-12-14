package openai

import (
	"fmt"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
)

func OaiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	// read response body
	var responsesResponse dto.OpenAIResponsesResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	err = common.Unmarshal(responseBody, &responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := responsesResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}
	responseBody, err = info.KimiResponsesCalls.PatchResponse(responseBody, "", true)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}

	responseBody = normalizeKimiResponseUsage(info, resp.Header, responsesResponse.Usage, responseBody, "usage")
	if info.IsKimiPromptCacheChannel() {
		total, ok := kimiCacheWriteTotal(responseBody)
		kimiCacheResponseHeaders(resp, responsesResponse.Usage, info.PromptCacheRequestedTTL, ok && total > 0, responseBody)
	}
	info.ObserveResponseModel(responsesResponse.Model)
	responseBody = echoKimiResponsesTopP(info, responseBody, "")
	responseBody = rewriteSGLangResponsesCreatedAt(info, responseBody, "created_at", responsesResponse.CreatedAt)

	// 写入新的 response body
	service.IOCopyBytesGracefully(c, resp, responseBody)

	// compute usage
	usage := &dto.Usage{}
	service.ApplyResponsesUsage(usage, responsesResponse.Usage)
	// Count actual tool invocations from Output (not tool declarations).
	for _, output := range responsesResponse.Output {
		switch output.Type {
		case dto.BuildInCallWebSearchCall:
			info.CountBillableToolCall(dto.BuildInCallWebSearchCall, "")
		case dto.BuildInCallFileSearchCall:
			info.CountBillableToolCall(dto.BuildInCallFileSearchCall, "")
		case dto.BuildInCallFunctionCall:
			info.CountBillableToolCall(dto.BuildInCallFunctionCall, output.Name)
		}
	}
	info.ApplyVendorToolUsage(responseBody)

	imageCounter := &relaycommon.ImageGenerationCallCounter{}
	for i := range responsesResponse.Output {
		imageCounter.Observe(&responsesResponse.Output[i], &i)
	}
	imageCounter.Commit(info)

	return usage, nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, common.LogText("invalid response or response body"))
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)

	accumulator := service.NewResponsesUsageAccumulator(info)
	var inputSplit *dto.ClaudeCacheCreationUsage
	var measuredID string
	var buffer *helper.KimiUsageBufferWriter
	realtime := info.KimiSidecarRealtime(c.GetHeader("X-Kimi-Stream-Mode"))
	if realtime {
		c.Writer.Header().Set("X-Kimi-Stream-Mode", "realtime")
		helper.PublishKimiInput(c, info)
	} else if info.IsKimiPromptCacheChannel() && (info.IsKimiSidecarChannel() || helper.KimiChannelRequiresUsageHeaders(info.ChannelId)) {
		clientWriter := c.Writer
		buffer = helper.NewKimiUsageBufferWriter(clientWriter)
		c.Writer = buffer
		defer func() { c.Writer = clientWriter }()
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {

		// 检查当前数据是否包含 completed 状态和 usage 信息
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, common.LogText("failed to unmarshal stream response: %s", err.Error()))
			sr.Error(err)
			return
		}
		patched, err := info.KimiResponsesCalls.PatchEvent(data, streamResponse.Type)
		if err != nil {
			sr.Stop(err)
			return
		}
		data = patched
		if streamResponse.Response != nil {
			data = string(echoKimiResponsesTopP(info, []byte(data), "response."))
			u := streamResponse.Response.Usage
			if u != nil && inputSplit != nil && measuredID != "" && measuredID == streamResponse.Response.ID && info.IsKimiPromptCacheChannel() {
				// Earlier input usage belongs to the same response. Only carry a
				// measured pair when the latest snapshot omits the write fields.
				snapshot := []byte(ojson.Get(data, "response").Raw)
				total, reported := kimiCacheWriteTotal(snapshot)
				writes := inputSplit.Ephemeral5mInputTokens + inputSplit.Ephemeral1hInputTokens
				if !kimiBodyHasCacheCreationSplit(snapshot) && total >= 0 && (!reported || total == writes) &&
					(u.InputTokens >= writes || u.PromptTokens >= writes) &&
					len(resp.Header.Values(mshCacheWrite1h))+len(resp.Header.Values(mshCacheWrite5m)) == 0 {
					u.CacheCreation = inputSplit
				}
			}
			data = string(normalizeKimiResponseUsage(info, resp.Header, streamResponse.Response.Usage, []byte(data), "response.usage"))
			if u != nil && info.IsKimiPromptCacheChannel() {
				if split, ok := u.ReportedCacheCreation(); ok && split.Has5m && split.Has1h &&
					(split.Ephemeral5mInputTokens > 0 || split.Ephemeral1hInputTokens > 0) {
					inputSplit, measuredID = &split, streamResponse.Response.ID
				} else {
					inputSplit = nil
				}
			}
			data = string(rewriteSGLangResponsesCreatedAt(info, []byte(data), "response.created_at", streamResponse.Response.CreatedAt))
		}
		accumulator.Observe(&streamResponse, common.StringToByteSlice(data))
		terminal := streamResponse.Type == "response.completed" || streamResponse.Type == "response.done" || streamResponse.Type == "response.incomplete" || streamResponse.Type == "response.failed"
		if realtime && streamResponse.Response != nil && streamResponse.Response.Usage != nil && (terminal || !c.Writer.Written()) {
			publishKimiResponsesInput(c, info, streamResponse.Response.Usage, []byte(ojson.Get(data, "response").Raw))
		}
		if terminal && streamResponse.Response != nil {
			if streamResponse.Response.Usage != nil {
				if buffer != nil && !buffer.Released() {
					body := []byte(ojson.Get(data, "response").Raw)
					total, measured := kimiCacheWriteTotal(body)
					kimiCacheResponseHeaders(&http.Response{Header: buffer.Header()}, streamResponse.Response.Usage, info.PromptCacheRequestedTTL, measured && total > 0, body)
				}
				// Publish the same terminal snapshot on the event in both delivery modes.
				if info.PromptCacheRequestedTTL != "" && !ojson.Get(data, "usage").Exists() {
					if usage := ojson.Get(data, "response.usage"); usage.IsObject() {
						updated, err := ojson.SetRaw(data, "usage", usage.Raw)
						if err != nil {
							sr.Stop(err)
							return
						}
						data = updated
					}
				}
			}
			if buffer != nil && !buffer.Released() {
				if err := buffer.FlushToClient(); err != nil {
					sr.Stop(err)
					return
				}
			}
		}
		data = helper.KimiPrefixWire(c, info, data, "responses")
		if err := helper.ResponseChunkData(c, streamResponse, data); err != nil {
			sr.Stop(err)
			return
		}
		if (streamResponse.Type == "response.completed" || streamResponse.Type == "response.done") &&
			streamResponse.Response != nil && info.StreamStatus.ResponseOutcome() == string(relaycommon.ResponseOutcomeCompleted) {
			sr.Done()
		}
	})

	common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, info.StreamStatus)
	info.StreamStatus.RequireTerminal()
	if buffer != nil && (!buffer.Released() || buffer.Err() != nil) {
		err := buffer.Err()
		if err == nil {
			err = fmt.Errorf("Responses stream ended before its terminal event")
		}
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	return accumulator.Finish(), nil
}

// The Sidecar may send a zero placeholder in response.created. Only publish an
// observed input snapshot. Late counters are trailers, never initial headers.
func publishKimiResponsesInput(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage, body []byte) {
	if n, measured := kimiCacheCounter(body, []string{"usage.prompt_tokens", "usage.input_tokens"}); !measured || n <= 0 {
		return
	}
	total, measured := kimiCacheWriteTotal(body)
	h := make(http.Header)
	kimiCacheResponseHeaders(&http.Response{Header: h}, usage, info.PromptCacheRequestedTTL, measured && total > 0, body)
	out := c.Writer.Header()
	for name := range h {
		value := h.Get(name)
		if c.Writer.Written() {
			if out.Get(name) != "" {
				continue
			}
			name = http.TrailerPrefix + name
		}
		out.Set(name, value)
	}
}

// The client contract echoes its request. Keep the value sent to the
// fixed-sampler backend next to it so both values are observable.
func echoKimiResponsesTopP(info *relaycommon.RelayInfo, payload []byte, prefix string) []byte {
	value := 0.95
	if info.KimiNativeTopPZero && info.KimiEffectiveTopP != nil {
		value = *info.KimiEffectiveTopP
		if value != 0 && !info.KimiResponsesTopPDefaulted {
			return payload
		}
	} else if !info.KimiResponsesTopPDefaulted {
		return payload
	}
	current := ojson.GetBytes(payload, prefix+"top_p")
	if current.Exists() && (current.Type != ojson.Number || (current.Float() != value && current.Float() != 0)) {
		return payload
	}
	body, err := ojson.SetBytes(payload, prefix+"upstream_top_p", value)
	if err != nil {
		return payload
	}
	body, err = ojson.SetBytes(body, prefix+"top_p", 0)
	if err != nil {
		return payload
	}
	return body
}

func rewriteSGLangResponsesCreatedAt(info *relaycommon.RelayInfo, payload []byte, path string, createdAt dto.IntValue) []byte {
	if info.GetChannelType() != constant.ChannelTypeSGLang {
		return payload
	}
	if !ojson.GetBytes(payload, path).Exists() {
		return payload
	}
	patched, err := ojson.SetBytes(payload, path, int(createdAt))
	if err != nil {
		return payload
	}
	return patched
}
