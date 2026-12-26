package openai

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/samber/lo"
	"github.com/tidwall/gjson"

	"github.com/gin-gonic/gin"
)

type openAIStreamOutputProbe struct {
	Choices []struct {
		Text  json.RawMessage `json:"text"`
		Delta struct {
			Content          json.RawMessage `json:"content"`
			ReasoningContent json.RawMessage `json:"reasoning_content"`
			Reasoning        json.RawMessage `json:"reasoning"`
			ReasoningDetails json.RawMessage `json:"reasoning_details"`
			Refusal          json.RawMessage `json:"refusal"`
			ToolCalls        json.RawMessage `json:"tool_calls"`
			FunctionCall     json.RawMessage `json:"function_call"`
			Audio            json.RawMessage `json:"audio"`
			Annotations      json.RawMessage `json:"annotations"`
			Images           json.RawMessage `json:"images"`
		} `json:"delta"`
	} `json:"choices"`
}

func hasNonEmptyJSONValue(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || bytes.Equal(b, []byte(`""`)) {
		return false
	}
	if len(b) >= 2 && ((b[0] == '[' && b[len(b)-1] == ']') || (b[0] == '{' && b[len(b)-1] == '}')) {
		return len(bytes.TrimSpace(b[1:len(b)-1])) > 0
	}
	return true
}

// hasOpenAIStreamOutput reports whether an OpenAI Chat Completions or
// Completions SSE data payload carries generated output rather than role-only,
// empty-content, keepalive, or usage-only metadata.
func hasOpenAIStreamOutput(data string) bool {
	var chunk openAIStreamOutputProbe
	if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
		return false
	}
	for _, choice := range chunk.Choices {
		if hasNonEmptyJSONValue(choice.Text) ||
			hasNonEmptyJSONValue(choice.Delta.Content) ||
			hasNonEmptyJSONValue(choice.Delta.ReasoningContent) ||
			hasNonEmptyJSONValue(choice.Delta.Reasoning) ||
			hasNonEmptyJSONValue(choice.Delta.ReasoningDetails) ||
			hasNonEmptyJSONValue(choice.Delta.Refusal) ||
			hasNonEmptyJSONValue(choice.Delta.ToolCalls) ||
			hasNonEmptyJSONValue(choice.Delta.FunctionCall) ||
			hasNonEmptyJSONValue(choice.Delta.Audio) ||
			hasNonEmptyJSONValue(choice.Delta.Annotations) ||
			hasNonEmptyJSONValue(choice.Delta.Images) {
			return true
		}
	}
	return false
}

// hasResponsesStreamOutput reports whether an OpenAI Responses SSE event
// carries actual generated output rather than lifecycle metadata (response.created,
// response.in_progress, empty output_item.added).
func hasResponsesStreamOutput(data string) bool {
	eventType := gjson.Get(data, "type").String()
	if strings.HasSuffix(eventType, ".delta") {
		return gjson.Get(data, "delta").String() != ""
	}
	switch eventType {
	case "response.output_text.done", "response.reasoning_summary_text.done", "response.reasoning_text.done":
		return gjson.Get(data, "text").String() != ""
	case "response.refusal.done":
		return gjson.Get(data, "refusal").String() != ""
	case "response.function_call_arguments.done":
		return gjson.Get(data, "arguments").String() != ""
	case "response.custom_tool_call_input.done":
		return gjson.Get(data, "input").String() != ""
	case "response.output_item.added", "response.output_item.done":
		item := gjson.Get(data, "item")
		return item.Get("arguments").String() != "" ||
			item.Get("input").String() != "" ||
			item.Get("result").String() != "" ||
			item.Get("content.0.text").String() != "" ||
			item.Get("content.0.refusal").String() != ""
	case "response.completed", "response.done", "response.incomplete":
		return gjson.Get(data, "response.output.#").Int() > 0
	}
	return false
}

// 辅助函数
func HandleStreamFormat(c *gin.Context, info *relaycommon.RelayInfo, data string, forceFormat bool, thinkToContent bool) error {
	info.SendResponseCount++

	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		return sendStreamData(c, info, data, forceFormat, thinkToContent)
	case types.RelayFormatClaude:
		return handleClaudeFormat(c, data, info)
	case types.RelayFormatGemini:
		return handleGeminiFormat(c, data, info)
	}
	return nil
}

