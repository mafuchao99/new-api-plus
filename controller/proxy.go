package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type proxyView struct {
	model.Proxy
	HasPassword       bool                             `json:"has_password"`
	MaskedURL         string                           `json:"masked_url"`
	IsExpired         bool                             `json:"is_expired"`
	ChannelCount      int                              `json:"channel_count"`
	PoolCount         int                              `json:"pool_count"`
	Runtime           service.ProxyRuntimeStatus       `json:"runtime"`
	QualityDetailList []service.ProxyQualityItem       `json:"quality_detail_list"`
	BoundChannels     []model.ProxyBoundChannelSummary `json:"bound_channels,omitempty"`
}

type proxyPoolItemView struct {
	model.ProxyPoolItem
	ProxyName    string                     `json:"proxy_name"`
	Protocol     string                     `json:"protocol"`
	Host         string                     `json:"host"`
	Port         int                        `json:"port"`
	ProxyStatus  int                        `json:"proxy_status"`
	IsExpired    bool                       `json:"is_expired"`
	CountryCode  string                     `json:"country_code"`
	Country      string                     `json:"country"`
	ExitIP       string                     `json:"exit_ip"`
	LatencyMs    int                        `json:"latency_ms"`
	HealthStatus string                     `json:"health_status"`
	QualityGrade string                     `json:"quality_grade"`
	Runtime      service.ProxyRuntimeStatus `json:"runtime"`
}

type proxyPoolView struct {
	model.ProxyPool
	ItemViews     []proxyPoolItemView              `json:"items"`
	Summary       service.ProxyPoolRuntimeSummary  `json:"summary"`
	ChannelCount  int                              `json:"channel_count"`
	BoundChannels []model.ProxyBoundChannelSummary `json:"bound_channels,omitempty"`
}

type proxyUpsertRequest struct {
	Name          string  `json:"name"`
	Protocol      string  `json:"protocol"`
	Host          string  `json:"host"`
	Port          int     `json:"port"`
	Username      string  `json:"username"`
	Password      *string `json:"password"`
	ClearPassword bool    `json:"clear_password"`
	KeepPassword  bool    `json:"keep_password"`
	Status        *int    `json:"status"`
	Weight        int     `json:"weight"`
	Tags          string  `json:"tags"`
	Remark        string  `json:"remark"`
	ExpiresAt     int64   `json:"expires_at"`
	FallbackMode  string  `json:"fallback_mode"`
	BackupProxyId int     `json:"backup_proxy_id"`
}

type proxyBatchImportRequest struct {
	RawText string `json:"raw_text"`
	Tags    string `json:"tags"`
	Weight  int    `json:"weight"`
	Remark  string `json:"remark"`
}

type proxyBatchImportResult struct {
	Created int      `json:"created"`
	Skipped int      `json:"skipped"`
	Invalid int      `json:"invalid"`
	Errors  []string `json:"errors,omitempty"`
}

type proxyPoolItemRequest struct {
	ProxyId  int   `json:"proxy_id"`
	Weight   int   `json:"weight"`
	Priority int   `json:"priority"`
	Enabled  *bool `json:"enabled"`
}

type proxyPoolUpsertRequest struct {
	Name                string                 `json:"name"`
	Strategy            string                 `json:"strategy"`
	Status              *int                   `json:"status"`
	FailoverEnabled     *bool                  `json:"failover_enabled"`
	RetryOnNetworkError *bool                  `json:"retry_on_network_error"`
	FailoverStatusCodes string                 `json:"failover_status_codes"`
	MaxRetries          *int                   `json:"max_retries"`
	FailureThreshold    *int                   `json:"failure_threshold"`
	CooldownSeconds     *int                   `json:"cooldown_seconds"`
	Remark              string                 `json:"remark"`
	Items               []proxyPoolItemRequest `json:"items"`
}

