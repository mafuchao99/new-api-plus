package relay

import (
	"bytes"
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
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/reasoning"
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
	// Advanced custom channels define their own per-path converter. Never let
	// global Chat->Responses policy double-convert an explicit Responses route or
	// send a Responses body to a Chat-only upstream URL.
	if info.ChannelType == constant.ChannelTypeAdvancedCustom {
		if advancedCustomHandlesChatToResponses(c, info) {
			return false, nil
		}
		if hasTools && dto.RequiresResponsesForToolCalls(info.UpstreamModelName, effectiveEffort) {
			baseModel := dto.CanonicalGPT6Model(info.UpstreamModelName)
			if baseModel == "" {
				baseModel = info.UpstreamModelName
			}
			return false, types.NewErrorWithStatusCode(
				fmt.Errorf("%s requires the Responses API for tool calls, which this advanced custom route does not support", baseModel),
				types.ErrorCodeInvalidRequest,
				http.StatusBadRequest,
				types.ErrOptionWithSkipRetry(),
			)
		}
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

func isNonEmptyJSONArrayOrValue(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) && !bytes.Equal(trimmed, []byte("[]"))
}

// OpenAI-compatible Chat bodies can be routed after conversion. Other
// adaptors may need the route before they can even convert a Chat request.
func routeAfterChatOverride(info *relaycommon.RelayInfo) bool {
	if len(info.ParamOverride) == 0 {
		return false
	}
	switch info.ChannelType {
	case constant.ChannelTypeOpenAI, constant.ChannelTypeAzure, constant.ChannelTypeAdvancedCustom:
		return true
	}
	return false
}

func invalidOverride(err error) *types.NewAPIError {
	return types.NewErrorWithStatusCode(err, types.ErrorCodeChannelParamOverrideInvalid, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
}

func shouldRouteChatJSON(c *gin.Context, info *relaycommon.RelayInfo, data []byte) (bool, *types.NewAPIError) {
	var route struct {
		Model        string          `json:"model"`
		Tools        json.RawMessage `json:"tools"`
		Functions    json.RawMessage `json:"functions"`
		FunctionCall json.RawMessage `json:"function_call"`
		Effort       string          `json:"reasoning_effort"`
	}
	if err := common.Unmarshal(data, &route); err != nil {
		return false, invalidOverride(err)
	}
	hasTools := isNonEmptyJSONArrayOrValue(route.Tools) || isNonEmptyJSONArrayOrValue(route.Functions) || isNonEmptyJSONArrayOrValue(route.FunctionCall)
	if strings.TrimSpace(route.Effort) == "" {
		route.Effort, _ = reasoning.ParseOpenAIReasoningEffortFromModelSuffix(route.Model)
	}
	if route.Model != "" && route.Model != info.UpstreamModelName {
		meta := *info.ChannelMeta
		meta.UpstreamModelName = route.Model
		copyInfo := *info
		copyInfo.ChannelMeta = &meta
		info = &copyInfo
	}
	return shouldRouteChatToResponses(c, info, hasTools, route.Effort)
}

func routeChatRequest(c *gin.Context, info *relaycommon.RelayInfo, req *dto.GeneralOpenAIRequest) (bool, *types.NewAPIError) {
	if len(info.ParamOverride) == 0 {
		effort := strings.TrimSpace(req.ReasoningEffort)
		if effort == "" {
			effort, _ = reasoning.ParseOpenAIReasoningEffortFromModelSuffix(info.UpstreamModelName)
		}
		return shouldRouteChatToResponses(c, info, dto.HasChatToolDefinitions(req), effort)
	}
	// A preview must not publish header changes or audit entries to RelayInfo.
	raw, err := common.Marshal(req)
	if err != nil {
		return false, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	data, err := relaycommon.ApplyParamOverride(raw, info.ParamOverride, relaycommon.BuildParamOverrideContext(info))
	if err != nil {
		return false, newAPIErrorFromParamOverride(err)
	}
	return shouldRouteChatJSON(c, info, data)
}

// applyConvertedOverride runs operations once on the outbound protocol. A
// true handled result means the Responses relay already sent the reply.
func applyConvertedOverride(c *gin.Context, info *relaycommon.RelayInfo, adaptor channel.Adaptor, converted any, data []byte) ([]byte, bool, *types.NewAPIError) {
	data, err := relaycommon.ApplyParamOverrideWithRelayInfo(data, info)
	if err != nil {
		return nil, false, newAPIErrorFromParamOverride(err)
	}
	switch converted.(type) {
	case dto.OpenAIResponsesRequest, *dto.OpenAIResponsesRequest:
		body, apiErr := finalizeGPT6ResponsesJSONAfterOverride(data, info)
		return body, false, apiErr
	case dto.GeneralOpenAIRequest, *dto.GeneralOpenAIRequest:
		// Continue below with the final Chat body.
	default:
		return data, false, nil
	}
	data, apiErr := finalizeGPT6ChatJSONAfterOverride(data, info)
	if apiErr != nil || !routeAfterChatOverride(info) || (info.RelayMode != relayconstant.RelayModeChatCompletions && info.RelayFormat != types.RelayFormatClaude) {
		return data, false, apiErr
	}
	useResponses, apiErr := shouldRouteChatJSON(c, info, data)
	if apiErr != nil || !useResponses {
		return data, false, apiErr
	}
	usage, apiErr := chatJSONViaResponses(c, info, adaptor, data)
	if apiErr == nil {
		consumeResponsesUsage(c, info, usage)
	}
	return nil, true, apiErr
}

func consumeResponsesUsage(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage) {
	if usage != nil &&
		(usage.CompletionTokenDetails.AudioTokens > 0 || usage.PromptTokensDetails.AudioTokens > 0) &&
		(ratio_setting.ContainsAudioRatio(info.OriginModelName) || ratio_setting.ContainsAudioCompletionRatio(info.OriginModelName)) {
		service.PostAudioConsumeQuota(c, info, usage, "")
		return
	}
	service.PostTextConsumeQuota(c, info, usage, nil)
}

func finalizeGPT6ResponsesJSONAfterOverride(data []byte, info *relaycommon.RelayInfo) ([]byte, *types.NewAPIError) {
	return finalizeOpenAIOverride(data, info, true)
}

func finalizeGPT6ChatJSONAfterOverride(data []byte, info *relaycommon.RelayInfo) ([]byte, *types.NewAPIError) {
	return finalizeOpenAIOverride(data, info, false)
}

// Keep unknown extension fields intact. Only the final, effective model and
// effort decide which sampling fields can be sent upstream.
func finalizeOpenAIOverride(data []byte, info *relaycommon.RelayInfo, responses bool) ([]byte, *types.NewAPIError) {
	var payload map[string]json.RawMessage
	if err := common.Unmarshal(data, &payload); err != nil {
		return nil, invalidOverride(err)
	}
	var origModel string
	if err := common.Unmarshal(payload["model"], &origModel); err != nil || strings.TrimSpace(origModel) == "" {
		return nil, invalidOverride(fmt.Errorf("model after param override must be a non-empty string"))
	}
	model := strings.TrimSpace(origModel)
	gpt6 := dto.IsOpenAIGPT6Model(model) && (responses || info == nil || info.ChannelMeta == nil || info.ChannelType != constant.ChannelTypeOpenRouter)
	var suffix string
	if gpt6 {
		suffix, model = reasoning.ParseOpenAIReasoningEffortFromModelSuffix(model)
	}
	mutated := false
	if model != origModel {
		payload["model"], _ = common.Marshal(model)
		mutated = true
	}
	var effort, logEffort string
	if responses {
		var r *dto.Reasoning
		if raw := payload["reasoning"]; len(raw) > 0 {
			if err := common.Unmarshal(raw, &r); err != nil {
				return nil, invalidOverride(fmt.Errorf("invalid reasoning after param override: %w", err))
			}
		}
		if suffix != "" && (r == nil || (strings.TrimSpace(r.Effort) == "" && !r.HasExperimentalPersistent())) {
			fields := make(map[string]json.RawMessage)
			if r == nil {
				r = &dto.Reasoning{}
			} else if err := common.Unmarshal(payload["reasoning"], &fields); err != nil {
				return nil, invalidOverride(err)
			}
			r.Effort = suffix
			fields["effort"], _ = common.Marshal(suffix)
			payload["reasoning"], _ = common.Marshal(fields)
			mutated = true
		}
		if gpt6 && r != nil {
			if err := dto.ValidateGPT6ReasoningEffort(model, r.Effort); err != nil {
				return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
			}
		}
		effort, logEffort = dto.ResolveResponsesEffectiveReasoningEffort(&dto.OpenAIResponsesRequest{
			Model: model, Reasoning: r, Input: payload["input"],
		})
	} else {
		if raw := payload["reasoning_effort"]; len(raw) > 0 {
			if err := common.Unmarshal(raw, &effort); err != nil {
				return nil, invalidOverride(fmt.Errorf("invalid reasoning_effort after param override: %w", err))
			}
		}
		effort = strings.TrimSpace(effort)
		if effort == "" && suffix != "" {
			effort = suffix
			payload["reasoning_effort"], _ = common.Marshal(effort)
			mutated = true
		}
		logEffort = effort
	}
	if gpt6 {
		if err := dto.ValidateGPT6ReasoningEffort(model, effort); err != nil {
			return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		}
		if !strings.EqualFold(effort, "none") {
			for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
				if _, exists := payload[key]; exists {
					delete(payload, key)
					mutated = true
				}
			}
			if inc, ok := payload["include"]; responses && ok {
				cleaned := dto.StripGPT6ResponsesLogprobsInclude(inc)
				if !bytes.Equal(cleaned, inc) {
					if len(cleaned) > 0 {
						payload["include"] = cleaned
					} else {
						delete(payload, "include")
					}
					mutated = true
				}
			}
		}
	}
	if mutated {
		var err error
		data, err = common.Marshal(payload)
		if err != nil {
			return nil, invalidOverride(err)
		}
	}
	if info != nil {
		info.ReasoningEffort = logEffort
		if info.ChannelMeta != nil && info.UpstreamModelName != model {
			info.UpstreamModelName = model
			info.IsModelMapped = model != info.OriginModelName
		}
	}
	return data, nil
}

func isSystemOrDeveloperRole(role string) bool {
	return role == "system" || role == "developer"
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
		if isSystemOrDeveloperRole(message.Role) {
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
		if !isSystemOrDeveloperRole(message.Role) {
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
		var apiErr *types.NewAPIError
		chatJSON, apiErr = finalizeGPT6ChatJSONAfterOverride(chatJSON, info)
		if apiErr != nil {
			return nil, apiErr
		}
	}
	return chatJSONViaResponses(c, info, adaptor, chatJSON)
}

func chatJSONViaResponses(c *gin.Context, info *relaycommon.RelayInfo, adaptor channel.Adaptor, chatJSON []byte) (*dto.Usage, *types.NewAPIError) {
	var overriddenChatReq dto.GeneralOpenAIRequest
	if err := common.Unmarshal(chatJSON, &overriddenChatReq); err != nil {
		return nil, invalidOverride(err)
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
		if newApiErr == nil {
			newApiErr = WaiveEmptyStreamFailure(c, info)
		}
		if newApiErr != nil {
			service.ResetStatusCode(newApiErr, statusCodeMappingStr)
			return usage, newApiErr
		}
		info.Timing.MarkResponseEnd(info.StartTime)
		return usage, nil
	}

	usage, newApiErr := openaichannel.OaiResponsesToChatHandler(c, info, httpResp)
	if newApiErr != nil {
		service.ResetStatusCode(newApiErr, statusCodeMappingStr)
		return nil, newApiErr
	}
	info.Timing.MarkResponseEnd(info.StartTime)
	return usage, nil
}
