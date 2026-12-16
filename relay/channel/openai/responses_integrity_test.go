package openai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	"github.com/tidwall/gjson"
)

const (
	addedTool      = `{"type":"response.output_item.added","item":{"type":"function_call","id":"fc","name":"run","call_id":"call"},"output_index":0}`
	partialTool    = `{"type":"response.function_call_arguments.delta","item_id":"fc","delta":"{\"x\":"}`
	toolSnapshot   = `{"type":"function_call","id":"fc","name":"run","call_id":"call","arguments":"{\"x\":42}"}`
	toolEnd        = `{"type":"response.output_item.done","item":` + toolSnapshot + `}`
	toolTerminal   = `{"type":"response.completed","response":{"output":[` + toolSnapshot + `]}}`
	customAdded    = `{"type":"response.output_item.added","item":{"type":"custom_tool_call","id":"ct","name":"exec","call_id":"a"}}`
	customDelta    = `{"type":"response.custom_tool_call_input.delta","item_id":"ct","delta":"text('测试😀')"}`
	customItem     = `{"type":"custom_tool_call","id":"ct","call_id":"a","name":"exec","input":"text('测试😀')"}`
	customTerminal = `{"type":"response.completed","response":{"output":[` + customItem + `]}}`
)

func TestResponsesToolSnapshotRecovery(t *testing.T) {
	for _, tc := range []struct {
		name   string
		events []string
	}{
		{"terminal only", []string{toolTerminal}},
		{"prefix", []string{addedTool, partialTool, toolTerminal}},
		{"late identity", []string{partialTool, toolEnd, toolTerminal}},
		{"text between deltas", []string{addedTool, partialTool, `{"type":"response.output_text.delta","delta":"wait"}`, `{"type":"response.function_call_arguments.delta","item_id":"fc","delta":"42}"}`, toolEnd, toolTerminal}},
	} {
		for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude} {
			t.Run(tc.name+"/"+string(format), func(t *testing.T) {
				body, _, apiErr, _ := relayResponsesEvents(t, format, tc.events...)
				require.Nil(t, apiErr)
				var name, args string
				for _, line := range strings.Split(body, "\n") {
					data, ok := strings.CutPrefix(line, "data: ")
					if !ok || data == "[DONE]" {
						continue
					}
					v := gjson.Parse(data)
					for _, tool := range v.Get("choices.0.delta.tool_calls").Array() {
						assert.Equal(t, "call", tool.Get("id").String())
						name += tool.Get("function.name").String()
						args += tool.Get("function.arguments").String()
					}
					name += v.Get("content_block.name").String()
					args += v.Get("delta.partial_json").String()
				}
				assert.Equal(t, "run", name)
				assert.Equal(t, `{"x":42}`, args)
				if format == types.RelayFormatClaude {
					assert.Contains(t, body, `"stop_reason":"tool_use"`)
				} else {
					assert.Contains(t, body, `"finish_reason":"tool_calls"`)
				}
				if tc.name == "text between deltas" {
					assert.Contains(t, body, "wait")
				}
			})
		}
	}
}

