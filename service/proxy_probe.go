package service

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	proxyProbeTimeout          = 12 * time.Second
	proxyQualityTimeout        = 15 * time.Second
	proxyProbeMaxResponseBytes = 256 * 1024
	proxyProbeUserAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"
	proxyBatchProbeConcurrency = 5
	proxyGlobalProbeMaxActive  = 10
)

var globalProxyProbeSem = make(chan struct{}, proxyGlobalProbeMaxActive)

type ProxyExitInfo struct {
	IP          string `json:"ip"`
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	Region      string `json:"region"`
	City        string `json:"city"`
}

type ProxyTestResult struct {
	ProxyID      int    `json:"proxy_id"`
	Success      bool   `json:"success"`
	Message      string `json:"message"`
	LatencyMs    int    `json:"latency_ms"`
	ExitIP       string `json:"exit_ip"`
	Country      string `json:"country"`
	CountryCode  string `json:"country_code"`
	Region       string `json:"region"`
	City         string `json:"city"`
	HealthStatus string `json:"health_status"`
	CheckedAt    int64  `json:"checked_at"`
}

type ProxyQualityItem struct {
	Target     string `json:"target"`
	Status     string `json:"status"` // pass | warn | challenge | fail
	HTTPStatus int    `json:"http_status"`
	LatencyMs  int    `json:"latency_ms"`
	CFRay      string `json:"cf_ray,omitempty"`
	Message    string `json:"message"`
}

type ProxyQualityResult struct {
	ProxyID        int                `json:"proxy_id"`
	Success        bool               `json:"success"`
	ExitIP         string             `json:"exit_ip"`
	Country        string             `json:"country"`
	CountryCode    string             `json:"country_code"`
	Region         string             `json:"region"`
	City           string             `json:"city"`
	BaseLatencyMs  int                `json:"base_latency_ms"`
	Score          int                `json:"score"`
	Grade          string             `json:"grade"`
	HealthStatus   string             `json:"health_status"`
	Summary        string             `json:"summary"`
	PassedCount    int                `json:"passed_count"`
	WarnCount      int                `json:"warn_count"`
	FailedCount    int                `json:"failed_count"`
	ChallengeCount int                `json:"challenge_count"`
	CheckedAt      int64              `json:"checked_at"`
	Items          []ProxyQualityItem `json:"items"`
}

type proxyExitProbeTarget struct {
	url    string
	parser string
}

// Prefer HTTPS exit-IP services first; fall back to ip-api only if HTTPS
// endpoints are blocked or rate-limited.
var defaultProxyExitProbeTargets = []proxyExitProbeTarget{
	{url: "https://ipinfo.io/json", parser: "ipinfo"},
	{url: "https://api64.ipify.org?format=json", parser: "ipify"},
	{url: "http://ip-api.com/json/?lang=en", parser: "ip-api"},
}

type proxyQualityTarget struct {
	target          string
	url             string
	method          string
	allowedStatuses map[int]struct{}
}

var defaultProxyQualityTargets = []proxyQualityTarget{
	{
		target: "gemini",
		url:    "https://generativelanguage.googleapis.com/$discovery/rest?version=v1beta",
		method: http.MethodGet,
		allowedStatuses: map[int]struct{}{
			http.StatusOK: {},
		},
	},
	{
		target: "openai",
		url:    "https://api.openai.com/v1/models",
		method: http.MethodGet,
		allowedStatuses: map[int]struct{}{
			http.StatusUnauthorized: {},
		},
	},
	{
		target: "anthropic",
		url:    "https://api.anthropic.com/v1/messages",
		method: http.MethodGet,
		allowedStatuses: map[int]struct{}{
			http.StatusUnauthorized:     {},
			http.StatusMethodNotAllowed: {},
			http.StatusNotFound:         {},
			http.StatusBadRequest:       {},
		},
	},
	{
		target: "grok",
		url:    "https://api.x.ai/v1/models",
		method: http.MethodGet,
		allowedStatuses: map[int]struct{}{
			http.StatusUnauthorized: {},
		},
	},
}

