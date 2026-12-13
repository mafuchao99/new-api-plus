package dto

import (
	"cmp"
	"math"
)

// ResponsesUsage preserves wire presence. In particular, {} must not prevent
// a later terminal event from supplying usage, while explicit zeros are final.
type ResponsesUsage struct {
	InputTokens         *int                    `json:"input_tokens,omitempty"`
	OutputTokens        *int                    `json:"output_tokens,omitempty"`
	TotalTokens         *int                    `json:"total_tokens,omitempty"`
	InputTokensDetails  *ResponsesInputDetails  `json:"input_tokens_details,omitempty"`
	OutputTokensDetails *ResponsesOutputDetails `json:"output_tokens_details,omitempty"`

	// Compatibility fields used by upstreams that return Chat-style usage.
	PromptTokens             *int                    `json:"prompt_tokens,omitempty"`
	CompletionTokens         *int                    `json:"completion_tokens,omitempty"`
	PromptTokensDetails      *ResponsesInputDetails  `json:"prompt_tokens_details,omitempty"`
	CompletionTokensDetails  *ResponsesOutputDetails `json:"completion_tokens_details,omitempty"`
	CacheCreationInputTokens *int                    `json:"cache_creation_input_tokens,omitempty"`
	CacheWriteInputTokens    *int                    `json:"cache_write_input_tokens,omitempty"`
	CacheCreationTokens      *int                    `json:"cache_creation_tokens,omitempty"`
	CacheWriteTokens         *int                    `json:"cache_write_tokens,omitempty"`
}

type ResponsesInputDetails struct {
	CachedTokens         *int `json:"cached_tokens,omitempty"`
	CacheWriteTokens     *int `json:"cache_write_tokens,omitempty"`
	CacheCreationTokens  *int `json:"cache_creation_tokens,omitempty"`
	CachedCreationTokens *int `json:"cached_creation_tokens,omitempty"`
	ImageTokens          *int `json:"image_tokens,omitempty"`
	AudioTokens          *int `json:"audio_tokens,omitempty"`
	TextTokens           *int `json:"text_tokens,omitempty"`
}

type ResponsesOutputDetails struct {
	TextTokens      *int `json:"text_tokens,omitempty"`
	AudioTokens     *int `json:"audio_tokens,omitempty"`
	ImageTokens     *int `json:"image_tokens,omitempty"`
	ReasoningTokens *int `json:"reasoning_tokens,omitempty"`
}

func (u *ResponsesUsage) hasExplicitCacheWrite() bool {
	if u == nil {
		return false
	}
	if u.CacheCreationInputTokens != nil || u.CacheWriteInputTokens != nil ||
		u.CacheCreationTokens != nil || u.CacheWriteTokens != nil {
		return true
	}
	if d := u.InputTokensDetails; d != nil {
		return d.CacheWriteTokens != nil || d.CachedCreationTokens != nil || d.CacheCreationTokens != nil
	}
	return false
}

func mergeInputDetails(dst *ResponsesInputDetails, src *ResponsesInputDetails, allowCacheWrite bool) *ResponsesInputDetails {
	if src == nil {
		return dst
	}
	var merged ResponsesInputDetails
	if dst != nil {
		merged = *dst
	}
	merged.CachedTokens = cmp.Or(merged.CachedTokens, src.CachedTokens)
	merged.ImageTokens = cmp.Or(merged.ImageTokens, src.ImageTokens)
	merged.AudioTokens = cmp.Or(merged.AudioTokens, src.AudioTokens)
	merged.TextTokens = cmp.Or(merged.TextTokens, src.TextTokens)
	if allowCacheWrite && merged.CacheWriteTokens == nil && merged.CachedCreationTokens == nil && merged.CacheCreationTokens == nil {
		merged.CacheWriteTokens = src.CacheWriteTokens
		merged.CachedCreationTokens = src.CachedCreationTokens
		merged.CacheCreationTokens = src.CacheCreationTokens
	}
	return &merged
}

func mergeOutputDetails(dst *ResponsesOutputDetails, src *ResponsesOutputDetails) *ResponsesOutputDetails {
	if src == nil {
		return dst
	}
	var merged ResponsesOutputDetails
	if dst != nil {
		merged = *dst
	}
	merged.TextTokens = cmp.Or(merged.TextTokens, src.TextTokens)
	merged.AudioTokens = cmp.Or(merged.AudioTokens, src.AudioTokens)
	merged.ImageTokens = cmp.Or(merged.ImageTokens, src.ImageTokens)
	merged.ReasoningTokens = cmp.Or(merged.ReasoningTokens, src.ReasoningTokens)
	return &merged
}