type proxyOptionItem struct {
	Id           int                        `json:"id"`
	Name         string                     `json:"name"`
	Protocol     string                     `json:"protocol"`
	Host         string                     `json:"host"`
	Port         int                        `json:"port"`
	Status       int                        `json:"status"`
	IsExpired    bool                       `json:"is_expired"`
	CountryCode  string                     `json:"country_code"`
	Country      string                     `json:"country"`
	ExitIP       string                     `json:"exit_ip"`
	LatencyMs    int                        `json:"latency_ms"`
	HealthStatus string                     `json:"health_status"`
	QualityGrade string                     `json:"quality_grade"`
	Tags         string                     `json:"tags"`
	Runtime      service.ProxyRuntimeStatus `json:"runtime"`
}

type proxyPoolOptionItem struct {
	Id                  int                             `json:"id"`
	Name                string                          `json:"name"`
	Strategy            string                          `json:"strategy"`
	Status              int                             `json:"status"`
	FailoverEnabled     bool                            `json:"failover_enabled"`
	FailoverStatusCodes string                          `json:"failover_status_codes"`
	Summary             service.ProxyPoolRuntimeSummary `json:"summary"`
}

func buildProxyView(p *model.Proxy, nowUnix int64, channelCount int, poolCount int, runtimeStatus service.ProxyRuntimeStatus) proxyView {
	var details []service.ProxyQualityItem
	if strings.TrimSpace(p.QualityDetails) != "" {
		_ = common.UnmarshalJsonStr(p.QualityDetails, &details)
	}
	if details == nil {
		details = []service.ProxyQualityItem{}
	}
	return proxyView{
		Proxy:             *p,
		HasPassword:       p.Password != "",
		MaskedURL:         p.MaskedURL(),
		IsExpired:         p.IsExpired(nowUnix),
		ChannelCount:      channelCount,
		PoolCount:         poolCount,
		Runtime:           runtimeStatus,
		QualityDetailList: details,
	}
}

func buildProxyPoolView(pool *model.ProxyPool, proxiesByID map[int]*model.Proxy, nowUnix int64, channelCount int) proxyPoolView {
	itemViews := make([]proxyPoolItemView, 0, len(pool.Items))
	mgr := service.GetProxyManager()
	for _, item := range pool.Items {
		iv := proxyPoolItemView{
			ProxyPoolItem: item,
			Runtime:       mgr.GetPoolProxyRuntimeStatus(pool.Id, item.ProxyId),
		}
		if p, ok := proxiesByID[item.ProxyId]; ok && p != nil {
			iv.ProxyName = p.Name
			iv.Protocol = p.Protocol
			iv.Host = p.Host
			iv.Port = p.Port
			iv.ProxyStatus = p.Status
			iv.IsExpired = p.IsExpired(nowUnix)
			iv.CountryCode = p.CountryCode
			iv.Country = p.Country
			iv.ExitIP = p.ExitIP
			iv.LatencyMs = p.LatencyMs
			iv.HealthStatus = p.HealthStatus
			iv.QualityGrade = p.QualityGrade
		}
		itemViews = append(itemViews, iv)
	}
	return proxyPoolView{
		ProxyPool:    *pool,
		ItemViews:    itemViews,
		Summary:      mgr.GetPoolRuntimeSummary(pool, proxiesByID),
		ChannelCount: channelCount,
	}
}

func GetProxies(c *gin.Context) {
	proxies, err := model.ListAllProxies()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pools, err := model.ListAllProxyPoolsWithItems()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	byProxyChannels, _, err := model.ScanChannelProxyBindings()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	poolRefCount := make(map[int]int)
	for _, pool := range pools {
		for _, item := range pool.Items {
			poolRefCount[item.ProxyId]++
		}
	}

	keyword := strings.ToLower(strings.TrimSpace(c.Query("keyword")))
	protocol := strings.ToLower(strings.TrimSpace(c.Query("protocol")))
	statusStr := strings.TrimSpace(c.Query("status"))
	healthStatus := strings.ToLower(strings.TrimSpace(c.Query("health_status")))
	tagFilter := strings.ToLower(strings.TrimSpace(c.Query("tag")))

	nowUnix := common.GetTimestamp()
	runtimeByProxy := service.GetProxyManager().GetAllProxyRuntimeStatuses()
	views := make([]proxyView, 0, len(proxies))
	for _, p := range proxies {
		if protocol != "" && p.Protocol != protocol {
			continue
		}
		if statusStr != "" {
			if statusInt, convErr := strconv.Atoi(statusStr); convErr == nil && p.Status != statusInt {
				continue
			}
		}
		if healthStatus != "" && strings.ToLower(p.HealthStatus) != healthStatus {
			continue
		}
		if tagFilter != "" && !strings.Contains(strings.ToLower(p.Tags), tagFilter) {
			continue
		}
		if keyword != "" {
			haystack := strings.ToLower(fmt.Sprintf("%s %s %d %s %s %s %s %s",
				p.Name, p.Host, p.Port, p.ExitIP, p.Country, p.CountryCode, p.Tags, p.Remark))
			if !strings.Contains(haystack, keyword) {
				continue
			}
		}
		views = append(views, buildProxyView(p, nowUnix, len(byProxyChannels[p.Id]), poolRefCount[p.Id], runtimeByProxy[p.Id]))
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    views,
	})
}

