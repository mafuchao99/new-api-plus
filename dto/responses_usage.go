package dto

import "cmp"

// ResponsesUsage preserves wire presence. In particular, {} must not prevent
// a later terminal event from supplying usage, while explicit zeros are final.
type ResponsesUsage struct {
	InputTokens         *int                   `json:"input_tokens,omitempty"`
	OutputTokens        *int                   `json:"output_tokens,omitempty"`
	TotalTokens         *int                   `json:"total_tokens,omitempty"`
	InputTokensDetails  *ResponsesInputDetails `json:"input_tokens_details,omitempty"`
	OutputTokensDetails *OutputTokenDetails    `json:"output_tokens_details,omitempty"`

	// Compatibility fields used by upstreams that return Chat-style usage.
	PromptTokens             *int                   `json:"prompt_tokens,omitempty"`
	CompletionTokens         *int                   `json:"completion_tokens,omitempty"`
	PromptTokensDetails      *ResponsesInputDetails `json:"prompt_tokens_details,omitempty"`
	CompletionTokensDetails  *OutputTokenDetails    `json:"completion_tokens_details,omitempty"`
	CacheCreationInputTokens *int                   `json:"cache_creation_input_tokens,omitempty"`
	CacheWriteInputTokens    *int                   `json:"cache_write_input_tokens,omitempty"`
	CacheCreationTokens      *int                   `json:"cache_creation_tokens,omitempty"`
	CacheWriteTokens         *int                   `json:"cache_write_tokens,omitempty"`
}

type ResponsesInputDetails struct {
	CachedTokens         int  `json:"cached_tokens,omitempty"`
	CacheWriteTokens     *int `json:"cache_write_tokens,omitempty"`
	CacheCreationTokens  *int `json:"cache_creation_tokens,omitempty"`
	CachedCreationTokens *int `json:"cached_creation_tokens,omitempty"`
	ImageTokens          int  `json:"image_tokens,omitempty"`
	AudioTokens          int  `json:"audio_tokens,omitempty"`
	TextTokens           int  `json:"text_tokens,omitempty"`
}

// merge fills gaps without counting duplicate terminal events twice.
// Within a frame the caller supplies response.usage before event.usage.
func (u *ResponsesUsage) merge(next *ResponsesUsage) {
	if next == nil {
		return
	}
	nextInput := cmp.Or(next.InputTokens, next.PromptTokens)
	nextOutput := cmp.Or(next.OutputTokens, next.CompletionTokens)
	if u.InputTokens != nil && u.OutputTokens != nil {
		// Reject conflicting snapshots from duplicate terminal events, while
		// still letting same-count or detail-only objects fill missing breakdowns.
		if (nextInput != nil && *nextInput != *u.InputTokens) ||
			(nextOutput != nil && *nextOutput != *u.OutputTokens) ||
			(u.TotalTokens != nil && next.TotalTokens != nil && *next.TotalTokens != *u.TotalTokens) {
			return
		}
	} else {
		u.InputTokens = cmp.Or(u.InputTokens, nextInput)
		u.OutputTokens = cmp.Or(u.OutputTokens, nextOutput)
		u.TotalTokens = cmp.Or(u.TotalTokens, next.TotalTokens)
	}
	u.CacheCreationInputTokens = cmp.Or(u.CacheCreationInputTokens, next.CacheCreationInputTokens, next.CacheWriteInputTokens, next.CacheCreationTokens, next.CacheWriteTokens)
	u.OutputTokensDetails = cmp.Or(u.OutputTokensDetails, next.OutputTokensDetails, next.CompletionTokensDetails)
	d := cmp.Or(next.InputTokensDetails, next.PromptTokensDetails)
	if u.InputTokensDetails == nil {
		u.InputTokensDetails = d
	} else if d != nil {
		// One event can contain only cache reads and a later one the writes.
		merged := *u.InputTokensDetails
		merged.CachedTokens = cmp.Or(merged.CachedTokens, d.CachedTokens)
		merged.CacheWriteTokens = cmp.Or(merged.CacheWriteTokens, d.CacheWriteTokens)
		merged.CachedCreationTokens = cmp.Or(merged.CachedCreationTokens, d.CachedCreationTokens)
		merged.CacheCreationTokens = cmp.Or(merged.CacheCreationTokens, d.CacheCreationTokens)
		merged.ImageTokens = cmp.Or(merged.ImageTokens, d.ImageTokens)
		merged.AudioTokens = cmp.Or(merged.AudioTokens, d.AudioTokens)
		merged.TextTokens = cmp.Or(merged.TextTokens, d.TextTokens)
		u.InputTokensDetails = &merged
	}
}

func (u *ResponsesUsage) HasCounts() bool {
	return u != nil && (u.InputTokens != nil || u.OutputTokens != nil || u.TotalTokens != nil || u.PromptTokens != nil || u.CompletionTokens != nil)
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
	if counts.OutputTokensDetails != nil {
		result.CompletionTokenDetails = *counts.OutputTokensDetails
	}
	if d := counts.InputTokensDetails; d != nil {
		result.PromptTokensDetails = InputTokenDetails{CachedTokens: d.CachedTokens, ImageTokens: d.ImageTokens, AudioTokens: d.AudioTokens, TextTokens: d.TextTokens}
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

func (u *ResponsesUsage) MergeEvent(event *ResponsesStreamResponse) {
	if event.Response != nil {
		u.merge(event.Response.Usage)
	}
	u.merge(event.Usage)
}
