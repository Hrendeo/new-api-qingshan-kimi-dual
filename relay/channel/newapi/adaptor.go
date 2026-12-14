package newapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/claude"
	"github.com/QuantumNous/new-api/relay/channel/gemini"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
)

type Adaptor struct {
	openaiAdaptor         openai.Adaptor
	claudeAdaptor         claude.Adaptor
	geminiAdaptor         gemini.Adaptor
	collectCustomResponse bool
	namedMessagesViaChat  bool
	responsesToolsViaChat bool
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
	a.collectCustomResponse = false
	a.namedMessagesViaChat = false
	a.responsesToolsViaChat = false
	a.openaiAdaptor.Init(info)
	a.claudeAdaptor.Init(info)
	a.geminiAdaptor.Init(info)
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if a.namedMessagesViaChat || a.responsesToolsViaChat {
		return relaycommon.GetFullRequestURL(info.ChannelBaseUrl, "/v1/chat/completions", info.ChannelType), nil
	}
	if info.RelayMode == relayconstant.RelayModeAlphaSearch {
		return relaycommon.GetFullRequestURL(info.ChannelBaseUrl, "/v1/alpha/search", info.ChannelType), nil
	}
	return relaycommon.GetFullRequestURL(info.ChannelBaseUrl, info.RequestURLPath, info.ChannelType), nil
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	if a.namedMessagesViaChat || a.responsesToolsViaChat {
		return a.openaiAdaptor.SetupRequestHeader(c, req, info)
	}
	channel.SetupApiRequestHeader(info, c, req)
	if a.collectCustomResponse {
		req.Set("Accept", "text/event-stream")
	}
	req.Set("Authorization", "Bearer "+info.ApiKey)

	switch info.RelayFormat {
	case types.RelayFormatClaude:
		req.Set("x-api-key", info.ApiKey)
		if req.Get("anthropic-version") == "" {
			anthropicVersion := c.Request.Header.Get("anthropic-version")
			if anthropicVersion == "" {
				anthropicVersion = "2023-06-01"
			}
			req.Set("anthropic-version", anthropicVersion)
		}
	case types.RelayFormatGemini:
		req.Set("x-goog-api-key", info.ApiKey)
	}
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	if err := openai.NormalizeKimiRequest(info, request); err != nil {
		return nil, err
	}
	if info.IsKimiStructuredRequestChannel() && info.RelayFormat == types.RelayFormatOpenAI && info.RelayMode == relayconstant.RelayModeChatCompletions {
		// This proxy only exposes top-level tools to the next generation.
		// Keep the caller's message history intact for retries and accounting.
		var outbound *dto.GeneralOpenAIRequest
		for i, message := range request.Messages {
			if len(message.Tools) == 0 {
				if outbound != nil {
					outbound.Messages = append(outbound.Messages, message)
				}
				continue
			}
			var tools []dto.ToolCallRequest
			if err := common.Unmarshal(message.Tools, &tools); err != nil {
				return nil, err
			}
			if len(tools) == 0 {
				if outbound != nil {
					outbound.Messages = append(outbound.Messages, message)
				}
				continue
			}
			if outbound == nil {
				converted := *request
				converted.Tools = slices.Clone(request.Tools)
				converted.Messages = slices.Clone(request.Messages[:i])
				outbound = &converted
			}
			outbound.Tools = append(outbound.Tools, tools...)
			// Validation requires empty content and the system role here.
			// A message carrying additional metadata still belongs in history.
			if message.Name != nil || message.Prefix != nil || message.ReasoningContent != nil ||
				message.Reasoning != nil || len(message.ToolCalls) != 0 || message.ToolCallId != "" || len(message.Annotations) != 0 {
				message.Tools = nil
				outbound.Messages = append(outbound.Messages, message)
			}
		}
		if outbound != nil {
			request = outbound
		}
		if info.IsKimiSidecarChannel() && info.ChannelBaseUrl == "http://kimi-cache-nexaxis:8080" {
			request = openai.CanonicalizeKimiStrictTools(request)
		}
		if err := normalizeKimiChatContent(request); err != nil {
			return nil, err
		}
	}
	return request, nil
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	openai.NormalizeKimiTopP(info, &request.TopP)
	if info.IsKimiSidecarChannel() && info.IsKimiStructuredRequestChannel() && info.RelayMode == relayconstant.RelayModeResponses && kimiNeedsToolBridge(request) {
		chat, err := kimiResponsesToolsToChat(c, info, request)
		if err != nil {
			return nil, err
		}
		a.responsesToolsViaChat = true
		return chat, nil
	}
	// Kimi proxy backends can serve custom tools through SSE while rejecting
	// the synchronous transport. Keep the caller's synchronous response shape.
	if info.IsKimiPromptCacheChannel() && !info.IsStream {
		for _, tool := range ojson.ParseBytes(request.Tools).Array() {
			if tool.Get("type").String() == "custom" {
				a.collectCustomResponse = true
				stream := true
				request.Stream = &stream
				break
			}
		}
	}
	return request, nil
}

