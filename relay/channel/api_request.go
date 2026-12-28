package channel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	common2 "github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/net/proxy"
)

// applyUpstreamContentLength populates req.ContentLength when the upstream
// body is wrapped in a BodyStorage (see relay/common/outbound_body.go).
//
// net/http.NewRequest only auto-detects ContentLength for *bytes.Reader,
// *bytes.Buffer and *strings.Reader. When the body is a type-erased io.Reader
// (which is the case for ReaderOnly(BodyStorage)), the Content-Length header
// would otherwise be omitted, forcing chunked transfer encoding and breaking
// some upstreams that require an explicit Content-Length.
func applyUpstreamContentLength(req *http.Request, info *common.RelayInfo) {
	if info == nil {
		return
	}
	if info.UpstreamRequestBodySize > 0 && req.ContentLength <= 0 {
		req.ContentLength = info.UpstreamRequestBodySize
	}
}

type bodyReplayerFunc func() (io.ReadCloser, error)

// buildProxyFailoverBodyReplayer creates an independent body replayer used ONLY
// for explicit proxy-pool failover retries. We intentionally avoid mutating
// req.GetBody so net/http's default 307/308 cross-origin redirect handling is
// never silently altered for BodyStorage-backed requests.
// Snapshot allocation for *bytes.Buffer is skipped unless the channel actually
// uses a proxy pool.
func buildProxyFailoverBodyReplayer(requestBody io.Reader, info *common.RelayInfo) bodyReplayerFunc {
	if requestBody == nil {
		return nil
	}
	if info != nil && info.ChannelSetting.EffectiveProxyMode() != dto.ChannelProxyModePool {
		return nil
	}
	if rb, ok := requestBody.(common2.ReplayableBody); ok {
		return func() (io.ReadCloser, error) {
			return rb.NewIndependentReader()
		}
	}
	if buf, ok := requestBody.(*bytes.Buffer); ok {
		snapshot := append([]byte(nil), buf.Bytes()...)
		return func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(snapshot)), nil
		}
	}
	if seeker, ok := requestBody.(io.ReadSeeker); ok {
		return func() (io.ReadCloser, error) {
			if _, err := seeker.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
			return io.NopCloser(seeker), nil
		}
	}
	return nil
}

func isSafeIdempotentMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func isAmbiguousTimeoutStatus(statusCode int) bool {
	return statusCode == http.StatusRequestTimeout ||
		statusCode == http.StatusGatewayTimeout ||
		statusCode == 524 ||
		operation_setting.IsAlwaysSkipRetryStatusCode(statusCode)
}

func dialHTTPSProxyTunnel(ctx context.Context, proxyURL *url.URL, targetAddr string) (net.Conn, error) {
	proxyAddr := proxyURL.Host
	if proxyURL.Port() == "" {
		proxyAddr = net.JoinHostPort(proxyURL.Hostname(), "443")
	}
	tlsCfg := &tls.Config{
		ServerName: proxyURL.Hostname(),
	}
	if common2.TLSInsecureSkipVerify {
		tlsCfg.InsecureSkipVerify = true
	}
	tlsDialer := &tls.Dialer{
		NetDialer: service.NewProxyBaseDialer(),
		Config:    tlsCfg,
	}
	conn, err := tlsDialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	connectReq := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: targetAddr},
		Host:   targetAddr,
		Header: make(http.Header),
	}
	if proxyURL.User != nil {
		username := proxyURL.User.Username()
		password, _ := proxyURL.User.Password()
		cred := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		connectReq.Header.Set("Proxy-Authorization", "Basic "+cred)
	}
	if err := connectReq.Write(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, connectReq)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = conn.Close()
		return nil, fmt.Errorf("https proxy CONNECT rejected with HTTP %d", resp.StatusCode)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func SetupApiRequestHeader(info *common.RelayInfo, c *gin.Context, req *http.Header) {
	if info.RelayMode == constant.RelayModeAudioTranscription || info.RelayMode == constant.RelayModeAudioTranslation {
		// multipart/form-data
	} else if info.RelayMode == constant.RelayModeRealtime {
		// websocket
	} else {
		req.Set("Content-Type", c.Request.Header.Get("Content-Type"))
		req.Set("Accept", c.Request.Header.Get("Accept"))
		if info.IsStream && c.Request.Header.Get("Accept") == "" {
			req.Set("Accept", "text/event-stream")
		}
	}
}