func TestResponsesCustomToolIntegrity(t *testing.T) {
	events := []string{customAdded, customDelta, `{"type":"response.custom_tool_call_input.done","item_id":"ct","input":"text('测试😀')"}`, `{"type":"response.output_item.done","item":` + customItem + `}`, customTerminal}
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI, types.RelayFormatClaude} {
		body, usage, apiErr, _ := relayResponsesEvents(t, format, events...)
		if format == types.RelayFormatClaude {
			require.NotNil(t, apiErr)
			assert.Contains(t, apiErr.Error(), "custom tool")
			assert.NotContains(t, body, "end_turn")
			continue
		}
		require.Nil(t, apiErr)
		require.NotNil(t, usage)
		assert.Equal(t, service.EstimateTokenByModel("gpt-6.3-astra", "exectext('测试😀')"), usage.CompletionTokens)
		if format == types.RelayFormatOpenAIResponses {
			for _, event := range events {
				assert.Contains(t, body, "data: "+event+"\n\n")
			}
		} else {
			assert.Contains(t, body, `"custom":{"name":"exec"`)
			assert.NotContains(t, body, `"function":`)
			assert.Equal(t, 1, strings.Count(body, "text('测试😀')"))
			assert.Contains(t, body, `"finish_reason":"tool_calls"`)
		}
	}
	// Native Responses passthrough forwards snapshot events instead of aborting on delta/snapshot mismatch.
	mismatchedTerminal := strings.Replace(customTerminal, "测试", "不同", 1)
	body, u, err, sent := relayResponsesEvents(t, types.RelayFormatOpenAIResponses, customAdded, customDelta, mismatchedTerminal)
	require.Nil(t, err)
	assert.False(t, sent)
	assert.Contains(t, body, "data: "+mismatchedTerminal+"\n\n")
	require.NotNil(t, u)
	assert.Equal(t, service.EstimateTokenByModel("gpt-6.3-astra", "exectext('不同😀')"), u.CompletionTokens)

	// Chat conversion still rejects mismatched snapshots because deltas were already emitted to the client.
	chatBody, chatU, chatErr, _ := relayResponsesEvents(t, types.RelayFormatOpenAI, customAdded, customDelta, mismatchedTerminal)
	require.NotNil(t, chatErr)
	assert.True(t, types.IsSkipRetryError(chatErr))
	assert.Zero(t, chatU.TotalTokens)
	assert.NotContains(t, chatBody, "[DONE]")
	assert.NotContains(t, chatErr.Error(), "测试")
}

type interruptedToolReader struct{}

func (interruptedToolReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

type failedToolWriter struct {
	*httptest.ResponseRecorder
	mode string
}

func (w failedToolWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "custom_tool_call_input.delta") {
		switch w.mode {
		case "short":
			return len(p) - 1, nil
		case "write":
			return 0, io.ErrClosedPipe
		}
	}
	return w.ResponseRecorder.Write(p)
}
func (w failedToolWriter) FlushError() error {
	if w.mode == "flush" {
		return io.ErrClosedPipe
	}
	return nil
}

func TestResponsesInterruptedTools(t *testing.T) {
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = old })
	for _, tc := range []string{"eof", "read", "invalid", "write", "short", "flush", "done before terminal"} {
		t.Run(tc, func(t *testing.T) {
			writer := failedToolWriter{httptest.NewRecorder(), tc}
			c, _ := gin.CreateTestContext(writer)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			info := &relaycommon.RelayInfo{IsStream: true, RelayFormat: types.RelayFormatOpenAIResponses}
			info.SetEstimatePromptTokens(24)
			data := "data: " + customAdded + "\n\ndata: " + customDelta + "\n\n"
			var tail io.Reader = strings.NewReader("data: " + completedWithUsage + "\n\n")
			switch tc {
			case "read":
				tail = interruptedToolReader{}
			case "eof":
				tail = strings.NewReader("")
			case "done before terminal":
				tail = strings.NewReader("data: [DONE]\n\n")
			case "invalid":
				tail = io.MultiReader(strings.NewReader("data: {bad}\n\n"), tail)
			}
			resp := &http.Response{Body: io.NopCloser(io.MultiReader(strings.NewReader(data), tail))}
			u, err := OaiResponsesStreamHandler(c, info, resp)
			require.NotNil(t, err)
			assert.True(t, types.IsSkipRetryError(err))
			assert.True(t, common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent))
			assert.Zero(t, u.TotalTokens)
			assert.NotContains(t, writer.Body.String(), "response.completed")
		})
	}
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude} {
		for _, events := range [][]string{{addedTool, partialTool}, {addedTool, partialTool, partialTool, toolTerminal}} {
			body, _, err, _ := relayResponsesEvents(t, format, events...)
			require.NotNil(t, err)
			assert.NotContains(t, body, "[DONE]")
			assert.NotContains(t, body, "message_stop")
		}
	}
}

