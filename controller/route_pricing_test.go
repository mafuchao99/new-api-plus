package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoutePricingUsesGlobalBillingExpressionForRatioLine(t *testing.T) {
	expr := `len <= 272000 ? tier("standard", p * 5 + c * 30 + cr * 0.5 + cc * 6.25) : tier("long_context", p * 10 + c * 45 + cr * 1 + cc * 12.5)`
	pricing := model.Pricing{
		ModelName:       "gpt-5.6-sol",
		BillingMode:     billing_setting.BillingModeTieredExpr,
		BillingExpr:     expr,
		ModelRatio:      2.5,
		CompletionRatio: 6,
	}

	ratio := 0.3
	channel := &model.Channel{
		Id:     10,
		Status: common.ChannelStatusEnabled,
		Models: pricing.ModelName,
	}
	line := model.RouteLine{
		Id:           1,
		Name:         "stable",
		Visible:      true,
		Enabled:      true,
		DefaultRatio: &ratio,
		Bindings: []model.ChannelRouteBinding{
			{Enabled: true, ChannelId: channel.Id, Channel: channel},
		},
	}
	response := buildRoutePricingResponse([]model.Pricing{pricing}, nil, []model.RouteLine{line})
	require.Equal(t, "route-pricing-v2", response.PricingVersion)
	require.Len(t, response.Models, 1)
	modelDTO := response.Models[0]
	assert.Equal(t, billing_setting.BillingModeTieredExpr, modelDTO.BillingMode)
	assert.Equal(t, expr, modelDTO.BillingExpr)
	assert.Empty(t, modelDTO.OfficialPriceItems, "legacy flat prices must not be emitted for expression-priced models")
	require.Len(t, modelDTO.Lines, 1)
	lineDTO := modelDTO.Lines[0]

	assert.Equal(t, model.RouteLineBillingModeRatio, lineDTO.BillingMode)
	assert.Equal(t, expr, lineDTO.BillingExpr)
	require.NotNil(t, lineDTO.ExpressionMultiplier)
	assert.Equal(t, ratio, *lineDTO.ExpressionMultiplier)
	assert.Empty(t, lineDTO.PriceItems)
}

func TestRoutePricingLineExpressionOverridesGlobalExpression(t *testing.T) {
	globalExpr := `tier("global", p * 5 + c * 30)`
	lineExpr := `tier("route", p * 4 + c * 24)`
	pricing := model.Pricing{
		ModelName:   "gpt-5.6-sol",
		BillingMode: billing_setting.BillingModeTieredExpr,
		BillingExpr: globalExpr,
	}
	modelPrice := &model.RouteLineModelPrice{
		BillingMode:     model.RouteLineBillingModeExpression,
		PriceExpression: &lineExpr,
	}

	lineDTO := routePricingLineToDTO(
		model.RouteLine{Id: 2, Name: "custom"},
		"category",
		pricing,
		modelPrice,
		routePricingOfficialPriceItems(pricing),
		1.0,
	)

	assert.Equal(t, model.RouteLineBillingModeExpression, lineDTO.BillingMode)
	assert.Equal(t, lineExpr, lineDTO.BillingExpr)
	require.NotNil(t, lineDTO.ExpressionMultiplier)
	assert.Equal(t, 1.0, *lineDTO.ExpressionMultiplier)
}

func TestRoutePricingLabelsCacheReadAndWriteSeparately(t *testing.T) {
	cacheReadRatio := 0.1
	cacheWriteRatio := 1.25
	pricing := model.Pricing{
		ModelRatio:       2.5,
		CompletionRatio:  6,
		CacheRatio:       &cacheReadRatio,
		CreateCacheRatio: &cacheWriteRatio,
	}

	items := routePricingOfficialPriceItems(pricing)
	require.Len(t, items, 4)
	assert.Equal(t, "input", items[0].Type)
	assert.Equal(t, "cache_write", items[1].Type)
	assert.Equal(t, "Cache Write", items[1].LabelKey)
	assert.InDelta(t, 6.25, *items[1].Amount, 1e-9)
	assert.Equal(t, "output", items[2].Type)
	assert.Equal(t, "cache_read", items[3].Type)
	assert.Equal(t, "Cache Read", items[3].LabelKey)
	assert.InDelta(t, 0.5, *items[3].Amount, 1e-9)
}

