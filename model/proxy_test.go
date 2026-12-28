package model

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/dto"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupProxyTestDB(t *testing.T) {
	t.Helper()
	prevDB := DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Proxy{}, &ProxyPool{}, &ProxyPoolItem{}, &Channel{}))
	DB = db
	t.Cleanup(func() {
		DB = prevDB
	})
}

func TestParseProxyURLStringAndMasking(t *testing.T) {
	p, err := ParseProxyURLString("socks5h://alice:s3cr3t@jp.example.com:1080")
	require.NoError(t, err)
	assert.Equal(t, "socks5h", p.Protocol)
	assert.Equal(t, "jp.example.com", p.Host)
	assert.Equal(t, 1080, p.Port)
	assert.Equal(t, "alice", p.Username)
	assert.Equal(t, "s3cr3t", p.Password)
	assert.Equal(t, "socks5h://alice:s3cr3t@jp.example.com:1080", p.URL())
	assert.Equal(t, "socks5h://alice:***@jp.example.com:1080", p.MaskedURL())
	assert.Equal(t, "socks5h://alice:***@jp.example.com:1080", MaskProxyURL(p.URL()))

	// Default ports for http/https and IPv6 brackets
	pHTTP, err := ParseProxyURLString("http://[::1]")
	require.NoError(t, err)
	assert.Equal(t, "::1", pHTTP.Host)
	assert.Equal(t, 80, pHTTP.Port)

	pHTTPS, err := ParseProxyURLString("https://proxy.example.com")
	require.NoError(t, err)
	assert.Equal(t, 443, pHTTPS.Port)

	_, err = ParseProxyURLString("ftp://example.com:21")
	require.Error(t, err)

	// Invalid URL syntax must never echo embedded password
	_, err = ParseProxyURLString("http://user:SUPER_SECRET_PASS@bad host:8080")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SUPER_SECRET_PASS")

	_, err = ParseProxyURLString("http://user:SUPER_SECRET_PASS@example.com:badport")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SUPER_SECRET_PASS")
}

func TestNormalizeAndParseFailoverStatusCodes(t *testing.T) {
	assert.Equal(t, "403,429,503", NormalizeHTTPStatusCodeList(" 429, 403, 429 , 503 "))
	codes, err := ParseHTTPStatusCodeSet("403,429,503")
	require.NoError(t, err)
	assert.Contains(t, codes, 403)
	assert.Contains(t, codes, 429)
	assert.Contains(t, codes, 503)

	// Must reject 1xx, 2xx, 3xx and out-of-range status codes
	for _, invalid := range []string{"200", "201", "202", "302", "100", "403,200", "403,999"} {
		_, err = ParseHTTPStatusCodeSet(invalid)
		require.Errorf(t, err, "expected error for status list %q", invalid)
	}
}

func TestResolveProxyFallbackTarget(t *testing.T) {
	const now int64 = 1000
	p1 := &Proxy{Id: 1, Status: ProxyStatusEnabled, ExpiresAt: 500, FallbackMode: ProxyFallbackModeProxy, BackupProxyId: 2}
	p2 := &Proxy{Id: 2, Status: ProxyStatusDisabled, FallbackMode: ProxyFallbackModeProxy, BackupProxyId: 3}
	p3 := &Proxy{Id: 3, Status: ProxyStatusEnabled, ExpiresAt: 2000, FallbackMode: ProxyFallbackModeNone}
	pDirect := &Proxy{Id: 4, Status: ProxyStatusEnabled, ExpiresAt: 500, FallbackMode: ProxyFallbackModeDirect}
	pCycleA := &Proxy{Id: 5, Status: ProxyStatusEnabled, ExpiresAt: 500, FallbackMode: ProxyFallbackModeProxy, BackupProxyId: 6}
	pCycleB := &Proxy{Id: 6, Status: ProxyStatusEnabled, ExpiresAt: 500, FallbackMode: ProxyFallbackModeProxy, BackupProxyId: 5}

	byID := map[int]*Proxy{1: p1, 2: p2, 3: p3, 4: pDirect, 5: pCycleA, 6: pCycleB}

	targetID, ok := ResolveProxyFallbackTarget(p1, byID, now)
	require.True(t, ok)
	assert.Equal(t, 3, targetID)

	targetID, ok = ResolveProxyFallbackTarget(pDirect, byID, now)
	require.True(t, ok)
	assert.Equal(t, 0, targetID)

	_, ok = ResolveProxyFallbackTarget(pCycleA, byID, now)
	assert.False(t, ok)
}

func TestValidateProxyBackupChainRejectsCycle(t *testing.T) {
	setupProxyTestDB(t)

	pA := &Proxy{Name: "A", Protocol: "http", Host: "a.local", Port: 8080}
	pB := &Proxy{Name: "B", Protocol: "http", Host: "b.local", Port: 8080}
	require.NoError(t, CreateProxy(pA))
	require.NoError(t, CreateProxy(pB))

	// A -> B is valid
	require.NoError(t, ValidateProxyBackupChain(pA.Id, pB.Id))
	pA.FallbackMode = ProxyFallbackModeProxy
	pA.BackupProxyId = pB.Id
	require.NoError(t, UpdateProxy(pA))

	// B -> A forms a cycle and must be rejected
	err := ValidateProxyBackupChain(pB.Id, pA.Id)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cycle")
}

