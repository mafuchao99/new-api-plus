package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"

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
	if apiErr := responsesObjectError(common.JsonRawMessageToString(responsesResponse.Status), responsesResponse.GetOpenAIError(), resp.StatusCode); apiErr != nil {
		return nil, apiErr
	}

	// 写入新的 response body
	service.IOCopyBytesGracefully(c, resp, responseBody)

	var toolTracker responsesBuiltInToolTracker
	toolTracker.observeOutput(responsesResponse.Output)
	toolTracker.apply(c, info)

	// compute usage
	outputText := ""
	if !responsesResponse.Usage.HasCounts() {
		outputText = extractResponsesOutputTextForUsage(&responsesResponse)
	}
	usage := resolveResponsesUsage(c, info, responsesResponse.Usage, outputText)
	return usage, nil
}

func responsesObjectError(status string, oaiError *types.OpenAIError, statusCode int) *types.NewAPIError {
	errStatus := statusCode
	if errStatus == 0 || (errStatus >= http.StatusOK && errStatus < http.StatusMultipleChoices) {
		errStatus = http.StatusBadGateway
	}
	if oaiError != nil && (oaiError.Type != "" || oaiError.Message != "" || oaiError.Code != nil) {
		return types.WithOpenAIError(*oaiError, errStatus)
	}
	if status == "failed" {
		return types.NewOpenAIError(fmt.Errorf("responses failed with status failed"), types.ErrorCodeBadResponse, errStatus)
	}
	return nil
}

// A response.done alias can carry a failed response even on an HTTP 200 stream.
func responsesStreamError(event *dto.ResponsesStreamResponse) *types.NewAPIError {
	failed := event.Type == "response.failed" || event.Type == "response.error" || event.Type == "error"
	upstream := dto.GetOpenAIError(event.Error)
	if event.Response != nil {
		if common.JsonRawMessageToString(event.Response.Status) == "failed" {
			failed = true
		}
		if nested := event.Response.GetOpenAIError(); nested != nil {
			upstream = nested
		}
	}
	if upstream != nil && (upstream.Type != "" || upstream.Message != "" || upstream.Code != nil) {
		return types.WithOpenAIError(*upstream, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	if failed {
		return types.NewOpenAIError(fmt.Errorf("responses stream failed: %s", event.Type), types.ErrorCodeBadResponse, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
	}
	return nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var counts dto.ResponsesUsage
	var responseTextBuilder strings.Builder
	var toolTracker responsesBuiltInToolTracker
	var lastTerminalResp *dto.OpenAIResponsesResponse
	var sawTerminal bool
	var streamErr *types.NewAPIError

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {

		// 检查当前数据是否包含 completed 状态和 usage 信息
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, "failed to unmarshal stream response: "+err.Error())
			sr.Error(err)
			return
		}
		sendResponsesStreamData(c, streamResponse, data)
		if streamErr = responsesStreamError(&streamResponse); streamErr != nil {
			counts.MergeEvent(&streamResponse)
			common.SetContextKey(c, constant.ContextKeyStreamErrorSent, true)
			sr.Stop(streamErr)
			return
		}
		switch streamResponse.Type {
		case "response.completed", "response.incomplete", "response.done":
			sawTerminal = true
			counts.MergeEvent(&streamResponse)
			if streamResponse.Response != nil {
				if lastTerminalResp == nil || len(lastTerminalResp.Output) == 0 {
					lastTerminalResp = streamResponse.Response
				}
				toolTracker.observeOutput(streamResponse.Response.Output)
			}
		case "response.output_text.delta", "response.refusal.delta", "response.reasoning_summary_text.delta", "response.function_call_arguments.delta":
			// 处理输出文本
			responseTextBuilder.WriteString(streamResponse.Delta)
		case dto.ResponsesOutputTypeItemDone:
			toolTracker.observeDoneEvent(&streamResponse)
		}
	})

	if streamErr != nil {
		return counts.ToUsage(), streamErr
	}
	toolTracker.apply(c, info)

	if counts.HasCounts() {
		return counts.ToUsage(), nil
	}
	outputText := responseTextBuilder.String()
	if outputText == "" && lastTerminalResp != nil {
		outputText = extractResponsesOutputTextForUsage(lastTerminalResp)
	}
	if !counts.HasAnyCount() && !sawTerminal && outputText == "" {
		return counts.ToUsage(), nil
	}
	return resolveResponsesUsage(c, info, &counts, outputText), nil
}

// A done event and terminal output can describe the same call with different
// levels of detail. Treat anonymous items as a lower bound on the number of
// calls, never as additional calls on top of an identified terminal snapshot.
type builtInToolCalls struct {
	ids     map[string]bool
	indices map[int]bool
	count   int
}

func (calls *builtInToolCalls) observe(ids [3]string, index *int) {
	if calls.ids == nil {
		calls.ids = make(map[string]bool)
		calls.indices = make(map[int]bool)
	}
	seen := index != nil && calls.indices[*index]
	if index != nil {
		calls.indices[*index] = true
	}
	for _, id := range ids {
		if id != "" && calls.ids[id] {
			seen = true
		}
	}
	for _, id := range ids {
		if id != "" {
			calls.ids[id] = true
		}
	}
	if !seen {
		calls.count++
	}
}

