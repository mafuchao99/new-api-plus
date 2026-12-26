package perfmetrics

import "sync"

type Store interface {
	Record(sample Sample)
	Query(params QueryParams) (QueryResult, error)
}

type Sample struct {
	Model        string
	Group        string
	RouteLineId  int
	LatencyMs    int64
	TtftMs       int64
	HasTtft      bool
	Success      bool
	OutputTokens int64
	GenerationMs int64
}

type QueryParams struct {
	Model string
	Group string
	Hours int
}

type LatencyPercentiles struct {
	P30Ms       int64 `json:"p30_ms"`
	P50Ms       int64 `json:"p50_ms"`
	P90Ms       int64 `json:"p90_ms"`
	P95Ms       int64 `json:"p95_ms"`
	P99Ms       int64 `json:"p99_ms"`
	MeanMs      int64 `json:"mean_ms,omitempty"`
	P30Overflow bool  `json:"p30_overflow,omitempty"`
	P50Overflow bool  `json:"p50_overflow,omitempty"`
	P90Overflow bool  `json:"p90_overflow,omitempty"`
	P95Overflow bool  `json:"p95_overflow,omitempty"`
	P99Overflow bool  `json:"p99_overflow,omitempty"`
}

type LatencyHistogramBucket struct {
	Label    string  `json:"label"`
	MaxMs    int64   `json:"max_ms"`
	SharePct float64 `json:"share_pct"`
	CumPct   float64 `json:"cum_pct"`
}

type BucketPoint struct {
	Ts                 int64               `json:"ts"`
	AvgTtftMs          int64               `json:"avg_ttft_ms"`
	AvgLatencyMs       int64               `json:"avg_latency_ms"`
	SuccessRate        float64             `json:"success_rate"`
	AvgTps             float64             `json:"avg_tps"`
	TtftPercentiles    *LatencyPercentiles `json:"ttft_percentiles,omitempty"`
	LatencyPercentiles *LatencyPercentiles `json:"latency_percentiles,omitempty"`
}

type GroupResult struct {
	Group        string        `json:"group"`
	AvgTtftMs    int64         `json:"avg_ttft_ms"`
	AvgLatencyMs int64         `json:"avg_latency_ms"`
	SuccessRate  float64       `json:"success_rate"`
	AvgTps       float64       `json:"avg_tps"`
	Series       []BucketPoint `json:"series"`
}

type QueryResult struct {
	ModelName    string        `json:"model_name"`
	SeriesSchema string        `json:"series_schema"`
	Groups       []GroupResult `json:"groups"`
}

type ModelSummary struct {
	ModelName          string    `json:"model_name"`
	AvgLatencyMs       int64     `json:"avg_latency_ms"`
	SuccessRate        float64   `json:"success_rate"`
	AvgTps             float64   `json:"avg_tps"`
	RecentSuccessRates []float64 `json:"recent_success_rates,omitempty"`
	RequestCount       int64     `json:"-"`
}

type SummaryAllResult struct {
	Models []ModelSummary `json:"models"`
}

type RouteCatalogEntry struct {
	RouteLineId   int
	RouteLineName string
	IsDefault     bool
	Models        []string
}

type RouteModelSummary struct {
	RouteLineId        string              `json:"route_line_id"`
	RouteLineName      string              `json:"route_line_name"`
	ModelName          string              `json:"model_name"`
	HasData            bool                `json:"has_data"`
	RequestCount       int64               `json:"-"`
	SuccessCount       int64               `json:"-"`
	SuccessRate        float64             `json:"success_rate"`
	AvgTtftMs          int64               `json:"avg_ttft_ms"`
	AvgLatencyMs       int64               `json:"avg_latency_ms"`
	AvgTps             float64             `json:"avg_tps"`
	RecentSuccessRates []float64           `json:"recent_success_rates"`
	TtftPercentiles    *LatencyPercentiles `json:"ttft_percentiles,omitempty"`
	LatencyPercentiles *LatencyPercentiles `json:"latency_percentiles,omitempty"`
}

type RouteSummary struct {
	RouteLineId        string              `json:"route_line_id"`
	RouteLineName      string              `json:"route_line_name"`
	IsDefault          bool                `json:"is_default,omitempty"`
	IsUnbound          bool                `json:"is_unbound,omitempty"`
	HasData            bool                `json:"has_data"`
	RequestCount       int64               `json:"-"`
	SuccessCount       int64               `json:"-"`
	SuccessRate        float64             `json:"success_rate"`
	AvgTtftMs          int64               `json:"avg_ttft_ms"`
	AvgLatencyMs       int64               `json:"avg_latency_ms"`
	AvgTps             float64             `json:"avg_tps"`
	RecentSuccessRates []float64           `json:"recent_success_rates"`
	Series             []BucketPoint       `json:"series"`
	Models             []RouteModelSummary `json:"models"`
	TtftPercentiles    *LatencyPercentiles `json:"ttft_percentiles,omitempty"`
	LatencyPercentiles *LatencyPercentiles `json:"latency_percentiles,omitempty"`
}

type RouteOverviewSummary struct {
	HasData            bool                `json:"has_data"`
	SuccessRate        float64             `json:"success_rate"`
	AvgTtftMs          int64               `json:"avg_ttft_ms"`
	AvgLatencyMs       int64               `json:"avg_latency_ms"`
	AvgTps             float64             `json:"avg_tps"`
	Series             []BucketPoint       `json:"series"`
	TtftPercentiles    *LatencyPercentiles `json:"ttft_percentiles,omitempty"`
	LatencyPercentiles *LatencyPercentiles `json:"latency_percentiles,omitempty"`
}

type RouteSummaryAllResult struct {
	Summary RouteOverviewSummary `json:"summary"`
	Routes  []RouteSummary       `json:"routes"`
}