func TestResponsesMultilineToolEvent(t *testing.T) {
	multiline := `{"type":"response.output_item.done",` + "\r\ndata: " + `"item":` + customItem + `}`
	body, u, err, _ := relayResponsesEvents(t, types.RelayFormatOpenAIResponses, strings.ReplaceAll(multiline, "\r\n", "\n"), completedWithUsage)
	require.Nil(t, err)
	assert.Equal(t, 105, u.TotalTokens)
	assert.Contains(t, body, "data: "+strings.ReplaceAll(multiline, "\r\n", "\n")+"\n\n")
	chat, _, err, _ := relayResponsesEvents(t, types.RelayFormatOpenAI, multiline, completedWithUsage)
	require.Nil(t, err)
	assert.Contains(t, chat, "text('测试😀')")
	var parsed dto.ResponsesStreamResponse
	frame, _, ok := strings.Cut(body, "\n\n")
	require.True(t, ok)
	_, payload, ok := strings.Cut(frame, "\ndata: ")
	require.True(t, ok)
	require.NoError(t, common.UnmarshalJsonStr(strings.ReplaceAll(payload, "\ndata: ", "\n"), &parsed))
	require.NotNil(t, parsed.Item)
	assert.Equal(t, "a", parsed.Item.CallId)
}

func TestResponsesRejectsCorruptToolInput(t *testing.T) {
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI} {
		for _, tc := range []struct {
			name, delta, terminal string
			passthroughAllowed    bool
		}{
			{"empty snapshot", customDelta, strings.Replace(customTerminal, "text('测试😀')", "", 1), true},
			{"invalid UTF-8", strings.Replace(customDelta, "测试", "\xff", 1), completedWithUsage, false},
		} {
			t.Run(tc.name+"/"+string(format), func(t *testing.T) {
				body, usage, err, _ := relayResponsesEvents(t, format, customAdded, tc.delta, tc.terminal)
				if format == types.RelayFormatOpenAIResponses && tc.passthroughAllowed {
					require.Nil(t, err)
					assert.Contains(t, body, "response.completed")
					require.NotNil(t, usage)
					assert.Equal(t, service.EstimateTokenByModel("gpt-6.3-astra", "exec"), usage.CompletionTokens)
					return
				}
				require.NotNil(t, err)
				assert.True(t, types.IsSkipRetryError(err))
				assert.Zero(t, usage.TotalTokens)
				assert.NotContains(t, body, "response.completed")
				assert.NotContains(t, body, "[DONE]")
				assert.NotContains(t, body, "\ufffd")
				assert.NotContains(t, body, "\xff")
			})
		}
	}
}

func TestFormatResponsesToolInputMismatchRedactsPayload(t *testing.T) {
	received := `{"secret":"very-sensitive-body-12345","cmd":"ls"}` + "\n"
	snapshot := `{"secret":"very-sensitive-body-12345","cmd":"ls"}`
	msg := formatResponsesToolInputMismatch("response.function_call_arguments.done", "function_call", 0, received, snapshot)
	assert.Contains(t, msg, "event=response.function_call_arguments.done")
	assert.Contains(t, msg, "kind=function_call")
	assert.Contains(t, msg, "diff=+1")
	assert.Contains(t, msg, "trim_equal=true")
	assert.Contains(t, msg, "ws_equal=true")
	assert.Contains(t, msg, "snapshot_prefix=true")
	assert.Contains(t, msg, "0a")
	assert.NotContains(t, msg, "very-sensitive-body")
}

type notifyFirstWriteRecorder struct {
	*httptest.ResponseRecorder
	wrote chan struct{}
	once  sync.Once
}

func (r *notifyFirstWriteRecorder) Write(p []byte) (int, error) {
	n, err := r.ResponseRecorder.Write(p)
	if n > 0 && strings.Contains(string(p), "partial output") {
		r.once.Do(func() { close(r.wrote) })
	}
	return n, err
}

