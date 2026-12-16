package service

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// ResponsesUsageAccumulator tracks token usage and billable built-in tool calls
// across a Responses WebSocket stream so settlement matches HTTP SSE billing.
type ResponsesUsageAccumulator struct {
	info            *relaycommon.RelayInfo
	counts          dto.ResponsesUsage
	outputText      strings.Builder
	webSearchIDs    map[string]struct{}
	webSearchCount  int
	fileSearchIDs   map[string]struct{}
	fileSearchCount int
	hasImageGen     bool
	imageGenQuality string
	imageGenSize    string
	started         bool
	failed          bool
	finished        bool
	finalUsage      *dto.Usage
}

func NewResponsesUsageAccumulator(info *relaycommon.RelayInfo) *ResponsesUsageAccumulator {
	return &ResponsesUsageAccumulator{info: info}
}

func (a *ResponsesUsageAccumulator) Observe(event *dto.ResponsesStreamResponse) {
	if a == nil || event == nil || a.finished {
		return
	}
	a.started = true
	a.counts.MergeEvent(event)

	var responseStatus string
	if event.Response != nil {
		responseStatus = common.JsonRawMessageToString(event.Response.Status)
	}
	switch {
	case event.Type == "error" || event.Type == "response.failed" || event.Type == "response.error" || responseStatus == "failed":
		a.failed = true
	case event.Type == "response.completed" || event.Type == "response.done" || responseStatus == "completed":
		if a.info != nil && a.info.StreamStatus != nil {
			a.info.StreamStatus.MarkCompleted()
		}
	}

	switch event.Type {
	case "response.completed", "response.done", "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
		if event.Response != nil {
			if a.outputText.Len() == 0 {
				a.outputText.WriteString(ExtractOutputTextFromResponses(event.Response))
				for _, out := range event.Response.Output {
					if out.Type == "custom_tool_call" {
						a.outputText.WriteString(out.Name)
						a.outputText.WriteString(common.JsonRawMessageToString(out.Input))
					}
					if out.Type == "function_call" {
						a.outputText.WriteString(strings.TrimSpace(out.Name))
						a.outputText.WriteString(out.ArgumentsString())
					}
				}
			}
			for i := range event.Response.Output {
				a.observeItem(&event.Response.Output[i])
			}
		}
	case "response.output_text.delta", "response.function_call_arguments.delta",
		"response.reasoning_summary_text.delta", "response.reasoning_text.delta",
		"response.refusal.delta", "response.custom_tool_call_input.delta":
		a.outputText.WriteString(event.Delta)
	case dto.ResponsesOutputTypeItemDone:
		if event.Item != nil {
			a.observeItem(event.Item)
		}
	}
}

func (a *ResponsesUsageAccumulator) observeItem(item *dto.ResponsesOutput) {
	if item == nil {
		return
	}
	switch item.Type {
	case dto.BuildInCallWebSearchCall:
		if id := strings.TrimSpace(item.ID); id != "" {
			if a.webSearchIDs == nil {
				a.webSearchIDs = make(map[string]struct{})
			}
			if _, exists := a.webSearchIDs[id]; !exists {
				a.webSearchIDs[id] = struct{}{}
				a.webSearchCount++
			}
		} else {
			a.webSearchCount++
		}
	case dto.BuildInCallFileSearchCall:
		if id := strings.TrimSpace(item.ID); id != "" {
			if a.fileSearchIDs == nil {
				a.fileSearchIDs = make(map[string]struct{})
			}
			if _, exists := a.fileSearchIDs[id]; !exists {
				a.fileSearchIDs[id] = struct{}{}
				a.fileSearchCount++
			}
		} else {
			a.fileSearchCount++
		}
	case dto.ResponsesOutputTypeImageGenerationCall:
		a.hasImageGen = true
		if item.Quality != "" {
			a.imageGenQuality = item.Quality
		}
		if item.Size != "" {
			a.imageGenSize = item.Size
		}
	}
}

func (a *ResponsesUsageAccumulator) Finish(c *gin.Context) *dto.Usage {
	if a == nil {
		return &dto.Usage{}
	}
	if a.finished {
		return a.finalUsage
	}
	a.finished = true

	if a.hasImageGen && c != nil {
		c.Set("image_generation_call", true)
		c.Set("image_generation_call_quality", a.imageGenQuality)
		c.Set("image_generation_call_size", a.imageGenSize)
	}
	if a.info != nil && (a.webSearchCount > 0 || a.fileSearchCount > 0) {
		a.info.InitResponsesUsageInfo(nil)
		if a.webSearchCount > 0 {
			entry := a.info.BuiltInTools[dto.BuildInToolWebSearchPreview]
			if entry == nil {
				entry = &relaycommon.BuildInToolInfo{ToolName: dto.BuildInToolWebSearchPreview}
				a.info.BuiltInTools[dto.BuildInToolWebSearchPreview] = entry
			}
			if a.webSearchCount > entry.CallCount {
				entry.CallCount = a.webSearchCount
			}
		}
		if a.fileSearchCount > 0 {
			entry := a.info.BuiltInTools[dto.BuildInToolFileSearch]
			if entry == nil {
				entry = &relaycommon.BuildInToolInfo{ToolName: dto.BuildInToolFileSearch}
				a.info.BuiltInTools[dto.BuildInToolFileSearch] = entry
			}
			if a.fileSearchCount > entry.CallCount {
				entry.CallCount = a.fileSearchCount
			}
		}
	}

	if a.counts.HasCounts() {
		a.finalUsage = a.counts.ToUsage()
		return a.finalUsage
	}

	modelName := ""
	estPrompt := 0
	if a.info != nil {
		estPrompt = a.info.GetEstimatePromptTokens()
		if a.info.ChannelMeta != nil {
			modelName = a.info.UpstreamModelName
		}
		if modelName == "" {
			modelName = a.info.OriginModelName
		}
	}
	if estPrompt == 0 && c != nil {
		estPrompt = common.GetContextKeyInt(c, constant.ContextKeyEstimatedTokens)
	}
	if modelName == "" && c != nil {
		modelName = common.GetContextKeyString(c, constant.ContextKeyOriginalModel)
	}

	estCompletion := EstimateTokenByModel(modelName, a.outputText.String())
	if estCompletion == 0 && (!a.started || a.failed) {
		estPrompt = 0
	}
	usage, usedFallback := a.counts.ToUsageWithFallback(estPrompt, estCompletion)
	if usedFallback && c != nil && (usage.PromptTokens > 0 || usage.CompletionTokens > 0) {
		common.SetContextKey(c, constant.ContextKeyLocalCountTokens, true)
	}
	a.finalUsage = usage
	return a.finalUsage
}
