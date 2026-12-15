package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const reportedUsage = `{"input_tokens":100,"output_tokens":5,"total_tokens":105,"cache_creation_input_tokens":40,"input_tokens_details":{"cached_tokens":4},"output_tokens_details":{"reasoning_tokens":3}}`
const completedWithUsage = `{"type":"response.completed","response":{"usage":` + reportedUsage + `}}`

func relayResponsesEvents(t *testing.T, format types.RelayFormat, events ...string) (string, *dto.Usage, *types.NewAPIError, bool) {
	t.Helper()
	timeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = timeout })
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	info := &relaycommon.RelayInfo{RelayFormat: format, IsStream: true, ShouldIncludeUsage: true, OriginModelName: "gpt-6.3-astra", ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"}}
	info.SetEstimatePromptTokens(24)
	body := "data: " + strings.Join(events, "\n\ndata: ") + "\n\ndata: [DONE]\n\n"
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}
	handler := OaiResponsesToChatStreamHandler
	if format == types.RelayFormatOpenAIResponses {
		handler = OaiResponsesStreamHandler
	}
	usage, apiErr := handler(c, info, resp)
	return rec.Body.String(), usage, apiErr, common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent)
}

func TestResponsesTerminalUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitTokenEncoders()
	const text = `{"type":"response.output_text.delta","delta":"calling ping"}`
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, types.RelayFormatClaude} {
		for _, tc := range []struct {
			name   string
			events []string
		}{
			{"missing", []string{`{"type":"response.done","response":{"status":"completed"}}`, completedWithUsage}},
			{"empty", []string{`{"type":"response.done","response":{"usage":{}}}`, completedWithUsage}},
			{"top level", []string{`{"type":"response.done","usage":` + reportedUsage + `}`}},
			{"partial", []string{`{"type":"response.done","response":{"usage":{"input_tokens":100}}}`, completedWithUsage}},
			{"split details", []string{`{"type":"response.done","response":{"usage":{"input_tokens":100,"input_tokens_details":{"cached_tokens":4}}}}`, `{"type":"response.completed","usage":{"output_tokens":5,"input_tokens_details":{"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}}`}},
			{"counts then details", []string{`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cached_tokens":4}}}}`, `{"type":"response.completed","usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}}`}},
			{"nested wins", []string{`{"type":"response.done","response":{"usage":` + reportedUsage + `},"usage":{"input_tokens":999,"output_tokens":99}}`}},
		} {
			t.Run(string(format)+"/"+tc.name, func(t *testing.T) {
				body, u, err, _ := relayResponsesEvents(t, format, append([]string{text}, tc.events...)...)
				require.Nil(t, err)
				require.NotNil(t, u)
				assert.Equal(t, 100, u.PromptTokens)
				assert.Equal(t, 5, u.CompletionTokens)
				assert.Equal(t, 105, u.TotalTokens)
				assert.Equal(t, 4, u.PromptTokensDetails.CachedTokens)
				assert.Equal(t, 40, u.PromptTokensDetails.CacheCreationTokensTotal())
				assert.Equal(t, 3, u.CompletionTokenDetails.ReasoningTokens)
				switch format {
				case types.RelayFormatOpenAI:
					assert.Equal(t, 1, strings.Count(body, `"finish_reason":"stop"`))
					assert.Equal(t, 1, strings.Count(body, "[DONE]"))
					assert.Contains(t, body, `"reasoning_tokens":3`)
				case types.RelayFormatClaude:
					assert.Equal(t, 1, strings.Count(body, `"type":"message_stop"`))
					assert.Equal(t, 1, strings.Count(body, `"type":"message_delta"`))
					assert.Contains(t, body, `"input_tokens":56`)
					assert.Contains(t, body, `"cache_creation_input_tokens":40`)
				}
			})
		}
		t.Run(string(format)+"/zero versus absent", func(t *testing.T) {
			_, zero, err, _ := relayResponsesEvents(t, format, text, `{"type":"response.done","usage":{"input_tokens":0,"output_tokens":0}}`, completedWithUsage)
			require.Nil(t, err)
			require.NotNil(t, zero)
			assert.Zero(t, zero.TotalTokens)
			_, estimated, err, _ := relayResponsesEvents(t, format, text, `{"type":"response.done","response":{"usage":{}}}`)
			require.Nil(t, err)
			require.NotNil(t, estimated)
			assert.Equal(t, 24, estimated.PromptTokens)
			assert.Positive(t, estimated.CompletionTokens)
		})
	}
}

