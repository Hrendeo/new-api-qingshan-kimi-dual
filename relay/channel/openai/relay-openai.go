package openai

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/channel/openrouter"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/tokenkit"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
)

func sendStreamData(c *gin.Context, info *relaycommon.RelayInfo, data string, forceFormat bool, thinkToContent bool) error {
	if data == "" {
		return nil
	}
	if !info.ShouldIncludeUsage && ojson.Get(data, "usage").Exists() {
		dataWithoutUsage, err := ojson.Delete(data, "usage")
		if err != nil {
			return err
		}
		data = dataWithoutUsage
	}

	if !forceFormat && !thinkToContent {
		return helper.StringData(c, data)
	}

	var lastStreamResponse dto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &lastStreamResponse); err != nil {
		return err
	}

	if !thinkToContent {
		return helper.ObjectData(c, lastStreamResponse)
	}

	hasThinkingContent := false
	hasContent := false
	var thinkingContent strings.Builder
	for _, choice := range lastStreamResponse.Choices {
		if len(choice.Delta.GetReasoningContent()) > 0 {
			hasThinkingContent = true
			thinkingContent.WriteString(choice.Delta.GetReasoningContent())
		}
		if len(choice.Delta.GetContentString()) > 0 {
			hasContent = true
		}
	}

	// Handle think to content conversion
	if info.ThinkingContentInfo.IsFirstThinkingContent {
		if hasThinkingContent {
			response := lastStreamResponse.Copy()
			for i := range response.Choices {
				// send `think` tag with thinking content
				response.Choices[i].Delta.SetContentString("<think>\n" + thinkingContent.String())
				response.Choices[i].Delta.ReasoningContent = nil
				response.Choices[i].Delta.Reasoning = nil
			}
			info.ThinkingContentInfo.IsFirstThinkingContent = false
			info.ThinkingContentInfo.HasSentThinkingContent = true
			return helper.ObjectData(c, response)
		}
	}

	if lastStreamResponse.Choices == nil || len(lastStreamResponse.Choices) == 0 {
		return helper.ObjectData(c, lastStreamResponse)
	}

	// Process each choice
	for i, choice := range lastStreamResponse.Choices {
		// Handle transition from thinking to content
		// only send `</think>` tag when previous thinking content has been sent
		if hasContent && !info.ThinkingContentInfo.SendLastThinkingContent && info.ThinkingContentInfo.HasSentThinkingContent {
			response := lastStreamResponse.Copy()
			for j := range response.Choices {
				response.Choices[j].Delta.SetContentString("\n</think>\n")
				response.Choices[j].Delta.ReasoningContent = nil
				response.Choices[j].Delta.Reasoning = nil
			}
			info.ThinkingContentInfo.SendLastThinkingContent = true
			helper.ObjectData(c, response)
		}

		// Convert reasoning content to regular content if any
		if len(choice.Delta.GetReasoningContent()) > 0 {
			lastStreamResponse.Choices[i].Delta.SetContentString(choice.Delta.GetReasoningContent())
			lastStreamResponse.Choices[i].Delta.ReasoningContent = nil
			lastStreamResponse.Choices[i].Delta.Reasoning = nil
		} else if !hasThinkingContent && !hasContent {
			// flush thinking content
			lastStreamResponse.Choices[i].Delta.ReasoningContent = nil
			lastStreamResponse.Choices[i].Delta.Reasoning = nil
		}
	}

	return helper.ObjectData(c, lastStreamResponse)
}

func hasVisibleTextDelta(chunk *dto.ChatCompletionsStreamResponse) bool {
	if chunk == nil {
		return false
	}
	for _, choice := range chunk.Choices {
		if choice.Delta.GetContentString() != "" {
			return true
		}
	}
	return false
}

// Streams with no visible text are timed until they end. A long generation
// with a prompt first text should not produce a slow-first-text diagnostic.
func slowKimiFirstText(start, firstText, ended time.Time) bool {
	if start.IsZero() {
		return false
	}
	if firstText.IsZero() {
		firstText = ended
	}
	return firstText.Sub(start) >= 10*time.Second
}

func OaiStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, common.LogText("invalid response or response body"))
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	model := info.UpstreamModelName
	var responseId string
	var createAt int64 = 0
	var systemFingerprint string
	var containStreamUsage bool
	var responseTextBuilder strings.Builder
	var toolCount int
	var usage = &dto.Usage{}
	var lastStreamData string
	var lastRawStreamData string
	var firstVisibleTextAt time.Time
	var firstReasoningAt time.Time
	immediateChat := info.RelayFormat == types.RelayFormatOpenAI && info.RelayMode == relayconstant.RelayModeChatCompletions
	observeKimiFirstText := info.IsKimiPromptCacheChannel() && info.IsStream && immediateChat
	var secondLastStreamData string // 保留倒数第二个stream data；部分兼容网关把完整usage放在倒数第二个事件
	seenStreamToolCalls := make(map[string]struct{})
	var streamFunctionCallNames []string
	var kimiStream *kimiChatStream
	if immediateChat && info.IsKimiPromptCacheChannel() {
		kimiStream = &kimiChatStream{
			upstreamHeader: resp.Header,
			choices:        make(map[int]struct{}), tools: newKimiToolCallIDs(info),
			stopSequences: kimiRequestStopSequences(info.Request), stopPending: make(map[int]string), stopMatched: make(map[int]bool),
		}
		if len(info.KimiContentStops) != 0 {
			kimiStream.stopSequences = info.KimiContentStops
			kimiStream.localContentStop = true
		}
		kimiStream.includeInternalContent, kimiStream.internalThinkingType = kimiInternalContentRequest(info.Request)
	}
	var usageBuffer *helper.KimiUsageBufferWriter
	var requireMeasuredHeaders bool
	var allowCachedDefault bool
	clientWriter := c.Writer
	reference := 0
	deferCount := false
	if kimiStream != nil {
		mode := c.GetHeader("X-Kimi-Stream-Mode")
		realtime := info.KimiSidecarRealtime(mode) || info.ChannelId == 11 && info.IsKimiStructuredRequestChannel() && mode == "realtime"
		if info.IsKimiSidecarChannel() {
			resp.Header.Del(kimiPromptUsageHeader)
			resp.Header.Del(kimiCachedUsageHeader)
		}
		if realtime && info.IsKimiSidecarChannel() {
			n, pending, cancel := realtimeReference(c, info)
			reference, deferCount = n, pending
			if cancel != nil {
				defer cancel()
			}
		} else {
			reference = kimiReferenceCount(c, info)
		}
		c.Set(referenceContext, reference)
		if reference > 0 {
			if resp.Header == nil {
				resp.Header = make(http.Header)
			}
			referenceHeaders(resp.Header, reference)
		}
		requireMeasuredHeaders = info.IsKimiSidecarChannel() || helper.KimiChannelRequiresUsageHeaders(info.ChannelId)
		allowCachedDefault = requireMeasuredHeaders && len(resp.Header.Values(kimiCachedUsageHeader)) == 0
		hasPrompt := validKimiUsageHeader(resp.Header, kimiPromptUsageHeader)
		hasCached := validKimiUsageHeader(resp.Header, kimiCachedUsageHeader)
		// Headers are committed on the first SSE write. A channel promising
		// measured initial headers must wait even when cache options are omitted.
		waitForWriteSplit := requireMeasuredHeaders && (info.PromptCacheRequestedTTL != "" || info.IsKimiSidecarChannel())
		waitForUsage := waitForWriteSplit || (!(hasPrompt && hasCached) && (requireMeasuredHeaders || (!info.KimiCacheOptionsOmitted && info.ShouldIncludeUsage)))
		if realtime {
			clientWriter.Header().Set("X-Kimi-Stream-Mode", "realtime")
			if info.IsKimiSidecarChannel() {
				clientWriter.Header().Set("X-Kimi-Usage-Availability", "final-event-and-trailers")
				if task := currentReferenceTask(c, info); task != nil && reference > 0 {
					helper.PublishPrefix(c, info, task.ctx, reference)
				}
			}
		} else if waitForUsage {
			if info.IsKimiSidecarChannel() {
				clientWriter.Header().Set("X-Kimi-Stream-Mode", "buffered")
			}
			usageBuffer = helper.NewKimiUsageBufferWriter(clientWriter)
			c.Writer = usageBuffer
			defer func() { c.Writer = clientWriter }()
		}
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if deferCount && !clientWriter.Written() {
			if task := currentReferenceTask(c, info); task != nil {
				select {
				case <-task.done:
					reference, deferCount = task.count, false
					c.Set(referenceContext, reference)
					referenceHeaders(clientWriter.Header(), reference)
					helper.PublishPrefix(c, info, task.ctx, reference)
				default:
				}
			}
		}
		if !immediateChat && lastStreamData != "" {
			if err := HandleStreamFormat(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent); err != nil {
				common.SysLog(common.LogText("error handling stream format: %s", err.Error()))
				sr.Error(err)
			}
		}
		if len(data) > 0 {
			if kimiStream != nil && strings.Contains(data, `"reasoning_tokens"`) {
				data = string(normalizeKimiReasoningCounters([]byte(data)))
			}
			secondLastStreamData = lastRawStreamData
			lastRawStreamData = data

			lastStreamData = data
			chunk := observeStreamChoices(info, data, seenStreamToolCalls, &streamFunctionCallNames)
			if kimiStream != nil && chunk != nil {
				if allowCachedDefault {
					for _, path := range []string{"usage", "choices.0.usage"} {
						if raw := ojson.Get(data, path); raw.IsObject() {
							frame := []byte(`{"usage":` + raw.Raw + `}`)
							if cached, found := kimiCacheReadTotal(frame); found || cached < 0 {
								allowCachedDefault = false
							}
						}
					}
				}
				if !deferCount && chunk.Usage != nil {
					writeKimiStreamUsage(clientWriter, common.StringToByteSlice(data))
					if !clientWriter.Written() {
						referenceHeaders(clientWriter.Header(), reference)
					}
				} else if !deferCount && len(chunk.Choices) == 1 && chunk.Choices[0].FinishReason != nil {
					if choice := ojson.Get(data, "choices.0"); choice.Get("usage").IsObject() {
						writeKimiStreamUsage(clientWriter, []byte(choice.Raw))
						if !clientWriter.Written() {
							referenceHeaders(clientWriter.Header(), reference)
						}
					}
				}
				// A requested TTL can have its authoritative write split in a
				// later summary. Finalize its headers together with settlement.
				if usageBuffer != nil && !usageBuffer.Released() && info.PromptCacheRequestedTTL == "" && !info.IsKimiSidecarChannel() &&
					clientWriter.Header().Get(kimiPromptUsageHeader) != "" && clientWriter.Header().Get(kimiCachedUsageHeader) != "" {
					// Both upstream measurements are known. Resume real-time delivery
					// without waiting for a subsequent summary frame or [DONE].
					if err := usageBuffer.FlushToClient(); err != nil {
						sr.Stop(err)
						return
					}
				}
			}
			if observeKimiFirstText && firstVisibleTextAt.IsZero() && hasVisibleTextDelta(chunk) {
				firstVisibleTextAt = time.Now()
			}
			if observeKimiFirstText && firstReasoningAt.IsZero() && chunk != nil {
				for _, choice := range chunk.Choices {
					if choice.Delta.ReasoningContent != nil && strings.TrimSpace(*choice.Delta.ReasoningContent) != "" {
						firstReasoningAt = time.Now()
						break
					}
				}
			}
			if chunk != nil && chunk.Usage != nil && info.IsKimiPromptCacheChannel() {
				frame := normalizeKimiResponseUsage(info, resp.Header, chunk.Usage, []byte(data), "usage")
				lastStreamData = string(kimiChatCacheAliases(frame))
			}
			if immediateChat {
				// Keep the original frame for settlement even if usage is hidden on the wire.
				var err error
				if kimiStream != nil {
					err = kimiStream.forward(c, info, lastStreamData, chunk)
				} else {
					err = sendChatStreamChunk(c, info, lastStreamData, chunk)
				}
				if err != nil {
					if usageBuffer != nil && usageBuffer.Err() != nil {
						sr.Stop(err)
						return
					}
					sr.Error(err)
				}
			}
			if err := processTokenData(info, data, &responseTextBuilder, &toolCount); err != nil {
				logger.LogError(c, common.LogText("error processing stream token data: %s", err.Error()))
				sr.Error(err)
			}
		}
	})
	if usageBuffer != nil && usageBuffer.Err() != nil {
		return nil, types.NewOpenAIError(usageBuffer.Err(), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	if usageBuffer != nil && !usageBuffer.Released() && requireMeasuredHeaders && info.StreamStatus.EndReason != relaycommon.StreamEndReasonDone &&
		(clientWriter.Header().Get(kimiPromptUsageHeader) == "" || clientWriter.Header().Get(kimiCachedUsageHeader) == "") {
		return nil, types.NewOpenAIError(fmt.Errorf("Kimi stream interrupted before input usage was reported"), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}

	info.StreamStatus.RequireTerminal()
	// forward() strips live usage and saves terminal frames. The only join
	// is here, after visible text and before finish() formats terminal usage.
	if deferCount {
		reference = kimiReferenceCount(c, info)
		c.Set(referenceContext, reference)
	}
	if observeKimiFirstText && slowKimiFirstText(info.StartTime, firstVisibleTextAt, time.Now()) {
		firstSSEMs := int64(-1)
		if info.FirstResponseTime.After(info.StartTime) {
			firstSSEMs = info.FirstResponseTime.Sub(info.StartTime).Milliseconds()
		}
		firstTextMs := int64(-1)
		if !firstVisibleTextAt.IsZero() {
			firstTextMs = firstVisibleTextAt.Sub(info.StartTime).Milliseconds()
		}
		outcome := info.StreamStatus.OutcomeSnapshot()
		logger.LogInfo(c, common.LogText("kimi_stream_first_text request_id=%q channel=%d model=%q first_sse_ms=%d first_text_ms=%d stream_end=%s response_status=%s stream_errors=%t",
			common.GetContextKeyString(c, common.RequestIdKey), info.ChannelId, info.UpstreamModelName,
			firstSSEMs, firstTextMs, outcome.EndReason, outcome.Response, outcome.HasErrors))
	}

	// 处理最后的响应
	shouldSendLastResp := true
	if err := handleLastResponse(lastRawStreamData, &responseId, &createAt, &systemFingerprint, &model, &usage,
		&containStreamUsage, info, &shouldSendLastResp); err != nil {
		logger.LogError(c, common.LogText("error handling last response: %s, lastStreamData: [%s]", err.Error(), lastStreamData))
	}

	// 部分兼容网关把完整的累计usage附在倒数第二个事件上，随后发送一个空的最后事件。
	// 仅当最后一个事件没有有效usage时，回退到倒数第二个事件的完整快照。
	usageFrame := lastRawStreamData
	if !containStreamUsage && secondLastStreamData != "" {
		var streamResp struct {
			Usage *dto.Usage `json:"usage"`
		}
		err := common.Unmarshal([]byte(secondLastStreamData), &streamResp)
		if err == nil && streamResp.Usage != nil &&
			streamResp.Usage.PromptTokens > 0 &&
			(streamResp.Usage.CompletionTokens > 0 || streamResp.Usage.TotalTokens > 0) {
			usage = dto.MergeUsageNonZero(usage, streamResp.Usage)
			containStreamUsage = true
			usageFrame = secondLastStreamData

			if common.DebugEnabled {
				logger.LogDebug(c, "usage extracted from second last SSE: PromptTokens=%d, CompletionTokens=%d, TotalTokens=%d, InputTokens=%d, OutputTokens=%d",
					usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens,
					usage.InputTokens, usage.OutputTokens)
			}
		}
	}
	if kimiStream != nil {
		var aggregate ojson.Result
		if containStreamUsage {
			aggregate = ojson.Get(usageFrame, "usage")
		}
		if measured, frame := kimiStream.settlementUsage(info, aggregate); measured != nil {
			usage, usageFrame, containStreamUsage = measured, frame, true
			writeKimiStreamUsage(clientWriter, []byte(frame))
			if !clientWriter.Written() {
				referenceHeaders(clientWriter.Header(), reference)
			}
		}
	}
	if allowCachedDefault && info.StreamStatus.EndReason == relaycommon.StreamEndReasonDone {
		final := ojson.Get(lastRawStreamData, "usage")
		choices := ojson.Get(lastRawStreamData, "choices")
		if choices.IsArray() && len(choices.Array()) > 0 {
			if len(choices.Array()) != 1 || ojson.Get(lastRawStreamData, "choices.0.finish_reason").String() == "" {
				final = ojson.Result{}
			} else if !final.IsObject() {
				final = ojson.Get(lastRawStreamData, "choices.0.usage")
			}
		}
		if final.IsObject() && kimiCanDefaultCachedTokens([]byte(`{"usage":`+final.Raw+`}`)) {
			prefix := ""
			if clientWriter.Written() {
				prefix = http.TrailerPrefix
			}
			clientWriter.Header().Set(prefix+kimiCachedUsageHeader, "0")
			clientWriter.Header().Set(prefix+kimiCachedSourceHeader, "protocol-default")
			kimiStream.defaultCachedTokens = true
		}
	}

	if requireMeasuredHeaders && usageBuffer != nil && !usageBuffer.Released() &&
		(!validKimiUsageHeader(clientWriter.Header(), kimiPromptUsageHeader) || !validKimiUsageHeader(clientWriter.Header(), kimiCachedUsageHeader)) {
		return nil, types.NewOpenAIError(fmt.Errorf("Kimi stream ended without valid input usage headers"), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		if shouldSendLastResp && !immediateChat {
			_ = sendStreamData(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent)
		}
	}

	if !containStreamUsage {
		usage = service.ResponseText2Usage(c, responseTextBuilder.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		usage.CompletionTokens += toolCount * 7
	}

	applyUsagePostProcessing(info, usage, common.StringToByteSlice(usageFrame))
	var writeSplit *dto.ClaudeCacheCreationUsage
	if info.IsKimiPromptCacheChannel() {
		writeSplit, _ = normalizeKimiCacheWriteSplit(usage, resp.Header, common.StringToByteSlice(usageFrame), info)
	}
	if kimiStream != nil && containStreamUsage {
		body := common.StringToByteSlice(usageFrame)
		if info.IsKimiSidecarChannel() && reference > 0 {
			raw := ojson.GetBytes(body, "usage").Raw
			if !clientWriter.Written() {
				referenceHeaders(clientWriter.Header(), reference)
				referenceReadHeaders(clientWriter.Header(), raw, reference)
			} else {
				late := make(http.Header)
				referenceHeaders(late, reference)
				referenceReadHeaders(late, raw, reference)
				for key := range late {
					if clientWriter.Header().Get(key) == "" {
						clientWriter.Header().Set(http.TrailerPrefix+key, late.Get(key))
					}
				}
			}
		}
		if total, known := kimiCacheWriteTotal(body); known || writeSplit != nil {
			headers := &http.Response{Header: make(http.Header)}
			positive := total > 0 || writeSplit != nil && (writeSplit.Ephemeral5mInputTokens > 0 || writeSplit.Ephemeral1hInputTokens > 0)
			kimiCacheResponseHeaders(headers, usage, info.PromptCacheRequestedTTL, positive, body)
			for _, name := range []string{mshCacheWrite5m, mshCacheWrite1h, "X-Prompt-Cache-Requested-TTL"} {
				if value := headers.Header.Get(name); value != "" {
					if clientWriter.Written() {
						if clientWriter.Header().Get(name) != "" {
							continue
						}
						name = http.TrailerPrefix + name
					}
					clientWriter.Header().Set(name, value)
				}
			}
		}
	}

	for _, name := range streamFunctionCallNames {
		info.CountBillableToolCall(dto.BuildInCallFunctionCall, name)
	}

	if kimiStream != nil {
		if err := kimiStream.finish(c, info); err != nil {
			return usage, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
		}
	}
	HandleFinalResponse(c, info, lastStreamData, responseId, createAt, model, systemFingerprint, usage, containStreamUsage || kimiStream != nil)
	if usageBuffer != nil {
		if err := c.Request.Context().Err(); err != nil {
			return usage, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusBadGateway)
		}
		if err := usageBuffer.FlushToClient(); err != nil {
			return usage, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusBadGateway)
		}
	}
	if observeKimiFirstText && !info.StartTime.IsZero() {
		metrics := map[string]any{"usage_buffer": usageBuffer != nil, "deferred_count": deferCount}
		if !firstReasoningAt.IsZero() {
			metrics["reasoning_in_ms"] = firstReasoningAt.Sub(info.StartTime).Milliseconds()
		}
		if !firstVisibleTextAt.IsZero() {
			metrics["text_in_ms"] = firstVisibleTextAt.Sub(info.StartTime).Milliseconds()
			if usageBuffer != nil && !usageBuffer.ReleasedAt().Before(firstVisibleTextAt) {
				metrics["buffer_ms"] = usageBuffer.ReleasedAt().Sub(firstVisibleTextAt).Milliseconds()
			} else {
				metrics["buffer_ms"] = int64(0)
			}
		}
		info.KimiStreamTiming = metrics
	}

	return usage, nil
}

// Kimi exposes usage on each completed candidate. Content is forwarded as it
// arrives unless the client requests usage headers, which require terminal usage.
type kimiChatStream struct {
	upstreamHeader         http.Header
	defaultCachedTokens    bool
	choices                map[int]struct{}
	terminal               []map[string]json.RawMessage
	summary                map[string]json.RawMessage
	tools                  *kimiToolCallIDs
	metadata               map[string]json.RawMessage
	toolChoices            map[int]bool
	reasoning              map[int]bool
	stopSequences          []string
	localContentStop       bool
	stopPending            map[int]string
	stopMatched            map[int]bool
	includeInternalContent bool
	internalThinkingType   string
	internalPrefixSent     map[int]bool
	visibleReasoning       kimiVisibleReasoning
}

func kimiSingleChoiceRequest(info *relaycommon.RelayInfo) bool {
	request, _ := info.Request.(*dto.GeneralOpenAIRequest)
	return request == nil || request.N == nil || *request.N == 1
}

func (s *kimiChatStream) hasSingleCandidate(info *relaycommon.RelayInfo) bool {
	return len(s.choices) == 1 && kimiSingleChoiceRequest(info)
}

func (s *kimiChatStream) settlementUsage(info *relaycommon.RelayInfo, aggregate ojson.Result) (*dto.Usage, string) {
	raw := s.summary["usage"]
	if s.hasSingleCandidate(info) && len(s.terminal) == 1 {
		candidate := ojson.GetBytes(s.terminal[0]["choices"], "0.usage")
		summary := aggregate
		if !summary.Exists() && len(raw) > 0 {
			summary = ojson.ParseBytes(raw)
		}
		if merged := kimiCandidateUsage(summary, candidate); merged != nil {
			raw = merged
		} else if aggregate.Exists() {
			return nil, ""
		}
	} else if aggregate.Exists() {
		return nil, ""
	}
	if len(raw) == 0 {
		return nil, ""
	}
	frame := `{"usage":` + string(raw) + `}`
	_, hasPrompt := kimiCacheCounter([]byte(frame), []string{"usage.prompt_tokens"})
	_, hasCompletion := kimiCacheCounter([]byte(frame), []string{"usage.completion_tokens"})
	var measured dto.Usage
	if !hasPrompt || !hasCompletion || common.Unmarshal(raw, &measured) != nil {
		return nil, ""
	}
	if s.summary == nil {
		s.summary = maps.Clone(s.metadata)
		s.summary["choices"] = json.RawMessage("[]")
	}
	s.summary["usage"] = raw
	return &measured, frame
}

func kimiRequestStopSequences(request dto.Request) []string {
	chatRequest, ok := request.(*dto.GeneralOpenAIRequest)
	if !ok || chatRequest.Stop == nil {
		return nil
	}
	switch stop := chatRequest.Stop.(type) {
	case string:
		if stop != "" {
			return []string{stop}
		}
	case []any:
		sequences := make([]string, 0, len(stop))
		for _, value := range stop {
			if sequence, ok := value.(string); ok && sequence != "" {
				sequences = append(sequences, sequence)
			}
		}
		return sequences
	case []string:
		return stop
	}
	return nil
}

func (s *kimiChatStream) filterStopContent(index int, content string, terminal bool) (string, bool) {
	if s.stopMatched[index] {
		return "", true
	}
	if len(s.stopSequences) == 0 {
		return content, false
	}
	combined := s.stopPending[index] + content
	if visible, matched := kimiBeforeContentStop(combined, s.stopSequences); matched {
		s.stopMatched[index] = true
		s.stopPending[index] = ""
		return visible, true
	}
	if terminal {
		s.stopPending[index] = ""
		return combined, false
	}
	if !s.localContentStop {
		maxStopRunes := 0
		for _, stop := range s.stopSequences {
			maxStopRunes = max(maxStopRunes, len([]rune(stop)))
		}
		runes := []rune(combined)
		safeRunes := min(len(runes), max(0, len(runes)-maxStopRunes+1))
		s.stopPending[index] = string(runes[safeRunes:])
		return string(runes[:safeRunes]), false
	}
	// Retain only a suffix that could still become a stop sequence. All
	// other text, including the first token, can be sent immediately.
	hold := 0
	for _, stop := range s.stopSequences {
		for n := min(len(combined), len(stop)-1); n > hold; n-- {
			if strings.HasSuffix(combined, stop[:n]) {
				hold = n
				break
			}
		}
	}
	cut := len(combined) - hold
	s.stopPending[index] = strings.Clone(combined[cut:])
	return combined[:cut], false
}

func sendKimiBoundary(c *gin.Context, info *relaycommon.RelayInfo, frame map[string]json.RawMessage, index int, delta any, fields map[string]json.RawMessage) error {
	boundary := maps.Clone(frame)
	choice := map[string]any{"index": index, "delta": delta, "finish_reason": nil}
	for key, raw := range fields {
		choice[key] = raw
	}
	choices, err := common.Marshal([]any{choice})
	if err != nil {
		return err
	}
	boundary["choices"] = choices
	encoded, err := common.Marshal(boundary)
	if err != nil {
		return err
	}
	return sendChatStreamChunk(c, info, string(encoded), nil)
}

func (s *kimiChatStream) forward(c *gin.Context, info *relaycommon.RelayInfo, data string, chunk *dto.ChatCompletionsStreamResponse) error {
	var frame map[string]json.RawMessage
	if err := common.UnmarshalJsonStr(data, &frame); err != nil {
		return err
	}
	if s.metadata == nil {
		s.metadata = make(map[string]json.RawMessage)
		for _, key := range []string{"id", "object", "created", "model", "system_fingerprint"} {
			if raw, ok := frame[key]; ok {
				s.metadata[key] = raw
			}
		}
		if raw, ok := s.metadata["id"]; ok {
			var id string
			if err := common.Unmarshal(raw, &id); err != nil {
				return err
			}
			suffix, validPrefix := strings.CutPrefix(id, "chatcmpl-")
			if _, err := hex.DecodeString(suffix); !validPrefix || len(suffix) != 24 || err != nil {
				id = fmt.Sprintf("chatcmpl-%08x%s", uint32(time.Now().Unix()), common.GetUUID()[:16])
				s.metadata["id"], _ = common.Marshal(id)
			}
		}
	}
	maps.Copy(frame, s.metadata)
	var choices []map[string]json.RawMessage
	if raw, ok := frame["choices"]; ok {
		if err := common.Unmarshal(raw, &choices); err != nil {
			return err
		}
	}
	if chunk != nil && service.ValidUsage(chunk.Usage) {
		s.summary = maps.Clone(frame)
		s.summary["choices"] = json.RawMessage(`[]`)
	}
	delete(frame, "usage")
	if len(choices) == 0 {
		return nil
	}
	live := make([]map[string]json.RawMessage, 0, len(choices))
	finished := make([]map[string]json.RawMessage, 0, len(choices))
	for _, choice := range choices {
		var index int
		if raw, ok := choice["index"]; ok {
			if err := common.Unmarshal(raw, &index); err != nil {
				return err
			}
		}
		if s.stopMatched[index] && !s.localContentStop {
			continue
		}
		_, seen := s.choices[index]
		s.choices[index] = struct{}{}
		var reason *string
		if raw, ok := choice["finish_reason"]; ok {
			if err := common.Unmarshal(raw, &reason); err != nil {
				return err
			}
		}
		var delta map[string]json.RawMessage
		if raw := choice["delta"]; len(raw) > 0 && string(raw) != "null" {
			if err := common.Unmarshal(raw, &delta); err != nil {
				return err
			}
		}
		if delta == nil {
			delta = make(map[string]json.RawMessage)
		}
		if s.internalThinkingType == "disabled" {
			// Provider token annotations may encode hidden reasoning. Rebuild
			// requested internal content below from the visible delta only.
			delete(choice, "internal_content")
			for _, field := range kimiReasoningFields {
				delete(delta, field)
			}
		} else if raw := delta["reasoning_content"]; index == 0 && len(raw) > 0 {
			var text string
			if err := common.Unmarshal(raw, &text); err == nil {
				s.visibleReasoning.add(text)
			}
		}
		var content string
		if raw := delta["content"]; len(raw) > 0 && string(raw) != "null" {
			if err := common.Unmarshal(raw, &content); err != nil {
				return err
			}
		}
		filteredContent, stopMatched := s.filterStopContent(index, content, reason != nil && *reason != "")
		if s.localContentStop && filteredContent != content {
			// Token annotations may expose text past the requested boundary.
			delete(choice, "internal_content")
			delete(choice, "logprobs")
		}
		if raw := choice["logprobs"]; s.internalThinkingType == "disabled" && len(raw) > 0 {
			delete(choice, "logprobs")
			req, _ := info.Request.(*dto.GeneralOpenAIRequest)
			if req != nil && req.LogProbs != nil && *req.LogProbs && content != "" && filteredContent == content {
				// Mixed upstream frames can contain separate scores for reasoning and
				// visible text. Only forward the scores paired with the visible delta.
				if visible := ojson.GetBytes(raw, "content"); visible.IsArray() && len(visible.Array()) > 0 {
					choice["logprobs"] = json.RawMessage(`{"content":` + visible.Raw + `}`)
				}
			}
		}
		if len(s.stopSequences) > 0 {
			delete(delta, "content")
			if filteredContent != "" {
				delta["content"], _ = common.Marshal(filteredContent)
			}
			// Keep reading the real terminal candidate and its usage, even if
			// the visible content already reached a local stop.
			if stopMatched && (!s.localContentStop || reason != nil && (*reason == "length" || *reason == "stop")) {
				stopReason := "stop"
				reason = &stopReason
				choice["finish_reason"], _ = common.Marshal(stopReason)
			}
		}
		if s.tools == nil {
			s.tools = newKimiToolCallIDs(info)
		}
		if err := s.tools.stream(index, delta, reason != nil && *reason != ""); err != nil {
			return err
		}
		if seen {
			delete(delta, "role")
		}
		for _, key := range []string{"function_call", "tool_calls"} {
			if string(delta[key]) == "null" {
				delete(delta, key)
			}
		}
		if !seen {
			// The upstream may combine the role with its first content or tool delta.
			delete(delta, "role")
			if string(delta["content"]) == "null" || string(delta["content"]) == `""` {
				delete(delta, "content")
			}
			if len(delta) == 0 && (reason == nil || *reason == "") {
				delta["role"] = json.RawMessage(`"assistant"`)
				delta["content"] = json.RawMessage(`""`)
			} else if err := sendKimiBoundary(c, info, frame, index, map[string]string{"role": "assistant", "content": ""}, nil); err != nil {
				return err
			}
		}
		if s.toolChoices == nil {
			s.toolChoices = make(map[int]bool)
		}
		if len(delta["tool_calls"]) > 0 {
			s.toolChoices[index] = true
		}
		if len(delta["reasoning_content"]) > 0 || s.toolChoices[index] {
			if string(delta["content"]) == `""` || string(delta["content"]) == "null" {
				delete(delta, "content")
			}
		}
		if s.reasoning == nil {
			s.reasoning = make(map[int]bool)
		}
		var reasoning string
		if raw := delta["reasoning_content"]; len(raw) > 0 {
			if err := common.Unmarshal(raw, &reasoning); err != nil {
				return err
			}
		}
		content = filteredContent
		hasTools := len(delta["tool_calls"]) > 0
		terminalDelta := reason != nil && *reason != ""
		splitReasoning := reasoning != "" && (content != "" || hasTools || terminalDelta)
		splitContent := content != "" && hasTools
		var splitAnnotations *kimiSplitAnnotations
		sendIncrement := func(field string, value json.RawMessage) error {
			if splitAnnotations == nil {
				splitAnnotations = takeKimiSplitAnnotations(choice)
			}
			part := map[string]json.RawMessage{field: value}
			fields := make(map[string]json.RawMessage)
			if err := s.annotateSplitIncrement(fields, part, index, splitAnnotations); err != nil {
				return err
			}
			return sendKimiBoundary(c, info, frame, index, part, fields)
		}
		if splitReasoning {
			if err := sendIncrement("reasoning_content", delta["reasoning_content"]); err != nil {
				return err
			}
			delete(delta, "reasoning_content")
			reasoning = ""
			s.reasoning[index] = true
		}
		if reasoning != "" {
			s.reasoning[index] = true
		} else if s.reasoning[index] && (content != "" || hasTools || terminalDelta) {
			if err := sendKimiBoundary(c, info, frame, index, map[string]string{"reasoning_content": ""}, nil); err != nil {
				return err
			}
			delete(delta, "reasoning_content")
			s.reasoning[index] = false
		} else if content != "" || hasTools {
			delete(delta, "reasoning_content")
		} else if string(delta["reasoning_content"]) == `""` {
			s.reasoning[index] = false
		}
		if splitContent {
			if err := sendIncrement("content", delta["content"]); err != nil {
				return err
			}
			delete(delta, "content")
		}
		openings, err := kimiToolOpenings(delta)
		if err != nil {
			return err
		}
		if len(openings) > 0 {
			raw, err := common.Marshal(openings)
			if err != nil {
				return err
			}
			if err := sendIncrement("tool_calls", raw); err != nil {
				return err
			}
		}
		if splitAnnotations != nil {
			if err := s.annotateSplitIncrement(choice, delta, index, splitAnnotations); err != nil {
				return err
			}
		} else if err := s.addInternalContent(choice, delta, index); err != nil {
			return err
		}
		if seen && len(delta) == 0 && (reason == nil || *reason == "") && len(choice["internal_content"]) == 0 {
			continue
		}
		encodedDelta, err := common.Marshal(delta)
		if err != nil {
			return err
		}
		choice["delta"] = encodedDelta
		if reason == nil || *reason == "" {
			choice["finish_reason"] = json.RawMessage(`null`)
			delete(choice, "usage")
			live = append(live, choice)
			continue
		}
		terminal := maps.Clone(choice)
		terminal["delta"] = json.RawMessage(`{}`)
		finished = append(finished, terminal)
		if len(delta) > 0 {
			choice["finish_reason"] = json.RawMessage(`null`)
			delete(choice, "usage")
			delete(terminal, "internal_content")
			live = append(live, choice)
		}
	}
	for _, choice := range finished {
		terminalFrame := maps.Clone(frame)
		encoded, err := common.Marshal([]map[string]json.RawMessage{choice})
		if err != nil {
			return err
		}
		terminalFrame["choices"] = encoded
		s.terminal = append(s.terminal, terminalFrame)
	}
	for _, choice := range live {
		encoded, err := common.Marshal([]map[string]json.RawMessage{choice})
		if err != nil {
			return err
		}
		frame["choices"] = encoded
		encoded, err = common.Marshal(frame)
		if err != nil {
			return err
		}
		if err := sendChatStreamChunk(c, info, string(encoded), nil); err != nil {
			return err
		}
	}
	return nil
}

var kimiReasoningFields = [...]string{"reasoning_content", "reasoning", "reasoning_details"}

func kimiInternalContentRequest(request dto.Request) (bool, string) {
	chatRequest, ok := request.(*dto.GeneralOpenAIRequest)
	if !ok || chatRequest == nil {
		return false, ""
	}
	include := chatRequest.StreamOptions != nil && chatRequest.StreamOptions.IncludeInternalContent != nil && *chatRequest.StreamOptions.IncludeInternalContent
	thinking := ojson.ParseBytes(chatRequest.THINKING)
	if thinking.Get("type").String() == "disabled" || (!thinking.IsObject() && chatRequest.ReasoningEffort == "none") {
		return include, "disabled"
	}
	return include, "enabled"
}

func kimiHideDisabledThinking(body []byte) ([]byte, error) {
	for i, choice := range ojson.GetBytes(body, "choices").Array() {
		for _, path := range []string{"message.reasoning_content", "message.reasoning", "message.reasoning_details", "internal_content", "logprobs.reasoning_content", "logprobs.reasoning"} {
			if choice.Get(path).Exists() {
				var err error
				body, err = ojson.DeleteBytes(body, fmt.Sprintf("choices.%d.%s", i, path))
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return body, nil
}

type kimiTokenAnnotation struct {
	TokenIDs []int     `json:"token_ids"`
	Logprobs []float64 `json:"logprobs"`
	Source   string    `json:"token_ids_source,omitempty"`
}

type kimiSplitAnnotations struct {
	probs  map[string]json.RawMessage
	tokens kimiTokenAnnotation
}

func takeKimiSplitAnnotations(choice map[string]json.RawMessage) *kimiSplitAnnotations {
	var result kimiSplitAnnotations
	_ = common.Unmarshal(choice["logprobs"], &result.probs)
	delete(choice, "logprobs")
	var entries []kimiTokenAnnotation
	if err := common.Unmarshal(choice["internal_content"], &entries); err == nil {
		for _, entry := range entries {
			if len(entry.TokenIDs) != len(entry.Logprobs) {
				result.tokens = kimiTokenAnnotation{}
				break
			}
			result.tokens.TokenIDs = append(result.tokens.TokenIDs, entry.TokenIDs...)
			result.tokens.Logprobs = append(result.tokens.Logprobs, entry.Logprobs...)
		}
	}
	delete(choice, "internal_content")
	return &result
}

func (s *kimiChatStream) annotateSplitIncrement(choice, delta map[string]json.RawMessage, index int, parts *kimiSplitAnnotations) error {
	var probs map[string]json.RawMessage
	for _, key := range []string{"content", "reasoning_content", "tool_calls"} {
		if len(delta[key]) == 0 || string(delta[key]) == "null" || string(delta[key]) == `""` {
			continue
		}
		if raw := parts.probs[key]; len(raw) > 0 {
			if probs == nil {
				probs = make(map[string]json.RawMessage)
			}
			probs[key] = raw
			delete(parts.probs, key)
		}
	}
	if len(probs) > 0 {
		encoded, err := common.Marshal(probs)
		if err != nil {
			return err
		}
		choice["logprobs"] = encoded
	}
	if !s.includeInternalContent {
		return nil
	}
	first := !s.internalPrefixSent[index]
	if err := s.addInternalContent(choice, delta, index); err != nil {
		return err
	}
	var generated []kimiTokenAnnotation
	raw := choice["internal_content"]
	if len(raw) == 0 || len(parts.tokens.TokenIDs) == 0 {
		return nil
	}
	if err := common.Unmarshal(raw, &generated); err != nil {
		return err
	}
	if len(generated) != 1 {
		return nil
	}
	entry := &generated[0]
	start := 0
	if first {
		prefix, err := kimiInternalPrefix(s.internalThinkingType)
		if err != nil {
			return err
		}
		if len(parts.tokens.TokenIDs) < len(prefix) || !slices.Equal(parts.tokens.TokenIDs[:len(prefix)], prefix) {
			start = len(prefix)
		}
	}
	ids := entry.TokenIDs[start:]
	// A provider's sampled sequence can differ from re-tokenized text. Only
	// associate native probabilities with a part whose token IDs align exactly.
	if len(parts.tokens.TokenIDs) < len(ids) || !slices.Equal(ids, parts.tokens.TokenIDs[:len(ids)]) {
		parts.tokens = kimiTokenAnnotation{}
		return nil
	}
	copy(entry.Logprobs[start:], parts.tokens.Logprobs[:len(ids)])
	parts.tokens.TokenIDs = parts.tokens.TokenIDs[len(ids):]
	parts.tokens.Logprobs = parts.tokens.Logprobs[len(ids):]
	encoded, err := common.Marshal(generated)
	if err == nil {
		choice["internal_content"] = encoded
	}
	return err
}

func (s *kimiChatStream) addInternalContent(choice, delta map[string]json.RawMessage, index int) error {
	if !s.includeInternalContent {
		return nil
	}
	if s.internalPrefixSent == nil {
		s.internalPrefixSent = make(map[int]bool)
	}
	if existing := strings.TrimSpace(string(choice["internal_content"])); existing != "" && existing != "null" && existing != "[]" {
		s.internalPrefixSent[index] = true
		return nil
	}
	var tokenIDs []int
	if !s.internalPrefixSent[index] {
		prefix, err := kimiInternalPrefix(s.internalThinkingType)
		if err != nil {
			return err
		}
		tokenIDs = append(tokenIDs, prefix...)
		s.internalPrefixSent[index] = true
	}
	for _, key := range []string{"reasoning_content", "content"} {
		var text string
		if raw := delta[key]; len(raw) > 0 && string(raw) != "null" {
			if err := common.Unmarshal(raw, &text); err != nil {
				return err
			}
		}
		if text == "" {
			continue
		}
		ids, err := encodeKimiK3Text(text)
		if err != nil {
			return err
		}
		tokenIDs = append(tokenIDs, ids...)
	}
	if len(delta["tool_calls"]) > 0 {
		var calls []struct {
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		}
		if err := common.Unmarshal(delta["tool_calls"], &calls); err != nil {
			return err
		}
		for _, call := range calls {
			for _, text := range []string{call.Function.Name, call.Function.Arguments} {
				if text == "" {
					continue
				}
				ids, err := encodeKimiK3Text(text)
				if err != nil {
					return err
				}
				tokenIDs = append(tokenIDs, ids...)
			}
		}
	}
	if len(tokenIDs) == 0 {
		return nil
	}
	logprobs := make([]float64, len(tokenIDs))
	for i := range logprobs {
		logprobs[i] = -9999
	}
	encoded, err := common.Marshal([]map[string]any{{"token_ids": tokenIDs, "logprobs": logprobs, "token_ids_source": "reencoded_text"}})
	if err != nil {
		return err
	}
	choice["internal_content"] = encoded
	return nil
}

func (s *kimiChatStream) finish(c *gin.Context, info *relaycommon.RelayInfo) error {
	annotate := func(raw json.RawMessage) json.RawMessage {
		if !s.hasSingleCandidate(info) || len(s.terminal) != 1 || s.stopMatched[0] {
			return raw
		}
		return s.visibleReasoning.annotate(raw)
	}
	if s.summary != nil {
		s.summary["usage"] = s.cacheWriteUsage(info, s.summary["usage"])
		usage, err := completeKimiChatUsageDetails(annotate(s.summary["usage"]))
		if err != nil {
			return err
		}
		s.summary["usage"] = usage
		if s.defaultCachedTokens {
			s.summary["usage"] = kimiSetDefaultCachedTokens(usage)
		}
	}
	for _, frame := range s.terminal {
		var choices []map[string]json.RawMessage
		if err := common.Unmarshal(frame["choices"], &choices); err != nil {
			return err
		}
		for _, choice := range choices {
			usage := choice["usage"]
			// Aggregate usage cannot establish per-candidate counts for n > 1.
			if (len(usage) == 0 || string(usage) == "null") && s.hasSingleCandidate(info) && s.summary != nil {
				usage = s.summary["usage"]
			}
			if len(usage) == 0 || string(usage) == "null" {
				continue
			}
			usage, err := completeKimiChatUsageDetails(annotate(s.cacheWriteUsage(info, usage)))
			if err != nil {
				return err
			}
			choice["usage"] = usage
			if s.defaultCachedTokens {
				choice["usage"] = kimiSetDefaultCachedTokens(usage)
			}
		}
		encoded, err := common.Marshal(choices)
		if err != nil {
			return err
		}
		frame["choices"] = encoded
		encoded, err = common.Marshal(frame)
		if err != nil {
			return err
		}
		if err := sendChatStreamChunk(c, info, string(encoded), nil); err != nil {
			return err
		}
	}
	if info.ShouldIncludeUsage && s.summary != nil {
		encoded, err := common.Marshal(s.summary)
		if err != nil {
			return err
		}
		return sendChatStreamChunk(c, info, string(encoded), nil)
	}
	return nil
}

// Stream candidates may carry a complete usage object even when a separate
// aggregate follows. Apply the same cache annotations to each original object.
func (s *kimiChatStream) cacheWriteUsage(info *relaycommon.RelayInfo, raw json.RawMessage) json.RawMessage {
	body := []byte(`{"usage":` + string(raw) + `}`)
	total, measured := kimiCacheWriteTotal(body)
	// A normalized summary may have had contradictory tiers removed. Its
	// zero aggregate must not recreate them when the summary is reused.
	if total < 0 || measured && total == 0 && !kimiBodyHasCacheCreationSplit(body) {
		return raw
	}
	var counters dto.Usage
	if common.Unmarshal(raw, &counters) != nil {
		return raw
	}
	body = normalizeKimiResponseUsage(info, s.upstreamHeader, &counters, body, "usage")
	if info.PromptCacheRequestedTTL != "" && (total > 0 || counters.CacheCreation != nil &&
		(counters.CacheCreation.Ephemeral5mInputTokens > 0 || counters.CacheCreation.Ephemeral1hInputTokens > 0)) {
		if updated, err := ojson.SetBytes(body, "usage.prompt_cache_requested_ttl", info.PromptCacheRequestedTTL); err == nil {
			body = updated
		}
	}
	return json.RawMessage(ojson.GetBytes(body, "usage").Raw)
}

func kimiSetDefaultCachedTokens(raw json.RawMessage) json.RawMessage {
	body, err := ojson.SetBytes(raw, "cached_tokens", 0)
	if err != nil {
		return raw
	}
	body, err = ojson.SetBytes(body, "prompt_tokens_details.cached_tokens", 0)
	if err != nil {
		return raw
	}
	return body
}

func completeKimiChatUsageDetails(usage json.RawMessage) (json.RawMessage, error) {
	var counters map[string]json.RawMessage
	if err := common.Unmarshal(usage, &counters); err != nil {
		return nil, err
	}
	var completionDetails map[string]json.RawMessage
	if raw, ok := counters["completion_tokens_details"]; ok {
		if err := common.Unmarshal(raw, &completionDetails); err != nil {
			return nil, err
		}
	}
	if completionDetails == nil {
		completionDetails = make(map[string]json.RawMessage)
	}
	if _, ok := completionDetails["reasoning_tokens"]; !ok {
		completionDetails["reasoning_tokens"] = json.RawMessage("0")
	}
	encoded, err := common.Marshal(completionDetails)
	if err != nil {
		return nil, err
	}
	counters["completion_tokens_details"] = encoded
	if _, ok := counters["reasoning_tokens"]; !ok {
		counters["reasoning_tokens"] = completionDetails["reasoning_tokens"]
	}

	var promptDetails map[string]json.RawMessage
	if raw, ok := counters["prompt_tokens_details"]; ok {
		if err := common.Unmarshal(raw, &promptDetails); err != nil {
			return nil, err
		}
	}
	if promptDetails == nil {
		promptDetails = make(map[string]json.RawMessage)
	}
	if _, ok := promptDetails["cached_tokens"]; !ok {
		readReported := false
		for _, name := range []string{"cached_tokens", "prompt_cache_hit_tokens", "cache_read_input_tokens"} {
			if _, ok := counters[name]; ok {
				readReported = true
			}
		}
		for _, name := range []string{"cached_tokens", "cache_write_tokens", "cache_creation_input_tokens", "cache_write_tokens_details", "cache_creation"} {
			if _, ok := promptDetails[name]; ok {
				readReported = true
			}
		}
		if raw, ok := counters["input_tokens_details"]; ok {
			var inputDetails map[string]json.RawMessage
			if err := common.Unmarshal(raw, &inputDetails); err != nil {
				return nil, err
			}
			for _, name := range []string{"cached_tokens", "cache_write_tokens", "cache_creation_input_tokens", "cache_write_tokens_details", "cache_creation"} {
				if _, ok := inputDetails[name]; ok {
					readReported = true
				}
			}
		}
		if !readReported {
			promptDetails["cached_tokens"] = json.RawMessage("0")
		}
	}
	encoded, err = common.Marshal(promptDetails)
	if err != nil {
		return nil, err
	}
	counters["prompt_tokens_details"] = encoded
	if _, ok := counters["cached_tokens"]; !ok {
		if _, known := promptDetails["cached_tokens"]; !known {
			return common.Marshal(counters)
		}
		counters["cached_tokens"] = promptDetails["cached_tokens"]
	}
	return common.Marshal(counters)
}

// sendChatStreamChunk forwards a native chat completion event as soon as it arrives.
func sendChatStreamChunk(c *gin.Context, info *relaycommon.RelayInfo, data string, chunk *dto.ChatCompletionsStreamResponse) error {
	data = kimiReferenceWire(data, c.GetInt(referenceContext), info.IsKimiSidecarChannel())
	data = helper.KimiPrefixWire(c, info, data, "chat")
	if !info.ShouldIncludeUsage && chunk != nil && chunk.Usage != nil {
		if len(chunk.Choices) == 0 {
			return nil
		}
		// A provider can place its usage on a content, tool-call, or finish event.
		// Preserve the choice and any provider extension fields in that event.
		withoutUsage, err := ojson.Delete(data, "usage")
		if err != nil {
			return err
		}
		data = withoutUsage
	}
	return HandleStreamFormat(c, info, data, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent)
}

// observeStreamChoices collects billable function call names and records the
// finish reason facts used by health sampling from one parsed chunk.
func observeStreamChoices(info *relaycommon.RelayInfo, data string, seen map[string]struct{}, names *[]string) *dto.ChatCompletionsStreamResponse {
	var streamResponse dto.ChatCompletionsStreamResponse
	if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
		return nil
	}
	for _, choice := range streamResponse.Choices {
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			if *choice.FinishReason == constant.FinishReasonContentFilter {
				info.PerformanceBusinessRejection = true
			}
			info.StreamStatus.MarkCompleted()
		}
		for i, tc := range choice.Delta.ToolCalls {
			name := strings.TrimSpace(tc.Function.Name)
			if name == "" {
				continue
			}
			toolIdx := i
			if tc.Index != nil {
				toolIdx = *tc.Index
			}
			fallbackKey := fmt.Sprintf("index\x00%d\x00%d\x00%s", choice.Index, toolIdx, name)
			activeKey := fmt.Sprintf("active\x00%d\x00%d\x00%s", choice.Index, toolIdx, name)
			callID := strings.TrimSpace(tc.ID)
			if callID != "" {
				idKey := fmt.Sprintf("id\x00%d\x00%s", choice.Index, callID)
				if _, ok := seen[idKey]; ok {
					continue
				}
				seen[idKey] = struct{}{}
				seen[activeKey] = struct{}{}
				if _, delayedID := seen[fallbackKey]; delayedID {
					delete(seen, fallbackKey)
					continue
				}
			} else {
				if _, ok := seen[fallbackKey]; ok {
					continue
				}
				if _, ok := seen[activeKey]; ok {
					continue
				}
				seen[fallbackKey] = struct{}{}
				seen[activeKey] = struct{}{}
			}
			*names = append(*names, name)
		}
	}
	return &streamResponse
}

func OpenaiHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	var simpleResponse dto.OpenAITextResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	logger.LogDebug(c, "upstream response body: %s", responseBody)
	// Unmarshal to simpleResponse
	if info.ChannelType == constant.ChannelTypeOpenRouter && info.ChannelOtherSettings.IsOpenRouterEnterprise() {
		// 尝试解析为 openrouter enterprise
		var enterpriseResponse openrouter.OpenRouterEnterpriseResponse
		err = common.Unmarshal(responseBody, &enterpriseResponse)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
		if enterpriseResponse.Success {
			responseBody = enterpriseResponse.Data
		} else {
			logger.LogError(c, common.LogText("openrouter enterprise response success=false, data: %s", enterpriseResponse.Data))
			return nil, types.NewOpenAIError(fmt.Errorf("openrouter response success=false"), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	}

	if info.IsKimiPromptCacheChannel() && info.RelayFormat == types.RelayFormatOpenAI {
		responseBody = normalizeKimiReasoningCounters(responseBody)
		if info.RelayMode == relayconstant.RelayModeChatCompletions && kimiSingleChoiceRequest(info) {
			root := ojson.ParseBytes(responseBody)
			if root.Get("choices.#").Int() == 1 && root.Get("choices.0.finish_reason").String() != "" {
				if merged := kimiCandidateUsage(root.Get("usage"), root.Get("choices.0.usage")); merged != nil {
					if updated, err := ojson.SetRawBytes(responseBody, "usage", merged); err == nil {
						responseBody = updated
					}
				}
			}
		}
	}
	err = common.Unmarshal(responseBody, &simpleResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := simpleResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	info.ObserveResponseModel(simpleResponse.Model)
	for _, choice := range simpleResponse.Choices {
		if choice.FinishReason == constant.FinishReasonContentFilter {
			info.PerformanceBusinessRejection = true
			common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "openai_finish_reason=content_filter")
			break
		}
	}

	for _, choice := range simpleResponse.Choices {
		for _, tc := range choice.Message.ParseToolCalls() {
			info.CountBillableToolCall(dto.BuildInCallFunctionCall, tc.Function.Name)
		}
	}
	info.ApplyVendorToolUsage(responseBody)

	forceFormat := false
	if info.ChannelSetting.ForceFormat {
		forceFormat = true
	}

	defaultCachedTokens := info.IsKimiPromptCacheChannel() && info.RelayFormat == types.RelayFormatOpenAI &&
		info.RelayMode == relayconstant.RelayModeChatCompletions && helper.KimiChannelRequiresUsageHeaders(info.ChannelId) &&
		len(resp.Header.Values(kimiCachedUsageHeader)) == 0 && kimiCanDefaultCachedTokens(responseBody)
	usageModified := false
	if simpleResponse.Usage.PromptTokens == 0 {
		completionTokens := simpleResponse.Usage.CompletionTokens
		if completionTokens == 0 {
			for _, choice := range simpleResponse.Choices {
				ctkm := tokenkit.Count(info.UpstreamModelName, choice.Message.StringContent()+choice.Message.GetReasoningContent())
				completionTokens += ctkm
			}
		}
		fallbackUsage := &dto.Usage{
			PromptTokens:     info.GetEstimatePromptTokens(),
			CompletionTokens: completionTokens,
			TotalTokens:      info.GetEstimatePromptTokens() + completionTokens,
		}
		simpleResponse.Usage = *fallbackUsage
		usageModified = true
	}

	applyUsagePostProcessing(info, &simpleResponse.Usage, responseBody)

	total, measured := kimiCacheWriteTotal(responseBody)
	if info.IsKimiPromptCacheChannel() {
		responseBody = normalizeKimiResponseUsage(info, resp.Header, &simpleResponse.Usage, responseBody, "usage")
		kimiCacheResponseHeaders(resp, &simpleResponse.Usage, info.PromptCacheRequestedTTL, measured && total > 0, responseBody)
	}

	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		if usageModified {
			usageJSON, err := common.Marshal(simpleResponse.Usage)
			if err != nil {
				return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
			responseBody, err = ojson.SetRawBytes(responseBody, "usage", usageJSON)
			if err != nil {
				return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
		}
		if forceFormat {
			responseBody, err = common.Marshal(simpleResponse)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
		} else {
			break
		}
	case types.RelayFormatClaude:
		convertResult, err := service.ConvertResponse(c, info, types.RelayFormatClaude, &simpleResponse)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		claudeRespStr, err := common.Marshal(convertResult.Value)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = claudeRespStr
		if converted, ok := convertResult.Value.(*dto.ClaudeResponse); ok {
			responseBody, err = info.KimiMessageToolIDs(responseBody, converted.Content)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
		}
	case types.RelayFormatGemini:
		convertResult, err := service.ConvertResponse(c, info, types.RelayFormatGemini, &simpleResponse)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		geminiRespStr, err := common.Marshal(convertResult.Value)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = geminiRespStr
	}

	hasCacheWrites := measured && total > 0
	if info.PromptCacheRequestedTTL != "" && (info.RelayFormat == types.RelayFormatOpenAI || info.RelayFormat == types.RelayFormatClaude) && hasCacheWrites {
		if annotated, err := ojson.SetBytes(responseBody, "usage.prompt_cache_requested_ttl", info.PromptCacheRequestedTTL); err == nil {
			responseBody = annotated
		}
	}
	if info.IsKimiPromptCacheChannel() && info.RelayFormat == types.RelayFormatOpenAI {
		responseBody = kimiChatCacheAliases(responseBody)
		if defaultCachedTokens {
			raw := ojson.GetBytes(responseBody, "usage")
			responseBody, err = ojson.SetRawBytes(responseBody, "usage", kimiSetDefaultCachedTokens([]byte(raw.Raw)))
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
			resp.Header.Set(kimiCachedUsageHeader, "0")
			resp.Header.Set(kimiCachedSourceHeader, "protocol-default")
		}
		responseBody, err = newKimiToolCallIDs(info).response(responseBody)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		if _, thinking := kimiInternalContentRequest(info.Request); thinking == "disabled" {
			responseBody, err = kimiHideDisabledThinking(responseBody)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
		} else if !usageModified {
			responseBody = kimiPlainVisibleReasoning(responseBody)
		}
	}
	if !usageModified {
		if n := kimiReferenceCount(c, info); n > 0 {
			if info.IsKimiSidecarChannel() {
				referenceReadHeaders(resp.Header, ojson.GetBytes(responseBody, "usage").Raw, n)
			}
			responseBody = []byte(kimiReferenceWire(string(responseBody), n, info.IsKimiSidecarChannel()))
			referenceHeaders(resp.Header, n)
		}
	}
	if len(info.KimiContentStops) > 0 {
		responseBody, err = applyKimiPlainStops(responseBody, info.KimiContentStops)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
	}
	service.IOCopyBytesGracefully(c, resp, responseBody)

	return &simpleResponse.Usage, nil
}
