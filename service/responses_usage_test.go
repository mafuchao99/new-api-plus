package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponsesUsageAccumulator(t *testing.T) {
	t.Run("uses upstream terminal usage when present", func(t *testing.T) {
		info := &relaycommon.RelayInfo{OriginModelName: "gpt-5"}
		info.SetEstimatePromptTokens(50)
		acc := NewResponsesUsageAccumulator(info)
		acc.Observe(&dto.ResponsesStreamResponse{
			Type:  "response.output_text.delta",
			Delta: "hello world",
		})
		acc.Observe(&dto.ResponsesStreamResponse{
			Type: "response.completed",
			Response: &dto.OpenAIResponsesResponse{
				Usage: &dto.ResponsesUsage{
					InputTokens:  common.GetPointer(120),
					OutputTokens: common.GetPointer(30),
					TotalTokens:  common.GetPointer(150),
				},
			},
		})
		usage := acc.Finish(nil)
		require.NotNil(t, usage)
		assert.Equal(t, 120, usage.PromptTokens)
		assert.Equal(t, 30, usage.CompletionTokens)
		assert.Equal(t, 150, usage.TotalTokens)
	})

	t.Run("estimates prompt and completion tokens when interrupted before terminal", func(t *testing.T) {
		info := &relaycommon.RelayInfo{OriginModelName: "gpt-5"}
		info.SetEstimatePromptTokens(88)
		acc := NewResponsesUsageAccumulator(info)
		acc.Observe(&dto.ResponsesStreamResponse{
			Type:  "response.output_text.delta",
			Delta: "partial output before disconnect",
		})
		usage := acc.Finish(nil)
		require.NotNil(t, usage)
		assert.Equal(t, 88, usage.PromptTokens)
		assert.Greater(t, usage.CompletionTokens, 0)
		assert.Equal(t, usage.PromptTokens+usage.CompletionTokens, usage.TotalTokens)
	})

	t.Run("failed response with no output does not invent prompt usage", func(t *testing.T) {
		info := &relaycommon.RelayInfo{OriginModelName: "gpt-5"}
		info.SetEstimatePromptTokens(88)
		acc := NewResponsesUsageAccumulator(info)
		acc.Observe(&dto.ResponsesStreamResponse{
			Type: "response.failed",
		})
		usage := acc.Finish(nil)
		require.NotNil(t, usage)
		assert.Equal(t, 0, usage.PromptTokens)
		assert.Equal(t, 0, usage.CompletionTokens)
	})

	t.Run("deduplicates built-in web search tool calls across item.done and completed", func(t *testing.T) {
		info := &relaycommon.RelayInfo{OriginModelName: "gpt-5"}
		acc := NewResponsesUsageAccumulator(info)
		acc.Observe(&dto.ResponsesStreamResponse{
			Type: dto.ResponsesOutputTypeItemDone,
			Item: &dto.ResponsesOutput{ID: "ws_1", Type: dto.BuildInCallWebSearchCall},
		})
		acc.Observe(&dto.ResponsesStreamResponse{
			Type: "response.completed",
			Response: &dto.OpenAIResponsesResponse{
				Output: []dto.ResponsesOutput{{ID: "ws_1", Type: dto.BuildInCallWebSearchCall}},
				Usage: &dto.ResponsesUsage{
					InputTokens:  common.GetPointer(10),
					OutputTokens: common.GetPointer(5),
				},
			},
		})
		_ = acc.Finish(nil)
		require.NotNil(t, info.BuiltInTools[dto.BuildInToolWebSearchPreview])
		assert.Equal(t, 1, info.BuiltInTools[dto.BuildInToolWebSearchPreview].CallCount)
	})
}
