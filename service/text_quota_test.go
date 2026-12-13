package service

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateTextQuotaSummaryUnifiedForClaudeSemantic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	usage := &dto.Usage{
		PromptTokens:     1000,
		CompletionTokens: 200,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens:         100,
			CachedCreationTokens: 50,
		},
		ClaudeCacheCreation5mTokens: 10,
		ClaudeCacheCreation1hTokens: 20,
	}

	priceData := types.PriceData{
		ModelRatio:           1,
		CompletionRatio:      2,
		CacheRatio:           0.1,
		CacheCreationRatio:   1.25,
		CacheCreation5mRatio: 1.25,
		CacheCreation1hRatio: 2,
		GroupRatioInfo: types.GroupRatioInfo{
			GroupRatio: 1,
		},
	}

	chatRelayInfo := &relaycommon.RelayInfo{
		RelayFormat:             types.RelayFormatOpenAI,
		FinalRequestRelayFormat: types.RelayFormatClaude,
		OriginModelName:         "claude-3-7-sonnet",
		PriceData:               priceData,
		StartTime:               time.Now(),
	}
	messageRelayInfo := &relaycommon.RelayInfo{
		RelayFormat:             types.RelayFormatClaude,
		FinalRequestRelayFormat: types.RelayFormatClaude,
		OriginModelName:         "claude-3-7-sonnet",
		PriceData:               priceData,
		StartTime:               time.Now(),
	}

	chatSummary := calculateTextQuotaSummary(ctx, chatRelayInfo, usage)
	messageSummary := calculateTextQuotaSummary(ctx, messageRelayInfo, usage)

	require.Equal(t, messageSummary.Quota, chatSummary.Quota)
	require.Equal(t, messageSummary.CacheCreationTokens5m, chatSummary.CacheCreationTokens5m)
	require.Equal(t, messageSummary.CacheCreationTokens1h, chatSummary.CacheCreationTokens1h)
	require.True(t, chatSummary.IsClaudeUsageSemantic)
	require.Equal(t, 1488, chatSummary.Quota)
}