func sanitizeProxyError(err error, p *model.Proxy) string {
	if err == nil {
		return ""
	}
	msg := SanitizeProxyFailureReason(err)
	if p != nil && p.Password != "" {
		msg = strings.ReplaceAll(msg, p.Password, "***")
		msg = strings.ReplaceAll(msg, p.URL(), p.MaskedURL())
	}
	return msg
}

func probeExitInfoWithClient(ctx context.Context, client *http.Client) (*ProxyExitInfo, int, error) {
	var lastErr error
	for _, target := range defaultProxyExitProbeTargets {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		info, latencyMs, err := probeSingleExitTarget(ctx, client, target)
		if err == nil {
			return info, latencyMs, nil
		}
		lastErr = err
	}
	return nil, 0, fmt.Errorf("all exit probe endpoints failed: %w", lastErr)
}

func probeSingleExitTarget(ctx context.Context, client *http.Client, target proxyExitProbeTarget) (*ProxyExitInfo, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", proxyProbeUserAgent)
	req.Header.Set("Accept", "application/json")

	start := time.Now()
	resp, err := client.Do(req)
	latencyMs := int(time.Since(start).Milliseconds())
	if err != nil {
		return nil, latencyMs, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, latencyMs, fmt.Errorf("probe %s returned HTTP %d", target.parser, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, proxyProbeMaxResponseBytes))
	if err != nil {
		return nil, latencyMs, err
	}

	var info *ProxyExitInfo
	switch target.parser {
	case "ip-api":
		var res struct {
			Status      string `json:"status"`
			Message     string `json:"message"`
			Query       string `json:"query"`
			Country     string `json:"country"`
			CountryCode string `json:"countryCode"`
			RegionName  string `json:"regionName"`
			Region      string `json:"region"`
			City        string `json:"city"`
		}
		if err := common.Unmarshal(body, &res); err != nil {
			return nil, latencyMs, err
		}
		if strings.ToLower(res.Status) != "success" || res.Query == "" {
			return nil, latencyMs, fmt.Errorf("ip-api failed: %s", res.Message)
		}
		region := res.RegionName
		if region == "" {
			region = res.Region
		}
		info = &ProxyExitInfo{
			IP:          strings.TrimSpace(res.Query),
			Country:     strings.TrimSpace(res.Country),
			CountryCode: strings.ToUpper(strings.TrimSpace(res.CountryCode)),
			Region:      strings.TrimSpace(region),
			City:        strings.TrimSpace(res.City),
		}

	case "ipinfo":
		var res struct {
			IP      string `json:"ip"`
			Country string `json:"country"`
			Region  string `json:"region"`
			City    string `json:"city"`
		}
		if err := common.Unmarshal(body, &res); err != nil {
			return nil, latencyMs, err
		}
		cc := strings.ToUpper(strings.TrimSpace(res.Country))
		info = &ProxyExitInfo{
			IP:          strings.TrimSpace(res.IP),
			Country:     cc,
			CountryCode: cc,
			Region:      strings.TrimSpace(res.Region),
			City:        strings.TrimSpace(res.City),
		}

	case "ipify":
		var res struct {
			IP string `json:"ip"`
		}
		if err := common.Unmarshal(body, &res); err != nil {
			return nil, latencyMs, err
		}
		info = &ProxyExitInfo{IP: strings.TrimSpace(res.IP)}

	default:
		return nil, latencyMs, fmt.Errorf("unknown probe parser: %s", target.parser)
	}

	if info == nil || net.ParseIP(info.IP) == nil {
		return nil, latencyMs, fmt.Errorf("probe %s returned invalid exit IP", target.parser)
	}
	return info, latencyMs, nil
}

func ProbeProxyConnectivity(ctx context.Context, p *model.Proxy) (*ProxyTestResult, error) {
	return probeProxyConnectivity(ctx, p, true)
}

