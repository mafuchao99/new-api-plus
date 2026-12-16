package perfmetrics

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRoutePerfTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.PerfMetric{}, &model.RoutePerfMetric{}))

	origDB := model.DB
	model.DB = db
	clearHotBuckets := func() {
		hotBuckets.Range(func(key, _ any) bool {
			hotBuckets.Delete(key)
			return true
		})
		hotRouteBuckets.Range(func(key, _ any) bool {
			hotRouteBuckets.Delete(key)
			return true
		})
	}
	clearHotBuckets()
	t.Cleanup(func() {
		clearHotBuckets()
		model.DB = origDB
	})
}

func TestUpsertRoutePerfMetricAccumulatesSameBucket(t *testing.T) {
	setupRoutePerfTestDB(t)
	bucketTs := bucketStart(time.Now().Unix()) - 3600

	require.NoError(t, model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
		RouteLineId:    10,
		ModelName:      "gpt-6-astra",
		BucketTs:       bucketTs,
		RequestCount:   2,
		SuccessCount:   2,
		TotalLatencyMs: 2000,
		TtftSumMs:      600,
		TtftCount:      2,
		OutputTokens:   400,
		GenerationMs:   4000,
	}))
	require.NoError(t, model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
		RouteLineId:    10,
		ModelName:      "gpt-6-astra",
		BucketTs:       bucketTs,
		RequestCount:   3,
		SuccessCount:   2,
		TotalLatencyMs: 4500,
		TtftSumMs:      900,
		TtftCount:      2,
		OutputTokens:   600,
		GenerationMs:   6000,
	}))

	rows, err := model.GetRoutePerfMetricsForModel("gpt-6-astra", []int{10}, bucketTs-60, bucketTs+60)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, int64(5), rows[0].RequestCount)
	assert.Equal(t, int64(4), rows[0].SuccessCount)
	assert.Equal(t, int64(6500), rows[0].TotalLatencyMs)
	assert.Equal(t, int64(1500), rows[0].TtftSumMs)
	assert.Equal(t, int64(4), rows[0].TtftCount)
	assert.Equal(t, int64(1000), rows[0].OutputTokens)
	assert.Equal(t, int64(10000), rows[0].GenerationMs)
}

func TestQueryRouteSummaryAllMergesDBAndHotBucketsWithIdleAndUnbound(t *testing.T) {
	setupRoutePerfTestDB(t)
	now := time.Now().Unix()
	prevBucket := bucketStart(now) - 3600

	// Persisted DB bucket on route 10 (enterprise)
	require.NoError(t, model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
		RouteLineId:    10,
		ModelName:      "gpt-6-astra",
		BucketTs:       prevBucket,
		RequestCount:   9,
		SuccessCount:   9,
		TotalLatencyMs: 9000,
		TtftSumMs:      2700,
		TtftCount:      9,
		OutputTokens:   900,
		GenerationMs:   9000,
	}))

	// Live hot bucket on route 10: 1 failed request on a low-traffic model + 1 successful request on gpt-6-astra
	Record(Sample{
		Model:        "gpt-6-astra",
		Group:        "default",
		RouteLineId:  10,
		LatencyMs:    1000,
		TtftMs:       300,
		HasTtft:      true,
		Success:      true,
		OutputTokens: 100,
		GenerationMs: 1000,
	})
	Record(Sample{
		Model:        "o4-mini-high",
		Group:        "default",
		RouteLineId:  10,
		LatencyMs:    2000,
		HasTtft:      false,
		Success:      false,
		OutputTokens: 0,
		GenerationMs: 2000,
	})

	// Legacy unbound request (route_line_id = 0)
	Record(Sample{
		Model:        "legacy-model",
		Group:        "default",
		RouteLineId:  0,
		LatencyMs:    500,
		TtftMs:       200,
		HasTtft:      true,
		Success:      true,
		OutputTokens: 50,
		GenerationMs: 500,
	})

	catalog := []RouteCatalogEntry{
		{
			RouteLineId:   10,
			RouteLineName: "Codex Enterprise",
			IsDefault:     false,
			Models:        []string{"gpt-6-astra", "o4-mini-high", "o3-pro-idle"},
		},
		{
			RouteLineId:   20,
			RouteLineName: "DeepSeek Idle",
			IsDefault:     true,
			Models:        []string{"deepseek-r2"},
		},
	}

	result, err := QueryRouteSummaryAll(24, catalog)
	require.NoError(t, err)
	require.Len(t, result.Routes, 3)

	// Verify JSON serialization is valid (no NaN/Inf)
	payload, err := common.Marshal(result)
	require.NoError(t, err)
	assert.NotEmpty(t, payload)

	// Route 10: weighted across 11 total requests (10 success, 1 failure => 90.91%, not 50% simple average)
	r10 := result.Routes[0]
	assert.Equal(t, "10", r10.RouteLineId)
	assert.Equal(t, "Codex Enterprise", r10.RouteLineName)
	assert.True(t, r10.HasData)
	assert.Equal(t, int64(11), r10.RequestCount)
	assert.Equal(t, int64(10), r10.SuccessCount)
	assert.InDelta(t, 90.91, r10.SuccessRate, 0.01)
	assert.Equal(t, int64(300), r10.AvgTtftMs)
	require.Len(t, r10.Models, 3)
	assert.Equal(t, "gpt-6-astra", r10.Models[0].ModelName)
	assert.True(t, r10.Models[0].HasData)
	assert.Equal(t, int64(10), r10.Models[0].RequestCount)
	assert.Equal(t, "o4-mini-high", r10.Models[1].ModelName)
	assert.True(t, r10.Models[1].HasData)
	assert.Equal(t, int64(1), r10.Models[1].RequestCount)
	assert.Equal(t, "o3-pro-idle", r10.Models[2].ModelName)
	assert.False(t, r10.Models[2].HasData)
	assert.Equal(t, int64(0), r10.Models[2].RequestCount)

	// Route 20: idle route preserved with configured idle model
	r20 := result.Routes[1]
	assert.Equal(t, "20", r20.RouteLineId)
	assert.True(t, r20.IsDefault)
	assert.False(t, r20.HasData)
	assert.Equal(t, int64(0), r20.RequestCount)
	require.Len(t, r20.Models, 1)
	assert.Equal(t, "deepseek-r2", r20.Models[0].ModelName)
	assert.False(t, r20.Models[0].HasData)

	// Unbound bucket appended for route_line_id = 0
	unbound := result.Routes[2]
	assert.Equal(t, "0", unbound.RouteLineId)
	assert.True(t, unbound.IsUnbound)
	assert.True(t, unbound.HasData)
	assert.Equal(t, int64(1), unbound.RequestCount)
	require.Len(t, unbound.Models, 1)
	assert.Equal(t, "legacy-model", unbound.Models[0].ModelName)
}

