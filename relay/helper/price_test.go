package helper

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestModelPriceHelperTieredUsesPreloadedRequestInput(t *testing.T) {
	gin.SetMode(gin.TestMode)

	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"tiered-test-model":"tiered_expr","tiered-fallback-model":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"tiered-test-model":"param(\"stream\") == true ? tier(\"stream\", p * 3) : tier(\"base\", p * 2)","tiered-fallback-model":"tier(\"base\", p * 2 + c * 10)"}`,
	}))

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodPost, "/api/channel/test/1", nil)
	req.Body = nil
	req.ContentLength = 0
	req.Header.Set("Content-Type", "application/json")
	ctx.Request = req
	ctx.Set("group", "default")

	info := &relaycommon.RelayInfo{
		OriginModelName: "tiered-test-model",
		UserGroup:       "default",
		UsingGroup:      "default",
		RequestHeaders:  map[string]string{"Content-Type": "application/json"},
		BillingRequestInput: &billingexpr.RequestInput{
			Headers: map[string]string{"Content-Type": "application/json"},
			Body:    []byte(`{"stream":true}`),
		},
	}

	priceData, err := ModelPriceHelper(ctx, info, 1000, &types.TokenCountMeta{})
	require.NoError(t, err)
	require.Equal(t, 1500, priceData.QuotaToPreConsume)
	require.NotNil(t, info.TieredBillingSnapshot)
	require.Equal(t, "stream", info.TieredBillingSnapshot.EstimatedTier)
	require.Equal(t, billing_setting.BillingModeTieredExpr, info.TieredBillingSnapshot.BillingMode)
	require.Equal(t, common.QuotaPerUnit, info.TieredBillingSnapshot.QuotaPerUnit)

	fallbackInfo := &relaycommon.RelayInfo{
		OriginModelName:     "tiered-fallback-model",
		UserGroup:           "default",
		UsingGroup:          "default",
		BillingRequestInput: &billingexpr.RequestInput{},
	}
	fallbackPrice, err := ModelPriceHelper(ctx, fallbackInfo, 1000, &types.TokenCountMeta{})
	require.NoError(t, err)
	require.Equal(t, 41960, fallbackPrice.QuotaToPreConsume)
	require.NotNil(t, fallbackInfo.TieredBillingSnapshot)
	require.Equal(t, defaultTieredPreConsumeMaxTokens, fallbackInfo.TieredBillingSnapshot.EstimatedCompletionTokens)
}

func TestModelPriceHelperPerRequestRouteOverridesTieredModel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	savedConfig := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		savedConfig[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(savedConfig))
	})
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"tiered-route-override-model":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"tiered-route-override-model":"tier(\"global\", p * 100)"}`,
	}))

	oldDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RouteLine{}, &model.RouteLineModelPrice{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
	})

	line := model.RouteLine{Code: "tiered-override-line", Name: "Tiered Override Line", Enabled: true}
	require.NoError(t, db.Create(&line).Error)
	perRequestPrice := 4.0
	require.NoError(t, db.Create(&model.RouteLineModelPrice{
		RouteLineId:     line.Id,
		ModelName:       "tiered-route-override-model",
		BillingMode:     model.RouteLineBillingModePerRequest,
		PerRequestPrice: &perRequestPrice,
		Enabled:         true,
	}).Error)

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	ctx.Set("group", "default")
	common.SetContextKey(ctx, constant.ContextKeyRouteLineId, line.Id)
	info := &relaycommon.RelayInfo{
		OriginModelName: "tiered-route-override-model",
		UserGroup:       "default",
		UsingGroup:      "default",
	}

	priceData, err := ModelPriceHelper(ctx, info, 1000, &types.TokenCountMeta{})

	require.NoError(t, err)
	require.Nil(t, info.TieredBillingSnapshot)
	require.True(t, priceData.UsePrice)
	require.Equal(t, perRequestPrice, priceData.ModelPrice)
	require.Equal(t, perRequestPrice, priceData.RouteLinePrice)
	require.Equal(t, model.RouteLineBillingModePerRequest, priceData.RouteLineBillingMode)
	require.Equal(t, common.QuotaFromFloat(perRequestPrice*common.QuotaPerUnit), priceData.QuotaToPreConsume)
}

