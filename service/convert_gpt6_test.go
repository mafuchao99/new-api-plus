package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeToOpenAIMultiTurnMixedTextAndToolUse(t *testing.T) {
	maxTokens := uint(200)
	claudeReq := dto.ClaudeRequest{
		Model:     "gpt-6.3-astra",
		MaxTokens: &maxTokens,
		Messages: []dto.ClaudeMessage{
			{Role: "user", Content: "hi"},
			{
				Role: "assistant",
				Content: []any{
					map[string]any{"type": "text", "text": "calling ping"},
					map[string]any{"type": "tool_use", "id": "call_1", "name": "ping", "input": map[string]any{}},
				},
			},
			{
				Role: "user",
				Content: []any{
					map[string]any{"type": "tool_result", "tool_use_id": "call_1", "content": "pong"},
				},
			},
		},
		Tools: []any{map[string]any{"name": "ping", "input_schema": map[string]any{"type": "object"}}},
	}

	info := &relaycommon.RelayInfo{
		OriginModelName: "gpt-6.3-astra",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenAI,
			UpstreamModelName: "gpt-6.3-astra",
		},
	}

	chatReq, err := ClaudeToOpenAIRequest(claudeReq, info)
	require.NoError(t, err)
	respReq, err := ChatCompletionsRequestToResponsesRequest(chatReq)
	require.NoError(t, err)

	var inputItems []map[string]any
	require.NoError(t, common.Unmarshal(respReq.Input, &inputItems))
	require.Len(t, inputItems, 4)

	assert.Equal(t, "user", inputItems[0]["role"])
	assert.Equal(t, "hi", inputItems[0]["content"])

	assert.Equal(t, "assistant", inputItems[1]["role"])
	assert.Equal(t, "calling ping", inputItems[1]["content"])

	assert.Equal(t, "function_call", inputItems[2]["type"])
	assert.Equal(t, "call_1", inputItems[2]["call_id"])
	assert.Equal(t, "ping", inputItems[2]["name"])
	assert.Equal(t, "{}", inputItems[2]["arguments"])

	assert.Equal(t, "function_call_output", inputItems[3]["type"])
	assert.Equal(t, "call_1", inputItems[3]["call_id"])
	assert.Equal(t, "pong", inputItems[3]["output"])
}

func TestBuildClaudeUsageFromOpenAIUsageUsesCacheCreationTotal(t *testing.T) {
	tests := []struct {
		name            string
		details         dto.InputTokenDetails
		wantCacheCreate int
		wantCacheRead   int
		wantEphemeral5m int
	}{
		{
			name:            "native cache_write_tokens only",
			details:         dto.InputTokenDetails{CachedTokens: 4, CacheWriteTokens: 40},
			wantCacheCreate: 40,
			wantCacheRead:   4,
			wantEphemeral5m: 40,
		},
		{
			name:            "legacy cached_creation_tokens only",
			details:         dto.InputTokenDetails{CachedTokens: 4, CachedCreationTokens: 40},
			wantCacheCreate: 40,
			wantCacheRead:   4,
			wantEphemeral5m: 40,
		},
		{
			name:            "both native and legacy deduplicated",
			details:         dto.InputTokenDetails{CachedTokens: 4, CachedCreationTokens: 40, CacheWriteTokens: 40},
			wantCacheCreate: 40,
			wantCacheRead:   4,
			wantEphemeral5m: 40,
		},
		{
			name:            "zero cache write",
			details:         dto.InputTokenDetails{CachedTokens: 4},
			wantCacheCreate: 0,
			wantCacheRead:   4,
			wantEphemeral5m: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := buildClaudeUsageFromOpenAIUsage(&dto.Usage{
				PromptTokens:        100,
				CompletionTokens:    5,
				PromptTokensDetails: tc.details,
			})
			require.NotNil(t, got)
			assert.Equal(t, 100-tc.wantCacheRead-tc.wantCacheCreate, got.InputTokens)
			assert.Equal(t, 5, got.OutputTokens)
			assert.Equal(t, tc.wantCacheRead, got.CacheReadInputTokens)
			assert.Equal(t, tc.wantCacheCreate, got.CacheCreationInputTokens)
			if tc.wantEphemeral5m > 0 {
				require.NotNil(t, got.CacheCreation)
				assert.Equal(t, tc.wantEphemeral5m, got.CacheCreation.Ephemeral5mInputTokens)
			} else {
				assert.Nil(t, got.CacheCreation)
			}
		})
	}
}

func TestMessagesInputAccounting(t *testing.T) {
	for _, tc := range []struct {
		name, semantic    string
		read, write, want int
	}{
		{"no cache", "", 0, 0, 100},
		{"write only", "openai", 0, 40, 60},
		{"overlap", "openai", 80, 40, 0},
		{"already split", "anthropic", 4, 40, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := dto.Usage{PromptTokens: 100, UsageSemantic: tc.semantic, PromptTokensDetails: dto.InputTokenDetails{CachedTokens: tc.read, CacheWriteTokens: tc.write}}
			before := usage
			got := buildClaudeUsageFromOpenAIUsage(&usage)
			require.NotNil(t, got)
			assert.Equal(t, tc.want, got.InputTokens)
			assert.Equal(t, before, usage)
		})
	}
}
