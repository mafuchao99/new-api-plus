package dto

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGPT6ModelIdentityAndBoundaries(t *testing.T) {
	tests := []struct {
		model         string
		wantGPT6      bool
		wantCanonical string
		wantGPT63     bool
	}{
		{model: "gpt-6.3-astra", wantGPT6: true, wantCanonical: "gpt-6.3-astra", wantGPT63: true},
		{model: "gpt-6.3-astra-2026-12-11", wantGPT6: true, wantCanonical: "gpt-6.3-astra", wantGPT63: true},
		{model: "gpt-6.3-astra-2026-12-11-max", wantGPT6: true, wantCanonical: "gpt-6.3-astra", wantGPT63: true},
		{model: "openai/gpt-6.3-astra-max", wantGPT6: true, wantCanonical: "gpt-6.3-astra", wantGPT63: true},
		{model: "GPT_6.3_ASTRA", wantGPT6: true, wantCanonical: "gpt-6.3-astra", wantGPT63: true},
		{model: "gpt-6.3-astra-openai-compact", wantGPT6: true, wantCanonical: "gpt-6.3-astra", wantGPT63: true},
		{model: "gpt-6.2-sol", wantGPT6: true, wantCanonical: "gpt-6.2-sol"},
		{model: "gpt-6.2-astra-high", wantGPT6: true, wantCanonical: "gpt-6.2-astra"},
		{model: "gpt-6.1-sol", wantGPT6: true, wantCanonical: "gpt-6.1-sol"},
		{model: "gpt-6.1-terra", wantGPT6: true, wantCanonical: "gpt-6.1-terra"},
		{model: "gpt-6-sol", wantGPT6: true, wantCanonical: "gpt-6-sol"},
		{model: "gpt-6-luna", wantGPT6: true, wantCanonical: "gpt-6-luna"},
		{model: "gpt-6-astra", wantGPT6: true, wantCanonical: "gpt-6-astra"},
		{model: "gpt-6", wantGPT6: true, wantCanonical: "gpt-6"},
		{model: "gpt-60-custom", wantGPT6: false, wantCanonical: ""},
		{model: "gpt-5.6-sol", wantGPT6: false, wantCanonical: ""},
		{model: "gpt-5.1-codex-max", wantGPT6: false, wantCanonical: ""},
		{model: "qwen-max", wantGPT6: false, wantCanonical: ""},
	}

	for _, tc := range tests {
		t.Run(tc.model, func(t *testing.T) {
			assert.Equal(t, tc.wantGPT6, IsOpenAIGPT6Model(tc.model))
			assert.Equal(t, tc.wantCanonical, CanonicalGPT6Model(tc.model))
			assert.Equal(t, tc.wantGPT63, IsGPT63Model(tc.model))
		})
	}
}

func TestValidateGPT6ReasoningEffort(t *testing.T) {
	tests := []struct {
		name    string
		model   string
		effort  string
		wantErr bool
	}{
		{name: "gpt-6.3 rejects none", model: "gpt-6.3-astra", effort: "none", wantErr: true},
		{name: "gpt-6.3 rejects minimal", model: "gpt-6.3-astra", effort: "minimal", wantErr: true},
		{name: "gpt-6.3 snapshot rejects minimal", model: "gpt-6.3-astra-2026-12-11", effort: "minimal", wantErr: true},
		{name: "gpt-6.3 alias rejects none", model: "openai/GPT_6.3_ASTRA", effort: "none", wantErr: true},
		{name: "gpt-6.3 allows disabled persistent", model: "gpt-6.3-astra", effort: "disabled", wantErr: false},
		{name: "gpt-6.3 allows max", model: "gpt-6.3-astra", effort: "max", wantErr: false},
		{name: "gpt-6.2-sol rejects none", model: "gpt-6.2-sol", effort: "none", wantErr: true},
		{name: "gpt-6.2-astra rejects minimal", model: "gpt-6.2-astra", effort: "minimal", wantErr: true},
		{name: "gpt-6.1-sol rejects none", model: "gpt-6.1-sol", effort: "none", wantErr: true},
		{name: "gpt-6.1-terra allows none", model: "gpt-6.1-terra", effort: "none", wantErr: false},
		{name: "gpt-6.1-terra rejects minimal", model: "gpt-6.1-terra", effort: "minimal", wantErr: true},
		{name: "gpt-6-sol allows none", model: "gpt-6-sol", effort: "none", wantErr: false},
		{name: "gpt-6-luna allows none", model: "gpt-6-luna", effort: "none", wantErr: false},
		{name: "non-gpt6 unaffected", model: "gpt-60-custom", effort: "none", wantErr: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateGPT6ReasoningEffort(tc.model, tc.effort)
			if !tc.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			var apiErr *types.NewAPIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
			assert.True(t, types.IsSkipRetryError(apiErr))
		})
	}
}