func TestCalculateTextQuotaSummaryUsesSplitClaudeCacheCreationRatios(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	relayInfo := &relaycommon.RelayInfo{
		RelayFormat:             types.RelayFormatOpenAI,
		FinalRequestRelayFormat: types.RelayFormatClaude,
		OriginModelName:         "claude-3-7-sonnet",
		PriceData: types.PriceData{
			ModelRatio:           1,
			CompletionRatio:      1,
			CacheRatio:           0,
			CacheCreationRatio:   1,
			CacheCreation5mRatio: 2,
			CacheCreation1hRatio: 3,
			GroupRatioInfo: types.GroupRatioInfo{
				GroupRatio: 1,
			},
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 0,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedCreationTokens: 10,
		},
		ClaudeCacheCreation5mTokens: 2,
		ClaudeCacheCreation1hTokens: 3,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	// 100 + remaining(5)*1 + 2*2 + 3*3 = 118
	require.Equal(t, 118, summary.Quota)
}

func TestCalculateTextQuotaSummaryUsesAnthropicUsageSemanticFromUpstreamUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	relayInfo := &relaycommon.RelayInfo{
		RelayFormat:     types.RelayFormatOpenAI,
		OriginModelName: "claude-3-7-sonnet",
		PriceData: types.PriceData{
			ModelRatio:           1,
			CompletionRatio:      2,
			CacheRatio:           0.1,
			CacheCreationRatio:   1.25,
			CacheCreation5mRatio: 1.25,
			CacheCreation1hRatio: 2,
			GroupRatioInfo: types.GroupRatioInfo{
				GroupRatio: 1,
			},
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     1000,
		CompletionTokens: 200,
		UsageSemantic:    "anthropic",
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens:         100,
			CachedCreationTokens: 50,
		},
		ClaudeCacheCreation5mTokens: 10,
		ClaudeCacheCreation1hTokens: 20,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	require.True(t, summary.IsClaudeUsageSemantic)
	require.Equal(t, "anthropic", summary.UsageSemantic)
	require.Equal(t, 1488, summary.Quota)
}

func TestCacheWriteTokensTotal(t *testing.T) {
	t.Run("split cache creation", func(t *testing.T) {
		summary := textQuotaSummary{
			CacheCreationTokens:   50,
			CacheCreationTokens5m: 10,
			CacheCreationTokens1h: 20,
		}
		require.Equal(t, 50, cacheWriteTokensTotal(summary))
	})

	t.Run("legacy cache creation", func(t *testing.T) {
		summary := textQuotaSummary{CacheCreationTokens: 50}
		require.Equal(t, 50, cacheWriteTokensTotal(summary))
	})

	t.Run("split cache creation without aggregate remainder", func(t *testing.T) {
		summary := textQuotaSummary{
			CacheCreationTokens5m: 10,
			CacheCreationTokens1h: 20,
		}
		require.Equal(t, 30, cacheWriteTokensTotal(summary))
	})
}

func TestCalculateTextQuotaSummaryHandlesLegacyClaudeDerivedOpenAIUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	relayInfo := &relaycommon.RelayInfo{
		RelayFormat:     types.RelayFormatOpenAI,
		OriginModelName: "claude-3-7-sonnet",
		PriceData: types.PriceData{
			ModelRatio:           1,
			CompletionRatio:      5,
			CacheRatio:           0.1,
			CacheCreationRatio:   1.25,
			CacheCreation5mRatio: 1.25,
			CacheCreation1hRatio: 2,
			GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     62,
		CompletionTokens: 95,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 3544,
		},
		ClaudeCacheCreation5mTokens: 586,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	// 62 + 3544*0.1 + 586*1.25 + 95*5 = 1624.9 => 1624
	require.Equal(t, 1624, summary.Quota)
}

func TestCalculateTextQuotaSummarySeparatesOpenRouterCacheReadFromPromptBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "openai/gpt-4.1",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: constant.ChannelTypeOpenRouter,
		},
		PriceData: types.PriceData{
			ModelRatio:         1,
			CompletionRatio:    1,
			CacheRatio:         0.1,
			CacheCreationRatio: 1.25,
			GroupRatioInfo:     types.GroupRatioInfo{GroupRatio: 1},
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     2604,
		CompletionTokens: 383,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 2432,
		},
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	// OpenRouter OpenAI-format display keeps prompt_tokens as total input,
	// but billing still separates normal input from cache read tokens.
	// quota = (2604 - 2432) + 2432*0.1 + 383 = 798.2 => 798
	require.Equal(t, 2604, summary.PromptTokens)
	require.Equal(t, 798, summary.Quota)
}

func TestCalculateTextQuotaSummarySeparatesOpenRouterCacheCreationFromPromptBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "openai/gpt-4.1",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: constant.ChannelTypeOpenRouter,
		},
		PriceData: types.PriceData{
			ModelRatio:         1,
			CompletionRatio:    1,
			CacheCreationRatio: 1.25,
			GroupRatioInfo:     types.GroupRatioInfo{GroupRatio: 1},
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     2604,
		CompletionTokens: 383,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedCreationTokens: 100,
		},
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	// prompt_tokens is still logged as total input, but cache creation is billed separately.
	// quota = (2604 - 100) + 100*1.25 + 383 = 3012
	require.Equal(t, 2604, summary.PromptTokens)
	require.Equal(t, 3012, summary.Quota)
}

