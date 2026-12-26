package common

import (
	"sync/atomic"
	"time"
)

// TimingBreakdown is the JSON-serializable per-request millisecond timing
// breakdown written to logs.other["timing"] for latency diagnostics.
//
// All milestones (FirstReasoningMs, FirstOutputMs) and TotalMs share the same
// origin: HTTP ingress (T0), so they align directly with the waterfall bar.
type TimingBreakdown struct {
	IngressMs        int64 `json:"ingress_ms,omitempty"`
	GatewayMs        int64 `json:"gateway_ms,omitempty"`
	RetryMs          int64 `json:"retry_ms,omitempty"`
	UpstreamTTFBMs   int64 `json:"upstream_ttfb_ms,omitempty"`
	WaitMs           int64 `json:"wait_ms,omitempty"`
	ThinkingMs       int64 `json:"thinking_ms,omitempty"`
	OutputMs         int64 `json:"output_ms,omitempty"`
	FirstReasoningMs int64 `json:"first_reasoning_ms,omitempty"`
	FirstOutputMs    int64 `json:"first_output_ms,omitempty"`
	TotalMs          int64 `json:"total_ms"`
	HasThinking      bool  `json:"has_thinking,omitempty"`
}

// AttemptTiming isolates all per-attempt upstream and streaming timestamps so
// a delayed goroutine from a prior failed attempt can never corrupt a retry.
type AttemptTiming struct {
	startNs            int64
	explicitClassifier atomic.Bool
	upstreamSentNs     atomic.Int64
	upstreamHeaderNs   atomic.Int64
	firstReasoningNs   atomic.Int64
	firstOutputNs      atomic.Int64
	responseEndNs      atomic.Int64
}

// RequestTiming records lock-free monotonic nanosecond offsets relative to
// RelayInfo.StartTime across the lifecycle of a relay request.
//
// Must be held by pointer on RelayInfo so shallow copies of RelayInfo never
// copy atomic fields. All methods are nil-receiver safe.
type RequestTiming struct {
	ingressDurationNs   atomic.Int64
	firstAttemptStartNs atomic.Int64
	current             atomic.Pointer[AttemptTiming]
}

func offsetSinceStart(startTime time.Time) int64 {
	if startTime.IsZero() {
		return 0
	}
	ns := time.Since(startTime).Nanoseconds()
	if ns < 1 {
		return 1
	}
	return ns
}

// OffsetSinceStart returns a positive monotonic nanosecond offset relative to
// startTime (0 if startTime is zero), suitable for stamping frame arrival times.
func OffsetSinceStart(startTime time.Time) int64 {
	return offsetSinceStart(startTime)
}

func (t *RequestTiming) ensureCurrent() *AttemptTiming {
	if t == nil {
		return nil
	}
	if cur := t.current.Load(); cur != nil {
		return cur
	}
	fresh := &AttemptTiming{}
	if t.current.CompareAndSwap(nil, fresh) {
		return fresh
	}
	return t.current.Load()
}

// CurrentAttempt returns the active attempt handle so stream workers capture
// and write only to their own attempt even across retries.
func (t *RequestTiming) CurrentAttempt() *AttemptTiming {
	return t.ensureCurrent()
}

// InitIngress records the monotonic duration between HTTP ingress (Gin RequestId
// middleware) and RelayInfo.StartTime (after client body read & initial routing).
func (t *RequestTiming) InitIngress(ingressTime, startTime time.Time) {
	if t == nil || ingressTime.IsZero() || startTime.IsZero() {
		return
	}
	ns := startTime.Sub(ingressTime).Nanoseconds()
	if ns > 0 {
		t.ingressDurationNs.Store(ns)
	}
}

// BeginAttempt starts a new isolated attempt in the relay retry loop.
// Prior failed attempts roll into retry_ms while the new attempt starts clean.
func (t *RequestTiming) BeginAttempt(startTime time.Time) {
	if t == nil || startTime.IsZero() {
		return
	}
	nowNs := offsetSinceStart(startTime)
	t.firstAttemptStartNs.CompareAndSwap(0, nowNs)
	t.current.Store(&AttemptTiming{startNs: nowNs})
}

// MarkExplicitClassifier indicates that the active protocol stream handler
// explicitly classifies reasoning vs. visible output, so BuildBreakdown must
// not fabricate a visible output milestone from generic FirstResponseTime.
func (t *RequestTiming) MarkExplicitClassifier() {
	if a := t.ensureCurrent(); a != nil {
		a.explicitClassifier.Store(true)
	}
}

