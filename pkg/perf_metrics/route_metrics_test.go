package perfmetrics

import (
	"sync"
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

func TestQueryRouteSummaryAllMergesDBAndHotBucketsAndSanitizesOutput(t *testing.T) {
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
	// Unlisted internal model on route 10 — must be filtered out from public summary
	Record(Sample{
		Model:        "internal-secret-test-model",
		Group:        "default",
		RouteLineId:  10,
		LatencyMs:    100,
		HasTtft:      true,
		TtftMs:       50,
		Success:      false,
		OutputTokens: 0,
		GenerationMs: 100,
	})

	// Legacy unbound request (route_line_id = 0) — must not be exposed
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
			Models:        []string{"o4-mini-high", "gpt-6-astra", "o3-pro-idle"},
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
	require.Len(t, result.Routes, 2)

	// Privacy: raw counts, unbound routes, and unlisted internal models must never appear in JSON
	payload, err := common.Marshal(result)
	require.NoError(t, err)
	assert.NotEmpty(t, payload)
	assert.NotContains(t, string(payload), "request_count")
	assert.NotContains(t, string(payload), "success_count")
	assert.NotContains(t, string(payload), "is_unbound")
	assert.NotContains(t, string(payload), "legacy-model")
	assert.NotContains(t, string(payload), "internal-secret-test-model")

	// Global overview: weighted across 11 public requests (10 success, 1 failure => 90.91%)
	assert.True(t, result.Summary.HasData)
	assert.InDelta(t, 90.91, result.Summary.SuccessRate, 0.01)
	assert.Equal(t, int64(300), result.Summary.AvgTtftMs)
	assert.Len(t, result.Summary.Series, 2)

	// Route 10: weighted across 11 requests, models sorted alphabetically by HasData desc + ModelName asc
	r10 := result.Routes[0]
	assert.Equal(t, "10", r10.RouteLineId)
	assert.Equal(t, "Codex Enterprise", r10.RouteLineName)
	assert.True(t, r10.HasData)
	assert.InDelta(t, 90.91, r10.SuccessRate, 0.01)
	assert.Equal(t, int64(300), r10.AvgTtftMs)
	assert.Len(t, r10.Series, 2)
	require.Len(t, r10.Models, 3)
	assert.Equal(t, "gpt-6-astra", r10.Models[0].ModelName)
	assert.True(t, r10.Models[0].HasData)
	assert.Equal(t, "o4-mini-high", r10.Models[1].ModelName)
	assert.True(t, r10.Models[1].HasData)
	assert.Equal(t, "o3-pro-idle", r10.Models[2].ModelName)
	assert.False(t, r10.Models[2].HasData)

	// Route 20: idle route preserved with configured idle model and empty series
	r20 := result.Routes[1]
	assert.Equal(t, "20", r20.RouteLineId)
	assert.True(t, r20.IsDefault)
	assert.False(t, r20.HasData)
	assert.Empty(t, r20.Series)
	require.Len(t, r20.Models, 1)
	assert.Equal(t, "deepseek-r2", r20.Models[0].ModelName)
	assert.False(t, r20.Models[0].HasData)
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
	assert.NotContains(t, string(raw), `"count"`)
	assert.NotContains(t, string(raw), "sample_count")
}

func TestHistogramQuantilesAndTailSkewPersistenceMerge(t *testing.T) {
	setupRoutePerfTestDB(t)
	now := time.Now().Unix()
	prevBucket := bucketStart(now) - 3600

	// Build two separate histogram flushes into the same DB bucket to verify additive merge.
	var histA, histB [HistogramBucketCount]int64
	// 80 fast requests in (2000, 3000]ms (bucket 3)
	histA[histogramBucketIndex(2500)] = 80
	// 10 medium requests in (5000, 8000]ms (bucket 5)
	histB[histogramBucketIndex(6000)] = 10
	// 10 tail requests in (45000, 60000]ms (bucket 11)
	histB[histogramBucketIndex(55000)] = 10

	require.NoError(t, model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
		RouteLineId:      10,
		ModelName:        "gpt-6.3-astra",
		BucketTs:         prevBucket,
		RequestCount:     80,
		SuccessCount:     80,
		TotalLatencyMs:   80 * 4000,
		TtftSumMs:        80 * 2500,
		TtftCount:        80,
		OutputTokens:     8000,
		GenerationMs:     80 * 1500,
		HistTtftSumMs:    80 * 2500,
		HistLatencySumMs: 80 * 4000,
		TtftHist:         model.EncodePerfHistogramJSON(histA),
		LatencyHist:      model.EncodePerfHistogramJSON(histA),
	}))
	require.NoError(t, model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
		RouteLineId:      10,
		ModelName:        "gpt-6.3-astra",
		BucketTs:         prevBucket,
		RequestCount:     20,
		SuccessCount:     20,
		TotalLatencyMs:   10*8000 + 10*60000,
		TtftSumMs:        10*6000 + 10*55000,
		TtftCount:        20,
		OutputTokens:     2000,
		GenerationMs:     20 * 2000,
		HistTtftSumMs:    10*6000 + 10*55000,
		HistLatencySumMs: 10*8000 + 10*60000,
		TtftHist:         model.EncodePerfHistogramJSON(histB),
		LatencyHist:      model.EncodePerfHistogramJSON(histB),
	}))

	// Failed requests in live bucket must NOT pollute success-only latency histograms or matched MeanMs.
	Record(Sample{
		Model:       "gpt-6.3-astra",
		Group:       "default",
		RouteLineId: 10,
		LatencyMs:   180_000,
		TtftMs:      150_000,
		HasTtft:     true,
		Success:     false,
	})

	catalog := []RouteCatalogEntry{
		{
			RouteLineId:   10,
			RouteLineName: "Codex Enterprise",
			Models:        []string{"gpt-6.3-astra"},
		},
	}

	summary, err := QueryRouteSummaryAll(24, catalog)
	require.NoError(t, err)
	require.NotNil(t, summary.Summary.TtftPercentiles)
	require.Len(t, summary.Routes, 1)
	require.Len(t, summary.Routes[0].Models, 1)

	modelPct := summary.Routes[0].Models[0].TtftPercentiles
	require.NotNil(t, modelPct)
	// P50 falls inside (2000, 3000]ms: 2000 + (50/80)*1000 = 2625ms
	assert.Equal(t, int64(2625), modelPct.P50Ms)
	// P90 falls at upper edge of (5000, 8000]ms: 8000ms
	assert.Equal(t, int64(8000), modelPct.P90Ms)
	// P99 falls inside (45000, 60000]ms: 45000 + (9/10)*15000 = 58500ms (failed 150s request excluded)
	assert.Equal(t, int64(58500), modelPct.P99Ms)
	// Matched MeanMs excludes the 150s failed request: (80*2500 + 10*6000 + 10*55000) / 100 = 8100ms
	assert.Equal(t, int64(8100), modelPct.MeanMs)
	assert.False(t, modelPct.P50Overflow)
	assert.False(t, modelPct.P99Overflow)
	assert.LessOrEqual(t, modelPct.P30Ms, modelPct.P50Ms)
	assert.LessOrEqual(t, modelPct.P50Ms, modelPct.P90Ms)
	assert.LessOrEqual(t, modelPct.P90Ms, modelPct.P95Ms)
	assert.LessOrEqual(t, modelPct.P95Ms, modelPct.P99Ms)

	// Detail endpoint exposes normalized histogram percentages (no raw counts).
	detail, err := QueryModelRoutes("gpt-6.3-astra", 24, catalog)
	require.NoError(t, err)
	require.Len(t, detail.Routes, 1)
	require.Len(t, detail.Routes[0].TtftHistogram, HistogramBucketCount)
	assert.Equal(t, "≤0.5s", detail.Routes[0].TtftHistogram[0].Label)
	assert.InDelta(t, 80.0, detail.Routes[0].TtftHistogram[histogramBucketIndex(2500)].SharePct, 0.1)
	assert.InDelta(t, 10.0, detail.Routes[0].TtftHistogram[histogramBucketIndex(6000)].SharePct, 0.1)
	assert.InDelta(t, 10.0, detail.Routes[0].TtftHistogram[histogramBucketIndex(55000)].SharePct, 0.1)
	assert.InDelta(t, 100.0, detail.Routes[0].TtftHistogram[HistogramBucketCount-1].CumPct, 0.1)

	rawSummary, err := common.Marshal(summary)
	require.NoError(t, err)
	assert.NotContains(t, string(rawSummary), "ttft_histogram")
	assert.NotContains(t, string(rawSummary), `"count"`)

	rawDetail, err := common.Marshal(detail)
	require.NoError(t, err)
	assert.NotContains(t, string(rawDetail), `"count"`)
	assert.NotContains(t, string(rawDetail), "request_count")
	assert.NotContains(t, string(rawDetail), "success_count")
}

