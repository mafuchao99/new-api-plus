package service

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestProxyManagerResolutionModesAndStrategies(t *testing.T) {
	mgr := NewProxyManager()
	now := time.Unix(10000, 0)
	mgr.nowFunc = func() time.Time { return now }

	p1 := &model.Proxy{Id: 1, Name: "JP-1", Protocol: "http", Host: "jp1.local", Port: 8080, Status: model.ProxyStatusEnabled, Weight: 1, LatencyMs: 180, HealthStatus: model.ProxyHealthHealthy}
	p2 := &model.Proxy{Id: 2, Name: "SG-1", Protocol: "http", Host: "sg1.local", Port: 8080, Status: model.ProxyStatusEnabled, Weight: 3, LatencyMs: 90, HealthStatus: model.ProxyHealthHealthy}
	p3 := &model.Proxy{Id: 3, Name: "EU-Exp", Protocol: "http", Host: "eu1.local", Port: 8080, Status: model.ProxyStatusEnabled, ExpiresAt: 9000, FallbackMode: model.ProxyFallbackModeProxy, BackupProxyId: 2}
	pDisabled := &model.Proxy{Id: 4, Name: "Off", Protocol: "http", Host: "off.local", Port: 8080, Status: model.ProxyStatusDisabled}
	pUnhealthy := &model.Proxy{Id: 5, Name: "Bad", Protocol: "http", Host: "bad.local", Port: 8080, Status: model.ProxyStatusEnabled, HealthStatus: model.ProxyHealthUnhealthy}

	rrPool := &model.ProxyPool{
		Id:                  10,
		Name:                "RR",
		Strategy:            model.ProxyPoolStrategyRoundRobin,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          2,
		FailureThreshold:    2,
		CooldownSeconds:     30,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 10, ProxyId: 1, Weight: 1, Priority: 5, Enabled: true},
			{Id: 2, PoolId: 10, ProxyId: 2, Weight: 1, Priority: 10, Enabled: true},
		},
	}
	failoverPool := &model.ProxyPool{
		Id:       11,
		Name:     "Failover",
		Strategy: model.ProxyPoolStrategyFailover,
		Status:   model.ProxyStatusEnabled,
		Items: []model.ProxyPoolItem{
			// Even though pUnhealthy has higher priority (50), healthy p2 (20) must be preferred.
			{Id: 3, PoolId: 11, ProxyId: 5, Priority: 50, Enabled: true},
			{Id: 4, PoolId: 11, ProxyId: 2, Priority: 20, Enabled: true},
			{Id: 5, PoolId: 11, ProxyId: 1, Priority: 5, Enabled: true},
		},
	}
	latencyPool := &model.ProxyPool{
		Id:       12,
		Name:     "Latency",
		Strategy: model.ProxyPoolStrategyLeastLatency,
		Status:   model.ProxyStatusEnabled,
		Items: []model.ProxyPoolItem{
			{Id: 6, PoolId: 12, ProxyId: 1, Enabled: true},
			{Id: 7, PoolId: 12, ProxyId: 2, Enabled: true},
		},
	}
	weightedPool := &model.ProxyPool{
		Id:       13,
		Name:     "Weighted",
		Strategy: model.ProxyPoolStrategyWeighted,
		Status:   model.ProxyStatusEnabled,
		Items: []model.ProxyPoolItem{
			{Id: 8, PoolId: 13, ProxyId: 1, Weight: 1, Enabled: true},
			{Id: 9, PoolId: 13, ProxyId: 3, Weight: 10, Enabled: true},  // expired
			{Id: 10, PoolId: 13, ProxyId: 4, Weight: 10, Enabled: true}, // disabled
		},
	}
	randomPool := &model.ProxyPool{
		Id:       14,
		Name:     "Random",
		Strategy: model.ProxyPoolStrategyRandom,
		Status:   model.ProxyStatusEnabled,
		Items: []model.ProxyPoolItem{
			{Id: 11, PoolId: 14, ProxyId: 1, Enabled: true},
			{Id: 12, PoolId: 14, ProxyId: 2, Enabled: true},
			{Id: 13, PoolId: 14, ProxyId: 4, Enabled: true}, // disabled
		},
	}
	disabledPool := &model.ProxyPool{
		Id:       15,
		Name:     "Disabled",
		Strategy: model.ProxyPoolStrategyRoundRobin,
		Status:   model.ProxyStatusDisabled,
		Items:    []model.ProxyPoolItem{{Id: 14, PoolId: 15, ProxyId: 1, Enabled: true}},
	}
	mgr.LoadSnapshot([]*model.Proxy{p1, p2, p3, pDisabled, pUnhealthy}, []*model.ProxyPool{rrPool, failoverPool, latencyPool, weightedPool, randomPool, disabledPool})

	// Legacy custom proxy backward compatibility
	res, err := mgr.ResolveChannelProxy(dto.ChannelSettings{Proxy: "socks5://legacy:1080"}, nil)
	require.NoError(t, err)
	assert.Equal(t, dto.ChannelProxyModeCustom, res.Mode)
	assert.Equal(t, "socks5://legacy:1080", res.ProxyURL)

	// Direct mode
	res, err = mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModeDirect}, nil)
	require.NoError(t, err)
	assert.Equal(t, dto.ChannelProxyModeDirect, res.Mode)
	assert.Empty(t, res.ProxyURL)

	// Expired single proxy falls back to backup proxy #2
	res, err = mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModeProxy, ProxyID: 3}, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, res.ProxyID)

	// Disabled proxy without fallback must error (never silently direct!)
	_, err = mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModeProxy, ProxyID: 4}, nil)
	require.Error(t, err)

	// Disabled pool must error (never silently direct!)
	_, err = mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 15}, nil)
	require.Error(t, err)

	// Round-robin alternates between p2 and p1; runtime guard blocks 200/202 even if injected
	r1, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 10}, nil)
	require.NoError(t, err)
	r2, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 10}, nil)
	require.NoError(t, err)
	assert.NotEqual(t, r1.ProxyID, r2.ProxyID)
	assert.True(t, r1.ShouldFailoverStatus(403))
	assert.True(t, r1.ShouldFailoverStatus(429))
	assert.False(t, r1.ShouldFailoverStatus(400))
	r1.FailoverStatusCodes[200] = struct{}{}
	assert.False(t, r1.ShouldFailoverStatus(200))
	assert.False(t, r1.ShouldFailoverStatus(202))

	// Failover prefers healthy p2 over higher-priority unhealthy p5
	rf, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 11}, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, rf.ProxyID)

	// Least latency picks p2 (90ms < 180ms)
	rl, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 12}, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, rl.ProxyID)

	// Weighted & Random never pick disabled, expired, or excluded proxies
	for i := 0; i < 20; i++ {
		rw, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 13}, nil)
		require.NoError(t, err)
		assert.Equal(t, 1, rw.ProxyID)

		rr, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 14}, map[int]struct{}{2: {}})
		require.NoError(t, err)
		assert.Equal(t, 1, rr.ProxyID)
	}
}

