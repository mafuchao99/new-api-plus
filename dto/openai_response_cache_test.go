package dto_test

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAIUsageParsesNativeCacheWriteTokens(t *testing.T) {
	t.Run("chat completions", func(t *testing.T) {
		var usage dto.Usage
		err := common.Unmarshal([]byte(`{
			"prompt_tokens": 1473,
			"prompt_tokens_details": {"cache_write_tokens": 1470}
		}`), &usage)
		require.NoError(t, err)
		assert.Equal(t, 1470, usage.PromptTokensDetails.CacheWriteTokens)
	})

	t.Run("responses", func(t *testing.T) {
		var response dto.OpenAIResponsesResponse
		err := common.Unmarshal([]byte(`{
			"usage": {
				"input_tokens": 1473,
				"input_tokens_details": {"cache_write_tokens": 1470}
			}
		}`), &response)
		require.NoError(t, err)
		require.NotNil(t, response.Usage)
		require.NotNil(t, response.Usage.InputTokensDetails)
		require.NotNil(t, response.Usage.InputTokensDetails.CacheWriteTokens)
		assert.Equal(t, 1470, *response.Usage.InputTokensDetails.CacheWriteTokens)
	})
}

func TestResponsesOutputUsagePrecedence(t *testing.T) {
	for _, tc := range []struct {
		details string
		want    int
	}{
		{`"completion_tokens_details":{"reasoning_tokens":2}`, 2},
		{`"completion_tokens_details":{"reasoning_tokens":2},"output_tokens_details":{"reasoning_tokens":3}`, 3},
		{`"completion_tokens_details":{"reasoning_tokens":2},"output_tokens_details":{"reasoning_tokens":0}`, 0},
		{`"total_tokens":105`, 0},
	} {
		var wire dto.ResponsesUsage
		require.NoError(t, common.UnmarshalJsonStr(`{"input_tokens":100,"output_tokens":5,`+tc.details+`}`, &wire))
		got := wire.ToUsage()
		assert.Equal(t, tc.want, got.CompletionTokenDetails.ReasoningTokens)
		assert.Equal(t, 105, got.TotalTokens)
	}
}