func TestCalculateTextQuotaSummaryBillsOpenAICacheWriteTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	relayInfo := &relaycommon.RelayInfo{
		RelayFormat:     types.RelayFormatOpenAI,
		OriginModelName: "gpt-cache-write-test",
		PriceData: types.PriceData{
			ModelRatio:         1,
			CompletionRatio:    2,
			CacheRatio:         0.1,
			CacheCreationRatio: 1.25,
			GroupRatioInfo:     types.GroupRatioInfo{GroupRatio: 1},
		},
		StartTime: time.Now(),
	}

	t.Run("positive uncached remainder", func(t *testing.T) {
		usage := &dto.Usage{
			PromptTokens:     1473,
			CompletionTokens: 19,
			PromptTokensDetails: dto.InputTokenDetails{
				CacheWriteTokens: 1470,
			},
		}

		summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

		require.Equal(t, 1470, summary.CacheCreationTokens)
		// (1473-1470) + 1470*1.25 + 19*2 = 1878.5, rounded to 1879.
		require.Equal(t, 1879, summary.Quota)
	})

	t.Run("overlapping prefix counts clamp uncached remainder", func(t *testing.T) {
		usage := &dto.Usage{
			PromptTokens:     3619,
			CompletionTokens: 36,
			PromptTokensDetails: dto.InputTokenDetails{
				CachedTokens:     2921,
				CacheWriteTokens: 3616,
			},
		}

		summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

		require.Equal(t, 3616, summary.CacheCreationTokens)
		// max(3619-2921-3616, 0) + 2921*0.1 + 3616*1.25 + 36*2 = 4884.1.
		require.Equal(t, 4884, summary.Quota)
	})

	for _, tc := range []struct {
		name, fields string
		write, quota int
	}{
		{"native", `"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":40}`, 40, 116},
		{"legacy", `"input_tokens_details":{"cached_tokens":4,"cached_creation_tokens":40}`, 40, 116},
		{"nested alias", `"input_tokens_details":{"cached_tokens":4,"cache_creation_tokens":40}`, 40, 116},
		{"top level", `"input_tokens_details":{"cached_tokens":4},"cache_creation_input_tokens":40`, 40, 116},
		{"native zero wins", `"input_tokens_details":{"cached_tokens":4,"cache_write_tokens":0,"cache_creation_tokens":40},"cache_creation_input_tokens":40`, 0, 106},
		{"nested wins", `"input_tokens_details":{"cached_tokens":4,"cache_creation_tokens":40},"cache_creation_input_tokens":60`, 40, 116},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var resp dto.OpenAIResponsesResponse
			require.NoError(t, common.UnmarshalJsonStr(`{"model":"gpt-6.3-astra","usage":{"input_tokens":100,"output_tokens":5,`+tc.fields+`}}`, &resp))
			_, usage, err := ResponsesResponseToChatCompletionsResponse(&resp, "chatcmpl_cache_write")
			require.NoError(t, err)
			summary := calculateTextQuotaSummary(ctx, relayInfo, usage)
			assert.Equal(t, tc.write, summary.CacheCreationTokens)
			assert.Equal(t, tc.quota, summary.Quota)
		})
	}

	t.Run("compatible fields use larger non-negative value", func(t *testing.T) {
		details := dto.InputTokenDetails{CachedCreationTokens: 40, CacheWriteTokens: 30}
		require.Equal(t, 40, details.CacheCreationTokensTotal())
		details = dto.InputTokenDetails{CachedCreationTokens: -1, CacheWriteTokens: -2}
		require.Zero(t, details.CacheCreationTokensTotal())
	})
}

func TestCalculateTextQuotaSummaryKeepsPrePRClaudeOpenRouterBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)

	relayInfo := &relaycommon.RelayInfo{
		FinalRequestRelayFormat: types.RelayFormatClaude,
		OriginModelName:         "anthropic/claude-3.7-sonnet",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: constant.ChannelTypeOpenRouter,
		},
		PriceData: types.PriceData{
			ModelRatio:         1,
			CompletionRatio:    1,
			CacheRatio:         0.1,
			CacheCreationRatio: 1.25,
			GroupRatioInfo:     types.GroupRatioInfo{GroupRatio: 1},
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     2604,
		CompletionTokens: 383,
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 2432,
		},
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	// Pre-PR PostClaudeConsumeQuota behavior for OpenRouter:
	// prompt = 2604 - 2432 = 172
	// quota = 172 + 2432*0.1 + 383 = 798.2 => 798
	require.True(t, summary.IsClaudeUsageSemantic)
	require.Equal(t, 172, summary.PromptTokens)
	require.Equal(t, 798, summary.Quota)
}

