package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
)

func TestNormalizeChannelTestEndpointForGeminiDecisions(t *testing.T) {
	mapping := `{"my-classifier":"gemini-decision-2","chained-alias":"my-classifier"}`
	geminiCh := &model.Channel{
		Type:         constant.ChannelTypeGemini,
		ModelMapping: &mapping,
	}
	openaiCh := &model.Channel{
		Type: constant.ChannelTypeOpenAI,
	}

	assert.Equal(t, string(constant.EndpointTypeGeminiDecisions), normalizeChannelTestEndpoint(geminiCh, "gemini-decision-2", ""))
	assert.Equal(t, string(constant.EndpointTypeGeminiDecisions), normalizeChannelTestEndpoint(geminiCh, "gemini-decision-3", ""))
	assert.Equal(t, string(constant.EndpointTypeGeminiDecisions), normalizeChannelTestEndpoint(geminiCh, "my-classifier", ""))
	assert.Equal(t, string(constant.EndpointTypeGeminiDecisions), normalizeChannelTestEndpoint(geminiCh, "chained-alias", ""))
	assert.Equal(t, "", normalizeChannelTestEndpoint(geminiCh, "gemini-2.5-flash", ""))
	assert.Equal(t, "", normalizeChannelTestEndpoint(openaiCh, "gemini-decision-2", ""))
}
