package perfmetrics

import (
	"math"
	"sort"

	"github.com/QuantumNous/new-api/model"
)

const (
	HistogramBucketCount = model.PerfHistogramBucketCount
	// Suppress 15-bucket histogram distributions below this sample size to avoid
	// noisy charts and trivial small-sample volume probing on public endpoints.
	minHistogramDistributionSamples = 10
)

type histogramBucketSpec struct {
	label string
	maxMs int64 // 0 denotes the unbounded upper tail bucket (+Inf)
}

var histogramSpecs = [HistogramBucketCount]histogramBucketSpec{
	{label: "≤0.5s", maxMs: 500},
	{label: "0.5-1s", maxMs: 1_000},
	{label: "1-2s", maxMs: 2_000},
	{label: "2-3s", maxMs: 3_000},
	{label: "3-5s", maxMs: 5_000},
	{label: "5-8s", maxMs: 8_000},
	{label: "8-12s", maxMs: 12_000},
	{label: "12-16s", maxMs: 16_000},
	{label: "16-20s", maxMs: 20_000},
	{label: "20-30s", maxMs: 30_000},
	{label: "30-45s", maxMs: 45_000},
	{label: "45-60s", maxMs: 60_000},
	{label: "60-90s", maxMs: 90_000},
	{label: "90-120s", maxMs: 120_000},
	{label: ">120s", maxMs: 0},
}

const finiteBucketCount = HistogramBucketCount - 1

func histogramBucketIndex(ms int64) int {
	if ms <= 0 {
		return 0
	}
	return sort.Search(finiteBucketCount, func(i int) bool {
		return ms <= histogramSpecs[i].maxMs
	})
}

func addHistogram(dst *[HistogramBucketCount]int64, src [HistogramBucketCount]int64) {
	for i := range dst {
		dst[i] += src[i]
	}
}

func histogramTotal(buckets [HistogramBucketCount]int64) int64 {
	var total int64
	for _, c := range buckets {
		if c > 0 {
			total += c
		}
	}
	return total
}

// histogramQuantileMs estimates quantile q in [0, 1] using linear interpolation within
// the bucket containing rank = q * total. When the quantile falls in the unbounded
// upper tail bucket (>120s), it returns (lastFiniteBound, true) so callers can display
// ">120s" and position markers on the overflow bucket.
func histogramQuantileMs(buckets [HistogramBucketCount]int64, total int64, q float64) (int64, bool) {
	if total <= 0 {
		return 0, false
	}
	if q <= 0 {
		q = 0
	} else if q >= 1 {
		q = 1
	}

	rank := q * float64(total)
	var cum int64
	var prevBound int64

	for i, count := range buckets {
		if count <= 0 {
			if histogramSpecs[i].maxMs > 0 {
				prevBound = histogramSpecs[i].maxMs
			}
			continue
		}
		nextCum := cum + count
		if float64(nextCum) >= rank {
			upper := histogramSpecs[i].maxMs
			if upper <= 0 {
				return prevBound, true
			}
			fraction := (rank - float64(cum)) / float64(count)
			if fraction < 0 {
				fraction = 0
			} else if fraction > 1 {
				fraction = 1
			}
			return int64(math.Round(float64(prevBound) + fraction*float64(upper-prevBound))), false
		}
		cum = nextCum
		if histogramSpecs[i].maxMs > 0 {
			prevBound = histogramSpecs[i].maxMs
		}
	}
	return prevBound, false
}

func computePercentiles(buckets [HistogramBucketCount]int64, histSumMs int64) *LatencyPercentiles {
	total := histogramTotal(buckets)
	if total <= 0 {
		return nil
	}
	p30, p30Over := histogramQuantileMs(buckets, total, 0.30)
	p50, p50Over := histogramQuantileMs(buckets, total, 0.50)
	p90, p90Over := histogramQuantileMs(buckets, total, 0.90)
	p95, p95Over := histogramQuantileMs(buckets, total, 0.95)
	p99, p99Over := histogramQuantileMs(buckets, total, 0.99)
	var meanMs int64
	if histSumMs > 0 {
		meanMs = histSumMs / total
	}
	return &LatencyPercentiles{
		P30Ms:       p30,
		P50Ms:       p50,
		P90Ms:       p90,
		P95Ms:       p95,
		P99Ms:       p99,
		MeanMs:      meanMs,
		P30Overflow: p30Over,
		P50Overflow: p50Over,
		P90Overflow: p90Over,
		P95Overflow: p95Over,
		P99Overflow: p99Over,
	}
}

// buildHistogramDistribution returns privacy-safe bucket shares (percentages only,
// never raw request counts) when enough samples exist to produce a meaningful
// distribution without trivial single-request volume probing.
func buildHistogramDistribution(buckets [HistogramBucketCount]int64) []LatencyHistogramBucket {
	total := histogramTotal(buckets)
	if total < minHistogramDistributionSamples {
		return nil
	}
	result := make([]LatencyHistogramBucket, HistogramBucketCount)
	var running int64
	totalFloat := float64(total)
	for i, count := range buckets {
		if count > 0 {
			running += count
		}
		share := math.Round(float64(max(count, 0))/totalFloat*1000) / 10
		cum := math.Round(float64(running)/totalFloat*1000) / 10
		result[i] = LatencyHistogramBucket{
			Label:    histogramSpecs[i].label,
			MaxMs:    histogramSpecs[i].maxMs,
			SharePct: share,
			CumPct:   cum,
		}
	}
	return result
}