func TestModelPriceHelperRouteLineBillingRejectsSaturatedPreConsume(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RouteLine{}, &model.RouteLineModelPrice{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
	})

	oldModelPrices := ratio_setting.ModelPrice2JSONString()
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"route-ratio-model":1,"route-per-request-model":1}`))
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(oldModelPrices))
	})

	newContext := func(routeLineId int) *gin.Context {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		req.Header.Set("Content-Type", "application/json")
		ctx.Request = req
		ctx.Set("group", "default")
		common.SetContextKey(ctx, constant.ContextKeyRouteLineId, routeLineId)
		return ctx
	}

	t.Run("ratio mode", func(t *testing.T) {
		line := model.RouteLine{Code: "ratio-line", Name: "Ratio Line", Enabled: true}
		require.NoError(t, db.Create(&line).Error)
		ratio := math.MaxFloat64
		price := model.RouteLineModelPrice{
			RouteLineId: line.Id,
			ModelName:   "route-ratio-model",
			BillingMode: model.RouteLineBillingModeRatio,
			Ratio:       &ratio,
			Enabled:     true,
		}
		require.NoError(t, db.Create(&price).Error)

		info := &relaycommon.RelayInfo{
			OriginModelName: "route-ratio-model",
			UserGroup:       "default",
			UsingGroup:      "default",
		}

		_, err := ModelPriceHelper(newContext(line.Id), info, 1, &types.TokenCountMeta{})

		var clamp *common.QuotaClamp
		require.ErrorAs(t, err, &clamp)
		require.Equal(t, common.QuotaClampOverflow, clamp.Kind)
	})

	t.Run("per request mode", func(t *testing.T) {
		line := model.RouteLine{Code: "per-request-line", Name: "Per Request Line", Enabled: true}
		require.NoError(t, db.Create(&line).Error)
		perRequestPrice := math.MaxFloat64
		price := model.RouteLineModelPrice{
			RouteLineId:     line.Id,
			ModelName:       "route-per-request-model",
			BillingMode:     model.RouteLineBillingModePerRequest,
			PerRequestPrice: &perRequestPrice,
			Enabled:         true,
		}
		require.NoError(t, db.Create(&price).Error)

		info := &relaycommon.RelayInfo{
			OriginModelName: "route-per-request-model",
			UserGroup:       "default",
			UsingGroup:      "default",
		}

		_, err := ModelPriceHelper(newContext(line.Id), info, 1, &types.TokenCountMeta{})

		var clamp *common.QuotaClamp
		require.ErrorAs(t, err, &clamp)
		require.Equal(t, common.QuotaClampOverflow, clamp.Kind)
	})
}

func TestModelPriceHelperPerCallAppliesRouteLineBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RouteLine{}, &model.RouteLineModelPrice{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
	})

	oldModelPrices := ratio_setting.ModelPrice2JSONString()
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"per-call-ratio-model":2,"per-call-per-request-model":2}`))
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(oldModelPrices))
	})

	newContext := func(routeLineId int) *gin.Context {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/v1/video/generations", nil)
		req.Header.Set("Content-Type", "application/json")
		ctx.Request = req
		ctx.Set("group", "default")
		common.SetContextKey(ctx, constant.ContextKeyRouteLineId, routeLineId)
		return ctx
	}

	t.Run("ratio mode", func(t *testing.T) {
		line := model.RouteLine{Code: "per-call-ratio-line", Name: "Per Call Ratio Line", Enabled: true}
		require.NoError(t, db.Create(&line).Error)
		ratio := 3.0
		price := model.RouteLineModelPrice{
			RouteLineId: line.Id,
			ModelName:   "per-call-ratio-model",
			BillingMode: model.RouteLineBillingModeRatio,
			Ratio:       &ratio,
			Enabled:     true,
		}
		require.NoError(t, db.Create(&price).Error)

		info := &relaycommon.RelayInfo{
			OriginModelName: "per-call-ratio-model",
			UserGroup:       "default",
			UsingGroup:      "default",
		}

		priceData, err := ModelPriceHelperPerCall(newContext(line.Id), info)

		require.NoError(t, err)
		require.True(t, priceData.UsePrice)
		require.Equal(t, 6.0, priceData.ModelPrice)
		require.Equal(t, ratio, priceData.RouteLineRatio)
		require.Equal(t, common.QuotaFromFloat(6*common.QuotaPerUnit), priceData.Quota)
	})

	t.Run("per request mode", func(t *testing.T) {
		line := model.RouteLine{Code: "per-call-price-line", Name: "Per Call Price Line", Enabled: true}
		require.NoError(t, db.Create(&line).Error)
		perRequestPrice := 4.0
		price := model.RouteLineModelPrice{
			RouteLineId:     line.Id,
			ModelName:       "per-call-per-request-model",
			BillingMode:     model.RouteLineBillingModePerRequest,
			PerRequestPrice: &perRequestPrice,
			Enabled:         true,
		}
		require.NoError(t, db.Create(&price).Error)

		info := &relaycommon.RelayInfo{
			OriginModelName: "per-call-per-request-model",
			UserGroup:       "default",
			UsingGroup:      "default",
		}

		priceData, err := ModelPriceHelperPerCall(newContext(line.Id), info)

		require.NoError(t, err)
		require.True(t, priceData.UsePrice)
		require.Equal(t, perRequestPrice, priceData.ModelPrice)
		require.Equal(t, perRequestPrice, priceData.RouteLinePrice)
		require.Equal(t, common.QuotaFromFloat(perRequestPrice*common.QuotaPerUnit), priceData.Quota)
	})
}

