package openai

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHasOpenAIStreamOutput(t *testing.T) {
	t.Parallel()

	assert.False(t, hasOpenAIStreamOutput(`{"choices":[{"delta":{"role":"assistant","content":""}}]}`))
	assert.False(t, hasOpenAIStreamOutput(`{"choices":[{"delta":{"role":"assistant","content":null,"tool_calls":[]}}]}`))
	assert.False(t, hasOpenAIStreamOutput(`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
	assert.False(t, hasOpenAIStreamOutput(`{invalid}`))

	assert.True(t, hasOpenAIStreamOutput(`{"choices":[{"delta":{"content":"hi"}}]}`))
	assert.True(t, hasOpenAIStreamOutput(`{"choices":[{"delta":{"reasoning_content":"think"}}]}`))
	assert.True(t, hasOpenAIStreamOutput(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1"}]}}]}`))
	assert.True(t, hasOpenAIStreamOutput(`{"choices":[{"text":"completion"}]}`))
}

func TestHasResponsesStreamOutput(t *testing.T) {
	t.Parallel()

	assert.False(t, hasResponsesStreamOutput(`{"type":"response.created","response":{"id":"r1"}}`))
	assert.False(t, hasResponsesStreamOutput(`{"type":"response.in_progress","response":{"id":"r1"}}`))
	assert.False(t, hasResponsesStreamOutput(`{"type":"response.output_item.added","item":{"type":"function_call","arguments":""}}`))
	assert.False(t, hasResponsesStreamOutput(`{"type":"response.output_text.delta","delta":""}`))

	assert.True(t, hasResponsesStreamOutput(`{"type":"response.output_text.delta","delta":"hello"}`))
	assert.True(t, hasResponsesStreamOutput(`{"type":"response.reasoning_summary_text.delta","delta":"plan"}`))
	assert.True(t, hasResponsesStreamOutput(`{"type":"response.custom_tool_call_input.delta","delta":"ls"}`))
	assert.True(t, hasResponsesStreamOutput(`{"type":"response.output_item.done","item":{"type":"function_call","arguments":"{}"}}`))
	assert.True(t, hasResponsesStreamOutput(`{"type":"response.completed","response":{"output":[{"type":"message"}]}}`))
}