func TestResponsesClientGoneEstimatesPartialUsageWithout502(t *testing.T) {
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = old })

	for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI} {
		t.Run("partial/"+string(format), func(t *testing.T) {
			wrote := make(chan struct{})
			rec := &notifyFirstWriteRecorder{
				ResponseRecorder: httptest.NewRecorder(),
				wrote:            wrote,
			}
			c, _ := gin.CreateTestContext(rec)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
			info := &relaycommon.RelayInfo{
				IsStream:        true,
				RelayFormat:     format,
				OriginModelName: "gpt-6.3-astra",
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
			}
			info.SetEstimatePromptTokens(24)

			pr, pw := io.Pipe()
			go func() {
				_, _ = pw.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial output\"}\n\n"))
				<-wrote
				cancel()
				// Keep the upstream pipe open briefly until the handler closes resp.Body on client cancellation.
				_, _ = pw.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"ignored\"}\n\n"))
				_ = pw.Close()
			}()

			resp := &http.Response{StatusCode: http.StatusOK, Body: pr}
			var (
				u   *dto.Usage
				err *types.NewAPIError
			)
			if format == types.RelayFormatOpenAIResponses {
				u, err = OaiResponsesStreamHandler(c, info, resp)
			} else {
				u, err = OaiResponsesToChatStreamHandler(c, info, resp)
			}
			require.Nil(t, err)
			require.NotNil(t, u)
			assert.Equal(t, 24, u.PromptTokens)
			assert.Positive(t, u.CompletionTokens)
		})
	}

	t.Run("terminal_then_client_gone", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			StreamStatus: relaycommon.NewStreamStatus(),
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, context.Canceled)
		assert.Nil(t, responsesStreamEndError(info, true))
		assert.Nil(t, responsesStreamEndError(info, false))
	})
}

func TestResponsesIncompleteMessagesTool(t *testing.T) {
	body, usage, apiErr, _ := relayResponsesEvents(t, types.RelayFormatClaude, addedTool, partialTool,
		`{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":100,"output_tokens":5}}}`)
	require.Nil(t, apiErr)
	assert.Equal(t, 105, usage.TotalTokens)
	assert.Contains(t, body, `"stop_reason":"max_tokens"`)
	assert.NotContains(t, body, `"type":"tool_use"`)
	assert.NotContains(t, body, "partial_json")
}

func TestResponsesToolArgumentPrecision(t *testing.T) {
	const output = `{"output":[{"type":"function_call","call_id":"call","name":"run","arguments":"{\"nested\":[9007199254740993]}"}],"usage":{"input_tokens":10,"output_tokens":5}}`
	for _, format := range []types.RelayFormat{types.RelayFormatClaude, types.RelayFormatGemini} {
		t.Run(string(format), func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(output))}
			_, err := OaiResponsesToChatHandler(c, &relaycommon.RelayInfo{RelayFormat: format}, resp)
			require.Nil(t, err)
			assert.Contains(t, rec.Body.String(), `"nested":[9007199254740993]`)
			body, _, err, _ := relayResponsesEvents(t, format, `{"type":"response.completed","response":`+output+`}`)
			require.Nil(t, err)
			assert.Contains(t, body, "9007199254740993")
		})
	}
}

func TestResponsesNonStreamPartialTool(t *testing.T) {
	const partial = `"output":[{"type":"function_call","call_id":"call","name":"run","arguments":"{\"x\":"}],"usage":{"input_tokens":100,"output_tokens":5}`
	for _, tc := range []struct {
		name, status string
		code         int
	}{
		{"complete", `"status":"completed"`, http.StatusBadGateway},
		{"limited", `"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}`, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{" + tc.status + "," + partial + "}"))}
			usage, err := OaiResponsesToChatHandler(c, &relaycommon.RelayInfo{RelayFormat: types.RelayFormatClaude}, resp)
			if tc.code != http.StatusOK {
				require.NotNil(t, err)
				assert.Equal(t, tc.code, err.StatusCode)
				assert.Empty(t, rec.Body.String())
				return
			}
			require.Nil(t, err)
			assert.Equal(t, 105, usage.TotalTokens)
			assert.Contains(t, rec.Body.String(), `"stop_reason":"max_tokens"`)
			assert.NotContains(t, rec.Body.String(), "tool_use")
		})
	}
}

func TestResponsesFlatStreamErrorPreservesMessageAndCode(t *testing.T) {
	tests := []struct {
		name        string
		event       string
		wantMessage string
		wantCode    string
	}{
		{
			name:        "top-level message and code",
			event:       `{"type":"error","code":"server_error","message":"Upstream HTTP/2 stream failed","param":null}`,
			wantMessage: "Upstream HTTP/2 stream failed",
			wantCode:    "server_error",
		},
		{
			name:        "top-level code without message",
			event:       `{"type":"error","code":"rate_limit_exceeded"}`,
			wantMessage: "responses stream failed: error (code=rate_limit_exceeded)",
			wantCode:    "rate_limit_exceeded",
		},
	}

	for _, tc := range tests {
		for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI} {
			t.Run(tc.name+"/"+string(format), func(t *testing.T) {
				_, _, err, _ := relayResponsesEvents(t, format, tc.event)
				require.NotNil(t, err)
				assert.Equal(t, http.StatusBadGateway, err.StatusCode)
				assert.True(t, types.IsSkipRetryError(err))
				assert.Equal(t, tc.wantMessage, err.Error())
				assert.Equal(t, tc.wantCode, string(err.GetErrorCode()))
			})
		}
	}
}

