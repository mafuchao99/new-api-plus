package openai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertOpenAIRequestGPT6Compatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	adaptor := &Adaptor{}

	t.Run("gpt-6.3-astra-max strips sampling including top_logprobs and converts max_tokens and system role", func(t *testing.T) {
		temp := 0.7
		topP := 0.9
		logprobs := true
		topLogprobs := 2
		maxTokens := uint(1024)
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6.3-astra-max",
			},
		}
		req := &dto.GeneralOpenAIRequest{
			Model:       "gpt-6.3-astra-max",
			MaxTokens:   &maxTokens,
			Temperature: &temp,
			TopP:        &topP,
			LogProbs:    &logprobs,
			TopLogProbs: &topLogprobs,
			Messages: []dto.Message{
				{Role: "system", Content: "you are helpful"},
				{Role: "user", Content: "hello"},
			},
		}

		converted, err := adaptor.ConvertOpenAIRequest(c, info, req)
		require.NoError(t, err)
		out, ok := converted.(*dto.GeneralOpenAIRequest)
		require.True(t, ok)

		assert.Equal(t, "gpt-6.3-astra", out.Model)
		assert.Equal(t, "gpt-6.3-astra", info.UpstreamModelName)
		assert.Equal(t, "max", out.ReasoningEffort)
		assert.Equal(t, "max", info.ReasoningEffort)
		assert.Nil(t, out.MaxTokens)
		require.NotNil(t, out.MaxCompletionTokens)
		assert.Equal(t, uint(1024), *out.MaxCompletionTokens)
		assert.Nil(t, out.Temperature)
		assert.Nil(t, out.TopP)
		assert.Nil(t, out.LogProbs)
		assert.Nil(t, out.TopLogProbs)
		assert.Equal(t, "developer", out.Messages[0].Role)
	})

	t.Run("explicit reasoning_effort takes precedence over model suffix", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6.3-astra-max",
			},
		}
		req := &dto.GeneralOpenAIRequest{
			Model:           "gpt-6.3-astra-max",
			ReasoningEffort: "low",
			Messages:        []dto.Message{{Role: "user", Content: "hello"}},
		}

		converted, err := adaptor.ConvertOpenAIRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(*dto.GeneralOpenAIRequest)
		assert.Equal(t, "gpt-6.3-astra", out.Model)
		assert.Equal(t, "low", out.ReasoningEffort)
		assert.Equal(t, "low", info.ReasoningEffort)
	})

	t.Run("gpt-6-sol-none preserves explicit zero sampling params", func(t *testing.T) {
		temp := 0.0
		topP := 0.0
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6-sol-none",
			},
		}
		req := &dto.GeneralOpenAIRequest{
			Model:       "gpt-6-sol-none",
			Temperature: &temp,
			TopP:        &topP,
			Messages:    []dto.Message{{Role: "user", Content: "hello"}},
		}

		converted, err := adaptor.ConvertOpenAIRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(*dto.GeneralOpenAIRequest)

		assert.Equal(t, "gpt-6-sol", out.Model)
		assert.Equal(t, "none", out.ReasoningEffort)
		require.NotNil(t, out.Temperature)
		assert.Equal(t, 0.0, *out.Temperature)
		require.NotNil(t, out.TopP)
		assert.Equal(t, 0.0, *out.TopP)
	})

	t.Run("gpt-6.3-astra rejects unsupported none and minimal with 400 SkipRetry", func(t *testing.T) {
		for _, effort := range []string{"none", "minimal"} {
			info := &relaycommon.RelayInfo{
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelType:       constant.ChannelTypeOpenAI,
					UpstreamModelName: "gpt-6.3-astra",
				},
			}
			_, err := adaptor.ConvertOpenAIRequest(c, info, &dto.GeneralOpenAIRequest{
				Model:           "gpt-6.3-astra",
				ReasoningEffort: effort,
				Messages:        []dto.Message{{Role: "user", Content: "hi"}},
			})
			require.Error(t, err)
			var apiErr *types.NewAPIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
			assert.True(t, types.IsSkipRetryError(apiErr))
		}
	})

	t.Run("gpt-60-custom is not misclassified as gpt-6", func(t *testing.T) {
		temp := 0.7
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-60-custom",
			},
		}
		converted, err := adaptor.ConvertOpenAIRequest(c, info, &dto.GeneralOpenAIRequest{
			Model:       "gpt-60-custom",
			Temperature: &temp,
			Messages:    []dto.Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "hi"}},
		})
		require.NoError(t, err)
		out := converted.(*dto.GeneralOpenAIRequest)
		require.NotNil(t, out.Temperature)
		assert.Equal(t, 0.7, *out.Temperature)
		assert.Equal(t, "system", out.Messages[0].Role)
	})
}

