package channel

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	common2 "github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func startMockHTTPProxy(t *testing.T, onRequest func(w http.ResponseWriter, r *http.Request)) (string, int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		onRequest(w, r)
	}))
	t.Cleanup(srv.Close)
	parsed, err := url.Parse(srv.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	return parsed.Hostname(), port
}

func reserveClosedLocalPort(t *testing.T) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().(*net.TCPAddr)
	require.NoError(t, ln.Close())
	return "127.0.0.1", addr.Port
}

func TestReaderOnlyPreservesSeekerAndHidesCloser(t *testing.T) {
	storage, err := common2.CreateBodyStorage([]byte("hello world"))
	require.NoError(t, err)
	defer storage.Close()

	wrapped := common2.ReaderOnly(storage)
	_, isSeeker := wrapped.(io.ReadSeeker)
	rb, isReplayable := wrapped.(common2.ReplayableBody)
	_, isCloser := wrapped.(io.Closer)
	assert.True(t, isSeeker, "ReaderOnly should preserve io.ReadSeeker for BodyStorage")
	assert.True(t, isReplayable, "ReaderOnly should preserve ReplayableBody for independent cursors")
	assert.False(t, isCloser, "ReaderOnly must hide io.Closer so http.Client does not close BodyStorage")

	// Verify two independent readers do not interfere with each other's read cursor.
	r1, err := rb.NewIndependentReader()
	require.NoError(t, err)
	r2, err := rb.NewIndependentReader()
	require.NoError(t, err)
	buf1 := make([]byte, 5)
	_, err = io.ReadFull(r1, buf1)
	require.NoError(t, err)
	all2, err := io.ReadAll(r2)
	require.NoError(t, err)
	rest1, err := io.ReadAll(r1)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(buf1))
	assert.Equal(t, " world", string(rest1))
	assert.Equal(t, "hello world", string(all2))
}