func TestResponsesCustomToolTrailingWhitespaceTrimAllowed(t *testing.T) {
	deltaWithTrailingNewlines := `{"type":"response.custom_tool_call_input.delta","item_id":"ct","delta":"text('测试😀')\n\n"}`
	doneTrimmed := `{"type":"response.custom_tool_call_input.done","item_id":"ct","input":"text('测试😀')"}`
	itemDoneTrimmed := `{"type":"response.output_item.done","item":` + customItem + `}`

	// Both native passthrough and Chat conversion should accept trailing whitespace trimmed by upstream snapshots.
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI} {
		t.Run("trimmed_trailing_whitespace/"+string(format), func(t *testing.T) {
			body, usage, err, _ := relayResponsesEvents(t, format, customAdded, deltaWithTrailingNewlines, doneTrimmed, itemDoneTrimmed, customTerminal)
			require.Nil(t, err)
			require.NotNil(t, usage)
			assert.Positive(t, usage.CompletionTokens)
			if format == types.RelayFormatOpenAIResponses {
				assert.Contains(t, body, "response.completed")
			} else {
				assert.Contains(t, body, `"finish_reason":"tool_calls"`)
				assert.Contains(t, body, "[DONE]")
			}
		})
	}

	// Trailing whitespace trim should not invoke the passthrough mismatch callback,
	// whereas non-whitespace suffix truncation still triggers it.
	var mismatchEvents []string
	calls := responsesCalls{
		onInputMismatch: func(eventType, kind string, index int, received, snapshot string) {
			mismatchEvents = append(mismatchEvents, eventType)
		},
	}
	for _, raw := range []string{customAdded, deltaWithTrailingNewlines, doneTrimmed} {
		var evt dto.ResponsesStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(raw, &evt))
		_, err := calls.observe(&evt)
		require.NoError(t, err)
	}
	assert.Empty(t, mismatchEvents)

	nonWSDiffDelta := `{"type":"response.custom_tool_call_input.delta","item_id":"ct2","delta":"text('a')\n/"}`
	nonWSAdded := strings.NewReplacer(`"ct"`, `"ct2"`, `"call_id":"a"`, `"call_id":"b"`).Replace(customAdded)
	nonWSDone := `{"type":"response.custom_tool_call_input.done","item_id":"ct2","input":"text('a')"}`
	for _, raw := range []string{nonWSAdded, nonWSDiffDelta, nonWSDone} {
		var evt dto.ResponsesStreamResponse
		require.NoError(t, common.UnmarshalJsonStr(raw, &evt))
		_, err := calls.observe(&evt)
		require.NoError(t, err)
	}
	assert.Equal(t, []string{"response.custom_tool_call_input.done"}, mismatchEvents)

	// Chat conversion still rejects non-whitespace suffix mismatch.
	_, _, chatErr, _ := relayResponsesEvents(t, types.RelayFormatOpenAI, nonWSAdded, nonWSDiffDelta, nonWSDone, completedWithUsage)
	require.NotNil(t, chatErr)
	assert.Contains(t, chatErr.Error(), "Responses tool input mismatch")
}

type notifyMatchWriteRecorder struct {
	*httptest.ResponseRecorder
	needle string
	wrote  chan struct{}
	once   sync.Once
}

func (r *notifyMatchWriteRecorder) Write(p []byte) (int, error) {
	n, err := r.ResponseRecorder.Write(p)
	if n > 0 && (r.needle == "" || strings.Contains(string(p), r.needle)) {
		r.once.Do(func() { close(r.wrote) })
	}
	return n, err
}