type ModelRouteResult struct {
	RouteLineId        string                   `json:"route_line_id"`
	RouteLineName      string                   `json:"route_line_name"`
	IsDefault          bool                     `json:"is_default,omitempty"`
	HasData            bool                     `json:"has_data"`
	AvgTtftMs          int64                    `json:"avg_ttft_ms"`
	AvgLatencyMs       int64                    `json:"avg_latency_ms"`
	SuccessRate        float64                  `json:"success_rate"`
	AvgTps             float64                  `json:"avg_tps"`
	Series             []BucketPoint            `json:"series"`
	TtftPercentiles    *LatencyPercentiles      `json:"ttft_percentiles,omitempty"`
	LatencyPercentiles *LatencyPercentiles      `json:"latency_percentiles,omitempty"`
	TtftHistogram      []LatencyHistogramBucket `json:"ttft_histogram,omitempty"`
	LatencyHistogram   []LatencyHistogramBucket `json:"latency_histogram,omitempty"`
}

type ModelRouteQueryResult struct {
	ModelName    string             `json:"model_name"`
	SeriesSchema string             `json:"series_schema"`
	Routes       []ModelRouteResult `json:"routes"`
}

type bucketKey struct {
	model    string
	group    string
	bucketTs int64
}

type routeBucketKey struct {
	routeLineId int
	model       string
	bucketTs    int64
}

type counters struct {
	requestCount   int64
	successCount   int64
	totalLatencyMs int64
	ttftSumMs      int64
	ttftCount      int64
	outputTokens   int64
	generationMs   int64
}

type routeCounters struct {
	counters
	histTtftSumMs    int64
	histLatencySumMs int64
	ttftHist         [HistogramBucketCount]int64
	latencyHist      [HistogramBucketCount]int64
}

type rateCounter struct {
	requestCount int64
	successCount int64
}

// scalarBucket synchronizes all scalar counters as one atomic unit for group metrics.
type scalarBucket struct {
	mu   sync.Mutex
	data counters
}

func (b *scalarBucket) add(sample Sample) {
	b.mu.Lock()
	b.data.requestCount++
	if sample.Success {
		b.data.successCount++
	}
	if sample.LatencyMs > 0 {
		b.data.totalLatencyMs += sample.LatencyMs
	}
	if sample.HasTtft && sample.TtftMs >= 0 {
		b.data.ttftSumMs += sample.TtftMs
		b.data.ttftCount++
	}
	if sample.OutputTokens > 0 && sample.GenerationMs > 0 {
		b.data.outputTokens += sample.OutputTokens
		b.data.generationMs += sample.GenerationMs
	}
	b.mu.Unlock()
}

func (b *scalarBucket) snapshot() counters {
	b.mu.Lock()
	out := b.data
	b.mu.Unlock()
	return out
}

func (b *scalarBucket) drain() counters {
	b.mu.Lock()
	out := b.data
	b.data = counters{}
	b.mu.Unlock()
	return out
}

func (b *scalarBucket) addCounters(c counters) {
	b.mu.Lock()
	b.data.requestCount += c.requestCount
	b.data.successCount += c.successCount
	b.data.totalLatencyMs += c.totalLatencyMs
	b.data.ttftSumMs += c.ttftSumMs
	b.data.ttftCount += c.ttftCount
	b.data.outputTokens += c.outputTokens
	b.data.generationMs += c.generationMs
	b.mu.Unlock()
}

// routeBucket synchronizes scalar counters and histograms together per (route, model, bucket)
// so concurrent recording, snapshotting, and draining never observe torn state or drop samples.
type routeBucket struct {
	mu   sync.Mutex
	data routeCounters
}

func (b *routeBucket) add(sample Sample) {
	b.mu.Lock()
	b.data.requestCount++
	if sample.Success {
		b.data.successCount++
	}
	if sample.LatencyMs > 0 {
		b.data.totalLatencyMs += sample.LatencyMs
	}
	if sample.Success && sample.LatencyMs >= 0 {
		b.data.latencyHist[histogramBucketIndex(sample.LatencyMs)]++
		b.data.histLatencySumMs += sample.LatencyMs
	}
	if sample.HasTtft && sample.TtftMs >= 0 {
		b.data.ttftSumMs += sample.TtftMs
		b.data.ttftCount++
		if sample.Success {
			b.data.ttftHist[histogramBucketIndex(sample.TtftMs)]++
			b.data.histTtftSumMs += sample.TtftMs
		}
	}
	if sample.OutputTokens > 0 && sample.GenerationMs > 0 {
		b.data.outputTokens += sample.OutputTokens
		b.data.generationMs += sample.GenerationMs
	}
	b.mu.Unlock()
}

func (b *routeBucket) snapshot() routeCounters {
	b.mu.Lock()
	out := b.data
	b.mu.Unlock()
	return out
}

func (b *routeBucket) drain() routeCounters {
	b.mu.Lock()
	out := b.data
	b.data = routeCounters{}
	b.mu.Unlock()
	return out
}

func (b *routeBucket) addCounters(c routeCounters) {
	b.mu.Lock()
	b.data.requestCount += c.requestCount
	b.data.successCount += c.successCount
	b.data.totalLatencyMs += c.totalLatencyMs
	b.data.ttftSumMs += c.ttftSumMs
	b.data.ttftCount += c.ttftCount
	b.data.outputTokens += c.outputTokens
	b.data.generationMs += c.generationMs
	b.data.histTtftSumMs += c.histTtftSumMs
	b.data.histLatencySumMs += c.histLatencySumMs
	addHistogram(&b.data.ttftHist, c.ttftHist)
	addHistogram(&b.data.latencyHist, c.latencyHist)
	b.mu.Unlock()
}
