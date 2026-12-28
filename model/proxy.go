package model

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	ProxyStatusEnabled  = 1
	ProxyStatusDisabled = 2

	ProxyHealthUnknown   = "unknown"
	ProxyHealthHealthy   = "healthy"
	ProxyHealthDegraded  = "degraded"
	ProxyHealthUnhealthy = "unhealthy"

	ProxyFallbackModeNone   = "none"
	ProxyFallbackModeProxy  = "proxy"
	ProxyFallbackModeDirect = "direct"

	ProxyPoolStrategyRoundRobin   = "round_robin"
	ProxyPoolStrategyWeighted     = "weighted"
	ProxyPoolStrategyRandom       = "random"
	ProxyPoolStrategyFailover     = "failover"
	ProxyPoolStrategyLeastLatency = "least_latency"

	DefaultProxyPoolFailoverStatusCodes = "403,429"
	DefaultProxyPoolMaxRetries          = 2
	DefaultProxyPoolFailureThreshold    = 3
	DefaultProxyPoolCooldownSeconds     = 60
)

var (
	ErrProxyNotFound     = errors.New("proxy not found")
	ErrProxyPoolNotFound = errors.New("proxy pool not found")
	ErrProxyInUse        = errors.New("proxy is referenced by channels or proxy pools")
	ErrProxyPoolInUse    = errors.New("proxy pool is referenced by channels")
)

type Proxy struct {
	Id             int    `json:"id"`
	Name           string `json:"name" gorm:"type:varchar(128);not null"`
	Protocol       string `json:"protocol" gorm:"type:varchar(16);not null"`
	Host           string `json:"host" gorm:"type:varchar(255);not null;index"`
	Port           int    `json:"port" gorm:"not null"`
	Username       string `json:"username" gorm:"type:varchar(128)"`
	Password       string `json:"-" gorm:"type:varchar(255)"`
	Status         int    `json:"status" gorm:"default:1;index"`
	Weight         int    `json:"weight" gorm:"default:1"`
	Tags           string `json:"tags" gorm:"type:varchar(255)"`
	Remark         string `json:"remark" gorm:"type:varchar(255)"`
	ExpiresAt      int64  `json:"expires_at" gorm:"bigint;default:0;index"`
	FallbackMode   string `json:"fallback_mode" gorm:"type:varchar(16);default:'none'"`
	BackupProxyId  int    `json:"backup_proxy_id" gorm:"default:0;index"`
	ExitIP         string `json:"exit_ip" gorm:"type:varchar(64)"`
	Country        string `json:"country" gorm:"type:varchar(64)"`
	CountryCode    string `json:"country_code" gorm:"type:varchar(16)"`
	Region         string `json:"region" gorm:"type:varchar(64)"`
	City           string `json:"city" gorm:"type:varchar(64)"`
	LatencyMs      int    `json:"latency_ms" gorm:"default:0"`
	HealthStatus   string `json:"health_status" gorm:"type:varchar(16);default:'unknown'"`
	QualityScore   int    `json:"quality_score" gorm:"default:0"`
	QualityGrade   string `json:"quality_grade" gorm:"type:varchar(8)"`
	QualitySummary string `json:"quality_summary" gorm:"type:varchar(255)"`
	QualityDetails string `json:"quality_details" gorm:"type:text"`
	LastCheckedAt  int64  `json:"last_checked_at" gorm:"bigint;default:0"`
	LastError      string `json:"last_error" gorm:"type:text"`
	ConfigVersion  int64  `json:"-" gorm:"bigint;default:0"`
	CreatedTime    int64  `json:"created_time" gorm:"bigint"`
	UpdatedTime    int64  `json:"updated_time" gorm:"bigint"`
}

func (Proxy) TableName() string {
	return "proxies"
}