func copyCodexResponsesHeaders(info *common.RelayInfo, c *gin.Context, req *http.Header) {
	if info == nil || c == nil || c.Request == nil || req == nil {
		return
	}
	if info.RelayMode != constant.RelayModeResponses && info.RelayMode != constant.RelayModeResponsesCompact {
		return
	}
	for _, name := range operation_setting.GetCodexCliPassThroughHeaders() {
		values := c.Request.Header.Values(name)
		if len(values) == 0 {
			continue
		}
		req.Del(name)
		for _, value := range values {
			if strings.TrimSpace(value) != "" {
				req.Add(name, value)
			}
		}
	}
}

const clientHeaderPlaceholderPrefix = "{client_header:"

const (
	headerPassthroughAllKey        = "*"
	headerPassthroughRegexPrefix   = "re:"
	headerPassthroughRegexPrefixV2 = "regex:"
)

var passthroughSkipHeaderNamesLower = map[string]struct{}{
	// RFC 7230 hop-by-hop headers.
	"connection":          {},
	"keep-alive":          {},
	"proxy-authenticate":  {},
	"proxy-authorization": {},
	"te":                  {},
	"trailer":             {},
	"transfer-encoding":   {},
	"upgrade":             {},

	"cookie": {},

	// Additional headers that should not be forwarded by name-matching passthrough rules.
	"host":            {},
	"content-length":  {},
	"accept-encoding": {},

	// Do not passthrough credentials by wildcard/regex.
	"authorization":  {},
	"x-api-key":      {},
	"x-goog-api-key": {},

	// WebSocket handshake headers are generated by the client/dialer.
	"sec-websocket-key":        {},
	"sec-websocket-version":    {},
	"sec-websocket-extensions": {},
}

var headerPassthroughRegexCache sync.Map // map[string]*regexp.Regexp

func getHeaderPassthroughRegex(pattern string) (*regexp.Regexp, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil, errors.New("empty regex pattern")
	}
	if v, ok := headerPassthroughRegexCache.Load(pattern); ok {
		if re, ok := v.(*regexp.Regexp); ok {
			return re, nil
		}
		headerPassthroughRegexCache.Delete(pattern)
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	actual, _ := headerPassthroughRegexCache.LoadOrStore(pattern, compiled)
	if re, ok := actual.(*regexp.Regexp); ok {
		return re, nil
	}
	return compiled, nil
}

func IsHeaderPassthroughRuleKey(key string) bool {
	return isHeaderPassthroughRuleKey(key)
}
func isHeaderPassthroughRuleKey(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	if key == headerPassthroughAllKey {
		return true
	}
	lower := strings.ToLower(key)
	return strings.HasPrefix(lower, headerPassthroughRegexPrefix) || strings.HasPrefix(lower, headerPassthroughRegexPrefixV2)
}

func shouldSkipPassthroughHeader(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return true
	}
	lower := strings.ToLower(name)
	if _, ok := passthroughSkipHeaderNamesLower[lower]; ok {
		return true
	}
	return false
}

