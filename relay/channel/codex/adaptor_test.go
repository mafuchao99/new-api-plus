package codex

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelListIncludesGPT56AndCompactRoutes(t *testing.T) {
	adaptor := &Adaptor{}
	models := adaptor.GetModelList()

	for _, model := range []string{"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna"} {
		assert.Contains(t, models, model)
		assert.Contains(t, models, ratio_setting.WithCompactModelSuffix(model))
	}
}

func TestConvertOpenAIResponsesRequestPreservesGPT56CodexTools(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	info := &relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{},
		},
	}
	request := dto.OpenAIResponsesRequest{
		Model:          "gpt-5.6-sol",
		Input:          []byte(`"edit the workspace"`),
		Tools:          []byte(`[{"type":"function","name":"apply_patch"}]`),
		ClientMetadata: []byte(`{"originator":"codex_app"}`),
		Reasoning: &dto.Reasoning{
			Effort:  "high",
			Mode:    []byte(`"adaptive"`),
			Context: []byte(`{"turn_id":"turn-1"}`),
		},
		Store: []byte(`true`),
	}

	converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, request)
	require.NoError(t, err)
	upstream, ok := converted.(dto.OpenAIResponsesRequest)
	require.True(t, ok)

	assert.JSONEq(t, string(request.Tools), string(upstream.Tools))
	assert.JSONEq(t, string(request.ClientMetadata), string(upstream.ClientMetadata))
	require.NotNil(t, upstream.Reasoning)
	assert.JSONEq(t, string(request.Reasoning.Mode), string(upstream.Reasoning.Mode))
	assert.JSONEq(t, string(request.Reasoning.Context), string(upstream.Reasoning.Context))
	assert.JSONEq(t, `false`, string(upstream.Store), "Codex upstream requires store=false")
}

func TestGetRequestURLUsesCodexRouteForResponsesModes(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelBaseUrl: "https://chatgpt.com"}}

	info.RelayMode = relayconstant.RelayModeResponses
	url, err := adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://chatgpt.com/backend-api/codex/responses", url)

	info.RelayMode = relayconstant.RelayModeResponsesCompact
	url, err = adaptor.GetRequestURL(info)
	require.NoError(t, err)
	assert.Equal(t, "https://chatgpt.com/backend-api/codex/responses/compact", url)
}

func TestConvertOpenAIResponsesRequestGPT63AndSamplingCleanup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	temp := 0.7
	topP := 0.9
	topLogprobs := 2
	maxOut := uint(2048)

	t.Run("preserves persistent reasoning and strips sampling and logprobs include", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			RelayMode: relayconstant.RelayModeResponses,
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelSetting: dto.ChannelSettings{},
			},
		}
		request := dto.OpenAIResponsesRequest{
			Model:           "gpt-6.3-astra",
			Input:           []byte(`[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`),
			Tools:           []byte(`[{"type":"clock"}]`),
			MaxOutputTokens: &maxOut,
			Temperature:     &temp,
			TopP:            &topP,
			TopLogProbs:     &topLogprobs,
			Include:         []byte(`["message.output_text.logprobs","reasoning.encrypted_content"]`),
			Reasoning: &dto.Reasoning{
				Effort:       "disabled",
				Summary:      "auto",
				Experimental: []byte(`{"persistent":{"deadline":"24h"}}`),
			},
		}

		converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, request)
		require.NoError(t, err)
		upstream, ok := converted.(dto.OpenAIResponsesRequest)
		require.True(t, ok)

		assert.Equal(t, "gpt-6.3-astra", upstream.Model)
		assert.Nil(t, upstream.MaxOutputTokens)
		assert.Nil(t, upstream.Temperature)
		assert.Nil(t, upstream.TopP)
		assert.Nil(t, upstream.TopLogProbs)
		assert.JSONEq(t, `["reasoning.encrypted_content"]`, string(upstream.Include))
		require.NotNil(t, upstream.Reasoning)
		assert.Equal(t, "disabled", upstream.Reasoning.Effort)
		assert.Equal(t, "persistent", info.ReasoningEffort)
		assert.JSONEq(t, `{"persistent":{"deadline":"24h"}}`, string(upstream.Reasoning.Experimental))
		assert.JSONEq(t, `[{"type":"clock"}]`, string(upstream.Tools))
		assert.JSONEq(t, `false`, string(upstream.Store))
	})

	t.Run("compact strips reasoning suffix before early return and preserves compact fields", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			RelayMode: relayconstant.RelayModeResponsesCompact,
			ChannelMeta: &relaycommon.ChannelMeta{
				UpstreamModelName: "gpt-6.3-astra-max",
				ChannelSetting:    dto.ChannelSettings{},
			},
		}
		converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model: "gpt-6.3-astra-max",
			Input: []byte(`[{"role":"user","content":"hi"}]`),
			Tools: []byte(`[{"type":"function","name":"shell"}]`),
			Text:  []byte(`{"format":{"type":"text"}}`),
		})
		require.NoError(t, err)
		upstream := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "gpt-6.3-astra", upstream.Model)
		assert.Equal(t, "gpt-6.3-astra", info.UpstreamModelName)
		require.NotNil(t, upstream.Reasoning)
		assert.Equal(t, "max", upstream.Reasoning.Effort)
		assert.Equal(t, "max", info.ReasoningEffort)
		assert.Empty(t, upstream.Store, "compact should not force store=false")
		assert.JSONEq(t, `[{"type":"function","name":"shell"}]`, string(upstream.Tools))
		assert.JSONEq(t, `{"format":{"type":"text"}}`, string(upstream.Text))
	})

	t.Run("parses gpt-6.3 max suffix without overwriting explicit disabled or breaking gpt-5.1-codex-max", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			RelayMode: relayconstant.RelayModeResponses,
			ChannelMeta: &relaycommon.ChannelMeta{
				UpstreamModelName: "gpt-6.3-astra-max",
				ChannelSetting:    dto.ChannelSettings{},
			},
		}
		converted, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
			Model:     "gpt-6.3-astra-max",
			Input:     []byte(`"hi"`),
			Reasoning: &dto.Reasoning{Effort: "disabled"},
		})
		require.NoError(t, err)
		upstream := converted.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "gpt-6.3-astra", upstream.Model)
		assert.Equal(t, "gpt-6.3-astra", info.UpstreamModelName)
		require.NotNil(t, upstream.Reasoning)
		assert.Equal(t, "disabled", upstream.Reasoning.Effort)
		assert.Equal(t, "persistent", info.ReasoningEffort)

		codexMaxInfo := &relaycommon.RelayInfo{
			RelayMode: relayconstant.RelayModeResponses,
			ChannelMeta: &relaycommon.ChannelMeta{
				UpstreamModelName: "gpt-5.1-codex-max",
				ChannelSetting:    dto.ChannelSettings{},
			},
		}
		convertedMax, err := (&Adaptor{}).ConvertOpenAIResponsesRequest(c, codexMaxInfo, dto.OpenAIResponsesRequest{
			Model: "gpt-5.1-codex-max",
			Input: []byte(`"hi"`),
		})
		require.NoError(t, err)
		upstreamMax := convertedMax.(dto.OpenAIResponsesRequest)
		assert.Equal(t, "gpt-5.1-codex-max", upstreamMax.Model)
		assert.Nil(t, upstreamMax.Reasoning)
	})
}