func probeProxyConnectivity(ctx context.Context, p *model.Proxy, refreshCache bool) (*ProxyTestResult, error) {
	if p == nil {
		return nil, model.ErrProxyNotFound
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	probeCtx, cancel := context.WithTimeout(ctx, proxyProbeTimeout)
	defer cancel()

	now := common.GetTimestamp()
	client, transport, err := NewProxyHttpClientWithTimeout(p.URL(), proxyProbeTimeout)
	if err != nil {
		msg := sanitizeProxyError(err, p)
		if dbErr := model.UpdateProxyProbeSnapshot(p.Id, p.ConfigVersion, map[string]any{
			"health_status":   model.ProxyHealthUnhealthy,
			"last_checked_at": now,
			"last_error":      msg,
		}); dbErr != nil {
			common.SysLog(fmt.Sprintf("update proxy #%d probe snapshot failed: %v", p.Id, dbErr))
			return nil, fmt.Errorf("persist probe result failed: %w", dbErr)
		}
		if refreshCache {
			_ = RefreshProxyCache()
		}
		return &ProxyTestResult{
			ProxyID:      p.Id,
			Success:      false,
			Message:      msg,
			HealthStatus: model.ProxyHealthUnhealthy,
			CheckedAt:    now,
		}, nil
	}
	defer transport.CloseIdleConnections()

	exitInfo, latencyMs, err := probeExitInfoWithClient(probeCtx, client)
	if err != nil {
		// Do not record parent cancellation as a proxy node health failure.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := sanitizeProxyError(err, p)
		if dbErr := model.UpdateProxyProbeSnapshot(p.Id, p.ConfigVersion, map[string]any{
			"health_status":   model.ProxyHealthUnhealthy,
			"last_checked_at": now,
			"last_error":      msg,
		}); dbErr != nil {
			common.SysLog(fmt.Sprintf("update proxy #%d probe snapshot failed: %v", p.Id, dbErr))
			return nil, fmt.Errorf("persist probe result failed: %w", dbErr)
		}
		if refreshCache {
			_ = RefreshProxyCache()
		}
		return &ProxyTestResult{
			ProxyID:      p.Id,
			Success:      false,
			Message:      msg,
			LatencyMs:    latencyMs,
			HealthStatus: model.ProxyHealthUnhealthy,
			CheckedAt:    now,
		}, nil
	}

	updates := map[string]any{
		"exit_ip":         exitInfo.IP,
		"country":         exitInfo.Country,
		"country_code":    exitInfo.CountryCode,
		"region":          exitInfo.Region,
		"city":            exitInfo.City,
		"latency_ms":      latencyMs,
		"health_status":   model.ProxyHealthHealthy,
		"last_checked_at": now,
		"last_error":      "",
	}
	if dbErr := model.UpdateProxyProbeSnapshot(p.Id, p.ConfigVersion, updates); dbErr != nil {
		common.SysLog(fmt.Sprintf("update proxy #%d probe snapshot failed: %v", p.Id, dbErr))
		return nil, fmt.Errorf("persist probe result failed: %w", dbErr)
	}
	if refreshCache {
		_ = RefreshProxyCache()
	}

	return &ProxyTestResult{
		ProxyID:      p.Id,
		Success:      true,
		Message:      "Proxy is accessible",
		LatencyMs:    latencyMs,
		ExitIP:       exitInfo.IP,
		Country:      exitInfo.Country,
		CountryCode:  exitInfo.CountryCode,
		Region:       exitInfo.Region,
		City:         exitInfo.City,
		HealthStatus: model.ProxyHealthHealthy,
		CheckedAt:    now,
	}, nil
}

func isCloudflareChallenge(statusCode int, headers http.Header, body []byte) bool {
	if strings.EqualFold(headers.Get("Cf-Mitigated"), "challenge") {
		return true
	}
	if statusCode != http.StatusForbidden && statusCode != http.StatusServiceUnavailable {
		return false
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "just a moment") ||
		strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "challenge-platform") ||
		strings.Contains(lower, "attention required! | cloudflare")
}

