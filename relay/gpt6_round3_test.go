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

func TestMessagesStreamViaResponsesEmitsClosingEventsAndCacheWriteUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	origTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = origTimeout })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		sse := strings.Join([]string{
			`data: {"type":"response.output_text.delta","delta":"calling ping"}`,
			``,
			`data: {"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":"{}"}}`,
			``,
			`data: {"type":"response.completed","response":{"id":"resp_s1","model":"gpt-6.3-astra","status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}`,
			``,
			`data: [DONE]`,
			``,
		}, "\n")
		_, _ = w.Write([]byte(sse))
	}))
	defer server.Close()

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	streamTrue := true
	info := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeChatCompletions,
		RelayFormat:     types.RelayFormatClaude,
		IsStream:        true,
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

	usage, apiErr := chatCompletionsViaResponses(c, info, &openaichannel.Adaptor{}, &dto.GeneralOpenAIRequest{
		Model:    "gpt-6.3-astra",
		Stream:   &streamTrue,
		Messages: []dto.Message{{Role: "user", Content: "hi"}},
	})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	assert.Equal(t, 40, usage.PromptTokensDetails.CacheWriteTokens)

	var eventTypes []string
	var stoppedIndices []int
	var deltaStopReason string
	var deltaCacheCreate, deltaCacheRead int
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var evt dto.ClaudeResponse
		if err := common.UnmarshalJsonStr(strings.TrimPrefix(line, "data: "), &evt); err != nil {
			continue
		}
		eventTypes = append(eventTypes, evt.Type)
		if evt.Type == "content_block_stop" && evt.Index != nil {
			stoppedIndices = append(stoppedIndices, *evt.Index)
		}
		if evt.Type == "message_delta" {
			if evt.Delta != nil && evt.Delta.StopReason != nil {
				deltaStopReason = *evt.Delta.StopReason
			}
			if evt.Usage != nil {
				deltaCacheCreate = evt.Usage.CacheCreationInputTokens
				deltaCacheRead = evt.Usage.CacheReadInputTokens
			}
		}
	}

	assert.Equal(t, []int{0, 1}, stoppedIndices, "both text block 0 and tool_use block 1 must be closed")
	assert.Equal(t, "tool_use", deltaStopReason)
	assert.Equal(t, 40, deltaCacheCreate)
	assert.Equal(t, 4, deltaCacheRead)
	assert.Equal(t, "message_stop", eventTypes[len(eventTypes)-1])
	assert.Equal(t, 1, countStrings(eventTypes, "message_delta"))
	assert.Equal(t, 1, countStrings(eventTypes, "message_stop"))
}

