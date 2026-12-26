package model

import (
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PerfHistogramBucketCount is the fixed number of latency buckets stored per histogram.
// Bounds (in ms) are defined in pkg/perf_metrics/histogram.go.
const PerfHistogramBucketCount = 15

// RoutePerfMetric stores aggregated relay performance metrics keyed by route line, model, and time bucket.
// RouteLineId == 0 represents legacy traffic that did not match a configured RouteLine.
type RoutePerfMetric struct {
	Id               int    `json:"id" gorm:"primaryKey"`
	RouteLineId      int    `json:"route_line_id" gorm:"uniqueIndex:idx_route_perf_line_model_bucket,priority:1;index:idx_route_perf_line_bucket,priority:1"`
	ModelName        string `json:"model_name" gorm:"size:128;uniqueIndex:idx_route_perf_line_model_bucket,priority:2"`
	BucketTs         int64  `json:"bucket_ts" gorm:"uniqueIndex:idx_route_perf_line_model_bucket,priority:3;index:idx_route_perf_line_bucket,priority:2;index:idx_route_perf_bucket_ts"`
	RequestCount     int64  `json:"-" gorm:"default:0"`
	SuccessCount     int64  `json:"-" gorm:"default:0"`
	TotalLatencyMs   int64  `json:"-" gorm:"default:0"`
	TtftSumMs        int64  `json:"-" gorm:"default:0"`
	TtftCount        int64  `json:"-" gorm:"default:0"`
	OutputTokens     int64  `json:"-" gorm:"default:0"`
	GenerationMs     int64  `json:"-" gorm:"default:0"`
	HistTtftSumMs    int64  `json:"-" gorm:"default:0"`
	HistLatencySumMs int64  `json:"-" gorm:"default:0"`
	TtftHist         string `json:"-" gorm:"type:text"`
	LatencyHist      string `json:"-" gorm:"type:text"`
}

func (RoutePerfMetric) TableName() string {
	return "route_perf_metrics"
}

// ParsePerfHistogramJSON decodes a persisted histogram JSON array into a fixed-size bucket array.
// Empty, malformed, or mismatched-length strings safely return an empty zeroed histogram.
func ParsePerfHistogramJSON(raw string) ([PerfHistogramBucketCount]int64, bool) {
	var out [PerfHistogramBucketCount]int64
	if raw == "" {
		return out, false
	}
	var slice []int64
	if err := common.UnmarshalJsonStr(raw, &slice); err != nil || len(slice) != PerfHistogramBucketCount {
		return out, false
	}
	hasAny := false
	for i, v := range slice {
		if v > 0 {
			out[i] = v
			hasAny = true
		}
	}
	return out, hasAny
}

// EncodePerfHistogramJSON serializes a fixed-size bucket array into compact JSON.
// Returns an empty string when all buckets are zero to avoid unnecessary storage.
func EncodePerfHistogramJSON(buckets [PerfHistogramBucketCount]int64) string {
	hasAny := false
	for _, v := range buckets {
		if v > 0 {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return ""
	}
	data, err := common.Marshal(buckets[:])
	if err != nil {
		return ""
	}
	return string(data)
}

func mergePerfHistogramJSON(existingRaw, deltaRaw string) string {
	if deltaRaw == "" {
		return existingRaw
	}
	if existingRaw == "" {
		return deltaRaw
	}
	base, baseOk := ParsePerfHistogramJSON(existingRaw)
	delta, deltaOk := ParsePerfHistogramJSON(deltaRaw)
	if !deltaOk {
		return existingRaw
	}
	if !baseOk {
		return deltaRaw
	}
	for i := range base {
		base[i] += delta[i]
	}
	return EncodePerfHistogramJSON(base)
}

func UpsertRoutePerfMetric(metric *RoutePerfMetric) error {
	if metric == nil || (metric.RequestCount == 0 && metric.TtftHist == "" && metric.LatencyHist == "") {
		return nil
	}
	// Fast path when no histogram payloads need read-modify-write merging.
	if metric.TtftHist == "" && metric.LatencyHist == "" {
		return DB.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "route_line_id"},
				{Name: "model_name"},
				{Name: "bucket_ts"},
			},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"request_count":       gorm.Expr("route_perf_metrics.request_count + ?", metric.RequestCount),
				"success_count":       gorm.Expr("route_perf_metrics.success_count + ?", metric.SuccessCount),
				"total_latency_ms":    gorm.Expr("route_perf_metrics.total_latency_ms + ?", metric.TotalLatencyMs),
				"ttft_sum_ms":         gorm.Expr("route_perf_metrics.ttft_sum_ms + ?", metric.TtftSumMs),
				"ttft_count":          gorm.Expr("route_perf_metrics.ttft_count + ?", metric.TtftCount),
				"output_tokens":       gorm.Expr("route_perf_metrics.output_tokens + ?", metric.OutputTokens),
				"generation_ms":       gorm.Expr("route_perf_metrics.generation_ms + ?", metric.GenerationMs),
				"hist_ttft_sum_ms":    gorm.Expr("route_perf_metrics.hist_ttft_sum_ms + ?", metric.HistTtftSumMs),
				"hist_latency_sum_ms": gorm.Expr("route_perf_metrics.hist_latency_sum_ms + ?", metric.HistLatencySumMs),
			}),
		}).Create(metric).Error
	}

	// Ensure row existence with a zero-valued placeholder (never relying on RowsAffected,
	// because MySQL with clientFoundRows=true reports 1 affected row on ON DUPLICATE KEY
	// UPDATE id=id), then acquire a record lock and atomically merge all counters & histograms.
	return DB.Transaction(func(tx *gorm.DB) error {
		placeholder := RoutePerfMetric{
			RouteLineId: metric.RouteLineId,
			ModelName:   metric.ModelName,
			BucketTs:    metric.BucketTs,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "route_line_id"},
				{Name: "model_name"},
				{Name: "bucket_ts"},
			},
			DoNothing: true,
		}).Create(&placeholder).Error; err != nil {
			return err
		}

		var existing RoutePerfMetric
		if err := lockForUpdate(tx).
			Where("route_line_id = ? AND model_name = ? AND bucket_ts = ?", metric.RouteLineId, metric.ModelName, metric.BucketTs).
			Take(&existing).Error; err != nil {
			return err
		}

		mergedTtftHist := mergePerfHistogramJSON(existing.TtftHist, metric.TtftHist)
		mergedLatencyHist := mergePerfHistogramJSON(existing.LatencyHist, metric.LatencyHist)
		return tx.Model(&RoutePerfMetric{}).
			Where("id = ?", existing.Id).
			Updates(map[string]interface{}{
				"request_count":       existing.RequestCount + metric.RequestCount,
				"success_count":       existing.SuccessCount + metric.SuccessCount,
				"total_latency_ms":    existing.TotalLatencyMs + metric.TotalLatencyMs,
				"ttft_sum_ms":         existing.TtftSumMs + metric.TtftSumMs,
				"ttft_count":          existing.TtftCount + metric.TtftCount,
				"output_tokens":       existing.OutputTokens + metric.OutputTokens,
				"generation_ms":       existing.GenerationMs + metric.GenerationMs,
				"hist_ttft_sum_ms":    existing.HistTtftSumMs + metric.HistTtftSumMs,
				"hist_latency_sum_ms": existing.HistLatencySumMs + metric.HistLatencySumMs,
				"ttft_hist":           mergedTtftHist,
				"latency_hist":        mergedLatencyHist,
			}).Error
	})
}

