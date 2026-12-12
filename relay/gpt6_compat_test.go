package relay

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel/advancedcustom"
	codexchannel "github.com/QuantumNous/new-api/relay/channel/codex"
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
			useResponses, err := shouldRouteChatToResponses(nil, info, true, "")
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
		useResponses, err := shouldRouteChatToResponses(nil, info, false, "")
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
		useNone, err := shouldRouteChatToResponses(nil, info, true, "none")
		require.Nil(t, err)
		assert.False(t, useNone)

		useHigh, err := shouldRouteChatToResponses(nil, info, true, "high")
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
		useResponses, err := shouldRouteChatToResponses(nil, info, true, "")
		assert.False(t, useResponses)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.True(t, types.IsSkipRetryError(err))
	})

	t.Run("advanced custom channel with explicit Chat->Responses route is delegated to its adaptor", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			RequestURLPath:  "/v1/chat/completions",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeAdvancedCustom,
				UpstreamModelName: "gpt-6.3-astra",
				ChannelOtherSettings: dto.ChannelOtherSettings{
					AdvancedCustom: &dto.AdvancedCustomConfig{
						Routes: []dto.AdvancedCustomRoute{
							{
								IncomingPath: "/v1/chat/completions",
								UpstreamPath: "/v1/responses",
								Converter:    dto.AdvancedCustomConverterOpenAIChatCompletionsToOpenAIResponses,
							},
						},
					},
				},
			},
		}

		// Even when global policy is enabled, do not double-convert.
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy = model_setting.ChatCompletionsToResponsesPolicy{
			Enabled:       true,
			AllChannels:   true,
			ModelPatterns: []string{`^gpt-6\.3-astra$`},
		}
		useResponses, err := shouldRouteChatToResponses(c, info, true, "")
		require.Nil(t, err)
		assert.False(t, useResponses)

		// Verify advanced custom adaptor converts and applies GPT-6 rules cleanly.
		temp := 0.7
		adv := &advancedcustom.Adaptor{}
		converted, convErr := adv.ConvertOpenAIRequest(c, info, &dto.GeneralOpenAIRequest{
			Model:       "gpt-6.3-astra",
			Temperature: &temp,
			Messages:    []dto.Message{{Role: "user", Content: "ping"}},
		})
		require.NoError(t, convErr)
		respReq, ok := converted.(dto.OpenAIResponsesRequest)
		require.True(t, ok)
		assert.Nil(t, respReq.Temperature)

		// Chat-only advanced custom route still rejects GPT-6 tool calls with 400 SkipRetry.
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy.Enabled = false
		infoChatOnly := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			RequestURLPath:  "/v1/chat/completions",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:       constant.ChannelTypeAdvancedCustom,
				UpstreamModelName: "gpt-6.3-astra",
				ChannelOtherSettings: dto.ChannelOtherSettings{
					AdvancedCustom: &dto.AdvancedCustomConfig{
						Routes: []dto.AdvancedCustomRoute{
							{
								IncomingPath: "/v1/chat/completions",
								UpstreamPath: "/v1/chat/completions",
								Converter:    dto.AdvancedCustomConverterNone,
							},
						},
					},
				},
			},
		}
		useResponses2, err2 := shouldRouteChatToResponses(c, infoChatOnly, true, "")
		assert.False(t, useResponses2)
		require.NotNil(t, err2)
		assert.Equal(t, http.StatusBadRequest, err2.StatusCode)
		assert.True(t, types.IsSkipRetryError(err2))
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
		useResponses, err := shouldRouteChatToResponses(nil, info, false, "")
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
				{"type":"message","role":"assistant","content":[{"type":"output_text","text":"calling ping"}]},
				{"type":"function_call","id":"fc_1","call_id":"call_ping_1","name":"ping","arguments":"{}"}
			],
			"usage":{
				"input_tokens":100,
				"output_tokens":5,
				"total_tokens":105,
				"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}
			}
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
			ChannelOtherSettings: dto.ChannelOtherSettings{
				AllowServiceTier:      true,
				AllowSafetyIdentifier: false,
			},
		},
	}

	temp := 0.5
	topP := 0.7
	strictTrue := true
	req := &dto.GeneralOpenAIRequest{
		Model:                "gpt-6.3-astra",
		ReasoningEffort:      "max",
		Temperature:          &temp,
		TopP:                 &topP,
		ServiceTier:          json.RawMessage(`"priority"`),
		PromptCacheKey:       "key",
		PromptCacheRetention: json.RawMessage(`"24h"`),
		SafetyIdentifier:     json.RawMessage(`"user1"`),
		Messages:             []dto.Message{{Role: "user", Content: "请调用 ping"}},
		Tools: []dto.ToolCallRequest{
			{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:       "ping",
					Strict:     &strictTrue,
					Parameters: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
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
	assert.Equal(t, "priority", gotBody["service_tier"])
	assert.Equal(t, "key", gotBody["prompt_cache_key"])
	assert.Equal(t, "24h", gotBody["prompt_cache_retention"])
	assert.NotContains(t, gotBody, "safety_identifier", "disallowed safety_identifier must still be stripped")

	reasoningObj, ok := gotBody["reasoning"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "max", reasoningObj["effort"])

	assert.Equal(t, 4, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 40, usage.PromptTokensDetails.CacheWriteTokens)

	var chatResp dto.OpenAITextResponse
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &chatResp))
	require.Len(t, chatResp.Choices, 1)
	assert.Equal(t, "tool_calls", chatResp.Choices[0].FinishReason)
	assert.Equal(t, "calling ping", chatResp.Choices[0].Message.StringContent())
	toolCalls := chatResp.Choices[0].Message.ParseToolCalls()
	require.Len(t, toolCalls, 1)
	assert.Equal(t, "call_ping_1", toolCalls[0].ID)
	assert.Equal(t, "ping", toolCalls[0].Function.Name)
	assert.Equal(t, "{}", toolCalls[0].Function.Arguments)

	// Verify Claude non-stream response preserves both text and tool_use blocks.
	recClaude := httptest.NewRecorder()
	cClaude, _ := gin.CreateTestContext(recClaude)
	cClaude.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	claudeInfo := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeChatCompletions,
		RelayFormat:     types.RelayFormatClaude,
		OriginModelName: "gpt-6.3-astra",
		RequestURLPath:  "/v1/messages",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenAI,
			ApiType:           constant.APITypeOpenAI,
			ChannelBaseUrl:    server.URL,
			ApiKey:            "sk-test",
			UpstreamModelName: "gpt-6.3-astra",
		},
	}
	_, claudeErr := chatCompletionsViaResponses(cClaude, claudeInfo, &openaichannel.Adaptor{}, req)
	require.Nil(t, claudeErr)
	var claudeResp dto.ClaudeResponse
	require.NoError(t, common.Unmarshal(recClaude.Body.Bytes(), &claudeResp))
	assert.Equal(t, "tool_use", claudeResp.StopReason)
	require.Len(t, claudeResp.Content, 2)
	assert.Equal(t, "text", claudeResp.Content[0].Type)
	assert.Equal(t, "calling ping", claudeResp.Content[0].GetText())
	assert.Equal(t, "tool_use", claudeResp.Content[1].Type)
	assert.Equal(t, "call_ping_1", claudeResp.Content[1].Id)
	assert.Equal(t, "ping", claudeResp.Content[1].Name)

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