func GetProxyOptions(c *gin.Context) {
	proxies, err := model.ListAllProxies()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pools, err := model.ListAllProxyPoolsWithItems()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	nowUnix := common.GetTimestamp()
	mgr := service.GetProxyManager()
	runtimeByProxy := mgr.GetAllProxyRuntimeStatuses()

	proxiesByID := make(map[int]*model.Proxy, len(proxies))
	proxyOptions := make([]proxyOptionItem, 0, len(proxies))
	for _, p := range proxies {
		proxiesByID[p.Id] = p
		proxyOptions = append(proxyOptions, proxyOptionItem{
			Id:           p.Id,
			Name:         p.Name,
			Protocol:     p.Protocol,
			Host:         p.Host,
			Port:         p.Port,
			Status:       p.Status,
			IsExpired:    p.IsExpired(nowUnix),
			CountryCode:  p.CountryCode,
			Country:      p.Country,
			ExitIP:       p.ExitIP,
			LatencyMs:    p.LatencyMs,
			HealthStatus: p.HealthStatus,
			QualityGrade: p.QualityGrade,
			Tags:         p.Tags,
			Runtime:      runtimeByProxy[p.Id],
		})
	}

	poolOptions := make([]proxyPoolOptionItem, 0, len(pools))
	for _, pool := range pools {
		poolOptions = append(poolOptions, proxyPoolOptionItem{
			Id:                  pool.Id,
			Name:                pool.Name,
			Strategy:            pool.Strategy,
			Status:              pool.Status,
			FailoverEnabled:     pool.FailoverEnabled,
			FailoverStatusCodes: pool.FailoverStatusCodes,
			Summary:             mgr.GetPoolRuntimeSummary(pool, proxiesByID),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"proxies": proxyOptions,
			"pools":   poolOptions,
		},
	})
}

func CreateProxy(c *gin.Context) {
	var req proxyUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	p := &model.Proxy{
		Name:          req.Name,
		Protocol:      req.Protocol,
		Host:          req.Host,
		Port:          req.Port,
		Username:      req.Username,
		Status:        model.ProxyStatusEnabled,
		Weight:        req.Weight,
		Tags:          req.Tags,
		Remark:        req.Remark,
		ExpiresAt:     req.ExpiresAt,
		FallbackMode:  req.FallbackMode,
		BackupProxyId: req.BackupProxyId,
	}
	if req.Password != nil {
		p.Password = *req.Password
	}
	if req.Status != nil {
		p.Status = *req.Status
	}
	p.Normalize()
	if err := p.Validate(); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ValidateProxyDialHost(p.Host); err != nil {
		common.ApiError(c, err)
		return
	}
	if p.FallbackMode == model.ProxyFallbackModeProxy {
		if err := model.ValidateProxyBackupChain(0, p.BackupProxyId); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	exists, err := model.ExistsProxyByEndpoint(p.Protocol, p.Host, p.Port, p.Username, p.Password, 0)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if exists {
		common.ApiError(c, errors.New("a proxy with the same protocol, host, port and credentials already exists"))
		return
	}
	if err := model.CreateProxy(p); err != nil {
		common.ApiError(c, err)
		return
	}
	_ = service.RefreshProxyCache()

	// Async initial connectivity probe so creation stays instant.
	proxyCopy := *p
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = service.ProbeProxyConnectivity(ctx, &proxyCopy)
	}()

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildProxyView(p, common.GetTimestamp(), 0, 0, service.ProxyRuntimeStatus{}),
	})
}