// MarkUpstreamRequestStart stamps the moment right before client.Do(req).
func (t *RequestTiming) MarkUpstreamRequestStart(startTime time.Time) {
	if t == nil || startTime.IsZero() {
		return
	}
	a := t.ensureCurrent()
	a.upstreamSentNs.Store(offsetSinceStart(startTime))
	a.upstreamHeaderNs.Store(0)
}

// MarkUpstreamResponseHeaders stamps the moment client.Do(req) returned headers.
func (t *RequestTiming) MarkUpstreamResponseHeaders(startTime time.Time) {
	if t == nil || startTime.IsZero() {
		return
	}
	a := t.ensureCurrent()
	if a.upstreamHeaderNs.Load() > 0 {
		return
	}
	a.upstreamHeaderNs.CompareAndSwap(0, offsetSinceStart(startTime))
}

// MarkFirstReasoning stamps the arrival of the first visible reasoning/thinking chunk.
func (t *RequestTiming) MarkFirstReasoning(startTime time.Time) {
	if t == nil || startTime.IsZero() {
		return
	}
	t.ensureCurrent().MarkFirstReasoningAt(offsetSinceStart(startTime))
}

// MarkFirstOutput stamps the arrival of the first visible answer or tool chunk.
func (t *RequestTiming) MarkFirstOutput(startTime time.Time) {
	if t == nil || startTime.IsZero() {
		return
	}
	t.ensureCurrent().MarkFirstOutputAt(offsetSinceStart(startTime))
}

// MarkFirstReasoningAt records a pre-captured monotonic offset (e.g. from the
// SSE scanner) on this specific attempt using an O(1) atomic-load fast path.
func (a *AttemptTiming) MarkFirstReasoningAt(offsetNs int64) {
	if a == nil || offsetNs <= 0 || a.firstReasoningNs.Load() > 0 {
		return
	}
	a.firstReasoningNs.CompareAndSwap(0, offsetNs)
}

// MarkFirstOutputAt records a pre-captured monotonic offset (e.g. from the
// SSE scanner) on this specific attempt using an O(1) atomic-load fast path.
func (a *AttemptTiming) MarkFirstOutputAt(offsetNs int64) {
	if a == nil || offsetNs <= 0 || a.firstOutputNs.Load() > 0 {
		return
	}
	a.firstOutputNs.CompareAndSwap(0, offsetNs)
}

// MarkExplicitClassifier marks this specific attempt as explicitly classified.
func (a *AttemptTiming) MarkExplicitClassifier() {
	if a != nil {
		a.explicitClassifier.Store(true)
	}
}

// HasFirstOutput reports whether visible non-reasoning output has been recorded
// on this attempt, allowing hot paths to skip further classification in O(1).
func (a *AttemptTiming) HasFirstOutput() bool {
	if a == nil {
		return true
	}
	return a.firstOutputNs.Load() > 0
}

// HasFirstOutput checks the currently active attempt.
func (t *RequestTiming) HasFirstOutput() bool {
	if t == nil {
		return true
	}
	if cur := t.current.Load(); cur != nil {
		return cur.firstOutputNs.Load() > 0
	}
	return false
}

// MarkResponseEnd stamps completion of upstream response delivery (immediately
// after DoResponse / stream delivery and before billing/DB writes).
func (t *RequestTiming) MarkResponseEnd(startTime time.Time) {
	if t == nil || startTime.IsZero() {
		return
	}
	a := t.ensureCurrent()
	a.responseEndNs.Store(offsetSinceStart(startTime))
}

func roundNsToMs(ns int64) int64 {
	if ns <= 0 {
		return 0
	}
	return (ns + int64(time.Millisecond)/2) / int64(time.Millisecond)
}

