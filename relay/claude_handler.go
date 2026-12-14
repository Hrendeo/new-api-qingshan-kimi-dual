package relay

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"

	"github.com/gin-gonic/gin"
)

func ClaudeHelper(c *gin.Context, info *relaycommon.RelayInfo) (newAPIError *types.NewAPIError) {

	info.InitChannelMeta(c)

	claudeReq, ok := info.Request.(*dto.ClaudeRequest)

	if !ok {
		return types.NewErrorWithStatusCode(fmt.Errorf("invalid request type, expected *dto.ClaudeRequest, got %T", info.Request), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}

	request, err := common.DeepCopy(claudeReq)
	if err != nil {
		return types.NewError(fmt.Errorf("failed to copy request to ClaudeRequest: %w", err), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	err = helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}
	if err := helper.ApplyReasoningModelSuffix(c, info, request); err != nil {
		return newConvertRequestFailedError(c, info, err)
	}

	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)

	if info.ChannelSetting.SystemPrompt != "" {
		if request.System == nil {
			request.SetStringSystem(info.ChannelSetting.SystemPrompt)
		} else if info.ChannelSetting.SystemPromptOverride {
			common.SetContextKey(c, constant.ContextKeySystemPromptOverride, true)
			if request.IsStringSystem() {
				existing := strings.TrimSpace(request.GetStringSystem())
				if existing == "" {
					request.SetStringSystem(info.ChannelSetting.SystemPrompt)
				} else {
					request.SetStringSystem(info.ChannelSetting.SystemPrompt + "\n" + existing)
				}
			} else {
				systemContents := request.ParseSystem()
				newSystem := dto.ClaudeMediaMessage{Type: dto.ContentTypeText}
				newSystem.SetText(info.ChannelSetting.SystemPrompt)
				if len(systemContents) == 0 {
					request.System = []dto.ClaudeMediaMessage{newSystem}
				} else {
					request.System = append([]dto.ClaudeMediaMessage{newSystem}, systemContents...)
				}
			}
		}
	}

	passThroughGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled && !info.IsKimiStructuredRequestChannel()
	convertBody := !passThroughGlobal && !info.ChannelSetting.PassThroughBodyEnabled
	if convertBody {
		if err := prepareKimiMessagesVideo(info, request); err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
	}
	if convertBody && (len(request.ResponsesVideoURLs) > 0 ||
		service.ShouldChatCompletionsUseResponsesGlobal(info.ChannelId, info.ChannelType, info.OriginModelName)) {
		usage, newApiErr := textRequestViaResponses(c, info, adaptor, request)
		if newApiErr != nil {
			return newApiErr
		}

		service.PostTextConsumeQuota(c, info, usage, nil)
		return nil
	}

	var requestBody io.Reader
	var outboundVideoBody []byte
	if passThroughGlobal || info.ChannelSetting.PassThroughBodyEnabled {
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		if newAPIError = requestplugin.PassThrough(c, info, storage); newAPIError != nil {
			return newAPIError
		}
		raw, err := storage.Bytes()
		if err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		info.ReadKimiPromptCacheBody(raw)
		requestBody = common.NewReplayableBodyReader(storage)
		if kimiVideoFallbackEnabled(info, raw) {
			outboundVideoBody = append([]byte(nil), raw...)
		}
	} else {
		convertedRequest, err := adaptor.ConvertClaudeRequest(c, info, request)
		if err != nil {
			return newConvertRequestFailedError(c, info, err)
		}
		relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)
		jsonData, err := common.Marshal(convertedRequest)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		// remove disabled fields for Claude API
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
		if jsonData, newAPIError = prepareKimiBatchImages(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		jsonData, err = info.MaterializeKimiMessagesCacheControl(jsonData)
		if err != nil {
			return newConvertRequestFailedError(c, info, err)
		}
		jsonData, err = info.NormalizeKimiMessagesTTLOnly(jsonData)
		if err != nil {
			return newConvertRequestFailedError(c, info, err)
		}
		if newAPIError = requestplugin.Egress(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		if kimiVideoFallbackEnabled(info, jsonData) {
			outboundVideoBody = append([]byte(nil), jsonData...)
		}

		logger.LogDebug(c, "requestBody: %s", jsonData)
		info.ReadKimiPromptCacheBody(jsonData)
		body, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		defer closer.Close()
		jsonData = nil
		requestBody = body
	}

	statusCodeMappingStr := c.GetString("status_code_mapping")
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
		if cancel := helper.PrefetchKimiInput(c, info, requestBody); cancel != nil {
			defer cancel()
		}
		resp, err = adaptor.DoRequest(c, info, requestBody)
	}
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}

	if resp != nil {
		httpResp = resp.(*http.Response)
		info.IsStream = info.IsStream || strings.HasPrefix(httpResp.Header.Get("Content-Type"), "text/event-stream")
		if httpResp.StatusCode != http.StatusOK {
			newAPIError = service.RelayErrorHandler(c.Request.Context(), httpResp, false)
			// reset status code 重置状态码
			service.ResetStatusCode(newAPIError, statusCodeMappingStr)
			return newAPIError
		}
	}

	usage, newAPIError := adaptor.DoResponse(c, httpResp, info)
	if newAPIError != nil {
		// reset status code 重置状态码
		service.ResetStatusCode(newAPIError, statusCodeMappingStr)
		return newAPIError
	}

	service.PostTextConsumeQuota(c, info, usage.(*dto.Usage), nil)
	return nil
}