func applyHeaderOverridePlaceholders(template string, c *gin.Context, apiKey string) (string, bool, error) {
	trimmed := strings.TrimSpace(template)
	if strings.HasPrefix(trimmed, clientHeaderPlaceholderPrefix) {
		afterPrefix := trimmed[len(clientHeaderPlaceholderPrefix):]
		end := strings.Index(afterPrefix, "}")
		if end < 0 || end != len(afterPrefix)-1 {
			return "", false, fmt.Errorf("client_header placeholder must be the full value: %q", template)
		}

		name := strings.TrimSpace(afterPrefix[:end])
		if name == "" {
			return "", false, fmt.Errorf("client_header placeholder name is empty: %q", template)
		}
		if c == nil || c.Request == nil {
			return "", false, fmt.Errorf("missing request context for client_header placeholder")
		}
		clientHeaderValue := c.Request.Header.Get(name)
		if strings.TrimSpace(clientHeaderValue) == "" {
			return "", false, nil
		}
		// Do not interpolate {api_key} inside client-supplied content.
		return clientHeaderValue, true, nil
	}

	if strings.Contains(template, "{api_key}") {
		template = strings.ReplaceAll(template, "{api_key}", apiKey)
	}
	if strings.TrimSpace(template) == "" {
		return "", false, nil
	}
	return template, true, nil
}

// processHeaderOverride applies channel header overrides, with placeholder substitution.
// Supported placeholders:
//   - {api_key}: resolved to the channel API key
//   - {client_header:<name>}: resolved to the incoming request header value
//
// Header passthrough rules (keys only; values are ignored):
//   - "*": passthrough all incoming headers by name (excluding unsafe headers)
//   - "re:<regex>" / "regex:<regex>": passthrough headers whose names match the regex (Go regexp)
//
// Passthrough rules are applied first, then normal overrides are applied, so explicit overrides win.
func processHeaderOverride(info *common.RelayInfo, c *gin.Context) (map[string]string, error) {
	headerOverride := make(map[string]string)
	if info == nil {
		return headerOverride, nil
	}

	headerOverrideSource := common.GetEffectiveHeaderOverride(info)

	passAll := false
	var passthroughRegex []*regexp.Regexp
	if !info.IsChannelTest {
		for k := range headerOverrideSource {
			key := strings.TrimSpace(strings.ToLower(k))
			if key == "" {
				continue
			}
			if key == headerPassthroughAllKey {
				passAll = true
				continue
			}

			var pattern string
			switch {
			case strings.HasPrefix(key, headerPassthroughRegexPrefix):
				pattern = strings.TrimSpace(key[len(headerPassthroughRegexPrefix):])
			case strings.HasPrefix(key, headerPassthroughRegexPrefixV2):
				pattern = strings.TrimSpace(key[len(headerPassthroughRegexPrefixV2):])
			default:
				continue
			}

			if pattern == "" {
				return nil, types.NewError(fmt.Errorf("header passthrough regex pattern is empty: %q", k), types.ErrorCodeChannelHeaderOverrideInvalid)
			}
			compiled, err := getHeaderPassthroughRegex(pattern)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeChannelHeaderOverrideInvalid)
			}
			passthroughRegex = append(passthroughRegex, compiled)
		}
	}

	if passAll || len(passthroughRegex) > 0 {
		if c == nil || c.Request == nil {
			return nil, types.NewError(fmt.Errorf("missing request context for header passthrough"), types.ErrorCodeChannelHeaderOverrideInvalid)
		}
		for name := range c.Request.Header {
			if shouldSkipPassthroughHeader(name) {
				continue
			}
			if !passAll {
				matched := false
				for _, re := range passthroughRegex {
					if re.MatchString(name) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			value := strings.TrimSpace(c.Request.Header.Get(name))
			if value == "" {
				continue
			}
			headerOverride[strings.ToLower(strings.TrimSpace(name))] = value
		}
	}

	for k, v := range headerOverrideSource {
		if isHeaderPassthroughRuleKey(k) {
			continue
		}
		key := strings.TrimSpace(strings.ToLower(k))
		if key == "" {
			continue
		}

		str, ok := v.(string)
		if !ok {
			return nil, types.NewError(nil, types.ErrorCodeChannelHeaderOverrideInvalid)
		}
		if info.IsChannelTest && strings.HasPrefix(strings.TrimSpace(str), clientHeaderPlaceholderPrefix) {
			continue
		}

		value, include, err := applyHeaderOverridePlaceholders(str, c, info.ApiKey)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeChannelHeaderOverrideInvalid)
		}
		if !include {
			continue
		}

		headerOverride[key] = value
	}
	return headerOverride, nil
}