func TestRoutePricingIncludesRouteSlotIcon(t *testing.T) {
	pricing := model.Pricing{
		ModelName:       "gpt-5.6-sol",
		ModelRatio:      2.5,
		CompletionRatio: 6,
	}
	channel := &model.Channel{
		Id:     10,
		Status: common.ChannelStatusEnabled,
		Models: pricing.ModelName,
	}
	line := model.RouteLine{
		Id:      1,
		Name:    "stable",
		Visible: true,
		Enabled: true,
		Slot: &model.RouteSlot{
			Id:      2,
			Code:    "gpt_chat",
			Name:    "GPT Chat",
			Icon:    "OpenAI",
			Enabled: true,
		},
		Bindings: []model.ChannelRouteBinding{
			{Enabled: true, ChannelId: channel.Id, Channel: channel},
		},
	}

	response := buildRoutePricingResponse([]model.Pricing{pricing}, nil, []model.RouteLine{line})
	require.Len(t, response.Categories, 1)
	assert.Equal(t, "OpenAI", response.Categories[0].Icon)
}

func TestRoutePricingIncludesVendorMetadata(t *testing.T) {
	pricing := model.Pricing{
		ModelName:       "claude-opus-4-6",
		VendorID:        42,
		ModelRatio:      5,
		CompletionRatio: 5,
	}
	channel := &model.Channel{
		Id:     10,
		Status: common.ChannelStatusEnabled,
		Models: pricing.ModelName,
	}
	line := model.RouteLine{
		Id:      1,
		Name:    "stable",
		Visible: true,
		Enabled: true,
		Bindings: []model.ChannelRouteBinding{
			{Enabled: true, ChannelId: channel.Id, Channel: channel},
		},
	}
	vendors := []model.PricingVendor{
		{ID: 42, Name: "Anthropic", Icon: "Claude.Color"},
	}

	response := buildRoutePricingResponse([]model.Pricing{pricing}, vendors, []model.RouteLine{line})
	require.Len(t, response.Models, 1)
	assert.Equal(t, "Anthropic", response.Models[0].Vendor)
	assert.Equal(t, "Claude.Color", response.Models[0].Icon)
}

