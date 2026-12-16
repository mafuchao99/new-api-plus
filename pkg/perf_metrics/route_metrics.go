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

func QueryRouteSummaryAll(hours int, routeCatalog []RouteCatalogEntry) (RouteSummaryAllResult, error) {
	hours = normalizeQueryHours(hours)
	endTs := time.Now().Unix()
	startTs := endTs - int64(hours)*3600

	allowedIds := make([]int, 0, len(routeCatalog)+1)
	allowedSet := make(map[int]struct{}, len(routeCatalog)+1)
	allowedIds = append(allowedIds, 0)
	allowedSet[0] = struct{}{}
	for _, entry := range routeCatalog {
		if entry.RouteLineId <= 0 {
			continue
		}
		if _, exists := allowedSet[entry.RouteLineId]; exists {
			continue
		}
		allowedIds = append(allowedIds, entry.RouteLineId)
		allowedSet[entry.RouteLineId] = struct{}{}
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
	mergeSample := func(routeId int, modelName string, bucketTs int64, value counters) {
		if value.requestCount == 0 || modelName == "" {
			return
		}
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
		if _, ok := allowedSet[k.routeLineId]; !ok {
			return true
		}
		snap := value.(*atomicBucket).snapshot()
		if snap.requestCount == 0 {
			return true
		}
		mergeSample(k.routeLineId, k.model, k.bucketTs, snap)
		return true
	})

	buildSummary := func(routeId int, routeName string, isDefault bool, isUnbound bool, configuredModels []string) RouteSummary {
		routeIdStr := strconv.Itoa(routeId)
		agg := aggs[routeId]
		models := make([]RouteModelSummary, 0)
		seenModels := make(map[string]struct{})

		if agg != nil {
			for modelName, total := range agg.modelTotals {
				if total.requestCount == 0 {
					continue
				}
				seenModels[modelName] = struct{}{}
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
			}
		}

		for _, modelName := range configuredModels {
			if modelName == "" {
				continue
			}
			if _, seen := seenModels[modelName]; seen {
				continue
			}
			seenModels[modelName] = struct{}{}
			models = append(models, RouteModelSummary{
				RouteLineId:        routeIdStr,
				RouteLineName:      routeName,
				ModelName:          modelName,
				HasData:            false,
				RecentSuccessRates: []float64{},
			})
		}

		sort.Slice(models, func(i, j int) bool {
			if models[i].HasData != models[j].HasData {
				return models[i].HasData
			}
			if models[i].RequestCount != models[j].RequestCount {
				return models[i].RequestCount > models[j].RequestCount
			}
			return models[i].ModelName < models[j].ModelName
		})

		if agg == nil || agg.total.requestCount == 0 {
			return RouteSummary{
				RouteLineId:        routeIdStr,
				RouteLineName:      routeName,
				IsDefault:          isDefault,
				IsUnbound:          isUnbound,
				HasData:            false,
				RecentSuccessRates: []float64{},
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
			IsUnbound:          isUnbound,
			HasData:            true,
			RequestCount:       agg.total.requestCount,
			SuccessCount:       agg.total.successCount,
			SuccessRate:        roundTwoDecimals(successRate(agg.total)),
			AvgTtftMs:          avg(agg.total.ttftSumMs, agg.total.ttftCount),
			AvgLatencyMs:       avg(agg.total.totalLatencyMs, agg.total.requestCount),
			AvgTps:             roundTwoDecimals(avgTps(agg.total)),
			RecentSuccessRates: recent,
			Models:             models,
		}
	}

	results := make([]RouteSummary, 0, len(routeCatalog)+1)
	for _, entry := range routeCatalog {
		if entry.RouteLineId <= 0 {
			continue
		}
		results = append(results, buildSummary(entry.RouteLineId, entry.RouteLineName, entry.IsDefault, false, entry.Models))
	}

	if unboundAgg := aggs[0]; unboundAgg != nil && unboundAgg.total.requestCount > 0 {
		results = append(results, buildSummary(0, "", false, true, nil))
	}

	return RouteSummaryAllResult{Routes: results}, nil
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