func ResolveHeaderOverride(info *common.RelayInfo, c *gin.Context) (map[string]string, error) {
	return processHeaderOverride(info, c)
}

func applyHeaderOverrideToRequest(req *http.Request, headerOverride map[string]string) {
	if req == nil {
		return
	}
	for key, value := range headerOverride {
		req.Header.Set(key, value)
		// set Host in req
		if strings.EqualFold(key, "Host") {
			req.Host = value
		}
	}
}

func DoApiRequest(a Adaptor, c *gin.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	fullRequestURL, err := a.GetRequestURL(info)
	if err != nil {
		return nil, fmt.Errorf("get request url failed: %w", err)
	}
	logger.LogDebug(c, "fullRequestURL: %s", service.SanitizeFailureReasonString(fullRequestURL))
	req, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, fullRequestURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("new request failed: %w", err)
	}
	applyUpstreamContentLength(req, info)
	replayer := buildProxyFailoverBodyReplayer(requestBody, info)
	headers := req.Header
	err = a.SetupRequestHeader(c, &headers, info)
	if err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	copyCodexResponsesHeaders(info, c, &headers)
	// 在 SetupRequestHeader 之后应用 Header Override，确保用户设置优先级最高
	// 这样可以覆盖默认的 Authorization header 设置
	headerOverride, err := processHeaderOverride(info, c)
	if err != nil {
		return nil, err
	}
	applyHeaderOverrideToRequest(req, headerOverride)
	resp, err := doRequestWithReplayer(c, req, info, replayer)
	if err != nil {
		return nil, fmt.Errorf("do request failed: %w", err)
	}
	return resp, nil
}

func DoFormRequest(a Adaptor, c *gin.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	fullRequestURL, err := a.GetRequestURL(info)
	if err != nil {
		return nil, fmt.Errorf("get request url failed: %w", err)
	}
	logger.LogDebug(c, "fullRequestURL: %s", service.SanitizeFailureReasonString(fullRequestURL))
	req, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, fullRequestURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("new request failed: %w", err)
	}
	applyUpstreamContentLength(req, info)
	replayer := buildProxyFailoverBodyReplayer(requestBody, info)
	// set form data
	req.Header.Set("Content-Type", c.Request.Header.Get("Content-Type"))
	headers := req.Header
	err = a.SetupRequestHeader(c, &headers, info)
	if err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	// 在 SetupRequestHeader 之后应用 Header Override，确保用户设置优先级最高
	// 这样可以覆盖默认的 Authorization header 设置
	headerOverride, err := processHeaderOverride(info, c)
	if err != nil {
		return nil, err
	}
	applyHeaderOverrideToRequest(req, headerOverride)
	resp, err := doRequestWithReplayer(c, req, info, replayer)
	if err != nil {
		return nil, fmt.Errorf("do request failed: %w", err)
	}
	return resp, nil
}