func BatchImportProxies(c *gin.Context) {
	var req proxyBatchImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	lines := strings.Split(req.RawText, "\n")
	const maxBatchImportLines = 500
	if len(lines) > maxBatchImportLines {
		common.ApiError(c, fmt.Errorf("too many lines in batch import (max %d)", maxBatchImportLines))
		return
	}
	res := proxyBatchImportResult{}
	createdNodes := make([]*model.Proxy, 0)

	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parsed, err := model.ParseProxyURLString(line)
		if err != nil {
			res.Invalid++
			if len(res.Errors) < 10 {
				res.Errors = append(res.Errors, fmt.Sprintf("line %d: %v", idx+1, err))
			}
			continue
		}
		if err := service.ValidateProxyDialHost(parsed.Host); err != nil {
			res.Invalid++
			if len(res.Errors) < 10 {
				res.Errors = append(res.Errors, fmt.Sprintf("line %d: %v", idx+1, err))
			}
			continue
		}
		if req.Weight > 0 {
			parsed.Weight = req.Weight
		}
		if strings.TrimSpace(req.Tags) != "" {
			parsed.Tags = req.Tags
		}
		if strings.TrimSpace(req.Remark) != "" {
			parsed.Remark = req.Remark
		}
		parsed.Normalize()
		if err := parsed.Validate(); err != nil {
			res.Invalid++
			if len(res.Errors) < 10 {
				res.Errors = append(res.Errors, fmt.Sprintf("line %d: %v", idx+1, err))
			}
			continue
		}
		exists, err := model.ExistsProxyByEndpoint(parsed.Protocol, parsed.Host, parsed.Port, parsed.Username, parsed.Password, 0)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if exists {
			res.Skipped++
			continue
		}
		if err := model.CreateProxy(parsed); err != nil {
			res.Invalid++
			if len(res.Errors) < 10 {
				res.Errors = append(res.Errors, fmt.Sprintf("line %d: %v", idx+1, err))
			}
			continue
		}
		res.Created++
		cp := *parsed
		createdNodes = append(createdNodes, &cp)
	}

	if res.Created > 0 {
		_ = service.RefreshProxyCache()
		ids := make([]int, 0, len(createdNodes))
		for _, node := range createdNodes {
			ids = append(ids, node.Id)
		}
		go func(targetIDs []int) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			_, _ = service.BatchProbeProxies(ctx, targetIDs)
		}(ids)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    res,
	})
}