// merge fills gaps without counting duplicate terminal events twice.
// Within a frame the caller supplies response.usage before event.usage.
func (u *ResponsesUsage) merge(next *ResponsesUsage) {
	if next == nil {
		return
	}
	curInput := cmp.Or(u.InputTokens, u.PromptTokens)
	curOutput := cmp.Or(u.OutputTokens, u.CompletionTokens)
	curTotal := u.TotalTokens

	nextInput := cmp.Or(next.InputTokens, next.PromptTokens)
	nextOutput := cmp.Or(next.OutputTokens, next.CompletionTokens)
	nextTotal := next.TotalTokens

	// Reject directly conflicting counts from duplicate terminal events.
	if (curInput != nil && nextInput != nil && *nextInput != *curInput) ||
		(curOutput != nil && nextOutput != nil && *nextOutput != *curOutput) ||
		(curTotal != nil && nextTotal != nil && *nextTotal != *curTotal) {
		return
	}

	curHasCounts := curInput != nil || curOutput != nil || curTotal != nil
	nextAddsCount := (curInput == nil && nextInput != nil) ||
		(curOutput == nil && nextOutput != nil) ||
		(curTotal == nil && nextTotal != nil)

	candInput := cmp.Or(curInput, nextInput)
	candOutput := cmp.Or(curOutput, nextOutput)
	candTotal := cmp.Or(curTotal, nextTotal)

	// Reject cross-field contradictions when a follow-up frame supplies a count
	// that conflicts with previously accepted counts (e.g. input=100, output=5
	// followed by total=999).
	if curHasCounts && nextAddsCount {
		if candInput != nil && candOutput != nil && candTotal != nil && *candInput+*candOutput != *candTotal {
			return
		}
		if candTotal != nil {
			if candInput != nil && *candInput >= 0 && *candTotal < *candInput {
				return
			}
			if candOutput != nil && *candOutput >= 0 && *candTotal < *candOutput {
				return
			}
		}
	}

	u.InputTokens = candInput
	u.OutputTokens = candOutput
	u.TotalTokens = candTotal

	// First explicit cache-write value (including explicit 0) wins across frames,
	// while a single object retains its within-object alias precedence in ToUsage.
	allowCacheWrite := !u.hasExplicitCacheWrite()
	if allowCacheWrite {
		u.CacheCreationInputTokens = cmp.Or(u.CacheCreationInputTokens, next.CacheCreationInputTokens, next.CacheWriteInputTokens, next.CacheCreationTokens, next.CacheWriteTokens)
	}
	u.OutputTokensDetails = mergeOutputDetails(u.OutputTokensDetails, next.OutputTokensDetails)
	u.OutputTokensDetails = mergeOutputDetails(u.OutputTokensDetails, next.CompletionTokensDetails)
	u.InputTokensDetails = mergeInputDetails(u.InputTokensDetails, next.InputTokensDetails, allowCacheWrite)
	u.InputTokensDetails = mergeInputDetails(u.InputTokensDetails, next.PromptTokensDetails, allowCacheWrite)
}

// HasAnyCount reports whether any wire token count field was supplied.
func (u *ResponsesUsage) HasAnyCount() bool {
	return u != nil && (u.InputTokens != nil || u.OutputTokens != nil || u.TotalTokens != nil || u.PromptTokens != nil || u.CompletionTokens != nil)
}