// DoWssRequest dials the adaptor's upstream over WebSocket for realtime and
// Responses WebSocket relays. It converts http(s) URLs to ws(s), honors the
// channel proxy and request context, and preserves upstream handshake status codes.
func DoWssRequest(a Adaptor, c *gin.Context, info *common.RelayInfo, requestBody io.Reader) (*websocket.Conn, error) {
	fullRequestURL, err := a.GetRequestURL(info)
	if err != nil {
		return nil, fmt.Errorf("get request url failed: %w", err)
	}
	fullRequestURL = toWebSocketURL(fullRequestURL)
	targetHeader := http.Header{}
	err = a.SetupRequestHeader(c, &targetHeader, info)
	if err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	// 在 SetupRequestHeader 之后应用 Header Override，确保用户设置优先级最高
	// 这样可以覆盖默认的 Authorization header 设置
	headerOverride, err := processHeaderOverride(info, c)
	if err != nil {
		return nil, err
	}
	for key, value := range headerOverride {
		targetHeader.Set(key, value)
	}
	if ct := c.Request.Header.Get("Content-Type"); ct != "" {
		targetHeader.Set("Content-Type", ct)
	}
	dialer := *websocket.DefaultDialer
	resolvedProxy, resolveErr := service.ResolveChannelProxy(info.ChannelSetting, nil)
	if resolveErr != nil {
		return nil, fmt.Errorf("resolve channel proxy failed: %w", resolveErr)
	}
	if resolvedProxy.ProxyURL != "" {
		proxyURL, parseErr := url.Parse(resolvedProxy.ProxyURL)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid proxy url syntax")
		}
		if hostErr := service.ValidateProxyDialHost(proxyURL.Hostname()); hostErr != nil {
			return nil, hostErr
		}
		switch proxyURL.Scheme {
		case "http":
			dialer.Proxy = http.ProxyURL(proxyURL)
			dialer.NetDialContext = service.NewProxyBaseDialer().DialContext
		case "https":
			dialer.Proxy = nil
			dialer.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialHTTPSProxyTunnel(ctx, proxyURL, addr)
			}
		case "socks5", "socks5h":
			socksDialer, socksErr := proxy.FromURL(proxyURL, service.NewProxyBaseDialer())
			if socksErr != nil {
				return nil, fmt.Errorf("create socks5 proxy dialer failed: %w", socksErr)
			}
			dialer.Proxy = nil
			dialer.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				if cd, ok := socksDialer.(proxy.ContextDialer); ok {
					return cd.DialContext(ctx, network, addr)
				}
				return socksDialer.Dial(network, addr)
			}
		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %s", proxyURL.Scheme)
		}
	}
	if common2.TLSInsecureSkipVerify {
		dialer.TLSClientConfig = common2.InsecureTLSConfig
	}
	targetConn, resp, err := dialer.DialContext(c.Request.Context(), fullRequestURL, targetHeader)
	if err != nil {
		clientCanceled := errors.Is(err, context.Canceled) || (c != nil && c.Request != nil && c.Request.Context().Err() != nil)
		isUpstreamNonFailover4xx := resp != nil && resp.StatusCode >= 400 && resp.StatusCode < 500 && !resolvedProxy.ShouldFailoverStatus(resp.StatusCode)
		if !clientCanceled && !isUpstreamNonFailover4xx && resolvedProxy.ProxyID > 0 && (!resolvedProxy.IsPool || resolvedProxy.FailoverEnabled) {
			service.RecordProxyFailure(resolvedProxy.PoolID, resolvedProxy.ProxyID, resolvedProxy.FailureThreshold, resolvedProxy.CooldownSeconds, service.SanitizeProxyFailureReason(err))
		}
		statusCode := http.StatusInternalServerError
		if resp != nil {
			statusCode = resp.StatusCode
			if resp.Body != nil {
				_ = resp.Body.Close()
			}
		}
		return nil, types.NewErrorWithStatusCode(fmt.Errorf("dial failed: %s", service.SanitizeProxyFailureReason(err)), types.ErrorCodeDoRequestFailed, statusCode)
	}
	if resolvedProxy.ProxyID > 0 {
		service.RecordProxySuccess(resolvedProxy.PoolID, resolvedProxy.ProxyID)
	}
	return targetConn, nil
}

func toWebSocketURL(raw string) string {
	switch {
	case strings.HasPrefix(raw, "https://"):
		return "wss://" + strings.TrimPrefix(raw, "https://")
	case strings.HasPrefix(raw, "http://"):
		return "ws://" + strings.TrimPrefix(raw, "http://")
	default:
		return raw
	}
}

func cloneRequestForProxyRetry(base *http.Request, replayer bodyReplayerFunc) (*http.Request, error) {
	attemptReq := base.Clone(base.Context())
	attemptReq.Host = base.Host
	attemptReq.ContentLength = base.ContentLength
	if base.Body != nil {
		if base.GetBody != nil {
			body, err := base.GetBody()
			if err != nil {
				return nil, err
			}
			attemptReq.Body = body
		} else if replayer != nil {
			body, err := replayer()
			if err != nil {
				return nil, err
			}
			attemptReq.Body = body
		} else {
			return nil, errors.New("request body is not replayable")
		}
	}
	return attemptReq, nil
}

