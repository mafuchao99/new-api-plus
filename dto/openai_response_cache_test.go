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

func TestResponsesUsageMergeDetailsAfterCounts(t *testing.T) {
	tests := []struct {
		name           string
		events         []string
		wantPrompt     int
		wantCompletion int
		wantCached     int
		wantCacheWrite int
		wantReasoning  int
	}{
		{
			name: "top level details supplement nested counts",
			events: []string{
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cached_tokens":4}}},"usage":{"input_tokens_details":{"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantCached: 4, wantCacheWrite: 40, wantReasoning: 3,
		},
		{
			name: "follow up same counts fills missing details",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cached_tokens":4}}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantCached: 4, wantCacheWrite: 40, wantReasoning: 3,
		},
		{
			name: "conflicting snapshot does not leak details",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":999,"output_tokens":99,"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantCached: 0, wantCacheWrite: 0, wantReasoning: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var acc dto.ResponsesUsage
			for _, raw := range tc.events {
				var evt dto.ResponsesStreamResponse
				require.NoError(t, common.UnmarshalJsonStr(raw, &evt))
				acc.MergeEvent(&evt)
			}
			got := acc.ToUsage()
			assert.Equal(t, tc.wantPrompt, got.PromptTokens)
			assert.Equal(t, tc.wantCompletion, got.CompletionTokens)
			assert.Equal(t, tc.wantCached, got.PromptTokensDetails.CachedTokens)
			assert.Equal(t, tc.wantCacheWrite, got.PromptTokensDetails.CacheCreationTokensTotal())
			assert.Equal(t, tc.wantReasoning, got.CompletionTokenDetails.ReasoningTokens)
		})
	}
}

func TestResponsesUsageMergeExplicitZeroAndConflicts(t *testing.T) {
	tests := []struct {
		name           string
		events         []string
		wantPrompt     int
		wantCompletion int
		wantTotal      int
		wantCached     int
		wantCacheWrite int
		wantImageIn    int
		wantAudioIn    int
		wantTextIn     int
		wantReasoning  int
		wantAudioOut   int
		wantTextOut    int
		wantImageOut   int
	}{
		{
			name: "follow up total only conflict rejected without leaking cached",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5}}}`,
				`{"type":"response.completed","response":{"usage":{"total_tokens":999,"input_tokens_details":{"cached_tokens":80,"cache_write_tokens":40},"output_tokens_details":{"reasoning_tokens":3}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantTotal: 105,
			wantCached: 0, wantCacheWrite: 0, wantReasoning: 0,
		},
		{
			name: "explicit zero cached preserved across same-total follow up",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":0}}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":80,"cache_write_tokens":40}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantTotal: 105,
			wantCached: 0, wantCacheWrite: 40,
		},
		{
			name: "explicit zero input details preserved across frames and nested wins over outer",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cached_tokens":0,"image_tokens":0,"audio_tokens":0}}},"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cached_tokens":80,"image_tokens":10,"audio_tokens":5,"text_tokens":90}}}`,
				`{"type":"response.completed","response":{"usage":{"total_tokens":105,"input_tokens_details":{"cached_tokens":70,"image_tokens":15,"audio_tokens":6,"text_tokens":50,"cache_write_tokens":40}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantTotal: 105,
			wantCached: 0, wantCacheWrite: 40, wantImageIn: 0, wantAudioIn: 0, wantTextIn: 90,
		},
		{
			name: "output details merge field by field while preserving explicit zero",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5,"output_tokens_details":{"reasoning_tokens":3,"audio_tokens":0}}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"output_tokens_details":{"reasoning_tokens":99,"audio_tokens":2,"text_tokens":2,"image_tokens":1}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantTotal: 105,
			wantReasoning: 3, wantAudioOut: 0, wantTextOut: 2, wantImageOut: 1,
		},
		{
			name: "same frame output_tokens_details explicit zero beats completion_tokens_details while filling missing fields",
			events: []string{
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"output_tokens_details":{"reasoning_tokens":0},"completion_tokens_details":{"reasoning_tokens":3,"audio_tokens":2}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantTotal: 105,
			wantReasoning: 0, wantAudioOut: 2,
		},
		{
			name: "explicit zero cache write not overwritten by later alias",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cache_write_tokens":0}}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"cache_creation_input_tokens":40,"input_tokens_details":{"cached_tokens":4,"cached_creation_tokens":40}}}}`,
			},
			wantPrompt: 100, wantCompletion: 5, wantTotal: 105,
			wantCached: 4, wantCacheWrite: 0,
		},
		{
			name: "total then conflicting split rejected",
			events: []string{
				`{"type":"response.done","response":{"usage":{"total_tokens":105}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":10,"input_tokens_details":{"cached_tokens":4}}}}`,
			},
			wantPrompt: 0, wantCompletion: 0, wantTotal: 105,
			wantCached: 0,
		},
		{
			name: "input then smaller total rejected",
			events: []string{
				`{"type":"response.done","response":{"usage":{"input_tokens":100}}}`,
				`{"type":"response.completed","response":{"usage":{"total_tokens":50,"input_tokens_details":{"cached_tokens":4}}}}`,
			},
			wantPrompt: 100, wantCompletion: 0, wantTotal: 100,
			wantCached: 0,
		},
		{
			name: "explicit zero total not overwritten by non-zero follow up",
			events: []string{
				`{"type":"response.done","response":{"usage":{"total_tokens":0}}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":100,"output_tokens":5,"input_tokens_details":{"cached_tokens":4}}}}`,
			},
			wantPrompt: 0, wantCompletion: 0, wantTotal: 0,
			wantCached: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var acc dto.ResponsesUsage
			for _, raw := range tc.events {
				var evt dto.ResponsesStreamResponse
				require.NoError(t, common.UnmarshalJsonStr(raw, &evt))
				acc.MergeEvent(&evt)
			}
			got := acc.ToUsage()
			assert.Equal(t, tc.wantPrompt, got.PromptTokens)
			assert.Equal(t, tc.wantCompletion, got.CompletionTokens)
			assert.Equal(t, tc.wantTotal, got.TotalTokens)
			assert.Equal(t, tc.wantCached, got.PromptTokensDetails.CachedTokens)
			assert.Equal(t, tc.wantCacheWrite, got.PromptTokensDetails.CacheCreationTokensTotal())
			assert.Equal(t, tc.wantImageIn, got.PromptTokensDetails.ImageTokens)
			assert.Equal(t, tc.wantAudioIn, got.PromptTokensDetails.AudioTokens)
			assert.Equal(t, tc.wantTextIn, got.PromptTokensDetails.TextTokens)
			assert.Equal(t, tc.wantReasoning, got.CompletionTokenDetails.ReasoningTokens)
			assert.Equal(t, tc.wantAudioOut, got.CompletionTokenDetails.AudioTokens)
			assert.Equal(t, tc.wantTextOut, got.CompletionTokenDetails.TextTokens)
			assert.Equal(t, tc.wantImageOut, got.CompletionTokenDetails.ImageTokens)
		})
	}
}

