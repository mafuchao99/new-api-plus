package common

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestTimingBuildBreakdownStreamingWithThinking(t *testing.T) {
	now := time.Now()
	start := now.Add(-10 * time.Second)
	ingress := start.Add(-2450 * time.Millisecond)

	timing := &RequestTiming{}
	timing.InitIngress(ingress, start)
	timing.firstAttemptStartNs.Store((40 * time.Millisecond).Nanoseconds())
	a := &AttemptTiming{startNs: (40 * time.Millisecond).Nanoseconds()}
	a.upstreamSentNs.Store((120 * time.Millisecond).Nanoseconds())
	a.upstreamHeaderNs.Store((980 * time.Millisecond).Nanoseconds())
	a.firstReasoningNs.Store((5180 * time.Millisecond).Nanoseconds())
	a.firstOutputNs.Store((6900 * time.Millisecond).Nanoseconds())
	a.responseEndNs.Store((9900 * time.Millisecond).Nanoseconds())
	timing.current.Store(a)

	b := timing.BuildBreakdown(start, start.Add(5180*time.Millisecond), true)
	require.NotNil(t, b)
	assert.Equal(t, int64(2450), b.IngressMs)
	assert.Equal(t, int64(120), b.GatewayMs)
	assert.Equal(t, int64(0), b.RetryMs)
	assert.Equal(t, int64(860), b.UpstreamTTFBMs)
	assert.Equal(t, int64(4200), b.WaitMs)
	assert.Equal(t, int64(1720), b.ThinkingMs)
	assert.Equal(t, int64(3000), b.OutputMs)
	assert.True(t, b.HasThinking)
	// Milestones share the same HTTP ingress (T0) origin as TotalMs and the waterfall.
	assert.Equal(t, int64(7630), b.FirstReasoningMs) // 2450 + 5180
	assert.Equal(t, int64(9350), b.FirstOutputMs)    // 2450 + 6900
	assert.Equal(t, int64(12350), b.TotalMs)
	assert.Equal(t, b.TotalMs, b.IngressMs+b.GatewayMs+b.RetryMs+b.UpstreamTTFBMs+b.WaitMs+b.ThinkingMs+b.OutputMs)
}

func TestRequestTimingBuildBreakdownWithRetryIsolatesOrphanedAttempt(t *testing.T) {
	start := time.Now().Add(-15 * time.Second)

	timing := &RequestTiming{}
	timing.firstAttemptStartNs.Store((80 * time.Millisecond).Nanoseconds())
	firstAttempt := &AttemptTiming{startNs: (80 * time.Millisecond).Nanoseconds()}
	firstAttempt.upstreamSentNs.Store((150 * time.Millisecond).Nanoseconds())
	firstAttempt.upstreamHeaderNs.Store((2000 * time.Millisecond).Nanoseconds())
	firstAttempt.firstReasoningNs.Store((2500 * time.Millisecond).Nanoseconds())
	timing.current.Store(firstAttempt)

	// BeginAttempt replaces the current attempt pointer cleanly.
	timing.BeginAttempt(start)
	secondAttempt := timing.CurrentAttempt()
	require.NotNil(t, secondAttempt)
	assert.NotSame(t, firstAttempt, secondAttempt)
	assert.Equal(t, int64(0), secondAttempt.upstreamSentNs.Load())
	assert.Equal(t, int64(0), secondAttempt.upstreamHeaderNs.Load())
	assert.Equal(t, int64(0), secondAttempt.firstReasoningNs.Load())
	assert.Equal(t, int64(0), secondAttempt.firstOutputNs.Load())
	assert.Equal(t, int64(0), secondAttempt.responseEndNs.Load())

	// A delayed goroutine from attempt 0 writing into its captured handle
	// must never contaminate attempt 1.
	firstAttempt.MarkFirstOutputAt((2600 * time.Millisecond).Nanoseconds())
	assert.False(t, secondAttempt.HasFirstOutput())

	// Populate deterministic offsets on attempt 1.
	secondAttempt.startNs = (3500 * time.Millisecond).Nanoseconds()
	secondAttempt.upstreamSentNs.Store((3540 * time.Millisecond).Nanoseconds())
	secondAttempt.upstreamHeaderNs.Store((3950 * time.Millisecond).Nanoseconds())
	secondAttempt.firstOutputNs.Store((5150 * time.Millisecond).Nanoseconds())
	secondAttempt.responseEndNs.Store((9150 * time.Millisecond).Nanoseconds())

	b := timing.BuildBreakdown(start, start.Add(5150*time.Millisecond), true)
	require.NotNil(t, b)
	assert.Equal(t, int64(120), b.GatewayMs) // 80ms pre-loop + 40ms winning attempt
	assert.Equal(t, int64(3420), b.RetryMs)  // 3500ms - 80ms
	assert.Equal(t, int64(410), b.UpstreamTTFBMs)
	assert.Equal(t, int64(1200), b.WaitMs)
	assert.Equal(t, int64(0), b.ThinkingMs)
	assert.False(t, b.HasThinking)
	assert.Equal(t, int64(4000), b.OutputMs)
	assert.Equal(t, int64(9150), b.TotalMs)
}

