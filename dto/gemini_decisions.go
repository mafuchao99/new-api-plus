package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// GeminiDecisionsRequest represents a native Gemini Decisions API request
// (POST /v1beta/decisions). Unknown top-level fields are preserved in Extra
// so forward-compatible fields survive model remapping and re-marshaling.
type GeminiDecisionsRequest struct {
	Model     string                     `json:"model"`
	Input     json.RawMessage            `json:"input"`
	Questions json.RawMessage            `json:"questions"`
	Extra     map[string]json.RawMessage `json:"-"`
}

func (r *GeminiDecisionsRequest) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := common.Unmarshal(data, &raw); err != nil {
		return err
	}

	r.Model = ""
	r.Input = nil
	r.Questions = nil
	r.Extra = nil

	if modelRaw, ok := raw["model"]; ok {
		if len(bytes.TrimSpace(modelRaw)) > 0 && !bytes.Equal(bytes.TrimSpace(modelRaw), []byte("null")) {
			if err := common.Unmarshal(modelRaw, &r.Model); err != nil {
				return fmt.Errorf("field model must be a string: %w", err)
			}
		}
		delete(raw, "model")
	}
	if inputRaw, ok := raw["input"]; ok {
		r.Input = inputRaw
		delete(raw, "input")
	}
	if questionsRaw, ok := raw["questions"]; ok {
		r.Questions = questionsRaw
		delete(raw, "questions")
	}
	if len(raw) > 0 {
		r.Extra = raw
	}
	return nil
}

func (r GeminiDecisionsRequest) MarshalJSON() ([]byte, error) {
	out := make(map[string]json.RawMessage, len(r.Extra)+3)
	for k, v := range r.Extra {
		out[k] = v
	}
	if r.Model != "" {
		modelBytes, err := common.Marshal(r.Model)
		if err != nil {
			return nil, err
		}
		out["model"] = modelBytes
	}
	if len(r.Input) > 0 {
		out["input"] = r.Input
	}
	if len(r.Questions) > 0 {
		out["questions"] = r.Questions
	}
	return common.Marshal(out)
}

func (r *GeminiDecisionsRequest) GetTokenCountMeta() *types.TokenCountMeta {
	var textParts []string

	trimmedInput := bytes.TrimSpace(r.Input)
	if len(trimmedInput) > 0 {
		switch trimmedInput[0] {
		case '"':
			var s string
			if err := common.Unmarshal(trimmedInput, &s); err == nil && s != "" {
				textParts = append(textParts, s)
			}
		case '{':
			var block struct {
				Text string `json:"text"`
			}
			if err := common.Unmarshal(trimmedInput, &block); err == nil && block.Text != "" {
				textParts = append(textParts, block.Text)
			}
		case '[':
			var blocks []struct {
				Text string `json:"text"`
			}
			if err := common.Unmarshal(trimmedInput, &blocks); err == nil {
				for _, b := range blocks {
					if b.Text != "" {
						textParts = append(textParts, b.Text)
					}
				}
			}
		}
	}

	if len(r.Questions) > 0 {
		textParts = append(textParts, string(r.Questions))
	}

	return &types.TokenCountMeta{
		CombineText: strings.Join(textParts, "\n"),
	}
}

func (r *GeminiDecisionsRequest) IsStream(c *gin.Context) bool {
	return false
}

func (r *GeminiDecisionsRequest) SetModelName(modelName string) {
	if modelName != "" {
		r.Model = modelName
	}
}

type GeminiDecisionsModalityTokens struct {
	Modality string `json:"modality,omitempty"`
	Tokens   int    `json:"tokens,omitempty"`
}

type GeminiDecisionsUsage struct {
	TotalInputTokens       *int                            `json:"total_input_tokens,omitempty"`
	InitialInputTokens     *int                            `json:"initial_input_tokens,omitempty"`
	TotalCachedTokens      *int                            `json:"total_cached_tokens,omitempty"`
	TotalOutputTokens      *int                            `json:"total_output_tokens,omitempty"`
	TotalTokens            *int                            `json:"total_tokens,omitempty"`
	InputTokensByModality  []GeminiDecisionsModalityTokens `json:"input_tokens_by_modality,omitempty"`
	CachedTokensByModality []GeminiDecisionsModalityTokens `json:"cached_tokens_by_modality,omitempty"`
}