func TestHistogramEdgeCasesOverflowZeroMsAndSmallSampleSuppression(t *testing.T) {
	setupRoutePerfTestDB(t)

	// 1. Sub-millisecond (0ms) successful latency is recorded in the first bucket (≤0.5s).
	b := &routeBucket{}
	b.add(Sample{Model: "fast", RouteLineId: 1, LatencyMs: 0, TtftMs: 0, HasTtft: true, Success: true})
	snap := b.snapshot()
	assert.Equal(t, int64(1), snap.latencyHist[0])
	assert.Equal(t, int64(1), snap.ttftHist[0])

	// 2. Small-sample histogram distribution (< minHistogramDistributionSamples) is suppressed
	// while percentiles remain available.
	assert.Nil(t, buildHistogramDistribution(snap.latencyHist))
	pct := computePercentiles(snap.latencyHist, snap.histLatencySumMs)
	require.NotNil(t, pct)
	assert.Equal(t, int64(250), pct.P50Ms) // 50% into [0, 500]ms

	// 3. Unbounded tail (>120s) sets overflow flags and caps value at 120000ms.
	var tailBuckets [HistogramBucketCount]int64
	tailBuckets[histogramBucketIndex(300_000)] = 15
	tailPct := computePercentiles(tailBuckets, 15*300_000)
	require.NotNil(t, tailPct)
	assert.Equal(t, int64(120_000), tailPct.P50Ms)
	assert.True(t, tailPct.P50Overflow)
	assert.True(t, tailPct.P90Overflow)
	assert.True(t, tailPct.P99Overflow)
	assert.Equal(t, int64(300_000), tailPct.MeanMs)

	dist := buildHistogramDistribution(tailBuckets)
	require.Len(t, dist, HistogramBucketCount)
	assert.InDelta(t, 100.0, dist[HistogramBucketCount-1].SharePct, 0.1)
}