func TestRequestTimingBuildBreakdownNonStreamingAndMissingUpstream(t *testing.T) {
	start := time.Now().Add(-3 * time.Second)

	// Missing upstream marks or nil receiver returns nil.
	var nilTiming *RequestTiming
	assert.Nil(t, nilTiming.BuildBreakdown(start, time.Time{}, false))
	empty := &RequestTiming{}
	assert.Nil(t, empty.BuildBreakdown(start, time.Time{}, false))

	// Non-streaming splits gateway, upstream headers+compute, and body read/write.
	ns := &RequestTiming{}
	a := ns.CurrentAttempt()
	a.upstreamSentNs.Store((30 * time.Millisecond).Nanoseconds())
	a.upstreamHeaderNs.Store((1830 * time.Millisecond).Nanoseconds())
	a.responseEndNs.Store((1860 * time.Millisecond).Nanoseconds())

	b := ns.BuildBreakdown(start, time.Time{}, false)
	require.NotNil(t, b)
	assert.Equal(t, int64(30), b.GatewayMs)
	assert.Equal(t, int64(1800), b.UpstreamTTFBMs)
	assert.Equal(t, int64(0), b.WaitMs)
	assert.Equal(t, int64(0), b.ThinkingMs)
	assert.Equal(t, int64(30), b.OutputMs)
	assert.False(t, b.HasThinking)
	assert.Equal(t, int64(1860), b.TotalMs)
}

func TestRequestTimingExplicitClassifierSuppressesMetadataFRTFallback(t *testing.T) {
	start := time.Now().Add(-5 * time.Second)

	// Explicit classifier with metadata-only stream (no output classified):
	// FirstResponseTime must NOT fabricate FirstOutputMs.
	explicit := &RequestTiming{}
	a := explicit.CurrentAttempt()
	a.MarkExplicitClassifier()
	a.upstreamSentNs.Store((20 * time.Millisecond).Nanoseconds())
	a.upstreamHeaderNs.Store((220 * time.Millisecond).Nanoseconds())
	a.responseEndNs.Store((2220 * time.Millisecond).Nanoseconds())

	eb := explicit.BuildBreakdown(start, start.Add(500*time.Millisecond), true)
	require.NotNil(t, eb)
	assert.Equal(t, int64(0), eb.FirstOutputMs)
	assert.Equal(t, int64(2000), eb.WaitMs)
	assert.Equal(t, int64(0), eb.OutputMs)
	assert.Equal(t, int64(2220), eb.TotalMs)

	// Legacy adaptor (no explicit classifier) still falls back to FRT,
	// rejecting stale FRT from before attempt start.
	legacy := &RequestTiming{}
	la := &AttemptTiming{startNs: (1000 * time.Millisecond).Nanoseconds()}
	legacy.firstAttemptStartNs.Store((20 * time.Millisecond).Nanoseconds())
	la.upstreamSentNs.Store((1020 * time.Millisecond).Nanoseconds())
	la.upstreamHeaderNs.Store((1220 * time.Millisecond).Nanoseconds())
	la.responseEndNs.Store((3220 * time.Millisecond).Nanoseconds())
	legacy.current.Store(la)

	// Stale FRT from attempt 0 (500ms < 1000ms attemptStart) is rejected.
	staleB := legacy.BuildBreakdown(start, start.Add(500*time.Millisecond), true)
	require.NotNil(t, staleB)
	assert.Equal(t, int64(0), staleB.FirstOutputMs)
	assert.Equal(t, int64(2000), staleB.WaitMs)
	assert.Equal(t, int64(0), staleB.OutputMs)

	// Valid FRT on winning attempt (1720ms) is used.
	validB := legacy.BuildBreakdown(start, start.Add(1720*time.Millisecond), true)
	require.NotNil(t, validB)
	assert.Equal(t, int64(1720), validB.FirstOutputMs)
	assert.Equal(t, int64(500), validB.WaitMs)
	assert.Equal(t, int64(1500), validB.OutputMs)
}

func TestRequestTimingCumulativeBoundaryRoundingRemainsAdditive(t *testing.T) {
	start := time.Now().Add(-5 * time.Second)
	timing := &RequestTiming{}
	// Every stage has fractional milliseconds (e.g. 0.6ms) so independent
	// truncation would drift by several ms from TotalMs.
	timing.ingressDurationNs.Store(int64(10.6 * float64(time.Millisecond)))
	timing.firstAttemptStartNs.Store(int64(5.6 * float64(time.Millisecond)))
	a := &AttemptTiming{startNs: int64(15.2 * float64(time.Millisecond))}
	a.upstreamSentNs.Store(int64(20.8 * float64(time.Millisecond)))
	a.upstreamHeaderNs.Store(int64(40.4 * float64(time.Millisecond)))
	a.firstReasoningNs.Store(int64(70.9 * float64(time.Millisecond)))
	a.firstOutputNs.Store(int64(100.3 * float64(time.Millisecond)))
	a.responseEndNs.Store(int64(150.7 * float64(time.Millisecond)))
	timing.current.Store(a)

	b := timing.BuildBreakdown(start, time.Time{}, true)
	require.NotNil(t, b)
	stageSum := b.IngressMs + b.GatewayMs + b.RetryMs + b.UpstreamTTFBMs + b.WaitMs + b.ThinkingMs + b.OutputMs
	assert.Equal(t, b.TotalMs, stageSum)
}
