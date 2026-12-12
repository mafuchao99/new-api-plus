package reasoning

import (
	"strings"

	"github.com/samber/lo"
)

var EffortSuffixes = []string{"-max", "-xhigh", "-high", "-medium", "-low", "-minimal"}

var OpenAIEffortSuffixes = []string{"-high", "-minimal", "-low", "-medium", "-none", "-xhigh"}

var DeepSeekV4EffortSuffixes = []string{"-none", "-max"}

// TrimEffortSuffix -> modelName level(low) exists
func TrimEffortSuffix(modelName string) (string, string, bool) {
	return TrimEffortSuffixWithSuffixes(modelName, EffortSuffixes)
}

func TrimEffortSuffixWithSuffixes(modelName string, suffixes []string) (string, string, bool) {
	suffix, found := lo.Find(suffixes, func(s string) bool {
		return strings.HasSuffix(modelName, s)
	})
	if !found {
		return modelName, "", false
	}
	return strings.TrimSuffix(modelName, suffix), strings.TrimPrefix(suffix, "-"), true
}

func ParseOpenAIReasoningEffortFromModelSuffix(modelName string) (string, string) {
	lowerModel := strings.ToLower(modelName)
	for _, suffix := range OpenAIEffortSuffixes {
		if strings.HasSuffix(lowerModel, suffix) {
			return strings.TrimPrefix(suffix, "-"), modelName[:len(modelName)-len(suffix)]
		}
	}
	// GPT-5.6 and GPT-6.x support -max as a reasoning effort suffix, and GPT-6
	// underscore aliases (e.g. GPT_6.3_ASTRA_MAX, GPT_6.3_ASTRA_NONE) may use '_'
	// as the effort separator. Guard by normalized model family so real model IDs
	// ending with -max or underscores (e.g. gpt-5.1-codex-max, qwen-max,
	// gpt-60-custom-max) are preserved.
	allOpenAIEfforts := []string{"high", "minimal", "low", "medium", "none", "xhigh", "max"}
	for _, effort := range allOpenAIEfforts {
		for _, sep := range []string{"-", "_"} {
			if sep == "-" && effort != "max" {
				continue
			}
			token := sep + effort
			if !strings.HasSuffix(lowerModel, token) {
				continue
			}
			candidate := modelName[:len(modelName)-len(token)]
			normalized := strings.TrimSpace(strings.ToLower(candidate))
			if idx := strings.LastIndexByte(normalized, '/'); idx >= 0 {
				normalized = normalized[idx+1:]
			}
			normalized = strings.ReplaceAll(normalized, "_", "-")
			if hasModelFamilyPrefix(normalized, "gpt-5.6") || hasModelFamilyPrefix(normalized, "gpt-6") {
				return effort, candidate
			}
		}
	}
	return "", modelName
}

func hasModelFamilyPrefix(normalized, prefix string) bool {
	if !strings.HasPrefix(normalized, prefix) {
		return false
	}
	if len(normalized) == len(prefix) {
		return true
	}
	next := normalized[len(prefix)]
	return next == '-' || next == '.'
}

func ParseDeepSeekV4ThinkingSuffix(modelName string) (baseModel string, thinkingType string, effort string, ok bool) {
	baseModel, suffix, ok := TrimEffortSuffixWithSuffixes(modelName, DeepSeekV4EffortSuffixes)
	if !ok || !strings.HasPrefix(baseModel, "deepseek-v4-") {
		return modelName, "", "", false
	}
	switch suffix {
	case "none":
		return baseModel, "disabled", "", true
	case "max":
		return baseModel, "enabled", "max", true
	default:
		return modelName, "", "", false
	}
}