func (p *Proxy) Normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.Protocol = strings.ToLower(strings.TrimSpace(p.Protocol))
	p.Host = strings.Trim(strings.TrimSpace(p.Host), "[]")
	p.Username = strings.TrimSpace(p.Username)
	// Preserve raw password bytes (do not trim intentional leading/trailing spaces).
	p.Tags = normalizeProxyTags(p.Tags)
	p.Remark = strings.TrimSpace(p.Remark)
	if p.Status != ProxyStatusEnabled && p.Status != ProxyStatusDisabled {
		p.Status = ProxyStatusEnabled
	}
	if p.Weight <= 0 {
		p.Weight = 1
	}
	p.FallbackMode = strings.ToLower(strings.TrimSpace(p.FallbackMode))
	if p.FallbackMode == "" {
		p.FallbackMode = ProxyFallbackModeNone
	}
	if p.FallbackMode != ProxyFallbackModeProxy {
		p.BackupProxyId = 0
	}
	if p.HealthStatus == "" {
		p.HealthStatus = ProxyHealthUnknown
	}
	if p.ExpiresAt < 0 {
		p.ExpiresAt = 0
	}
}

func (p *Proxy) Validate() error {
	if p.Name == "" {
		return errors.New("proxy name is required")
	}
	if len(p.Name) > 128 {
		return errors.New("proxy name must be at most 128 characters")
	}
	switch p.Protocol {
	case "http", "https", "socks5", "socks5h":
	default:
		return fmt.Errorf("unsupported proxy protocol: %s", p.Protocol)
	}
	if p.Host == "" {
		return errors.New("proxy host is required")
	}
	if len(p.Host) > 255 {
		return errors.New("proxy host must be at most 255 characters")
	}
	if strings.ContainsAny(p.Host, "\r\n\t /\\") {
		return errors.New("proxy host contains invalid characters")
	}
	if len(p.Username) > 128 {
		return errors.New("proxy username must be at most 128 characters")
	}
	if len(p.Password) > 255 {
		return errors.New("proxy password must be at most 255 characters")
	}
	if len(p.Tags) > 255 {
		return errors.New("proxy tags must be at most 255 characters")
	}
	if len(p.Remark) > 255 {
		return errors.New("proxy remark must be at most 255 characters")
	}
	if p.Port < 1 || p.Port > 65535 {
		return errors.New("proxy port must be between 1 and 65535")
	}
	if p.Weight < 1 || p.Weight > 1000 {
		return errors.New("proxy weight must be between 1 and 1000")
	}
	switch p.FallbackMode {
	case ProxyFallbackModeNone, ProxyFallbackModeDirect:
	case ProxyFallbackModeProxy:
		if p.BackupProxyId <= 0 {
			return errors.New("backup_proxy_id is required when fallback_mode is proxy")
		}
		if p.Id > 0 && p.BackupProxyId == p.Id {
			return errors.New("backup proxy cannot be itself")
		}
	default:
		return fmt.Errorf("invalid fallback_mode: %s", p.FallbackMode)
	}
	return nil
}

func (p *Proxy) IsEnabled() bool {
	return p != nil && p.Status == ProxyStatusEnabled
}

func (p *Proxy) IsExpired(now int64) bool {
	return p != nil && p.ExpiresAt > 0 && p.ExpiresAt <= now
}

func (p *Proxy) IsUsable(now int64) bool {
	return p.IsEnabled() && !p.IsExpired(now)
}

func (p *Proxy) URL() string {
	if p == nil {
		return ""
	}
	u := &url.URL{
		Scheme: p.Protocol,
		Host:   net.JoinHostPort(p.Host, strconv.Itoa(p.Port)),
	}
	if p.Username != "" || p.Password != "" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u.String()
}

func (p *Proxy) MaskedURL() string {
	if p == nil {
		return ""
	}
	hostPort := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	if p.Username != "" {
		if p.Password != "" {
			return fmt.Sprintf("%s://%s:***@%s", p.Protocol, p.Username, hostPort)
		}
		return fmt.Sprintf("%s://%s@%s", p.Protocol, p.Username, hostPort)
	}
	return fmt.Sprintf("%s://%s", p.Protocol, hostPort)
}

func MaskProxyURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "***"
	}
	if parsed.User != nil {
		username := parsed.User.Username()
		_, hasPass := parsed.User.Password()
		rest := parsed.Host + parsed.RequestURI()
		if parsed.RequestURI() == "/" && parsed.RawPath == "" && parsed.Path == "" && parsed.RawQuery == "" {
			rest = parsed.Host
		}
		if hasPass {
			return fmt.Sprintf("%s://%s:***@%s", parsed.Scheme, username, rest)
		}
		if username != "" {
			return fmt.Sprintf("%s://%s@%s", parsed.Scheme, username, rest)
		}
	}
	return parsed.String()
}