// BuildBreakdown computes the additive millisecond breakdown for logs.other["timing"].
// Cumulative boundaries are rounded before differencing so adjacent stage
// durations sum strictly to TotalMs with no truncation drift.
// Returns nil when no upstream request timing was captured.
func (t *RequestTiming) BuildBreakdown(startTime, firstResponseTime time.Time, isStream bool) *TimingBreakdown {
	if t == nil || startTime.IsZero() {
		return nil
	}
	a := t.current.Load()
	if a == nil {
		return nil
	}
	upstreamSentNs := a.upstreamSentNs.Load()
	upstreamHeaderNs := a.upstreamHeaderNs.Load()
	if upstreamSentNs <= 0 || upstreamHeaderNs < upstreamSentNs {
		return nil
	}

	endNs := a.responseEndNs.Load()
	if endNs < upstreamHeaderNs {
		endNs = offsetSinceStart(startTime)
		if endNs < upstreamHeaderNs {
			endNs = upstreamHeaderNs
		}
	}

	firstAttemptNs := t.firstAttemptStartNs.Load()
	attemptStartNs := a.startNs

	var gatewayNs, retryNs int64
	if firstAttemptNs > 0 && attemptStartNs >= firstAttemptNs && upstreamSentNs >= attemptStartNs {
		gatewayNs = firstAttemptNs + (upstreamSentNs - attemptStartNs)
		retryNs = attemptStartNs - firstAttemptNs
	} else {
		gatewayNs = upstreamSentNs
	}

	upstreamTTFBNs := upstreamHeaderNs - upstreamSentNs
	ingressNs := t.ingressDurationNs.Load()

	var (
		waitNs           int64
		thinkingNs       int64
		outputNs         int64
		firstReasoningNs int64
		firstOutputNs    int64
		hasThinking      bool
	)

	if isStream {
		rNs := a.firstReasoningNs.Load()
		oNs := a.firstOutputNs.Load()
		if rNs > 0 && rNs < upstreamHeaderNs {
			rNs = upstreamHeaderNs
		}
		if oNs > 0 && oNs < upstreamHeaderNs {
			oNs = upstreamHeaderNs
		}
		if rNs > endNs {
			rNs = endNs
		}
		if oNs > endNs {
			oNs = endNs
		}

		if rNs > 0 && (oNs == 0 || rNs < oNs) {
			hasThinking = true
			firstReasoningNs = rNs
			waitNs = rNs - upstreamHeaderNs
			if oNs > 0 {
				firstOutputNs = oNs
				thinkingNs = oNs - rNs
				outputNs = endNs - oNs
			} else {
				thinkingNs = endNs - rNs
			}
		} else if oNs > 0 {
			firstOutputNs = oNs
			waitNs = oNs - upstreamHeaderNs
			outputNs = endNs - oNs
		} else if !a.explicitClassifier.Load() && firstResponseTime.After(startTime) {
			// Legacy adaptors without explicit output classification fall back to FRT,
			// rejecting stale timestamps from before the winning attempt.
			anchorNs := firstResponseTime.Sub(startTime).Nanoseconds()
			if anchorNs >= attemptStartNs {
				if anchorNs < upstreamHeaderNs {
					anchorNs = upstreamHeaderNs
				}
				if anchorNs > endNs {
					anchorNs = endNs
				}
				firstOutputNs = anchorNs
				waitNs = anchorNs - upstreamHeaderNs
				outputNs = endNs - anchorNs
			} else {
				waitNs = endNs - upstreamHeaderNs
			}
		} else {
			waitNs = endNs - upstreamHeaderNs
		}
	} else {
		outputNs = endNs - upstreamHeaderNs
	}

	// Cumulative boundary rounding keeps stage durations strictly additive to TotalMs.
	c1 := ingressNs
	c2 := c1 + gatewayNs
	c3 := c2 + retryNs
	c4 := c3 + upstreamTTFBNs
	c5 := c4 + waitNs
	c6 := c5 + thinkingNs
	c7 := c6 + outputNs

	m1 := roundNsToMs(c1)
	m2 := roundNsToMs(c2)
	m3 := roundNsToMs(c3)
	m4 := roundNsToMs(c4)
	m5 := roundNsToMs(c5)
	m6 := roundNsToMs(c6)
	m7 := roundNsToMs(c7)

	thinkingMs := m6 - m5
	b := &TimingBreakdown{
		IngressMs:      m1,
		GatewayMs:      m2 - m1,
		RetryMs:        m3 - m2,
		UpstreamTTFBMs: m4 - m3,
		WaitMs:         m5 - m4,
		ThinkingMs:     thinkingMs,
		OutputMs:       m7 - m6,
		HasThinking:    hasThinking && thinkingMs > 0,
	}
	if !b.HasThinking {
		b.ThinkingMs = 0
	}
	if firstReasoningNs > 0 {
		b.FirstReasoningMs = roundNsToMs(ingressNs + firstReasoningNs)
	}
	if firstOutputNs > 0 {
		b.FirstOutputMs = roundNsToMs(ingressNs + firstOutputNs)
	}

	totalMs := m7
	if totalMs <= 0 {
		totalMs = 1
	}
	b.TotalMs = totalMs
	return b
}