func TestComposeTieredTextQuotaKeepsToolCallSurcharges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Set("image_generation_call", true)
	ctx.Set("image_generation_call_quality", "low")
	ctx.Set("image_generation_call_size", "1024x1024")

	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "o1",
		PriceData: types.PriceData{
			ModelRatio:      1,
			CompletionRatio: 1,
			GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1},
		},
		ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{
			BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
				dto.BuildInToolWebSearchPreview: &relaycommon.BuildInToolInfo{
					CallCount: 1,
				},
				dto.BuildInToolFileSearch: &relaycommon.BuildInToolInfo{
					CallCount: 2,
				},
			},
		},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:               "tiered_expr",
			GroupRatio:                1,
			EstimatedQuotaBeforeGroup: 1000,
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)
	quota := composeTieredQuota(relayInfo, summary.toolCallSummary, 1000, &billingexpr.TieredResult{
		ActualQuotaBeforeGroup: 1000,
		ActualQuotaAfterGroup:  1000,
	})

	require.Equal(t, int64(13000), summary.ToolCallSurchargeQuota.Round(0).IntPart())
	require.Equal(t, 14000, quota)
}

func TestCalculateTextQuotaSummaryRouteLinePerRequestSkipsToolCallSurcharges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Set("image_generation_call", true)
	ctx.Set("image_generation_call_quality", "low")
	ctx.Set("image_generation_call_size", "1024x1024")

	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "gpt-image-1",
		PriceData: types.PriceData{
			ModelPrice:           0.065,
			UsePrice:             true,
			GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
			RouteLineBillingMode: model.RouteLineBillingModePerRequest,
			RouteLinePrice:       0.065,
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	require.True(t, summary.ToolCallSurchargeQuota.IsZero())
	require.Equal(t, 32500, summary.Quota)
}

func TestComposeTieredTextQuotaFallbackKeepsToolCallSurcharges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Set("claude_web_search_requests", 2)

	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "claude-3-7-sonnet",
		PriceData: types.PriceData{
			ModelRatio:      1,
			CompletionRatio: 1,
			GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1.25},
		},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:               "tiered_expr",
			GroupRatio:                1.25,
			EstimatedQuotaBeforeGroup: 1000,
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)
	quota := composeTieredQuota(relayInfo, summary.toolCallSummary, 1250, nil)

	require.Equal(t, int64(12500), summary.ToolCallSurchargeQuota.Round(0).IntPart())
	require.Equal(t, 13750, quota)
}

func TestComposeTieredTextQuotaErrorFallbackUsesPreConsumedQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Set("claude_web_search_requests", 2)

	relayInfo := &relaycommon.RelayInfo{
		OriginModelName: "claude-3-7-sonnet",
		PriceData: types.PriceData{
			ModelRatio:      1,
			CompletionRatio: 1,
			GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1.25},
		},
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:               "tiered_expr",
			GroupRatio:                1.25,
			EstimatedQuotaBeforeGroup: 1000,
		},
		StartTime: time.Now(),
	}

	usage := &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
	}

	summary := calculateTextQuotaSummary(ctx, relayInfo, usage)

	// tieredResult=nil simulates a settlement error where TryTieredSettle
	// falls back to FinalPreConsumedQuota (2000), which differs from
	// EstimatedQuotaBeforeGroup * GroupRatio (1250).
	preConsumedFallback := 2000
	quota := composeTieredQuota(relayInfo, summary.toolCallSummary, preConsumedFallback, nil)

	require.Equal(t, int64(12500), summary.ToolCallSurchargeQuota.Round(0).IntPart())
	require.Equal(t, 14500, quota)
}