func TestRoutePricingAppliesUserDiscountsAndHidesMarkup(t *testing.T) {
	expr := `tier("base", p * 4 + c * 20)`
	pricings := []model.Pricing{
		{
			ModelName:       "claude-sonnet-4-6",
			ModelRatio:      1.5, // $3/1M input
			CompletionRatio: 5,   // $15/1M output
		},
		{
			ModelName:   "gpt-image-1",
			ModelPrice:  0.08,
		},
		{
			ModelName:   "tiered-model",
			BillingMode: billing_setting.BillingModeTieredExpr,
			BillingExpr: expr,
		},
	}

	channel := &model.Channel{
		Id:     10,
		Status: common.ChannelStatusEnabled,
		Models: "claude-sonnet-4-6,gpt-image-1,tiered-model",
	}
	ratioA := 0.5
	ratioB := 1.0
	perReq := 0.05
	lines := []model.RouteLine{
		{
			Id:           1,
			Name:         "Claude Fast",
			Visible:      true,
			Enabled:      true,
			DefaultRatio: &ratioA,
			Bindings:     []model.ChannelRouteBinding{{Enabled: true, ChannelId: channel.Id, Channel: channel}},
		},
		{
			Id:           2,
			Name:         "Standard Line",
			Visible:      true,
			Enabled:      true,
			DefaultRatio: &ratioB,
			ModelPrices: []model.RouteLineModelPrice{
				{
					RouteLineId:     2,
					ModelName:       "gpt-image-1",
					BillingMode:     model.RouteLineBillingModePerRequest,
					PerRequestPrice: &perReq,
					Enabled:         true,
				},
			},
			Bindings: []model.ChannelRouteBinding{{Enabled: true, ChannelId: channel.Id, Channel: channel}},
		},
	}

	t.Run("discount profile exposes discount badges and summary", func(t *testing.T) {
		globalDiscount := 0.8
		profile := &model.UserRouteRatioProfile{
			GlobalRatio:   &globalDiscount,
			LineOverrides: map[int]float64{1: 0.6},
		}
		resp := buildRoutePricingResponseWithUserRatios(pricings, nil, lines, profile)

		require.NotNil(t, resp.UserDiscountSummary)
		require.NotNil(t, resp.UserDiscountSummary.GlobalRatio)
		assert.InDelta(t, 0.8, *resp.UserDiscountSummary.GlobalRatio, 1e-9)
		require.Len(t, resp.UserDiscountSummary.LineDiscounts, 1)
		assert.Equal(t, "1", resp.UserDiscountSummary.LineDiscounts[0].RouteId)
		assert.Equal(t, "Claude Fast", resp.UserDiscountSummary.LineDiscounts[0].RouteName)
		assert.InDelta(t, 0.6, resp.UserDiscountSummary.LineDiscounts[0].Ratio, 1e-9)

		byModel := make(map[string]routePricingModelDTO, len(resp.Models))
		for _, m := range resp.Models {
			byModel[m.Id] = m
		}

		// Ratio mode: line 1 uses 0.5 * 0.6 = 0.3; line 2 uses 1.0 * 0.8 = 0.8
		claude := byModel["claude-sonnet-4-6"]
		require.Len(t, claude.Lines, 2)
		line1 := claude.Lines[0]
		assert.True(t, line1.IsUserDiscounted)
		require.NotNil(t, line1.Ratio)
		require.NotNil(t, line1.OriginalRatio)
		require.NotNil(t, line1.UserRatio)
		assert.InDelta(t, 0.3, *line1.Ratio, 1e-9)
		assert.InDelta(t, 0.5, *line1.OriginalRatio, 1e-9)
		assert.InDelta(t, 0.6, *line1.UserRatio, 1e-9)
		require.NotEmpty(t, line1.PriceItems)
		assert.InDelta(t, 0.9, *line1.PriceItems[0].Amount, 1e-9) // $3 * 0.3

		// Per-request mode on line 2: $0.05 * 0.8 = $0.04
		img := byModel["gpt-image-1"]
		require.Len(t, img.Lines, 2)
		var perReqLine routePricingLineDTO
		for _, l := range img.Lines {
			if l.Id == "2" {
				perReqLine = l
			}
		}
		assert.True(t, perReqLine.IsUserDiscounted)
		require.NotNil(t, perReqLine.PerRequestPrice)
		assert.InDelta(t, 0.04, *perReqLine.PerRequestPrice, 1e-9)
		require.Len(t, perReqLine.PriceItems, 1)
		assert.InDelta(t, 0.04, *perReqLine.PriceItems[0].Amount, 1e-9)

		// Expression mode on line 1: 0.5 * 0.6 = 0.3
		tiered := byModel["tiered-model"]
		require.Len(t, tiered.Lines, 2)
		require.NotNil(t, tiered.Lines[0].ExpressionMultiplier)
		assert.InDelta(t, 0.3, *tiered.Lines[0].ExpressionMultiplier, 1e-9)
	})

	t.Run("markup profile applies effective prices without exposing markup flags", func(t *testing.T) {
		globalMarkup := 1.2
		profile := &model.UserRouteRatioProfile{
			GlobalRatio:   &globalMarkup,
			LineOverrides: map[int]float64{1: 1.5},
		}
		resp := buildRoutePricingResponseWithUserRatios(pricings, nil, lines, profile)

		assert.Nil(t, resp.UserDiscountSummary)

		byModel := make(map[string]routePricingModelDTO, len(resp.Models))
		for _, m := range resp.Models {
			byModel[m.Id] = m
		}

		claude := byModel["claude-sonnet-4-6"]
		require.Len(t, claude.Lines, 2)
		line1 := claude.Lines[0]
		assert.False(t, line1.IsUserDiscounted)
		assert.Nil(t, line1.OriginalRatio)
		assert.Nil(t, line1.UserRatio)
		require.NotNil(t, line1.Ratio)
		assert.InDelta(t, 0.75, *line1.Ratio, 1e-9) // 0.5 * 1.5
		require.NotEmpty(t, line1.PriceItems)
		assert.InDelta(t, 2.25, *line1.PriceItems[0].Amount, 1e-9) // $3 * 0.75

		img := byModel["gpt-image-1"]
		var perReqLine routePricingLineDTO
		for _, l := range img.Lines {
			if l.Id == "2" {
				perReqLine = l
			}
		}
		assert.False(t, perReqLine.IsUserDiscounted)
		assert.Nil(t, perReqLine.UserRatio)
		require.NotNil(t, perReqLine.PerRequestPrice)
		assert.InDelta(t, 0.06, *perReqLine.PerRequestPrice, 1e-9) // 0.05 * 1.2
	})
}
