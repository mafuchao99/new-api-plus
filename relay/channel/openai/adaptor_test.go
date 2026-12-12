package openai

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertOpenAIRequestGPT6Compatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	adaptor := &Adaptor{}

	t.Run("gpt-6.3-astra-max strips sampling converts max_tokens and system role", func(t *testing.T) {
		temp := 0.7
		topP := 0.9
		logprobs := true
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
		assert.Equal(t, "developer", out.Messages[0].Role)
	})

	t.Run("gpt-6 with explicit reasoning_effort none preserves sampling params", func(t *testing.T) {
		temp := 0.5
		topP := 0.8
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
			Messages: []dto.Message{
				{Role: "user", Content: "hello"},
			},
		}

		converted, err := adaptor.ConvertOpenAIRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(*dto.GeneralOpenAIRequest)

		assert.Equal(t, "gpt-6-sol", out.Model)
		assert.Equal(t, "none", out.ReasoningEffort)
		require.NotNil(t, out.Temperature)
		assert.Equal(t, 0.5, *out.Temperature)
		require.NotNil(t, out.TopP)
		assert.Equal(t, 0.8, *out.TopP)
	})
}

func TestConvertOpenAIResponsesRequestGPT6Compatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	adaptor := &Adaptor{}
	temp := 0.7
	topP := 0.9

	t.Run("gpt-6.3-astra preserves persistent experimental and strips sampling", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
		}
		req := dto.OpenAIResponsesRequest{
			Model:       "gpt-6.3-astra",
			Temperature: &temp,
			TopP:        &topP,
			Reasoning: &dto.Reasoning{
				Summary:      "auto",
				Experimental: []byte(`{"persistent":{"deadline":"24h"}}`),
			},
		}

		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)

		assert.Equal(t, "gpt-6.3-astra", out.Model)
		assert.Nil(t, out.Temperature)
		assert.Nil(t, out.TopP)
		require.NotNil(t, out.Reasoning)
		assert.JSONEq(t, `{"persistent":{"deadline":"24h"}}`, string(out.Reasoning.Experimental))
	})

	t.Run("gpt-6.3-astra-max strips suffix and sampling", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra-max"},
		}
		req := dto.OpenAIResponsesRequest{
			Model:       "gpt-6.3-astra-max",
			Temperature: &temp,
			TopP:        &topP,
		}

		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)

		assert.Equal(t, "gpt-6.3-astra", out.Model)
		assert.Equal(t, "gpt-6.3-astra", info.UpstreamModelName)
		require.NotNil(t, out.Reasoning)
		assert.Equal(t, "max", out.Reasoning.Effort)
		assert.Equal(t, "max", info.ReasoningEffort)
		assert.Nil(t, out.Temperature)
		assert.Nil(t, out.TopP)
	})

	t.Run("gpt-6-sol with reasoning.effort none preserves sampling", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6-sol"},
		}
		req := dto.OpenAIResponsesRequest{
			Model:       "gpt-6-sol",
			Temperature: &temp,
			TopP:        &topP,
			Reasoning:   &dto.Reasoning{Effort: "none"},
		}

		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)

		require.NotNil(t, out.Temperature)
		assert.Equal(t, 0.7, *out.Temperature)
		require.NotNil(t, out.TopP)
		assert.Equal(t, 0.9, *out.TopP)
	})

	t.Run("gpt-5.1-codex-max is not stripped by max suffix rule", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-5.1-codex-max"},
		}
		req := dto.OpenAIResponsesRequest{Model: "gpt-5.1-codex-max"}

		converted, err := adaptor.ConvertOpenAIResponsesRequest(c, info, req)
		require.NoError(t, err)
		out := converted.(dto.OpenAIResponsesRequest)

		assert.Equal(t, "gpt-5.1-codex-max", out.Model)
		assert.Nil(t, out.Reasoning)
	})
}