func handleClaudeFormat(c *gin.Context, data string, info *relaycommon.RelayInfo) error {
	var streamResponse dto.ChatCompletionsStreamResponse
	if err := common.Unmarshal(common.StringToByteSlice(data), &streamResponse); err != nil {
		return err
	}

	if streamResponse.Usage != nil {
		info.ClaudeConvertInfo.Usage = streamResponse.Usage
	}
	claudeResponses := service.StreamResponseOpenAI2Claude(&streamResponse, info)
	for _, resp := range claudeResponses {
		if err := helper.ClaudeData(c, *resp); err != nil {
			return err
		}
	}
	return nil
}

func handleGeminiFormat(c *gin.Context, data string, info *relaycommon.RelayInfo) error {
	var streamResponse dto.ChatCompletionsStreamResponse
	if err := common.Unmarshal(common.StringToByteSlice(data), &streamResponse); err != nil {
		logger.LogError(c, "failed to unmarshal stream response: "+err.Error())
		return err
	}

	geminiResponse := service.StreamResponseOpenAI2Gemini(&streamResponse, info)

	// 如果返回 nil，表示没有实际内容，跳过发送
	if geminiResponse == nil {
		return nil
	}

	geminiResponseStr, err := common.Marshal(geminiResponse)
	if err != nil {
		logger.LogError(c, "failed to marshal gemini response: "+err.Error())
		return err
	}

	// send gemini format response
	return helper.StringData(c, string(geminiResponseStr))
}

func ProcessStreamResponse(streamResponse dto.ChatCompletionsStreamResponse, responseTextBuilder *strings.Builder, toolCount *int) error {
	for _, choice := range streamResponse.Choices {
		responseTextBuilder.WriteString(choice.Delta.GetContentString())
		responseTextBuilder.WriteString(choice.Delta.GetReasoningContent())
		if choice.Delta.ToolCalls != nil {
			if len(choice.Delta.ToolCalls) > *toolCount {
				*toolCount = len(choice.Delta.ToolCalls)
			}
			for _, tool := range choice.Delta.ToolCalls {
				responseTextBuilder.WriteString(tool.Function.Name)
				responseTextBuilder.WriteString(tool.Function.Arguments)
			}
		}
	}
	return nil
}

func responsesOutputHasReasoningContent(item *dto.ResponsesOutput) bool {
	if item == nil {
		return false
	}
	for _, c := range item.Content {
		if c.Text != "" {
			return true
		}
	}
	return false
}

func responsesOutputHasVisibleContent(item *dto.ResponsesOutput) bool {
	if item == nil {
		return false
	}
	for _, c := range item.Content {
		if c.Text != "" || c.Refusal != "" {
			return true
		}
	}
	if hasNonEmptyJSONValue(item.Arguments) || hasNonEmptyJSONValue(item.Input) {
		return true
	}
	if (item.Type == "function_call" || item.Type == "custom_tool_call") && item.Name != "" {
		return true
	}
	return false
}