func TestDoRequestProxyPoolFailoverReplaysBodyStorage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	var p1Hits, p2Hits atomic.Int32
	var receivedBodyOnP2 string

	host1, port1 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p1Hits.Add(1)
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"User location is not supported"}`))
	})
	host2, port2 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p2Hits.Add(1)
		b, _ := io.ReadAll(r.Body)
		receivedBodyOnP2 = string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	p1 := &model.Proxy{Id: 101, Name: "US-Blocked", Protocol: "http", Host: host1, Port: port1, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 102, Name: "JP-Clean", Protocol: "http", Host: host2, Port: port2, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  201,
		Name:                "Gemini Pool",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          2,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 201, ProxyId: 101, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 201, ProxyId: 102, Priority: 5, Enabled: true},
		},
	}

	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	payload := `{"model":"gemini-decisions","input":"hello world"}`
	bodyReader, size, closer, err := relaycommon.NewOutboundJSONBody([]byte(payload))
	require.NoError(t, err)
	defer closer.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 201,
			},
		},
		UpstreamRequestBodySize: size,
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "http://upstream.example/v1beta/decisions", bodyReader)
	require.NoError(t, err)
	applyUpstreamContentLength(req, info)
	// Confirm req.GetBody stays nil so default 307/308 redirect semantics are preserved.
	assert.Nil(t, req.GetBody)

	resp, err := doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(bodyReader, info))
	require.NoError(t, err)
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, `{"ok":true}`, string(respBytes))
	assert.Equal(t, int32(1), p1Hits.Load())
	assert.Equal(t, int32(1), p2Hits.Load())
	assert.Equal(t, payload, receivedBodyOnP2)
	assert.True(t, mgr.GetPoolProxyRuntimeStatus(201, 101).CoolingDown)
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(201, 102).CoolingDown)
}

func TestDoRequestDoesNotDoubleSubmitPostAfterUpstreamReadDisconnect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	var p1Hits, p2Hits atomic.Int32
	host1, port1 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p1Hits.Add(1)
		// Upstream receives full POST body, then drops connection before writing headers.
		_, _ = io.ReadAll(r.Body)
		hj, ok := w.(http.Hijacker)
		if ok {
			conn, _, err := hj.Hijack()
			if err == nil {
				_ = conn.Close()
			}
		}
	})
	host2, port2 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p2Hits.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	p1 := &model.Proxy{Id: 111, Name: "DropAfterRead", Protocol: "http", Host: host1, Port: port1, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 112, Name: "Backup", Protocol: "http", Host: host2, Port: port2, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  211,
		Name:                "NonIdempotentGuard",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          2,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 211, ProxyId: 111, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 211, ProxyId: 112, Priority: 5, Enabled: true},
		},
	}

	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	bodyReader, size, closer, err := relaycommon.NewOutboundJSONBody([]byte(`{"task":"create_video"}`))
	require.NoError(t, err)
	defer closer.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 211,
			},
		},
		UpstreamRequestBodySize: size,
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "http://upstream.example/v1/videos", bodyReader)
	require.NoError(t, err)
	applyUpstreamContentLength(req, info)

	_, err = doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(bodyReader, info))
	require.Error(t, err)
	assert.Equal(t, int32(1), p1Hits.Load())
	assert.Equal(t, int32(0), p2Hits.Load(), "POST must not be re-submitted after headers were written")
	var apiErr *types.NewAPIError
	require.True(t, errors.As(err, &apiErr), "expected *types.NewAPIError")
	assert.True(t, types.IsSkipRetryError(apiErr), "post-write non-idempotent network error must carry SkipRetry to block outer channel retries")
}

func TestDoRequestDoesNotPenalizeProxyOnClientCancel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	started := make(chan struct{})
	release := make(chan struct{})
	host1, port1 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	t.Cleanup(func() {
		close(release)
	})
	p1 := &model.Proxy{Id: 141, Name: "Slow", Protocol: "http", Host: host1, Port: port1, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  241,
		Name:                "CancelPool",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          1,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items:               []model.ProxyPoolItem{{Id: 1, PoolId: 241, ProxyId: 141, Priority: 10, Enabled: true}},
	}
	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	reqCtx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil).WithContext(reqCtx)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 241,
			},
		},
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://upstream.example/v1beta/decisions", bytes.NewReader([]byte(`{}`)))
	require.NoError(t, err)

	_, err = doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(nil, info))
	require.Error(t, err)
	assert.False(t, mgr.GetPoolProxyRuntimeStatus(241, 141).CoolingDown, "client cancellation must not trip proxy cooldown")
	assert.Zero(t, mgr.GetPoolProxyRuntimeStatus(241, 141).TotalFailures)
}

func TestDoRequestDoesNotReplayPostOn504TimeoutStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	var p1Hits, p2Hits atomic.Int32
	host1, port1 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p1Hits.Add(1)
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = w.Write([]byte(`{"error":"gateway timeout"}`))
	})
	host2, port2 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p2Hits.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	p1 := &model.Proxy{Id: 151, Name: "P1", Protocol: "http", Host: host1, Port: port1, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 152, Name: "P2", Protocol: "http", Host: host2, Port: port2, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  251,
		Name:                "TimeoutGuard",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,504",
		MaxRetries:          2,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 251, ProxyId: 151, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 251, ProxyId: 152, Priority: 5, Enabled: true},
		},
	}
	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	bodyReader, size, closer, err := relaycommon.NewOutboundJSONBody([]byte(`{"task":"gen"}`))
	require.NoError(t, err)
	defer closer.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 251,
			},
		},
		UpstreamRequestBodySize: size,
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "http://upstream.example/v1beta/decisions", bodyReader)
	require.NoError(t, err)

	resp, err := doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(bodyReader, info))
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusGatewayTimeout, resp.StatusCode)
	assert.Equal(t, int32(1), p1Hits.Load())
	assert.Equal(t, int32(0), p2Hits.Load(), "non-idempotent POST must not retry on 504 timeout")
}

func TestDoRequestFailoverOnPreWriteProxyDialFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	closedHost, closedPort := reserveClosedLocalPort(t)
	var p2Hits atomic.Int32
	var receivedBody string
	host2, port2 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p2Hits.Add(1)
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"recovered":true}`))
	})

	p1 := &model.Proxy{Id: 121, Name: "DeadProxy", Protocol: "http", Host: closedHost, Port: closedPort, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 122, Name: "HealthyProxy", Protocol: "http", Host: host2, Port: port2, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  221,
		Name:                "DialFailover",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          2,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 221, ProxyId: 121, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 221, ProxyId: 122, Priority: 5, Enabled: true},
		},
	}

	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	payload := `{"model":"gemini-decisions","input":"prewrite"}`
	bodyReader, size, closer, err := relaycommon.NewOutboundJSONBody([]byte(payload))
	require.NoError(t, err)
	defer closer.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 221,
			},
		},
		UpstreamRequestBodySize: size,
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "http://upstream.example/v1beta/decisions", bodyReader)
	require.NoError(t, err)
	applyUpstreamContentLength(req, info)

	resp, err := doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(bodyReader, info))
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, int32(1), p2Hits.Load())
	assert.Equal(t, payload, receivedBody)
}