func TestResponsesClientGonePromptBillingAndCompletedNormalization(t *testing.T) {
	old := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = old })

	t.Run("client_gone after response.created bills estimated prompt tokens", func(t *testing.T) {
		for _, format := range []types.RelayFormat{types.RelayFormatOpenAIResponses, types.RelayFormatOpenAI} {
			t.Run(string(format), func(t *testing.T) {
				wrote := make(chan struct{})
				rec := &notifyMatchWriteRecorder{
					ResponseRecorder: httptest.NewRecorder(),
					needle:           "response.created",
					wrote:            wrote,
				}
				c, _ := gin.CreateTestContext(rec)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
				info := &relaycommon.RelayInfo{
					IsStream:        true,
					RelayFormat:     format,
					OriginModelName: "gpt-6.3-astra",
					ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
				}
				info.SetEstimatePromptTokens(24)

				pr, pw := io.Pipe()
				go func() {
					_, _ = pw.Write([]byte("data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\",\"model\":\"gpt-6.3-astra\",\"status\":\"in_progress\"}}\n\n"))
					if format == types.RelayFormatOpenAIResponses {
						<-wrote
					} else {
						// Chat conversion does not emit bytes on response.created; push enough
						// harmless events to exceed dataChan's buffer (10) so response.created is processed.
						for i := 0; i < 12; i++ {
							_, _ = pw.Write([]byte("data: {\"type\":\"response.in_progress\",\"response\":{\"id\":\"resp_1\",\"status\":\"in_progress\"}}\n\n"))
						}
					}
					cancel()
					// Keep the upstream pipe open until handler cleanup closes resp.Body on cancellation.
					_, _ = pw.Write([]byte("data: {\"type\":\"response.in_progress\"}\n\n"))
					_ = pw.Close()
				}()

				resp := &http.Response{StatusCode: http.StatusOK, Body: pr}
				var (
					u   *dto.Usage
					err *types.NewAPIError
				)
				if format == types.RelayFormatOpenAIResponses {
					u, err = OaiResponsesStreamHandler(c, info, resp)
				} else {
					u, err = OaiResponsesToChatStreamHandler(c, info, resp)
				}
				require.Nil(t, err)
				require.NotNil(t, u)
				assert.Equal(t, 24, u.PromptTokens)
				assert.Zero(t, u.CompletionTokens)
				assert.Equal(t, 24, u.TotalTokens)
				require.NotNil(t, info.StreamStatus)
				assert.Equal(t, relaycommon.StreamEndReasonClientGone, info.StreamStatus.EndReason)
			})
		}
	})

	t.Run("disconnect right after response.completed normalizes to done", func(t *testing.T) {
		wrote := make(chan struct{})
		rec := &notifyMatchWriteRecorder{
			ResponseRecorder: httptest.NewRecorder(),
			needle:           "response.completed",
			wrote:            wrote,
		}
		c, _ := gin.CreateTestContext(rec)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
		info := &relaycommon.RelayInfo{
			IsStream:        true,
			RelayFormat:     types.RelayFormatOpenAIResponses,
			OriginModelName: "gpt-6.3-astra",
			ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gpt-6.3-astra"},
		}
		info.SetEstimatePromptTokens(24)

		pr, pw := io.Pipe()
		go func() {
			_, _ = pw.Write([]byte("data: " + completedWithUsage + "\n\n"))
			<-wrote
			cancel()
			// Block without sending [DONE] or EOF so the stream exits via client cancellation,
			// exercising NormalizeCompletedClientGone once handler cleanup closes resp.Body.
			_, _ = pw.Write([]byte(": keep-open\n\n"))
			_ = pw.Close()
		}()

		resp := &http.Response{StatusCode: http.StatusOK, Body: pr}
		u, err := OaiResponsesStreamHandler(c, info, resp)
		require.Nil(t, err)
		require.NotNil(t, u)
		assert.Equal(t, 100, u.PromptTokens)
		assert.Equal(t, 5, u.CompletionTokens)
		assert.Equal(t, 105, u.TotalTokens)
		require.NotNil(t, info.StreamStatus)
		assert.Equal(t, relaycommon.StreamEndReasonDone, info.StreamStatus.EndReason)
		assert.Nil(t, info.StreamStatus.EndError)
		assert.True(t, info.StreamStatus.IsNormalEnd())
	})
}
