package openaicompat

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatCompletionsRequestToResponsesRequestGPT6Rules(t *testing.T) {
	t.Run("rejects legacy functions to avoid silent tool loss", func(t *testing.T) {
		_, err := ChatCompletionsRequestToResponsesRequest(&dto.GeneralOpenAIRequest{
			Model: "gpt-6.3-astra",
			Messages: []dto.Message{
				{Role: "user", Content: "ping"},
			},
			Functions: json.RawMessage(`[{"name":"ping","parameters":{"type":"object"}}]`),
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "legacy functions")
	})

	t.Run("converts tools and reasoning effort max", func(t *testing.T) {
		out, err := ChatCompletionsRequestToResponsesRequest(&dto.GeneralOpenAIRequest{
			Model:           "gpt-6.3-astra",
			ReasoningEffort: "max",
			Messages: []dto.Message{
				{Role: "user", Content: "call ping"},
			},
			Tools: []dto.ToolCallRequest{
				{
					Type: "function",
					Function: dto.FunctionRequest{
						Name:       "ping",
						Parameters: map[string]any{"type": "object"},
					},
				},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, out.Reasoning)
		assert.Equal(t, "max", out.Reasoning.Effort)
		assert.Equal(t, "detailed", out.Reasoning.Summary)
		assert.JSONEq(t, `[{"type":"function","name":"ping","description":"","parameters":{"type":"object"}}]`, string(out.Tools))
	})

	t.Run("does not force summary detailed when effort is none", func(t *testing.T) {
		out, err := ChatCompletionsRequestToResponsesRequest(&dto.GeneralOpenAIRequest{
			Model:           "gpt-6.1-terra",
			ReasoningEffort: "none",
			Messages: []dto.Message{
				{Role: "user", Content: "hi"},
			},
		})
		require.NoError(t, err)
		require.NotNil(t, out.Reasoning)
		assert.Equal(t, "none", out.Reasoning.Effort)
		assert.Empty(t, out.Reasoning.Summary)
	})
}
