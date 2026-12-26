package helper

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	InitialScannerBufferSize    = 64 << 10  // 64KB (64*1024)
	DefaultMaxScannerBufferSize = 128 << 20 // 64MB (64*1024*1024) default SSE buffer size
	DefaultPingInterval         = 10 * time.Second
	streamWriteTimeout          = 30 * time.Second
	streamMinClientRate         = 8 << 10 // bytes per second
	maxNonEventText             = 2 << 10 // bounded non-SSE text captured when a stream carries no events
)

func getScannerBufferSize() int {
	if constant.StreamScannerMaxBufferMB > 0 {
		return constant.StreamScannerMaxBufferMB << 20
	}
	return DefaultMaxScannerBufferSize
}

func NewStreamScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, InitialScannerBufferSize), getScannerBufferSize())
	return scanner
}

// StreamWriteBudget gives the writes of one stream a deadline of
// streamWriteTimeout past the time a client reading at streamMinClientRate
// needs for everything written so far.
type StreamWriteBudget struct {
	drainBy time.Time
}

// Deadline returns the write deadline for n more bytes written at now.
func (b *StreamWriteBudget) Deadline(now time.Time, n int) time.Time {
	if b.drainBy.Before(now) {
		b.drainBy = now
	}
	b.drainBy = b.drainBy.Add(time.Duration(n) * time.Second / streamMinClientRate)
	return b.drainBy.Add(streamWriteTimeout)
}

type streamResponseWriter struct {
	gin.ResponseWriter
	budget StreamWriteBudget
}

func wrapStreamResponseWriter(w gin.ResponseWriter) gin.ResponseWriter {
	if w == nil {
		return nil
	}
	if _, ok := w.(*streamResponseWriter); ok {
		return w
	}
	return &streamResponseWriter{ResponseWriter: w}
}

func (w *streamResponseWriter) Write(p []byte) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(p)))
	return w.ResponseWriter.Write(p)
}

func (w *streamResponseWriter) WriteString(s string) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(s)))
	return w.ResponseWriter.WriteString(s)
}

// Unwrap lets http.ResponseController and FlushResponseWriter reach the underlying writer.
func (w *streamResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func copyCodexSSEHeaders(c *gin.Context, resp *http.Response) {
	if c == nil || c.Writer == nil || resp == nil {
		return
	}
	for _, name := range []string{"X-Reasoning-Included", "X-Codex-Turn-State"} {
		values := resp.Header.Values(name)
		if !service.ShouldCopyUpstreamHeader(c, name, values) {
			continue
		}
		for _, value := range values {
			if value != "" {
				c.Writer.Header().Add(name, value)
			}
		}
	}
}

// StreamScannerOption customizes StreamScannerHandler behavior.
type StreamScannerOption func(*streamScannerConfig)

type streamScannerConfig struct {
	isFirstResponse func(data string) bool
}

// WithFirstResponsePredicate delays info.SetFirstResponseTime until a non-[DONE]
// SSE data frame satisfies pred. A nil predicate records on the first frame.
func WithFirstResponsePredicate(pred func(data string) bool) StreamScannerOption {
	return func(cfg *streamScannerConfig) {
		cfg.isFirstResponse = pred
	}
}

func StreamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string, sr *StreamResult), opts ...StreamScannerOption) {
	streamScannerHandler(c, resp, info, dataHandler, false, opts...)
}

// Responses streams carry JSON events. Other providers may use one raw payload per line.
func ResponsesStreamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string, sr *StreamResult), opts ...StreamScannerOption) {
	streamScannerHandler(c, resp, info, dataHandler, true, opts...)
}

func streamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string, sr *StreamResult), responses bool, opts ...StreamScannerOption) {

	if resp == nil || dataHandler == nil {
		return
	}

	var cfg streamScannerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	// Finish request-level keepalive before modifying headers or starting scanner writes.
	if writer := keepAliveWriter(c); writer != nil {
		writer.stop()
	}

	info.StreamStatus = relaycommon.NewStreamStatus()
	receivedBefore := info.ReceivedResponseCount
	var nonEventText strings.Builder

	streamingTimeout := time.Duration(constant.StreamingTimeout) * time.Second

	var (
		scanner    = NewStreamScanner(resp.Body)
		ticker     = time.NewTicker(streamingTimeout)
		pingTicker *time.Ticker
		writeMutex sync.Mutex     // Mutex to protect concurrent writes
		wg         sync.WaitGroup // 用于等待所有 goroutine 退出
	)

	generalSettings := operation_setting.GetGeneralSetting()
	pingEnabled := generalSettings.PingIntervalEnabled && !info.DisablePing
	pingInterval := time.Duration(generalSettings.PingIntervalSeconds) * time.Second
	if pingInterval <= 0 {
		pingInterval = DefaultPingInterval
	}

	if pingEnabled {
		pingTicker = time.NewTicker(pingInterval)
	}

	logger.LogDebug(c, "relay timeout seconds: %d", common.RelayTimeout)
	logger.LogDebug(c, "relay max idle conns: %d", common.RelayMaxIdleConns)
	logger.LogDebug(c, "relay max idle conns per host: %d", common.RelayMaxIdleConnsPerHost)
	logger.LogDebug(c, "streaming timeout seconds: %d", int64(streamingTimeout.Seconds()))
	logger.LogDebug(c, "ping interval seconds: %d", int64(pingInterval.Seconds()))

	ctx, cancel := context.WithCancel(context.Background())
	// Workers share a cancellation signal. The handler still drains queued data on EOF.
	defer func() {
		cancel()
		// Unblock a pending Scan before waiting for workers.
		if resp.Body != nil {
			resp.Body.Close()
		}

		ticker.Stop()
		if pingTicker != nil {
			pingTicker.Stop()
		}

		// 等待所有 goroutine 退出；若写操作卡死则立即缩短写超时中断阻塞写，避免协程越界访问 Gin Context
		done := make(chan struct{})
		gopool.Go(func() {
			wg.Wait()
			close(done)
		})

		exited := false
		select {
		case <-done:
			exited = true
		case <-time.After(100 * time.Millisecond):
			if c != nil && c.Writer != nil {
				_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now())
			}
			select {
			case <-done:
				exited = true
			case <-time.After(5 * time.Second):
				logger.LogError(c, "timeout waiting for goroutines to exit")
			}
		}
		if exited {
			info.Timing.MarkResponseEnd(info.StartTime)
			if info.ReceivedResponseCount == receivedBefore {
				written := 0
				if c != nil && c.Writer != nil {
					written = c.Writer.Size()
				}
				info.StreamStatus.MarkNoEvent(strings.ToValidUTF8(nonEventText.String(), ""), written)
			}
			info.StreamStatus.NormalizeCompletedClientGone()
			if info.StreamStatus.IsNormalEnd() && !info.StreamStatus.HasErrors() {
				logger.LogInfo(c, fmt.Sprintf("stream ended: %s", info.StreamStatus.Summary()))
			} else {
				logger.LogError(c, fmt.Sprintf("stream ended: %s, received=%d", info.StreamStatus.Summary(), info.ReceivedResponseCount))
			}
		}
	}()

	scanner.Split(bufio.ScanLines)
	copyCodexSSEHeaders(c, resp)
	SetEventStreamHeaders(c)

	// Handle ping data sending with improved error handling
	if pingEnabled && pingTicker != nil {
		wg.Add(1)
		gopool.Go(func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					logger.LogError(c, fmt.Sprintf("ping goroutine panic: %v", r))
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("ping panic: %v", r))
					cancel()
				}
				logger.LogDebug(c, "ping goroutine exited")
			}()

			// 添加超时保护，防止 goroutine 无限运行
			maxPingDuration := 30 * time.Minute // 最大 ping 持续时间
			pingTimeout := time.NewTimer(maxPingDuration)
			defer pingTimeout.Stop()

			for {
				select {
				case <-pingTicker.C:
					// 使用超时机制防止写操作阻塞，并将写协程纳入 WaitGroup 生命周期管理
					done := make(chan error, 1)
					wg.Add(1)
					gopool.Go(func() {
						defer wg.Done()
						writeMutex.Lock()
						defer writeMutex.Unlock()
						done <- PingData(c)
					})

					select {
					case err := <-done:
						if err != nil {
							logger.LogError(c, "ping data error: "+err.Error())
							info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPingFail, err)
							return
						}
						logger.LogDebug(c, "ping data sent")
					case <-time.After(10 * time.Second):
						logger.LogError(c, "ping data send timeout")
						info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPingFail, fmt.Errorf("ping send timeout"))
						if c != nil && c.Writer != nil {
							_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now())
						}
						return
					case <-ctx.Done():
						return
					}
				case <-ctx.Done():
					return
				case <-c.Request.Context().Done():
					// 监听客户端断开连接
					return
				case <-pingTimeout.C:
					logger.LogError(c, "ping goroutine max duration reached")
					return
				}
			}
		})
	}

	type streamFrame struct {
		data      string
		arrivedNs int64
	}
	attempt := info.Timing.CurrentAttempt()
	dataChan := make(chan streamFrame, 10)

	wg.Add(1)
	gopool.Go(func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("data handler goroutine panic: %v", r))
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("handler panic: %v", r))
			}
			cancel()
		}()
		sr := newStreamResult(info.StreamStatus, attempt)
		for frame := range dataChan {
			if c.Request.Context().Err() != nil {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
				return
			}
			sr.reset()
			sr.arrivedNs = frame.arrivedNs
			writeMutex.Lock()
			dataHandler(frame.data, sr)
			writeMutex.Unlock()
			if sr.IsStopped() {
				return
			}
		}
	})

	// Scanner goroutine with improved error handling
	wg.Add(1)
	common.RelayCtxGo(ctx, func() {
		defer wg.Done()
		defer func() {
			close(dataChan)
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("scanner goroutine panic: %v", r))
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("scanner panic: %v", r))
			}
			cancel()
			logger.LogDebug(c, "scanner goroutine exited")
		}()

		dispatch := func(data string) bool {
			data = strings.TrimSpace(data)
			if data == "" {
				return true
			}
			if data == "[DONE]" {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonDone, nil)
				return false
			}
			if info.IsFirstResponsePending() && (cfg.isFirstResponse == nil || cfg.isFirstResponse(data)) {
				info.SetFirstResponseTime()
			}
			arrivedNs := relaycommon.OffsetSinceStart(info.StartTime)
			info.ReceivedResponseCount++
			select {
			case dataChan <- streamFrame{data: data, arrivedNs: arrivedNs}:
				return true
			case <-ctx.Done():
				return false
			}
		}
		// Keep a single data line without copying it. Allocate a builder only for multiline JSON.
		var first string
		var multi strings.Builder
		limit := getScannerBufferSize()
		for scanner.Scan() {
			// 检查是否需要停止
			select {
			case <-ctx.Done():
				return
			case <-c.Request.Context().Done():
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
				return
			default:
			}

			ticker.Reset(streamingTimeout)
			data := scanner.Text()
			if !responses {
				logger.LogDebug(c, "stream scanner data: %s", data)
			}

			if data == "" {
				if multi.Len() > 0 {
					first = multi.String()
					multi.Reset()
				}
				if first != "" && !dispatch(first) {
					return
				}
				first = ""
				continue
			}
			if data != "[DONE]" {
				var ok bool
				rawLine := data
				data, ok = strings.CutPrefix(data, "data:")
				if !ok {
					trimmedLine := strings.TrimSpace(rawLine)
					field, _, _ := strings.Cut(trimmedLine, ":")
					sseField := field == "" || field == "event" || field == "id" || field == "retry"
					if info.ReceivedResponseCount == receivedBefore && trimmedLine != "" && !sseField && nonEventText.Len() < maxNonEventText {
						if nonEventText.Len() > 0 {
							nonEventText.WriteByte('\n')
						}
						nonEventText.WriteString(trimmedLine[:min(len(trimmedLine), maxNonEventText-nonEventText.Len())])
					}
					continue
				}
				data = strings.TrimPrefix(data, " ")
			}
			if !responses {
				if !dispatch(data) {
					return
				}
				continue
			}
			trimmed := strings.TrimSpace(data)
			if trimmed == "[DONE]" {
				if multi.Len() > 0 {
					first = multi.String()
				}
				if first != "" && !dispatch(first) {
					return
				}
				dispatch(trimmed)
				return
			}
			// Some upstreams omit blank separators between complete one-line events.
			if multi.Len() == 0 && (first == "" || (strings.HasPrefix(trimmed, "{") && gjson.Valid(first))) {
				if first != "" && !dispatch(first) {
					return
				}
				first = data
				continue
			}
			if multi.Len() == 0 {
				multi.WriteString(first)
				first = ""
			}
			if multi.Len()+len(data)+1 > limit {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, fmt.Errorf("Responses SSE event exceeds %d bytes", limit))
				return
			}
			multi.WriteByte('\n')
			multi.WriteString(data)
		}
		if multi.Len() > 0 {
			first = multi.String()
		}
		if first != "" && scanner.Err() == nil && ctx.Err() == nil && !dispatch(first) {
			return
		}

		if ctx.Err() != nil {
			return // The request was stopped and cleanup closed the response body.
		}
		if err := scanner.Err(); err != nil {
			if err != io.EOF {
				logger.LogError(c, "scanner error: "+err.Error())
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, err)
			}
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
	})

	// 主循环等待完成或超时
	select {
	case <-ticker.C:
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonTimeout, nil)
	case <-ctx.Done():
		// The worker that cancelled the stream has already set its end reason.
	case <-c.Request.Context().Done():
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
	}
}