func TestResponsesTerminalEventsUsageAndFinishReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = origTimeout })

	tests := []struct {
		name           string
		sseBody        string
		wantFinish     string
		wantInput      int
		wantOutput     int
		wantTotal      int
		wantCacheRead  int
		wantCacheWrite int
	}{
		{
			name: "response.incomplete max_output_tokens",
			sseBody: strings.Join([]string{
				`data: {"type":"response.output_text.delta","delta":"calling ping"}`,
				``,
				`data: {"type":"response.incomplete","response":{"id":"resp_s1","model":"gpt-6.3-astra","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}`,
				``,
				`data: [DONE]`,
				``,
			}, "\n"),
			wantFinish:     "length",
			wantInput:      100,
			wantOutput:     5,
			wantTotal:      105,
			wantCacheRead:  4,
			wantCacheWrite: 40,
		},
		{
			name: "response.done alias with duplicate terminal event ignored",
			sseBody: strings.Join([]string{
				`data: {"type":"response.output_text.delta","delta":"calling ping"}`,
				``,
				`data: {"type":"response.done","response":{"id":"resp_s1","model":"gpt-6.3-astra","status":"completed","usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}}}}`,
				``,
				`data: {"type":"response.completed","response":{"id":"resp_s1","model":"gpt-6.3-astra","status":"completed","usage":{"input_tokens":999,"output_tokens":99,"total_tokens":1098}}}`,
				``,
				`data: [DONE]`,
				``,
			}, "\n"),
			wantFinish:     "stop",
			wantInput:      100,
			wantOutput:     5,
			wantTotal:      105,
			wantCacheRead:  4,
			wantCacheWrite: 40,
		},
	}

	for _, tc := range tests {
		t.Run("chat_via_responses/"+tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

			info := &relaycommon.RelayInfo{
				RelayFormat:        types.RelayFormatOpenAI,
				IsStream:           true,
				ShouldIncludeUsage: true,
				OriginModelName:    "gpt-6.3-astra",
				ChannelMeta:        &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
			}
			info.SetEstimatePromptTokens(24)

			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(tc.sseBody)),
			}

			usage, apiErr := openaichannel.OaiResponsesToChatStreamHandler(c, info, resp)
			require.Nil(t, apiErr)
			require.NotNil(t, usage)
			assert.Equal(t, tc.wantInput, usage.PromptTokens)
			assert.Equal(t, tc.wantOutput, usage.CompletionTokens)
			assert.Equal(t, tc.wantTotal, usage.TotalTokens)
			assert.Equal(t, tc.wantCacheRead, usage.PromptTokensDetails.CachedTokens)
			assert.Equal(t, tc.wantCacheWrite, usage.PromptTokensDetails.CacheWriteTokens)

			finishCount := 0
			gotFinish := ""
			for _, line := range strings.Split(rec.Body.String(), "\n") {
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				payload := strings.TrimPrefix(line, "data: ")
				if payload == "[DONE]" {
					continue
				}
				var chunk dto.ChatCompletionsStreamResponse
				if err := common.UnmarshalJsonStr(payload, &chunk); err == nil {
					for _, ch := range chunk.Choices {
						if ch.FinishReason != nil && *ch.FinishReason != "" {
							finishCount++
							gotFinish = *ch.FinishReason
						}
					}
				}
			}
			assert.Equal(t, 1, finishCount)
			assert.Equal(t, tc.wantFinish, gotFinish)
		})

		t.Run("native_responses/"+tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

			info := &relaycommon.RelayInfo{
				RelayFormat:     types.RelayFormatOpenAIResponses,
				IsStream:        true,
				OriginModelName: "gpt-6.3-astra",
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
			}
			info.SetEstimatePromptTokens(24)

			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(tc.sseBody)),
			}

			usage, apiErr := openaichannel.OaiResponsesStreamHandler(c, info, resp)
			require.Nil(t, apiErr)
			require.NotNil(t, usage)
			assert.Equal(t, tc.wantInput, usage.PromptTokens)
			assert.Equal(t, tc.wantOutput, usage.CompletionTokens)
			assert.Equal(t, tc.wantTotal, usage.TotalTokens)
			assert.Equal(t, tc.wantCacheRead, usage.PromptTokensDetails.CachedTokens)
			assert.Equal(t, tc.wantCacheWrite, usage.PromptTokensDetails.CacheWriteTokens)
		})
	}
}

