package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestQuotaAdjustmentsAuthorizationAndIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	originalLogDB, originalDB := model.LOG_DB, model.DB
	model.LOG_DB = db
	model.DB = db
	t.Cleanup(func() {
		model.LOG_DB = originalLogDB
		model.DB = originalDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.User{}))

	require.NoError(t, db.Create(&[]model.Log{
		{
			UserId: 1, Username: "alice", CreatedAt: 200, Type: model.LogTypeManage, Ip: "192.168.1.10",
			Content: "Increased user quota by $10.000000",
			Other:   `{"op":{"action":"user.quota_add","params":{"quota":"$10.000000","delta_quota":5000000}},"admin_info":{"admin_id":99,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
		{
			UserId: 2, Username: "bob", CreatedAt: 300, Type: model.LogTypeManage, Ip: "192.168.1.11",
			Content: "Increased user quota by $20.000000",
			Other:   `{"op":{"action":"user.quota_add","params":{"quota":"$20.000000","delta_quota":10000000}},"admin_info":{"admin_id":99,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
	}).Error)

	r := gin.New()
	r.Use(sessions.Sessions("quota-adj-test", cookie.NewStore([]byte("quota-adj-secret"))))
	r.Use(func(c *gin.Context) {
		if roleHeader := c.GetHeader("Test-Role"); roleHeader != "" {
			session := sessions.Default(c)
			role := common.RoleCommonUser
			if roleHeader == "admin" {
				role = common.RoleAdminUser
			}
			session.Set("username", "alice")
			session.Set("role", role)
			session.Set("id", 1)
			session.Set("status", common.UserStatusEnabled)
		}
		c.Next()
	})
	SetApiRouter(r)

	type apiResp struct {
		Success bool                         `json:"success"`
		Data    *model.QuotaAdjustmentResult `json:"data"`
	}

	doRequest := func(path string, role string) apiResp {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("New-Api-User", "1")
		if role != "" {
			req.Header.Set("Test-Role", role)
		}
		r.ServeHTTP(w, req)
		require.NotEqual(t, http.StatusNotFound, w.Code)
		var resp apiResp
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &resp))
		return resp
	}

	// Anonymous denied on both endpoints
	assert.False(t, doRequest("/api/log/quota-adjustments", "").Success)
	assert.False(t, doRequest("/api/log/self/quota-adjustments", "").Success)

	// Regular user denied on admin endpoint
	assert.False(t, doRequest("/api/log/quota-adjustments", "user").Success)

	// Regular user on self endpoint ONLY sees own records even when passing another user_id/username,
	// and never receives admin operator details.
	selfResp := doRequest("/api/log/self/quota-adjustments?user_id=2&username=bob&admin_username=root", "user")
	require.True(t, selfResp.Success)
	require.NotNil(t, selfResp.Data)
	require.Len(t, selfResp.Data.Items, 1)
	assert.Equal(t, 1, selfResp.Data.Items[0].UserID)
	assert.Equal(t, "alice", selfResp.Data.Items[0].Username)
	assert.Empty(t, selfResp.Data.Items[0].AdminUsername)
	assert.Empty(t, selfResp.Data.Items[0].IP)
	assert.Empty(t, selfResp.Data.Operators)

	// Admin sees all users on admin endpoint with operator metadata
	adminAll := doRequest("/api/log/quota-adjustments", "admin")
	require.True(t, adminAll.Success)
	require.NotNil(t, adminAll.Data)
	require.Len(t, adminAll.Data.Items, 2)
	assert.Equal(t, int64(15_000_000), adminAll.Data.Summary.NetQuota)
	assert.Equal(t, []string{"root"}, adminAll.Data.Operators)
	assert.Equal(t, "root", adminAll.Data.Items[0].AdminUsername)

	// Admin can filter to a specific user
	adminBob := doRequest("/api/log/quota-adjustments?user_id=2", "admin")
	require.True(t, adminBob.Success)
	require.NotNil(t, adminBob.Data)
	require.Len(t, adminBob.Data.Items, 1)
	assert.Equal(t, 2, adminBob.Data.Items[0].UserID)
	assert.Equal(t, "bob", adminBob.Data.Items[0].Username)
}
