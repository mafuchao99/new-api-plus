package model

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RoutePerfMetric stores aggregated relay performance metrics keyed by route line, model, and time bucket.
// RouteLineId == 0 represents legacy traffic that did not match a configured RouteLine.
type RoutePerfMetric struct {
	Id             int    `json:"id" gorm:"primaryKey"`
	RouteLineId    int    `json:"route_line_id" gorm:"uniqueIndex:idx_route_perf_line_model_bucket,priority:1;index:idx_route_perf_line_bucket,priority:1"`
	ModelName      string `json:"model_name" gorm:"size:128;uniqueIndex:idx_route_perf_line_model_bucket,priority:2"`
	BucketTs       int64  `json:"bucket_ts" gorm:"uniqueIndex:idx_route_perf_line_model_bucket,priority:3;index:idx_route_perf_line_bucket,priority:2;index:idx_route_perf_bucket_ts"`
	RequestCount   int64  `json:"-" gorm:"default:0"`
	SuccessCount   int64  `json:"-" gorm:"default:0"`
	TotalLatencyMs int64  `json:"-" gorm:"default:0"`
	TtftSumMs      int64  `json:"-" gorm:"default:0"`
	TtftCount      int64  `json:"-" gorm:"default:0"`
	OutputTokens   int64  `json:"-" gorm:"default:0"`
	GenerationMs   int64  `json:"-" gorm:"default:0"`
}

func (RoutePerfMetric) TableName() string {
	return "route_perf_metrics"
}

func UpsertRoutePerfMetric(metric *RoutePerfMetric) error {
	if metric == nil || metric.RequestCount == 0 {
		return nil
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "route_line_id"},
			{Name: "model_name"},
			{Name: "bucket_ts"},
		},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"request_count":    gorm.Expr("route_perf_metrics.request_count + ?", metric.RequestCount),
			"success_count":    gorm.Expr("route_perf_metrics.success_count + ?", metric.SuccessCount),
			"total_latency_ms": gorm.Expr("route_perf_metrics.total_latency_ms + ?", metric.TotalLatencyMs),
			"ttft_sum_ms":      gorm.Expr("route_perf_metrics.ttft_sum_ms + ?", metric.TtftSumMs),
			"ttft_count":       gorm.Expr("route_perf_metrics.ttft_count + ?", metric.TtftCount),
			"output_tokens":    gorm.Expr("route_perf_metrics.output_tokens + ?", metric.OutputTokens),
			"generation_ms":    gorm.Expr("route_perf_metrics.generation_ms + ?", metric.GenerationMs),
		}),
	}).Create(metric).Error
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
