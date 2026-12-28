package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"golang.org/x/net/proxy"
)

var (
	httpClient      *http.Client
	proxyClientLock sync.Mutex
	proxyClients    = make(map[string]*http.Client)
)

func isSameOrigin(a *url.URL, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func stripSensitiveHeaders(req *http.Request) {
	if req == nil {
		return
	}
	for _, header := range []string{
		"Authorization",
		"Proxy-Authorization",
		"X-Api-Key",
		"X-Goog-Api-Key",
		"Api-Key",
		"Referer",
	} {
		req.Header.Del(header)
	}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	fetchSetting := system_setting.GetFetchSetting()
	urlStr := req.URL.String()
	if err := common.ValidateURLWithFetchSetting(urlStr, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
		return fmt.Errorf("redirect to %s blocked: %v", urlStr, err)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	if len(via) > 0 {
		// Always compare against the initial request origin (via[0]) because net/http
		// copies headers from via[0] on every hop. Also check if any prior hop crossed origin.
		initialURL := via[0].URL
		crossedOrigin := !isSameOrigin(req.URL, initialURL)
		if !crossedOrigin {
			for _, hop := range via[1:] {
				if !isSameOrigin(hop.URL, initialURL) {
					crossedOrigin = true
					break
				}
			}
		}
		if crossedOrigin {
			stripSensitiveHeaders(req)
			if req.Body != nil {
				return fmt.Errorf("cross-origin redirect with request body blocked")
			}
		}
	}
	return nil
}

func applyRelayHTTP2Config(transport *http.Transport) {
	if transport == nil || common.RelayHTTP2PingIdleTimeout <= 0 {
		return
	}
	const maxTimeoutSeconds = 86400
	if transport.HTTP2 == nil {
		transport.HTTP2 = &http.HTTP2Config{}
	}
	transport.HTTP2.SendPingTimeout = time.Duration(min(common.RelayHTTP2PingIdleTimeout, maxTimeoutSeconds)) * time.Second
	transport.HTTP2.PingTimeout = time.Duration(min(max(common.RelayHTTP2PingTimeout, 0), maxTimeoutSeconds)) * time.Second
}

func InitHttpClient() {
	transport := &http.Transport{
		MaxIdleConns:        common.RelayMaxIdleConns,
		MaxIdleConnsPerHost: common.RelayMaxIdleConnsPerHost,
		IdleConnTimeout:     time.Duration(common.RelayIdleConnTimeout) * time.Second,
		ForceAttemptHTTP2:   true,
		Proxy:               http.ProxyFromEnvironment, // Support HTTP_PROXY, HTTPS_PROXY, NO_PROXY env vars
	}
	applyRelayHTTP2Config(transport)
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig
	}

	if common.RelayTimeout == 0 {
		httpClient = &http.Client{
			Transport:     transport,
			CheckRedirect: checkRedirect,
		}
	} else {
		httpClient = &http.Client{
			Transport:     transport,
			Timeout:       time.Duration(common.RelayTimeout) * time.Second,
			CheckRedirect: checkRedirect,
		}
	}
}

func GetHttpClient() *http.Client {
	return httpClient
}

// GetHttpClientWithProxy returns the default client or a proxy-enabled one when proxyURL is provided.
func GetHttpClientWithProxy(proxyURL string) (*http.Client, error) {
	if proxyURL == "" {
		return GetHttpClient(), nil
	}
	return NewProxyHttpClient(proxyURL)
}

// GetHttpClientForChannelSetting resolves the effective proxy (direct, custom,
// single managed proxy, or proxy pool) for a channel and returns the matching
// HTTP client.
func GetHttpClientForChannelSetting(setting dto.ChannelSettings) (*http.Client, error) {
	proxyURL, err := ResolveChannelProxyURL(setting)
	if err != nil {
		return nil, err
	}
	return GetHttpClientWithProxy(proxyURL)
}

// EvictProxyHttpClient closes idle connections and evicts a single proxy URL
// from the cached client map (called when a proxy node is updated or deleted).
func EvictProxyHttpClient(proxyURL string) {
	if proxyURL == "" {
		return
	}
	proxyClientLock.Lock()
	client, ok := proxyClients[proxyURL]
	if ok {
		delete(proxyClients, proxyURL)
	}
	proxyClientLock.Unlock()
	if ok && client != nil {
		if transport, ok := client.Transport.(*http.Transport); ok && transport != nil {
			transport.CloseIdleConnections()
		}
	}
}

// ResetProxyClientCache 清空代理客户端缓存，确保下次使用时重新初始化
func ResetProxyClientCache() {
	proxyClientLock.Lock()
	oldClients := proxyClients
	proxyClients = make(map[string]*http.Client)
	proxyClientLock.Unlock()
	for _, client := range oldClients {
		if client == nil {
			continue
		}
		if transport, ok := client.Transport.(*http.Transport); ok && transport != nil {
			transport.CloseIdleConnections()
		}
	}
}

func isDisallowedPrivateIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func ValidateProxyDialHost(host string) error {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return fmt.Errorf("proxy host is required")
	}
	if strings.ContainsAny(trimmed, "\r\n\t /\\") {
		return fmt.Errorf("proxy host contains invalid characters")
	}
	if common.GetEnvOrDefaultBool("PROXY_DISALLOW_PRIVATE_IP", false) {
		if ip := net.ParseIP(trimmed); ip != nil {
			if isDisallowedPrivateIP(ip) {
				return fmt.Errorf("private or loopback proxy host is disallowed by PROXY_DISALLOW_PRIVATE_IP")
			}
		} else if strings.EqualFold(trimmed, "localhost") || strings.HasSuffix(strings.ToLower(trimmed), ".local") {
			return fmt.Errorf("localhost proxy host is disallowed by PROXY_DISALLOW_PRIVATE_IP")
		}
	}
	return nil
}