func runSingleQualityTarget(ctx context.Context, client *http.Client, p *model.Proxy, target proxyQualityTarget) ProxyQualityItem {
	item := ProxyQualityItem{Target: target.target}
	req, err := http.NewRequestWithContext(ctx, target.method, target.url, nil)
	if err != nil {
		item.Status = "fail"
		item.Message = sanitizeProxyError(err, p)
		return item
	}
	req.Header.Set("Accept", "application/json,text/html,*/*")
	req.Header.Set("User-Agent", proxyProbeUserAgent)

	start := time.Now()
	resp, err := client.Do(req)
	item.LatencyMs = int(time.Since(start).Milliseconds())
	if err != nil {
		item.Status = "fail"
		item.Message = sanitizeProxyError(err, p)
		return item
	}
	defer func() { _ = resp.Body.Close() }()
	item.HTTPStatus = resp.StatusCode

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024))
	if err != nil {
		item.Status = "fail"
		item.Message = fmt.Sprintf("read body failed: %v", err)
		return item
	}

	if isCloudflareChallenge(resp.StatusCode, resp.Header, body) {
		item.Status = "challenge"
		item.CFRay = resp.Header.Get("CF-Ray")
		item.Message = "Cloudflare challenge detected"
		return item
	}

	if _, allowed := target.allowedStatuses[resp.StatusCode]; allowed {
		item.Status = "pass"
		item.Message = fmt.Sprintf("HTTP %d (reachable)", resp.StatusCode)
		return item
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		item.Status = "warn"
		item.Message = "HTTP 429 (rate limited)"
		return item
	}

	if resp.StatusCode == http.StatusForbidden {
		lower := strings.ToLower(string(body))
		if strings.Contains(lower, "location") || strings.Contains(lower, "region") || strings.Contains(lower, "country") {
			item.Status = "fail"
			item.Message = "HTTP 403 (region/geo restricted)"
			return item
		}
		item.Status = "fail"
		item.Message = "HTTP 403 (blocked / risk control)"
		return item
	}

	item.Status = "fail"
	item.Message = fmt.Sprintf("unexpected HTTP %d", resp.StatusCode)
	return item
}

func finalizeQualityResult(result *ProxyQualityResult) {
	basePass := false
	for _, item := range result.Items {
		if item.Target == "base_connectivity" && item.Status == "pass" {
			basePass = true
			break
		}
	}

	if !basePass {
		result.Score = 0
		result.Grade = "F"
		result.HealthStatus = model.ProxyHealthUnhealthy
		result.Success = false
		result.Summary = "Base connectivity failed"
		return
	}

	score := 100 - result.WarnCount*10 - result.FailedCount*22 - result.ChallengeCount*30
	if score < 0 {
		score = 0
	}
	result.Score = score
	switch {
	case score >= 90:
		result.Grade = "A"
	case score >= 75:
		result.Grade = "B"
	case score >= 60:
		result.Grade = "C"
	case score >= 40:
		result.Grade = "D"
	default:
		result.Grade = "F"
	}

	if result.FailedCount > 0 || result.ChallengeCount > 0 || result.WarnCount > 0 {
		result.HealthStatus = model.ProxyHealthDegraded
	} else {
		result.HealthStatus = model.ProxyHealthHealthy
	}
	result.Success = true
	result.Summary = fmt.Sprintf("%d pass, %d warn, %d fail, %d challenge",
		result.PassedCount, result.WarnCount, result.FailedCount, result.ChallengeCount)
}