type builtInToolCallState struct {
	done       builtInToolCalls
	identified builtInToolCalls
	maxOutput  int
}

type builtInToolSnapshot struct {
	web, file builtInToolCalls
}

type responsesBuiltInToolTracker struct {
	web, file       builtInToolCallState
	hasImageGen     bool
	imageGenQuality string
	imageGenSize    string
}

func (t *responsesBuiltInToolTracker) observeItem(item *dto.ResponsesOutput, eventItemID string, index *int, snapshot *builtInToolSnapshot) {
	if item == nil {
		return
	}
	var state *builtInToolCallState
	switch item.Type {
	case dto.ResponsesOutputTypeImageGenerationCall:
		t.hasImageGen = true
		if t.imageGenQuality == "" {
			t.imageGenQuality = item.Quality
		}
		if t.imageGenSize == "" {
			t.imageGenSize = item.Size
		}
		return
	case dto.BuildInCallWebSearchCall:
		state = &t.web
	case dto.BuildInCallFileSearchCall:
		state = &t.file
	default:
		return
	}
	ids := [3]string{strings.TrimSpace(item.CallId), strings.TrimSpace(item.ID), strings.TrimSpace(eventItemID)}
	if ids != [3]string{} {
		state.identified.observe(ids, nil)
	}
	if snapshot == nil {
		state.done.observe(ids, index)
		return
	}
	calls := &snapshot.web
	if state == &t.file {
		calls = &snapshot.file
	}
	calls.observe(ids, index)
	state.maxOutput = max(state.maxOutput, calls.count)
}

func (t *responsesBuiltInToolTracker) observeDoneEvent(event *dto.ResponsesStreamResponse) {
	t.observeItem(event.Item, event.ItemID, event.OutputIndex, nil)
}

func (t *responsesBuiltInToolTracker) observeOutput(output []dto.ResponsesOutput) {
	var snapshot builtInToolSnapshot
	for i := range output {
		t.observeItem(&output[i], "", &i, &snapshot)
	}
}

func (t *responsesBuiltInToolTracker) apply(c *gin.Context, info *relaycommon.RelayInfo) {
	if t.hasImageGen && c != nil {
		c.Set("image_generation_call", true)
		c.Set("image_generation_call_quality", t.imageGenQuality)
		c.Set("image_generation_call_size", t.imageGenSize)
	}
	if info == nil {
		return
	}
	info.InitResponsesUsageInfo(nil)
	for name, state := range map[string]*builtInToolCallState{
		dto.BuildInToolWebSearchPreview: &t.web,
		dto.BuildInToolFileSearch:       &t.file,
	} {
		count := max(state.done.count, state.maxOutput, state.identified.count)
		entry := info.BuiltInTools[name]
		if entry == nil && count > 0 {
			entry = &relaycommon.BuildInToolInfo{ToolName: name}
			info.BuiltInTools[name] = entry
		}
		if entry != nil {
			entry.CallCount = count
		}
	}
}

func extractResponsesOutputTextForUsage(resp *dto.OpenAIResponsesResponse) string {
	if resp == nil || len(resp.Output) == 0 {
		return ""
	}
	var sb strings.Builder
	if text := service.ExtractOutputTextFromResponses(resp); text != "" {
		sb.WriteString(text)
	}
	for _, out := range resp.Output {
		if out.Type == "message" && (out.Role == "" || out.Role == "assistant") {
			for _, part := range out.Content {
				if part.Type == "refusal" && part.Refusal != "" {
					sb.WriteString(part.Refusal)
				}
			}
		}
		if out.Type == "function_call" {
			if name := strings.TrimSpace(out.Name); name != "" {
				sb.WriteString(name)
			}
			if args := out.ArgumentsString(); args != "" {
				sb.WriteString(args)
			}
		}
	}
	return sb.String()
}

func resolveResponsesUsage(c *gin.Context, info *relaycommon.RelayInfo, counts *dto.ResponsesUsage, outputText string) *dto.Usage {
	if counts.HasCounts() {
		return counts.ToUsage()
	}
	estPrompt := 0
	modelName := ""
	if info != nil {
		estPrompt = info.GetEstimatePromptTokens()
		if info.ChannelMeta != nil {
			modelName = info.UpstreamModelName
		}
		if modelName == "" {
			modelName = info.OriginModelName
		}
	}
	if estPrompt == 0 && c != nil {
		estPrompt = common.GetContextKeyInt(c, constant.ContextKeyEstimatedTokens)
	}
	if modelName == "" && c != nil {
		modelName = common.GetContextKeyString(c, constant.ContextKeyOriginalModel)
	}
	estCompletion := service.EstimateTokenByModel(modelName, outputText)
	usage, usedFallback := counts.ToUsageWithFallback(estPrompt, estCompletion)
	if usedFallback && c != nil {
		common.SetContextKey(c, constant.ContextKeyLocalCountTokens, true)
	}
	return usage
}