func TestResponsesTerminalFailure(t *testing.T) {
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, types.RelayFormatClaude} {
		for _, partial := range []bool{false, true} {
			events := []string{`{"type":"response.done","response":{"status":"failed","error":{"type":"server_error","message":"failed"}}}`}
			if partial {
				events = []string{`{"type":"response.output_text.delta","delta":"hello"}`, `{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","message":"failed"},"usage":` + reportedUsage + `}}`}
			}
			body, u, err, sent := relayResponsesEvents(t, format, events...)
			require.NotNil(t, err)
			assert.True(t, types.IsSkipRetryError(err))
			assert.NotContains(t, body, `"finish_reason":"stop"`)
			assert.NotContains(t, body, "message_stop")
			assert.NotContains(t, body, "[DONE]")
			assert.Equal(t, partial || format == types.RelayFormatOpenAIResponses, sent)
			require.NotNil(t, u)
			if partial {
				assert.Equal(t, 105, u.TotalTokens)
				assert.Equal(t, 1, strings.Count(body, `"message":"failed"`))
			} else {
				assert.Zero(t, u.TotalTokens)
			}
		}
	}
}

func TestResponsesToolArgumentsAndMessagesBlocks(t *testing.T) {
	const first = `{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":""}}`
	const done = `{"type":"response.function_call_arguments.done","output_index":0,"arguments":"{\"city\":\"X\"}"}`
	const repeated = `{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ping","arguments":"{\"city\":\"X\"}"}}`
	const second = `{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","id":"fc_2","call_id":"call_2","name":"pong","arguments":""}}`
	const secondDone = `{"type":"response.function_call_arguments.done","item_id":"fc_2","arguments":"{\"city\":\"Y\"}"}`
	for _, tc := range []struct {
		name   string
		events []string
	}{
		{"only done", []string{first, done}},
		{"repeated item without call id", []string{first, done, strings.Replace(repeated, `"call_id":"call_1",`, "", 1)}},
		{"partial delta", []string{first, `{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"city\":"}`, done, repeated}},
		{"full delta and conflicting done", []string{first, `{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"city\":\"X\"}"}`, done, `{"type":"response.function_call_arguments.done","item_id":"fc_1","arguments":"{}"}`, repeated}},
		{"parallel", []string{first, second, secondDone, done, repeated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _, err, _ := relayResponsesEvents(t, types.RelayFormatOpenAI, append(tc.events, completedWithUsage)...)
			require.Nil(t, err)
			args := map[string]string{}
			for _, line := range strings.Split(body, "\n") {
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok || data == "[DONE]" {
					continue
				}
				var chunk dto.ChatCompletionsStreamResponse
				require.NoError(t, common.UnmarshalJsonStr(data, &chunk))
				for _, choice := range chunk.Choices {
					for _, call := range choice.Delta.ToolCalls {
						args[call.ID] += call.Function.Arguments
					}
				}
			}
			assert.Equal(t, `{"city":"X"}`, args["call_1"])
			assert.NotContains(t, args, "fc_1")
			if tc.name == "parallel" {
				assert.Equal(t, `{"city":"Y"}`, args["call_2"])
			}
			assert.Contains(t, body, `"finish_reason":"tool_calls"`)
		})
	}
	for _, tc := range []struct {
		name    string
		events  []string
		indices []int
	}{
		{"alternating", []string{first, done, `{"type":"response.output_text.delta","delta":"next"}`, second, secondDone}, []int{0, 1, 2}},
		{"parallel", []string{first, second, secondDone, done}, []int{0, 1}},
	} {
		t.Run("messages/"+tc.name, func(t *testing.T) {
			body, _, err, _ := relayResponsesEvents(t, types.RelayFormatClaude, append(tc.events, completedWithUsage)...)
			require.Nil(t, err)
			var starts, stops []int
			var args string
			for _, line := range strings.Split(body, "\n") {
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				var evt dto.ClaudeResponse
				require.NoError(t, common.UnmarshalJsonStr(data, &evt))
				switch evt.Type {
				case "content_block_start":
					starts = append(starts, *evt.Index)
				case "content_block_stop":
					stops = append(stops, *evt.Index)
				case "content_block_delta":
					if evt.Delta.PartialJson != nil && *evt.Index == 0 {
						args += *evt.Delta.PartialJson
					}
				}
			}
			assert.Equal(t, tc.indices, starts)
			assert.Equal(t, starts, stops)
			assert.Equal(t, `{"city":"X"}`, args)
			assert.Equal(t, 1, strings.Count(body, `"type":"message_stop"`))
		})
	}
}