// NewProxyBaseDialer returns a net.Dialer that enforces PROXY_DISALLOW_PRIVATE_IP
// against resolved IP addresses at connection time (preventing DNS rebinding to
// private/loopback/metadata endpoints when the restriction is enabled).
func NewProxyBaseDialer() *net.Dialer {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if common.GetEnvOrDefaultBool("PROXY_DISALLOW_PRIVATE_IP", false) {
		dialer.Control = func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				host = address
			}
			if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && isDisallowedPrivateIP(ip) {
				return errors.New("proxy resolved IP is private or loopback and disallowed by PROXY_DISALLOW_PRIVATE_IP")
			}
			return nil
		}
	}
	return dialer
}

func buildProxyTransport(proxyURL string) (*http.Transport, error) {
	parsedURL, err := url.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy url syntax (%s)", model.MaskProxyURL(proxyURL))
	}
	if err := ValidateProxyDialHost(parsedURL.Hostname()); err != nil {
		return nil, err
	}

	switch parsedURL.Scheme {
	case "http", "https":
		if parsedURL.Host == "" {
			return nil, fmt.Errorf("proxy host is required")
		}
		baseDialer := NewProxyBaseDialer()
		transport := &http.Transport{
			MaxIdleConns:        common.RelayMaxIdleConns,
			MaxIdleConnsPerHost: common.RelayMaxIdleConnsPerHost,
			IdleConnTimeout:     time.Duration(common.RelayIdleConnTimeout) * time.Second,
			ForceAttemptHTTP2:   true,
			Proxy:               http.ProxyURL(parsedURL),
			DialContext:         baseDialer.DialContext,
		}
		applyRelayHTTP2Config(transport)
		if common.TLSInsecureSkipVerify {
			transport.TLSClientConfig = common.InsecureTLSConfig
		}
		return transport, nil

	case "socks5", "socks5h":
		if parsedURL.Host == "" {
			return nil, fmt.Errorf("proxy host is required")
		}
		var auth *proxy.Auth
		if parsedURL.User != nil {
			auth = &proxy.Auth{
				User:     parsedURL.User.Username(),
				Password: "",
			}
			if password, ok := parsedURL.User.Password(); ok {
				auth.Password = password
			}
		}

		// proxy.SOCKS5 uses tcp, so DNS resolution goes through the SOCKS5 proxy.
		dialer, err := proxy.SOCKS5("tcp", parsedURL.Host, auth, NewProxyBaseDialer())
		if err != nil {
			return nil, err
		}

		transport := &http.Transport{
			MaxIdleConns:        common.RelayMaxIdleConns,
			MaxIdleConnsPerHost: common.RelayMaxIdleConnsPerHost,
			IdleConnTimeout:     time.Duration(common.RelayIdleConnTimeout) * time.Second,
			ForceAttemptHTTP2:   true,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if cd, ok := dialer.(proxy.ContextDialer); ok {
					return cd.DialContext(ctx, network, addr)
				}
				return dialer.Dial(network, addr)
			},
		}
		applyRelayHTTP2Config(transport)
		if common.TLSInsecureSkipVerify {
			transport.TLSClientConfig = common.InsecureTLSConfig
		}
		return transport, nil

	default:
		return nil, fmt.Errorf("unsupported proxy scheme: %s, must be http, https, socks5 or socks5h", parsedURL.Scheme)
	}
}

// NewProxyHttpClientWithTimeout creates an uncached proxy HTTP client with a
// custom timeout (used for health/quality probes so probe traffic does not
// pollute the shared relay client cache). Caller should call
// CloseIdleConnections on the transport when finished.
func NewProxyHttpClientWithTimeout(proxyURL string, timeout time.Duration) (*http.Client, *http.Transport, error) {
	transport, err := buildProxyTransport(proxyURL)
	if err != nil {
		return nil, nil, err
	}
	transport.MaxIdleConns = 4
	transport.MaxIdleConnsPerHost = 4
	transport.DisableKeepAlives = true
	client := &http.Client{
		Transport:     transport,
		Timeout:       timeout,
		CheckRedirect: checkRedirect,
	}
	return client, transport, nil
}

// NewProxyHttpClient 创建支持代理的 HTTP 客户端
func NewProxyHttpClient(proxyURL string) (*http.Client, error) {
	if proxyURL == "" {
		if client := GetHttpClient(); client != nil {
			return client, nil
		}
		return http.DefaultClient, nil
	}

	proxyClientLock.Lock()
	if client, ok := proxyClients[proxyURL]; ok {
		proxyClientLock.Unlock()
		return client, nil
	}
	proxyClientLock.Unlock()

	transport, err := buildProxyTransport(proxyURL)
	if err != nil {
		return nil, err
	}

	client := &http.Client{
		Transport:     transport,
		CheckRedirect: checkRedirect,
	}
	if common.RelayTimeout > 0 {
		client.Timeout = time.Duration(common.RelayTimeout) * time.Second
	}

	proxyClientLock.Lock()
	if existing, ok := proxyClients[proxyURL]; ok {
		proxyClientLock.Unlock()
		transport.CloseIdleConnections()
		return existing, nil
	}
	proxyClients[proxyURL] = client
	proxyClientLock.Unlock()
	return client, nil
}