func UpdateProxy(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	existing, err := model.GetProxyById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	oldURL := existing.URL()
	oldProtocol := existing.Protocol
	oldHost := existing.Host
	oldPort := existing.Port
	oldUsername := existing.Username
	oldPassword := existing.Password

	var req proxyUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	nextHost := strings.Trim(strings.TrimSpace(req.Host), "[]")
	nextProtocol := strings.ToLower(strings.TrimSpace(req.Protocol))
	nextUsername := strings.TrimSpace(req.Username)
	identityChanged := oldProtocol != nextProtocol || !strings.EqualFold(oldHost, nextHost) || oldPort != req.Port || oldUsername != nextUsername

	existing.Name = req.Name
	existing.Protocol = req.Protocol
	existing.Host = req.Host
	existing.Port = req.Port
	existing.Username = req.Username
	if req.ClearPassword {
		existing.Password = ""
	} else if req.Password != nil && *req.Password != "" {
		existing.Password = *req.Password
	} else if identityChanged && !req.KeepPassword {
		// Prevent sending an old proxy's password when protocol/host/port/username changes.
		existing.Password = ""
	}
	endpointOrAuthChanged := identityChanged || existing.Password != oldPassword
	if req.Status != nil {
		existing.Status = *req.Status
	}
	existing.Weight = req.Weight
	existing.Tags = req.Tags
	existing.Remark = req.Remark
	existing.ExpiresAt = req.ExpiresAt
	existing.FallbackMode = req.FallbackMode
	existing.BackupProxyId = req.BackupProxyId

	if endpointOrAuthChanged {
		existing.ConfigVersion++
		existing.ExitIP = ""
		existing.Country = ""
		existing.CountryCode = ""
		existing.Region = ""
		existing.City = ""
		existing.LatencyMs = 0
		existing.HealthStatus = model.ProxyHealthUnknown
		existing.QualityScore = 0
		existing.QualityGrade = ""
		existing.QualitySummary = ""
		existing.QualityDetails = ""
		existing.LastCheckedAt = 0
		existing.LastError = ""
	}

	existing.Normalize()
	if err := existing.Validate(); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.ValidateProxyDialHost(existing.Host); err != nil {
		common.ApiError(c, err)
		return
	}
	if existing.FallbackMode == model.ProxyFallbackModeProxy {
		if err := model.ValidateProxyBackupChain(existing.Id, existing.BackupProxyId); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	exists, err := model.ExistsProxyByEndpoint(existing.Protocol, existing.Host, existing.Port, existing.Username, existing.Password, existing.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if exists {
		common.ApiError(c, errors.New("another proxy with the same endpoint and credentials already exists"))
		return
	}

	if err := model.UpdateProxy(existing); err != nil {
		common.ApiError(c, err)
		return
	}
	if oldURL != existing.URL() {
		service.EvictProxyHttpClient(oldURL)
	}
	if endpointOrAuthChanged {
		service.ResetProxyCooldown(existing.Id)
		proxyCopy := *existing
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = service.ProbeProxyConnectivity(ctx, &proxyCopy)
		}()
	}
	_ = service.RefreshProxyCache()

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildProxyView(existing, common.GetTimestamp(), 0, 0, service.GetProxyManager().GetProxyRuntimeStatus(existing.Id)),
	})
}

func UpdateProxyStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateProxyStatus(id, req.Status); err != nil {
		common.ApiError(c, err)
		return
	}
	_ = service.RefreshProxyCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func DeleteProxy(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	existing, err := model.GetProxyById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteProxyById(id); err != nil {
		common.ApiError(c, err)
		return
	}
	service.EvictProxyHttpClient(existing.URL())
	service.ResetProxyCooldown(id)
	_ = service.RefreshProxyCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func TestProxy(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	p, err := model.GetProxyById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	res, err := service.ProbeProxyConnectivity(c.Request.Context(), p)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    res,
	})
}

func CheckProxyQuality(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	p, err := model.GetProxyById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	res, err := service.CheckProxyQuality(c.Request.Context(), p)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    res,
	})
}

func BatchTestProxies(c *gin.Context) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		common.ApiError(c, fmt.Errorf("invalid batch test request: %w", err))
		return
	}
	res, err := service.BatchProbeProxies(c.Request.Context(), req.IDs)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    res,
	})
}

func ResetProxyCooldown(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	service.ResetProxyCooldown(id)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func GetProxyBoundChannels(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy id"))
		return
	}
	byProxy, _, err := model.ScanChannelProxyBindings()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	list := byProxy[id]
	if list == nil {
		list = []model.ProxyBoundChannelSummary{}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    list,
	})
}

func GetProxyPools(c *gin.Context) {
	pools, err := model.ListAllProxyPoolsWithItems()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	proxies, err := model.ListAllProxies()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	_, byPoolChannels, err := model.ScanChannelProxyBindings()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	proxiesByID := make(map[int]*model.Proxy, len(proxies))
	for _, p := range proxies {
		proxiesByID[p.Id] = p
	}

	nowUnix := common.GetTimestamp()
	views := make([]proxyPoolView, 0, len(pools))
	for _, pool := range pools {
		views = append(views, buildProxyPoolView(pool, proxiesByID, nowUnix, len(byPoolChannels[pool.Id])))
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    views,
	})
}