func TestQueryModelRoutesReturnsPerRouteSeriesAndIdleRoutes(t *testing.T) {
	setupRoutePerfTestDB(t)
	now := time.Now().Unix()
	prevBucket := bucketStart(now) - 3600

	require.NoError(t, model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
		RouteLineId:    10,
		ModelName:      "gpt-6-astra",
		BucketTs:       prevBucket,
		RequestCount:   4,
		SuccessCount:   4,
		TotalLatencyMs: 6000,
		TtftSumMs:      1600,
		TtftCount:      4,
		OutputTokens:   800,
		GenerationMs:   8000,
	}))
	Record(Sample{
		Model:        "gpt-6-astra",
		Group:        "default",
		RouteLineId:  10,
		LatencyMs:    1500,
		TtftMs:       400,
		HasTtft:      true,
		Success:      true,
		OutputTokens: 200,
		GenerationMs: 2000,
	})

	catalog := []RouteCatalogEntry{
		{RouteLineId: 10, RouteLineName: "Codex Enterprise", IsDefault: false},
		{RouteLineId: 11, RouteLineName: "Codex Idle", IsDefault: true},
	}

	result, err := QueryModelRoutes("gpt-6-astra", 24, catalog)
	require.NoError(t, err)
	assert.Equal(t, "gpt-6-astra", result.ModelName)
	require.Len(t, result.Routes, 2)

	active := result.Routes[0]
	assert.Equal(t, "10", active.RouteLineId)
	assert.True(t, active.HasData)
	assert.Equal(t, int64(400), active.AvgTtftMs)
	assert.Equal(t, int64(1500), active.AvgLatencyMs)
	assert.InDelta(t, 100.0, active.SuccessRate, 0.01)
	assert.InDelta(t, 100.0, active.AvgTps, 0.01)
	assert.Len(t, active.Series, 2)

	idle := result.Routes[1]
	assert.Equal(t, "11", idle.RouteLineId)
	assert.True(t, idle.IsDefault)
	assert.False(t, idle.HasData)
	assert.Empty(t, idle.Series)

	// Privacy: raw request_count / success_count must not appear in public response JSON
	raw, err := common.Marshal(result)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "request_count")
	assert.NotContains(t, string(raw), "success_count")
}