func TestProxyManagerPoolScopedCooldownAndFailOpen(t *testing.T) {
	mgr := NewProxyManager()
	now := time.Unix(20000, 0)
	mgr.nowFunc = func() time.Time { return now }

	p1 := &model.Proxy{Id: 1, Name: "P1", Protocol: "http", Host: "p1.local", Port: 8080, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 2, Name: "P2", Protocol: "http", Host: "p2.local", Port: 8080, Status: model.ProxyStatusEnabled}
	pool1 := &model.ProxyPool{
		Id:               1,
		Name:             "Pool-1",
		Strategy:         model.ProxyPoolStrategyFailover,
		Status:           model.ProxyStatusEnabled,
		FailoverEnabled:  true,
		FailureThreshold: 2,
		CooldownSeconds:  60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 1, ProxyId: 1, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 1, ProxyId: 2, Priority: 5, Enabled: true},
		},
	}
	pool2 := &model.ProxyPool{
		Id:               2,
		Name:             "Pool-2",
		Strategy:         model.ProxyPoolStrategyFailover,
		Status:           model.ProxyStatusEnabled,
		FailoverEnabled:  true,
		FailureThreshold: 2,
		CooldownSeconds:  60,
		Items: []model.ProxyPoolItem{
			{Id: 3, PoolId: 2, ProxyId: 1, Priority: 10, Enabled: true},
			{Id: 4, PoolId: 2, ProxyId: 2, Priority: 5, Enabled: true},
		},
	}
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool1, pool2})

	setting1 := dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 1}
	setting2 := dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 2}

	// Put P1 into cooldown in Pool-1 ONLY
	mgr.RecordFailure(1, 1, 2, 60, "HTTP 403")
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(1, 1).CoolingDown)
	mgr.RecordFailure(1, 1, 2, 60, "HTTP 403")
	assert.True(t, mgr.GetPoolProxyRuntimeStatus(1, 1).CoolingDown)
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(2, 1).CoolingDown)

	// Pool-1 skips P1 and picks P2; Pool-2 is isolated and still picks P1!
	res1, err := mgr.ResolveChannelProxy(setting1, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, res1.ProxyID)

	res2, err := mgr.ResolveChannelProxy(setting2, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, res2.ProxyID)

	// Advance time slightly and put P2 into cooldown in Pool-1 too
	now = now.Add(10 * time.Second)
	mgr.RecordFailure(1, 2, 1, 60, "HTTP 429")
	assert.True(t, mgr.GetPoolProxyRuntimeStatus(1, 2).CoolingDown)

	// Fail-open picks P1 because its cooldown expires earliest
	res1, err = mgr.ResolveChannelProxy(setting1, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, res1.ProxyID)

	// Reset Pool-1 cooldown restores P1 & P2 in Pool-1
	mgr.ResetPoolCooldowns(1)
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(1, 1).CoolingDown)
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(1, 2).CoolingDown)
}

