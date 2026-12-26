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

func addRouteCounters(dst *routeCounters, src routeCounters) {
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
	dst.histTtftSumMs += src.histTtftSumMs
	dst.histLatencySumMs += src.histLatencySumMs
	addHistogram(&dst.ttftHist, src.ttftHist)
	addHistogram(&dst.latencyHist, src.latencyHist)
}

func roundTwoDecimals(v float64) float64 {
	return math.Round(v*100) / 100
}

func routeBucketPoint(ts int64, value routeCounters) BucketPoint {
	return BucketPoint{
		Ts:                 ts,
		AvgTtftMs:          avg(value.ttftSumMs, value.ttftCount),
		AvgLatencyMs:       avg(value.totalLatencyMs, value.requestCount),
		SuccessRate:        successRate(value.counters),
		AvgTps:             avgTps(value.counters),
		TtftPercentiles:    computePercentiles(value.ttftHist, value.histTtftSumMs),
		LatencyPercentiles: computePercentiles(value.latencyHist, value.histLatencySumMs),
	}
}

func buildRouteBucketSeries(buckets map[int64]routeCounters) []BucketPoint {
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
		pt := routeBucketPoint(ts, buckets[ts])
		pt.SuccessRate = roundTwoDecimals(pt.SuccessRate)
		pt.AvgTps = roundTwoDecimals(pt.AvgTps)
		series = append(series, pt)
	}
	return series
}

func recentRateSuccessRates(buckets map[int64]rateCounter, limit int) []float64 {
	if len(buckets) == 0 || limit <= 0 {
		return nil
	}
	timestamps := make([]int64, 0, len(buckets))
	for ts := range buckets {
		timestamps = append(timestamps, ts)
	}
	sort.Slice(timestamps, func(i, j int) bool {
		return timestamps[i] < timestamps[j]
	})
	if len(timestamps) > limit {
		timestamps = timestamps[len(timestamps)-limit:]
	}
	rates := make([]float64, 0, len(timestamps))
	for _, ts := range timestamps {
		rc := buckets[ts]
		if rc.requestCount <= 0 {
			rates = append(rates, 0)
			continue
		}
		rate := float64(rc.successCount) / float64(rc.requestCount) * 100
		rates = append(rates, roundTwoDecimals(rate))
	}
	return rates
}

