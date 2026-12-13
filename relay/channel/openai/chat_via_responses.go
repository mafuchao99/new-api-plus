package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

func OaiResponsesToChatHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var responsesResp dto.OpenAIResponsesResponse
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	if err := common.Unmarshal(body, &responsesResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if apiErr := responsesObjectError(common.JsonRawMessageToString(responsesResp.Status), responsesResp.GetOpenAIError(), resp.StatusCode); apiErr != nil {
		return nil, apiErr
	}

	chatId := helper.GetResponseID(c)
	chatResp, usage, err := service.ResponsesResponseToChatCompletionsResponse(&responsesResp, chatId)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	var toolTracker responsesBuiltInToolTracker
	toolTracker.observeOutput(responsesResp.Output)

	if !responsesResp.Usage.HasCounts() {
		outputText := extractResponsesOutputTextForUsage(&responsesResp)
		usage = resolveResponsesUsage(c, info, responsesResp.Usage, outputText)
		chatResp.Usage = *usage
	}

	var responseBody []byte
	switch info.RelayFormat {
	case types.RelayFormatClaude:
		claudeResp := service.ResponseOpenAI2Claude(chatResp, info)
		responseBody, err = common.Marshal(claudeResp)
	case types.RelayFormatGemini:
		geminiResp := service.ResponseOpenAI2Gemini(chatResp, info)
		responseBody, err = common.Marshal(geminiResp)
	default:
		responseBody, err = common.Marshal(chatResp)
	}
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)
	toolTracker.apply(c, info)
	return usage, nil
}

func OaiResponsesToChatStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	responseId := helper.GetResponseID(c)
	createAt := time.Now().Unix()
	model := info.UpstreamModelName

	var (
		counts           dto.ResponsesUsage
		toolTracker      responsesBuiltInToolTracker
		lastTerminalResp *dto.OpenAIResponsesResponse
		finishReason     string
		usageText        strings.Builder
		sentStart        bool
		sawToolCall      bool
		streamErr        *types.NewAPIError
	)

	toolCallIndexByID := make(map[string]int)
	toolCallNameByID := make(map[string]string)
	toolCallArgsByID := make(map[string]string)
	toolCallNameSent := make(map[string]bool)
	toolCallCanonicalIDByItemID := make(map[string]string)
	hasSentReasoningSummary := false
	needsReasoningSummarySeparator := false
	toolCallIDByOutputIndex := make(map[int]string)

	if info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo == nil {
		info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}
	}

	sendChatChunk := func(chunk *dto.ChatCompletionsStreamResponse) bool {
		if chunk == nil {
			return true
		}
		if info.RelayFormat == types.RelayFormatOpenAI {
			if err := helper.ObjectData(c, chunk); err != nil {
				streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
				return false
			}
			return true
		}

		chunkData, err := common.Marshal(chunk)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
			return false
		}
		if err := HandleStreamFormat(c, info, string(chunkData), false, false); err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			return false
		}
		return true
	}

	sendStartIfNeeded := func() bool {
		if sentStart {
			return true
		}
		if !sendChatChunk(helper.GenerateStartEmptyResponse(responseId, createAt, model, nil)) {
			return false
		}
		sentStart = true
		return true
	}

	sendReasoningSummaryDelta := func(delta string) bool {
		if delta == "" {
			return true
		}
		if needsReasoningSummarySeparator {
			if strings.HasPrefix(delta, "\n\n") {
				needsReasoningSummarySeparator = false
			} else if strings.HasPrefix(delta, "\n") {
				delta = "\n" + delta
				needsReasoningSummarySeparator = false
			} else {
				delta = "\n\n" + delta
				needsReasoningSummarySeparator = false
			}
		}
		if !sendStartIfNeeded() {
			return false
		}

		usageText.WriteString(delta)
		chunk := &dto.ChatCompletionsStreamResponse{
			Id:      responseId,
			Object:  "chat.completion.chunk",
			Created: createAt,
			Model:   model,
			Choices: []dto.ChatCompletionsStreamResponseChoice{
				{
					Index: 0,
					Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
						ReasoningContent: &delta,
					},
				},
			},
		}
		if !sendChatChunk(chunk) {
			return false
		}
		hasSentReasoningSummary = true
		return true
	}

	sendToolCallDelta := func(callID string, name string, argsDelta string) bool {
		if callID == "" {
			return true
		}
		if !sendStartIfNeeded() {
			return false
		}

		idx, ok := toolCallIndexByID[callID]
		if !ok {
			idx = len(toolCallIndexByID)
			toolCallIndexByID[callID] = idx
		}
		if name != "" {
			toolCallNameByID[callID] = name
		}
		if toolCallNameByID[callID] != "" {
			name = toolCallNameByID[callID]
		}

		tool := dto.ToolCallResponse{
			ID:   callID,
			Type: "function",
			Function: dto.FunctionResponse{
				Arguments: argsDelta,
			},
		}
		tool.SetIndex(idx)
		if name != "" && !toolCallNameSent[callID] {
			tool.Function.Name = name
			toolCallNameSent[callID] = true
		}

		chunk := &dto.ChatCompletionsStreamResponse{
			Id:      responseId,
			Object:  "chat.completion.chunk",
			Created: createAt,
			Model:   model,
			Choices: []dto.ChatCompletionsStreamResponseChoice{
				{
					Index: 0,
					Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
						ToolCalls: []dto.ToolCallResponse{tool},
					},
				},
			},
		}
		if !sendChatChunk(chunk) {
			return false
		}
		sawToolCall = true

		// Include tool call data in the local builder for fallback token estimation.
		if tool.Function.Name != "" {
			usageText.WriteString(tool.Function.Name)
		}
		if argsDelta != "" {
			usageText.WriteString(argsDelta)
		}
		return true
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if streamErr != nil {
			sr.Stop(streamErr)
			return
		}

		var streamResp dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResp); err != nil {
			logger.LogError(c, "failed to unmarshal responses stream event: "+err.Error())
			sr.Error(err)
			return
		}

		if streamErr = responsesStreamError(&streamResp); streamErr != nil {
			counts.MergeEvent(&streamResp)
			sr.Stop(streamErr)
			return
		}
		// After the first terminal event only missing usage may still arrive.
		if finishReason != "" {
			switch streamResp.Type {
			case "response.completed", "response.incomplete", "response.done":
			default:
				return
			}
			counts.MergeEvent(&streamResp)
			if streamResp.Response != nil {
				if lastTerminalResp == nil || len(lastTerminalResp.Output) == 0 {
					lastTerminalResp = streamResp.Response
				}
				toolTracker.observeOutput(streamResp.Response.Output)
			}
			return
		}
		switch streamResp.Type {
		case "response.created":
			if streamResp.Response != nil {
				if streamResp.Response.Model != "" {
					model = streamResp.Response.Model
				}
				if streamResp.Response.CreatedAt != 0 {
					createAt = int64(streamResp.Response.CreatedAt)
				}
			}

		case "response.reasoning_summary_text.delta":
			if !sendReasoningSummaryDelta(streamResp.Delta) {
				sr.Stop(streamErr)
				return
			}

		case "response.reasoning_summary_text.done":
			if hasSentReasoningSummary {
				needsReasoningSummarySeparator = true
			}

		case "response.output_text.delta", "response.refusal.delta":
			if streamResp.Delta == "" {
				return
			}
			if !sendStartIfNeeded() {
				sr.Stop(streamErr)
				return
			}
			usageText.WriteString(streamResp.Delta)
			delta := dto.ChatCompletionsStreamResponseChoiceDelta{}
			if streamResp.Type == "response.refusal.delta" && info.RelayFormat == types.RelayFormatOpenAI {
				delta.Refusal = &streamResp.Delta
			} else {
				delta.Content = &streamResp.Delta
			}
			if !sendChatChunk(&dto.ChatCompletionsStreamResponse{
				Id: responseId, Object: "chat.completion.chunk", Created: createAt, Model: model,
				Choices: []dto.ChatCompletionsStreamResponseChoice{{Index: 0, Delta: delta}},
			}) {
				sr.Stop(streamErr)
			}

		case "response.output_item.added", "response.output_item.done":
			if streamResp.Item == nil {
				break
			}
			if streamResp.Type == dto.ResponsesOutputTypeItemDone {
				toolTracker.observeDoneEvent(&streamResp)
			}
			if streamResp.Item.Type != "function_call" {
				break
			}

			itemID := strings.TrimSpace(streamResp.Item.ID)
			callID := strings.TrimSpace(streamResp.Item.CallId)
			if callID == "" {
				callID = toolCallCanonicalIDByItemID[itemID]
			}
			if callID == "" && streamResp.OutputIndex != nil {
				callID = toolCallIDByOutputIndex[*streamResp.OutputIndex]
			}
			if callID == "" {
				callID = itemID
			}
			if streamResp.OutputIndex != nil && callID != "" {
				toolCallIDByOutputIndex[*streamResp.OutputIndex] = callID
			}
			if itemID != "" && callID != "" {
				toolCallCanonicalIDByItemID[itemID] = callID
			}
			name := strings.TrimSpace(streamResp.Item.Name)
			if name != "" {
				toolCallNameByID[callID] = name
			}

			newArgs := streamResp.Item.ArgumentsString()
			prevArgs := toolCallArgsByID[callID]
			argsDelta := ""
			if newArgs != "" && strings.HasPrefix(newArgs, prevArgs) {
				argsDelta = newArgs[len(prevArgs):]
				toolCallArgsByID[callID] = newArgs
			}

			if toolCallNameSent[callID] && argsDelta == "" {
				break
			}
			if !sendToolCallDelta(callID, name, argsDelta) {
				sr.Stop(streamErr)
				return
			}

		case "response.function_call_arguments.delta", "response.function_call_arguments.done":
			itemID := strings.TrimSpace(streamResp.ItemID)
			callID := toolCallCanonicalIDByItemID[itemID]
			if callID == "" && streamResp.OutputIndex != nil {
				callID = toolCallIDByOutputIndex[*streamResp.OutputIndex]
			}
			if callID == "" {
				callID = itemID
			}
			if callID == "" {
				return
			}
			delta := streamResp.Delta
			if streamResp.Type == "response.function_call_arguments.done" {
				full := dto.ResponsesArgumentsString(streamResp.Arguments)
				prev := toolCallArgsByID[callID]
				if !strings.HasPrefix(full, prev) {
					return
				}
				delta = full[len(prev):]
			}
			if delta == "" {
				return
			}
			toolCallArgsByID[callID] += delta
			if !sendToolCallDelta(callID, "", delta) {
				sr.Stop(streamErr)
			}

		case "response.completed", "response.incomplete", "response.done":
			counts.MergeEvent(&streamResp)
			if streamResp.Response != nil {
				if lastTerminalResp == nil || len(lastTerminalResp.Output) == 0 {
					lastTerminalResp = streamResp.Response
				}
				toolTracker.observeOutput(streamResp.Response.Output)
				if streamResp.Response.Model != "" {
					model = streamResp.Response.Model
				}
				if streamResp.Response.CreatedAt != 0 {
					createAt = int64(streamResp.Response.CreatedAt)
				}
			}
			finishReason = streamResp.Response.ChatFinishReason(sawToolCall)
		}
	})

	if streamErr != nil {
		if c.Writer.Written() {
			types.ErrOptionWithSkipRetry()(streamErr)
			if info.RelayFormat == types.RelayFormatClaude {
				_ = helper.ClaudeData(c, dto.ClaudeResponse{Type: "error", Error: streamErr.ToClaudeError()})
			} else {
				_ = helper.ObjectData(c, gin.H{"error": streamErr.ToOpenAIError()})
			}
			common.SetContextKey(c, constant.ContextKeyStreamErrorSent, true)
		}
		return counts.ToUsage(), streamErr
	}

	outputText := usageText.String()
	if !counts.HasCounts() && outputText == "" && lastTerminalResp != nil {
		outputText = extractResponsesOutputTextForUsage(lastTerminalResp)
	}
	var usage *dto.Usage
	if finishReason == "" && outputText == "" && !counts.HasAnyCount() {
		// An empty stream gives no evidence of a completed request.
		usage = counts.ToUsage()
	} else {
		usage = resolveResponsesUsage(c, info, &counts, outputText)
	}
	if !sendStartIfNeeded() {
		return nil, streamErr
	}
	if finishReason == "" {
		finishReason = "stop"
		if sawToolCall {
			finishReason = "tool_calls"
		}
	}
	stop := helper.GenerateStopResponse(responseId, createAt, model, finishReason)
	if info.RelayFormat == types.RelayFormatClaude {
		stop.Usage = usage
	}
	if !sendChatChunk(stop) {
		return nil, streamErr
	}
	if info.RelayFormat == types.RelayFormatOpenAI && info.ShouldIncludeUsage && usage != nil {
		if err := helper.ObjectData(c, helper.GenerateFinalUsageResponse(responseId, createAt, model, *usage)); err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
		}
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		helper.Done(c)
	}
	toolTracker.apply(c, info)
	return usage, nil
}