func ParseProxyURLString(raw string) (*Proxy, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("empty proxy url")
	}
	if strings.ContainsAny(trimmed, "\r\n\t ") {
		return nil, errors.New("proxy url must not contain whitespace")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "http://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		// Never return raw url.Error because it may echo embedded credentials.
		return nil, errors.New("invalid proxy url syntax")
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("unsupported proxy scheme: %s", parsed.Scheme)
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, errors.New("proxy host is required")
	}
	portStr := parsed.Port()
	var port int
	if portStr == "" {
		switch scheme {
		case "http":
			port = 80
		case "https":
			port = 443
		default:
			return nil, errors.New("proxy port is required")
		}
	} else {
		var convErr error
		port, convErr = strconv.Atoi(portStr)
		if convErr != nil || port < 1 || port > 65535 {
			return nil, errors.New("invalid proxy port")
		}
	}
	username := ""
	password := ""
	if parsed.User != nil {
		username = parsed.User.Username()
		password, _ = parsed.User.Password()
	}
	name := net.JoinHostPort(host, strconv.Itoa(port))
	p := &Proxy{
		Name:     name,
		Protocol: scheme,
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		Status:   ProxyStatusEnabled,
		Weight:   1,
	}
	p.Normalize()
	return p, nil
}

func normalizeProxyTags(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		tag := strings.TrimSpace(part)
		if tag == "" {
			continue
		}
		lower := strings.ToLower(tag)
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, tag)
	}
	return strings.Join(out, ",")
}

// ResolveProxyFallbackTarget follows a proxy's fallback chain when it is disabled
// or expired. Returns (targetProxyID, resolved):
//   - resolved=false: no usable fallback (mode=none, cycle, or dead end)
//   - resolved=true, targetProxyID=0: fall back to direct connection
//   - resolved=true, targetProxyID>0: fall back to the resolved usable proxy
func ResolveProxyFallbackTarget(start *Proxy, byID map[int]*Proxy, now int64) (int, bool) {
	if start == nil {
		return 0, false
	}
	switch start.FallbackMode {
	case ProxyFallbackModeDirect:
		return 0, true
	case ProxyFallbackModeProxy:
		visited := map[int]struct{}{start.Id: {}}
		curID := start.BackupProxyId
		for curID > 0 {
			if _, seen := visited[curID]; seen {
				return 0, false
			}
			next, ok := byID[curID]
			if !ok || next == nil {
				return 0, false
			}
			if next.IsUsable(now) {
				return next.Id, true
			}
			visited[curID] = struct{}{}
			switch next.FallbackMode {
			case ProxyFallbackModeDirect:
				return 0, true
			case ProxyFallbackModeProxy:
				curID = next.BackupProxyId
			default:
				return 0, false
			}
		}
		return 0, false
	default:
		return 0, false
	}
}

type ProxyPool struct {
	Id                  int             `json:"id"`
	Name                string          `json:"name" gorm:"type:varchar(128);not null;uniqueIndex"`
	Strategy            string          `json:"strategy" gorm:"type:varchar(32);not null"`
	Status              int             `json:"status" gorm:"default:1;index"`
	FailoverEnabled     bool            `json:"failover_enabled"`
	RetryOnNetworkError bool            `json:"retry_on_network_error"`
	FailoverStatusCodes string          `json:"failover_status_codes" gorm:"type:text"`
	MaxRetries          int             `json:"max_retries"`
	FailureThreshold    int             `json:"failure_threshold"`
	CooldownSeconds     int             `json:"cooldown_seconds"`
	Remark              string          `json:"remark" gorm:"type:varchar(255)"`
	CreatedTime         int64           `json:"created_time" gorm:"bigint"`
	UpdatedTime         int64           `json:"updated_time" gorm:"bigint"`
	Items               []ProxyPoolItem `json:"items" gorm:"-"`
}

func (ProxyPool) TableName() string {
	return "proxy_pools"
}

type ProxyPoolItem struct {
	Id       int  `json:"id"`
	PoolId   int  `json:"pool_id" gorm:"not null;uniqueIndex:idx_proxy_pool_item_pool_proxy"`
	ProxyId  int  `json:"proxy_id" gorm:"not null;uniqueIndex:idx_proxy_pool_item_pool_proxy;index"`
	Weight   int  `json:"weight" gorm:"default:1"`
	Priority int  `json:"priority" gorm:"default:0"`
	Enabled  bool `json:"enabled"`
}