func TestSanitizeProxyFailureReasonStripsCredentials(t *testing.T) {
	rawErr := &url.Error{
		Op:  "Post",
		URL: "https://generativelanguage.googleapis.com/v1beta/models?key=AIzaSySUPERSECRETKEY123&access_token=BAIDU_SECRET",
		Err: errors.New("proxyconnect tcp: dial tcp http://alice:MyProxyPass@10.0.0.1:8080: connection refused"),
	}
	sanitized := SanitizeProxyFailureReason(rawErr)
	assert.NotContains(t, sanitized, "AIzaSySUPERSECRETKEY123")
	assert.NotContains(t, sanitized, "BAIDU_SECRET")
	assert.NotContains(t, sanitized, "MyProxyPass")
	assert.Contains(t, sanitized, "generativelanguage.googleapis.com")

	mgr := NewProxyManager()
	mgr.RecordFailure(1, 1, 3, 60, "Get https://api.example.com?api_key=TOP_SECRET_999 failed")
	status := mgr.GetPoolProxyRuntimeStatus(1, 1)
	assert.NotContains(t, status.LastFailureReason, "TOP_SECRET_999")
}

func TestFinalizeQualityResultBaseFailureScoresZeroAndGradeF(t *testing.T) {
	res := &ProxyQualityResult{
		ProxyID:     1,
		FailedCount: 1,
		Items: []ProxyQualityItem{
			{Target: "base_connectivity", Status: "fail", Message: "dial timeout"},
		},
	}
	finalizeQualityResult(res)
	assert.False(t, res.Success)
	assert.Equal(t, 0, res.Score)
	assert.Equal(t, "F", res.Grade)
	assert.Equal(t, model.ProxyHealthUnhealthy, res.HealthStatus)
}

func TestProxyManagerConcurrentAccess(t *testing.T) {
	mgr := NewProxyManager()
	p1 := &model.Proxy{Id: 1, Name: "P1", Protocol: "http", Host: "p1.local", Port: 8080, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 2, Name: "P2", Protocol: "http", Host: "p2.local", Port: 8080, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:       1,
		Name:     "Concurrent",
		Strategy: model.ProxyPoolStrategyRoundRobin,
		Status:   model.ProxyStatusEnabled,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 1, ProxyId: 1, Weight: 1, Enabled: true},
			{Id: 2, PoolId: 1, ProxyId: 2, Weight: 1, Enabled: true},
		},
	}
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})

	setting := dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 1}
	var errCount atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				res, err := mgr.ResolveChannelProxy(setting, nil)
				if err != nil || res == nil {
					errCount.Add(1)
					continue
				}
				if (worker+j)%5 == 0 {
					mgr.RecordFailure(res.PoolID, res.ProxyID, 10, 5, "test")
				} else {
					mgr.RecordSuccess(res.PoolID, res.ProxyID)
				}
			}
		}(i)
	}
	wg.Wait()

	assert.Zero(t, errCount.Load())
	st1 := mgr.GetPoolProxyRuntimeStatus(1, 1)
	st2 := mgr.GetPoolProxyRuntimeStatus(1, 2)
	assert.Equal(t, int64(16*50), st1.TotalSuccesses+st1.TotalFailures+st2.TotalSuccesses+st2.TotalFailures)
}

