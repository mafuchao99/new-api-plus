package gemini

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	appconstant "github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdaptorGetRequestURLDecisions(t *testing.T) {
	adaptor := &Adaptor{}

	t.Run("default v1beta and trimmed trailing slash", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			RelayMode:       constant.RelayModeGeminiDecisions,
			RelayFormat:     types.RelayFormatGeminiDecisions,
			OriginModelName: "gemini-decision-2",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelBaseUrl:    "https://generativelanguage.googleapis.com/",
				UpstreamModelName: "gemini-decision-2",
			},
		}

		url, err := adaptor.GetRequestURL(info)
		require.NoError(t, err)
		assert.Equal(t, "https://generativelanguage.googleapis.com/v1beta/decisions", url)
	})

	t.Run("respects explicit channel ApiVersion", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			RelayMode:       constant.RelayModeGeminiDecisions,
			RelayFormat:     types.RelayFormatGeminiDecisions,
			OriginModelName: "gemini-decision-2",
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelBaseUrl:    "https://generativelanguage.googleapis.com",
				ApiVersion:        "v1alpha",
				UpstreamModelName: "gemini-decision-2",
			},
		}

		url, err := adaptor.GetRequestURL(info)
		require.NoError(t, err)
		assert.Equal(t, "https://generativelanguage.googleapis.com/v1alpha/decisions", url)
	})
}

