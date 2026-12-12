package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
)

const responsesLogprobsIncludeItem = "message.output_text.logprobs"

// normalizeGPT6LookupName extracts the model name segment in canonical
// lowercase hyphenated form for capability matching without mutating the
// caller's model string.
func normalizeGPT6LookupName(modelName string) string {
	trimmed := strings.TrimSpace(strings.ToLower(modelName))
	if trimmed == "" {
		return ""
	}
	if idx := strings.LastIndexByte(trimmed, '/'); idx >= 0 {
		trimmed = trimmed[idx+1:]
	}
	return strings.ReplaceAll(trimmed, "_", "-")
}

func hasVersionedPrefix(normalized, prefix string) bool {
	if !strings.HasPrefix(normalized, prefix) {
		return false
	}
	if len(normalized) == len(prefix) {
		return true
	}
	next := normalized[len(prefix)]
	return next == '-' || next == '.'
}

func isYYYYMMDDDateSuffix(suffix string) bool {
	if len(suffix) != 10 || suffix[4] != '-' || suffix[7] != '-' {
		return false
	}
	for i := 0; i < len(suffix); i++ {
		if i == 4 || i == 7 {
			continue
		}
		if suffix[i] < '0' || suffix[i] > '9' {
			return false
		}
	}
	return true
}

func isGPT6EffortToken(token string) bool {
	switch token {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	default:
		return false
	}
}

// IsOpenAIGPT6Model reports whether modelName belongs to the OpenAI GPT-6
// family (e.g. gpt-6, gpt-6.1-sol, gpt-6.2-astra, gpt-6.3-astra,
// openai/gpt-6.3-astra-2026-12-11-max, GPT_6.3_ASTRA), while excluding
// unrelated names like gpt-60-custom.
func IsOpenAIGPT6Model(modelName string) bool {
	return hasVersionedPrefix(normalizeGPT6LookupName(modelName), "gpt-6")
}

// CanonicalGPT6Model resolves known published GPT-6 model spellings (including
// provider prefixes, underscore variants, effort suffixes, compact suffixes,
// and YYYY-MM-DD date snapshots) to their canonical base model ID.
func CanonicalGPT6Model(modelName string) string {
	normalized := normalizeGPT6LookupName(modelName)
	if !hasVersionedPrefix(normalized, "gpt-6") {
		return ""
	}
	normalized = strings.TrimSuffix(normalized, "-openai-compact")
	if idx := strings.LastIndexByte(normalized, '-'); idx > 0 && isGPT6EffortToken(normalized[idx+1:]) {
		normalized = normalized[:idx]
	}
	if n := len(normalized); n > 11 && normalized[n-11] == '-' && isYYYYMMDDDateSuffix(normalized[n-10:]) {
		normalized = normalized[:n-11]
	}
	switch normalized {
	case "gpt-6.3-astra",
		"gpt-6.2-sol", "gpt-6.2-astra",
		"gpt-6.1-sol", "gpt-6.1-terra",
		"gpt-6-sol", "gpt-6-luna", "gpt-6-astra", "gpt-6":
		return normalized
	default:
		return ""
	}
}

// IsGPT63Model reports whether modelName refers to GPT-6.3 Astra.
func IsGPT63Model(modelName string) bool {
	return CanonicalGPT6Model(modelName) == "gpt-6.3-astra"
}

// ValidateGPT6ReasoningEffort rejects reasoning effort values explicitly
// unsupported by the target GPT-6 model with an HTTP 400 non-retryable error.
// Codex CLI's GPT-6.3 persistent wire value ("disabled") is explicitly allowed.
func ValidateGPT6ReasoningEffort(modelName, effort string) error {
	e := strings.ToLower(strings.TrimSpace(effort))
	if e == "" {
		return nil
	}
	base := CanonicalGPT6Model(modelName)
	if base == "" {
		return nil
	}
	switch base {
	case "gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-sol":
		if e == "none" || e == "minimal" {
			return types.NewErrorWithStatusCode(
				fmt.Errorf("%s does not support reasoning effort %q; use low, medium, high, xhigh or max", base, effort),
				types.ErrorCodeInvalidRequest,
				http.StatusBadRequest,
				types.ErrOptionWithSkipRetry(),
			)
		}
	case "gpt-6.1-terra":
		if e == "minimal" {
			return types.NewErrorWithStatusCode(
				fmt.Errorf("%s does not support reasoning effort %q; use none, low, medium, high, xhigh or max", base, effort),
				types.ErrorCodeInvalidRequest,
				http.StatusBadRequest,
				types.ErrOptionWithSkipRetry(),
			)
		}
	}
	return nil
}

// RequiresResponsesForToolCalls reports whether the target GPT-6 model requires
// the OpenAI Responses API when tool definitions are present.
func RequiresResponsesForToolCalls(modelName, reasoningEffort string) bool {
	switch CanonicalGPT6Model(modelName) {
	case "gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-sol", "gpt-6.1-terra":
		return true
	case "gpt-6-sol", "gpt-6-luna":
		return !strings.EqualFold(strings.TrimSpace(reasoningEffort), "none")
	default:
		return false
	}
}

