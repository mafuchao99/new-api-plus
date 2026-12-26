package claude

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestObserveClaudeStreamTiming(t *testing.T) {
	t.Parallel()

	start := time.Now()
	timing := &relaycommon.RequestTiming{}
	timing.MarkExplicitClassifier()
	timing.MarkUpstreamRequestStart(start)
	timing.MarkUpstreamResponseHeaders(start)
	attempt := timing.CurrentAttempt()

	// redacted_thinking is opaque/encrypted, not visible thinking.
	time.Sleep(2 * time.Millisecond)
	observeClaudeStreamTiming(attempt, relaycommon.OffsetSinceStart(start), &dto.ClaudeResponse{
		Type:         "content_block_start",
		ContentBlock: &dto.ClaudeMediaMessage{Type: "redacted_thinking", Data: "opaque"},
	})
	assert.False(t, attempt.HasFirstOutput())
	b := timing.BuildBreakdown(start, time.Time{}, true)
	require.NotNil(t, b)
	assert.False(t, b.HasThinking)

	// thinking_delta marks visible thinking; text block on content_block_start marks visible output.
	thought := "analyzing"
	time.Sleep(2 * time.Millisecond)
	observeClaudeStreamTiming(attempt, relaycommon.OffsetSinceStart(start), &dto.ClaudeResponse{
		Type:  "content_block_delta",
		Delta: &dto.ClaudeMediaMessage{Type: "thinking_delta", Thinking: &thought},
	})
	assert.False(t, attempt.HasFirstOutput())

	initialText := "Answer:"
	time.Sleep(2 * time.Millisecond)
	observeClaudeStreamTiming(attempt, relaycommon.OffsetSinceStart(start), &dto.ClaudeResponse{
		Type:         "content_block_start",
		ContentBlock: &dto.ClaudeMediaMessage{Type: "text", Text: &initialText},
	})
	assert.True(t, attempt.HasFirstOutput())

	time.Sleep(2 * time.Millisecond)
	timing.MarkResponseEnd(start)

	b = timing.BuildBreakdown(start, time.Time{}, true)
	require.NotNil(t, b)
	assert.True(t, b.HasThinking)
	assert.Greater(t, b.FirstReasoningMs, int64(0))
	assert.Greater(t, b.FirstOutputMs, b.FirstReasoningMs)
}
