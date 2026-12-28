package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
)

const proxyCacheTTL = 30 * time.Second

var (
	sensitiveQueryParamRegex = regexp.MustCompile(`(?i)([?&](?:key|api_key|apikey|access_token|token|secret|password|auth|signature)=)[^&\s"'<>]+`)
	embeddedUserInfoRegex    = regexp.MustCompile(`(?i)(https?|socks5h?)://[^/\s@]+@`)
)

// SanitizeProxyFailureReason produces a credential-free summary suitable for
// runtime status APIs and logs. It strips query parameters (such as Vertex
// ?key=... or Baidu ?access_token=...) and embedded proxy credentials.
func SanitizeProxyFailureReason(err error) string {
	if err == nil {
		return ""
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		inner := ""
		if urlErr.Err != nil {
			inner = SanitizeFailureReasonString(urlErr.Err.Error())
		}
		target := ""
		if parsed, parseErr := url.Parse(urlErr.URL); parseErr == nil && parsed.Host != "" {
			target = parsed.Scheme + "://" + parsed.Host
		}
		if target != "" && inner != "" {
			return fmt.Sprintf("%s %s: %s", urlErr.Op, target, inner)
		}
		if inner != "" {
			return fmt.Sprintf("%s: %s", urlErr.Op, inner)
		}
		return fmt.Sprintf("%s failed", urlErr.Op)
	}
	return SanitizeFailureReasonString(err.Error())
}

// SanitizeFailureReasonString scrubs query credentials and userinfo from raw
// error strings before they are stored or exposed via admin APIs.
func SanitizeFailureReasonString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	cleaned := sensitiveQueryParamRegex.ReplaceAllString(trimmed, "${1}***")
	cleaned = embeddedUserInfoRegex.ReplaceAllString(cleaned, "${1}://***@")
	if len(cleaned) > 240 {
		cleaned = cleaned[:240] + "..."
	}
	return cleaned
}

type ResolvedProxy struct {
	Mode                string
	ProxyURL            string
	MaskedURL           string
	ProxyID             int
	ProxyName           string
	PoolID              int
	PoolName            string
	IsPool              bool
	FailoverEnabled     bool
	RetryOnNetworkError bool
	FailoverStatusCodes map[int]struct{}
	MaxRetries          int
	FailureThreshold    int
	CooldownSeconds     int
}

func (r *ResolvedProxy) ShouldFailoverStatus(statusCode int) bool {
	if r == nil || !r.IsPool || !r.FailoverEnabled || len(r.FailoverStatusCodes) == 0 {
		return false
	}
	// Runtime safety guard: never treat 1xx/2xx/3xx responses as failover errors.
	if statusCode < 400 || statusCode > 599 {
		return false
	}
	_, ok := r.FailoverStatusCodes[statusCode]
	return ok
}