func TestChatCompletionsViaResponsesStreamMixedTextToolsAndCacheWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	origTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() {
		constant.StreamingTimeout = origTimeout
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		sse := strings.Join([]string{
			`data: {"type":"response.created","response":{"id":"resp_s1","model":"gpt-6.3-astra","created_at":1796947200}}`,
			``,
			`data: {"type":"response.output_text.delta","delta":"calling ping"}`,
			``,
			`data: {"type":"response.output_item.added","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":""}}`,
			``,
			`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"a\":"}`,
			``,
			`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"1}"}`,
			``,
			`data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":"{\"a\":1}"}}`,
			``,
			`data: {"type":"response.completed","response":{"id":"resp_s1","model":"gpt-6.3-astra","created_at":1796947200,"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}`,
			``,
			`data: [DONE]`,
			``,
		}, "\n")
		_, _ = w.Write([]byte(sse))
	}))
	defer server.Close()

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	streamTrue := true
	info := &relaycommon.RelayInfo{
		RelayMode:          relayconstant.RelayModeChatCompletions,
		RelayFormat:        types.RelayFormatOpenAI,
		IsStream:           true,
		ShouldIncludeUsage: true,
		OriginModelName:    "gpt-6.3-astra",
		RequestURLPath:     "/v1/chat/completions",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenAI,
			ApiType:           constant.APITypeOpenAI,
			ChannelBaseUrl:    server.URL,
			ApiKey:            "sk-test",
			UpstreamModelName: "gpt-6.3-astra",
		},
	}

	usage, apiErr := chatCompletionsViaResponses(c, info, &openaichannel.Adaptor{}, &dto.GeneralOpenAIRequest{
		Model:    "gpt-6.3-astra",
		Stream:   &streamTrue,
		Messages: []dto.Message{{Role: "user", Content: "ping"}},
	})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 4, usage.PromptTokensDetails.CachedTokens)
	assert.Equal(t, 40, usage.PromptTokensDetails.CacheWriteTokens)

	var textBuf strings.Builder
	var argsBuf strings.Builder
	var gotCallID, gotName, gotFinishReason string
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimPrefix(line, "data: ")
		if payload == "[DONE]" {
			continue
		}
		var chunk dto.ChatCompletionsStreamResponse
		if err := common.UnmarshalJsonStr(payload, &chunk); err != nil {
			continue
		}
		for _, ch := range chunk.Choices {
			if ch.Delta.Content != nil {
				textBuf.WriteString(*ch.Delta.Content)
			}
			for _, tc := range ch.Delta.ToolCalls {
				if tc.ID != "" {
					gotCallID = tc.ID
				}
				if tc.Function.Name != "" {
					gotName = tc.Function.Name
				}
				argsBuf.WriteString(tc.Function.Arguments)
			}
			if ch.FinishReason != nil && *ch.FinishReason != "" {
				gotFinishReason = *ch.FinishReason
			}
		}
	}

	assert.Equal(t, "calling ping", textBuf.String())
	assert.Equal(t, "call_1", gotCallID)
	assert.Equal(t, "ping", gotName)
	assert.Equal(t, `{"a":1}`, argsBuf.String())
	assert.Equal(t, "tool_calls", gotFinishReason)
}

