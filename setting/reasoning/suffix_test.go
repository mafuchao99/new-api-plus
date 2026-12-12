package reasoning

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseOpenAIReasoningEffortFromModelSuffix(t *testing.T) {
	tests := []struct {
		name       string
		model      string
		wantEffort string
		wantBase   string
	}{
		{
			name:       "gpt-6.3 max suffix",
			model:      "gpt-6.3-astra-max",
			wantEffort: "max",
			wantBase:   "gpt-6.3-astra",
		},
		{
			name:       "gpt-6.3 date snapshot max suffix",
			model:      "gpt-6.3-astra-2026-12-11-max",
			wantEffort: "max",
			wantBase:   "gpt-6.3-astra-2026-12-11",
		},
		{
			name:       "provider prefixed gpt-6.3 max suffix",
			model:      "openai/gpt-6.3-astra-max",
			wantEffort: "max",
			wantBase:   "openai/gpt-6.3-astra",
		},
		{
			name:       "uppercase underscore gpt-6.3 max suffix",
			model:      "GPT_6.3_ASTRA-MAX",
			wantEffort: "max",
			wantBase:   "GPT_6.3_ASTRA",
		},
		{
			name:       "underscore separated gpt-6.3 max suffix",
			model:      "GPT_6.3_ASTRA_MAX",
			wantEffort: "max",
			wantBase:   "GPT_6.3_ASTRA",
		},
		{
			name:       "underscore separated gpt-6.3 none suffix",
			model:      "GPT_6.3_ASTRA_NONE",
			wantEffort: "none",
			wantBase:   "GPT_6.3_ASTRA",
		},
		{
			name:       "underscore date snapshot gpt-6.3 max suffix",
			model:      "GPT_6.3_ASTRA_2026_12_11_MAX",
			wantEffort: "max",
			wantBase:   "GPT_6.3_ASTRA_2026_12_11",
		},
		{
			name:       "gpt-60 custom model preserves -max",
			model:      "gpt-60-custom-max",
			wantEffort: "",
			wantBase:   "gpt-60-custom-max",
		},
		{
			name:       "gpt-60 custom model preserves _max",
			model:      "gpt-60-custom_max",
			wantEffort: "",
			wantBase:   "gpt-60-custom_max",
		},
		{
			name:       "non-gpt underscore model preserves _high",
			model:      "custom_model_high",
			wantEffort: "",
			wantBase:   "custom_model_high",
		},
		{
			name:       "gpt-6.2 xhigh suffix",
			model:      "gpt-6.2-sol-xhigh",
			wantEffort: "xhigh",
			wantBase:   "gpt-6.2-sol",
		},
		{
			name:       "gpt-5.6 max suffix",
			model:      "gpt-5.6-sol-max",
			wantEffort: "max",
			wantBase:   "gpt-5.6-sol",
		},
		{
			name:       "preserve gpt-5.1-codex-max model id",
			model:      "gpt-5.1-codex-max",
			wantEffort: "",
			wantBase:   "gpt-5.1-codex-max",
		},
		{
			name:       "parse effort suffix on gpt-5.1-codex-max",
			model:      "gpt-5.1-codex-max-high",
			wantEffort: "high",
			wantBase:   "gpt-5.1-codex-max",
		},
		{
			name:       "preserve non-gpt max model id",
			model:      "qwen-max",
			wantEffort: "",
			wantBase:   "qwen-max",
		},
		{
			name:       "preserve compact suffix",
			model:      "gpt-6.3-astra-compact",
			wantEffort: "",
			wantBase:   "gpt-6.3-astra-compact",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotEffort, gotBase := ParseOpenAIReasoningEffortFromModelSuffix(tc.model)
			assert.Equal(t, tc.wantEffort, gotEffort)
			assert.Equal(t, tc.wantBase, gotBase)
		})
	}
}