func (ProxyPoolItem) TableName() string {
	return "proxy_pool_items"
}

func (p *ProxyPool) Normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.Strategy = strings.ToLower(strings.TrimSpace(p.Strategy))
	if p.Strategy == "" {
		p.Strategy = ProxyPoolStrategyRoundRobin
	}
	if p.Status != ProxyStatusEnabled && p.Status != ProxyStatusDisabled {
		p.Status = ProxyStatusEnabled
	}
	p.Remark = strings.TrimSpace(p.Remark)
	p.FailoverStatusCodes = NormalizeHTTPStatusCodeList(p.FailoverStatusCodes)
	if p.MaxRetries < 0 {
		p.MaxRetries = 0
	}
	if p.MaxRetries > 5 {
		p.MaxRetries = 5
	}
	if p.FailureThreshold <= 0 {
		p.FailureThreshold = DefaultProxyPoolFailureThreshold
	}
	if p.CooldownSeconds <= 0 {
		p.CooldownSeconds = DefaultProxyPoolCooldownSeconds
	}
	for i := range p.Items {
		if p.Items[i].Weight <= 0 {
			p.Items[i].Weight = 1
		}
	}
}

func (p *ProxyPool) Validate() error {
	if p.Name == "" {
		return errors.New("proxy pool name is required")
	}
	if len(p.Name) > 128 {
		return errors.New("proxy pool name must be at most 128 characters")
	}
	if len(p.Remark) > 255 {
		return errors.New("proxy pool remark must be at most 255 characters")
	}
	switch p.Strategy {
	case ProxyPoolStrategyRoundRobin,
		ProxyPoolStrategyWeighted,
		ProxyPoolStrategyRandom,
		ProxyPoolStrategyFailover,
		ProxyPoolStrategyLeastLatency:
	default:
		return fmt.Errorf("invalid proxy pool strategy: %s", p.Strategy)
	}
	if _, err := ParseHTTPStatusCodeSet(p.FailoverStatusCodes); err != nil {
		return err
	}
	if len(p.FailoverStatusCodes) > 128 {
		return errors.New("failover_status_codes must be at most 128 characters")
	}
	if p.MaxRetries < 0 || p.MaxRetries > 5 {
		return errors.New("max_retries must be between 0 and 5")
	}
	if p.FailureThreshold < 1 || p.FailureThreshold > 20 {
		return errors.New("failure_threshold must be between 1 and 20")
	}
	if p.CooldownSeconds < 5 || p.CooldownSeconds > 86400 {
		return errors.New("cooldown_seconds must be between 5 and 86400")
	}
	seen := make(map[int]struct{}, len(p.Items))
	for _, item := range p.Items {
		if item.ProxyId <= 0 {
			return errors.New("pool item proxy_id must be positive")
		}
		if _, dup := seen[item.ProxyId]; dup {
			return fmt.Errorf("duplicate proxy_id in pool: %d", item.ProxyId)
		}
		seen[item.ProxyId] = struct{}{}
		if item.Weight < 1 || item.Weight > 1000 {
			return errors.New("pool item weight must be between 1 and 1000")
		}
	}
	return nil
}

func (p *ProxyPool) IsEnabled() bool {
	return p != nil && p.Status == ProxyStatusEnabled
}

func NormalizeHTTPStatusCodeList(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, ",")
	seen := make(map[int]struct{}, len(parts))
	codes := make([]int, 0, len(parts))
	for _, part := range parts {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		code, err := strconv.Atoi(s)
		if err != nil {
			// Preserve raw value so Validate() returns a clear error.
			return trimmed
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
	}
	sort.Ints(codes)
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		out = append(out, strconv.Itoa(code))
	}
	return strings.Join(out, ",")
}

func ParseHTTPStatusCodeSet(raw string) (map[int]struct{}, error) {
	result := make(map[int]struct{})
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return result, nil
	}
	for _, part := range strings.Split(trimmed, ",") {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		code, err := strconv.Atoi(s)
		if err != nil || code < 400 || code > 599 {
			return nil, fmt.Errorf("invalid HTTP error status code in failover_status_codes: %q (must be 400-599)", s)
		}
		result[code] = struct{}{}
	}
	return result, nil
}