func TestResponsesUsageHasCountsAndFallback(t *testing.T) {
	t.Run("HasCounts completeness", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			raw  string
			want bool
		}{
			{"empty", `{}`, false},
			{"total only positive", `{"total_tokens":105}`, false},
			{"total only zero", `{"total_tokens":0}`, true},
			{"input only", `{"input_tokens":100}`, false},
			{"input zero only", `{"input_tokens":0}`, false},
			{"output only", `{"output_tokens":5}`, false},
			{"output zero only", `{"output_tokens":0}`, false},
			{"input and output", `{"input_tokens":100,"output_tokens":5}`, true},
			{"explicit zero both", `{"input_tokens":0,"output_tokens":0}`, true},
			{"input and total", `{"input_tokens":100,"total_tokens":105}`, true},
			{"output and total", `{"output_tokens":5,"total_tokens":105}`, true},
			{"input zero and total zero", `{"input_tokens":0,"total_tokens":0}`, true},
			{"input exceeds total", `{"input_tokens":100,"total_tokens":0}`, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var u dto.ResponsesUsage
				require.NoError(t, common.UnmarshalJsonStr(tc.raw, &u))
				assert.Equal(t, tc.want, u.HasCounts())
			})
		}
		var nilUsage *dto.ResponsesUsage
		assert.False(t, nilUsage.HasCounts())
	})

	t.Run("ToUsageWithFallback", func(t *testing.T) {
		tests := []struct {
			name           string
			raw            string
			estPrompt      int
			estCompletion  int
			wantFallback   bool
			wantPrompt     int
			wantCompletion int
			wantTotal      int
			wantCached     int
			wantReasoning  int
		}{
			{
				name:           "total only with both estimates splits proportionally",
				raw:            `{"total_tokens":105,"input_tokens_details":{"cached_tokens":4},"output_tokens_details":{"reasoning_tokens":3}}`,
				estPrompt:      100,
				estCompletion:  5,
				wantFallback:   true,
				wantPrompt:     100,
				wantCompletion: 5,
				wantTotal:      105,
				wantCached:     4,
				wantReasoning:  3,
			},
			{
				name:           "total only respects detail floors",
				raw:            `{"total_tokens":105,"input_tokens_details":{"cached_tokens":90},"output_tokens_details":{"reasoning_tokens":10}}`,
				estPrompt:      20,
				estCompletion:  20,
				wantFallback:   true,
				wantPrompt:     90,
				wantCompletion: 15,
				wantTotal:      105,
				wantCached:     90,
				wantReasoning:  10,
			},
			{
				name:           "total only with only prompt estimate",
				raw:            `{"total_tokens":105}`,
				estPrompt:      80,
				estCompletion:  0,
				wantFallback:   true,
				wantPrompt:     80,
				wantCompletion: 25,
				wantTotal:      105,
			},
			{
				name:           "total only with only completion estimate",
				raw:            `{"total_tokens":105}`,
				estPrompt:      0,
				estCompletion:  12,
				wantFallback:   true,
				wantPrompt:     93,
				wantCompletion: 12,
				wantTotal:      105,
			},
			{
				name:           "total only with neither estimate",
				raw:            `{"total_tokens":105}`,
				estPrompt:      0,
				estCompletion:  0,
				wantFallback:   true,
				wantPrompt:     105,
				wantCompletion: 0,
				wantTotal:      105,
			},
			{
				name:           "input plus total deduces exact output without fallback",
				raw:            `{"input_tokens":100,"total_tokens":105}`,
				estPrompt:      24,
				estCompletion:  30,
				wantFallback:   false,
				wantPrompt:     100,
				wantCompletion: 5,
				wantTotal:      105,
			},
			{
				name:           "output plus total deduces exact input without fallback",
				raw:            `{"output_tokens":5,"total_tokens":105}`,
				estPrompt:      24,
				estCompletion:  30,
				wantFallback:   false,
				wantPrompt:     100,
				wantCompletion: 5,
				wantTotal:      105,
			},
			{
				name:           "input only estimates completion",
				raw:            `{"input_tokens":100,"input_tokens_details":{"cached_tokens":4}}`,
				estPrompt:      24,
				estCompletion:  7,
				wantFallback:   true,
				wantPrompt:     100,
				wantCompletion: 7,
				wantTotal:      107,
				wantCached:     4,
			},
			{
				name:           "explicit zero input only preserves zero and estimates completion",
				raw:            `{"input_tokens":0}`,
				estPrompt:      24,
				estCompletion:  7,
				wantFallback:   true,
				wantPrompt:     0,
				wantCompletion: 7,
				wantTotal:      7,
			},
			{
				name:           "output only estimates prompt",
				raw:            `{"output_tokens":5,"output_tokens_details":{"reasoning_tokens":3}}`,
				estPrompt:      24,
				estCompletion:  12,
				wantFallback:   true,
				wantPrompt:     24,
				wantCompletion: 5,
				wantTotal:      29,
				wantReasoning:  3,
			},
			{
				name:           "explicit zero output only preserves zero and estimates prompt",
				raw:            `{"output_tokens":0}`,
				estPrompt:      24,
				estCompletion:  12,
				wantFallback:   true,
				wantPrompt:     24,
				wantCompletion: 0,
				wantTotal:      24,
			},
			{
				name:           "explicit zero both does not estimate",
				raw:            `{"input_tokens":0,"output_tokens":0}`,
				estPrompt:      24,
				estCompletion:  12,
				wantFallback:   false,
				wantPrompt:     0,
				wantCompletion: 0,
				wantTotal:      0,
			},
			{
				name:           "explicit total zero does not estimate",
				raw:            `{"total_tokens":0}`,
				estPrompt:      24,
				estCompletion:  12,
				wantFallback:   false,
				wantPrompt:     0,
				wantCompletion: 0,
				wantTotal:      0,
			},
			{
				name:           "empty object estimates both while keeping details",
				raw:            `{"input_tokens_details":{"cached_tokens":4},"output_tokens_details":{"reasoning_tokens":3}}`,
				estPrompt:      24,
				estCompletion:  7,
				wantFallback:   true,
				wantPrompt:     24,
				wantCompletion: 7,
				wantTotal:      31,
				wantCached:     4,
				wantReasoning:  3,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var wire dto.ResponsesUsage
				require.NoError(t, common.UnmarshalJsonStr(tc.raw, &wire))
				got, usedFallback := wire.ToUsageWithFallback(tc.estPrompt, tc.estCompletion)
				assert.Equal(t, tc.wantFallback, usedFallback)
				assert.Equal(t, tc.wantPrompt, got.PromptTokens)
				assert.Equal(t, tc.wantCompletion, got.CompletionTokens)
				assert.Equal(t, tc.wantTotal, got.TotalTokens)
				assert.Equal(t, tc.wantPrompt, got.InputTokens)
				assert.Equal(t, tc.wantCompletion, got.OutputTokens)
				assert.GreaterOrEqual(t, got.PromptTokens, 0)
				assert.GreaterOrEqual(t, got.CompletionTokens, 0)
				assert.Equal(t, tc.wantCached, got.PromptTokensDetails.CachedTokens)
				assert.Equal(t, tc.wantReasoning, got.CompletionTokenDetails.ReasoningTokens)
			})
		}
	})
}