func TestResponsesRefusalAndOutputDetails(t *testing.T) {
	const refusal = `{"type":"refusal","refusal":"cannot "} , {"type":"refusal","refusal":"help"}`
	for _, mixed := range []bool{false, true} {
		content := refusal
		events := []string{`{"type":"response.refusal.delta","delta":"cannot "}`, `{"type":"response.refusal.delta","delta":"help"}`, completedWithUsage}
		text := ""
		if mixed {
			text = "notice"
			content = `{"type":"output_text","text":"notice"},` + refusal
			events = append([]string{`{"type":"response.output_text.delta","delta":"notice"}`}, events...)
		}
		raw := `{"model":"gpt-6.3-astra","output":[{"type":"message","role":"assistant","content":[` + content + `]}],"usage":` + reportedUsage + `}`
		for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatOpenAIResponses, types.RelayFormatOpenAIResponsesCompaction, types.RelayFormatClaude} {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			info := &relaycommon.RelayInfo{RelayFormat: format, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"}}
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(raw))}
			var u *dto.Usage
			var err *types.NewAPIError
			switch format {
			case types.RelayFormatOpenAIResponses:
				u, err = OaiResponsesHandler(c, info, resp)
			case types.RelayFormatOpenAIResponsesCompaction:
				u, err = OaiResponsesCompactionHandler(c, resp)
			default:
				u, err = OaiResponsesToChatHandler(c, info, resp)
			}
			require.Nil(t, err)
			require.NotNil(t, u)
			assert.Equal(t, 100, u.PromptTokens)
			assert.Equal(t, 40, u.PromptTokensDetails.CacheCreationTokensTotal())
			assert.Equal(t, 3, u.CompletionTokenDetails.ReasoningTokens)
			assert.Equal(t, 5, u.CompletionTokens)
			assert.Equal(t, 105, u.TotalTokens)
			switch format {
			case types.RelayFormatOpenAI:
				var chat dto.OpenAITextResponse
				require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &chat))
				require.Len(t, chat.Choices, 1)
				msg := chat.Choices[0].Message
				require.NotNil(t, msg.Refusal)
				assert.Equal(t, "cannot help", *msg.Refusal)
				assert.Equal(t, text, msg.StringContent())
				assert.Equal(t, "stop", chat.Choices[0].FinishReason)
				assert.Equal(t, 3, chat.Usage.CompletionTokenDetails.ReasoningTokens)
			case types.RelayFormatClaude:
				assert.Contains(t, rec.Body.String(), `"input_tokens":56`)
				assert.Contains(t, rec.Body.String(), text+"cannot help")
			default:
				assert.JSONEq(t, raw, rec.Body.String())
			}
		}
		body, _, err, _ := relayResponsesEvents(t, types.RelayFormatOpenAI, events...)
		require.Nil(t, err)
		assert.Equal(t, 1, strings.Count(body, `"refusal":"cannot "`))
		assert.Equal(t, 1, strings.Count(body, `"refusal":"help"`))
		assert.Equal(t, 1, strings.Count(body, `"finish_reason":"stop"`))
		if mixed {
			assert.Contains(t, body, `"content":"notice"`)
		}
	}
}

func TestResponsesNonStreamFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name         string
		body         string
		wantMessage  string
		checkCompact bool
	}{
		{
			name:         "invalid UTF-8 in tool input",
			body:         `{"output":[{"type":"custom_tool_call","input":"` + "\xff" + `"}]}`,
			wantMessage:  "invalid UTF-8",
			checkCompact: true,
		},
		{
			name:         "error without type on http 200",
			body:         `{"id":"resp_1","status":"failed","error":{"code":"server_error","message":"upstream failed"}}`,
			wantMessage:  "upstream failed",
			checkCompact: true,
		},
		{
			name:        "failed status without error object",
			body:        `{"id":"resp_2","status":"failed","output":[]}`,
			wantMessage: "responses failed with status failed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			formats := []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, types.RelayFormatClaude}
			if tc.checkCompact {
				formats = append(formats, types.RelayFormatOpenAIResponsesCompaction)
			}
			for _, format := range formats {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				info := &relaycommon.RelayInfo{RelayFormat: format, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"}}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.body))}
				var apiErr *types.NewAPIError
				switch format {
				case types.RelayFormatOpenAIResponses:
					_, apiErr = OaiResponsesHandler(c, info, resp)
				case types.RelayFormatOpenAIResponsesCompaction:
					_, apiErr = OaiResponsesCompactionHandler(c, resp)
				default:
					_, apiErr = OaiResponsesToChatHandler(c, info, resp)
				}
				require.NotNil(t, apiErr, "format=%s", format)
				assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
				assert.Contains(t, apiErr.Error(), tc.wantMessage)
				assert.Empty(t, rec.Body.String())
			}
		})
	}
}