func (u *GeminiDecisionsUsage) HasCounts() bool {
	if u == nil {
		return false
	}
	if u.TotalInputTokens != nil ||
		u.InitialInputTokens != nil ||
		u.TotalOutputTokens != nil ||
		u.TotalTokens != nil {
		return true
	}
	for _, d := range u.InputTokensByModality {
		if d.Tokens > 0 {
			return true
		}
	}
	return false
}

type GeminiDecisionsUsageMetadata struct {
	PromptTokenCount           *int                 `json:"promptTokenCount,omitempty"`
	ToolUsePromptTokenCount    *int                 `json:"toolUsePromptTokenCount,omitempty"`
	CandidatesTokenCount       *int                 `json:"candidatesTokenCount,omitempty"`
	ThoughtsTokenCount         *int                 `json:"thoughtsTokenCount,omitempty"`
	TotalTokenCount            *int                 `json:"totalTokenCount,omitempty"`
	CachedContentTokenCount    *int                 `json:"cachedContentTokenCount,omitempty"`
	PromptTokensDetails        []GeminiPromptTokensDetails `json:"promptTokensDetails,omitempty"`
	ToolUsePromptTokensDetails []GeminiPromptTokensDetails `json:"toolUsePromptTokensDetails,omitempty"`
	CacheTokensDetails         []GeminiPromptTokensDetails `json:"cacheTokensDetails,omitempty"`
}

func (m *GeminiDecisionsUsageMetadata) HasCounts() bool {
	if m == nil {
		return false
	}
	if m.PromptTokenCount != nil ||
		m.ToolUsePromptTokenCount != nil ||
		m.CandidatesTokenCount != nil ||
		m.ThoughtsTokenCount != nil ||
		m.TotalTokenCount != nil {
		return true
	}
	for _, d := range m.PromptTokensDetails {
		if d.TokenCount > 0 {
			return true
		}
	}
	for _, d := range m.ToolUsePromptTokensDetails {
		if d.TokenCount > 0 {
			return true
		}
	}
	return false
}

type GeminiDecisionsPromptFeedback struct {
	BlockReason        *string         `json:"blockReason,omitempty"`
	BlockReasonSnake   *string         `json:"block_reason,omitempty"`
	SafetyRatings      json.RawMessage `json:"safetyRatings,omitempty"`
	SafetyRatingsSnake json.RawMessage `json:"safety_ratings,omitempty"`
}

func (f *GeminiDecisionsPromptFeedback) GetBlockReason() string {
	if f == nil {
		return ""
	}
	if f.BlockReasonSnake != nil && *f.BlockReasonSnake != "" {
		return *f.BlockReasonSnake
	}
	if f.BlockReason != nil && *f.BlockReason != "" {
		return *f.BlockReason
	}
	return ""
}

func (f *GeminiDecisionsPromptFeedback) IsMeaningful() bool {
	if f == nil {
		return false
	}
	if f.GetBlockReason() != "" {
		return true
	}
	for _, raw := range []json.RawMessage{f.SafetyRatingsSnake, f.SafetyRatings} {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) > 0 && trimmed[0] == '[' && gjson.GetBytes(trimmed, "#").Int() > 0 {
			return true
		}
	}
	return false
}

type GeminiDecisionsResponse struct {
	Error               json.RawMessage                `json:"error,omitempty"`
	PromptFeedback      *GeminiDecisionsPromptFeedback `json:"promptFeedback,omitempty"`
	PromptFeedbackSnake *GeminiDecisionsPromptFeedback `json:"prompt_feedback,omitempty"`
	Usage               *GeminiDecisionsUsage          `json:"usage,omitempty"`
	UsageMetadata       *GeminiDecisionsUsageMetadata  `json:"usageMetadata,omitempty"`
}
