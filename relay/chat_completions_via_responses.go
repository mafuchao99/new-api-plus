package relay

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel"
	openaichannel "github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

func advancedCustomHandlesChatToResponses(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if info == nil || info.ChannelType != constant.ChannelTypeAdvancedCustom || info.ChannelOtherSettings.AdvancedCustom == nil {
		return false
	}
	incomingPath := ""
	if c != nil && c.Request != nil && c.Request.URL != nil {
		incomingPath = c.Request.URL.Path
	} else {
		incomingPath = strings.Split(info.RequestURLPath, "?")[0]
	}
	route, ok := info.ChannelOtherSettings.AdvancedCustom.MatchPath(incomingPath)
	return ok && strings.TrimSpace(route.Converter) == dto.AdvancedCustomConverterOpenAIChatCompletionsToOpenAIResponses
}

func shouldRouteChatToResponses(c *gin.Context, info *relaycommon.RelayInfo, hasTools bool, effectiveEffort string) (bool, *types.NewAPIError) {
	if info == nil {
		return false, nil
	}
	// Advanced custom channels with an explicit Chat->Responses route perform the
	// conversion inside their own adaptor; avoid double-converting or rejecting them.
	if advancedCustomHandlesChatToResponses(c, info) {
		return false, nil
	}
	if service.ShouldChatCompletionsUseResponsesGlobal(info.ChannelId, info.ChannelType, info.OriginModelName) ||
		(info.UpstreamModelName != "" && info.UpstreamModelName != info.OriginModelName &&
			service.ShouldChatCompletionsUseResponsesGlobal(info.ChannelId, info.ChannelType, info.UpstreamModelName)) {
		return true, nil
	}
	if !hasTools || !dto.RequiresResponsesForToolCalls(info.UpstreamModelName, effectiveEffort) {
		return false, nil
	}
	switch info.ChannelType {
	case constant.ChannelTypeOpenAI, constant.ChannelTypeAzure, constant.ChannelTypeCodex:
		return true, nil
	case constant.ChannelTypeOpenRouter:
		// OpenRouter translates tool calls on its own Chat Completions endpoint.
		return false, nil
	default:
		baseModel := dto.CanonicalGPT6Model(info.UpstreamModelName)
		if baseModel == "" {
			baseModel = info.UpstreamModelName
		}
		return false, types.NewErrorWithStatusCode(
			fmt.Errorf("%s requires the Responses API for tool calls, which channel type %s does not support", baseModel, constant.GetChannelTypeName(info.ChannelType)),
			types.ErrorCodeInvalidRequest,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}
}

func finalizeGPT6ResponsesJSONAfterOverride(jsonData []byte, info *relaycommon.RelayInfo) ([]byte, *types.NewAPIError) {
	var req dto.OpenAIResponsesRequest
	if err := common.Unmarshal(jsonData, &req); err != nil {
		return jsonData, nil
	}
	rawEffort, logEffort := dto.ResolveResponsesEffectiveReasoningEffort(&req)
	if dto.IsOpenAIGPT6Model(req.Model) {
		if req.Reasoning != nil {
			if err := dto.ValidateGPT6ReasoningEffort(req.Model, req.Reasoning.Effort); err != nil {
				return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
			}
		}
		if err := dto.ValidateGPT6ReasoningEffort(req.Model, rawEffort); err != nil {
			return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		}
		if !strings.EqualFold(rawEffort, "none") {
			var payload map[string]json.RawMessage
			if err := common.Unmarshal(jsonData, &payload); err == nil {
				changed := false
				for _, key := range []string{"temperature", "top_p", "top_logprobs"} {
					if _, exists := payload[key]; exists {
						delete(payload, key)
						changed = true
					}
				}
				if inc, exists := payload["include"]; exists {
					cleaned := dto.StripGPT6ResponsesLogprobsInclude(inc)
					if string(cleaned) != string(inc) {
						if len(cleaned) == 0 {
							delete(payload, "include")
						} else {
							payload["include"] = cleaned
						}
						changed = true
					}
				}
				if changed {
					if encoded, err := common.Marshal(payload); err == nil {
						jsonData = encoded
					}
				}
			}
		}
	}
	if info != nil && logEffort != "" {
		info.ReasoningEffort = logEffort
	}
	return jsonData, nil
}

func finalizeGPT6ChatJSONAfterOverride(jsonData []byte, info *relaycommon.RelayInfo) ([]byte, *types.NewAPIError) {
	var req dto.GeneralOpenAIRequest
	if err := common.Unmarshal(jsonData, &req); err != nil {
		return jsonData, nil
	}
	if info != nil && info.ChannelType != constant.ChannelTypeOpenRouter && dto.IsOpenAIGPT6Model(req.Model) {
		if err := dto.ValidateGPT6ReasoningEffort(req.Model, req.ReasoningEffort); err != nil {
			return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		}
		if !strings.EqualFold(strings.TrimSpace(req.ReasoningEffort), "none") {
			var payload map[string]json.RawMessage
			if err := common.Unmarshal(jsonData, &payload); err == nil {
				changed := false
				for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
					if _, exists := payload[key]; exists {
						delete(payload, key)
						changed = true
					}
				}
				if changed {
					if encoded, err := common.Marshal(payload); err == nil {
						jsonData = encoded
					}
				}
			}
		}
	}
	if info != nil {
		if eff := strings.TrimSpace(req.ReasoningEffort); eff != "" {
			info.ReasoningEffort = eff
		}
	}
	return jsonData, nil
}