func TestCalculateAudioConsumeQuotaFixedPriceAndMixedUsage(t *testing.T) {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	t.Run("per-request fixed price 0.065 settles 32500 instead of zero", func(t *testing.T) {
		relayInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				UsePrice:             true,
				ModelPrice:           0.065,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
				RouteLineBillingMode: model.RouteLineBillingModePerRequest,
				RouteLinePrice:       0.065,
			},
			StartTime: time.Now(),
		}
		usage := &dto.Usage{
			PromptTokens:     100,
			CompletionTokens: 5,
			TotalTokens:      105,
			CompletionTokenDetails: dto.OutputTokenDetails{
				AudioTokens: 2,
			},
		}
		quota, qInfo, _, tieredOk := calculateAudioConsumeQuota(ctx, relayInfo, usage)
		assert.False(t, tieredOk)
		assert.Equal(t, 0.065, qInfo.ModelPrice)
		assert.Equal(t, 32500, quota)
	})

	t.Run("mixed usage without text_tokens derives text remainder without double counting", func(t *testing.T) {
		relayInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-audio-mix-test",
			PriceData: types.PriceData{
				ModelRatio:           1,
				CompletionRatio:      2,
				AudioRatio:           10,
				AudioCompletionRatio: 2,
				CacheRatio:           1,
				CacheCreationRatio:   1.25,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
			},
			StartTime: time.Now(),
		}
		usage := &dto.Usage{
			PromptTokens:     100,
			CompletionTokens: 5,
			TotalTokens:      105,
			CompletionTokenDetails: dto.OutputTokenDetails{
				AudioTokens: 2,
			},
		}
		// input text = 100, output text = 5-2 = 3 (x2 = 6), output audio = 2 (x10x2 = 40) => 146
		quota, qInfo, _, _ := calculateAudioConsumeQuota(ctx, relayInfo, usage)
		assert.Equal(t, 100, qInfo.InputDetails.TextTokens)
		assert.Equal(t, 3, qInfo.OutputDetails.TextTokens)
		assert.Equal(t, 2, qInfo.OutputDetails.AudioTokens)
		assert.Equal(t, 146, quota)

		// Route-line ratio 2x applied via PriceData.ModelRatio.
		relayInfo.PriceData.ModelRatio = 2
		quota2x, _, _, _ := calculateAudioConsumeQuota(ctx, relayInfo, usage)
		assert.Equal(t, 292, quota2x)
	})

	t.Run("mixed usage with cache read and write avoids double counting", func(t *testing.T) {
		relayInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-audio-cache-test",
			PriceData: types.PriceData{
				ModelRatio:           1,
				CompletionRatio:      2,
				AudioRatio:           10,
				AudioCompletionRatio: 2,
				CacheRatio:           0.1,
				CacheCreationRatio:   1.25,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
			},
			StartTime: time.Now(),
		}
		usage := &dto.Usage{
			PromptTokens:     100,
			CompletionTokens: 5,
			TotalTokens:      105,
			PromptTokensDetails: dto.InputTokenDetails{
				CachedTokens:     4,
				CacheWriteTokens: 40,
			},
			CompletionTokenDetails: dto.OutputTokenDetails{
				AudioTokens: 2,
			},
		}
		// base input = 100 - 4 - 40 = 56; cache read = 0.4; cache write = 50;
		// output text = 3*2 = 6; output audio = 2*10*2 = 40 => 152.4 -> 152
		quota, _, _, _ := calculateAudioConsumeQuota(ctx, relayInfo, usage)
		assert.Equal(t, 152, quota)
	})

	t.Run("explicit text_tokens and pure audio do not double count", func(t *testing.T) {
		relayInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-audio-explicit-test",
			PriceData: types.PriceData{
				ModelRatio:           1,
				CompletionRatio:      2,
				AudioRatio:           10,
				AudioCompletionRatio: 2,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
			},
			StartTime: time.Now(),
		}
		explicit := &dto.Usage{
			PromptTokens:     100,
			CompletionTokens: 5,
			TotalTokens:      105,
			PromptTokensDetails: dto.InputTokenDetails{
				TextTokens:  80,
				AudioTokens: 20,
			},
			CompletionTokenDetails: dto.OutputTokenDetails{
				TextTokens:  3,
				AudioTokens: 2,
			},
		}
		// 80 + 20*10 + 3*2 + 2*10*2 = 80 + 200 + 6 + 40 = 326
		quota, qInfo, _, _ := calculateAudioConsumeQuota(ctx, relayInfo, explicit)
		assert.Equal(t, 80, qInfo.InputDetails.TextTokens)
		assert.Equal(t, 20, qInfo.InputDetails.AudioTokens)
		assert.Equal(t, 3, qInfo.OutputDetails.TextTokens)
		assert.Equal(t, 2, qInfo.OutputDetails.AudioTokens)
		assert.Equal(t, 326, quota)

		pureAudio := &dto.Usage{
			PromptTokens:     20,
			CompletionTokens: 2,
			TotalTokens:      22,
			PromptTokensDetails: dto.InputTokenDetails{
				AudioTokens: 20,
			},
			CompletionTokenDetails: dto.OutputTokenDetails{
				AudioTokens: 2,
			},
		}
		// 20*10 + 2*10*2 = 240
		quotaPure, qInfoPure, _, _ := calculateAudioConsumeQuota(ctx, relayInfo, pureAudio)
		assert.Zero(t, qInfoPure.InputDetails.TextTokens)
		assert.Zero(t, qInfoPure.OutputDetails.TextTokens)
		assert.Equal(t, 240, quotaPure)
	})

	t.Run("tiered expression settles mixed audio usage with ao auto-exclusion", func(t *testing.T) {
		expr := `tier("base", p * 2 + c * 10 + ao * 50)`
		relayInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-audio-expr-test",
			PriceData: types.PriceData{
				GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1},
			},
			TieredBillingSnapshot: &billingexpr.BillingSnapshot{
				BillingMode:               "tiered_expr",
				ExprString:                expr,
				ExprHash:                  billingexpr.ExprHashString(expr),
				GroupRatio:                1,
				QuotaPerUnit:              common.QuotaPerUnit,
				EstimatedQuotaBeforeGroup: 1000,
				EstimatedQuotaAfterGroup:  1000,
			},
			StartTime: time.Now(),
		}
		usage := &dto.Usage{
			PromptTokens:     1000,
			CompletionTokens: 500,
			TotalTokens:      1500,
			CompletionTokenDetails: dto.OutputTokenDetails{
				AudioTokens: 200,
			},
		}
		// p=1000*2=2000, c=(500-200)*10=3000, ao=200*50=10000 => raw 15000 / 1e6 * 500000 = 7500
		quota, _, res, tieredOk := calculateAudioConsumeQuota(ctx, relayInfo, usage)
		require.True(t, tieredOk)
		require.NotNil(t, res)
		assert.Equal(t, 7500, quota)
	})

	t.Run("Responses audio includes actual search calls exactly once except on per-request lines", func(t *testing.T) {
		usage := &dto.Usage{
			PromptTokens: 100, CompletionTokens: 5, TotalTokens: 105,
			CompletionTokenDetails: dto.OutputTokenDetails{AudioTokens: 2},
		}
		info := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1},
				ModelRatio:     2, CompletionRatio: 2, AudioRatio: 3, AudioCompletionRatio: 1,
				RouteLineBillingMode: model.RouteLineBillingModeRatio,
			},
			ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{
				BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
					dto.BuildInToolWebSearchPreview: {CallCount: 1},
					dto.BuildInToolFileSearch:       {CallCount: 1},
				},
			},
		}
		// Input 100 + text output 3*2 + audio output 2*3, plus both searches.
		quota, details, _, _ := calculateAudioConsumeQuota(ctx, info, usage)
		assert.Equal(t, 224+5000+1250, quota)
		other := make(map[string]any)
		details.addToolCallLogInfo(other)
		assert.Equal(t, 1, other["web_search_call_count"])
		assert.Equal(t, 1, other["file_search_call_count"])

		expr := `tier("base",p*2+c*4+ao*6)`
		info.PriceData.RouteLineBillingMode = model.RouteLineBillingModeExpression
		info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{
			BillingMode: "tiered_expr", ExprString: expr, ExprHash: billingexpr.ExprHashString(expr),
			GroupRatio: 1, QuotaPerUnit: common.QuotaPerUnit,
		}
		quota, _, _, tiered := calculateAudioConsumeQuota(ctx, info, usage)
		require.True(t, tiered)
		assert.Equal(t, 112+5000+1250, quota)

		info.TieredBillingSnapshot = nil
		info.PriceData.RouteLineBillingMode = model.RouteLineBillingModePerRequest
		info.PriceData.UsePrice = true
		info.PriceData.ModelPrice = 0.065
		quota, _, _, _ = calculateAudioConsumeQuota(ctx, info, usage)
		assert.Equal(t, 32500, quota)
	})

	t.Run("explicit zero usage settles zero", func(t *testing.T) {
		relayInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				UsePrice:             true,
				ModelPrice:           0.065,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
				RouteLineBillingMode: model.RouteLineBillingModePerRequest,
			},
			StartTime: time.Now(),
		}
		quota, _, _, _ := calculateAudioConsumeQuota(ctx, relayInfo, &dto.Usage{})
		assert.Zero(t, quota)
	})
}