type ProxyBoundChannelSummary struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Type   int    `json:"type"`
	Status int    `json:"status"`
}

func ListAllProxies() ([]*Proxy, error) {
	var proxies []*Proxy
	err := DB.Order("id desc").Find(&proxies).Error
	return proxies, err
}

func GetProxyById(id int) (*Proxy, error) {
	var p Proxy
	err := DB.First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProxyNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// proxySensitiveDB returns a DB session with silent SQL logging so queries
// binding proxy passwords never expand plaintext credentials into Debug,
// slow-SQL, or error logs.
func proxySensitiveDB(db *gorm.DB) *gorm.DB {
	if db == nil {
		return nil
	}
	return db.Session(&gorm.Session{Logger: gormlogger.Discard})
}

func ExistsProxyByEndpoint(protocol, host string, port int, username, password string, excludeID int) (bool, error) {
	query := proxySensitiveDB(DB).Model(&Proxy{}).
		Where("protocol = ? AND host = ? AND port = ? AND username = ? AND password = ?",
			strings.ToLower(strings.TrimSpace(protocol)),
			strings.Trim(strings.TrimSpace(host), "[]"),
			port,
			strings.TrimSpace(username),
			password,
		)
	if excludeID > 0 {
		query = query.Where("id <> ?", excludeID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func CreateProxy(p *Proxy) error {
	now := common.GetTimestamp()
	p.Normalize()
	if err := p.Validate(); err != nil {
		return err
	}
	p.ConfigVersion = 1
	p.CreatedTime = now
	p.UpdatedTime = now
	return proxySensitiveDB(DB).Transaction(func(tx *gorm.DB) error {
		if p.FallbackMode == ProxyFallbackModeProxy {
			if err := validateProxyBackupChainTx(tx, 0, p.BackupProxyId); err != nil {
				return err
			}
		}
		return tx.Create(p).Error
	})
}

func UpdateProxy(p *Proxy) error {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return err
	}
	p.UpdatedTime = common.GetTimestamp()
	return proxySensitiveDB(DB).Transaction(func(tx *gorm.DB) error {
		if p.FallbackMode == ProxyFallbackModeProxy {
			if err := validateProxyBackupChainTx(tx, p.Id, p.BackupProxyId); err != nil {
				return err
			}
		}
		res := tx.Model(&Proxy{}).Where("id = ?", p.Id).Updates(map[string]any{
			"name":            p.Name,
			"protocol":        p.Protocol,
			"host":            p.Host,
			"port":            p.Port,
			"username":        p.Username,
			"password":        p.Password,
			"status":          p.Status,
			"weight":          p.Weight,
			"tags":            p.Tags,
			"remark":          p.Remark,
			"expires_at":      p.ExpiresAt,
			"fallback_mode":   p.FallbackMode,
			"backup_proxy_id": p.BackupProxyId,
			"exit_ip":         p.ExitIP,
			"country":         p.Country,
			"country_code":    p.CountryCode,
			"region":          p.Region,
			"city":            p.City,
			"latency_ms":      p.LatencyMs,
			"health_status":   p.HealthStatus,
			"quality_score":   p.QualityScore,
			"quality_grade":   p.QualityGrade,
			"quality_summary": p.QualitySummary,
			"quality_details": p.QualityDetails,
			"last_checked_at": p.LastCheckedAt,
			"last_error":      p.LastError,
			"config_version":  p.ConfigVersion,
			"updated_time":    p.UpdatedTime,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrProxyNotFound
		}
		return nil
	})
}

func UpdateProxyStatus(id int, status int) error {
	if status != ProxyStatusEnabled && status != ProxyStatusDisabled {
		return fmt.Errorf("invalid proxy status: %d", status)
	}
	res := DB.Model(&Proxy{}).Where("id = ?", id).Updates(map[string]any{
		"status":       status,
		"updated_time": common.GetTimestamp(),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrProxyNotFound
	}
	return nil
}

// ValidateProxyBackupChain verifies that setting proxyID's backup to
// backupProxyID references an existing proxy and does not form a cycle.
func ValidateProxyBackupChain(proxyID int, backupProxyID int) error {
	return validateProxyBackupChainTx(DB, proxyID, backupProxyID)
}

func validateProxyBackupChainTx(db *gorm.DB, proxyID int, backupProxyID int) error {
	if backupProxyID <= 0 {
		return errors.New("backup_proxy_id is required when fallback_mode is proxy")
	}
	if proxyID > 0 && backupProxyID == proxyID {
		return errors.New("backup proxy cannot be itself")
	}
	var proxies []*Proxy
	if err := db.Order("id desc").Find(&proxies).Error; err != nil {
		return err
	}
	byID := make(map[int]*Proxy, len(proxies))
	for _, item := range proxies {
		byID[item.Id] = item
	}
	if _, ok := byID[backupProxyID]; !ok {
		return errors.New("backup proxy not found")
	}
	visited := make(map[int]struct{})
	if proxyID > 0 {
		visited[proxyID] = struct{}{}
	}
	cur := backupProxyID
	for cur > 0 {
		if _, seen := visited[cur]; seen {
			return errors.New("backup proxy fallback chain contains a cycle")
		}
		visited[cur] = struct{}{}
		next, ok := byID[cur]
		if !ok || next == nil || next.FallbackMode != ProxyFallbackModeProxy {
			break
		}
		cur = next.BackupProxyId
	}
	return nil
}

func UpdateProxyProbeSnapshot(id int, expectedConfigVersion int64, updates map[string]any) error {
	if updates == nil {
		return nil
	}
	updates["updated_time"] = common.GetTimestamp()
	return DB.Model(&Proxy{}).
		Where("id = ? AND config_version = ?", id, expectedConfigVersion).
		Updates(updates).Error
}

func HasEnabledProxies() bool {
	if DB == nil {
		return false
	}
	var count int64
	if err := DB.Model(&Proxy{}).Where("status = ?", ProxyStatusEnabled).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func CountProxyPoolReferences(proxyID int) (int64, error) {
	var count int64
	err := DB.Model(&ProxyPoolItem{}).Where("proxy_id = ?", proxyID).Count(&count).Error
	return count, err
}

func CountBackupProxyReferences(proxyID int) (int64, error) {
	var count int64
	err := DB.Model(&Proxy{}).Where("backup_proxy_id = ? AND fallback_mode = ?", proxyID, ProxyFallbackModeProxy).Count(&count).Error
	return count, err
}

func DeleteProxyById(id int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var poolRefs int64
		if err := tx.Model(&ProxyPoolItem{}).Where("proxy_id = ?", id).Count(&poolRefs).Error; err != nil {
			return err
		}
		if poolRefs > 0 {
			return ErrProxyInUse
		}
		var backupRefs int64
		if err := tx.Model(&Proxy{}).Where("backup_proxy_id = ? AND fallback_mode = ?", id, ProxyFallbackModeProxy).Count(&backupRefs).Error; err != nil {
			return err
		}
		if backupRefs > 0 {
			return ErrProxyInUse
		}
		proxyBindings, _, err := scanChannelProxyBindingsDB(tx)
		if err != nil {
			return err
		}
		if len(proxyBindings[id]) > 0 {
			return ErrProxyInUse
		}
		res := tx.Delete(&Proxy{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrProxyNotFound
		}
		return nil
	})
}

func ListAllProxyPoolsWithItems() ([]*ProxyPool, error) {
	var pools []*ProxyPool
	if err := DB.Order("id desc").Find(&pools).Error; err != nil {
		return nil, err
	}
	if len(pools) == 0 {
		return pools, nil
	}
	var items []ProxyPoolItem
	if err := DB.Order("priority desc, id asc").Find(&items).Error; err != nil {
		return nil, err
	}
	itemsByPool := make(map[int][]ProxyPoolItem, len(pools))
	for _, item := range items {
		itemsByPool[item.PoolId] = append(itemsByPool[item.PoolId], item)
	}
	for _, pool := range pools {
		pool.Items = itemsByPool[pool.Id]
		if pool.Items == nil {
			pool.Items = []ProxyPoolItem{}
		}
	}
	return pools, nil
}

func GetProxyPoolWithItems(id int) (*ProxyPool, error) {
	var pool ProxyPool
	err := DB.First(&pool, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProxyPoolNotFound
	}
	if err != nil {
		return nil, err
	}
	var items []ProxyPoolItem
	if err := DB.Where("pool_id = ?", id).Order("priority desc, id asc").Find(&items).Error; err != nil {
		return nil, err
	}
	if items == nil {
		items = []ProxyPoolItem{}
	}
	pool.Items = items
	return &pool, nil
}

func SaveProxyPoolWithItems(pool *ProxyPool, isCreate bool) error {
	pool.Normalize()
	if err := pool.Validate(); err != nil {
		return err
	}

	now := common.GetTimestamp()
	return DB.Transaction(func(tx *gorm.DB) error {
		if len(pool.Items) > 0 {
			ids := make([]int, 0, len(pool.Items))
			for _, item := range pool.Items {
				ids = append(ids, item.ProxyId)
			}
			var count int64
			if err := tx.Model(&Proxy{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
				return err
			}
			if int(count) != len(ids) {
				return errors.New("one or more selected proxies do not exist")
			}
		}

		if isCreate {
			pool.CreatedTime = now
			pool.UpdatedTime = now
			if err := tx.Create(pool).Error; err != nil {
				return err
			}
		} else {
			var existing ProxyPool
			if err := tx.First(&existing, pool.Id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrProxyPoolNotFound
				}
				return err
			}
			pool.CreatedTime = existing.CreatedTime
			pool.UpdatedTime = now
			if err := tx.Save(pool).Error; err != nil {
				return err
			}
			if err := tx.Where("pool_id = ?", pool.Id).Delete(&ProxyPoolItem{}).Error; err != nil {
				return err
			}
		}

		for i := range pool.Items {
			pool.Items[i].Id = 0
			pool.Items[i].PoolId = pool.Id
		}
		if len(pool.Items) > 0 {
			if err := tx.Create(&pool.Items).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func UpdateProxyPoolStatus(id int, status int) error {
	if status != ProxyStatusEnabled && status != ProxyStatusDisabled {
		return fmt.Errorf("invalid proxy pool status: %d", status)
	}
	res := DB.Model(&ProxyPool{}).Where("id = ?", id).Updates(map[string]any{
		"status":       status,
		"updated_time": common.GetTimestamp(),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrProxyPoolNotFound
	}
	return nil
}

func DeleteProxyPoolById(id int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		_, poolBindings, err := scanChannelProxyBindingsDB(tx)
		if err != nil {
			return err
		}
		if len(poolBindings[id]) > 0 {
			return ErrProxyPoolInUse
		}
		if err := tx.Where("pool_id = ?", id).Delete(&ProxyPoolItem{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&ProxyPool{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrProxyPoolNotFound
		}
		return nil
	})
}

// ScanChannelProxyBindings inspects channels' setting JSON and returns
// channel summaries indexed by proxy_id and proxy_pool_id.
func ScanChannelProxyBindings() (map[int][]ProxyBoundChannelSummary, map[int][]ProxyBoundChannelSummary, error) {
	return scanChannelProxyBindingsDB(DB)
}

func scanChannelProxyBindingsDB(db *gorm.DB) (map[int][]ProxyBoundChannelSummary, map[int][]ProxyBoundChannelSummary, error) {
	byProxy := make(map[int][]ProxyBoundChannelSummary)
	byPool := make(map[int][]ProxyBoundChannelSummary)
	if db == nil {
		return byProxy, byPool, nil
	}

	var channels []Channel
	if err := db.Select("id, name, type, status, setting").Find(&channels).Error; err != nil {
		return nil, nil, err
	}
	for i := range channels {
		ch := &channels[i]
		if ch.Setting == nil || strings.TrimSpace(*ch.Setting) == "" {
			continue
		}
		var setting dto.ChannelSettings
		if err := common.Unmarshal([]byte(*ch.Setting), &setting); err != nil {
			continue
		}
		summary := ProxyBoundChannelSummary{
			Id:     ch.Id,
			Name:   ch.Name,
			Type:   ch.Type,
			Status: ch.Status,
		}
		switch setting.EffectiveProxyMode() {
		case dto.ChannelProxyModeProxy:
			if setting.ProxyID > 0 {
				byProxy[setting.ProxyID] = append(byProxy[setting.ProxyID], summary)
			}
		case dto.ChannelProxyModePool:
			if setting.ProxyPoolID > 0 {
				byPool[setting.ProxyPoolID] = append(byPool[setting.ProxyPoolID], summary)
			}
		}
	}
	return byProxy, byPool, nil
}