func recentRouteSuccessRates(buckets map[int64]routeCounters, limit int) []float64 {
	if len(buckets) == 0 || limit <= 0 {
		return nil
	}
	timestamps := make([]int64, 0, len(buckets))
	for ts := range buckets {
		timestamps = append(timestamps, ts)
	}
	sort.Slice(timestamps, func(i, j int) bool {
		return timestamps[i] < timestamps[j]
	})
	if len(timestamps) > limit {
		timestamps = timestamps[len(timestamps)-limit:]
	}
	rates := make([]float64, 0, len(timestamps))
	for _, ts := range timestamps {
		rates = append(rates, roundTwoDecimals(successRate(buckets[ts].counters)))
	}
	return rates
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
		if _, exists := allowedModelsByRoute[entry.RouteLineId]; !exists {
			allowedIds = append(allowedIds, entry.RouteLineId)
			allowedModelsByRoute[entry.RouteLineId] = make(map[string]struct{}, len(entry.Models))
		}
		modelSet := allowedModelsByRoute[entry.RouteLineId]
		for _, m := range entry.Models {
			if m != "" {
				modelSet[m] = struct{}{}
			}
		}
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
		total            routeCounters
		buckets          map[int64]routeCounters
		modelTotals      map[string]routeCounters
		modelRateBuckets map[string]map[int64]rateCounter
	}
	aggs := make(map[int]*routeAgg, len(allowedIds))
	globalTotal := routeCounters{}
	globalBuckets := make(map[int64]routeCounters)

	isVisibleModel := func(routeId int, modelName string) bool {
		if modelName == "" {
			return false
		}
		modelSet, ok := allowedModelsByRoute[routeId]
		if !ok {
			return false
		}
		_, allowed := modelSet[modelName]
		return allowed
	}

	mergeSample := func(routeId int, modelName string, bucketTs int64, value routeCounters) {
		if value.requestCount == 0 {
			return
		}

		addRouteCounters(&globalTotal, value)
		gb := globalBuckets[bucketTs]
		addRouteCounters(&gb, value)
		globalBuckets[bucketTs] = gb

		agg, ok := aggs[routeId]
		if !ok {
			agg = &routeAgg{
				buckets:          make(map[int64]routeCounters),
				modelTotals:      make(map[string]routeCounters),
				modelRateBuckets: make(map[string]map[int64]rateCounter),
			}
			aggs[routeId] = agg
		}
		addRouteCounters(&agg.total, value)

		rb := agg.buckets[bucketTs]
		addRouteCounters(&rb, value)
		agg.buckets[bucketTs] = rb

		mt := agg.modelTotals[modelName]
		addRouteCounters(&mt, value)
		agg.modelTotals[modelName] = mt

		// Keep only lightweight request/success counters per (model, bucketTs) for sparklines.
		mb, ok := agg.modelRateBuckets[modelName]
		if !ok {
			mb = make(map[int64]rateCounter)
			agg.modelRateBuckets[modelName] = mb
		}
		rc := mb[bucketTs]
		rc.requestCount += value.requestCount
		rc.successCount += value.successCount
		mb[bucketTs] = rc
	}

	for _, row := range rows {
		if row.RequestCount == 0 || !isVisibleModel(row.RouteLineId, row.ModelName) {
			continue
		}
		ttftHist, _ := model.ParsePerfHistogramJSON(row.TtftHist)
		latencyHist, _ := model.ParsePerfHistogramJSON(row.LatencyHist)
		mergeSample(row.RouteLineId, row.ModelName, row.BucketTs, routeCounters{
			counters: counters{
				requestCount:   row.RequestCount,
				successCount:   row.SuccessCount,
				totalLatencyMs: row.TotalLatencyMs,
				ttftSumMs:      row.TtftSumMs,
				ttftCount:      row.TtftCount,
				outputTokens:   row.OutputTokens,
				generationMs:   row.GenerationMs,
			},
			histTtftSumMs:    row.HistTtftSumMs,
			histLatencySumMs: row.HistLatencySumMs,
			ttftHist:         ttftHist,
			latencyHist:      latencyHist,
		})
	}

	hotRouteBuckets.Range(func(key, value any) bool {
		k := key.(routeBucketKey)
		if k.bucketTs < startTs || k.bucketTs > endTs {
			return true
		}
		if !isVisibleModel(k.routeLineId, k.model) {
			return true
		}
		snap := value.(*routeBucket).snapshot()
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
					recent := recentRateSuccessRates(agg.modelRateBuckets[modelName], routeRecentSparkLimit)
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
						SuccessRate:        roundTwoDecimals(successRate(total.counters)),
						AvgTtftMs:          avg(total.ttftSumMs, total.ttftCount),
						AvgLatencyMs:       avg(total.totalLatencyMs, total.requestCount),
						AvgTps:             roundTwoDecimals(avgTps(total.counters)),
						RecentSuccessRates: recent,
						TtftPercentiles:    computePercentiles(total.ttftHist, total.histTtftSumMs),
						LatencyPercentiles: computePercentiles(total.latencyHist, total.histLatencySumMs),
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

		recent := recentRouteSuccessRates(agg.buckets, routeRecentSparkLimit)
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
			SuccessRate:        roundTwoDecimals(successRate(agg.total.counters)),
			AvgTtftMs:          avg(agg.total.ttftSumMs, agg.total.ttftCount),
			AvgLatencyMs:       avg(agg.total.totalLatencyMs, agg.total.requestCount),
			AvgTps:             roundTwoDecimals(avgTps(agg.total.counters)),
			RecentSuccessRates: recent,
			Series:             buildRouteBucketSeries(agg.buckets),
			Models:             models,
			TtftPercentiles:    computePercentiles(agg.total.ttftHist, agg.total.histTtftSumMs),
			LatencyPercentiles: computePercentiles(agg.total.latencyHist, agg.total.histLatencySumMs),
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
		Series:  buildRouteBucketSeries(globalBuckets),
	}
	if globalTotal.requestCount > 0 {
		overview.SuccessRate = roundTwoDecimals(successRate(globalTotal.counters))
		overview.AvgTtftMs = avg(globalTotal.ttftSumMs, globalTotal.ttftCount)
		overview.AvgLatencyMs = avg(globalTotal.totalLatencyMs, globalTotal.requestCount)
		overview.AvgTps = roundTwoDecimals(avgTps(globalTotal.counters))
		overview.TtftPercentiles = computePercentiles(globalTotal.ttftHist, globalTotal.histTtftSumMs)
		overview.LatencyPercentiles = computePercentiles(globalTotal.latencyHist, globalTotal.histLatencySumMs)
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

	routeBuckets := make(map[int]map[int64]routeCounters, len(routeIds))
	mergeBucket := func(routeId int, bucketTs int64, value routeCounters) {
		if value.requestCount == 0 {
			return
		}
		buckets, ok := routeBuckets[routeId]
		if !ok {
			buckets = make(map[int64]routeCounters)
			routeBuckets[routeId] = buckets
		}
		cur := buckets[bucketTs]
		addRouteCounters(&cur, value)
		buckets[bucketTs] = cur
	}

	if len(routeIds) > 0 {
		rows, err := model.GetRoutePerfMetricsForModel(modelName, routeIds, startTs, endTs)
		if err != nil {
			return ModelRouteQueryResult{}, err
		}
		for _, row := range rows {
			if row.RequestCount == 0 {
				continue
			}
			ttftHist, _ := model.ParsePerfHistogramJSON(row.TtftHist)
			latencyHist, _ := model.ParsePerfHistogramJSON(row.LatencyHist)
			mergeBucket(row.RouteLineId, row.BucketTs, routeCounters{
				counters: counters{
					requestCount:   row.RequestCount,
					successCount:   row.SuccessCount,
					totalLatencyMs: row.TotalLatencyMs,
					ttftSumMs:      row.TtftSumMs,
					ttftCount:      row.TtftCount,
					outputTokens:   row.OutputTokens,
					generationMs:   row.GenerationMs,
				},
				histTtftSumMs:    row.HistTtftSumMs,
				histLatencySumMs: row.HistLatencySumMs,
				ttftHist:         ttftHist,
				latencyHist:      latencyHist,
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
			snap := value.(*routeBucket).snapshot()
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

		total := routeCounters{}
		series := make([]BucketPoint, 0, len(timestamps))
		for _, ts := range timestamps {
			v := buckets[ts]
			addRouteCounters(&total, v)
			pt := routeBucketPoint(ts, v)
			pt.SuccessRate = roundTwoDecimals(pt.SuccessRate)
			pt.AvgTps = roundTwoDecimals(pt.AvgTps)
			series = append(series, pt)
		}

		results = append(results, ModelRouteResult{
			RouteLineId:        routeIdStr,
			RouteLineName:      entry.RouteLineName,
			IsDefault:          entry.IsDefault,
			HasData:            total.requestCount > 0,
			AvgTtftMs:          avg(total.ttftSumMs, total.ttftCount),
			AvgLatencyMs:       avg(total.totalLatencyMs, total.requestCount),
			SuccessRate:        roundTwoDecimals(successRate(total.counters)),
			AvgTps:             roundTwoDecimals(avgTps(total.counters)),
			Series:             series,
			TtftPercentiles:    computePercentiles(total.ttftHist, total.histTtftSumMs),
			LatencyPercentiles: computePercentiles(total.latencyHist, total.histLatencySumMs),
			TtftHistogram:      buildHistogramDistribution(total.ttftHist),
			LatencyHistogram:   buildHistogramDistribution(total.latencyHist),
		})
	}

	return ModelRouteQueryResult{
		ModelName:    modelName,
		SeriesSchema: seriesSchema,
		Routes:       results,
	}, nil
}
