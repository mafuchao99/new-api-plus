package model

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupQuotaAdjustmentTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	originalLogDB := LOG_DB
	LOG_DB = db
	t.Cleanup(func() {
		LOG_DB = originalLogDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&Log{}))
	return db
}

func TestGetQuotaAdjustmentsParsingAndAggregation(t *testing.T) {
	db := setupQuotaAdjustmentTestDB(t)

	origRate := operation_setting.USDExchangeRate
	origQuotaPerUnit := common.QuotaPerUnit
	operation_setting.USDExchangeRate = 7.0
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		operation_setting.USDExchangeRate = origRate
		common.QuotaPerUnit = origQuotaPerUnit
	})

	seedLogs := []Log{
		// Non-quota manage log (must be excluded)
		{
			UserId: 2, Username: "Hill", CreatedAt: 500, Type: LogTypeManage, Ip: "10.0.0.1",
			Content: "Updated user Hill (ID: 2)",
			Other:   `{"op":{"action":"user.update","params":{"id":2,"username":"Hill"}},"admin_info":{"admin_id":1,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
		// New structured quota_add
		{
			UserId: 2, Username: "Hill", CreatedAt: 400, Type: LogTypeManage, Ip: "10.0.0.1",
			Content: "Increased user quota by $10.000000",
			Other:   `{"op":{"action":"user.quota_add","params":{"quota":"＄10.000000 额度","delta_quota":5000000}},"admin_info":{"admin_id":1,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
		// Historical CNY formatted string without delta_quota (¥70.00 @ rate 7.0 = $10 = 5,000,000 units)
		{
			UserId: 2, Username: "Hill", CreatedAt: 300, Type: LogTypeManage, Ip: "10.0.0.2",
			Content: "Increased user quota by ¥70.000000 额度",
			Other:   `{"op":{"action":"user.quota_add","params":{"quota":"¥70.000000 额度"}},"admin_info":{"admin_id":3,"admin_username":"ops_admin","admin_role":10,"auth_method":"access_token"}}`,
		},
		// Historical USD subtract
		{
			UserId: 2, Username: "Hill", CreatedAt: 200, Type: LogTypeManage, Ip: "10.0.0.1",
			Content: "Decreased user quota by ＄2.000000 额度",
			Other:   `{"op":{"action":"user.quota_subtract","params":{"quota":"＄2.000000 额度"}},"admin_info":{"admin_id":1,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
		// Override with explicit from_quota / to_quota (+1,500,000 units)
		{
			UserId: 2, Username: "Hill", CreatedAt: 100, Type: LogTypeManage, Ip: "10.0.0.1",
			Content: "Overrode user quota from ＄1.000000 额度 to ＄4.000000 额度",
			Other:   `{"op":{"action":"user.quota_override","params":{"from":"＄1.000000 额度","to":"＄4.000000 额度","from_quota":500000,"to_quota":2000000,"delta_quota":1500000}},"admin_info":{"admin_id":1,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
		// Consume log (must be excluded)
		{
			UserId: 2, Username: "Hill", CreatedAt: 450, Type: LogTypeConsume, Quota: 999999,
		},
		// Another user's quota_add
		{
			UserId: 5, Username: "Alice", CreatedAt: 350, Type: LogTypeManage, Ip: "10.0.0.3",
			Content: "Increased user quota by 500000 点额度",
			Other:   `{"op":{"action":"user.quota_add","params":{"quota":"500000 点额度"}},"admin_info":{"admin_id":1,"admin_username":"root","admin_role":100,"auth_method":"session"}}`,
		},
	}
	require.NoError(t, db.Create(&seedLogs).Error)

	// 1. Admin query for Hill
	res, err := GetQuotaAdjustments(context.Background(), QuotaAdjustmentQuery{UserID: 2}, true)
	require.NoError(t, err)
	require.Len(t, res.Items, 4)
	assert.Equal(t, int64(10_000_000), res.Summary.TotalAddedQuota)
	assert.Equal(t, 2, res.Summary.AddCount)
	assert.Equal(t, int64(1_000_000), res.Summary.TotalSubtractedQuota)
	assert.Equal(t, 1, res.Summary.SubtractCount)
	assert.Equal(t, int64(1_500_000), res.Summary.OverrideNetQuota)
	assert.Equal(t, 1, res.Summary.OverrideCount)
	assert.Equal(t, int64(10_500_000), res.Summary.NetQuota)
	assert.Equal(t, 4, res.Summary.TotalCount)
	assert.Equal(t, 2, res.Summary.OperatorCount)
	assert.Equal(t, []string{"ops_admin", "root"}, res.Operators)
	assert.Equal(t, "root", res.Items[0].AdminUsername)
	assert.Equal(t, "10.0.0.1", res.Items[0].IP)

	// 2. Self view strips admin metadata
	selfRes, err := GetQuotaAdjustments(context.Background(), QuotaAdjustmentQuery{UserID: 2}, false)
	require.NoError(t, err)
	require.Len(t, selfRes.Items, 4)
	assert.Empty(t, selfRes.Operators)
	assert.Zero(t, selfRes.Summary.OperatorCount)
	for _, item := range selfRes.Items {
		assert.Zero(t, item.AdminID)
		assert.Empty(t, item.AdminUsername)
		assert.Zero(t, item.AdminRole)
		assert.Empty(t, item.AuthMethod)
		assert.Empty(t, item.IP)
	}

	// 3. Admin query across all users
	allRes, err := GetQuotaAdjustments(context.Background(), QuotaAdjustmentQuery{}, true)
	require.NoError(t, err)
	require.Len(t, allRes.Items, 5)
	assert.Equal(t, int64(11_000_000), allRes.Summary.NetQuota)

	// 4. Filter by operator + action
	filteredRes, err := GetQuotaAdjustments(context.Background(), QuotaAdjustmentQuery{
		UserID:        2,
		Action:        QuotaAdjustmentActionAdd,
		AdminUsername: "ops_admin",
	}, true)
	require.NoError(t, err)
	require.Len(t, filteredRes.Items, 1)
	assert.Equal(t, int64(5_000_000), filteredRes.Summary.TotalAddedQuota)
	assert.Equal(t, []string{"ops_admin", "root"}, filteredRes.Operators)

	// 5. Validation errors
	_, err = GetQuotaAdjustments(context.Background(), QuotaAdjustmentQuery{StartTimestamp: 500, EndTimestamp: 100}, true)
	assert.ErrorIs(t, err, ErrInvalidQuotaAdjustmentRange)

	_, err = GetQuotaAdjustments(context.Background(), QuotaAdjustmentQuery{Action: "user.update"}, true)
	assert.ErrorIs(t, err, ErrInvalidQuotaAdjustmentAction)
}
