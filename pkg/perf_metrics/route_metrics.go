package perfmetrics

import (
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/model"
)

const routeRecentSparkLimit = 16

func normalizeQueryHours(hours int) int {
	if hours <= 0 {
		return 24
	}
	if hours > 24*30 {
		return 24 * 30
	}
	return hours
}

func addCounters(dst *counters, src counters) {
	if src.requestCount == 0 {
		return
	}
	dst.requestCount += src.requestCount
	dst.successCount += src.successCount
	dst.totalLatencyMs += src.totalLatencyMs
	dst.ttftSumMs += src.ttftSumMs
	dst.ttftCount += src.ttftCount
	dst.outputTokens += src.outputTokens
	dst.generationMs += src.generationMs
}

func roundTwoDecimals(v float64) float64 {
	return math.Round(v*100) / 100
}

func buildBucketSeries(buckets map[int64]counters) []BucketPoint {
	if len(buckets) == 0 {
		return []BucketPoint{}
	}
	timestamps := make([]int64, 0, len(buckets))
	for ts := range buckets {
		timestamps = append(timestamps, ts)
	}
	sort.Slice(timestamps, func(i, j int) bool {
		return timestamps[i] < timestamps[j]
	})

	series := make([]BucketPoint, 0, len(timestamps))
	for _, ts := range timestamps {
		pt := bucketPoint(ts, buckets[ts])
		pt.SuccessRate = roundTwoDecimals(pt.SuccessRate)
		pt.AvgTps = roundTwoDecimals(pt.AvgTps)
		series = append(series, pt)
	}
	return series
}