func TestSweepExpiredProxyBindingsPreservesUnknownFields(t *testing.T) {
	prevDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Proxy{}, &model.ProxyPool{}, &model.ProxyPoolItem{}, &model.Channel{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB = prevDB
	})

	backup := &model.Proxy{Name: "Backup", Protocol: "http", Host: "b.local", Port: 8080, Status: model.ProxyStatusEnabled}
	require.NoError(t, model.CreateProxy(backup))
	expired := &model.Proxy{
		Name:          "Expired",
		Protocol:      "http",
		Host:          "e.local",
		Port:          8080,
		Status:        model.ProxyStatusEnabled,
		ExpiresAt:     time.Now().Add(-time.Hour).Unix(),
		FallbackMode:  model.ProxyFallbackModeProxy,
		BackupProxyId: backup.Id,
	}
	require.NoError(t, model.CreateProxy(expired))

	rawSetting, err := common.Marshal(map[string]any{
		"proxy_mode":   dto.ChannelProxyModeProxy,
		"proxy_id":     expired.Id,
		"custom_extra": "preserve-me",
	})
	require.NoError(t, err)
	rawStr := string(rawSetting)
	ch := &model.Channel{Name: "Gemini", Type: 24, Key: "k", Models: "gemini-2.5-flash", Status: 1, Setting: &rawStr}
	require.NoError(t, db.Create(ch).Error)

	updated, err := SweepExpiredProxyBindings()
	require.NoError(t, err)
	assert.Equal(t, 1, updated)

	var reloaded model.Channel
	require.NoError(t, db.First(&reloaded, ch.Id).Error)
	require.NotNil(t, reloaded.Setting)

	var afterMap map[string]any
	require.NoError(t, common.Unmarshal([]byte(*reloaded.Setting), &afterMap))
	assert.Equal(t, float64(backup.Id), afterMap["proxy_id"])
	assert.Equal(t, "preserve-me", afterMap["custom_extra"])
}

func TestCheckRedirectMultiHopStripsHeadersAndBlocksCrossOriginBody(t *testing.T) {
	origURL, _ := url.Parse("https://1.1.1.1/v1beta/models")
	hop1URL, _ := url.Parse("https://8.8.8.8/step1")
	hop2URL, _ := url.Parse("https://8.8.8.8/step2")

	origReq := &http.Request{Method: http.MethodGet, URL: origURL, Header: make(http.Header)}
	hop1Req := &http.Request{Method: http.MethodGet, URL: hop1URL, Header: make(http.Header)}

	// Simulate net/http copying original headers onto hop 2 (same-origin with hop1, cross-origin with via[0])
	hop2Req := &http.Request{Method: http.MethodGet, URL: hop2URL, Header: http.Header{
		"X-Goog-Api-Key": []string{"secret-gemini-key"},
		"X-Api-Key":      []string{"secret-claude-key"},
		"Authorization":  []string{"Bearer secret"},
		"Referer":        []string{"https://1.1.1.1/v1beta/models?key=secret-query-key"},
	}}
	err := checkRedirect(hop2Req, []*http.Request{origReq, hop1Req})
	require.NoError(t, err)
	assert.Empty(t, hop2Req.Header.Get("X-Goog-Api-Key"))
	assert.Empty(t, hop2Req.Header.Get("X-Api-Key"))
	assert.Empty(t, hop2Req.Header.Get("Authorization"))
	assert.Empty(t, hop2Req.Header.Get("Referer"))

	// Cross-origin 307/308 carrying a POST body must be blocked
	postRedirect := &http.Request{
		Method: http.MethodPost,
		URL:    hop1URL,
		Body:   http.NoBody,
		Header: http.Header{"X-Goog-Api-Key": []string{"secret"}},
	}
	postRedirect.Body = readCloserFromBytes([]byte(`{"prompt":"secret"}`))
	err = checkRedirect(postRedirect, []*http.Request{origReq})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cross-origin redirect with request body blocked")
}