// HasCounts reports whether both input and output token counts are determined
// from wire fields (explicitly provided, derivable from one side plus a
// consistent total_tokens, or explicit total_tokens <= 0).
func (u *ResponsesUsage) HasCounts() bool {
	if u == nil {
		return false
	}
	in := cmp.Or(u.InputTokens, u.PromptTokens)
	out := cmp.Or(u.OutputTokens, u.CompletionTokens)
	if in != nil && out != nil {
		return true
	}
	if u.TotalTokens != nil {
		if in != nil && *u.TotalTokens >= max(0, *in) {
			return true
		}
		if out != nil && *u.TotalTokens >= max(0, *out) {
			return true
		}
		if in == nil && out == nil && *u.TotalTokens <= 0 {
			return true
		}
	}
	return false
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// ToUsage returns the gateway's inclusive OpenAI counts. Reasoning tokens
// are a breakdown of output tokens, never an additional charge.
func (u *ResponsesUsage) ToUsage() *Usage {
	var counts ResponsesUsage
	counts.merge(u)
	result := &Usage{}
	if counts.InputTokens != nil {
		result.PromptTokens = *counts.InputTokens
	}
	if counts.OutputTokens != nil {
		result.CompletionTokens = *counts.OutputTokens
	}
	result.TotalTokens = result.PromptTokens + result.CompletionTokens
	if counts.TotalTokens != nil && *counts.TotalTokens > 0 {
		result.TotalTokens = *counts.TotalTokens
		if counts.InputTokens == nil && counts.OutputTokens != nil {
			result.PromptTokens = max(0, result.TotalTokens-result.CompletionTokens)
		}
		if counts.OutputTokens == nil && counts.InputTokens != nil {
			result.CompletionTokens = max(0, result.TotalTokens-result.PromptTokens)
		}
	}
	result.InputTokens, result.OutputTokens = result.PromptTokens, result.CompletionTokens
	if od := counts.OutputTokensDetails; od != nil {
		result.CompletionTokenDetails = OutputTokenDetails{
			TextTokens:      derefInt(od.TextTokens),
			AudioTokens:     derefInt(od.AudioTokens),
			ImageTokens:     derefInt(od.ImageTokens),
			ReasoningTokens: derefInt(od.ReasoningTokens),
		}
	}
	if d := counts.InputTokensDetails; d != nil {
		result.PromptTokensDetails = InputTokenDetails{
			CachedTokens: derefInt(d.CachedTokens),
			ImageTokens:  derefInt(d.ImageTokens),
			AudioTokens:  derefInt(d.AudioTokens),
			TextTokens:   derefInt(d.TextTokens),
		}
		if d.CacheWriteTokens != nil {
			result.PromptTokensDetails.CacheWriteTokens = *d.CacheWriteTokens
		}
		if d.CachedCreationTokens != nil {
			result.PromptTokensDetails.CachedCreationTokens = *d.CachedCreationTokens
		}
		// Native and existing legacy counters retain the gateway's max rule.
		// Presence (including explicit zero) takes priority over aliases.
		if d.CacheWriteTokens != nil || d.CachedCreationTokens != nil {
			return result
		}
		if d.CacheCreationTokens != nil {
			counts.CacheCreationInputTokens = d.CacheCreationTokens
		}
	}
	if counts.CacheCreationInputTokens != nil {
		result.PromptTokensDetails.CachedCreationTokens = max(0, *counts.CacheCreationInputTokens)
	}
	return result
}

// ToUsageWithFallback converts wire usage into gateway Usage and fills only
// missing count sides using estPrompt and estCompletion. Explicit zero counts
// and all reported detail breakdowns are preserved. The boolean reports whether
// fallback estimation was applied.
func (u *ResponsesUsage) ToUsageWithFallback(estPrompt, estCompletion int) (*Usage, bool) {
	var counts ResponsesUsage
	counts.merge(u)
	result := counts.ToUsage()
	if counts.HasCounts() {
		return result, false
	}

	estPrompt = max(0, estPrompt)
	estCompletion = max(0, estCompletion)
	minInput := max(0, max(
		result.PromptTokensDetails.CachedTokens,
		result.PromptTokensDetails.CacheCreationTokensTotal(),
		result.PromptTokensDetails.TextTokens+result.PromptTokensDetails.AudioTokens+result.PromptTokensDetails.ImageTokens,
	))
	minOutput := max(0, max(
		result.CompletionTokenDetails.ReasoningTokens,
		result.CompletionTokenDetails.TextTokens+result.CompletionTokenDetails.AudioTokens+result.CompletionTokenDetails.ImageTokens,
	))

	switch {
	case counts.InputTokens == nil && counts.OutputTokens == nil && counts.TotalTokens != nil && *counts.TotalTokens > 0:
		total := *counts.TotalTokens
		var p, c int
		switch {
		case estPrompt > 0 && estCompletion > 0:
			p = int(math.Round(float64(total) * float64(estPrompt) / float64(estPrompt+estCompletion)))
			if total >= 2 {
				p = min(max(p, 1), total-1)
			}
			c = total - p
		case estPrompt > 0:
			p = min(estPrompt, total)
			c = total - p
		case estCompletion > 0:
			c = min(estCompletion, total)
			p = total - c
		default:
			p = total
			c = 0
		}
		if minInput+minOutput <= total {
			if p < minInput {
				p = minInput
				c = total - p
			}
			if c < minOutput {
				c = minOutput
				p = total - c
			}
		}
		result.PromptTokens = p
		result.CompletionTokens = c
		result.TotalTokens = total
	case counts.InputTokens != nil:
		p := max(0, *counts.InputTokens)
		c := max(estCompletion, minOutput)
		result.PromptTokens = p
		result.CompletionTokens = c
		result.TotalTokens = p + c
	case counts.OutputTokens != nil:
		p := max(estPrompt, minInput)
		c := max(0, *counts.OutputTokens)
		result.PromptTokens = p
		result.CompletionTokens = c
		result.TotalTokens = p + c
	default:
		p := max(estPrompt, minInput)
		c := max(estCompletion, minOutput)
		result.PromptTokens = p
		result.CompletionTokens = c
		result.TotalTokens = p + c
	}
	result.InputTokens, result.OutputTokens = result.PromptTokens, result.CompletionTokens
	return result, true
}

func (u *ResponsesUsage) MergeEvent(event *ResponsesStreamResponse) {
	if event.Response != nil {
		u.merge(event.Response.Usage)
	}
	u.merge(event.Usage)
}