func TestEndToEndHandlersOverridesRoutingAdvancedCustomAndSystemPrompt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()

	origPolicy := model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy
	t.Cleanup(func() {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy = origPolicy
	})

	newCaptureServer := func(t *testing.T) (*httptest.Server, *int, *string, *map[string]any) {
		calls := 0
		gotPath := ""
		var gotBody map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			gotPath = r.URL.Path
			raw, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.NoError(t, common.Unmarshal(raw, &gotBody))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"type":"capture","message":"captured"}}`))
		}))
		t.Cleanup(srv.Close)
		return srv, &calls, &gotPath, &gotBody
	}

	setChannelCtx := func(
		c *gin.Context,
		chType int,
		baseURL string,
		modelName string,
		override map[string]any,
		setting dto.ChannelSettings,
		other dto.ChannelOtherSettings,
	) {
		common.SetContextKey(c, constant.ContextKeyChannelType, chType)
		common.SetContextKey(c, constant.ContextKeyChannelId, 1)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, baseURL)
		common.SetContextKey(c, constant.ContextKeyChannelKey, "sk-test")
		common.SetContextKey(c, constant.ContextKeyOriginalModel, modelName)
		if override != nil {
			common.SetContextKey(c, constant.ContextKeyChannelParamOverride, override)
		}
		common.SetContextKey(c, constant.ContextKeyChannelSetting, setting)
		common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, other)
	}

	t.Run("21 & 27: advanced custom Chat->Responses override none rejected with 0 upstream calls", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy.Enabled = false
		srv, calls, _, _ := newCaptureServer(t)

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		setChannelCtx(
			c,
			constant.ChannelTypeAdvancedCustom,
			srv.URL,
			"gpt-6.3-astra",
			map[string]any{"reasoning": map[string]any{"effort": "none"}},
			dto.ChannelSettings{},
			dto.ChannelOtherSettings{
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
		)
		info := &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeChatCompletions,
			RelayFormat:     types.RelayFormatOpenAI,
			OriginModelName: "gpt-6.3-astra",
			RequestURLPath:  "/v1/chat/completions",
			Request: &dto.GeneralOpenAIRequest{
				Model:           "gpt-6.3-astra",
				ReasoningEffort: "high",
				Messages:        []dto.Message{{Role: "user", Content: "hi"}},
				Tools: []dto.ToolCallRequest{
					{Type: "function", Function: dto.FunctionRequest{Name: "ping", Parameters: map[string]any{"type": "object"}}},
				},
			},
		}

		apiErr := TextHelper(c, info)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.Equal(t, 0, *calls)
	})

	t.Run("21: Messages -> OpenAI Chat override none rejected and max cleans temperature & syncs log", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy.Enabled = false
		srv, calls, gotPath, gotBody := newCaptureServer(t)
		maxTokens := uint(200)

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		setChannelCtx(
			c,
			constant.ChannelTypeOpenAI,
			srv.URL,
			"gpt-6.3-astra",
			map[string]any{"reasoning_effort": "none", "temperature": 0.8},
			dto.ChannelSettings{},
			dto.ChannelOtherSettings{},
		)
		info := &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeChatCompletions,
			RelayFormat:     types.RelayFormatClaude,
			OriginModelName: "gpt-6.3-astra",
			RequestURLPath:  "/v1/messages",
			Request: &dto.ClaudeRequest{
				Model:        "gpt-6.3-astra",
				MaxTokens:    &maxTokens,
				OutputConfig: json.RawMessage(`{"effort":"high"}`),
				Messages:     []dto.ClaudeMessage{{Role: "user", Content: "hi"}},
			},
		}

		apiErr := ClaudeHelper(c, info)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.Equal(t, 0, *calls)

		// Valid override to max cleans temperature and updates info.ReasoningEffort.
		c2, _ := gin.CreateTestContext(httptest.NewRecorder())
		c2.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		setChannelCtx(
			c2,
			constant.ChannelTypeOpenAI,
			srv.URL,
			"gpt-6.3-astra",
			map[string]any{"reasoning_effort": "max", "temperature": 0.8},
			dto.ChannelSettings{},
			dto.ChannelOtherSettings{},
		)
		_ = ClaudeHelper(c2, info)
		assert.Equal(t, 1, *calls)
		assert.Equal(t, "/v1/chat/completions", *gotPath)
		assert.Equal(t, "max", (*gotBody)["reasoning_effort"])
		assert.NotContains(t, *gotBody, "temperature")
		assert.Equal(t, "max", info.ReasoningEffort)
	})

	t.Run("22: ParamOverride changing gpt-6-sol from none to high re-routes tool call to /v1/responses", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy.Enabled = false
		srv, calls, gotPath, gotBody := newCaptureServer(t)

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		setChannelCtx(
			c,
			constant.ChannelTypeOpenAI,
			srv.URL,
			"gpt-6-sol",
			map[string]any{"reasoning_effort": "high"},
			dto.ChannelSettings{},
			dto.ChannelOtherSettings{},
		)
		info := &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeChatCompletions,
			RelayFormat:     types.RelayFormatOpenAI,
			OriginModelName: "gpt-6-sol",
			RequestURLPath:  "/v1/chat/completions",
			Request: &dto.GeneralOpenAIRequest{
				Model:           "gpt-6-sol",
				ReasoningEffort: "none",
				Messages:        []dto.Message{{Role: "user", Content: "hi"}},
				Tools: []dto.ToolCallRequest{
					{Type: "function", Function: dto.FunctionRequest{Name: "ping", Parameters: map[string]any{"type": "object"}}},
				},
			},
		}

		_ = TextHelper(c, info)
		assert.Equal(t, 1, *calls)
		assert.Equal(t, "/v1/responses", *gotPath)
		assert.Contains(t, *gotBody, "input")
		assert.Contains(t, *gotBody, "tools")
		reasoningObj, ok := (*gotBody)["reasoning"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "high", reasoningObj["effort"])
	})

	t.Run("23: global policy enabled + Chat-only advanced custom route rejects locally with 0 upstream calls", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy = model_setting.ChatCompletionsToResponsesPolicy{
			Enabled:       true,
			AllChannels:   true,
			ModelPatterns: []string{".*"},
		}
		srv, calls, _, _ := newCaptureServer(t)

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		setChannelCtx(
			c,
			constant.ChannelTypeAdvancedCustom,
			srv.URL,
			"gpt-6.3-astra",
			nil,
			dto.ChannelSettings{},
			dto.ChannelOtherSettings{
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
		)
		info := &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeChatCompletions,
			RelayFormat:     types.RelayFormatOpenAI,
			OriginModelName: "gpt-6.3-astra",
			RequestURLPath:  "/v1/chat/completions",
			Request: &dto.GeneralOpenAIRequest{
				Model:           "gpt-6.3-astra",
				ReasoningEffort: "high",
				Messages:        []dto.Message{{Role: "user", Content: "hi"}},
				Tools: []dto.ToolCallRequest{
					{Type: "function", Function: dto.FunctionRequest{Name: "ping", Parameters: map[string]any{"type": "object"}}},
				},
			},
		}

		apiErr := TextHelper(c, info)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.Equal(t, 0, *calls)
	})

	t.Run("25: advanced custom Chat->Responses injects SystemPrompt and respects SystemPromptOverride", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy.Enabled = false
		srv, calls, gotPath, gotBody := newCaptureServer(t)

		runCase := func(override bool, msgs []dto.Message) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			setChannelCtx(
				c,
				constant.ChannelTypeAdvancedCustom,
				srv.URL,
				"gpt-6.3-astra",
				nil,
				dto.ChannelSettings{
					SystemPrompt:         "channel-prompt",
					SystemPromptOverride: override,
				},
				dto.ChannelOtherSettings{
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
			)
			info := &relaycommon.RelayInfo{
				RelayMode:       relayconstant.RelayModeChatCompletions,
				RelayFormat:     types.RelayFormatOpenAI,
				OriginModelName: "gpt-6.3-astra",
				RequestURLPath:  "/v1/chat/completions",
				Request: &dto.GeneralOpenAIRequest{
					Model:    "gpt-6.3-astra",
					Messages: msgs,
					Tools: []dto.ToolCallRequest{
						{Type: "function", Function: dto.FunctionRequest{Name: "ping", Parameters: map[string]any{"type": "object"}}},
					},
				},
			}
			_ = TextHelper(c, info)
		}

		// Case 1: no user system prompt -> injected once
		runCase(false, []dto.Message{{Role: "user", Content: "hi"}})
		assert.Equal(t, 1, *calls)
		assert.Equal(t, "/v1/responses", *gotPath)
		assert.Equal(t, "channel-prompt", (*gotBody)["instructions"])

		// Case 2: existing system message + override=false -> preserves user system prompt
		runCase(false, []dto.Message{
			{Role: "system", Content: "user-sys"},
			{Role: "user", Content: "hi"},
		})
		assert.Equal(t, "user-sys", (*gotBody)["instructions"])

		// Case 3: existing system message + override=true -> prepends channel prompt once
		runCase(true, []dto.Message{
			{Role: "system", Content: "user-sys"},
			{Role: "user", Content: "hi"},
		})
		assert.Equal(t, "channel-prompt\nuser-sys", (*gotBody)["instructions"])
	})

	t.Run("27: Responses override type-mismatch still rejects invalid effort, strips logprobs, and clears stale effort log", func(t *testing.T) {
		// 1. String temperature + invalid effort "none" must NOT bypass validation!
		info1 := &relaycommon.RelayInfo{ReasoningEffort: "high"}
		_, err1 := finalizeGPT6ResponsesJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"none"},"temperature":"0.8"}`),
			info1,
		)
		require.NotNil(t, err1)
		assert.Equal(t, http.StatusBadRequest, err1.StatusCode)
		assert.True(t, types.IsSkipRetryError(err1))

		// 2. Override adding logprobs:true on gpt-6.3-astra must be stripped.
		info2 := &relaycommon.RelayInfo{ReasoningEffort: "high"}
		out2, err2 := finalizeGPT6ResponsesJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","input":"hi","reasoning":{"effort":"high"},"logprobs":true}`),
			info2,
		)
		require.Nil(t, err2)
		var decoded2 map[string]any
		require.NoError(t, common.Unmarshal(out2, &decoded2))
		assert.NotContains(t, decoded2, "logprobs")

		// 3. Override clearing reasoning:{} with no configuration_update clears stale log value.
		info3 := &relaycommon.RelayInfo{ReasoningEffort: "high"}
		_, err3 := finalizeGPT6ResponsesJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","input":"hi","reasoning":{}}`),
			info3,
		)
		require.Nil(t, err3)
		assert.Empty(t, info3.ReasoningEffort)

		// 4. Override clearing reasoning:{} WITH active configuration_update preserves configuration_update effort.
		info4 := &relaycommon.RelayInfo{ReasoningEffort: "high"}
		_, err4 := finalizeGPT6ResponsesJSONAfterOverride(
			[]byte(`{"model":"gpt-6.3-astra","input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}],"reasoning":{}}`),
			info4,
		)
		require.Nil(t, err4)
		assert.Equal(t, "persistent", info4.ReasoningEffort)
	})

	t.Run("28: advanced custom legacy functions returns 400 SkipRetry with 0 upstream calls", func(t *testing.T) {
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy.Enabled = false
		srv, calls, _, _ := newCaptureServer(t)

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		setChannelCtx(
			c,
			constant.ChannelTypeAdvancedCustom,
			srv.URL,
			"gpt-6.3-astra",
			nil,
			dto.ChannelSettings{},
			dto.ChannelOtherSettings{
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
		)
		info := &relaycommon.RelayInfo{
			RelayMode:       relayconstant.RelayModeChatCompletions,
			RelayFormat:     types.RelayFormatOpenAI,
			OriginModelName: "gpt-6.3-astra",
			RequestURLPath:  "/v1/chat/completions",
			Request: &dto.GeneralOpenAIRequest{
				Model:     "gpt-6.3-astra",
				Messages:  []dto.Message{{Role: "user", Content: "hi"}},
				Functions: json.RawMessage(`[{"name":"ping","parameters":{"type":"object"}}]`),
			},
		}

		apiErr := TextHelper(c, info)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.Equal(t, 0, *calls)
	})
}

func countStrings(items []string, target string) int {
	n := 0
	for _, s := range items {
		if s == target {
			n++
		}
	}
	return n
}
