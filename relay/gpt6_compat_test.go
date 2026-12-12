package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	openaichannel "github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldRouteChatToResponsesGPT6ToolPolicy(t *testing.T) {
	origPolicy := model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy
	t.Cleanup(func() {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy = origPolicy
	})
	model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy = model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:     false,
		AllChannels: true,
	}

	t.Run("routes gpt-6.3-astra with tools on OpenAI Azure Codex even when global policy is off", func(t *testing.T) {
		for _, chType := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeAzure, constant.ChannelTypeCodex} {
			info := &relaycommon.RelayInfo{
				OriginModelName: "public-alias",
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelType:       chType,
					UpstreamModelName: "gpt-6.3-astra",
				},
			}
			useResponses, err := shouldRouteChatToResponses(info, true, "")
			require.Nil(t, err)
			assert.True(t, useResponses, "channel type %d should auto-route to Responses", chType)
		}
	})

	t.Run("does not force Responses for gpt-6.3-astra without tools", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6.3-astra",
			},
		}
		useResponses, err := shouldRouteChatToResponses(info, false, "")
		require.Nil(t, err)
		assert.False(t, useResponses)
	})

	t.Run("gpt-6-sol only requires Responses for tools when effort is not none", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6-sol",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6-sol",
			},
		}
		useNone, err := shouldRouteChatToResponses(info, true, "none")
		require.Nil(t, err)
		assert.False(t, useNone)

		useHigh, err := shouldRouteChatToResponses(info, true, "high")
		require.Nil(t, err)
		assert.True(t, useHigh)
	})

	t.Run("returns 400 SkipRetry when Chat-only channel cannot serve Responses tool calls", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeCustom,
				UpstreamModelName: "gpt-6.3-astra",
			},
		}
		useResponses, err := shouldRouteChatToResponses(info, true, "")
		assert.False(t, useResponses)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.True(t, types.IsSkipRetryError(err))
	})

	t.Run("global policy regex also matches mapped upstream model", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy = model_setting.ChatCompletionsToResponsesPolicy{
			Enabled:       true,
			AllChannels:   true,
			ModelPatterns: []string{`^gpt-6\.3-astra$`},
		}
		info := &relaycommon.RelayInfo{
			OriginModelName: "public",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeOpenAI,
				UpstreamModelName: "gpt-6.3-astra",
			},
		}
		useResponses, err := shouldRouteChatToResponses(info, false, "")
		require.Nil(t, err)
		assert.True(t, useResponses)
	})
}

func TestChatCompletionsViaResponsesMockUpstreamGPT63Tools(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()

	var gotPath string
	var gotBody map[string]any
	upstreamCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		gotPath = r.URL.Path
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, common.Unmarshal(raw, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"resp_123",
			"object":"response",
			"created_at":1796947200,
			"status":"completed",
			"model":"gpt-6.3-astra",
			"output":[
				{
					"type":"function_call",
					"id":"fc_1",
					"call_id":"call_ping_1",
					"name":"ping",
					"arguments":"{}"
				}
			],
			"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}
		}`))
	}))
	defer server.Close()

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	info := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeChatCompletions,
		RelayFormat:     types.RelayFormatOpenAI,
		OriginModelName: "gpt-6.3-astra",
		RequestURLPath:  "/v1/chat/completions",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenAI,
			ApiType:           constant.APITypeOpenAI,
			ChannelBaseUrl:    server.URL,
			ApiKey:            "sk-test",
			UpstreamModelName: "gpt-6.3-astra",
		},
	}

	temp := 0.5
	topP := 0.7
	req := &dto.GeneralOpenAIRequest{
		Model:           "gpt-6.3-astra",
		ReasoningEffort: "max",
		Temperature:     &temp,
		TopP:            &topP,
		Messages:        []dto.Message{{Role: "user", Content: "请调用 ping"}},
		Tools: []dto.ToolCallRequest{
			{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:       "ping",
					Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
				},
			},
		},
	}

	usage, apiErr := chatCompletionsViaResponses(c, info, &openaichannel.Adaptor{}, req)
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 1, upstreamCalls)
	assert.Equal(t, "/v1/responses", gotPath)
	assert.Equal(t, "gpt-6.3-astra", gotBody["model"])
	assert.NotContains(t, gotBody, "temperature")
	assert.NotContains(t, gotBody, "top_p")
	reasoningObj, ok := gotBody["reasoning"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "max", reasoningObj["effort"])

	var chatResp dto.OpenAITextResponse
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &chatResp))
	require.Len(t, chatResp.Choices, 1)
	toolCalls := chatResp.Choices[0].Message.ParseToolCalls()
	require.Len(t, toolCalls, 1)
	assert.Equal(t, "call_ping_1", toolCalls[0].ID)
	assert.Equal(t, "ping", toolCalls[0].Function.Name)
	assert.Equal(t, "{}", toolCalls[0].Function.Arguments)

	// Verify invalid effort fails with 400 SkipRetry and zero upstream calls.
	upstreamCalls = 0
	rec2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(rec2)
	c2.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	reqInvalid := &dto.GeneralOpenAIRequest{
		Model:           "gpt-6.3-astra",
		ReasoningEffort: "minimal",
		Messages:        []dto.Message{{Role: "user", Content: "hi"}},
	}
	_, apiErr2 := chatCompletionsViaResponses(c2, info, &openaichannel.Adaptor{}, reqInvalid)
	require.NotNil(t, apiErr2)
	assert.Equal(t, http.StatusBadRequest, apiErr2.StatusCode)
	assert.True(t, types.IsSkipRetryError(apiErr2))
	assert.Equal(t, 0, upstreamCalls)
}