func buildPoolFromRequest(req proxyPoolUpsertRequest, existing *model.ProxyPool) *model.ProxyPool {
	pool := &model.ProxyPool{
		Name:                req.Name,
		Strategy:            req.Strategy,
		Status:              model.ProxyStatusEnabled,
		FailoverEnabled:     true,
		RetryOnNetworkError: true,
		FailoverStatusCodes: req.FailoverStatusCodes,
		MaxRetries:          model.DefaultProxyPoolMaxRetries,
		FailureThreshold:    model.DefaultProxyPoolFailureThreshold,
		CooldownSeconds:     model.DefaultProxyPoolCooldownSeconds,
		Remark:              req.Remark,
	}
	if existing != nil {
		pool.Id = existing.Id
		pool.Status = existing.Status
		pool.FailoverEnabled = existing.FailoverEnabled
		pool.RetryOnNetworkError = existing.RetryOnNetworkError
		pool.MaxRetries = existing.MaxRetries
		pool.FailureThreshold = existing.FailureThreshold
		pool.CooldownSeconds = existing.CooldownSeconds
	}
	if req.Status != nil {
		pool.Status = *req.Status
	}
	if req.FailoverEnabled != nil {
		pool.FailoverEnabled = *req.FailoverEnabled
	}
	if req.RetryOnNetworkError != nil {
		pool.RetryOnNetworkError = *req.RetryOnNetworkError
	}
	if req.MaxRetries != nil {
		pool.MaxRetries = *req.MaxRetries
	}
	if req.FailureThreshold != nil {
		pool.FailureThreshold = *req.FailureThreshold
	}
	if req.CooldownSeconds != nil {
		pool.CooldownSeconds = *req.CooldownSeconds
	}

	items := make([]model.ProxyPoolItem, 0, len(req.Items))
	for _, it := range req.Items {
		enabled := true
		if it.Enabled != nil {
			enabled = *it.Enabled
		}
		weight := it.Weight
		if weight <= 0 {
			weight = 1
		}
		items = append(items, model.ProxyPoolItem{
			ProxyId:  it.ProxyId,
			Weight:   weight,
			Priority: it.Priority,
			Enabled:  enabled,
		})
	}
	pool.Items = items
	return pool
}

func CreateProxyPool(c *gin.Context) {
	var req proxyPoolUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	pool := buildPoolFromRequest(req, nil)
	if err := model.SaveProxyPoolWithItems(pool, true); err != nil {
		common.ApiError(c, err)
		return
	}
	_ = service.RefreshProxyCache()

	proxies, _ := model.ListAllProxies()
	proxiesByID := make(map[int]*model.Proxy, len(proxies))
	for _, p := range proxies {
		proxiesByID[p.Id] = p
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildProxyPoolView(pool, proxiesByID, common.GetTimestamp(), 0),
	})
}

func UpdateProxyPool(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy pool id"))
		return
	}
	existing, err := model.GetProxyPoolWithItems(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var req proxyPoolUpsertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	pool := buildPoolFromRequest(req, existing)
	if err := model.SaveProxyPoolWithItems(pool, false); err != nil {
		common.ApiError(c, err)
		return
	}
	_ = service.RefreshProxyCache()

	proxies, _ := model.ListAllProxies()
	proxiesByID := make(map[int]*model.Proxy, len(proxies))
	for _, p := range proxies {
		proxiesByID[p.Id] = p
	}
	_, byPoolChannels, _ := model.ScanChannelProxyBindings()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildProxyPoolView(pool, proxiesByID, common.GetTimestamp(), len(byPoolChannels[pool.Id])),
	})
}

func UpdateProxyPoolStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy pool id"))
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateProxyPoolStatus(id, req.Status); err != nil {
		common.ApiError(c, err)
		return
	}
	_ = service.RefreshProxyCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func DeleteProxyPool(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy pool id"))
		return
	}
	if err := model.DeleteProxyPoolById(id); err != nil {
		common.ApiError(c, err)
		return
	}
	service.ResetPoolCooldowns(id)
	_ = service.RefreshProxyCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func ResetProxyPoolCooldowns(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy pool id"))
		return
	}
	service.ResetPoolCooldowns(id)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func GetProxyPoolBoundChannels(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiError(c, errors.New("invalid proxy pool id"))
		return
	}
	_, byPool, err := model.ScanChannelProxyBindings()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	list := byPool[id]
	if list == nil {
		list = []model.ProxyBoundChannelSummary{}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    list,
	})
}