func TestFlushCompletedBucketsPersistsHistogramAtomically(t *testing.T) {
	setupRoutePerfTestDB(t)
	completedBucketTs := bucketStart(time.Now().Unix()) - 3600

	key := routeBucketKey{
		routeLineId: 7,
		model:       "claude-sonnet-4-5",
		bucketTs:    completedBucketTs,
	}
	bucket := &routeBucket{}
	for i := 0; i < 6; i++ {
		bucket.add(Sample{
			Model:       "claude-sonnet-4-5",
			RouteLineId: 7,
			LatencyMs:   12_000,
			TtftMs:      1_500,
			HasTtft:     true,
			Success:     true,
		})
	}
	for i := 0; i < 4; i++ {
		bucket.add(Sample{
			Model:       "claude-sonnet-4-5",
			RouteLineId: 7,
			LatencyMs:   25_000,
			TtftMs:      4_000,
			HasTtft:     true,
			Success:     true,
		})
	}
	hotRouteBuckets.Store(key, bucket)

	flushCompletedBuckets()

	// Second flush on the same bucket must accumulate rather than overwrite or drop.
	bucket.add(Sample{
		Model:       "claude-sonnet-4-5",
		RouteLineId: 7,
		LatencyMs:   25_000,
		TtftMs:      4_000,
		HasTtft:     true,
		Success:     true,
	})
	flushCompletedBuckets()

	rows, err := model.GetRoutePerfMetricsForModel("claude-sonnet-4-5", []int{7}, completedBucketTs-60, completedBucketTs+60)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, int64(11), rows[0].RequestCount)
	assert.Equal(t, int64(6*1_500+5*4_000), rows[0].HistTtftSumMs)
	assert.Equal(t, int64(6*12_000+5*25_000), rows[0].HistLatencySumMs)
	ttftHist, ok := model.ParsePerfHistogramJSON(rows[0].TtftHist)
	require.True(t, ok)
	assert.Equal(t, int64(6), ttftHist[histogramBucketIndex(1_500)])
	assert.Equal(t, int64(5), ttftHist[histogramBucketIndex(4_000)])
	latHist, ok := model.ParsePerfHistogramJSON(rows[0].LatencyHist)
	require.True(t, ok)
	assert.Equal(t, int64(6), latHist[histogramBucketIndex(12_000)])
	assert.Equal(t, int64(5), latHist[histogramBucketIndex(25_000)])
}