func TestModelPriceHelperAppliesUserRouteRatioAcrossModes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	savedConfig := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		savedConfig[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(savedConfig))
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"user-ratio-tiered":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"user-ratio-tiered":"tier(\"base\", p * 10 + c * 20)"}`,
	}))

	oldRatioJSON := ratio_setting.ModelRatio2JSONString()
	oldPriceJSON := ratio_setting.ModelPrice2JSONString()
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"user-ratio-token":2.0}`))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"user-ratio-percall":2.0}`))
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(oldRatioJSON))
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(oldPriceJSON))
	})

	oldDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RouteLine{}, &model.RouteLineModelPrice{}, &model.UserRouteRatio{}, &model.UserRouteRatioMeta{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
	})

	baseRatio := 1.2
	lineRatio := model.RouteLine{Code: "ratio-line", Name: "Ratio Line", DefaultRatio: &baseRatio, Enabled: true}
	require.NoError(t, db.Create(&lineRatio).Error)

	linePerReq := model.RouteLine{Code: "per-req-line", Name: "Per Req Line", Enabled: true}
	require.NoError(t, db.Create(&linePerReq).Error)
	basePrice := 0.5
	require.NoError(t, db.Create(&model.RouteLineModelPrice{
		RouteLineId:     linePerReq.Id,
		ModelName:       "user-ratio-token",
		BillingMode:     model.RouteLineBillingModePerRequest,
		PerRequestPrice: &basePrice,
		Enabled:         true,
	}).Error)

	globalFactor := 0.8
	require.NoError(t, model.SaveUserRouteRatios(77, model.UserRouteRatioInput{
		GlobalRatio:   &globalFactor,
		LineOverrides: map[int]float64{lineRatio.Id: 0.6},
	}))

	newCtx := func(lineID int) *gin.Context {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		ctx.Set("group", "default")
		common.SetContextKey(ctx, constant.ContextKeyRouteLineId, lineID)
		return ctx
	}

	t.Run("ratio mode multiplies route ratio by line override and keeps raw base ratio", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			UserId:          77,
			OriginModelName: "user-ratio-token",
			UserGroup:       "default",
			UsingGroup:      "default",
		}
		pd, err := ModelPriceHelper(newCtx(lineRatio.Id), info, 1000, &types.TokenCountMeta{})
		require.NoError(t, err)
		assert.InDelta(t, 2.0*1.2*0.6, pd.ModelRatio, 1e-9)
		assert.InDelta(t, 1.0, pd.GroupRatioInfo.GroupRatio, 1e-9)
		assert.InDelta(t, 1.2, pd.RouteLineRatio, 1e-9)
		assert.InDelta(t, 0.6, pd.UserRouteRatio, 1e-9)
		assert.Equal(t, model.UserRouteRatioSourceLine, pd.UserRouteRatioSource)
	})

	t.Run("per request mode multiplies route price by global fallback and keeps raw base price", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			UserId:          77,
			OriginModelName: "user-ratio-token",
			UserGroup:       "default",
			UsingGroup:      "default",
		}
		pd, err := ModelPriceHelper(newCtx(linePerReq.Id), info, 1000, &types.TokenCountMeta{})
		require.NoError(t, err)
		assert.True(t, pd.UsePrice)
		assert.InDelta(t, 0.5*0.8, pd.ModelPrice, 1e-9)
		assert.InDelta(t, 0.5, pd.RouteLinePrice, 1e-9)
		assert.InDelta(t, 0.8, pd.UserRouteRatio, 1e-9)
		assert.Equal(t, model.UserRouteRatioSourceGlobal, pd.UserRouteRatioSource)
	})

	t.Run("tiered expression mode freezes multiplied group ratio in snapshot", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			UserId:              77,
			OriginModelName:     "user-ratio-tiered",
			UserGroup:           "default",
			UsingGroup:          "default",
			BillingRequestInput: &billingexpr.RequestInput{},
		}
		pd, err := ModelPriceHelper(newCtx(lineRatio.Id), info, 1000, &types.TokenCountMeta{})
		require.NoError(t, err)
		require.NotNil(t, info.TieredBillingSnapshot)
		assert.InDelta(t, 1.2*0.6, info.TieredBillingSnapshot.GroupRatio, 1e-9)
		assert.InDelta(t, 0.6, pd.UserRouteRatio, 1e-9)
		assert.Equal(t, model.UserRouteRatioSourceLine, pd.UserRouteRatioSource)
	})

	t.Run("per call helper multiplies route ratio by user override", func(t *testing.T) {
		info := &relaycommon.RelayInfo{
			UserId:          77,
			OriginModelName: "user-ratio-percall",
			UserGroup:       "default",
			UsingGroup:      "default",
		}
		pd, err := ModelPriceHelperPerCall(newCtx(lineRatio.Id), info)
		require.NoError(t, err)
		assert.InDelta(t, 2.0*1.2*0.6, pd.ModelPrice, 1e-9)
		assert.InDelta(t, 1.2, pd.RouteLineRatio, 1e-9)
		assert.InDelta(t, 0.6, pd.UserRouteRatio, 1e-9)
		assert.Equal(t, model.UserRouteRatioSourceLine, pd.UserRouteRatioSource)
	})
}