func TestRequiresResponsesForToolCalls(t *testing.T) {
	assert.True(t, RequiresResponsesForToolCalls("gpt-6.3-astra", ""))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6.3-astra", "none"))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6.2-sol", "high"))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6.2-astra-2026-11-17", ""))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6.1-sol", ""))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6.1-terra", "none"))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6-sol", "high"))
	assert.True(t, RequiresResponsesForToolCalls("gpt-6-luna", ""))
	assert.False(t, RequiresResponsesForToolCalls("gpt-6-sol", "none"))
	assert.False(t, RequiresResponsesForToolCalls("gpt-6-luna", "none"))
	assert.False(t, RequiresResponsesForToolCalls("gpt-60-custom", "high"))
	assert.False(t, RequiresResponsesForToolCalls("gpt-5.4", "high"))
}

func TestStripGPT6ResponsesLogprobsInclude(t *testing.T) {
	got := StripGPT6ResponsesLogprobsInclude(json.RawMessage(`["message.output_text.logprobs","reasoning.encrypted_content","message.output_text.logprobs"]`))
	assert.JSONEq(t, `["reasoning.encrypted_content"]`, string(got))

	onlyLogprobs := StripGPT6ResponsesLogprobsInclude(json.RawMessage(`["message.output_text.logprobs"]`))
	assert.Nil(t, onlyLogprobs)

	unchanged := StripGPT6ResponsesLogprobsInclude(json.RawMessage(`["reasoning.encrypted_content"]`))
	assert.JSONEq(t, `["reasoning.encrypted_content"]`, string(unchanged))
}

func TestResolveResponsesEffectiveReasoningEffort(t *testing.T) {
	tests := []struct {
		name    string
		req     OpenAIResponsesRequest
		wantRaw string
		wantLog string
	}{
		{
			name: "configuration_update switches low to disabled persistent",
			req: OpenAIResponsesRequest{
				Model:     "gpt-6.3-astra",
				Reasoning: &Reasoning{Effort: "low"},
				Input: json.RawMessage(`[
					{"role":"user","content":"continue"},
					{"type":"configuration_update","reasoning":{"effort":"disabled"}}
				]`),
			},
			wantRaw: "disabled",
			wantLog: "persistent",
		},
		{
			name: "latest valid configuration_update wins over earlier disabled",
			req: OpenAIResponsesRequest{
				Model:     "gpt-6.3-astra",
				Reasoning: &Reasoning{Effort: "low"},
				Input: json.RawMessage(`[
					{"type":"configuration_update","reasoning":{"effort":"disabled"}},
					{"type":"configuration_update","reasoning":{"effort":"high"}}
				]`),
			},
			wantRaw: "high",
			wantLog: "high",
		},
		{
			name: "trailing empty or unknown configuration_update does not shadow active disabled",
			req: OpenAIResponsesRequest{
				Model:     "gpt-6.3-astra",
				Reasoning: &Reasoning{Effort: "low"},
				Input: json.RawMessage(`[
					{"type":"configuration_update","reasoning":{"effort":"disabled"}},
					{"type":"configuration_update"},
					{"type":"configuration_update","reasoning":{"effort":"unknown_mode"}}
				]`),
			},
			wantRaw: "disabled",
			wantLog: "persistent",
		},
		{
			name: "experimental persistent without top-level effort",
			req: OpenAIResponsesRequest{
				Model: "gpt-6.3-astra",
				Reasoning: &Reasoning{
					Summary:      "auto",
					Experimental: json.RawMessage(`{"persistent":{"deadline":"24h"}}`),
				},
			},
			wantRaw: "persistent",
			wantLog: "persistent",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origInput := string(tc.req.Input)
			gotRaw, gotLog := ResolveResponsesEffectiveReasoningEffort(&tc.req)
			assert.Equal(t, tc.wantRaw, gotRaw)
			assert.Equal(t, tc.wantLog, gotLog)
			assert.Equal(t, origInput, string(tc.req.Input), "read-only inspection must not mutate input")
		})
	}
}
