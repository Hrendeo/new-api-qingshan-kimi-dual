package relay

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
)

func TextHelper(c *gin.Context, info *relaycommon.RelayInfo) (newAPIError *types.NewAPIError) {
	info.InitChannelMeta(c)

	textReq, ok := info.Request.(*dto.GeneralOpenAIRequest)
	if !ok {
		return types.NewErrorWithStatusCode(fmt.Errorf("invalid request type, expected dto.GeneralOpenAIRequest, got %T", info.Request), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}

	request, err := common.DeepCopy(textReq)
	if err != nil {
		return types.NewError(fmt.Errorf("failed to copy request to GeneralOpenAIRequest: %w", err), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	if request.WebSearchOptions != nil {
		c.Set("chat_completion_web_search_context_size", request.WebSearchOptions.SearchContextSize)
	}

	err = helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}
	if err := helper.ApplyReasoningModelSuffix(c, info, request); err != nil {
		return newConvertRequestFailedError(c, info, err)
	}

	includeUsage := !info.IsKimiPromptCacheChannel()
	// 判断用户是否需要返回使用情况
	if request.StreamOptions != nil {
		includeUsage = request.StreamOptions.IncludeUsage
	}

	// 如果不支持StreamOptions，将StreamOptions设置为nil
	if !info.SupportStreamOptions || !lo.FromPtrOr(request.Stream, false) {
		request.StreamOptions = nil
	} else {
		// 如果支持StreamOptions，且请求中没有设置StreamOptions，根据配置文件设置StreamOptions
		if constant.ForceStreamOption {
			if request.StreamOptions == nil {
				request.StreamOptions = &dto.StreamOptions{}
			}
			request.StreamOptions.IncludeUsage = true
		}
	}

	info.ShouldIncludeUsage = includeUsage

	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)

	passThroughGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled && !info.IsKimiStructuredRequestChannel()
	dualKimiChat := info.ChannelId == 11 &&
		info.IsKimiStructuredRequestChannel() && info.RelayFormat == types.RelayFormatOpenAI &&
		info.RelayMode == relayconstant.RelayModeChatCompletions
	multi := false
	if dualKimiChat {
		for i, message := range request.Messages {
			if message.Role == "tool" && strings.TrimSpace(message.ToolCallId) == "" {
				param := fmt.Sprintf("messages[%d].tool_call_id", i)
				message := param + " is required for a tool message"
				if requestID := c.GetString(common.RequestIdKey); requestID != "" {
					message = common.MessageWithRequestId(message, requestID)
				}
				return types.WithOpenAIError(types.OpenAIError{Message: message, Type: "invalid_request_error", Param: param, Code: string(types.ErrorCodeInvalidRequest)}, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
		}
		if request.Temperature != nil && *request.Temperature != 1 {
			return types.NewErrorWithStatusCode(fmt.Errorf("temperature must equal 1 for this model"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		const maxCompletionTokens = 1 << 20
		if request.MaxCompletionTokens != nil && *request.MaxCompletionTokens > maxCompletionTokens {
			request.MaxCompletionTokens = lo.ToPtr(uint(maxCompletionTokens))
		}
		if request.N != nil && *request.N == 2 {
			multi = info.IsStream || c.GetHeader("X-Kimi-Multi-Candidate") == "1"
			if !multi {
				return types.NewErrorWithStatusCode(fmt.Errorf("n must equal 1 for a standard non-streaming request; set X-Kimi-Multi-Candidate: 1 to enable two candidates"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
		}
	}
	if multi {
		request.N = lo.ToPtr(1)
		if info.IsStream && info.SupportStreamOptions {
			if request.StreamOptions == nil {
				request.StreamOptions = &dto.StreamOptions{}
			}
			request.StreamOptions.IncludeUsage = true
		}
	}
	if info.RelayMode == relayconstant.RelayModeChatCompletions &&
		!passThroughGlobal &&
		!info.ChannelSetting.PassThroughBodyEnabled &&
		!multi && service.ShouldChatCompletionsUseResponsesGlobal(info.ChannelId, info.ChannelType, info.OriginModelName) {
		applySystemPromptIfNeeded(c, info, request)
		usage, newApiErr := textRequestViaResponses(c, info, adaptor, request)
		if newApiErr != nil {
			return newApiErr
		}

		var containAudioTokens = usage.CompletionTokenDetails.AudioTokens > 0 || usage.PromptTokensDetails.AudioTokens > 0
		var containsAudioRatios = ratio_setting.ContainsAudioRatio(info.OriginModelName) || ratio_setting.ContainsAudioCompletionRatio(info.OriginModelName)

		if containAudioTokens && containsAudioRatios {
			service.PostAudioConsumeQuota(c, info, usage, nil)
		} else {
			service.PostTextConsumeQuota(c, info, usage, nil)
		}
		return nil
	}

	var requestBody io.Reader
	var outboundVideoBody []byte
	kimiChat := info.IsKimiPromptCacheChannel() && info.RelayFormat == types.RelayFormatOpenAI && info.RelayMode == relayconstant.RelayModeChatCompletions

	if passThroughGlobal || info.ChannelSetting.PassThroughBodyEnabled {
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		if newAPIError = requestplugin.PassThrough(c, info, storage); newAPIError != nil {
			return newAPIError
		}
		if common.DebugEnabled {
			if debugBytes, bErr := storage.Bytes(); bErr == nil {
				logger.LogDebug(c, "requestBody: %s", debugBytes)
			}
		}
		if info.IsKimiPromptCacheChannel() {
			values, err := common.ReadBodyJSONFields(storage, "prompt_cache_options")
			if err == nil && len(values) == 1 {
				info.ReadKimiPromptCacheOptions([]byte(values[0].Raw))
			}
		}
		requestBody = common.NewReplayableBodyReader(storage)
		if raw, readErr := storage.Bytes(); readErr == nil && kimiVideoFallbackEnabled(info, raw) {
			outboundVideoBody = append([]byte(nil), raw...)
		}
		if kimiChat && slices.ContainsFunc(request.Messages, func(m dto.Message) bool { return m.Role == "user" && !m.IsStringContent() }) {
			raw, readErr := storage.Bytes()
			if readErr != nil {
				return types.NewError(readErr, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
			}
			if normalized := normalizeKimiChatImageURLs(raw); len(normalized) != len(raw) {
				body, closer, bodyErr := relaycommon.NewOutboundJSONBody(normalized)
				if bodyErr != nil {
					return types.NewError(bodyErr, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
				}
				defer closer.Close()
				requestBody = body
			}
		}
	} else {
		convertedRequest, err := adaptor.ConvertOpenAIRequest(c, info, request)
		if err != nil {
			return newConvertRequestFailedError(c, info, err)
		}
		relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)

		if req, ok := convertedRequest.(*dto.GeneralOpenAIRequest); ok {
			applySystemPromptIfNeeded(c, info, req)
		}

		jsonData, err := common.Marshal(convertedRequest)
		if err != nil {
			return types.NewError(err, types.ErrorCodeJsonMarshalFailed, types.ErrOptionWithSkipRetry())
		}

		// remove disabled fields for OpenAI API
		jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		if jsonData, newAPIError = requestplugin.Outbound(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		// apply param override
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				return newAPIErrorFromParamOverride(err)
			}
		}
		if kimiChat && info.GetFinalRequestRelayFormat() == types.RelayFormatOpenAI {
			jsonData = normalizeKimiChatImageURLs(jsonData)
			jsonData, err = info.PrepareKimiContentStops(jsonData)
			if err != nil {
				return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
			}
		}
		if jsonData, newAPIError = prepareKimiBatchImages(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		if newAPIError = requestplugin.Egress(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		if kimiVideoFallbackEnabled(info, jsonData) {
			outboundVideoBody = append([]byte(nil), jsonData...)
		}

		logger.LogDebug(c, "text request body: %s", jsonData)

		info.ReadKimiPromptCacheBody(jsonData)
		body, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		defer closer.Close()
		jsonData = nil
		requestBody = body
	}

	if multi {
		return kimiCandidatePair(c, info, adaptor, request, requestBody)
	}
	if kimiChat && info.IsStream {
		if cancel := openai.PrefetchKimiReference(c, info); cancel != nil {
			defer cancel()
		}
	}
	var httpResp *http.Response
	var resp any
	if outboundVideoBody != nil {
		var apiErr *types.NewAPIError
		var requestErr error
		var response *http.Response
		response, requestErr, apiErr = doKimiVideoNativeFirst(c, info, adaptor, outboundVideoBody)
		if apiErr != nil {
			return apiErr
		}
		if requestErr == nil {
			resp = response
		} else {
			err = requestErr
		}
	} else {
		resp, err = adaptor.DoRequest(c, info, requestBody)
	}
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}

	statusCodeMappingStr := c.GetString("status_code_mapping")

	if resp != nil {
		httpResp = resp.(*http.Response)
		info.IsStream = info.IsStream || strings.HasPrefix(httpResp.Header.Get("Content-Type"), "text/event-stream")
		if httpResp.StatusCode != http.StatusOK {
			newApiErr := service.RelayErrorHandler(c.Request.Context(), httpResp, false)
			// reset status code 重置状态码
			service.ResetStatusCode(newApiErr, statusCodeMappingStr)
			return newApiErr
		}
	}

	usage, newApiErr := adaptor.DoResponse(c, httpResp, info)
	if newApiErr != nil {
		// reset status code 重置状态码
		service.ResetStatusCode(newApiErr, statusCodeMappingStr)
		return newApiErr
	}

	var containAudioTokens = usage.(*dto.Usage).CompletionTokenDetails.AudioTokens > 0 || usage.(*dto.Usage).PromptTokensDetails.AudioTokens > 0
	var containsAudioRatios = ratio_setting.ContainsAudioRatio(info.OriginModelName) || ratio_setting.ContainsAudioCompletionRatio(info.OriginModelName)

	if containAudioTokens && containsAudioRatios {
		service.PostAudioConsumeQuota(c, info, usage.(*dto.Usage), nil)
	} else {
		service.PostTextConsumeQuota(c, info, usage.(*dto.Usage), nil)
	}
	return nil
}
