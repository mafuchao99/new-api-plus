package openaicompat

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatCompletionsRequestToResponsesRequestGPT6Rules(t *testing.T) {
	t.Run("rejects legacy functions, function_call, and n>1 with 400 SkipRetry", func(t *testing.T) {
		nTwo := 2
		cases := []*dto.GeneralOpenAIRequest{
			{
				Model:     "gpt-6.3-astra",
				Messages:  []dto.Message{{Role: "user", Content: "ping"}},
				Functions: json.RawMessage(`[{"name":"ping","parameters":{"type":"object"}}]`),
			},
			{
				Model:        "gpt-6.3-astra",
				Messages:     []dto.Message{{Role: "user", Content: "ping"}},
				FunctionCall: json.RawMessage(`"auto"`),
			},
			{
				Model:    "gpt-6.3-astra",
				Messages: []dto.Message{{Role: "user", Content: "ping"}},
				N:        &nTwo,
			},
		}
		for _, req := range cases {
			_, err := ChatCompletionsRequestToResponsesRequest(req)
			require.Error(t, err)
			var apiErr *types.NewAPIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
			assert.True(t, types.IsSkipRetryError(apiErr))
		}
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

	t.Run("preserves strict true/false, service_tier, prompt_cache_key, retention, and safety_identifier", func(t *testing.T) {
		strictTrue := true
		strictFalse := false
		out, err := ChatCompletionsRequestToResponsesRequest(&dto.GeneralOpenAIRequest{
			Model: "gpt-6.3-astra",
			Messages: []dto.Message{
				{Role: "user", Content: "hi"},
			},
			Tools: []dto.ToolCallRequest{
				{
					Type: "function",
					Function: dto.FunctionRequest{
						Name:       "ping",
						Strict:     &strictTrue,
						Parameters: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
					},
				},
				{
					Type: "function",
					Function: dto.FunctionRequest{
						Name:       "loose",
						Strict:     &strictFalse,
						Parameters: map[string]any{"type": "object"},
					},
				},
				{
					Type: "function",
					Function: dto.FunctionRequest{
						Name:       "default_strict",
						Parameters: map[string]any{"type": "object"},
					},
				},
			},
			ServiceTier:          json.RawMessage(`"priority"`),
			PromptCacheKey:       "key",
			PromptCacheRetention: json.RawMessage(`"24h"`),
			SafetyIdentifier:     json.RawMessage(`"user1"`),
		})
		require.NoError(t, err)
		assert.Equal(t, "priority", out.ServiceTier)
		assert.Equal(t, `"key"`, string(out.PromptCacheKey))
		assert.Equal(t, `"24h"`, string(out.PromptCacheRetention))
		assert.Equal(t, `"user1"`, string(out.SafetyIdentifier))

		var tools []map[string]any
		require.NoError(t, common.Unmarshal(out.Tools, &tools))
		require.Len(t, tools, 3)
		assert.Equal(t, true, tools[0]["strict"])
		assert.Equal(t, false, tools[1]["strict"])
		_, hasDefaultStrict := tools[2]["strict"]
		assert.False(t, hasDefaultStrict)
	})
}

func TestResponsesResponseToChatCompletionsMixedOutputAndCacheWriteUsage(t *testing.T) {
	t.Run("preserves both text content and parallel tool_calls with finish_reason tool_calls", func(t *testing.T) {
		resp := &dto.OpenAIResponsesResponse{
			Model:     "gpt-6.3-astra",
			CreatedAt: 1796947200,
			Output: []dto.ResponsesOutput{
				{
					Type:    "message",
					Role:    "assistant",
					Content: []dto.ResponsesOutputContent{{Type: "output_text", Text: "calling ping"}},
				},
				{
					Type:      "function_call",
					ID:        "fc_1",
					CallId:    "call_1",
					Name:      "ping",
					Arguments: json.RawMessage(`"{}"`),
				},
				{
					Type:      "function_call",
					ID:        "fc_2",
					CallId:    "call_2",
					Name:      "pong",
					Arguments: json.RawMessage(`"{\"n\":2}"`),
				},
			},
			Usage: &dto.ResponsesUsage{
				InputTokens:  common.GetPointer(100),
				OutputTokens: common.GetPointer(5),
				TotalTokens:  common.GetPointer(105),
				InputTokensDetails: &dto.ResponsesInputDetails{
					CachedTokens:     common.GetPointer(4),
					CacheWriteTokens: common.GetPointer(40),
				},
			},
		}

		chatResp, usage, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl_1")
		require.NoError(t, err)
		require.Len(t, chatResp.Choices, 1)
		choice := chatResp.Choices[0]
		assert.Equal(t, "tool_calls", choice.FinishReason)
		assert.Equal(t, "calling ping", choice.Message.StringContent())
		toolCalls := choice.Message.ParseToolCalls()
		require.Len(t, toolCalls, 2)
		assert.Equal(t, "call_1", toolCalls[0].ID)
		assert.Equal(t, "ping", toolCalls[0].Function.Name)
		assert.Equal(t, "{}", toolCalls[0].Function.Arguments)
		assert.Equal(t, "call_2", toolCalls[1].ID)
		assert.Equal(t, "pong", toolCalls[1].Function.Name)
		assert.Equal(t, `{"n":2}`, toolCalls[1].Function.Arguments)

		assert.Equal(t, 4, usage.PromptTokensDetails.CachedTokens)
		assert.Equal(t, 40, usage.PromptTokensDetails.CacheWriteTokens)
		assert.Equal(t, 40, usage.PromptTokensDetails.CacheCreationTokensTotal())
	})

	t.Run("propagates legacy cached_creation_tokens and deduplicates with native cache_write_tokens", func(t *testing.T) {
		resp := &dto.OpenAIResponsesResponse{
			Model: "gpt-6.3-astra",
			Output: []dto.ResponsesOutput{
				{
					Type:    "message",
					Role:    "assistant",
					Content: []dto.ResponsesOutputContent{{Type: "output_text", Text: "ok"}},
				},
			},
			Usage: &dto.ResponsesUsage{
				InputTokens:  common.GetPointer(100),
				OutputTokens: common.GetPointer(5),
				TotalTokens:  common.GetPointer(105),
				InputTokensDetails: &dto.ResponsesInputDetails{
					CachedTokens:         common.GetPointer(4),
					CachedCreationTokens: common.GetPointer(40),
					CacheWriteTokens:     common.GetPointer(40),
				},
			},
		}
		_, usage, err := ResponsesResponseToChatCompletionsResponse(resp, "chatcmpl_2")
		require.NoError(t, err)
		assert.Equal(t, 40, usage.PromptTokensDetails.CachedCreationTokens)
		assert.Equal(t, 40, usage.PromptTokensDetails.CacheWriteTokens)
		assert.Equal(t, 40, usage.PromptTokensDetails.CacheCreationTokensTotal())
	})

	t.Run("maps incomplete_details reason to length and content_filter", func(t *testing.T) {
		for _, tc := range []struct {
			reason     string
			wantFinish string
		}{
			{reason: "max_output_tokens", wantFinish: "length"},
			{reason: "content_filter", wantFinish: "content_filter"},
		} {
			chatResp, _, err := ResponsesResponseToChatCompletionsResponse(&dto.OpenAIResponsesResponse{
				Model:             "gpt-6.3-astra",
				Status:            json.RawMessage(`"incomplete"`),
				IncompleteDetails: &dto.IncompleteDetails{Reason: tc.reason},
				Output: []dto.ResponsesOutput{
					{
						Type:    "message",
						Role:    "assistant",
						Content: []dto.ResponsesOutputContent{{Type: "output_text", Text: "partial"}},
					},
				},
			}, "chatcmpl_inc")
			require.NoError(t, err)
			require.Len(t, chatResp.Choices, 1)
			assert.Equal(t, tc.wantFinish, chatResp.Choices[0].FinishReason)
		}
	})
}

func TestCustomToolChatResponsesRoundTrip(t *testing.T) {
	var chat dto.GeneralOpenAIRequest
	require.NoError(t, common.UnmarshalJsonStr(`{"model":"gpt-6.3-astra",
    "tools":[{"type":"custom","custom":{"name":"exec","format":{"type":"text"}}}],
    "tool_choice":{"type":"custom","custom":{"name":"exec"}},
    "messages":[{"role":"assistant","tool_calls":[{"id":"a","type":"custom","custom":{"name":"exec","input":"text('测试')"}}]},
    {"role":"tool","tool_call_id":"a","content":"done"}]}`, &chat))
	assert.Contains(t, chat.GetTokenCountMeta().CombineText, "text('测试')")
	req, err := ChatCompletionsRequestToResponsesRequest(&chat)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"type":"custom","name":"exec","format":{"type":"text"}}]`, string(req.Tools))
	assert.JSONEq(t, `{"type":"custom","name":"exec"}`, string(req.ToolChoice))
	assert.JSONEq(t, `[{"role":"assistant","content":""},{"type":"custom_tool_call","call_id":"a","name":"exec","input":"text('测试')"},{"type":"custom_tool_call_output","call_id":"a","output":"done"}]`, string(req.Input))
	var response dto.OpenAIResponsesResponse
	require.NoError(t, common.UnmarshalJsonStr(`{"output":[{"type":"custom_tool_call","call_id":"a","name":"exec","input":"text('测试')"}]}`, &response))
	out, _, err := ResponsesResponseToChatCompletionsResponse(&response, "chat-1")
	require.NoError(t, err)
	require.Len(t, out.Choices, 1)
	assert.Equal(t, "tool_calls", out.Choices[0].FinishReason)
	assert.JSONEq(t, string(chat.Messages[0].ToolCalls), string(out.Choices[0].Message.ToolCalls))
}