func TestConvertClaudeRequestToOpenAIGPT6Effort(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	adaptor := &Adaptor{}
	maxTokens := uint(200)

	t.Run("maps output_config.effort max to reasoning_effort", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6.3-astra",
			},
		}
		claudeReq := &dto.ClaudeRequest{
			Model:        "gpt-6.3-astra",
			MaxTokens:    &maxTokens,
			OutputConfig: json.RawMessage(`{"effort":"max"}`),
			Messages: []dto.ClaudeMessage{
				{Role: "user", Content: "hi"},
			},
		}

		converted, err := adaptor.ConvertClaudeRequest(c, info, claudeReq)
		require.NoError(t, err)
		out := converted.(*dto.GeneralOpenAIRequest)
		assert.Equal(t, "max", out.ReasoningEffort)
		assert.Equal(t, "max", info.ReasoningEffort)
	})

	t.Run("maps thinking disabled to none and rejects on gpt-6.3-astra with 400", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6.3-astra",
			},
		}
		claudeReq := &dto.ClaudeRequest{
			Model:        "gpt-6.3-astra",
			MaxTokens:    &maxTokens,
			Thinking:     &dto.Thinking{Type: "disabled"},
			OutputConfig: json.RawMessage(`{"effort":"max"}`),
			Messages: []dto.ClaudeMessage{
				{Role: "user", Content: "hi"},
			},
		}

		_, err := adaptor.ConvertClaudeRequest(c, info, claudeReq)
		require.Error(t, err)
		var apiErr *types.NewAPIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
	})

	t.Run("maps Claude tool_choice variants and disable_parallel_tool_use", func(t *testing.T) {
		tests := []struct {
			name            string
			toolChoice      any
			wantChoice      any
			wantParallelNil bool
			wantParallelVal bool
		}{
			{
				name:            "auto",
				toolChoice:      map[string]any{"type": "auto"},
				wantChoice:      "auto",
				wantParallelNil: true,
			},
			{
				name:            "any maps to required",
				toolChoice:      map[string]any{"type": "any"},
				wantChoice:      "required",
				wantParallelNil: true,
			},
			{
				name:            "none",
				toolChoice:      map[string]any{"type": "none"},
				wantChoice:      "none",
				wantParallelNil: true,
			},
			{
				name: "forced specific tool with disable_parallel_tool_use",
				toolChoice: map[string]any{
					"type":                      "tool",
					"name":                      "pong",
					"disable_parallel_tool_use": true,
				},
				wantChoice: map[string]any{
					"type":     "function",
					"function": map[string]any{"name": "pong"},
				},
				wantParallelNil: false,
				wantParallelVal: false,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				info := &relaycommon.RelayInfo{
					OriginModelName: "gpt-6.3-astra",
					ChannelMeta: &relaycommon.ChannelMeta{
						ChannelType:       constant.ChannelTypeOpenAI,
						UpstreamModelName: "gpt-6.3-astra",
					},
				}
				claudeReq := &dto.ClaudeRequest{
					Model:      "gpt-6.3-astra",
					MaxTokens:  &maxTokens,
					Tools:      []dto.Tool{{Name: "ping"}, {Name: "pong"}},
					ToolChoice: tc.toolChoice,
					Messages:   []dto.ClaudeMessage{{Role: "user", Content: "hi"}},
				}
				converted, err := adaptor.ConvertClaudeRequest(c, info, claudeReq)
				require.NoError(t, err)
				out := converted.(*dto.GeneralOpenAIRequest)
				assert.Equal(t, tc.wantChoice, out.ToolChoice)
				if tc.wantParallelNil {
					assert.Nil(t, out.ParallelTooCalls)
				} else {
					require.NotNil(t, out.ParallelTooCalls)
					assert.Equal(t, tc.wantParallelVal, *out.ParallelTooCalls)
				}
			})
		}
	})
}