func QueryRouteSummaryAll(hours int, routeCatalog []RouteCatalogEntry) (RouteSummaryAllResult, error) {
	hours = normalizeQueryHours(hours)
	endTs := time.Now().Unix()
	startTs := endTs - int64(hours)*3600

	allowedIds := make([]int, 0, len(routeCatalog))
	allowedModelsByRoute := make(map[int]map[string]struct{}, len(routeCatalog))
	for _, entry := range routeCatalog {
		if entry.RouteLineId <= 0 {
			continue
		}
		if _, exists := allowedModelsByRoute[entry.RouteLineId]; exists {
			continue
		}
		allowedIds = append(allowedIds, entry.RouteLineId)
		modelSet := make(map[string]struct{}, len(entry.Models))
		for _, m := range entry.Models {
			if m != "" {
				modelSet[m] = struct{}{}
			}
		}
		allowedModelsByRoute[entry.RouteLineId] = modelSet
	}

	if len(allowedIds) == 0 {
		return RouteSummaryAllResult{
			Summary: RouteOverviewSummary{Series: []BucketPoint{}},
			Routes:  []RouteSummary{},
		}, nil
	}

	rows, err := model.GetRoutePerfMetricsBucketsAll(startTs, endTs, allowedIds)
	if err != nil {
		return RouteSummaryAllResult{}, err
	}

	type routeAgg struct {
		total        counters
		buckets      map[int64]counters
		modelTotals  map[string]counters
		modelBuckets map[string]map[int64]counters
	}
	aggs := make(map[int]*routeAgg, len(allowedIds))
	globalTotal := counters{}
	globalBuckets := make(map[int64]counters)

	mergeSample := func(routeId int, modelName string, bucketTs int64, value counters) {
		if value.requestCount == 0 || modelName == "" {
			return
		}
		modelSet, ok := allowedModelsByRoute[routeId]
		if !ok {
			return
		}
		if _, allowed := modelSet[modelName]; !allowed {
			return
		}

		addCounters(&globalTotal, value)
		gb := globalBuckets[bucketTs]
		addCounters(&gb, value)
		globalBuckets[bucketTs] = gb

		agg, ok := aggs[routeId]
		if !ok {
			agg = &routeAgg{
				buckets:      make(map[int64]counters),
				modelTotals:  make(map[string]counters),
				modelBuckets: make(map[string]map[int64]counters),
			}
			aggs[routeId] = agg
		}
		addCounters(&agg.total, value)

		rb := agg.buckets[bucketTs]
		addCounters(&rb, value)
		agg.buckets[bucketTs] = rb

		mt := agg.modelTotals[modelName]
		addCounters(&mt, value)
		agg.modelTotals[modelName] = mt

		mb, ok := agg.modelBuckets[modelName]
		if !ok {
			mb = make(map[int64]counters)
			agg.modelBuckets[modelName] = mb
		}
		b := mb[bucketTs]
		addCounters(&b, value)
		mb[bucketTs] = b
	}

	for _, row := range rows {
		mergeSample(row.RouteLineId, row.ModelName, row.BucketTs, counters{
			requestCount:   row.RequestCount,
			successCount:   row.SuccessCount,
			totalLatencyMs: row.TotalLatencyMs,
			ttftSumMs:      row.TtftSumMs,
			ttftCount:      row.TtftCount,
			outputTokens:   row.OutputTokens,
			generationMs:   row.GenerationMs,
		})
	}

	hotRouteBuckets.Range(func(key, value any) bool {
		k := key.(routeBucketKey)
		if k.bucketTs < startTs || k.bucketTs > endTs {
			return true
		}
		if _, ok := allowedModelsByRoute[k.routeLineId]; !ok {
			return true
		}
		snap := value.(*atomicBucket).snapshot()
		if snap.requestCount == 0 {
			return true
		}
		mergeSample(k.routeLineId, k.model, k.bucketTs, snap)
		return true
	})

	buildSummary := func(routeId int, routeName string, isDefault bool, configuredModels []string) RouteSummary {
		routeIdStr := strconv.Itoa(routeId)
		agg := aggs[routeId]
		models := make([]RouteModelSummary, 0, len(configuredModels))
		seenModels := make(map[string]struct{}, len(configuredModels))

		for _, modelName := range configuredModels {
			if modelName == "" {
				continue
			}
			if _, seen := seenModels[modelName]; seen {
				continue
			}
			seenModels[modelName] = struct{}{}

			if agg != nil {
				if total, ok := agg.modelTotals[modelName]; ok && total.requestCount > 0 {
					recent := recentSuccessRates(agg.modelBuckets[modelName], routeRecentSparkLimit)
					if recent == nil {
						recent = []float64{}
					}
					models = append(models, RouteModelSummary{
						RouteLineId:        routeIdStr,
						RouteLineName:      routeName,
						ModelName:          modelName,
						HasData:            true,
						RequestCount:       total.requestCount,
						SuccessCount:       total.successCount,
						SuccessRate:        roundTwoDecimals(successRate(total)),
						AvgTtftMs:          avg(total.ttftSumMs, total.ttftCount),
						AvgLatencyMs:       avg(total.totalLatencyMs, total.requestCount),
						AvgTps:             roundTwoDecimals(avgTps(total)),
						RecentSuccessRates: recent,
					})
					continue
				}
			}

			models = append(models, RouteModelSummary{
				RouteLineId:        routeIdStr,
				RouteLineName:      routeName,
				ModelName:          modelName,
				HasData:            false,
				RecentSuccessRates: []float64{},
			})
		}

		// Privacy: sort deterministically by data presence and model name, never by request volume.
		sort.Slice(models, func(i, j int) bool {
			if models[i].HasData != models[j].HasData {
				return models[i].HasData
			}
			return models[i].ModelName < models[j].ModelName
		})

		if agg == nil || agg.total.requestCount == 0 {
			return RouteSummary{
				RouteLineId:        routeIdStr,
				RouteLineName:      routeName,
				IsDefault:          isDefault,
				HasData:            false,
				RecentSuccessRates: []float64{},
				Series:             []BucketPoint{},
				Models:             models,
			}
		}

		recent := recentSuccessRates(agg.buckets, routeRecentSparkLimit)
		if recent == nil {
			recent = []float64{}
		}
		return RouteSummary{
			RouteLineId:        routeIdStr,
			RouteLineName:      routeName,
			IsDefault:          isDefault,
			HasData:            true,
			RequestCount:       agg.total.requestCount,
			SuccessCount:       agg.total.successCount,
			SuccessRate:        roundTwoDecimals(successRate(agg.total)),
			AvgTtftMs:          avg(agg.total.ttftSumMs, agg.total.ttftCount),
			AvgLatencyMs:       avg(agg.total.totalLatencyMs, agg.total.requestCount),
			AvgTps:             roundTwoDecimals(avgTps(agg.total)),
			RecentSuccessRates: recent,
			Series:             buildBucketSeries(agg.buckets),
			Models:             models,
		}
	}

	results := make([]RouteSummary, 0, len(routeCatalog))
	for _, entry := range routeCatalog {
		if entry.RouteLineId <= 0 {
			continue
		}
		results = append(results, buildSummary(entry.RouteLineId, entry.RouteLineName, entry.IsDefault, entry.Models))
	}

	overview := RouteOverviewSummary{
		HasData: globalTotal.requestCount > 0,
		Series:  buildBucketSeries(globalBuckets),
	}
	if globalTotal.requestCount > 0 {
		overview.SuccessRate = roundTwoDecimals(successRate(globalTotal))
		overview.AvgTtftMs = avg(globalTotal.ttftSumMs, globalTotal.ttftCount)
		overview.AvgLatencyMs = avg(globalTotal.totalLatencyMs, globalTotal.requestCount)
		overview.AvgTps = roundTwoDecimals(avgTps(globalTotal))
	}

	return RouteSummaryAllResult{
		Summary: overview,
		Routes:  results,
	}, nil
}