// observeResponsesStreamTiming classifies an already-decoded Responses SSE event
// into first visible reasoning vs first visible answer/tool output with O(1)
// short-circuiting once visible output has arrived.
func observeResponsesStreamTiming(attempt *relaycommon.AttemptTiming, arrivedNs int64, event *dto.ResponsesStreamResponse) {
	if attempt == nil || event == nil || attempt.HasFirstOutput() {
		return
	}
	switch event.Type {
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		if event.Delta != "" {
			attempt.MarkFirstReasoningAt(arrivedNs)
		}
	case "response.reasoning_summary_text.done", "response.reasoning_text.done":
		if event.Text != "" || (event.Part != nil && event.Part.Text != "") {
			attempt.MarkFirstReasoningAt(arrivedNs)
		}
	case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
		if event.Part != nil && event.Part.Text != "" {
			attempt.MarkFirstReasoningAt(arrivedNs)
		}
	case "response.output_text.delta", "response.refusal.delta",
		"response.function_call_arguments.delta", "response.custom_tool_call_input.delta":
		if event.Delta != "" {
			attempt.MarkFirstOutputAt(arrivedNs)
		}
	case "response.output_text.done":
		if event.Text != "" {
			attempt.MarkFirstOutputAt(arrivedNs)
		}
	case "response.refusal.done":
		if event.Refusal != "" {
			attempt.MarkFirstOutputAt(arrivedNs)
		}
	case "response.function_call_arguments.done":
		if hasNonEmptyJSONValue(event.Arguments) {
			attempt.MarkFirstOutputAt(arrivedNs)
		}
	case "response.custom_tool_call_input.done":
		if hasNonEmptyJSONValue(event.Input) {
			attempt.MarkFirstOutputAt(arrivedNs)
		}
	case "response.output_item.added", "response.output_item.done":
		if event.Item == nil {
			return
		}
		if event.Item.Type == "reasoning" {
			if responsesOutputHasReasoningContent(event.Item) {
				attempt.MarkFirstReasoningAt(arrivedNs)
			}
			return
		}
		if responsesOutputHasVisibleContent(event.Item) {
			attempt.MarkFirstOutputAt(arrivedNs)
		}
	case "response.completed", "response.done", "response.incomplete":
		if event.Response == nil {
			return
		}
		for i := range event.Response.Output {
			item := &event.Response.Output[i]
			if item.Type == "reasoning" {
				if responsesOutputHasReasoningContent(item) {
					attempt.MarkFirstReasoningAt(arrivedNs)
				}
				continue
			}
			if responsesOutputHasVisibleContent(item) {
				attempt.MarkFirstOutputAt(arrivedNs)
				return
			}
		}
	}
}

func observeOpenAIChatStreamTiming(attempt *relaycommon.AttemptTiming, arrivedNs int64, resp *dto.ChatCompletionsStreamResponse, rawData string) {
	if attempt == nil || resp == nil || attempt.HasFirstOutput() {
		return
	}
	for _, choice := range resp.Choices {
		if choice.Delta.GetReasoningContent() != "" {
			attempt.MarkFirstReasoningAt(arrivedNs)
		}
		if choice.Delta.GetContentString() != "" ||
			(choice.Delta.Refusal != nil && *choice.Delta.Refusal != "") ||
			len(choice.Delta.ToolCalls) > 0 {
			attempt.MarkFirstOutputAt(arrivedNs)
			return
		}
	}
	// Probe extended OpenAI-compatible delta fields only before first visible output
	// and only when the raw payload actually mentions one of those keys.
	if rawData != "" && len(resp.Choices) > 0 &&
		(strings.Contains(rawData, `"reasoning_details"`) ||
			strings.Contains(rawData, `"function_call"`) ||
			strings.Contains(rawData, `"audio"`) ||
			strings.Contains(rawData, `"annotations"`) ||
			strings.Contains(rawData, `"images"`)) {
		var probe openAIStreamOutputProbe
		if err := common.UnmarshalJsonStr(rawData, &probe); err == nil {
			for _, choice := range probe.Choices {
				if hasNonEmptyJSONValue(choice.Delta.ReasoningDetails) {
					attempt.MarkFirstReasoningAt(arrivedNs)
				}
				if hasNonEmptyJSONValue(choice.Delta.FunctionCall) ||
					hasNonEmptyJSONValue(choice.Delta.Audio) ||
					hasNonEmptyJSONValue(choice.Delta.Annotations) ||
					hasNonEmptyJSONValue(choice.Delta.Images) {
					attempt.MarkFirstOutputAt(arrivedNs)
					return
				}
			}
		}
	}
}

func processTokenData(attempt *relaycommon.AttemptTiming, arrivedNs int64, relayMode int, data string, responseTextBuilder *strings.Builder, toolCount *int) error {
	switch relayMode {
	case relayconstant.RelayModeChatCompletions:
		var streamResponse dto.ChatCompletionsStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			return err
		}
		observeOpenAIChatStreamTiming(attempt, arrivedNs, &streamResponse, data)
		return ProcessStreamResponse(streamResponse, responseTextBuilder, toolCount)
	case relayconstant.RelayModeCompletions:
		var streamResponse dto.CompletionsStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			return err
		}
		if attempt != nil && !attempt.HasFirstOutput() {
			for _, choice := range streamResponse.Choices {
				if choice.Text != "" {
					attempt.MarkFirstOutputAt(arrivedNs)
					break
				}
			}
		}
		processCompletionsStreamResponse(streamResponse, responseTextBuilder)
	default:
		// Converted upstream OpenAI Chat SSE streams (e.g. Claude->Chat, Gemini->Chat)
		// still classify reasoning vs visible output until first visible output arrives.
		if attempt != nil && !attempt.HasFirstOutput() {
			var streamResponse dto.ChatCompletionsStreamResponse
			if err := common.UnmarshalJsonStr(data, &streamResponse); err == nil {
				observeOpenAIChatStreamTiming(attempt, arrivedNs, &streamResponse, data)
			}
		}
	}
	return nil
}