func DoRequest(c *gin.Context, req *http.Request, info *common.RelayInfo) (*http.Response, error) {
	return doRequestWithReplayer(c, req, info, nil)
}

func doRequest(c *gin.Context, req *http.Request, info *common.RelayInfo) (*http.Response, error) {
	return doRequestWithReplayer(c, req, info, nil)
}

func doRequestWithReplayer(c *gin.Context, req *http.Request, info *common.RelayInfo, replayer bodyReplayerFunc) (*http.Response, error) {
	if info.IsStream {
		helper.SetEventStreamHeaders(c)
		// 处理流式请求的 ping 保活（若外层已启动保活则复用）
		generalSettings := operation_setting.GetGeneralSetting()
		if generalSettings.PingIntervalEnabled && !info.DisablePing {
			pingInterval := time.Duration(generalSettings.PingIntervalSeconds) * time.Second
			stopKeepAlive := helper.StartStreamKeepAlive(c, pingInterval)
			defer stopKeepAlive()
		}
	}

	defer func() {
		if req != nil && req.Body != nil {
			_ = req.Body.Close()
		}
		if c != nil && c.Request != nil && c.Request.Body != nil {
			_ = c.Request.Body.Close()
		}
	}()

	excludeProxyIDs := make(map[int]struct{})
	resolvedProxy, resolveErr := service.ResolveChannelProxy(info.ChannelSetting, excludeProxyIDs)
	if resolveErr != nil {
		return nil, fmt.Errorf("resolve channel proxy failed: %w", resolveErr)
	}
	attempt := 0
	bodyReplayable := req.Body == nil || replayer != nil || req.GetBody != nil

	for {
		var client *http.Client
		var clientErr error
		if resolvedProxy.ProxyURL != "" {
			client, clientErr = service.NewProxyHttpClient(resolvedProxy.ProxyURL)
			if clientErr != nil {
				return nil, fmt.Errorf("new proxy http client failed: %w", clientErr)
			}
		} else {
			client = service.GetHttpClient()
		}

		attemptReq := req
		if attempt > 0 {
			var cloneErr error
			attemptReq, cloneErr = cloneRequestForProxyRetry(req, replayer)
			if cloneErr != nil {
				return nil, fmt.Errorf("replay request for proxy failover failed: %w", cloneErr)
			}
		}

		var wroteHeaders atomic.Bool
		trace := &httptrace.ClientTrace{
			WroteHeaders: func() {
				wroteHeaders.Store(true)
			},
		}
		attemptReq = attemptReq.WithContext(httptrace.WithClientTrace(attemptReq.Context(), trace))

		if info != nil && attempt == 0 {
			info.Timing.MarkUpstreamRequestStart(info.StartTime)
		}

		resp, err := client.Do(attemptReq)
		if err != nil {
			safeReason := service.SanitizeProxyFailureReason(err)
			clientCanceled := errors.Is(err, context.Canceled) || (c != nil && c.Request != nil && c.Request.Context().Err() != nil)
			if !clientCanceled && resolvedProxy.ProxyID > 0 && (!resolvedProxy.IsPool || resolvedProxy.FailoverEnabled) {
				service.RecordProxyFailure(resolvedProxy.PoolID, resolvedProxy.ProxyID, resolvedProxy.FailureThreshold, resolvedProxy.CooldownSeconds, safeReason)
			}
			// For non-idempotent requests (e.g. POST chat/decisions/video task),
			// never replay after request headers were already written to upstream
			// because the upstream may have accepted and billed the request.
			nonIdempotentAfterWrite := wroteHeaders.Load() && !isSafeIdempotentMethod(req.Method)
			canRetry := !clientCanceled &&
				!nonIdempotentAfterWrite &&
				resolvedProxy.IsPool &&
				resolvedProxy.FailoverEnabled &&
				resolvedProxy.RetryOnNetworkError &&
				attempt < resolvedProxy.MaxRetries &&
				bodyReplayable
			if canRetry && resolvedProxy.ProxyID > 0 {
				excludeProxyIDs[resolvedProxy.ProxyID] = struct{}{}
				if nextResolved, nextErr := service.ResolveChannelProxy(info.ChannelSetting, excludeProxyIDs); nextErr == nil {
					logger.LogWarn(c, fmt.Sprintf("proxy pool #%d failover after pre-write network error on proxy #%d (%s): %s",
						resolvedProxy.PoolID, resolvedProxy.ProxyID, resolvedProxy.MaskedURL, safeReason))
					resolvedProxy = nextResolved
					attempt++
					continue
				}
			}
			logger.LogError(c, "do request failed: "+safeReason)
			// Pass sanitized error to prevent Debug logs from printing raw query credentials,
			// and attach SkipRetry when a non-idempotent request already reached upstream.
			errOpts := []types.NewAPIErrorOptions{
				types.ErrOptionWithHideErrMsg("upstream error: do request failed"),
			}
			if nonIdempotentAfterWrite {
				errOpts = append(errOpts, types.ErrOptionWithSkipRetry())
			}
			return nil, types.NewError(errors.New(safeReason), types.ErrorCodeDoRequestFailed, errOpts...)
		}
		if resp == nil {
			return nil, errors.New("resp is nil")
		}

		if resolvedProxy.ShouldFailoverStatus(resp.StatusCode) {
			if resolvedProxy.ProxyID > 0 {
				service.RecordProxyFailure(resolvedProxy.PoolID, resolvedProxy.ProxyID, resolvedProxy.FailureThreshold, resolvedProxy.CooldownSeconds,
					fmt.Sprintf("HTTP %d", resp.StatusCode))
			}
			// Do not replay non-idempotent POST/PUT requests on timeout-ambiguous status
			// codes (e.g. 408/504/524) where upstream may have already processed the request.
			safeToRetryStatus := isSafeIdempotentMethod(req.Method) || !isAmbiguousTimeoutStatus(resp.StatusCode)
			canRetry := safeToRetryStatus &&
				attempt < resolvedProxy.MaxRetries &&
				bodyReplayable &&
				(c == nil || c.Request == nil || c.Request.Context().Err() == nil)
			if canRetry && resolvedProxy.ProxyID > 0 {
				excludeProxyIDs[resolvedProxy.ProxyID] = struct{}{}
				if nextResolved, nextErr := service.ResolveChannelProxy(info.ChannelSetting, excludeProxyIDs); nextErr == nil {
					logger.LogWarn(c, fmt.Sprintf("proxy pool #%d failover after HTTP %d on proxy #%d (%s)",
						resolvedProxy.PoolID, resp.StatusCode, resolvedProxy.ProxyID, resolvedProxy.MaskedURL))
					if resp.Body != nil {
						// Close abandoned response directly without blocking on slow body drain.
						_ = resp.Body.Close()
					}
					resolvedProxy = nextResolved
					attempt++
					continue
				}
			}
		} else if resolvedProxy.ProxyID > 0 {
			service.RecordProxySuccess(resolvedProxy.PoolID, resolvedProxy.ProxyID)
		}

		if info != nil {
			info.Timing.MarkUpstreamResponseHeaders(info.StartTime)
		}

		if upID := resp.Header.Get(common2.RequestIdKey); upID != "" {
			c.Set(common2.UpstreamRequestIdKey, upID)
		}

		return resp, nil
	}
}

func DoTaskApiRequest(a TaskAdaptor, c *gin.Context, info *common.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	fullRequestURL, err := a.BuildRequestURL(info)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), c.Request.Method, fullRequestURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("new request failed: %w", err)
	}
	applyUpstreamContentLength(req, info)
	replayer := buildProxyFailoverBodyReplayer(requestBody, info)

	err = a.BuildRequestHeader(c, req, info)
	if err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	resp, err := doRequestWithReplayer(c, req, info, replayer)
	if err != nil {
		return nil, fmt.Errorf("do request failed: %w", err)
	}
	return resp, nil
}