func TestResponsesTotalOnlyAndBuiltInToolBillingParity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("resolved total_tokens=105 settles across ratio, expression and per-request while explicit 0/0 stays 0", func(t *testing.T) {
		var onlyTotal dto.ResponsesUsage
		require.NoError(t, common.UnmarshalJsonStr(`{"total_tokens":105}`, &onlyTotal))
		usage, usedFallback := onlyTotal.ToUsageWithFallback(100, 5)
		require.True(t, usedFallback)
		require.Equal(t, 100, usage.PromptTokens)
		require.Equal(t, 5, usage.CompletionTokens)
		require.Equal(t, 105, usage.TotalTokens)

		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ratioInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				ModelRatio:      2,
				CompletionRatio: 2,
				GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1},
			},
			StartTime: time.Now(),
		}
		assert.Equal(t, 220, calculateTextQuotaSummary(ctx, ratioInfo, usage).Quota)

		perReqInfo := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				UsePrice:             true,
				ModelPrice:           0.065,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
				RouteLineBillingMode: model.RouteLineBillingModePerRequest,
				RouteLinePrice:       0.065,
			},
			StartTime: time.Now(),
		}
		assert.Equal(t, 32500, calculateTextQuotaSummary(ctx, perReqInfo, usage).Quota)

		// Explicit 0/0 keeps existing zero-usage policy.
		var explicitZero dto.ResponsesUsage
		require.NoError(t, common.UnmarshalJsonStr(`{"input_tokens":0,"output_tokens":0}`, &explicitZero))
		zeroUsage, zeroFallback := explicitZero.ToUsageWithFallback(100, 5)
		require.False(t, zeroFallback)
		assert.Zero(t, calculateTextQuotaSummary(ctx, perReqInfo, zeroUsage).Quota)
	})

	t.Run("built-in web_search_call settles 5220 on base 220, 220 without call, 32500 on per-request", func(t *testing.T) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		usage := &dto.Usage{PromptTokens: 100, CompletionTokens: 5, TotalTokens: 105}

		ratioNoCall := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				ModelRatio:      2,
				CompletionRatio: 2,
				GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1},
			},
			ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{
				BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
					dto.BuildInToolWebSearchPreview: {ToolName: dto.BuildInToolWebSearchPreview, CallCount: 0},
				},
			},
			StartTime: time.Now(),
		}
		assert.Equal(t, 220, calculateTextQuotaSummary(ctx, ratioNoCall, usage).Quota)

		ratioWithCall := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				ModelRatio:      2,
				CompletionRatio: 2,
				GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1},
			},
			ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{
				BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
					dto.BuildInToolWebSearchPreview: {ToolName: dto.BuildInToolWebSearchPreview, CallCount: 1},
				},
			},
			StartTime: time.Now(),
		}
		assert.Equal(t, 5220, calculateTextQuotaSummary(ctx, ratioWithCall, usage).Quota)

		perReqWithCall := &relaycommon.RelayInfo{
			OriginModelName: "gpt-6.3-astra",
			PriceData: types.PriceData{
				UsePrice:             true,
				ModelPrice:           0.065,
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
				RouteLineBillingMode: model.RouteLineBillingModePerRequest,
				RouteLinePrice:       0.065,
			},
			ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{
				BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
					dto.BuildInToolWebSearchPreview: {ToolName: dto.BuildInToolWebSearchPreview, CallCount: 1},
				},
			},
			StartTime: time.Now(),
		}
		assert.Equal(t, 32500, calculateTextQuotaSummary(ctx, perReqWithCall, usage).Quota)
	})
}