func processCompletionsStreamResponse(streamResponse dto.CompletionsStreamResponse, responseTextBuilder *strings.Builder) {
	for _, choice := range streamResponse.Choices {
		responseTextBuilder.WriteString(choice.Text)
	}
}

func handleLastResponse(lastStreamData string, responseId *string, createAt *int64,
	systemFingerprint *string, model *string, usage **dto.Usage,
	containStreamUsage *bool, info *relaycommon.RelayInfo,
	shouldSendLastResp *bool) error {

	var lastStreamResponse dto.ChatCompletionsStreamResponse
	if err := common.Unmarshal(common.StringToByteSlice(lastStreamData), &lastStreamResponse); err != nil {
		return err
	}

	*responseId = lastStreamResponse.Id
	*createAt = lastStreamResponse.Created
	*systemFingerprint = lastStreamResponse.GetSystemFingerprint()
	*model = lastStreamResponse.Model

	if service.ValidUsage(lastStreamResponse.Usage) {
		*containStreamUsage = true
		*usage = lastStreamResponse.Usage
		if !info.ShouldIncludeUsage {
			*shouldSendLastResp = lo.SomeBy(lastStreamResponse.Choices, func(choice dto.ChatCompletionsStreamResponseChoice) bool {
				return choice.Delta.GetContentString() != "" || choice.Delta.GetReasoningContent() != ""
			})
		}
	}

	return nil
}

func HandleFinalResponse(c *gin.Context, info *relaycommon.RelayInfo, lastStreamData string,
	responseId string, createAt int64, model string, systemFingerprint string,
	usage *dto.Usage, containStreamUsage bool) {

	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		if info.ShouldIncludeUsage && !containStreamUsage {
			response := helper.GenerateFinalUsageResponse(responseId, createAt, model, *usage)
			response.SetSystemFingerprint(systemFingerprint)
			helper.ObjectData(c, response)
		}
		helper.Done(c)

	case types.RelayFormatClaude:
		var streamResponse dto.ChatCompletionsStreamResponse
		if err := common.Unmarshal(common.StringToByteSlice(lastStreamData), &streamResponse); err != nil {
			common.SysLog("error unmarshalling stream response: " + err.Error())
			return
		}

		info.ClaudeConvertInfo.Usage = usage

		claudeResponses := service.StreamResponseOpenAI2Claude(&streamResponse, info)
		for _, resp := range claudeResponses {
			_ = helper.ClaudeData(c, *resp)
		}
		info.ClaudeConvertInfo.Done = true

	case types.RelayFormatGemini:
		var streamResponse dto.ChatCompletionsStreamResponse
		if err := common.Unmarshal(common.StringToByteSlice(lastStreamData), &streamResponse); err != nil {
			common.SysLog("error unmarshalling stream response: " + err.Error())
			return
		}

		// 这里处理的是 openai 最后一个流响应，其 delta 为空，有 finish_reason 字段
		// 因此相比较于 google 官方的流响应，由 openai 转换而来会多一个 parts 为空，finishReason 为 STOP 的响应
		// 而包含最后一段文本输出的响应（倒数第二个）的 finishReason 为 null
		// 暂不知是否有程序会不兼容。

		geminiResponse := service.StreamResponseOpenAI2Gemini(&streamResponse, info)

		// openai 流响应开头的空数据
		if geminiResponse == nil {
			return
		}

		geminiResponseStr, err := common.Marshal(geminiResponse)
		if err != nil {
			common.SysLog("error marshalling gemini response: " + err.Error())
			return
		}

		// 发送最终的 Gemini 响应
		c.Render(-1, common.CustomEvent{Data: "data: " + string(geminiResponseStr)})
		_ = helper.FlushWriter(c)
	}
}