func CheckProxyQuality(ctx context.Context, p *model.Proxy) (*ProxyQualityResult, error) {
	if p == nil {
		return nil, model.ErrProxyNotFound
	}
	now := common.GetTimestamp()
	result := &ProxyQualityResult{
		ProxyID:   p.Id,
		CheckedAt: now,
		Items:     make([]ProxyQualityItem, 0, len(defaultProxyQualityTargets)+1),
	}

	client, transport, err := NewProxyHttpClientWithTimeout(p.URL(), proxyQualityTimeout)
	if err != nil {
		msg := sanitizeProxyError(err, p)
		result.Items = append(result.Items, ProxyQualityItem{
			Target:  "base_connectivity",
			Status:  "fail",
			Message: msg,
		})
		result.FailedCount++
		finalizeQualityResult(result)
		if persistErr := persistProxyQualityResult(p, result, msg); persistErr != nil {
			return result, persistErr
		}
		return result, nil
	}
	defer transport.CloseIdleConnections()

	probeCtx, cancel := context.WithTimeout(ctx, proxyProbeTimeout)
	exitInfo, latencyMs, err := probeExitInfoWithClient(probeCtx, client)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := sanitizeProxyError(err, p)
		result.Items = append(result.Items, ProxyQualityItem{
			Target:    "base_connectivity",
			Status:    "fail",
			LatencyMs: latencyMs,
			Message:   msg,
		})
		result.FailedCount++
		finalizeQualityResult(result)
		if persistErr := persistProxyQualityResult(p, result, msg); persistErr != nil {
			return result, persistErr
		}
		return result, nil
	}

	result.ExitIP = exitInfo.IP
	result.Country = exitInfo.Country
	result.CountryCode = exitInfo.CountryCode
	result.Region = exitInfo.Region
	result.City = exitInfo.City
	result.BaseLatencyMs = latencyMs
	result.Items = append(result.Items, ProxyQualityItem{
		Target:    "base_connectivity",
		Status:    "pass",
		LatencyMs: latencyMs,
		Message:   "Proxy exit connected",
	})
	result.PassedCount++

	targetItems := make([]ProxyQualityItem, len(defaultProxyQualityTargets))
	var wg sync.WaitGroup
	for i, target := range defaultProxyQualityTargets {
		wg.Add(1)
		go func(idx int, t proxyQualityTarget) {
			defer wg.Done()
			tCtx, tCancel := context.WithTimeout(ctx, proxyQualityTimeout)
			defer tCancel()
			targetItems[idx] = runSingleQualityTarget(tCtx, client, p, t)
		}(i, target)
	}
	wg.Wait()
	// If parent context was cancelled during parallel AI target checks, do not
	// persist cancelled failures as proxy quality degradation.
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	for _, item := range targetItems {
		result.Items = append(result.Items, item)
		switch item.Status {
		case "pass":
			result.PassedCount++
		case "warn":
			result.WarnCount++
		case "challenge":
			result.ChallengeCount++
		default:
			result.FailedCount++
		}
	}

	finalizeQualityResult(result)
	if persistErr := persistProxyQualityResult(p, result, ""); persistErr != nil {
		return result, persistErr
	}
	return result, nil
}

func persistProxyQualityResult(p *model.Proxy, result *ProxyQualityResult, errMsg string) error {
	detailsBytes, _ := common.Marshal(result.Items)
	updates := map[string]any{
		"health_status":   result.HealthStatus,
		"quality_score":   result.Score,
		"quality_grade":   result.Grade,
		"quality_summary": result.Summary,
		"quality_details": string(detailsBytes),
		"last_checked_at": result.CheckedAt,
		"last_error":      errMsg,
	}
	if result.ExitIP != "" {
		updates["exit_ip"] = result.ExitIP
		updates["country"] = result.Country
		updates["country_code"] = result.CountryCode
		updates["region"] = result.Region
		updates["city"] = result.City
	}
	if result.BaseLatencyMs > 0 {
		updates["latency_ms"] = result.BaseLatencyMs
	}
	if dbErr := model.UpdateProxyProbeSnapshot(p.Id, p.ConfigVersion, updates); dbErr != nil {
		common.SysLog(fmt.Sprintf("update proxy #%d quality snapshot failed: %v", p.Id, dbErr))
		return fmt.Errorf("persist quality result failed: %w", dbErr)
	}
	return RefreshProxyCache()
}

