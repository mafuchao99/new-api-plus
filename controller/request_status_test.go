package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requestTrackingCache(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	enabled, old := common.RedisEnabled, common.RDB
	common.RedisEnabled, common.RDB = true, client
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = enabled, old
		require.NoError(t, client.Close())
	})
	return server
}

func TestRequestTrackingRelayOptInAndDuplicate(t *testing.T) {
	server := requestTrackingCache(t)
	r := gin.New()
	r.Use(middleware.RequestId(), middleware.BodyStorageCleanup(), func(c *gin.Context) {
		c.Set("id", 1)
		c.Set("token_id", 11)
	})
	r.POST("/v1/images/generations", func(c *gin.Context) { Relay(c, types.RelayFormatOpenAIImage) })
	r.GET("/v1/requests/status", GetRequestStatus)
	// A missing model produces a local validation failure before any upstream call.
	submit := func(legacyID string, ids ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if legacyID != "" {
			req.Header.Set("X-Client-Request-Id", legacyID)
		}
		for _, id := range ids {
			req.Header.Add("X-Oneapi-Client-Request-Id", id)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	original := submit("")
	require.Contains(t, original.Body.String(), "model is required")
	assert.Empty(t, server.Keys())
	for _, legacyID := range []string{"job:1", "legacy", "legacy"} {
		assert.Contains(t, submit(legacyID).Body.String(), "model is required")
	}
	for _, ids := range [][]string{{""}, {"job:1"}, {"job", "job"}, {strings.Repeat("a", 65)}} {
		assert.Equal(t, http.StatusBadRequest, submit("", ids...).Code)
	}
	assert.Empty(t, server.Keys())
	first := submit("", "client_1-A")
	require.Equal(t, original.Code, first.Code)
	id := first.Header().Get(common.RequestIdKey)
	require.NotEmpty(t, id)
	assert.Equal(t, http.StatusConflict, submit("", "client_1-A").Code)
	for _, query := range []string{"request_id=" + id, "client_request_id=client_1-A"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/requests/status?"+query, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct{ Data service.RequestStatus }
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, id, resp.Data.RequestID)
		assert.Equal(t, "client_1-A", resp.Data.ClientRequestID)
		assert.Equal(t, "failed", resp.Data.Status)
		assert.Equal(t, "not_charged", resp.Data.BillingStatus)
	}
	common.RedisEnabled = false
	assert.Equal(t, http.StatusServiceUnavailable, submit("", "job2").Code)
	assert.Equal(t, original.Code, submit("").Code)
	assert.Contains(t, submit("client_1-A").Body.String(), "model is required")
}

func TestRequestTrackingPaidImage(t *testing.T) {
	oldDB, oldLogDB := model.DB, model.LOG_DB
	mainType, logType := common.MainDatabaseType(), common.LogDatabaseType()
	enabled, batch, logConsumption := common.RedisEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled
	prices := ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(mainType, logType)
		common.RedisEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled = enabled, batch, logConsumption
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(prices))
	})
	db := openTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}))
	requestTrackingCache(t)
	common.BatchUpdateEnabled, common.LogConsumeEnabled = false, false
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"dall-e-3":0.04}`))
	user := model.User{Id: 1, Username: "alice", Quota: 2000000}
	token := model.Token{Id: 11, UserId: 1, Key: "imagekey", RemainQuota: user.Quota}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&token).Error)
	require.NoError(t, common.RedisHSetObj("user:1", user.ToBaseUser(), time.Minute))
	require.NoError(t, common.RedisHSetObj("token:"+common.GenerateHMAC(token.Key), &token, time.Minute))
	if service.GetHttpClient() == nil {
		service.InitHttpClient()
	}
	var calls atomic.Int32
	const imageResponse = `{"data":[{"url":"https://example.org/result.png"}]}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("X-Oneapi-Client-Request-Id"))
		assert.Equal(t, "sdk:trace", r.Header.Get("X-Client-Request-Id"))
		if calls.Add(1) == 1 {
			status, err := service.LookupRequestStatus(r.Context(), 1, 11, "", "image-job")
			assert.NoError(t, err)
			assert.Equal(t, "processing", status.Status)
			assert.Equal(t, "pre_charged", status.BillingStatus)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(imageResponse))
	}))
	defer upstream.Close()
	r := gin.New()
	r.Use(middleware.RequestId(), middleware.BodyStorageCleanup())
	r.POST("/v1/images/generations", func(c *gin.Context) {
		c.Set("id", user.Id)
		c.Set("token_id", token.Id)
		c.Set("token_key", token.Key)
		c.Set("user_setting", dto.UserSetting{BillingPreference: "wallet_only"})
		c.Set("group", "default")
		c.Set("using_group", "default")
		c.Set("original_model", "dall-e-3")
		c.Set("channel_id", 1)
		c.Set("channel_type", constant.ChannelTypeOpenAI)
		c.Set("base_url", upstream.URL)
		c.Set("channel_key", "upstreamkey")
		common.SetContextKey(c, constant.ContextKeyChannelHeaderOverride, map[string]any{"*": true})
		Relay(c, types.RelayFormatOpenAIImage)
	})
	submit := func(track bool) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(`{"model":"dall-e-3","prompt":"a tree"}`))
		req.Header.Set("Content-Type", "application/json")
		if track {
			req.Header.Set("X-Oneapi-Client-Request-Id", "image-job")
		}
		req.Header.Set("X-Client-Request-Id", "sdk:trace")
		r.ServeHTTP(rec, req)
		return rec
	}
	first := submit(true)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	assert.JSONEq(t, imageResponse, first.Body.String())
	assert.Equal(t, http.StatusConflict, submit(true).Code)
	assert.EqualValues(t, 1, calls.Load())
	status, err := service.LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
	require.NoError(t, err)
	assert.Equal(t, "succeeded", status.Status)
	assert.Equal(t, "charged", status.BillingStatus)
	require.NotNil(t, status.Quota)
	assert.Positive(t, *status.Quota)
	var stored model.User
	require.NoError(t, db.First(&stored, user.Id).Error)
	assert.Equal(t, user.Quota-*status.Quota, stored.Quota)
	assert.Equal(t, 1, stored.RequestCount)

	// A legacy SDK reusing the ID must still forward, and cannot overwrite the
	// tracked request. Each untracked submission continues to be billed.
	for _, count := range []int{2, 3} {
		legacy := submit(false)
		require.Equal(t, http.StatusOK, legacy.Code, legacy.Body.String())
		assert.JSONEq(t, imageResponse, legacy.Body.String())
		assert.EqualValues(t, count, calls.Load())
		require.NoError(t, db.First(&stored, user.Id).Error)
		assert.Equal(t, user.Quota-count*(*status.Quota), stored.Quota)
		assert.Equal(t, count, stored.RequestCount)
	}
	unchanged, err := service.LookupRequestStatus(t.Context(), 1, 11, "", "image-job")
	require.NoError(t, err)
	assert.Equal(t, status, unchanged)
}