func GetRoutePerfMetricsForModel(modelName string, routeLineIds []int, startTs int64, endTs int64) ([]RoutePerfMetric, error) {
	var metrics []RoutePerfMetric
	if routeLineIds != nil && len(routeLineIds) == 0 {
		return metrics, nil
	}
	query := DB.Model(&RoutePerfMetric{}).
		Where("model_name = ? AND bucket_ts >= ? AND bucket_ts <= ?", modelName, startTs, endTs)
	if routeLineIds != nil {
		query = query.Where("route_line_id IN ?", routeLineIds)
	}
	err := query.Order("bucket_ts ASC").Find(&metrics).Error
	return metrics, err
}

func GetRoutePerfMetricsBucketsAll(startTs int64, endTs int64, routeLineIds []int) ([]RoutePerfMetric, error) {
	var metrics []RoutePerfMetric
	if routeLineIds != nil && len(routeLineIds) == 0 {
		return metrics, nil
	}
	query := DB.Model(&RoutePerfMetric{}).
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if routeLineIds != nil {
		query = query.Where("route_line_id IN ?", routeLineIds)
	}
	err := query.Order("bucket_ts ASC").Find(&metrics).Error
	return metrics, err
}

func DeleteRoutePerfMetricsBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Where("bucket_ts < ?", cutoffTs).Delete(&RoutePerfMetric{}).Error
}
