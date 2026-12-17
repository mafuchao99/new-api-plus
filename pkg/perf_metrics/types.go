package perfmetrics

import "sync/atomic"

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

type BucketPoint struct {
	Ts           int64   `json:"ts"`
	AvgTtftMs    int64   `json:"avg_ttft_ms"`
	AvgLatencyMs int64   `json:"avg_latency_ms"`
	SuccessRate  float64 `json:"success_rate"`
	AvgTps       float64 `json:"avg_tps"`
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
	RouteLineId        string    `json:"route_line_id"`
	RouteLineName      string    `json:"route_line_name"`
	ModelName          string    `json:"model_name"`
	HasData            bool      `json:"has_data"`
	RequestCount       int64     `json:"-"`
	SuccessCount       int64     `json:"-"`
	SuccessRate        float64   `json:"success_rate"`
	AvgTtftMs          int64     `json:"avg_ttft_ms"`
	AvgLatencyMs       int64     `json:"avg_latency_ms"`
	AvgTps             float64   `json:"avg_tps"`
	RecentSuccessRates []float64 `json:"recent_success_rates"`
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
}

type RouteOverviewSummary struct {
	HasData      bool          `json:"has_data"`
	SuccessRate  float64       `json:"success_rate"`
	AvgTtftMs    int64         `json:"avg_ttft_ms"`
	AvgLatencyMs int64         `json:"avg_latency_ms"`
	AvgTps       float64       `json:"avg_tps"`
	Series       []BucketPoint `json:"series"`
}

type RouteSummaryAllResult struct {
	Summary RouteOverviewSummary `json:"summary"`
	Routes  []RouteSummary       `json:"routes"`
}

type ModelRouteResult struct {
	RouteLineId   string        `json:"route_line_id"`
	RouteLineName string        `json:"route_line_name"`
	IsDefault     bool          `json:"is_default,omitempty"`
	HasData       bool          `json:"has_data"`
	AvgTtftMs     int64         `json:"avg_ttft_ms"`
	AvgLatencyMs  int64         `json:"avg_latency_ms"`
	SuccessRate   float64       `json:"success_rate"`
	AvgTps        float64       `json:"avg_tps"`
	Series        []BucketPoint `json:"series"`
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

type atomicBucket struct {
	requestCount   atomic.Int64
	successCount   atomic.Int64
	totalLatencyMs atomic.Int64
	ttftSumMs      atomic.Int64
	ttftCount      atomic.Int64
	outputTokens   atomic.Int64
	generationMs   atomic.Int64
}

func (b *atomicBucket) add(sample Sample) {
	b.requestCount.Add(1)
	if sample.Success {
		b.successCount.Add(1)
	}
	if sample.LatencyMs > 0 {
		b.totalLatencyMs.Add(sample.LatencyMs)
	}
	if sample.HasTtft && sample.TtftMs >= 0 {
		b.ttftSumMs.Add(sample.TtftMs)
		b.ttftCount.Add(1)
	}
	if sample.OutputTokens > 0 && sample.GenerationMs > 0 {
		b.outputTokens.Add(sample.OutputTokens)
		b.generationMs.Add(sample.GenerationMs)
	}
}

func (b *atomicBucket) snapshot() counters {
	return counters{
		requestCount:   b.requestCount.Load(),
		successCount:   b.successCount.Load(),
		totalLatencyMs: b.totalLatencyMs.Load(),
		ttftSumMs:      b.ttftSumMs.Load(),
		ttftCount:      b.ttftCount.Load(),
		outputTokens:   b.outputTokens.Load(),
		generationMs:   b.generationMs.Load(),
	}
}

func (b *atomicBucket) drain() counters {
	return counters{
		requestCount:   b.requestCount.Swap(0),
		successCount:   b.successCount.Swap(0),
		totalLatencyMs: b.totalLatencyMs.Swap(0),
		ttftSumMs:      b.ttftSumMs.Swap(0),
		ttftCount:      b.ttftCount.Swap(0),
		outputTokens:   b.outputTokens.Swap(0),
		generationMs:   b.generationMs.Swap(0),
	}
}

func (b *atomicBucket) addCounters(c counters) {
	if c.requestCount != 0 {
		b.requestCount.Add(c.requestCount)
	}
	if c.successCount != 0 {
		b.successCount.Add(c.successCount)
	}
	if c.totalLatencyMs != 0 {
		b.totalLatencyMs.Add(c.totalLatencyMs)
	}
	if c.ttftSumMs != 0 {
		b.ttftSumMs.Add(c.ttftSumMs)
	}
	if c.ttftCount != 0 {
		b.ttftCount.Add(c.ttftCount)
	}
	if c.outputTokens != 0 {
		b.outputTokens.Add(c.outputTokens)
	}
	if c.generationMs != 0 {
		b.generationMs.Add(c.generationMs)
	}
}
