package perfmetrics

import (
	"fmt"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/perf_metrics_setting"
)

func flushLoop() {
	for {
		interval := perf_metrics_setting.GetFlushIntervalMinutes()
		time.Sleep(time.Duration(interval) * time.Minute)
		setting := perf_metrics_setting.GetSetting()
		if !setting.Enabled {
			continue
		}
		flushCompletedBuckets()
		cleanupExpiredMetrics(setting.RetentionDays)
	}
}

func flushCompletedBuckets() {
	currentBucket := bucketStart(time.Now().Unix())
	hotBuckets.Range(func(key, value any) bool {
		k := key.(bucketKey)
		if k.bucketTs >= currentBucket {
			return true
		}

		bucket := value.(*scalarBucket)
		drained := bucket.drain()
		if drained.requestCount == 0 {
			deleteOldEmptyBucket(k, key)
			return true
		}

		err := model.UpsertPerfMetric(&model.PerfMetric{
			ModelName:      k.model,
			Group:          k.group,
			BucketTs:       k.bucketTs,
			RequestCount:   drained.requestCount,
			SuccessCount:   drained.successCount,
			TotalLatencyMs: drained.totalLatencyMs,
			TtftSumMs:      drained.ttftSumMs,
			TtftCount:      drained.ttftCount,
			OutputTokens:   drained.outputTokens,
			GenerationMs:   drained.generationMs,
		})
		if err != nil {
			bucket.addCounters(drained)
			common.SysError(fmt.Sprintf("failed to flush perf metric bucket model=%s group=%s bucket=%d: %s", k.model, k.group, k.bucketTs, err.Error()))
			return true
		}

		deleteOldEmptyBucket(k, key)
		return true
	})

	hotRouteBuckets.Range(func(key, value any) bool {
		k := key.(routeBucketKey)
		if k.bucketTs >= currentBucket {
			return true
		}

		bucket := value.(*routeBucket)
		drained := bucket.drain()
		if drained.requestCount == 0 && histogramTotal(drained.ttftHist) == 0 && histogramTotal(drained.latencyHist) == 0 {
			deleteOldEmptyRouteBucket(k, key)
			return true
		}

		err := model.UpsertRoutePerfMetric(&model.RoutePerfMetric{
			RouteLineId:      k.routeLineId,
			ModelName:        k.model,
			BucketTs:         k.bucketTs,
			RequestCount:     drained.requestCount,
			SuccessCount:     drained.successCount,
			TotalLatencyMs:   drained.totalLatencyMs,
			TtftSumMs:        drained.ttftSumMs,
			TtftCount:        drained.ttftCount,
			OutputTokens:     drained.outputTokens,
			GenerationMs:     drained.generationMs,
			HistTtftSumMs:    drained.histTtftSumMs,
			HistLatencySumMs: drained.histLatencySumMs,
			TtftHist:         model.EncodePerfHistogramJSON(drained.ttftHist),
			LatencyHist:      model.EncodePerfHistogramJSON(drained.latencyHist),
		})
		if err != nil {
			bucket.addCounters(drained)
			common.SysError(fmt.Sprintf("failed to flush route perf metric bucket route=%d model=%s bucket=%d: %s", k.routeLineId, k.model, k.bucketTs, err.Error()))
			return true
		}

		deleteOldEmptyRouteBucket(k, key)
		return true
	})
}

func deleteOldEmptyBucket(k bucketKey, rawKey any) {
	if k.bucketTs < bucketStart(time.Now().Add(-24*time.Hour).Unix()) {
		hotBuckets.Delete(rawKey)
	}
}

func deleteOldEmptyRouteBucket(k routeBucketKey, rawKey any) {
	if k.bucketTs < bucketStart(time.Now().Add(-24*time.Hour).Unix()) {
		hotRouteBuckets.Delete(rawKey)
	}
}

func cleanupExpiredMetrics(retentionDays int) {
	if retentionDays <= 0 {
		return
	}
	cutoff := time.Now().Add(-time.Duration(retentionDays) * 24 * time.Hour).Unix()
	if err := model.DeletePerfMetricsBefore(cutoff); err != nil {
		common.SysError("failed to cleanup expired perf metrics: " + err.Error())
	}
	if err := model.DeleteRoutePerfMetricsBefore(cutoff); err != nil {
		common.SysError("failed to cleanup expired route perf metrics: " + err.Error())
	}
}

func redisCounters(values map[string]string) counters {
	return counters{
		requestCount:   parseRedisInt(values["req"]),
		successCount:   parseRedisInt(values["ok"]),
		totalLatencyMs: parseRedisInt(values["lat"]),
		ttftSumMs:      parseRedisInt(values["ttft"]),
		ttftCount:      parseRedisInt(values["ttft_n"]),
		outputTokens:   parseRedisInt(values["out"]),
		generationMs:   parseRedisInt(values["gen_ms"]),
	}
}

func parseRedisInt(value string) int64 {
	if value == "" {
		return 0
	}
	parsed, _ := strconv.ParseInt(value, 10, 64)
	return parsed
}