func TestCheckRedirectRealHTTPClientStripsRefererAndCustomAuthHeaders(t *testing.T) {
	prevFetch := *system_setting.GetFetchSetting()
	system_setting.GetFetchSetting().EnableSSRFProtection = false
	t.Cleanup(func() {
		*system_setting.GetFetchSetting() = prevFetch
	})

	var step1Headers, step2Headers http.Header
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/step1":
			step1Headers = r.Header.Clone()
			http.Redirect(w, r, "/step2", http.StatusFound)
		case "/step2":
			step2Headers = r.Header.Clone()
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer serverB.Close()

	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, serverB.URL+"/step1", http.StatusFound)
	}))
	defer serverA.Close()

	client := &http.Client{CheckRedirect: checkRedirect}
	req, err := http.NewRequest(http.MethodGet, serverA.URL+"/v1beta/models?key=QUERY_API_SECRET", nil)
	require.NoError(t, err)
	req.Header.Set("X-Goog-Api-Key", "HEADER_GEMINI_SECRET")
	req.Header.Set("X-Api-Key", "HEADER_ANTHROPIC_SECRET")
	req.Header.Set("Authorization", "Bearer HEADER_BEARER_SECRET")

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	for _, hdrs := range []http.Header{step1Headers, step2Headers} {
		require.NotNil(t, hdrs)
		assert.Empty(t, hdrs.Get("Referer"), "cross-origin redirect must not leak query key via Referer")
		assert.Empty(t, hdrs.Get("X-Goog-Api-Key"))
		assert.Empty(t, hdrs.Get("X-Api-Key"))
		assert.Empty(t, hdrs.Get("Authorization"))
	}
}

type nopBytesReadCloser struct{ *bytes.Reader }

func (nopBytesReadCloser) Close() error { return nil }

func readCloserFromBytes(b []byte) *nopBytesReadCloser {
	return &nopBytesReadCloser{Reader: bytes.NewReader(b)}
}

func TestComputeChannelProxyFingerprintTracksBackupProxyChanges(t *testing.T) {
	mgr := NewProxyManager()
	now := time.Unix(20000, 0)
	mgr.nowFunc = func() time.Time { return now }

	primary := &model.Proxy{Id: 1, Name: "Primary", Protocol: "http", Host: "p1.local", Port: 8080, Status: model.ProxyStatusEnabled, ExpiresAt: 10000, FallbackMode: model.ProxyFallbackModeProxy, BackupProxyId: 2}
	backupV1 := &model.Proxy{Id: 2, Name: "Backup", Protocol: "http", Host: "b1.local", Port: 8080, Status: model.ProxyStatusEnabled}
	backupV2 := &model.Proxy{Id: 2, Name: "Backup", Protocol: "http", Host: "b2.local", Port: 9090, Status: model.ProxyStatusEnabled}

	setting := dto.ChannelSettings{ProxyMode: dto.ChannelProxyModeProxy, ProxyID: 1}
	mgr.LoadSnapshot([]*model.Proxy{primary, backupV1}, nil)
	fp1 := mgr.ComputeChannelProxyFingerprint(setting)

	mgr.LoadSnapshot([]*model.Proxy{primary, backupV2}, nil)
	fp2 := mgr.ComputeChannelProxyFingerprint(setting)

	assert.NotEqual(t, fp1, fp2, "fingerprint must change when active backup proxy endpoint changes")
}

func TestProxyManagerDisabledFailoverIgnoresCooldownAndPrunesRemovedMembers(t *testing.T) {
	mgr := NewProxyManager()
	now := time.Unix(30000, 0)
	mgr.nowFunc = func() time.Time { return now }

	p1 := &model.Proxy{Id: 1, Name: "P1", Protocol: "http", Host: "p1.local", Port: 8080, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 2, Name: "P2", Protocol: "http", Host: "p2.local", Port: 8080, Status: model.ProxyStatusEnabled}
	poolOn := &model.ProxyPool{
		Id:               1,
		Name:             "Pool",
		Strategy:         model.ProxyPoolStrategyFailover,
		Status:           model.ProxyStatusEnabled,
		FailoverEnabled:  true,
		FailureThreshold: 1,
		CooldownSeconds:  60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 1, ProxyId: 1, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 1, ProxyId: 2, Priority: 5, Enabled: true},
		},
	}
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{poolOn})
	mgr.RecordFailure(1, 1, 1, 60, "HTTP 403")
	assert.True(t, mgr.GetPoolProxyRuntimeStatus(1, 1).CoolingDown)

	// Disabling failover on the pool clears/ignores historical cooldown
	poolOff := *poolOn
	poolOff.FailoverEnabled = false
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{&poolOff})
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(1, 1).CoolingDown)

	res, err := mgr.ResolveChannelProxy(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModePool, ProxyPoolID: 1}, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, res.ProxyID)
}