type ProxyRuntimeStatus struct {
	CoolingDown         bool   `json:"cooling_down"`
	CooldownUntil       int64  `json:"cooldown_until"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	LastFailureAt       int64  `json:"last_failure_at"`
	LastFailureReason   string `json:"last_failure_reason"`
	TotalFailures       int64  `json:"total_failures"`
	TotalSuccesses      int64  `json:"total_successes"`
}

type ProxyPoolRuntimeSummary struct {
	TotalCount    int `json:"total_count"`
	EnabledCount  int `json:"enabled_count"`
	UsableCount   int `json:"usable_count"`
	HealthyCount  int `json:"healthy_count"`
	CoolingCount  int `json:"cooling_count"`
	DisabledCount int `json:"disabled_count"`
	ExpiredCount  int `json:"expired_count"`
}

// proxyCircuitKey isolates circuit breaker state per (poolID, proxyID) so
// provider-specific 403/429 in one pool does not penalize another pool sharing
// the same proxy node. Single-proxy bindings use poolID = 0.
type proxyCircuitKey struct {
	poolID  int
	proxyID int
}

type proxyCircuitState struct {
	consecutiveFailures int
	cooldownUntil       int64
	lastFailureAt       int64
	lastFailureReason   string
	totalFailures       int64
	totalSuccesses      int64
}

type proxyPoolCandidate struct {
	proxy    *model.Proxy
	item     model.ProxyPoolItem
	cooldown int64
}

type ProxyManager struct {
	mu           sync.RWMutex
	refreshMu    sync.Mutex
	loaded       bool
	lastLoadedAt time.Time
	proxies      map[int]*model.Proxy
	pools        map[int]*model.ProxyPool
	poolCodes    map[int]map[int]struct{}
	rrCounters   map[int]*atomic.Uint64
	circuit      map[proxyCircuitKey]*proxyCircuitState
	nowFunc      func() time.Time
}

func NewProxyManager() *ProxyManager {
	return &ProxyManager{
		proxies:    make(map[int]*model.Proxy),
		pools:      make(map[int]*model.ProxyPool),
		poolCodes:  make(map[int]map[int]struct{}),
		rrCounters: make(map[int]*atomic.Uint64),
		circuit:    make(map[proxyCircuitKey]*proxyCircuitState),
		nowFunc:    time.Now,
	}
}

var defaultProxyManager = NewProxyManager()

func GetProxyManager() *ProxyManager {
	return defaultProxyManager
}

func RefreshProxyCache() error {
	return defaultProxyManager.Refresh()
}

func ResolveChannelProxy(setting dto.ChannelSettings, excludeProxyIDs map[int]struct{}) (*ResolvedProxy, error) {
	return defaultProxyManager.ResolveChannelProxy(setting, excludeProxyIDs)
}

func ResolveChannelProxyURL(setting dto.ChannelSettings) (string, error) {
	resolved, err := defaultProxyManager.ResolveChannelProxy(setting, nil)
	if err != nil {
		return "", err
	}
	return resolved.ProxyURL, nil
}

func RecordProxySuccess(poolID int, proxyID int) {
	defaultProxyManager.RecordSuccess(poolID, proxyID)
}

func RecordProxyFailure(poolID int, proxyID int, threshold int, cooldownSeconds int, reason string) {
	defaultProxyManager.RecordFailure(poolID, proxyID, threshold, cooldownSeconds, reason)
}

func ResetProxyCooldown(proxyID int) {
	defaultProxyManager.ResetProxyCooldown(proxyID)
}

func ResetPoolCooldowns(poolID int) {
	defaultProxyManager.ResetPoolCooldowns(poolID)
}

func (m *ProxyManager) now() time.Time {
	if m.nowFunc != nil {
		return m.nowFunc()
	}
	return time.Now()
}

func (m *ProxyManager) ensureLoaded() error {
	m.mu.RLock()
	fresh := m.loaded && time.Since(m.lastLoadedAt) < proxyCacheTTL
	m.mu.RUnlock()
	if fresh {
		return nil
	}
	return m.refreshIfStale()
}

// refreshIfStale uses double-checked locking so concurrent requests hitting a
// TTL boundary perform only one DB load instead of serializing redundant scans.
func (m *ProxyManager) refreshIfStale() error {
	if model.DB == nil {
		return nil
	}
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	m.mu.RLock()
	fresh := m.loaded && time.Since(m.lastLoadedAt) < proxyCacheTTL
	m.mu.RUnlock()
	if fresh {
		return nil
	}
	return m.loadFromDBLocked()
}

// LoadSnapshot replaces the in-memory proxy & pool snapshot directly and evicts
// cached HTTP clients for any removed or modified proxy URLs.
func (m *ProxyManager) LoadSnapshot(proxies []*model.Proxy, pools []*model.ProxyPool) {
	proxyMap := make(map[int]*model.Proxy, len(proxies))
	newURLs := make(map[string]struct{}, len(proxies))
	for _, p := range proxies {
		if p == nil {
			continue
		}
		cp := *p
		proxyMap[cp.Id] = &cp
		newURLs[cp.URL()] = struct{}{}
	}

	poolMap := make(map[int]*model.ProxyPool, len(pools))
	codeMap := make(map[int]map[int]struct{}, len(pools))
	for _, pool := range pools {
		if pool == nil {
			continue
		}
		cp := *pool
		if len(pool.Items) > 0 {
			cp.Items = make([]model.ProxyPoolItem, len(pool.Items))
			copy(cp.Items, pool.Items)
			sort.SliceStable(cp.Items, func(i, j int) bool {
				if cp.Items[i].Priority != cp.Items[j].Priority {
					return cp.Items[i].Priority > cp.Items[j].Priority
				}
				return cp.Items[i].Id < cp.Items[j].Id
			})
		} else {
			cp.Items = nil
		}
		poolMap[cp.Id] = &cp
		codes, err := model.ParseHTTPStatusCodeSet(cp.FailoverStatusCodes)
		if err == nil {
			codeMap[cp.Id] = codes
		} else {
			codeMap[cp.Id] = map[int]struct{}{}
		}
	}

	var staleURLs []string
	changedProxyIDs := make(map[int]struct{})
	poolMemberSets := make(map[int]map[int]struct{}, len(poolMap))
	for poolID, pool := range poolMap {
		members := make(map[int]struct{}, len(pool.Items))
		for _, item := range pool.Items {
			members[item.ProxyId] = struct{}{}
		}
		poolMemberSets[poolID] = members
	}

	m.mu.Lock()
	for id, oldProxy := range m.proxies {
		if oldProxy == nil {
			continue
		}
		oldURL := oldProxy.URL()
		if _, stillUsed := newURLs[oldURL]; !stillUsed {
			staleURLs = append(staleURLs, oldURL)
		}
		if nextProxy, ok := proxyMap[id]; !ok || nextProxy.URL() != oldURL {
			changedProxyIDs[id] = struct{}{}
		}
	}
	m.proxies = proxyMap
	m.pools = poolMap
	m.poolCodes = codeMap
	for poolID := range poolMap {
		if _, ok := m.rrCounters[poolID]; !ok {
			m.rrCounters[poolID] = &atomic.Uint64{}
		}
	}
	for poolID := range m.rrCounters {
		if _, ok := poolMap[poolID]; !ok {
			delete(m.rrCounters, poolID)
		}
	}
	for key := range m.circuit {
		if _, ok := proxyMap[key.proxyID]; !ok {
			delete(m.circuit, key)
			continue
		}
		if _, changed := changedProxyIDs[key.proxyID]; changed {
			delete(m.circuit, key)
			continue
		}
		if key.poolID > 0 {
			pool, ok := poolMap[key.poolID]
			if !ok || !pool.FailoverEnabled {
				delete(m.circuit, key)
				continue
			}
			if _, isMember := poolMemberSets[key.poolID][key.proxyID]; !isMember {
				delete(m.circuit, key)
			}
		}
	}
	m.loaded = true
	m.lastLoadedAt = time.Now()
	m.mu.Unlock()

	for _, stale := range staleURLs {
		EvictProxyHttpClient(stale)
	}
}

func (m *ProxyManager) loadFromDBLocked() error {
	proxies, err := model.ListAllProxies()
	if err != nil {
		return err
	}
	pools, err := model.ListAllProxyPoolsWithItems()
	if err != nil {
		return err
	}
	m.LoadSnapshot(proxies, pools)
	return nil
}

func (m *ProxyManager) Refresh() error {
	if model.DB == nil {
		return nil
	}
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	return m.loadFromDBLocked()
}

// ComputeChannelProxyFingerprint returns a stable digest of the currently
// configured proxy target (endpoint/credentials/status/pool members) so long-lived
// connections such as Responses WebSocket detect edits to managed proxies/pools.
func (m *ProxyManager) ComputeChannelProxyFingerprint(setting dto.ChannelSettings) string {
	mode := setting.EffectiveProxyMode()
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "mode=%s;", mode)
	switch mode {
	case dto.ChannelProxyModeDirect:
	case dto.ChannelProxyModeCustom:
		_, _ = fmt.Fprintf(h, "url=%s;", strings.TrimSpace(setting.Proxy))
	case dto.ChannelProxyModeProxy:
		_ = m.ensureLoaded()
		nowUnix := m.now().Unix()
		m.mu.RLock()
		if p := m.proxies[setting.ProxyID]; p != nil {
			_, _ = fmt.Fprintf(h, "id=%d;url=%s;status=%d;usable=%t;fb=%s:%d;",
				p.Id, p.URL(), p.Status, p.IsUsable(nowUnix), p.FallbackMode, p.BackupProxyId)
			if !p.IsUsable(nowUnix) {
				if targetID, ok := model.ResolveProxyFallbackTarget(p, m.proxies, nowUnix); ok {
					if targetID == 0 {
						_, _ = fmt.Fprintf(h, "resolved=direct;")
					} else if bp := m.proxies[targetID]; bp != nil {
						_, _ = fmt.Fprintf(h, "resolved=%d:%s:%d:%t;", bp.Id, bp.URL(), bp.Status, bp.IsUsable(nowUnix))
					}
				} else {
					_, _ = fmt.Fprintf(h, "resolved=none;")
				}
			}
		} else {
			_, _ = fmt.Fprintf(h, "id=%d;missing;", setting.ProxyID)
		}
		m.mu.RUnlock()
	case dto.ChannelProxyModePool:
		_ = m.ensureLoaded()
		nowUnix := m.now().Unix()
		m.mu.RLock()
		if pool := m.pools[setting.ProxyPoolID]; pool != nil {
			_, _ = fmt.Fprintf(h, "pool=%d;status=%d;", pool.Id, pool.Status)
			for _, item := range pool.Items {
				if p := m.proxies[item.ProxyId]; p != nil {
					_, _ = fmt.Fprintf(h, "m=%d:%t:%s:%t;", p.Id, item.Enabled, p.URL(), p.IsUsable(nowUnix))
				}
			}
		} else {
			_, _ = fmt.Fprintf(h, "pool=%d;missing;", setting.ProxyPoolID)
		}
		m.mu.RUnlock()
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (m *ProxyManager) ResolveChannelProxy(setting dto.ChannelSettings, excludeProxyIDs map[int]struct{}) (*ResolvedProxy, error) {
	mode := setting.EffectiveProxyMode()
	switch mode {
	case dto.ChannelProxyModeDirect:
		return &ResolvedProxy{Mode: dto.ChannelProxyModeDirect}, nil

	case dto.ChannelProxyModeCustom:
		raw := strings.TrimSpace(setting.Proxy)
		if raw == "" {
			return &ResolvedProxy{Mode: dto.ChannelProxyModeDirect}, nil
		}
		return &ResolvedProxy{
			Mode:      dto.ChannelProxyModeCustom,
			ProxyURL:  raw,
			MaskedURL: model.MaskProxyURL(raw),
		}, nil

	case dto.ChannelProxyModeProxy:
		if setting.ProxyID <= 0 {
			return nil, fmt.Errorf("channel proxy_id is not configured")
		}
		if err := m.ensureLoaded(); err != nil {
			return nil, fmt.Errorf("load proxy cache failed: %w", err)
		}
		nowUnix := m.now().Unix()
		m.mu.RLock()
		target, ok := m.proxies[setting.ProxyID]
		if !ok || target == nil {
			m.mu.RUnlock()
			return nil, fmt.Errorf("proxy #%d not found", setting.ProxyID)
		}
		if !target.IsUsable(nowUnix) {
			fallbackID, resolved := model.ResolveProxyFallbackTarget(target, m.proxies, nowUnix)
			if !resolved {
				m.mu.RUnlock()
				return nil, fmt.Errorf("proxy #%d (%s) is disabled or expired", target.Id, target.Name)
			}
			if fallbackID == 0 {
				m.mu.RUnlock()
				return &ResolvedProxy{Mode: dto.ChannelProxyModeDirect}, nil
			}
			target = m.proxies[fallbackID]
		}
		urlStr := target.URL()
		masked := target.MaskedURL()
		id := target.Id
		name := target.Name
		m.mu.RUnlock()
		return &ResolvedProxy{
			Mode:      dto.ChannelProxyModeProxy,
			ProxyURL:  urlStr,
			MaskedURL: masked,
			ProxyID:   id,
			ProxyName: name,
		}, nil

	case dto.ChannelProxyModePool:
		if setting.ProxyPoolID <= 0 {
			return nil, fmt.Errorf("channel proxy_pool_id is not configured")
		}
		if err := m.ensureLoaded(); err != nil {
			return nil, fmt.Errorf("load proxy pool cache failed: %w", err)
		}
		return m.selectFromPool(setting.ProxyPoolID, excludeProxyIDs)

	default:
		return nil, fmt.Errorf("unsupported channel proxy_mode: %s", mode)
	}
}

func (m *ProxyManager) selectFromPool(poolID int, excludeProxyIDs map[int]struct{}) (*ResolvedProxy, error) {
	nowUnix := m.now().Unix()
	m.mu.RLock()
	pool, ok := m.pools[poolID]
	if !ok || pool == nil {
		m.mu.RUnlock()
		return nil, fmt.Errorf("proxy pool #%d not found", poolID)
	}
	if !pool.IsEnabled() {
		m.mu.RUnlock()
		return nil, fmt.Errorf("proxy pool #%d (%s) is disabled", pool.Id, pool.Name)
	}

	healthy := make([]proxyPoolCandidate, 0, len(pool.Items))
	unhealthy := make([]proxyPoolCandidate, 0, len(pool.Items))
	cooling := make([]proxyPoolCandidate, 0, len(pool.Items))

	for _, item := range pool.Items {
		if !item.Enabled {
			continue
		}
		if _, excluded := excludeProxyIDs[item.ProxyId]; excluded {
			continue
		}
		p, exists := m.proxies[item.ProxyId]
		if !exists || p == nil || !p.IsUsable(nowUnix) {
			continue
		}
		var cooldownUntil int64
		if pool.FailoverEnabled {
			if st := m.circuit[proxyCircuitKey{poolID: pool.Id, proxyID: p.Id}]; st != nil && st.cooldownUntil > nowUnix {
				cooldownUntil = st.cooldownUntil
			}
		}
		cand := proxyPoolCandidate{
			proxy:    p,
			item:     item,
			cooldown: cooldownUntil,
		}
		switch {
		case cooldownUntil > 0:
			cooling = append(cooling, cand)
		case p.HealthStatus == model.ProxyHealthUnhealthy:
			unhealthy = append(unhealthy, cand)
		default:
			healthy = append(healthy, cand)
		}
	}

	if len(healthy) == 0 && len(unhealthy) == 0 && len(cooling) == 0 {
		m.mu.RUnlock()
		return nil, fmt.Errorf("proxy pool #%d (%s) has no available proxies", pool.Id, pool.Name)
	}

	var chosen proxyPoolCandidate
	switch {
	case len(healthy) > 0:
		chosen = m.pickCandidateLocked(pool, healthy)
	case len(unhealthy) > 0:
		// Fail-open tier 2: all healthy nodes unavailable, try uncooled unhealthy nodes.
		chosen = m.pickCandidateLocked(pool, unhealthy)
	default:
		// Fail-open tier 3: every remaining proxy is in cooldown, pick the earliest recovery.
		chosen = cooling[0]
		for _, cand := range cooling[1:] {
			if cand.cooldown < chosen.cooldown {
				chosen = cand
			}
		}
	}

	codesCopy := make(map[int]struct{}, len(m.poolCodes[pool.Id]))
	for code := range m.poolCodes[pool.Id] {
		codesCopy[code] = struct{}{}
	}
	resolved := &ResolvedProxy{
		Mode:                dto.ChannelProxyModePool,
		ProxyURL:            chosen.proxy.URL(),
		MaskedURL:           chosen.proxy.MaskedURL(),
		ProxyID:             chosen.proxy.Id,
		ProxyName:           chosen.proxy.Name,
		PoolID:              pool.Id,
		PoolName:            pool.Name,
		IsPool:              true,
		FailoverEnabled:     pool.FailoverEnabled,
		RetryOnNetworkError: pool.RetryOnNetworkError,
		FailoverStatusCodes: codesCopy,
		MaxRetries:          pool.MaxRetries,
		FailureThreshold:    pool.FailureThreshold,
		CooldownSeconds:     pool.CooldownSeconds,
	}
	m.mu.RUnlock()
	return resolved, nil
}

func (m *ProxyManager) pickCandidateLocked(pool *model.ProxyPool, candidates []proxyPoolCandidate) proxyPoolCandidate {
	if len(candidates) == 1 {
		return candidates[0]
	}
	switch pool.Strategy {
	case model.ProxyPoolStrategyRoundRobin:
		counter := m.rrCounters[pool.Id]
		if counter == nil {
			return candidates[0]
		}
		idx := (counter.Add(1) - 1) % uint64(len(candidates))
		return candidates[idx]

	case model.ProxyPoolStrategyWeighted:
		totalWeight := 0
		for _, c := range candidates {
			w := c.item.Weight
			if w <= 0 {
				w = c.proxy.Weight
			}
			if w <= 0 {
				w = 1
			}
			totalWeight += w
		}
		target := rand.IntN(totalWeight)
		acc := 0
		for _, c := range candidates {
			w := c.item.Weight
			if w <= 0 {
				w = c.proxy.Weight
			}
			if w <= 0 {
				w = 1
			}
			acc += w
			if target < acc {
				return c
			}
		}
		return candidates[len(candidates)-1]

	case model.ProxyPoolStrategyRandom:
		return candidates[rand.IntN(len(candidates))]

	case model.ProxyPoolStrategyFailover:
		// Pool items are pre-sorted by priority DESC, id ASC.
		return candidates[0]

	case model.ProxyPoolStrategyLeastLatency:
		best := candidates[0]
		bestScore := candidateLatencyScore(best.proxy)
		for _, c := range candidates[1:] {
			score := candidateLatencyScore(c.proxy)
			if score < bestScore {
				best = c
				bestScore = score
			}
		}
		return best

	default:
		return candidates[0]
	}
}

func candidateLatencyScore(p *model.Proxy) int {
	if p == nil {
		return math.MaxInt
	}
	if p.HealthStatus == model.ProxyHealthUnhealthy {
		return math.MaxInt / 2
	}
	if p.LatencyMs <= 0 {
		return 100000
	}
	return p.LatencyMs
}

func (m *ProxyManager) RecordSuccess(poolID int, proxyID int) {
	if proxyID <= 0 {
		return
	}
	key := proxyCircuitKey{poolID: poolID, proxyID: proxyID}
	m.mu.Lock()
	st, ok := m.circuit[key]
	if !ok {
		st = &proxyCircuitState{}
		m.circuit[key] = st
	}
	st.consecutiveFailures = 0
	st.cooldownUntil = 0
	st.totalSuccesses++
	m.mu.Unlock()
}

func (m *ProxyManager) RecordFailure(poolID int, proxyID int, threshold int, cooldownSeconds int, reason string) {
	if proxyID <= 0 {
		return
	}
	if threshold <= 0 {
		threshold = model.DefaultProxyPoolFailureThreshold
	}
	if cooldownSeconds <= 0 {
		cooldownSeconds = model.DefaultProxyPoolCooldownSeconds
	}
	nowUnix := m.now().Unix()
	sanitized := SanitizeFailureReasonString(reason)
	key := proxyCircuitKey{poolID: poolID, proxyID: proxyID}
	m.mu.Lock()
	st, ok := m.circuit[key]
	if !ok {
		st = &proxyCircuitState{}
		m.circuit[key] = st
	}
	st.consecutiveFailures++
	st.totalFailures++
	st.lastFailureAt = nowUnix
	st.lastFailureReason = sanitized
	if st.consecutiveFailures >= threshold {
		st.cooldownUntil = nowUnix + int64(cooldownSeconds)
		st.consecutiveFailures = 0
	}
	m.mu.Unlock()
}

func (m *ProxyManager) ResetProxyCooldown(proxyID int) {
	if proxyID <= 0 {
		return
	}
	m.mu.Lock()
	for key, st := range m.circuit {
		if key.proxyID == proxyID && st != nil {
			st.consecutiveFailures = 0
			st.cooldownUntil = 0
		}
	}
	m.mu.Unlock()
}

func (m *ProxyManager) ResetPoolCooldowns(poolID int) {
	if poolID <= 0 {
		return
	}
	m.mu.Lock()
	for key, st := range m.circuit {
		if key.poolID == poolID && st != nil {
			st.consecutiveFailures = 0
			st.cooldownUntil = 0
		}
	}
	m.mu.Unlock()
}

func (m *ProxyManager) GetPoolProxyRuntimeStatus(poolID int, proxyID int) ProxyRuntimeStatus {
	nowUnix := m.now().Unix()
	m.mu.RLock()
	st := m.circuit[proxyCircuitKey{poolID: poolID, proxyID: proxyID}]
	if st == nil {
		m.mu.RUnlock()
		return ProxyRuntimeStatus{}
	}
	cooling := st.cooldownUntil > nowUnix
	cooldownUntil := int64(0)
	if cooling {
		cooldownUntil = st.cooldownUntil
	}
	out := ProxyRuntimeStatus{
		CoolingDown:         cooling,
		CooldownUntil:       cooldownUntil,
		ConsecutiveFailures: st.consecutiveFailures,
		LastFailureAt:       st.lastFailureAt,
		LastFailureReason:   st.lastFailureReason,
		TotalFailures:       st.totalFailures,
		TotalSuccesses:      st.totalSuccesses,
	}
	m.mu.RUnlock()
	return out
}

// GetAllProxyRuntimeStatuses aggregates runtime status for all proxies in a
// single O(M) pass over the circuit map instead of O(N*M) per-node scans.
func (m *ProxyManager) GetAllProxyRuntimeStatuses() map[int]ProxyRuntimeStatus {
	nowUnix := m.now().Unix()
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[int]ProxyRuntimeStatus)
	for key, st := range m.circuit {
		if st == nil {
			continue
		}
		out := result[key.proxyID]
		out.TotalFailures += st.totalFailures
		out.TotalSuccesses += st.totalSuccesses
		if st.consecutiveFailures > out.ConsecutiveFailures {
			out.ConsecutiveFailures = st.consecutiveFailures
		}
		if st.cooldownUntil > nowUnix {
			out.CoolingDown = true
			if st.cooldownUntil > out.CooldownUntil {
				out.CooldownUntil = st.cooldownUntil
			}
		}
		if st.lastFailureAt >= out.LastFailureAt && st.lastFailureAt > 0 {
			out.LastFailureAt = st.lastFailureAt
			out.LastFailureReason = st.lastFailureReason
		}
		result[key.proxyID] = out
	}
	return result
}

// GetProxyRuntimeStatus aggregates runtime circuit state across single-proxy
// and pool scopes for display on the proxy nodes table.
func (m *ProxyManager) GetProxyRuntimeStatus(proxyID int) ProxyRuntimeStatus {
	return m.GetAllProxyRuntimeStatuses()[proxyID]
}

func (m *ProxyManager) GetPoolRuntimeSummary(pool *model.ProxyPool, proxiesByID map[int]*model.Proxy) ProxyPoolRuntimeSummary {
	summary := ProxyPoolRuntimeSummary{}
	if pool == nil {
		return summary
	}
	nowUnix := m.now().Unix()
	m.mu.RLock()
	defer m.mu.RUnlock()

	source := proxiesByID
	if source == nil {
		source = m.proxies
	}

	for _, item := range pool.Items {
		summary.TotalCount++
		p := source[item.ProxyId]
		if !item.Enabled || p == nil || !p.IsEnabled() {
			summary.DisabledCount++
			continue
		}
		summary.EnabledCount++
		if p.IsExpired(nowUnix) {
			summary.ExpiredCount++
			continue
		}
		summary.UsableCount++
		if pool.FailoverEnabled {
			if st := m.circuit[proxyCircuitKey{poolID: pool.Id, proxyID: p.Id}]; st != nil && st.cooldownUntil > nowUnix {
				summary.CoolingCount++
				continue
			}
		}
		if p.HealthStatus != model.ProxyHealthUnhealthy {
			summary.HealthyCount++
		}
	}
	return summary
}

// SweepExpiredProxyBindings updates channels that directly reference an expired
// proxy with a configured fallback_mode (proxy or direct). It parses raw JSON
// into a generic map to preserve unknown fields and uses an optimistic CAS
// predicate on the previous setting string to avoid overwriting concurrent edits.
func SweepExpiredProxyBindings() (int, error) {
	if model.DB == nil {
		return 0, nil
	}
	proxies, err := model.ListAllProxies()
	if err != nil {
		return 0, err
	}
	byID := make(map[int]*model.Proxy, len(proxies))
	expired := make(map[int]*model.Proxy)
	nowUnix := common.GetTimestamp()
	for _, p := range proxies {
		byID[p.Id] = p
		if p.IsExpired(nowUnix) && p.FallbackMode != model.ProxyFallbackModeNone {
			expired[p.Id] = p
		}
	}
	if len(expired) == 0 {
		return 0, nil
	}

	var channels []model.Channel
	if err := model.DB.Select("id, setting").Find(&channels).Error; err != nil {
		return 0, err
	}

	updated := 0
	var updateErrs []string
	for i := range channels {
		ch := &channels[i]
		if ch.Setting == nil || strings.TrimSpace(*ch.Setting) == "" {
			continue
		}
		rawSetting := *ch.Setting

		var typed dto.ChannelSettings
		if err := common.Unmarshal([]byte(rawSetting), &typed); err != nil {
			continue
		}
		if typed.EffectiveProxyMode() != dto.ChannelProxyModeProxy || typed.ProxyID <= 0 {
			continue
		}
		expProxy, ok := expired[typed.ProxyID]
		if !ok {
			continue
		}
		targetID, resolved := model.ResolveProxyFallbackTarget(expProxy, byID, nowUnix)
		if !resolved {
			continue
		}

		// Preserve all unknown JSON fields byte-for-byte (including large integers).
		var rawMap map[string]json.RawMessage
		if err := common.Unmarshal([]byte(rawSetting), &rawMap); err != nil || rawMap == nil {
			continue
		}
		if targetID == 0 {
			modeBytes, _ := common.Marshal(dto.ChannelProxyModeDirect)
			rawMap["proxy_mode"] = modeBytes
			delete(rawMap, "proxy_id")
		} else {
			modeBytes, _ := common.Marshal(dto.ChannelProxyModeProxy)
			idBytes, _ := common.Marshal(targetID)
			rawMap["proxy_mode"] = modeBytes
			rawMap["proxy_id"] = idBytes
		}
		nextBytes, err := common.Marshal(rawMap)
		if err != nil {
			updateErrs = append(updateErrs, fmt.Sprintf("channel #%d marshal failed: %v", ch.Id, err))
			continue
		}
		nextSetting := string(nextBytes)
		res := model.DB.Model(&model.Channel{}).
			Where("id = ? AND setting = ?", ch.Id, rawSetting).
			Update("setting", nextSetting)
		if res.Error != nil {
			msg := fmt.Sprintf("channel #%d reroute failed: %v", ch.Id, res.Error)
			common.SysLog(msg)
			updateErrs = append(updateErrs, msg)
			continue
		}
		if res.RowsAffected > 0 {
			updated++
		}
	}
	if updated > 0 {
		model.InitChannelCache()
	}
	if len(updateErrs) > 0 {
		return updated, fmt.Errorf("partial sweep failures (%d): %s", len(updateErrs), strings.Join(updateErrs, "; "))
	}
	return updated, nil
}