func TestNativeGeminiDecisionsHandlerUsageAndPassThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name            string
		body            string
		estimateTokens  int
		usePrice        bool
		request         dto.Request
		wantPrompt      int
		wantCompletion  int
		wantTotal       int
		wantTextTokens  int
		wantAudioTokens int
		wantImageTokens int
		wantCached      int
	}{
		{
			name: "snake_case usage with mixed modalities and cached tokens",
			body: `{
				"answers": {"is_damaged": {"type": "noul", "noul": 0.98, "confidence": 0.99}},
				"usage": {
					"total_input_tokens": 1000,
					"total_cached_tokens": 200,
					"input_tokens_by_modality": [
						{"modality": "text", "tokens": 100},
						{"modality": "audio", "tokens": 100},
						{"modality": "image", "tokens": 800}
					],
					"cached_tokens_by_modality": [
						{"modality": "text", "tokens": 100},
						{"modality": "image", "tokens": 100}
					],
					"total_output_tokens": 0,
					"total_tokens": 1000
				}
			}`,
			estimateTokens:  50,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  100,
			wantAudioTokens: 100,
			wantImageTokens: 700,
			wantCached:      200,
		},
		{
			name: "modality-only snake_case usage derives prompt total from modalities",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"input_tokens_by_modality": [{"modality": "image", "tokens": 1000}]
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantImageTokens: 1000,
		},
		{
			name: "modality-only camelCase usageMetadata derives prompt total from modalities",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usageMetadata": {
					"promptTokensDetails": [{"modality": "IMAGE", "tokenCount": 1000}]
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantImageTokens: 1000,
		},
		{
			name: "explicit zero aggregate clamps modality details to zero",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"total_input_tokens": 0,
					"input_tokens_by_modality": [{"modality": "image", "tokens": 1000}],
					"total_output_tokens": 0,
					"total_tokens": 0
				}
			}`,
			wantPrompt:      0,
			wantCompletion:  0,
			wantTotal:       0,
			wantTextTokens:  0,
			wantImageTokens: 0,
			wantCached:      0,
		},
		{
			name: "cached modality details without aggregate cached total derives cached tokens",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"total_input_tokens": 1000,
					"input_tokens_by_modality": [{"modality": "audio", "tokens": 1000}],
					"cached_tokens_by_modality": [{"modality": "audio", "tokens": 200}],
					"total_output_tokens": 0,
					"total_tokens": 1000
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantAudioTokens: 800,
			wantCached:      200,
		},
		{
			name: "camelCase cached modality details without aggregate cached total derives cached tokens",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usageMetadata": {
					"promptTokenCount": 1000,
					"promptTokensDetails": [{"modality": "AUDIO", "tokenCount": 1000}],
					"cacheTokensDetails": [{"modality": "AUDIO", "tokenCount": 200}],
					"totalTokenCount": 1000
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantAudioTokens: 800,
			wantCached:      200,
		},
		{
			name: "cached and audio modality overlap does not double-count",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"total_input_tokens": 1000,
					"total_cached_tokens": 200,
					"input_tokens_by_modality": [{"modality": "audio", "tokens": 1000}],
					"cached_tokens_by_modality": [{"modality": "audio", "tokens": 200}],
					"total_output_tokens": 0,
					"total_tokens": 1000
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantAudioTokens: 800,
			wantCached:      200,
		},
		{
			name: "cached and image modality overlap does not double-count",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"total_input_tokens": 1000,
					"total_cached_tokens": 200,
					"input_tokens_by_modality": [{"modality": "image", "tokens": 1000}],
					"cached_tokens_by_modality": [{"modality": "image", "tokens": 200}],
					"total_output_tokens": 0,
					"total_tokens": 1000
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantImageTokens: 800,
			wantCached:      200,
		},
		{
			name: "cached and image overlap clamped even without cached_tokens_by_modality",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"total_input_tokens": 1000,
					"total_cached_tokens": 200,
					"input_tokens_by_modality": [{"modality": "image", "tokens": 1000}],
					"total_output_tokens": 0,
					"total_tokens": 1000
				}
			}`,
			wantPrompt:      1000,
			wantCompletion:  0,
			wantTotal:       1000,
			wantTextTokens:  0,
			wantImageTokens: 800,
			wantCached:      200,
		},
		{
			name: "empty usage object falls back like missing usage",
			body: `{"answers":{"q1":{"type":"noul","noul":0.9}},"usage":{}}`,
			usePrice:       true,
			estimateTokens: 0,
			wantPrompt:     1,
			wantCompletion: 0,
			wantTotal:      1,
			wantTextTokens: 1,
		},
		{
			name: "empty usageMetadata object falls back like missing usage",
			body: `{"answers":{"q1":{"type":"noul","noul":0.9}},"usageMetadata":{}}`,
			usePrice:       true,
			estimateTokens: 0,
			wantPrompt:     1,
			wantCompletion: 0,
			wantTotal:      1,
			wantTextTokens: 1,
		},
		{
			name: "image-only modality is not mislabeled as text",
			body: `{
				"answers": {"has_defect": {"type": "noul", "noul": 0.9, "confidence": 0.9}},
				"usage": {
					"total_input_tokens": 500,
					"input_tokens_by_modality": [{"modality": "image", "tokens": 500}],
					"total_output_tokens": 0,
					"total_tokens": 500
				}
			}`,
			wantPrompt:      500,
			wantCompletion:  0,
			wantTotal:       500,
			wantTextTokens:  0,
			wantImageTokens: 500,
		},
		{
			name: "camelCase total-only usage never yields negative completion tokens",
			body: `{
				"answers": {"is_damaged": {"type": "noul", "noul": 0.95, "confidence": 0.96}},
				"usageMetadata": {
					"totalTokenCount": 100
				}
			}`,
			estimateTokens: 150,
			wantPrompt:     100,
			wantCompletion: 0,
			wantTotal:      100,
			wantTextTokens: 100,
		},
		{
			name: "explicit zero usage preserved",
			body: `{
				"answers": {"is_damaged": {"type": "noul", "noul": 0.5, "confidence": 0.1}},
				"usage": {"total_input_tokens": 0, "total_output_tokens": 0, "total_tokens": 0}
			}`,
			estimateTokens: 77,
			wantPrompt:     0,
			wantCompletion: 0,
			wantTotal:      0,
		},
		{
			name:           "estimate fallback when usage omitted",
			body:           `{"answers": {"is_damaged": {"type": "noul", "noul": 0.5, "confidence": 0.1}}}`,
			estimateTokens: 77,
			wantPrompt:     77,
			wantCompletion: 0,
			wantTotal:      77,
			wantTextTokens: 77,
		},
		{
			name:           "fixed-price with missing usage and zero estimate keeps non-zero billable marker",
			body:           `{"answers": {"is_damaged": {"type": "noul", "noul": 0.8, "confidence": 0.9}}}`,
			estimateTokens: 0,
			usePrice:       true,
			request: &dto.GeminiDecisionsRequest{
				Model:     "gemini-decision-2",
				Input:     json.RawMessage(`{"type":"image","data":"AAAA"}`),
				Questions: json.RawMessage(`{}`),
			},
			wantPrompt:     1,
			wantCompletion: 0,
			wantTotal:      1,
			wantTextTokens: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(tc.body)),
			}

			info := &relaycommon.RelayInfo{
				RelayMode:       constant.RelayModeGeminiDecisions,
				RelayFormat:     types.RelayFormatGeminiDecisions,
				OriginModelName: "gemini-decision-2",
				Request:         tc.request,
				PriceData: types.PriceData{
					UsePrice: tc.usePrice,
				},
				ChannelMeta: &relaycommon.ChannelMeta{
					UpstreamModelName: "gemini-decision-2",
				},
			}
			info.SetEstimatePromptTokens(tc.estimateTokens)

			adaptor := &Adaptor{}
			usageAny, apiErr := adaptor.DoResponse(c, resp, info)
			require.Nil(t, apiErr)

			usage, ok := usageAny.(*dto.Usage)
			require.True(t, ok)
			assert.Equal(t, tc.wantPrompt, usage.PromptTokens)
			assert.Equal(t, tc.wantCompletion, usage.CompletionTokens)
			assert.Equal(t, tc.wantTotal, usage.TotalTokens)
			assert.Equal(t, tc.wantTextTokens, usage.PromptTokensDetails.TextTokens)
			assert.Equal(t, tc.wantAudioTokens, usage.PromptTokensDetails.AudioTokens)
			assert.Equal(t, tc.wantImageTokens, usage.PromptTokensDetails.ImageTokens)
			assert.Equal(t, tc.wantCached, usage.PromptTokensDetails.CachedTokens)
			assert.JSONEq(t, tc.body, w.Body.String())
		})
	}
}