func prepareKimiMessagesVideo(info *relaycommon.RelayInfo, request *dto.ClaudeRequest) error {
	if info.ChannelId != 8 || info.ChannelType != constant.ChannelTypeOpenAI ||
		info.OriginModelName != "kimi-k3" || request.Model != "kimi-k3" {
		return nil
	}
	for i, message := range request.Messages {
		if message.Role != "user" {
			continue
		}
		blocks, _ := message.Content.([]any)
		for j, value := range blocks {
			block, _ := value.(map[string]any)
			location, matched := kimiMessagesVideoURL(block)
			if !matched {
				continue
			}
			if location == "" {
				return fmt.Errorf("messages[%d].content[%d]: expected an HTTP(S) video URL or a base64 video source", i, j)
			}
			if request.ResponsesVideoURLs == nil {
				request.ResponsesVideoURLs = make(map[[2]int]string)
			}
			request.ResponsesVideoURLs[[2]int{i, j}] = location
		}
	}
	return nil
}

func kimiMessagesVideoURL(block map[string]any) (string, bool) {
	kind, _ := block["type"].(string)
	source, _ := block["source"].(map[string]any)
	mediaType, _ := source["media_type"].(string)
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	switch kind {
	case "video", "video_url", "input_video":
	case "document", "image":
		if !strings.HasPrefix(mediaType, "video/") {
			return "", false
		}
	default:
		return "", false
	}

	location, _ := block["video_url"].(string)
	if obj, ok := block["video_url"].(map[string]any); ok {
		location, _ = obj["url"].(string)
	}
	if location == "" {
		location, _ = block["url"].(string)
	}
	if location == "" {
		location, _ = source["url"].(string)
	}
	if location == "" && source["type"] == "base64" {
		data, _ := source["data"].(string)
		if strings.HasPrefix(data, "data:") {
			location = data
		} else if data != "" && strings.HasPrefix(mediaType, "video/") {
			location = "data:" + mediaType + ";base64," + data
		}
	}
	location = strings.TrimSpace(location)
	if strings.HasPrefix(location, "data:") {
		header, payload, ok := strings.Cut(location, ",")
		header = strings.ToLower(header)
		if ok && strings.HasPrefix(header, "data:video/") && strings.HasSuffix(header, ";base64") && payload != "" {
			return location, true
		}
	} else if u, err := url.Parse(location); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
		return location, true
	}
	return "", true
}