func TestObserveResponsesAndChatStreamTiming(t *testing.T) {
	t.Parallel()

	// Responses: reasoning_summary_text.delta sets reasoning; output_text.delta sets output.
	info := &relaycommon.RelayInfo{
		StartTime: time.Now().Add(-time.Second),
		IsStream:  true,
		Timing:    &relaycommon.RequestTiming{},
	}
	info.Timing.MarkUpstreamRequestStart(info.StartTime)
	info.Timing.MarkUpstreamResponseHeaders(info.StartTime)
	attempt := info.Timing.CurrentAttempt()

	observeResponsesStreamTiming(attempt, int64(300*time.Millisecond), &dto.ResponsesStreamResponse{Type: "response.created"})
	assert.False(t, attempt.HasFirstOutput())

	observeResponsesStreamTiming(attempt, int64(400*time.Millisecond), &dto.ResponsesStreamResponse{Type: "response.reasoning_summary_text.delta", Delta: "thinking"})
	assert.False(t, attempt.HasFirstOutput())

	observeResponsesStreamTiming(attempt, int64(600*time.Millisecond), &dto.ResponsesStreamResponse{Type: "response.output_text.delta", Delta: "answer"})
	assert.True(t, attempt.HasFirstOutput())

	// Responses .done events with top-level text/refusal and empty done guard.
	doneInfo := &relaycommon.RelayInfo{
		StartTime: time.Now().Add(-time.Second),
		IsStream:  true,
		Timing:    &relaycommon.RequestTiming{},
	}
	doneInfo.Timing.MarkUpstreamRequestStart(doneInfo.StartTime)
	doneInfo.Timing.MarkUpstreamResponseHeaders(doneInfo.StartTime)
	doneAttempt := doneInfo.Timing.CurrentAttempt()
	observeResponsesStreamTiming(doneAttempt, int64(300*time.Millisecond), &dto.ResponsesStreamResponse{Type: "response.output_text.done", Text: ""})
	assert.False(t, doneAttempt.HasFirstOutput())
	observeResponsesStreamTiming(doneAttempt, int64(350*time.Millisecond), &dto.ResponsesStreamResponse{Type: "response.reasoning_summary_text.done", Text: "thought"})
	assert.False(t, doneAttempt.HasFirstOutput())
	observeResponsesStreamTiming(doneAttempt, int64(500*time.Millisecond), &dto.ResponsesStreamResponse{Type: "response.refusal.done", Refusal: "cannot"})
	assert.True(t, doneAttempt.HasFirstOutput())

	// Responses terminal snapshot fallback when deltas were skipped.
	termInfo := &relaycommon.RelayInfo{
		StartTime: time.Now().Add(-time.Second),
		IsStream:  true,
		Timing:    &relaycommon.RequestTiming{},
	}
	termInfo.Timing.MarkUpstreamRequestStart(termInfo.StartTime)
	termInfo.Timing.MarkUpstreamResponseHeaders(termInfo.StartTime)
	termAttempt := termInfo.Timing.CurrentAttempt()
	observeResponsesStreamTiming(termAttempt, int64(700*time.Millisecond), &dto.ResponsesStreamResponse{
		Type: "response.completed",
		Response: &dto.OpenAIResponsesResponse{
			Output: []dto.ResponsesOutput{
				{Type: "function_call", Name: "lookup", Arguments: json.RawMessage(`"{}"`)},
			},
		},
	})
	assert.True(t, termAttempt.HasFirstOutput())

	// Chat: reasoning_content sets reasoning; content sets output.
	chatStart := time.Now()
	chatInfo := &relaycommon.RelayInfo{
		StartTime: chatStart,
		IsStream:  true,
		Timing:    &relaycommon.RequestTiming{},
	}
	chatInfo.Timing.MarkUpstreamRequestStart(chatStart)
	chatInfo.Timing.MarkUpstreamResponseHeaders(chatStart)
	chatAttempt := chatInfo.Timing.CurrentAttempt()

	think := "plan"
	ans := "hello"
	time.Sleep(2 * time.Millisecond)
	observeOpenAIChatStreamTiming(chatAttempt, relaycommon.OffsetSinceStart(chatStart), &dto.ChatCompletionsStreamResponse{
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{Delta: dto.ChatCompletionsStreamResponseChoiceDelta{ReasoningContent: &think}},
		},
	}, "")
	assert.False(t, chatAttempt.HasFirstOutput())

	time.Sleep(2 * time.Millisecond)
	observeOpenAIChatStreamTiming(chatAttempt, relaycommon.OffsetSinceStart(chatStart), &dto.ChatCompletionsStreamResponse{
		Choices: []dto.ChatCompletionsStreamResponseChoice{
			{Delta: dto.ChatCompletionsStreamResponseChoiceDelta{Content: &ans}},
		},
	}, "")
	assert.True(t, chatAttempt.HasFirstOutput())

	time.Sleep(2 * time.Millisecond)
	chatInfo.Timing.MarkResponseEnd(chatStart)

	b := chatInfo.Timing.BuildBreakdown(chatStart, time.Time{}, true)
	require.NotNil(t, b)
	assert.True(t, b.HasThinking)
	assert.Greater(t, b.FirstReasoningMs, int64(0))
	assert.Greater(t, b.FirstOutputMs, b.FirstReasoningMs)

	// Converted upstream Chat SSE (e.g. Gemini->Chat via RelayModeGemini) and extended fields.
	convTiming := &relaycommon.RequestTiming{}
	convAttempt := convTiming.CurrentAttempt()
	var sb strings.Builder
	toolCount := 0
	err := processTokenData(convAttempt, int64(250*time.Millisecond), relayconstant.RelayModeGemini,
		`{"choices":[{"delta":{"reasoning_details":[{"text":"step 1"}]}}]}`, &sb, &toolCount)
	require.NoError(t, err)
	assert.False(t, convAttempt.HasFirstOutput())

	err = processTokenData(convAttempt, int64(450*time.Millisecond), relayconstant.RelayModeGemini,
		`{"choices":[{"delta":{"function_call":{"name":"get_weather","arguments":"{}"}}}]}`, &sb, &toolCount)
	require.NoError(t, err)
	assert.True(t, convAttempt.HasFirstOutput())
	assert.Equal(t, "", sb.String())
}