func applySystemPromptIfNeeded(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) {
	if info == nil || request == nil {
		return
	}
	if info.ChannelSetting.SystemPrompt == "" {
		return
	}

	systemRole := request.GetSystemRoleName()

	containSystemPrompt := false
	for _, message := range request.Messages {
		if message.Role == systemRole {
			containSystemPrompt = true
			break
		}
	}
	if !containSystemPrompt {
		systemMessage := dto.Message{
			Role:    systemRole,
			Content: info.ChannelSetting.SystemPrompt,
		}
		request.Messages = append([]dto.Message{systemMessage}, request.Messages...)
		return
	}

	if !info.ChannelSetting.SystemPromptOverride {
		return
	}

	common.SetContextKey(c, constant.ContextKeySystemPromptOverride, true)
	for i, message := range request.Messages {
		if message.Role != systemRole {
			continue
		}
		if message.IsStringContent() {
			request.Messages[i].SetStringContent(info.ChannelSetting.SystemPrompt + "\n" + message.StringContent())
			return
		}
		contents := message.ParseContent()
		contents = append([]dto.MediaContent{
			{
				Type: dto.ContentTypeText,
				Text: info.ChannelSetting.SystemPrompt,
			},
		}, contents...)
		request.Messages[i].Content = contents
		return
	}
}

func chatCompletionsViaResponses(c *gin.Context, info *relaycommon.RelayInfo, adaptor channel.Adaptor, request *dto.GeneralOpenAIRequest) (*dto.Usage, *types.NewAPIError) {
	chatJSON, err := common.Marshal(request)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}

	chatJSON, err = relaycommon.RemoveDisabledFields(chatJSON, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}

	if len(info.ParamOverride) > 0 {
		chatJSON, err = relaycommon.ApplyParamOverrideWithRelayInfo(chatJSON, info)
		if err != nil {
			return nil, newAPIErrorFromParamOverride(err)
		}
	}

	var overriddenChatReq dto.GeneralOpenAIRequest
	if err := common.Unmarshal(chatJSON, &overriddenChatReq); err != nil {
		return nil, types.NewError(err, types.ErrorCodeChannelParamOverrideInvalid, types.ErrOptionWithSkipRetry())
	}

	responsesReq, err := service.ChatCompletionsRequestToResponsesRequest(&overriddenChatReq)
	if err != nil {
		return nil, types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	info.AppendRequestConversion(types.RelayFormatOpenAIResponses)

	savedRelayMode := info.RelayMode
	savedRequestURLPath := info.RequestURLPath
	defer func() {
		info.RelayMode = savedRelayMode
		info.RequestURLPath = savedRequestURLPath
	}()

	info.RelayMode = relayconstant.RelayModeResponses
	info.RequestURLPath = "/v1/responses"

	convertedRequest, err := adaptor.ConvertOpenAIResponsesRequest(c, info, *responsesReq)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)

	jsonData, err := common.Marshal(convertedRequest)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}

	jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}

	body, size, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	defer closer.Close()
	jsonData = nil
	info.UpstreamRequestBodySize = size
	var requestBody io.Reader = body

	var httpResp *http.Response
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}
	if resp == nil {
		return nil, types.NewOpenAIError(nil, types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	statusCodeMappingStr := c.GetString("status_code_mapping")

	httpResp = resp.(*http.Response)
	info.IsStream = info.IsStream || strings.HasPrefix(httpResp.Header.Get("Content-Type"), "text/event-stream")
	if httpResp.StatusCode != http.StatusOK {
		newApiErr := service.RelayErrorHandler(c.Request.Context(), httpResp, false)
		service.ResetStatusCode(newApiErr, statusCodeMappingStr)
		return nil, newApiErr
	}

	if info.IsStream {
		usage, newApiErr := openaichannel.OaiResponsesToChatStreamHandler(c, info, httpResp)
		if newApiErr != nil {
			service.ResetStatusCode(newApiErr, statusCodeMappingStr)
			return nil, newApiErr
		}
		return usage, nil
	}

	usage, newApiErr := openaichannel.OaiResponsesToChatHandler(c, info, httpResp)
	if newApiErr != nil {
		service.ResetStatusCode(newApiErr, statusCodeMappingStr)
		return nil, newApiErr
	}
	return usage, nil
}