func TestResponsesPartialAndTotalOnlyUsageAcrossPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const outputText = `hello world response`

	runNonStream := func(t *testing.T, format types.RelayFormat, usageJSON string) *dto.Usage {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		common.SetContextKey(c, constant.ContextKeyEstimatedTokens, 24)
		common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-6.3-astra")
		info := &relaycommon.RelayInfo{
			RelayFormat:     format,
			OriginModelName: "gpt-6.3-astra",
			ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
		}
		info.SetEstimatePromptTokens(24)

		var raw string
		if format == types.RelayFormatOpenAIResponsesCompaction {
			raw = `{"id":"cmp_1","object":"response.compaction","output":[{"role":"assistant","content":"` + outputText + `"}]`
		} else {
			raw = `{"id":"resp_1","model":"gpt-6.3-astra","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"` + outputText + `"}]}]`
		}
		if usageJSON != "" {
			raw += `,"usage":` + usageJSON
		}
		raw += `}`

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(raw)),
		}
		var u *dto.Usage
		var apiErr *types.NewAPIError
		switch format {
		case types.RelayFormatOpenAIResponses:
			u, apiErr = OaiResponsesHandler(c, info, resp)
		case types.RelayFormatOpenAIResponsesCompaction:
			u, apiErr = OaiResponsesCompactionHandlerWithInfo(c, info, resp)
		default:
			u, apiErr = OaiResponsesToChatHandler(c, info, resp)
		}
		require.Nil(t, apiErr)
		require.NotNil(t, u)
		return u
	}

	nonStreamFormats := []types.RelayFormat{
		types.RelayFormatOpenAIResponses,
		types.RelayFormatOpenAI,
		types.RelayFormatClaude,
		types.RelayFormatOpenAIResponsesCompaction,
	}
	streamFormats := []types.RelayFormat{
		types.RelayFormatOpenAIResponses,
		types.RelayFormatOpenAI,
		types.RelayFormatClaude,
	}

	t.Run("total_tokens only splits non-negative summing to 105 and preserves details", func(t *testing.T) {
		usageJSON := `{"total_tokens":105,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}`
		for _, format := range nonStreamFormats {
			u := runNonStream(t, format, usageJSON)
			assert.GreaterOrEqual(t, u.PromptTokens, 0, "format=%s", format)
			assert.GreaterOrEqual(t, u.CompletionTokens, 0, "format=%s", format)
			assert.Equal(t, 105, u.PromptTokens+u.CompletionTokens, "format=%s", format)
			assert.Equal(t, 105, u.TotalTokens, "format=%s", format)
			assert.Equal(t, 4, u.PromptTokensDetails.CachedTokens, "format=%s", format)
			assert.Equal(t, 40, u.PromptTokensDetails.CacheCreationTokensTotal(), "format=%s", format)
			assert.Equal(t, 3, u.CompletionTokenDetails.ReasoningTokens, "format=%s", format)
		}
		for _, format := range streamFormats {
			_, u, apiErr, _ := relayResponsesEvents(t, format,
				`{"type":"response.output_text.delta","delta":"`+outputText+`"}`,
				`{"type":"response.completed","response":{"status":"completed","usage":`+usageJSON+`}}`,
			)
			require.Nil(t, apiErr, "format=%s", format)
			require.NotNil(t, u)
			assert.GreaterOrEqual(t, u.PromptTokens, 0, "format=%s", format)
			assert.GreaterOrEqual(t, u.CompletionTokens, 0, "format=%s", format)
			assert.Equal(t, 105, u.PromptTokens+u.CompletionTokens, "format=%s", format)
			assert.Equal(t, 105, u.TotalTokens, "format=%s", format)
			assert.Equal(t, 4, u.PromptTokensDetails.CachedTokens, "format=%s", format)
			assert.Equal(t, 40, u.PromptTokensDetails.CacheCreationTokensTotal(), "format=%s", format)
			assert.Equal(t, 3, u.CompletionTokenDetails.ReasoningTokens, "format=%s", format)
		}
	})

	t.Run("one side plus total deduces exact opposite side", func(t *testing.T) {
		for _, usageJSON := range []string{
			`{"input_tokens":100,"total_tokens":105}`,
			`{"output_tokens":5,"total_tokens":105}`,
		} {
			for _, format := range nonStreamFormats {
				u := runNonStream(t, format, usageJSON)
				assert.Equal(t, 100, u.PromptTokens)
				assert.Equal(t, 5, u.CompletionTokens)
				assert.Equal(t, 105, u.TotalTokens)
			}
			for _, format := range streamFormats {
				_, u, apiErr, _ := relayResponsesEvents(t, format,
					`{"type":"response.output_text.delta","delta":"`+outputText+`"}`,
					`{"type":"response.completed","response":{"status":"completed","usage":`+usageJSON+`}}`,
				)
				require.Nil(t, apiErr)
				assert.Equal(t, 100, u.PromptTokens)
				assert.Equal(t, 5, u.CompletionTokens)
				assert.Equal(t, 105, u.TotalTokens)
			}
		}
	})

	t.Run("one side without total fills only missing side and keeps explicit zero", func(t *testing.T) {
		for _, format := range nonStreamFormats {
			uIn := runNonStream(t, format, `{"input_tokens":100}`)
			assert.Equal(t, 100, uIn.PromptTokens)
			assert.Positive(t, uIn.CompletionTokens)
			assert.Equal(t, uIn.PromptTokens+uIn.CompletionTokens, uIn.TotalTokens)

			uInZero := runNonStream(t, format, `{"input_tokens":0}`)
			assert.Zero(t, uInZero.PromptTokens)
			assert.Positive(t, uInZero.CompletionTokens)
			assert.Equal(t, uInZero.CompletionTokens, uInZero.TotalTokens)

			uOut := runNonStream(t, format, `{"output_tokens":5}`)
			assert.Equal(t, 24, uOut.PromptTokens)
			assert.Equal(t, 5, uOut.CompletionTokens)
			assert.Equal(t, 29, uOut.TotalTokens)

			uOutZero := runNonStream(t, format, `{"output_tokens":0}`)
			assert.Equal(t, 24, uOutZero.PromptTokens)
			assert.Zero(t, uOutZero.CompletionTokens)
			assert.Equal(t, 24, uOutZero.TotalTokens)
		}
	})

	t.Run("explicit zero counts stay zero while empty usage falls back on success", func(t *testing.T) {
		for _, format := range nonStreamFormats {
			uZero := runNonStream(t, format, `{"input_tokens":0,"output_tokens":0}`)
			assert.Zero(t, uZero.PromptTokens)
			assert.Zero(t, uZero.CompletionTokens)
			assert.Zero(t, uZero.TotalTokens)

			uZeroTotal := runNonStream(t, format, `{"total_tokens":0}`)
			assert.Zero(t, uZeroTotal.PromptTokens)
			assert.Zero(t, uZeroTotal.CompletionTokens)
			assert.Zero(t, uZeroTotal.TotalTokens)

			uEmpty := runNonStream(t, format, `{}`)
			assert.Equal(t, 24, uEmpty.PromptTokens)
			assert.Positive(t, uEmpty.CompletionTokens)
			assert.Equal(t, uEmpty.PromptTokens+uEmpty.CompletionTokens, uEmpty.TotalTokens)
		}
	})

	t.Run("legacy compaction handler signature reads estimated prompt tokens from gin context", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", nil)
		common.SetContextKey(c, constant.ContextKeyEstimatedTokens, 80)
		common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-6.3-astra")
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"id":"cmp_legacy","output":[{"role":"assistant","content":"short summary"}],"usage":{"total_tokens":105}}`)),
		}
		u, apiErr := OaiResponsesCompactionHandler(c, resp)
		require.Nil(t, apiErr)
		require.NotNil(t, u)
		assert.Greater(t, u.PromptTokens, 0)
		assert.Greater(t, u.CompletionTokens, 0)
		assert.Equal(t, 105, u.PromptTokens+u.CompletionTokens)
		assert.Equal(t, 105, u.TotalTokens)
	})

	t.Run("failed stream does not estimate partial or missing usage", func(t *testing.T) {
		for _, format := range streamFormats {
			_, uTotal, apiErr, _ := relayResponsesEvents(t, format,
				`{"type":"response.output_text.delta","delta":"partial"}`,
				`{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","message":"boom"},"usage":{"total_tokens":105}}}`,
			)
			require.NotNil(t, apiErr)
			require.NotNil(t, uTotal)
			assert.Zero(t, uTotal.PromptTokens)
			assert.Zero(t, uTotal.CompletionTokens)
			assert.Equal(t, 105, uTotal.TotalTokens)

			_, uEmpty, apiErr, _ := relayResponsesEvents(t, format,
				`{"type":"response.output_text.delta","delta":"partial"}`,
				`{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","message":"boom"},"usage":{}}}`,
			)
			require.NotNil(t, apiErr)
			require.NotNil(t, uEmpty)
			assert.Zero(t, uEmpty.TotalTokens)
		}
	})

	t.Run("empty streams do not charge estimated prompt tokens", func(t *testing.T) {
		for _, format := range streamFormats {
			_, usage, apiErr, _ := relayResponsesEvents(t, format)
			require.Nil(t, apiErr)
			require.NotNil(t, usage)
			assert.Zero(t, usage.TotalTokens, "format=%s", format)
			assert.Zero(t, usage.PromptTokens, "format=%s", format)
			assert.Zero(t, usage.CompletionTokens, "format=%s", format)
		}
	})

	t.Run("failed compact response without error object never reaches estimation", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		common.SetContextKey(c, constant.ContextKeyEstimatedTokens, 24)
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"status":"failed","usage":{}}`)),
		}
		usage, apiErr := OaiResponsesCompactionHandler(c, resp)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Nil(t, usage)
		assert.False(t, c.Writer.Written())
	})
}

func TestResponsesBuiltInToolCountingAndImageGeneration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	timeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = timeout })

	getCount := func(info *relaycommon.RelayInfo, tool string) int {
		if info == nil || info.ResponsesUsageInfo == nil || info.ResponsesUsageInfo.BuiltInTools == nil {
			return 0
		}
		if entry := info.ResponsesUsageInfo.BuiltInTools[tool]; entry != nil {
			return entry.CallCount
		}
		return 0
	}

	t.Run("non-stream counts actual output calls and ignores declared tools and function_call", func(t *testing.T) {
		tests := []struct {
			name           string
			body           string
			wantWebSearch  int
			wantFileSearch int
			wantImageGen   bool
			wantQuality    string
			wantSize       string
		}{
			{
				name: "declared tools without actual call charge zero",
				body: `{"id":"resp_1","model":"gpt-6.3-astra","status":"completed","tools":[{"type":"web_search_preview"},{"type":"file_search"}],"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"no search needed"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`,
			},
			{
				name: "ordinary function_call does not charge built-in tool fee",
				body: `{"id":"resp_2","model":"gpt-6.3-astra","status":"completed","tools":[{"type":"web_search_preview"}],"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"web_search_preview","arguments":"{}"}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`,
			},
			{
				name:          "single web_search_call deduplicated by id",
				body:          `{"id":"resp_3","model":"gpt-6.3-astra","status":"completed","tools":[{"type":"web_search"}],"output":[{"type":"web_search_call","id":"ws_1","status":"completed"},{"type":"web_search_call","id":"ws_1","status":"completed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"found"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`,
				wantWebSearch: 1,
			},
			{
				name:           "multiple distinct web_search, file_search and image_generation_call",
				body:           `{"id":"resp_4","model":"gpt-6.3-astra","status":"completed","output":[{"type":"web_search_call","id":"ws_1","status":"completed"},{"type":"web_search_call","id":"ws_2","status":"completed"},{"type":"file_search_call","id":"fs_1","status":"completed"},{"type":"image_generation_call","id":"ig_1","quality":"medium","size":"1024x1024"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`,
				wantWebSearch:  2,
				wantFileSearch: 1,
				wantImageGen:   true,
				wantQuality:    "medium",
				wantSize:       "1024x1024",
			},
		}

		for _, tc := range tests {
			for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, types.RelayFormatClaude} {
				t.Run(string(format)+"/"+tc.name, func(t *testing.T) {
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					info := &relaycommon.RelayInfo{
						RelayFormat:     format,
						OriginModelName: "gpt-6.3-astra",
						ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
					}
					if format == types.RelayFormatOpenAIResponses {
						info.InitResponsesUsageInfo(&dto.OpenAIResponsesRequest{
							Tools: []byte(`[{"type":"web_search_preview"},{"type":"file_search"}]`),
						})
					}
					resp := &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(tc.body)),
					}
					var apiErr *types.NewAPIError
					if format == types.RelayFormatOpenAIResponses {
						_, apiErr = OaiResponsesHandler(c, info, resp)
					} else {
						_, apiErr = OaiResponsesToChatHandler(c, info, resp)
					}
					require.Nil(t, apiErr)
					assert.Equal(t, tc.wantWebSearch, getCount(info, dto.BuildInToolWebSearchPreview))
					assert.Equal(t, tc.wantFileSearch, getCount(info, dto.BuildInToolFileSearch))
					assert.Equal(t, tc.wantImageGen, c.GetBool("image_generation_call"))
					if tc.wantImageGen {
						assert.Equal(t, tc.wantQuality, c.GetString("image_generation_call_quality"))
						assert.Equal(t, tc.wantSize, c.GetString("image_generation_call_size"))
					}
				})
			}
		}
	})

	t.Run("stream deduplicates output_item.done and terminal response.output across native and chat paths", func(t *testing.T) {
		tests := []struct {
			name           string
			events         []string
			wantWebSearch  int
			wantFileSearch int
			wantImageGen   bool
			wantQuality    string
			wantSize       string
			wantErr        bool
		}{
			{
				name: "calls with an ID on only one side are counted once",
				events: []string{
					`{"type":"response.output_item.done","item":{"type":"web_search_call"}}`,
					`{"type":"response.output_item.done","item":{"type":"file_search_call","id":"fs_1"}}`,
					`{"type":"response.done","response":{"output":[{"type":"web_search_call","id":"ws_1"},{"type":"file_search_call"}],"usage":{"input_tokens":100,"output_tokens":5}}}`,
				},
				wantWebSearch:  1,
				wantFileSearch: 1,
			},
			{
				name: "later terminal output supplements an earlier partial snapshot",
				events: []string{
					`{"type":"response.completed","response":{"output":[{"type":"message","role":"assistant"}],"usage":{"input_tokens":100,"output_tokens":5}}}`,
					`{"type":"response.done","response":{"output":[{"type":"message","role":"assistant"},{"type":"web_search_call","id":"ws_1"},{"type":"web_search_call","id":"ws_2"}]}}`,
				},
				wantWebSearch: 2,
			},
			{
				name: "added ignored, duplicate done and terminal output deduplicated to 1",
				events: []string{
					`{"type":"response.output_item.added","output_index":0,"item":{"type":"web_search_call","id":"ws_1","status":"in_progress"}}`,
					`{"type":"response.output_item.done","output_index":0,"item":{"type":"web_search_call","id":"ws_1","status":"completed"}}`,
					`{"type":"response.output_item.done","output_index":0,"item":{"type":"web_search_call","id":"ws_1","status":"completed"}}`,
					`{"type":"response.output_text.delta","delta":"answer"}`,
					`{"type":"response.completed","response":{"status":"completed","output":[{"type":"web_search_call","id":"ws_1","status":"completed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}`,
				},
				wantWebSearch: 1,
			},
			{
				name: "terminal output only without output_item.done counts web_search, file_search and image_generation",
				events: []string{
					`{"type":"response.output_text.delta","delta":"answer"}`,
					`{"type":"response.completed","response":{"status":"completed","output":[{"type":"web_search_call","id":"ws_1"},{"type":"file_search_call","id":"fs_1"},{"type":"image_generation_call","id":"ig_1","quality":"low","size":"1024x1024"}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}`,
				},
				wantWebSearch:  1,
				wantFileSearch: 1,
				wantImageGen:   true,
				wantQuality:    "low",
				wantSize:       "1024x1024",
			},
			{
				name: "file_search in done and duplicate terminal output counted once, function_call ignored",
				events: []string{
					`{"type":"response.output_item.done","output_index":0,"item":{"type":"file_search_call","id":"fs_1","status":"completed"}}`,
					`{"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"web_search_preview","arguments":"{}"}}`,
					`{"type":"response.done","response":{"status":"completed","output":[{"type":"file_search_call","id":"fs_1","status":"completed"}],"usage":{"input_tokens":100,"output_tokens":5}}}`,
					`{"type":"response.completed","response":{"status":"completed","output":[{"type":"file_search_call","id":"fs_1","status":"completed"}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}}`,
				},
				wantWebSearch:  0,
				wantFileSearch: 1,
			},
			{
				name: "failed stream does not apply tool counts",
				events: []string{
					`{"type":"response.output_item.done","output_index":0,"item":{"type":"web_search_call","id":"ws_1","status":"completed"}}`,
					`{"type":"response.failed","response":{"status":"failed","error":{"type":"server_error","message":"failed"}}}`,
				},
				wantErr: true,
			},
		}

		for _, tc := range tests {
			for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, types.RelayFormatClaude} {
				t.Run(string(format)+"/"+tc.name, func(t *testing.T) {
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
					info := &relaycommon.RelayInfo{
						RelayFormat:        format,
						IsStream:           true,
						ShouldIncludeUsage: true,
						OriginModelName:    "gpt-6.3-astra",
						ChannelMeta:        &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
					}
					body := "data: " + strings.Join(tc.events, "\n\ndata: ") + "\n\ndata: [DONE]\n\n"
					resp := &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": {"text/event-stream"}},
						Body:       io.NopCloser(strings.NewReader(body)),
					}
					var apiErr *types.NewAPIError
					if format == types.RelayFormatOpenAIResponses {
						_, apiErr = OaiResponsesStreamHandler(c, info, resp)
					} else {
						_, apiErr = OaiResponsesToChatStreamHandler(c, info, resp)
					}
					if tc.wantErr {
						require.NotNil(t, apiErr)
						assert.Zero(t, getCount(info, dto.BuildInToolWebSearchPreview))
						assert.Zero(t, getCount(info, dto.BuildInToolFileSearch))
						assert.False(t, c.GetBool("image_generation_call"))
						return
					}
					require.Nil(t, apiErr)
					assert.Equal(t, tc.wantWebSearch, getCount(info, dto.BuildInToolWebSearchPreview))
					assert.Equal(t, tc.wantFileSearch, getCount(info, dto.BuildInToolFileSearch))
					assert.Equal(t, tc.wantImageGen, c.GetBool("image_generation_call"))
					if tc.wantImageGen {
						assert.Equal(t, tc.wantQuality, c.GetString("image_generation_call_quality"))
						assert.Equal(t, tc.wantSize, c.GetString("image_generation_call_size"))
					}
				})
			}
		}
	})
}