func TestConvertOpenAIResponsesRequestGPT6Compatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	adaptor := &Adaptor{}
	temp := 0.7
	topP := 0.9
	topLogprobs := 2

	t.Run("gpt-6.3-astra strips temperature top_p top_logprobs and logprobs include while preserving persistent", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
		}
		req := dto.OpenAIResponsesRequest{
			Model:       "gpt-6.3-astra",
			Temperature: &temp,
			TopP:        &topP,
			TopLogProbs: &topLogprobs,
			Include:     json.RawMessage(`["message.output_text.logprobs","reasoning.encrypted_content"]`),
			Reasoning: &dto.Reasoning{
				Summary:      "auto",
				Experimental: json.RawMessage(`{"persistent":{"deadline":"24h"}}`),
			},
		}

		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)

		assert.Equal(t, "gpt-6.3-astra", out.Model)
		assert.Nil(t, out.Temperature)
		assert.Nil(t, out.TopP)
		assert.Nil(t, out.TopLogProbs)
		assert.JSONEq(t, `["reasoning.encrypted_content"]`, string(out.Include))
		require.NotNil(t, out.Reasoning)
		assert.JSONEq(t, `{"persistent":{"deadline":"24h"}}`, string(out.Reasoning.Experimental))
		assert.Equal(t, "persistent", info.ReasoningEffort)
	})

	t.Run("suffix does not overwrite explicit disabled effort or experimental persistent", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra-max"},
		}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model:     "gpt-6.3-astra-max",
			Reasoning: &dto.Reasoning{Effort: "disabled", Summary: "auto"},
		})
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "gpt-6.3-astra", out.Model)
		require.NotNil(t, out.Reasoning)
		assert.Equal(t, "disabled", out.Reasoning.Effort)
		assert.Equal(t, "auto", out.Reasoning.Summary)
		assert.Equal(t, "persistent", info.ReasoningEffort)

		info2 := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra-max"},
		}
		converted2, err := adaptor.ConvertOpenAIResponsesRequest(c, info2, dto.OpenAIResponsesRequest{
			Model: "gpt-6.3-astra-max",
			Reasoning: &dto.Reasoning{
				Summary:      "auto",
				Experimental: json.RawMessage(`{"persistent":{"deadline":"24h"}}`),
			},
		})
		require.NoError(t, err)
		out2 := converted2.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "gpt-6.3-astra", out2.Model)
		require.NotNil(t, out2.Reasoning)
		assert.Empty(t, out2.Reasoning.Effort)
		assert.JSONEq(t, `{"persistent":{"deadline":"24h"}}`, string(out2.Reasoning.Experimental))
		assert.Equal(t, "persistent", info2.ReasoningEffort)
	})

	t.Run("configuration_update updates logged effort without mutating input", func(t *testing.T) {
		rawInput := `[{"role":"user","content":"continue"},{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
		}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model:     "gpt-6.3-astra",
			Reasoning: &dto.Reasoning{Effort: "low"},
			Input:     json.RawMessage(rawInput),
		})
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "persistent", info.ReasoningEffort)
		assert.Equal(t, rawInput, string(out.Input))
	})

	t.Run("gpt-6.3-astra-none and minimal are rejected with 400 SkipRetry", func(t *testing.T) {
		for _, req := range []dto.OpenAIResponsesRequest{
			{Model: "gpt-6.3-astra-none", Temperature: &temp, TopP: &topP},
			{Model: "gpt-6.3-astra", Reasoning: &dto.Reasoning{Effort: "minimal"}},
		} {
			info := &relaycommon.RelayInfo{
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: req.Model},
			}
			_, err := adaptor.ConvertOpenAIResponsesRequest(c, info, req)
			require.Error(t, err)
			var apiErr *types.NewAPIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
			assert.True(t, types.IsSkipRetryError(apiErr))
		}
	})

	t.Run("provider-prefixed openai/gpt-6.3-astra-max strips suffix and sampling", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "openai/gpt-6.3-astra-max"},
		}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model:       "openai/gpt-6.3-astra-max",
			Temperature: &temp,
			TopP:        &topP,
		})
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "openai/gpt-6.3-astra", out.Model)
		require.NotNil(t, out.Reasoning)
		assert.Equal(t, "max", out.Reasoning.Effort)
		assert.Nil(t, out.Temperature)
		assert.Nil(t, out.TopP)
	})

	t.Run("gpt-6-sol with reasoning.effort none preserves explicit zero sampling", func(t *testing.T) {
		zero := 0.0
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6-sol"},
		}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model:       "gpt-6-sol",
			Temperature: &zero,
			TopP:        &zero,
			Reasoning:   &dto.Reasoning{Effort: "none"},
		})
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)
		require.NotNil(t, out.Temperature)
		assert.Equal(t, 0.0, *out.Temperature)
		require.NotNil(t, out.TopP)
		assert.Equal(t, 0.0, *out.TopP)
	})

	t.Run("gpt-5.1-codex-max is not stripped by max suffix rule", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-5.1-codex-max"},
		}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model: "gpt-5.1-codex-max",
		})
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "gpt-5.1-codex-max", out.Model)
		assert.Nil(t, out.Reasoning)
	})

	t.Run("underscore suffix GPT_6.3_ASTRA_MAX extracts max and GPT_6.3_ASTRA_NONE rejects with 400", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "GPT_6.3_ASTRA_MAX"},
		}
		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model: "GPT_6.3_ASTRA_MAX",
		})
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "GPT_6.3_ASTRA", out.Model)
		require.NotNil(t, out.Reasoning)
		assert.Equal(t, "max", out.Reasoning.Effort)

		infoNone := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "GPT_6.3_ASTRA_NONE"},
		}
		_, err = adaptor.ConvertOpenAIResponsesRequest(c, infoNone, dto.OpenAIResponsesRequest{
			Model: "GPT_6.3_ASTRA_NONE",
		})
		require.Error(t, err)
		var apiErr *types.NewAPIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
	})
}
