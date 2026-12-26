package helper

import (
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// StreamResult is passed to each dataHandler invocation, providing methods
// to record soft errors, signal fatal stops, or mark normal completion.
// StreamScannerHandler checks IsStopped() after each callback invocation.
type StreamResult struct {
	status        *relaycommon.StreamStatus
	timingAttempt *relaycommon.AttemptTiming
	arrivedNs     int64
	stopped       bool
}

func newStreamResult(status *relaycommon.StreamStatus, attempt *relaycommon.AttemptTiming) *StreamResult {
	return &StreamResult{
		status:        status,
		timingAttempt: attempt,
	}
}

// TimingAttempt returns the isolated AttemptTiming for the current stream
// attempt, preventing stale callbacks from writing into a later retry.
func (r *StreamResult) TimingAttempt() *relaycommon.AttemptTiming {
	if r == nil {
		return nil
	}
	return r.timingAttempt
}

// ArrivedNs returns the monotonic nanosecond offset relative to
// RelayInfo.StartTime captured by the scanner when this SSE frame arrived.
func (r *StreamResult) ArrivedNs() int64 {
	if r == nil {
		return 0
	}
	return r.arrivedNs
}

// Error records a soft error. The stream continues processing.
// Can be called multiple times per chunk.
func (r *StreamResult) Error(err error) {
	if err == nil {
		return
	}
	r.status.RecordError(err.Error())
}

// Stop records a fatal error and marks the stream to stop after this chunk.
func (r *StreamResult) Stop(err error) {
	if err != nil {
		r.status.RecordError(err.Error())
	}
	r.status.SetEndReason(relaycommon.StreamEndReasonHandlerStop, err)
	r.stopped = true
}

// Done signals that the handler has finished processing normally
// (e.g., Dify "message_end"). The stream stops after this chunk.
func (r *StreamResult) Done() {
	r.status.SetEndReason(relaycommon.StreamEndReasonDone, nil)
	r.stopped = true
}

// IsStopped returns whether Stop() or Done() was called during this chunk.
func (r *StreamResult) IsStopped() bool {
	return r.stopped
}

// reset clears the per-chunk stopped flag so the object can be reused.
func (r *StreamResult) reset() {
	r.stopped = false
}