func TestConcurrentRecordAndFlushPreservesAllHistogramSamples(t *testing.T) {
	setupRoutePerfTestDB(t)
	completedBucketTs := bucketStart(time.Now().Unix()) - 3600

	key := routeBucketKey{
		routeLineId: 9,
		model:       "gpt-6-concurrent",
		bucketTs:    completedBucketTs,
	}
	bucket := &routeBucket{}
	hotRouteBuckets.Store(key, bucket)

	const workers = 8
	const perWorker = 100
	var writersWg sync.WaitGroup
	var flusherWg sync.WaitGroup
	writersWg.Add(workers)
	flusherWg.Add(1)

	done := make(chan struct{})
	// Concurrent writers recording into the same completed bucket
	for w := 0; w < workers; w++ {
		go func(workerID int) {
			defer writersWg.Done()
			for i := 0; i < perWorker; i++ {
				bucket.add(Sample{
					Model:       "gpt-6-concurrent",
					RouteLineId: 9,
					LatencyMs:   int64(1500 + (workerID%4)*500),
					TtftMs:      int64(400 + (workerID%3)*300),
					HasTtft:     true,
					Success:     true,
				})
			}
		}(w)
	}
	// Concurrent flusher repeatedly draining while writers are active
	go func() {
		defer flusherWg.Done()
		for {
			flushCompletedBuckets()
			select {
			case <-done:
				return
			default:
			}
		}
	}()

	writersWg.Wait()
	close(done)
	flusherWg.Wait()
	flushCompletedBuckets()

	rows, err := model.GetRoutePerfMetricsForModel("gpt-6-concurrent", []int{9}, completedBucketTs-60, completedBucketTs+60)
	require.NoError(t, err)
	require.Len(t, rows, 1)

	expectedTotal := int64(workers * perWorker)
	assert.Equal(t, expectedTotal, rows[0].RequestCount)
	assert.Equal(t, expectedTotal, rows[0].SuccessCount)

	ttftHist, ok := model.ParsePerfHistogramJSON(rows[0].TtftHist)
	require.True(t, ok)
	assert.Equal(t, expectedTotal, histogramTotal(ttftHist))

	latHist, ok := model.ParsePerfHistogramJSON(rows[0].LatencyHist)
	require.True(t, ok)
	assert.Equal(t, expectedTotal, histogramTotal(latHist))
}

func TestRecordHotPathExistingKeyZeroAllocs(t *testing.T) {
	setupRoutePerfTestDB(t)
	origRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() {
		common.RedisEnabled = origRedis
	})

	sample := Sample{
		Model:        "gpt-6-hotpath",
		Group:        "default",
		RouteLineId:  12,
		LatencyMs:    3200,
		TtftMs:       1100,
		HasTtft:      true,
		Success:      true,
		OutputTokens: 128,
		GenerationMs: 2100,
	}
	// Warm up both scalar and route buckets for the current time window.
	Record(sample)

	allocs := testing.AllocsPerRun(200, func() {
		Record(sample)
	})
	assert.Equal(t, float64(0), allocs, "steady-state Record on existing bucket keys should allocate 0 objects")
}