func TestDoRequestAllProxiesFailReturnsLastResponseBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	host1, port1 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"blocked-1"}`))
	})
	host2, port2 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"blocked-2"}`))
	})

	p1 := &model.Proxy{Id: 131, Name: "P1", Protocol: "http", Host: host1, Port: port1, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 132, Name: "P2", Protocol: "http", Host: host2, Port: port2, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  231,
		Name:                "AllBlocked",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403",
		MaxRetries:          2,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 231, ProxyId: 131, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 231, ProxyId: 132, Priority: 5, Enabled: true},
		},
	}

	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	buf := bytes.NewBufferString(`{"x":1}`)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 231,
			},
		},
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "http://upstream.example/v1beta/decisions", buf)
	require.NoError(t, err)

	resp, err := doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(buf, info))
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, `{"error":"blocked-2"}`, string(body))
}

func TestDoRequestDoesNotRetryUnconfiguredStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	service.ResetProxyClientCache()

	var p1Hits, p2Hits atomic.Int32
	host1, port1 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p1Hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	})
	host2, port2 := startMockHTTPProxy(t, func(w http.ResponseWriter, r *http.Request) {
		p2Hits.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	p1 := &model.Proxy{Id: 103, Name: "P1", Protocol: "http", Host: host1, Port: port1, Status: model.ProxyStatusEnabled}
	p2 := &model.Proxy{Id: 104, Name: "P2", Protocol: "http", Host: host2, Port: port2, Status: model.ProxyStatusEnabled}
	pool := &model.ProxyPool{
		Id:                  202,
		Name:                "Strict Pool",
		Strategy:            model.ProxyPoolStrategyFailover,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: "403,429",
		MaxRetries:          2,
		FailureThreshold:    1,
		CooldownSeconds:     60,
		Items: []model.ProxyPoolItem{
			{Id: 1, PoolId: 202, ProxyId: 103, Priority: 10, Enabled: true},
			{Id: 2, PoolId: 202, ProxyId: 104, Priority: 5, Enabled: true},
		},
	}

	mgr := service.GetProxyManager()
	mgr.LoadSnapshot([]*model.Proxy{p1, p2}, []*model.ProxyPool{pool})
	t.Cleanup(func() {
		mgr.LoadSnapshot(nil, nil)
		service.ResetProxyClientCache()
	})

	bodyReader, size, closer, err := relaycommon.NewOutboundJSONBody([]byte(`{"x":1}`))
	require.NoError(t, err)
	defer closer.Close()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", nil)

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{
				ProxyMode:   dto.ChannelProxyModePool,
				ProxyPoolID: 202,
			},
		},
		UpstreamRequestBodySize: size,
	}

	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "http://upstream.example/v1beta/decisions", bodyReader)
	require.NoError(t, err)
	applyUpstreamContentLength(req, info)

	resp, err := doRequestWithReplayer(c, req, info, buildProxyFailoverBodyReplayer(bodyReader, info))
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, int32(1), p1Hits.Load())
	assert.Equal(t, int32(0), p2Hits.Load())
}
