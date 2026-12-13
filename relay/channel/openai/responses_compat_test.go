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
