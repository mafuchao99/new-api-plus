package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/tidwall/gjson"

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

	if err := decodeResponsesPayload(body, &responsesResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	if apiErr := responsesObjectError(common.JsonRawMessageToString(responsesResp.Status), responsesResp.GetOpenAIError(), resp.StatusCode); apiErr != nil {
		return nil, apiErr
	}

	if info.RelayFormat != types.RelayFormatOpenAI {
		for _, out := range responsesResp.Output {
			if out.Type == "custom_tool_call" {
				return nil, types.NewOpenAIError(fmt.Errorf("custom tool calls cannot be represented in %s", info.RelayFormat), types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
			}
		}
	}
	chatId := helper.GetResponseID(c)
	chatResp, usage, err := service.ResponsesResponseToChatCompletionsResponse(&responsesResp, chatId)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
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

	if err := service.IOCopyBytesGracefully(c, resp, responseBody); err != nil {
		return responsesResp.Usage.ToUsage(), responsesWriteError(c, err)
	}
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
		sawEvent         bool
		sawToolCall      bool
		streamErr        *types.NewAPIError
	)

	var calls responsesCalls
	nextBufferedCall := 0
	hasSentReasoningSummary := false
	needsReasoningSummarySeparator := false

	if info.RelayFormat == types.RelayFormatClaude && info.ClaudeConvertInfo == nil {
		info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}
	}

	sendChatChunk := func(chunk *dto.ChatCompletionsStreamResponse) bool {
		if chunk == nil {
			return true
		}
		if info.RelayFormat == types.RelayFormatOpenAI {
			if err := helper.ObjectData(c, chunk); err != nil {
				streamErr = responsesWriteError(c, err)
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
			streamErr = responsesWriteError(c, err)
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

	sendCall := func(call *responsesCall, terminal bool) bool {
		id := call.id
		if id == "" && terminal {
			id = call.itemID
		}
		if id == "" || call.name == "" {
			if !terminal || finishReason == "length" || finishReason == "content_filter" {
				return true
			}
			streamErr = types.NewOpenAIError(fmt.Errorf("missing Responses tool name or ID at index %d", call.index), types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
			return false
		}
		args := call.args.String()
		// A provider-declared interruption retains its stop reason and usage.
		// Do not turn a buffered prefix into an executable Messages/Gemini tool.
		if call.kind == "function_call" && (terminal || info.RelayFormat != types.RelayFormatOpenAI) && args != "" && !gjson.Valid(args) {
			if !terminal || finishReason == "length" || finishReason == "content_filter" {
				return true
			}
			streamErr = types.NewOpenAIError(fmt.Errorf("incomplete Responses tool arguments at index %d", call.index), types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
			return false
		}
		if call.started && len(args) == call.sent {
			return true
		}
		name := call.name
		if call.started {
			name = ""
		}
		tool := dto.ToolCallResponse{ID: id, Type: "function"}
		tool.SetIndex(call.index)
		if call.kind == "custom_tool_call" {
			if info.RelayFormat != types.RelayFormatOpenAI {
				streamErr = types.NewOpenAIError(fmt.Errorf("custom tool calls cannot be represented in %s", info.RelayFormat), types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
				return false
			}
			tool.Type = dto.CustomType
			tool.Custom = &dto.CustomToolCall{Name: name, Input: args[call.sent:]}
		} else {
			tool.Function = dto.FunctionResponse{Name: name, Arguments: args[call.sent:]}
		}
		if !sendStartIfNeeded() || !sendChatChunk(&dto.ChatCompletionsStreamResponse{
			Id: responseId, Object: "chat.completion.chunk", Created: createAt, Model: model,
			Choices: []dto.ChatCompletionsStreamResponseChoice{{Index: 0, Delta: dto.ChatCompletionsStreamResponseChoiceDelta{ToolCalls: []dto.ToolCallResponse{tool}}}},
		}) {
			return false
		}
		call.sent = len(args)
		call.started = true
		sawToolCall = true
		return true
	}

	info.Timing.MarkExplicitClassifier()
	helper.ResponsesStreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if streamErr != nil {
			sr.Stop(streamErr)
			return
		}

		var streamResp dto.ResponsesStreamResponse
		if err := decodeResponsesPayload(common.StringToByteSlice(data), &streamResp); err != nil {
			logger.LogError(c, "failed to unmarshal responses stream event: "+err.Error())
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
			sr.Stop(streamErr)
			return
		}
		sawEvent = true
		observeResponsesStreamTiming(sr.TimingAttempt(), sr.ArrivedNs(), &streamResp)

		if streamErr = responsesStreamError(&streamResp); streamErr != nil {
			counts.MergeEvent(&streamResp)
			sr.Stop(streamErr)
			return
		}
		switch streamResp.Type {
		case "response.completed", "response.incomplete", "response.done":
			counts.MergeEvent(&streamResp)
			if resp := streamResp.Response; resp != nil {
				if lastTerminalResp == nil || len(lastTerminalResp.Output) == 0 {
					lastTerminalResp = resp
				}
				toolTracker.observeOutput(resp.Output)
				if resp.Model != "" {
					model = resp.Model
				}
				if resp.CreatedAt != 0 {
					createAt = int64(resp.CreatedAt)
				}
				if err := calls.observeOutput(resp.Output); err != nil {
					streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
					sr.Stop(streamErr)
					return
				}
			}
			if finishReason == "" {
				finishReason = streamResp.Response.ChatFinishReason(sawToolCall)
			}
			return
		}
		if finishReason != "" {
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

		default:
			if streamResp.Type == dto.ResponsesOutputTypeItemDone {
				toolTracker.observeDoneEvent(&streamResp)
			}
			call, err := calls.observe(&streamResp)
			if err != nil {
				streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
				sr.Stop(streamErr)
				return
			}
			if call == nil {
				return
			}
			if info.RelayFormat == types.RelayFormatOpenAI {
				if !sendCall(call, false) {
					sr.Stop(streamErr)
				}
				return
			}
			// A text block closes outstanding Messages tool blocks. Emit each
			// tool as one complete block in discovery order, including parallel calls.
			for nextBufferedCall < len(calls.ordered) {
				pending := calls.ordered[nextBufferedCall]
				if !pending.complete || pending.name == "" || pending.id == "" {
					break
				}
				if !sendCall(pending, false) {
					sr.Stop(streamErr)
					return
				}
				if !pending.started {
					break
				}
				nextBufferedCall++
			}
		}
	}, helper.WithFirstResponsePredicate(hasResponsesStreamOutput))
	if streamErr == nil {
		streamErr = responsesStreamEndError(info, finishReason != "")
	}
	clientGone := info.StreamStatus != nil && info.StreamStatus.EndReason == relaycommon.StreamEndReasonClientGone
	if streamErr == nil && !clientGone {
		for _, call := range calls.ordered {
			if !sendCall(call, true) {
				break
			}
		}
	}
	if streamErr != nil {
		failResponsesStream(c, info.RelayFormat, streamErr)
		return counts.ToUsage(), streamErr
	}
	if sawToolCall && finishReason == "stop" {
		finishReason = "tool_calls"
	}

	outputText := usageText.String()
	if !counts.HasCounts() && outputText == "" && lastTerminalResp != nil {
		outputText = responsesMessageText(lastTerminalResp)
	}
	if !counts.HasCounts() {
		outputText = calls.usageText(outputText)
	}
	var usage *dto.Usage
	if finishReason == "" && outputText == "" && !counts.HasAnyCount() && !(clientGone && sawEvent) {
		// An empty stream gives no evidence of a completed request.
		usage = counts.ToUsage()
	} else {
		usage = resolveResponsesUsage(c, info, &counts, outputText)
	}
	if clientGone {
		toolTracker.apply(c, info)
		return usage, nil
	}
	if !sendStartIfNeeded() {
		return counts.ToUsage(), streamErr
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
		return counts.ToUsage(), streamErr
	}
	if info.RelayFormat == types.RelayFormatOpenAI && info.ShouldIncludeUsage && usage != nil {
		if err := helper.ObjectData(c, helper.GenerateFinalUsageResponse(responseId, createAt, model, *usage)); err != nil {
			return counts.ToUsage(), responsesWriteError(c, err)
		}
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		if err := helper.StringData(c, "[DONE]"); err != nil {
			return counts.ToUsage(), responsesWriteError(c, err)
		}
	}
	toolTracker.apply(c, info)
	return usage, nil
}
