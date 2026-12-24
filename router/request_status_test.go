package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRequestStatusAuthorizationAndLogFallback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	mainDB, logDB, redisEnabled := model.DB, model.LOG_DB, common.RedisEnabled
	model.DB, model.LOG_DB, common.RedisEnabled = db, db, false
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled = mainDB, logDB, redisEnabled
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Log{}))
	require.NoError(t, db.Create(&model.User{Id: 1, Username: "alice", Status: common.UserStatusEnabled}).Error)
	ips := "10.0.0.0/8"
	require.NoError(t, db.Create(&[]model.Token{
		{Id: 11, UserId: 1, Key: "one", Status: common.TokenStatusExhausted},
		{Id: 12, UserId: 1, Key: "two", Status: common.TokenStatusEnabled},
		{Id: 13, UserId: 1, Key: "disabled", Status: common.TokenStatusDisabled},
		{Id: 14, UserId: 1, Key: "restricted", AllowIps: &ips},
	}).Error)
	require.NoError(t, db.Create(&[]model.Log{
		{UserId: 1, TokenId: 11, RequestId: "req1", Type: model.LogTypeError, Content: "private channel details"},
		{UserId: 1, TokenId: 11, RequestId: "req1", Type: model.LogTypeConsume, ModelName: "image", Quota: 123, Other: "private metadata"},
		{UserId: 1, TokenId: 11, RequestId: "retry", Type: model.LogTypeError},
	}).Error)
	r := gin.New()
	r.Use(middleware.RequestId())
	SetRelayRouter(r)
	for _, tc := range []struct {
		key, query string
		code       int
		wantQuota  bool
	}{
		{"", "request_id=req1", 401, false},
		{"disabled", "request_id=req1", 401, false},
		{"restricted", "request_id=req1", 403, false},
		{"one", "request_id=req1", 200, true},
		{"two", "request_id=req1", 200, false},
		{"one", "request_id=retry", 200, false},
		{"one", "client_request_id=abc", 503, false},
		{"one", "", 400, false},
		{"one", "request_id=abc&client_request_id=abc", 400, false},
		{"one", "request_id=req1&request_id=req1", 400, false},
		{"one", "client_request_id=abc%2F123", 400, false},
		{"one", "client_request_id=" + strings.Repeat("a", 65), 400, false},
	} {
		t.Run(tc.key+"_"+tc.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/requests/status?"+tc.query, nil)
			if tc.key != "" {
				req.Header.Set("Authorization", "Bearer sk-"+tc.key)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, tc.code, rec.Code, rec.Body.String())
			assert.NotContains(t, rec.Body.String(), "private")
			if rec.Code != 200 {
				return
			}
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			var resp struct {
				Success bool
				Data    service.RequestStatus
			}
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &resp))
			assert.True(t, resp.Success)
			assert.Equal(t, "unknown", resp.Data.Status)
			assert.Equal(t, "unknown", resp.Data.BillingStatus)
			if tc.wantQuota {
				require.NotNil(t, resp.Data.RecordedQuota)
				assert.Equal(t, 123, *resp.Data.RecordedQuota)
			} else {
				assert.Nil(t, resp.Data.RecordedQuota)
				assert.Empty(t, resp.Data.Model)
			}
		})
	}
}

func TestRequestStatusPollingDoesNotThrottleOtherAPIs(t *testing.T) {
	enabled, limit, duration := common.GlobalApiRateLimitEnable, common.GlobalApiRateLimitNum, common.GlobalApiRateLimitDuration
	redisEnabled, oldClient := common.RedisEnabled, common.RDB
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	common.RedisEnabled, common.RDB = true, client
	common.GlobalApiRateLimitEnable, common.GlobalApiRateLimitNum, common.GlobalApiRateLimitDuration = true, 1, 60
	t.Cleanup(func() {
		common.GlobalApiRateLimitEnable, common.GlobalApiRateLimitNum, common.GlobalApiRateLimitDuration = enabled, limit, duration
		common.RedisEnabled, common.RDB = redisEnabled, oldClient
		require.NoError(t, client.Close())
	})
	r := gin.New()
	r.GET("/api/status", middleware.GlobalAPIRateLimit(), func(c *gin.Context) { c.Status(http.StatusOK) })
	SetRelayRouter(r)
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/v1/requests/status", http.StatusUnauthorized},
		{"/v1/requests/status", http.StatusTooManyRequests},
		{"/api/status", http.StatusOK},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		assert.Equal(t, tc.code, rec.Code, tc.path)
	}
}