type ProxyBatchProbeSummary struct {
	Total     int               `json:"total"`
	Succeeded int               `json:"succeeded"`
	Failed    int               `json:"failed"`
	Cancelled int               `json:"cancelled"`
	Results   []ProxyTestResult `json:"results"`
}

func BatchProbeProxies(ctx context.Context, proxyIDs []int) (*ProxyBatchProbeSummary, error) {
	allProxies, err := model.ListAllProxies()
	if err != nil {
		return nil, err
	}
	var targets []*model.Proxy
	if len(proxyIDs) == 0 {
		for _, p := range allProxies {
			if p.IsEnabled() {
				targets = append(targets, p)
			}
		}
	} else {
		wanted := make(map[int]struct{}, len(proxyIDs))
		for _, id := range proxyIDs {
			wanted[id] = struct{}{}
		}
		for _, p := range allProxies {
			if _, ok := wanted[p.Id]; ok {
				targets = append(targets, p)
			}
		}
	}

	summary := &ProxyBatchProbeSummary{
		Total:   len(targets),
		Results: make([]ProxyTestResult, 0, len(targets)),
	}
	if len(targets) == 0 {
		return summary, nil
	}

	workerCount := proxyBatchProbeConcurrency
	if len(targets) < workerCount {
		workerCount = len(targets)
	}

	jobs := make(chan *model.Proxy, len(targets))
	for _, p := range targets {
		jobs <- p
	}
	close(jobs)

	var wg sync.WaitGroup
	var mu sync.Mutex
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for node := range jobs {
				if ctx.Err() != nil {
					mu.Lock()
					summary.Cancelled++
					mu.Unlock()
					continue
				}
				select {
				case globalProxyProbeSem <- struct{}{}:
				case <-ctx.Done():
					mu.Lock()
					summary.Cancelled++
					mu.Unlock()
					continue
				}
				res, probeErr := probeProxyConnectivity(ctx, node, false)
				<-globalProxyProbeSem

				mu.Lock()
				if probeErr != nil {
					if ctx.Err() != nil {
						summary.Cancelled++
					} else {
						summary.Failed++
					}
				} else if res != nil {
					summary.Results = append(summary.Results, *res)
					if res.Success {
						summary.Succeeded++
					} else {
						summary.Failed++
					}
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if err := RefreshProxyCache(); err != nil {
		common.SysLog(fmt.Sprintf("refresh proxy cache after batch probe failed: %v", err))
	}
	return summary, nil
}

type ProxyHealthCheckTaskSummary struct {
	ReroutedChannels int    `json:"rerouted_channels"`
	SweepError       string `json:"sweep_error,omitempty"`
	ProbedTotal      int    `json:"probed_total"`
	ProbedSucceeded  int    `json:"probed_succeeded"`
	ProbedFailed     int    `json:"probed_failed"`
	ProbedCancelled  int    `json:"probed_cancelled"`
}

func RunProxyHealthCheckTask(ctx context.Context) (*ProxyHealthCheckTaskSummary, error) {
	rerouted, sweepErr := SweepExpiredProxyBindings()
	summary := &ProxyHealthCheckTaskSummary{
		ReroutedChannels: rerouted,
	}
	if sweepErr != nil {
		summary.SweepError = sweepErr.Error()
		common.SysLog(fmt.Sprintf("proxy expiry sweep failed: %v", sweepErr))
	}
	probeSummary, probeErr := BatchProbeProxies(ctx, nil)
	if probeErr != nil {
		return summary, probeErr
	}
	summary.ProbedTotal = probeSummary.Total
	summary.ProbedSucceeded = probeSummary.Succeeded
	summary.ProbedFailed = probeSummary.Failed
	summary.ProbedCancelled = probeSummary.Cancelled
	if sweepErr != nil {
		return summary, fmt.Errorf("proxy expiry sweep failed: %w", sweepErr)
	}
	return summary, nil
}