func TestProxyPoolZeroMaxRetriesPersists(t *testing.T) {
	setupProxyTestDB(t)

	p1 := &Proxy{Name: "JP-1", Protocol: "socks5", Host: "10.0.0.2", Port: 1080}
	require.NoError(t, CreateProxy(p1))

	pool := &ProxyPool{
		Name:                "ZeroRetryPool",
		Strategy:            ProxyPoolStrategyRoundRobin,
		Status:              ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          0,
		FailureThreshold:    3,
		CooldownSeconds:     60,
		Items:               []ProxyPoolItem{{ProxyId: p1.Id, Weight: 1, Enabled: true}},
	}
	require.NoError(t, SaveProxyPoolWithItems(pool, true))

	reloaded, err := GetProxyPoolWithItems(pool.Id)
	require.NoError(t, err)
	assert.Equal(t, 0, reloaded.MaxRetries)
}

func TestProxyAndPoolCRUDAndDeleteProtection(t *testing.T) {
	setupProxyTestDB(t)

	p1 := &Proxy{Name: "JP-1", Protocol: "socks5", Host: "10.0.0.1", Port: 1080, Weight: 2, Tags: "jp, residential, JP"}
	require.NoError(t, CreateProxy(p1))
	assert.Equal(t, "jp,residential", p1.Tags)

	exists, err := ExistsProxyByEndpoint("socks5", "10.0.0.1", 1080, "", "", 0)
	require.NoError(t, err)
	assert.True(t, exists)

	pool := &ProxyPool{
		Name:                "Gemini Non-US",
		Strategy:            ProxyPoolStrategyRoundRobin,
		Status:              ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "429,403",
		MaxRetries:          2,
		FailureThreshold:    3,
		CooldownSeconds:     60,
		Items: []ProxyPoolItem{
			{ProxyId: p1.Id, Weight: 2, Priority: 10, Enabled: true},
		},
	}
	require.NoError(t, SaveProxyPoolWithItems(pool, true))
	assert.Equal(t, "403,429", pool.FailoverStatusCodes)

	// Proxy referenced by a pool cannot be deleted.
	err = DeleteProxyById(p1.Id)
	require.ErrorIs(t, err, ErrProxyInUse)

	// Bind channel to pool and verify channel validation & delete protection.
	ch := &Channel{Name: "Gemini-Ch", Type: 24, Key: "k", Models: "gemini-2.5-flash", Status: 1}
	ch.SetSetting(dto.ChannelSettings{
		ProxyMode:   dto.ChannelProxyModePool,
		ProxyPoolID: pool.Id,
	})
	require.NoError(t, ch.ValidateSettings())
	require.NoError(t, DB.Create(ch).Error)

	_, byPool, err := ScanChannelProxyBindings()
	require.NoError(t, err)
	require.Len(t, byPool[pool.Id], 1)
	assert.Equal(t, ch.Id, byPool[pool.Id][0].Id)

	err = DeleteProxyPoolById(pool.Id)
	require.ErrorIs(t, err, ErrProxyPoolInUse)

	// Unbind channel -> pool can be deleted -> proxy can be deleted.
	ch.SetSetting(dto.ChannelSettings{ProxyMode: dto.ChannelProxyModeDirect})
	require.NoError(t, DB.Save(ch).Error)
	require.NoError(t, DeleteProxyPoolById(pool.Id))
	require.NoError(t, DeleteProxyById(p1.Id))

	// Updating a deleted proxy must return ErrProxyNotFound instead of re-inserting.
	err = UpdateProxy(p1)
	require.ErrorIs(t, err, ErrProxyNotFound)
}

type captureSQLLogger struct {
	logs []string
}

func (l *captureSQLLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }
func (l *captureSQLLogger) Info(context.Context, string, ...any)             {}
func (l *captureSQLLogger) Warn(context.Context, string, ...any)             {}
func (l *captureSQLLogger) Error(context.Context, string, ...any)            {}
func (l *captureSQLLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	l.logs = append(l.logs, sql)
}

func TestProxySensitiveQueriesDoNotLogPlaintextPasswordAndConfigVersionGuardsProbe(t *testing.T) {
	prevDB := DB
	capLogger := &captureSQLLogger{}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: capLogger})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Proxy{}))
	DB = db
	t.Cleanup(func() {
		DB = prevDB
	})

	secretPass := "  MyPlaintextProxySecret!  "
	p := &Proxy{Name: "SecretProxy", Protocol: "socks5", Host: "10.0.0.9", Port: 1080, Username: "alice", Password: secretPass}
	require.NoError(t, CreateProxy(p))
	assert.Equal(t, int64(1), p.ConfigVersion)

	exists, err := ExistsProxyByEndpoint("socks5", "10.0.0.9", 1080, "alice", secretPass, 0)
	require.NoError(t, err)
	assert.True(t, exists)

	// Stale probe with old ConfigVersion=1 must not overwrite after ConfigVersion increments to 2.
	p.ConfigVersion = 2
	p.Host = "10.0.0.10"
	require.NoError(t, UpdateProxy(p))

	require.NoError(t, UpdateProxyProbeSnapshot(p.Id, 1, map[string]any{"exit_ip": "1.2.3.4"}))
	reloaded, err := GetProxyById(p.Id)
	require.NoError(t, err)
	assert.Empty(t, reloaded.ExitIP, "stale config_version probe must not overwrite updated proxy")

	// None of the logged SQL statements may contain the plaintext password.
	joinedLogs := strings.Join(capLogger.logs, "\n")
	assert.NotContains(t, joinedLogs, secretPass)
}