func (a *Adaptor) ConvertEmbeddingRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.EmbeddingRequest) (any, error) {
	return request, nil
}

func (a *Adaptor) ConvertClaudeRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.ClaudeRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	openai.NormalizeKimiTopP(info, &request.TopP)
	if info.IsKimiSidecarChannel() && info.IsKimiStructuredRequestChannel() && request.Tools != nil {
		outbound := *request
		if err := kimiDefaultToolSchemas(&outbound); err != nil {
			return nil, err
		}
		request = &outbound
	}
	if info.IsKimiStructuredRequestChannel() {
		choice, _ := request.ToolChoice.(map[string]any)
		name, _ := choice["name"].(string)
		if len(choice) == 1 && name != "" {
			for _, item := range request.GetTools() {
				tool, _ := item.(map[string]any)
				if tool["name"] != name {
					continue
				}
				// This proxy enforces a named function on its Chat endpoint.
				// Convert the request and reply together, including streamed replies.
				outbound := *request
				outbound.ToolChoice = map[string]any{"type": "tool", "name": name}
				converted, err := a.openaiAdaptor.ConvertClaudeRequest(c, info, &outbound)
				if err != nil {
					return nil, err
				}
				a.namedMessagesViaChat = true
				return converted, nil
			}
		}
	}
	// The configured Kimi processor applies automatic cache breakpoints to
	// text blocks. Messages permits equivalent string shorthand for text.
	if info.IsKimiStructuredRequestChannel() && len(request.CacheControl) > 0 {
		request.System = kimiCacheTextBlock(request.System)
		for i := range request.Messages {
			request.Messages[i].Content = kimiCacheTextBlock(request.Messages[i].Content)
		}
	}
	return a.claudeAdaptor.ConvertClaudeRequest(c, info, request)
}

func kimiCacheTextBlock(content any) any {
	text, ok := content.(string)
	if !ok || text == "" {
		return content
	}
	return []dto.ClaudeMediaMessage{{Type: "text", Text: &text}}
}

func (a *Adaptor) ConvertGeminiRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeminiChatRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	return a.geminiAdaptor.ConvertGeminiRequest(c, info, request)
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	return a.openaiAdaptor.ConvertImageRequest(c, info, request)
}

func (a *Adaptor) ConvertRerankRequest(c *gin.Context, relayMode int, request dto.RerankRequest) (any, error) {
	return nil, errors.New("endpoint not supported")
}

func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	return nil, errors.New("endpoint not supported")
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	if a.collectCustomResponse {
		budget := time.Duration(constant.StreamingTimeout) * time.Second
		if budget <= 0 {
			budget = 300 * time.Second
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), budget)
		original := c.Request
		c.Request = original.WithContext(ctx)
		defer func() { c.Request = original }()
		response, err := a.doKimiRequest(c, info, requestBody)
		if err != nil || response == nil || response.Body == nil {
			cancel()
		} else {
			response.Body = &kimiResponseBody{ReadCloser: response.Body, cancel: cancel}
		}
		setKimiReasoningFallbackHeaders(c, info, response)
		return response, err
	}
	response, err := a.doKimiRequest(c, info, requestBody)
	setKimiReasoningFallbackHeaders(c, info, response)
	return response, err
}

func setKimiReasoningFallbackHeaders(c *gin.Context, info *relaycommon.RelayInfo, response *http.Response) {
	if c == nil || info == nil || response == nil || response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices ||
		info.KimiReasoningEffortFallbackFrom == "" || info.KimiReasoningEffortFallbackTo == "" {
		return
	}
	c.Header("X-Kimi-Reasoning-Effort-Fallback", info.KimiReasoningEffortFallbackFrom+"-to-"+info.KimiReasoningEffortFallbackTo)
	c.Header("X-Kimi-Effective-Reasoning-Effort", info.KimiReasoningEffortFallbackTo)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	if a.responsesToolsViaChat {
		if info.IsStream {
			return openai.OaiChatToResponsesStreamHandler(c, info, resp)
		}
		return openai.OaiChatToResponsesHandler(c, info, resp)
	}
	if a.namedMessagesViaChat {
		return a.openaiAdaptor.DoResponse(c, resp, info)
	}
	if a.collectCustomResponse {
		return collectKimiCustomResponse(c, resp, info)
	}
	switch info.RelayFormat {
	case types.RelayFormatClaude:
		return a.claudeAdaptor.DoResponse(c, resp, info)
	case types.RelayFormatGemini:
		return a.geminiAdaptor.DoResponse(c, resp, info)
	default:
		return a.openaiAdaptor.DoResponse(c, resp, info)
	}
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