func TestFinalizeGPT6AfterParamOverride(t *testing.T) {
	t.Run("Responses override introducing invalid effort fails with 400 SkipRetry", func(t *testing.T) {
		info := &relaycommon.RelayInfo{ReasoningEffort: "high"}
		_, err := finalizeGPT6ResponsesJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"none"},"temperature":0.8}`),
			info,
		)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.True(t, types.IsSkipRetryError(err))
	})

	t.Run("Responses override changing high to max syncs log and strips temperature", func(t *testing.T) {
		info := &relaycommon.RelayInfo{ReasoningEffort: "high"}
		out, err := finalizeGPT6ResponsesJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"max"},"temperature":0.8,"include":["message.output_text.logprobs","reasoning.encrypted_content"]}`),
			info,
		)
		require.Nil(t, err)
		assert.Equal(t, "max", info.ReasoningEffort)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(out, &decoded))
		assert.NotContains(t, decoded, "temperature")
		assert.Equal(t, []any{"reasoning.encrypted_content"}, decoded["include"])
	})

	t.Run("Chat override introducing invalid effort fails and valid override syncs log", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			ReasoningEffort: "high",
			ChannelMeta:     &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI},
		}
		_, err := finalizeGPT6ChatJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","reasoning_effort":"none","temperature":0.8}`),
			info,
		)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.True(t, types.IsSkipRetryError(err))

		out, err := finalizeGPT6ChatJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","reasoning_effort":"max","temperature":0.8}`),
			info,
		)
		require.Nil(t, err)
		assert.Equal(t, "max", info.ReasoningEffort)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(out, &decoded))
		assert.NotContains(t, decoded, "temperature")
	})
}

func TestChatToCodexResponsesInjectsSystemPromptOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()

	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, common.Unmarshal(raw, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"resp_codex_1",
			"object":"response",
			"created_at":1796947200,
			"status":"completed",
			"model":"gpt-6.3-astra",
			"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],
			"usage":{"input_tokens":10,"output_tokens":2,"total_tokens":12}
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
			ChannelType:       constant.ChannelTypeCodex,
			ApiType:           constant.APITypeCodex,
			ChannelBaseUrl:    server.URL,
			ApiKey:            `{"access_token":"tok","account_id":"acc"}`,
			UpstreamModelName: "gpt-6.3-astra",
			ChannelSetting: dto.ChannelSettings{
				SystemPrompt:         "channel-prompt",
				SystemPromptOverride: true,
			},
		},
	}

	// Simulate compatible_handler behavior: Codex does NOT call applySystemPromptIfNeeded beforehand.
	reqNoSys := &dto.GeneralOpenAIRequest{
		Model:    "gpt-6.3-astra",
		Messages: []dto.Message{{Role: "user", Content: "hi"}},
	}
	_, apiErr := chatCompletionsViaResponses(c, info, &codexchannel.Adaptor{}, reqNoSys)
	require.Nil(t, apiErr)
	assert.Equal(t, "channel-prompt", gotBody["instructions"])

	// With an existing user system message and override enabled, prepend once.
	rec2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(rec2)
	c2.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	reqWithSys := &dto.GeneralOpenAIRequest{
		Model: "gpt-6.3-astra",
		Messages: []dto.Message{
			{Role: "system", Content: "user-sys"},
			{Role: "user", Content: "hi"},
		},
	}
	_, apiErr2 := chatCompletionsViaResponses(c2, info, &codexchannel.Adaptor{}, reqWithSys)
	require.Nil(t, apiErr2)
	assert.Equal(t, "channel-prompt\nuser-sys", gotBody["instructions"])
}