func TestNativeGeminiDecisionsHandlerRejectsInvalidAndHandlesBlockedResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("rejects HTTP 200 error envelope", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"quota exceeded"}}`)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}

		usage, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.NotNil(t, apiErr)
		assert.Nil(t, usage)
		assert.Equal(t, types.ErrorCodeBadResponseBody, apiErr.GetErrorCode())
		assert.Empty(t, w.Body.String())
	})

	t.Run("rejects empty object missing answers", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{}`)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}

		usage, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.NotNil(t, apiErr)
		assert.Nil(t, usage)
		assert.Equal(t, types.ErrorCodeBadResponseBody, apiErr.GetErrorCode())
	})

	t.Run("rejects empty prompt_feedback object without answers", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"prompt_feedback":{}}`)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}
		info.SetEstimatePromptTokens(50)

		usage, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.NotNil(t, apiErr)
		assert.Nil(t, usage)
		assert.Equal(t, types.ErrorCodeBadResponseBody, apiErr.GetErrorCode())
	})

	t.Run("rejects whitespace-only empty safety_ratings array without answers", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"prompt_feedback":{"safety_ratings":[   ]}}`)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}

		usage, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.NotNil(t, apiErr)
		assert.Nil(t, usage)
		assert.Equal(t, types.ErrorCodeBadResponseBody, apiErr.GetErrorCode())
	})

	t.Run("blocked response with empty answers object and no usage does not fabricate billing", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		body := `{"answers":{},"prompt_feedback":{"block_reason":"SAFETY"}}`
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			PriceData:   types.PriceData{UsePrice: true},
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}
		info.SetEstimatePromptTokens(50)

		usageAny, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, apiErr)
		usage := usageAny.(*dto.Usage)
		assert.Equal(t, 0, usage.PromptTokens)
		assert.Equal(t, 0, usage.TotalTokens)
		assert.Equal(t, "gemini_block_reason=SAFETY", common.GetContextKeyString(c, appconstant.ContextKeyAdminRejectReason))
	})

	t.Run("blocked response without usage does not fabricate estimated tokens", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		body := `{"prompt_feedback":{"block_reason":"SAFETY"}}`
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			PriceData:   types.PriceData{UsePrice: true},
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}
		info.SetEstimatePromptTokens(50)

		usageAny, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, apiErr)
		usage := usageAny.(*dto.Usage)
		assert.Equal(t, 0, usage.PromptTokens)
		assert.Equal(t, 0, usage.TotalTokens)
		assert.Equal(t, "gemini_block_reason=SAFETY", common.GetContextKeyString(c, appconstant.ContextKeyAdminRejectReason))
	})

	t.Run("handles blocked response with prompt_feedback", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

		body := `{"prompt_feedback":{"block_reason":"SAFETY"},"usage":{"total_input_tokens":42,"total_output_tokens":0,"total_tokens":42}}`
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		info := &relaycommon.RelayInfo{
			RelayMode:   constant.RelayModeGeminiDecisions,
			RelayFormat: types.RelayFormatGeminiDecisions,
			ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-decision-2"},
		}

		usageAny, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
		require.Nil(t, apiErr)
		usage := usageAny.(*dto.Usage)
		assert.Equal(t, 42, usage.PromptTokens)
		assert.Equal(t, "gemini_block_reason=SAFETY", common.GetContextKeyString(c, appconstant.ContextKeyAdminRejectReason))
	})
}

func TestModelListIncludesDecisionModels(t *testing.T) {
	assert.Contains(t, ModelList, "gemini-decision-1")
	assert.Contains(t, ModelList, "gemini-decision-2")
}