func QueryModelRoutes(modelName string, hours int, routeCatalog []RouteCatalogEntry) (ModelRouteQueryResult, error) {
	hours = normalizeQueryHours(hours)
	endTs := time.Now().Unix()
	startTs := endTs - int64(hours)*3600

	routeIds := make([]int, 0, len(routeCatalog))
	routeIdSet := make(map[int]struct{}, len(routeCatalog))
	for _, entry := range routeCatalog {
		if entry.RouteLineId <= 0 {
			continue
		}
		if _, exists := routeIdSet[entry.RouteLineId]; exists {
			continue
		}
		routeIds = append(routeIds, entry.RouteLineId)
		routeIdSet[entry.RouteLineId] = struct{}{}
	}

	routeBuckets := make(map[int]map[int64]counters, len(routeIds))
	mergeBucket := func(routeId int, bucketTs int64, value counters) {
		if value.requestCount == 0 {
			return
		}
		buckets, ok := routeBuckets[routeId]
		if !ok {
			buckets = make(map[int64]counters)
			routeBuckets[routeId] = buckets
		}
		cur := buckets[bucketTs]
		addCounters(&cur, value)
		buckets[bucketTs] = cur
	}

	if len(routeIds) > 0 {
		rows, err := model.GetRoutePerfMetricsForModel(modelName, routeIds, startTs, endTs)
		if err != nil {
			return ModelRouteQueryResult{}, err
		}
		for _, row := range rows {
			mergeBucket(row.RouteLineId, row.BucketTs, counters{
				requestCount:   row.RequestCount,
				successCount:   row.SuccessCount,
				totalLatencyMs: row.TotalLatencyMs,
				ttftSumMs:      row.TtftSumMs,
				ttftCount:      row.TtftCount,
				outputTokens:   row.OutputTokens,
				generationMs:   row.GenerationMs,
			})
		}

		hotRouteBuckets.Range(func(key, value any) bool {
			k := key.(routeBucketKey)
			if k.model != modelName || k.bucketTs < startTs || k.bucketTs > endTs {
				return true
			}
			if _, ok := routeIdSet[k.routeLineId]; !ok {
				return true
			}
			snap := value.(*atomicBucket).snapshot()
			if snap.requestCount == 0 {
				return true
			}
			mergeBucket(k.routeLineId, k.bucketTs, snap)
			return true
		})
	}

	results := make([]ModelRouteResult, 0, len(routeCatalog))
	for _, entry := range routeCatalog {
		if entry.RouteLineId <= 0 {
			continue
		}
		routeIdStr := strconv.Itoa(entry.RouteLineId)
		buckets := routeBuckets[entry.RouteLineId]
		if len(buckets) == 0 {
			results = append(results, ModelRouteResult{
				RouteLineId:   routeIdStr,
				RouteLineName: entry.RouteLineName,
				IsDefault:     entry.IsDefault,
				HasData:       false,
				Series:        []BucketPoint{},
			})
			continue
		}

		timestamps := make([]int64, 0, len(buckets))
		for ts := range buckets {
			timestamps = append(timestamps, ts)
		}
		sort.Slice(timestamps, func(i, j int) bool {
			return timestamps[i] < timestamps[j]
		})

		total := counters{}
		series := make([]BucketPoint, 0, len(timestamps))
		for _, ts := range timestamps {
			v := buckets[ts]
			addCounters(&total, v)
			pt := bucketPoint(ts, v)
			pt.SuccessRate = roundTwoDecimals(pt.SuccessRate)
			pt.AvgTps = roundTwoDecimals(pt.AvgTps)
			series = append(series, pt)
		}

		results = append(results, ModelRouteResult{
			RouteLineId:   routeIdStr,
			RouteLineName: entry.RouteLineName,
			IsDefault:     entry.IsDefault,
			HasData:       total.requestCount > 0,
			AvgTtftMs:     avg(total.ttftSumMs, total.ttftCount),
			AvgLatencyMs:  avg(total.totalLatencyMs, total.requestCount),
			SuccessRate:   roundTwoDecimals(successRate(total)),
			AvgTps:        roundTwoDecimals(avgTps(total)),
			Series:        series,
		})
	}

	return ModelRouteQueryResult{
		ModelName:    modelName,
		SeriesSchema: seriesSchema,
		Routes:       results,
	}, nil
}
