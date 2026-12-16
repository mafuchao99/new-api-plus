package claude

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newClaudeStreamTestContext(t *testing.T, format types.RelayFormat) (*gin.Context, *httptest.ResponseRecorder, *relaycommon.RelayInfo) {
	t.Helper()
	prevTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() {
		constant.StreamingTimeout = prevTimeout
	})
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Set(common.RequestIdKey, "req-claude-stream")
	info := &relaycommon.RelayInfo{
		RelayFormat:     format,
		IsStream:        true,
		OriginModelName: "claude-sonnet-4-20250514",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "claude-sonnet-4-20250514",
		},
	}
	info.SetEstimatePromptTokens(42)
	return c, w, info
}

func makeSSEResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestClaudeStreamHandlerErrorLifecycle(t *testing.T) {
	t.Run("error before first delivered event remains retryable", func(t *testing.T) {
		c, w, info := newClaudeStreamTestContext(t, types.RelayFormatClaude)
		sse := "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n"

		usage, apiErr := ClaudeStreamHandler(c, makeSSEResponse(sse), info)
		require.Nil(t, usage)
		require.NotNil(t, apiErr)
		assert.False(t, types.IsSkipRetryError(apiErr))
		assert.False(t, common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent))
		assert.Empty(t, w.Body.String())
	})

	t.Run("error after message_start with no output skips retry and refunds", func(t *testing.T) {
		c, w, info := newClaudeStreamTestContext(t, types.RelayFormatClaude)
		sse := strings.Join([]string{
			`event: message_start`,
			`data: {"type":"message_start","message":{"id":"msg_1","model":"claude-sonnet-4-20250514","usage":{"input_tokens":100,"output_tokens":0}}}`,
			``,
			`event: error`,
			`data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`,
			``,
			``,
		}, "\n")

		usage, apiErr := ClaudeStreamHandler(c, makeSSEResponse(sse), info)
		require.Nil(t, usage)
		require.NotNil(t, apiErr)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.False(t, common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent))
		assert.Contains(t, w.Body.String(), "event: message_start")
		assert.NotContains(t, w.Body.String(), "event: error")
	})

	t.Run("error after text output forwards error event and bills delivered output", func(t *testing.T) {
		c, w, info := newClaudeStreamTestContext(t, types.RelayFormatClaude)
		sse := strings.Join([]string{
			`event: message_start`,
			`data: {"type":"message_start","message":{"id":"msg_2","model":"claude-sonnet-4-20250514","usage":{"input_tokens":120,"cache_read_input_tokens":30,"output_tokens":0}}}`,
			``,
			`event: content_block_delta`,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial answer delivered"}}`,
			``,
			`event: error`,
			`data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded mid-stream"}}`,
			``,
			``,
		}, "\n")

		usage, apiErr := ClaudeStreamHandler(c, makeSSEResponse(sse), info)
		require.Nil(t, apiErr)
		require.NotNil(t, usage)
		assert.Equal(t, 120, usage.PromptTokens)
		assert.Equal(t, 30, usage.PromptTokensDetails.CachedTokens)
		assert.Greater(t, usage.CompletionTokens, 0)
		assert.True(t, common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent))
		assert.Contains(t, w.Body.String(), "event: error")
		assert.Contains(t, w.Body.String(), "Overloaded mid-stream")
	})

	t.Run("openai format error after tool call bills delivered output and emits openai error", func(t *testing.T) {
		c, w, info := newClaudeStreamTestContext(t, types.RelayFormatOpenAI)
		sse := strings.Join([]string{
			`event: message_start`,
			`data: {"type":"message_start","message":{"id":"msg_3","model":"claude-sonnet-4-20250514","usage":{"input_tokens":0,"cache_read_input_tokens":200,"output_tokens":0}}}`,
			``,
			`event: content_block_start`,
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"search"}}`,
			``,
			`event: error`,
			`data: {"type":"error","error":{"type":"api_error","message":"Upstream died"}}`,
			``,
			``,
		}, "\n")

		usage, apiErr := ClaudeStreamHandler(c, makeSSEResponse(sse), info)
		require.Nil(t, apiErr)
		require.NotNil(t, usage)
		assert.Equal(t, 0, usage.PromptTokens, "fully cached prompt should not overwrite zero input_tokens")
		assert.Equal(t, 200, usage.PromptTokensDetails.CachedTokens)
		assert.Greater(t, usage.CompletionTokens, 0)
		assert.True(t, common.GetContextKeyBool(c, constant.ContextKeyStreamErrorSent))
		assert.Contains(t, w.Body.String(), "Upstream died")
		assert.Contains(t, w.Body.String(), "data: [DONE]")
	})

	t.Run("scanner read error after message_start with no output skips retry and avoids DONE", func(t *testing.T) {
		c, w, info := newClaudeStreamTestContext(t, types.RelayFormatOpenAI)
		pr, pw := io.Pipe()
		go func() {
			_, _ = pw.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_4\",\"model\":\"claude-sonnet-4-20250514\",\"usage\":{\"input_tokens\":50,\"output_tokens\":0}}}\n\n"))
			_ = pw.CloseWithError(errors.New("connection reset by peer"))
		}()
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       pr,
		}

		usage, apiErr := ClaudeStreamHandler(c, resp, info)
		require.Nil(t, usage)
		require.NotNil(t, apiErr)
		assert.True(t, types.IsSkipRetryError(apiErr))
		assert.NotContains(t, w.Body.String(), "data: [DONE]")
	})

	t.Run("empty stream with no_charge_empty_failure skips OpenAI DONE for clean waiver", func(t *testing.T) {
		c, w, info := newClaudeStreamTestContext(t, types.RelayFormatOpenAI)
		info.ChannelSetting.NoChargeEmptyFailure = true
		info.StreamStatus = relaycommon.NewStreamStatus()
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
		info.StreamStatus.MarkNoEvent("", 0)

		stream := NewStream(c, info)
		usage, apiErr := stream.Finish(c, info, nil)
		require.Nil(t, apiErr)
		require.NotNil(t, usage)
		assert.Empty(t, w.Body.String())
	})
}
