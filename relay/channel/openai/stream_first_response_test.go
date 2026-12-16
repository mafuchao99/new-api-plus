package openai

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