// HasLegacyFunctions reports whether a Chat Completions request carries
// non-empty legacy functions or function_call definitions.
func HasLegacyFunctions(req *GeneralOpenAIRequest) bool {
	if req == nil {
		return false
	}
	if fn := bytes.TrimSpace(req.Functions); len(fn) > 0 && !bytes.Equal(fn, []byte("null")) && !bytes.Equal(fn, []byte("[]")) {
		return true
	}
	if fc := bytes.TrimSpace(req.FunctionCall); len(fc) > 0 && !bytes.Equal(fc, []byte("null")) {
		return true
	}
	return false
}

// HasChatToolDefinitions reports whether a Chat Completions request includes
// any non-empty tools or legacy functions definitions.
func HasChatToolDefinitions(req *GeneralOpenAIRequest) bool {
	if req == nil {
		return false
	}
	if len(req.Tools) > 0 {
		return true
	}
	return HasLegacyFunctions(req)
}

// HasClaudeToolDefinitions reports whether a Claude Messages request includes
// any non-empty tool definitions.
func HasClaudeToolDefinitions(req *ClaudeRequest) bool {
	if req == nil || req.Tools == nil {
		return false
	}
	tools, err := common.Any2Type[[]Tool](req.Tools)
	return err == nil && len(tools) > 0
}

// HasExperimentalPersistent reports whether Reasoning.Experimental contains a
// non-null "persistent" object (GPT-6.3 public Responses API persistent mode).
func (r *Reasoning) HasExperimentalPersistent() bool {
	if r == nil || len(bytes.TrimSpace(r.Experimental)) == 0 {
		return false
	}
	var experimental map[string]json.RawMessage
	if err := common.Unmarshal(r.Experimental, &experimental); err != nil {
		return false
	}
	raw, ok := experimental["persistent"]
	if !ok {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// StripGPT6ResponsesLogprobsInclude removes all "message.output_text.logprobs"
// entries from a Responses API `include` array while preserving other items and
// their order.
func StripGPT6ResponsesLogprobsInclude(include json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(include)) == 0 || common.GetJsonType(include) != "array" {
		return include
	}
	var items []json.RawMessage
	if err := common.Unmarshal(include, &items); err != nil {
		return include
	}
	filtered := make([]json.RawMessage, 0, len(items))
	removed := false
	for _, item := range items {
		var s string
		if err := common.Unmarshal(item, &s); err == nil && s == responsesLogprobsIncludeItem {
			removed = true
			continue
		}
		filtered = append(filtered, item)
	}
	if !removed {
		return include
	}
	if len(filtered) == 0 {
		return nil
	}
	encoded, err := common.Marshal(filtered)
	if err != nil {
		return include
	}
	return encoded
}

// ResolveResponsesEffectiveReasoningEffort inspects a Responses request
// read-only (never modifying input[]) and returns:
//   - rawEffort: the effective wire effort value ("low", "high", "disabled", etc.)
//   - logEffort: the normalized value for usage logging ("persistent" for GPT-6.3
//     persistent mode via either reasoning.experimental.persistent or
//     effort="disabled").
func ResolveResponsesEffectiveReasoningEffort(req *OpenAIResponsesRequest) (rawEffort string, logEffort string) {
	if req == nil {
		return "", ""
	}
	isGPT63 := IsGPT63Model(req.Model)

	if lastUpdate := extractLastConfigurationUpdateEffort(req.Input, isGPT63); lastUpdate != "" {
		if isGPT63 && lastUpdate == "disabled" {
			return lastUpdate, "persistent"
		}
		return lastUpdate, lastUpdate
	}

	if req.Reasoning == nil {
		return "", ""
	}
	if isGPT63 && req.Reasoning.HasExperimentalPersistent() {
		return "persistent", "persistent"
	}
	topEffort := strings.ToLower(strings.TrimSpace(req.Reasoning.Effort))
	if topEffort == "" {
		return "", ""
	}
	if isGPT63 && topEffort == "disabled" {
		return topEffort, "persistent"
	}
	return topEffort, topEffort
}

func extractLastConfigurationUpdateEffort(input json.RawMessage, allowDisabled bool) string {
	trimmed := bytes.TrimSpace(input)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return ""
	}
	if !bytes.Contains(trimmed, []byte("configuration_update")) && !bytes.Contains(trimmed, []byte(`\u`)) {
		return ""
	}
	var items []struct {
		Type      string `json:"type"`
		Reasoning *struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	if err := common.Unmarshal(trimmed, &items); err != nil {
		return ""
	}
	lastEffort := ""
	for _, item := range items {
		if item.Type != "configuration_update" || item.Reasoning == nil {
			continue
		}
		eff := strings.ToLower(strings.TrimSpace(item.Reasoning.Effort))
		if isGPT6EffortToken(eff) || (allowDisabled && eff == "disabled") {
			lastEffort = eff
		}
	}
	return lastEffort
}
