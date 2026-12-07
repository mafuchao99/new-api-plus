package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouteSwitchPreservesBillingOutsideTriggeredSlot(t *testing.T) {
	ctx := context.Background()
	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMainType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldPath, oldMaster := common.SQLitePath, common.IsMasterNode
	oldRedis, oldLogConsume := common.RedisEnabled, common.LogConsumeEnabled
	oldBatchUpdate, oldDataExport := common.BatchUpdateEnabled, common.DataExportEnabled
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMainType, oldLogType)
		common.SQLitePath, common.IsMasterNode = oldPath, oldMaster
		common.RedisEnabled, common.LogConsumeEnabled = oldRedis, oldLogConsume
		common.BatchUpdateEnabled, common.DataExportEnabled = oldBatchUpdate, oldDataExport
		service.InvalidateRouteSwitchRules()
	})
	common.SQLitePath = filepath.Join(t.TempDir(), "route-switch.db")
	common.IsMasterNode = false
	common.RedisEnabled, common.LogConsumeEnabled = false, true
	common.BatchUpdateEnabled, common.DataExportEnabled = false, false
	require.NoError(t, model.InitDB())
	require.NoError(t, model.InitLogDB())
	sqlDB, err := model.DB.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, model.DB.AutoMigrate(
		&model.User{}, &model.Token{}, &model.Channel{}, &model.Log{},
		&model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineModelPrice{}, &model.ChannelRouteBinding{},
		&model.ApiKeyRouteOverride{}, &model.RouteSwitchRule{}, &model.RouteSwitchRecord{}, &model.RouteSwitchOverride{},
	))
	service.InvalidateRouteSwitchRules()

	slot := model.RouteSlot{Name: "Chat", Code: "chat-switch-test", Enabled: true}
	require.NoError(t, model.DB.Create(&slot).Error)
	otherSlot := model.RouteSlot{Name: "Other", Code: "other-switch-test", Enabled: true, Sort: 10}
	require.NoError(t, model.DB.Create(&otherSlot).Error)
	lines := []model.RouteLine{
		{Name: "Original", Code: "original-switch-test", Enabled: true, Visible: true, SlotId: &slot.Id},
		{Name: "Target", Code: "target-switch-test", Enabled: true, Visible: true, SlotId: &slot.Id},
		{Name: "Other line", Code: "other-line-switch-test", Enabled: true, Visible: true, SlotId: &otherSlot.Id},
	}
	require.NoError(t, model.DB.Create(&lines).Error)
	require.NoError(t, model.DB.Model(&slot).Update("default_route_line_id", lines[0].Id).Error)
	require.NoError(t, model.DB.Model(&otherSlot).Update("default_route_line_id", lines[2].Id).Error)
	originalPrice, targetPrice, otherPrice := 0.2, 0.6, 0.4
	require.NoError(t, model.DB.Create(&[]model.RouteLineModelPrice{
		{RouteLineId: lines[0].Id, ModelName: "gpt-5", BillingMode: model.RouteLineBillingModePerRequest, PerRequestPrice: &originalPrice, Enabled: true},
		{RouteLineId: lines[1].Id, ModelName: "gpt-5", BillingMode: model.RouteLineBillingModePerRequest, PerRequestPrice: &targetPrice, Enabled: true},
		{RouteLineId: lines[1].Id, ModelName: "gpt-other", BillingMode: model.RouteLineBillingModePerRequest, PerRequestPrice: &targetPrice, Enabled: true},
		{RouteLineId: lines[2].Id, ModelName: "gpt-other", BillingMode: model.RouteLineBillingModePerRequest, PerRequestPrice: &otherPrice, Enabled: true},
	}).Error)

	channels := []model.Channel{
		{Name: "Primary", Key: "test-upstream-primary", Type: constant.ChannelTypeOpenAI, Models: "gpt-5", Status: common.ChannelStatusEnabled},
		{Name: "Backup", Key: "test-upstream-backup", Type: constant.ChannelTypeOpenAI, Models: "gpt-5,gpt-other", Status: common.ChannelStatusEnabled},
		{Name: "Other", Key: "test-upstream-other", Type: constant.ChannelTypeOpenAI, Models: "gpt-other", Status: common.ChannelStatusEnabled},
	}
	require.NoError(t, model.DB.Create(&channels).Error)
	require.NoError(t, model.DB.Create(&[]model.ChannelRouteBinding{
		{RouteLineId: lines[0].Id, ChannelId: channels[0].Id, Enabled: true, Weight: 1},
		{RouteLineId: lines[1].Id, ChannelId: channels[1].Id, Enabled: true, Weight: 1},
		{RouteLineId: lines[1].Id, ChannelId: channels[0].Id, Enabled: true, Weight: 1, Priority: 100},
		{RouteLineId: lines[2].Id, ChannelId: channels[2].Id, Enabled: true, Weight: 1},
	}).Error)

	user := model.User{Username: "switch-billing-user", Quota: 2_000_000}
	require.NoError(t, model.DB.Create(&user).Error)
	tokens := []model.Token{
		{Name: "Switch this key", Key: "test-switch-key", UserId: user.Id, RemainQuota: 2_000_000},
		{Name: "Keep this key", Key: "test-other-key"},
		{Name: "Locked key", Key: "test-locked-key", RouteLocked: true, LockedRouteSlotId: &slot.Id, LockedRouteLineId: &lines[0].Id},
	}
	require.NoError(t, model.DB.Create(&tokens).Error)

	config := model.RouteSwitchRuleConfig{
		Name: "Non-stream threshold", ChannelId: channels[0].Id,
		RequestType: model.RouteSwitchNonStream, WindowSeconds: 60, Threshold: 2,
		RouteSlotId: slot.Id, TargetLineId: lines[1].Id,
		Mode: model.RouteSwitchAuto, RestoreMinutes: 15, Enabled: true,
	}
	require.NoError(t, service.ValidateRouteSwitchRule(ctx, &config))
	ruleId, err := model.SaveRouteSwitchRule(ctx, 0, config)
	require.NoError(t, err)
	prediction, err := service.SimulateRouteSwitchRule(ctx, config, 2, model.RouteSwitchNonStream)
	require.NoError(t, err)
	assert.Equal(t, service.RouteSwitchSimulation{Matched: true, Outcome: "would_switch"}, prediction)
	_, recordCount, err := model.ListRouteSwitchRecords(ctx, "", 0, 20, common.GetTimestamp())
	require.NoError(t, err)
	assert.Zero(t, recordCount)

	path := "/v1/chat/completions"
	relayContext := func(tokenId int) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, path, nil)
		common.SetContextKey(c, constant.ContextKeyTokenId, tokenId)
		return c
	}
	requireChannel := func(c *gin.Context, channelId int, lineId int) {
		t.Helper()
		channel, selection, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
			Ctx: c, ModelName: "gpt-5", RequestPath: path,
		})
		require.NoError(t, err)
		require.True(t, matched)
		require.NotNil(t, channel)
		require.NotNil(t, selection)
		assert.Equal(t, channelId, channel.Id)
		assert.Equal(t, lineId, selection.Line.Id)
	}
	track := func(tokenId, slotId int, requestId string, stream bool) {
		t.Helper()
		require.NoError(t, service.TrackRouteSwitchAttempt(ctx, service.RouteSwitchAttempt{
			TokenId: tokenId, ChannelId: channels[0].Id, ChannelName: channels[0].Name,
			RouteSlotId: slotId, RouteLine: lines[0].Name,
			RequestId: requestId, ModelName: "gpt-5", RequestPath: path, IsStream: stream,
		}))
	}
	prepareCharge := func(c *gin.Context, modelName string, expectedQuota int) *relaycommon.RelayInfo {
		t.Helper()
		info := &relaycommon.RelayInfo{
			OriginModelName: modelName, UserGroup: "default", UsingGroup: "default",
			UserId: user.Id, TokenId: tokens[0].Id, TokenKey: tokens[0].Key, ForcePreConsume: true,
			StartTime: time.Now(), ChannelMeta: &relaycommon.ChannelMeta{},
			UserSetting: dto.UserSetting{BillingPreference: "wallet_only"},
		}
		price, err := helper.ModelPriceHelper(c, info, 100, &types.TokenCountMeta{})
		require.NoError(t, err)
		require.Equal(t, expectedQuota, price.QuotaToPreConsume)
		require.Nil(t, service.PreConsumeBilling(c, price.QuotaToPreConsume, info))
		assert.Equal(t, expectedQuota, info.Billing.GetPreConsumedQuota())
		return info
	}
	settleCharge := func(c *gin.Context, info *relaycommon.RelayInfo, expectedQuota, expectedBalance int) {
		t.Helper()
		usage := &dto.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150}
		service.PostTextConsumeQuota(c, info, usage, nil)
		var log model.Log
		require.NoError(t, model.LOG_DB.Where("token_id = ?", tokens[0].Id).Order("id DESC").Take(&log).Error)
		assert.Equal(t, expectedQuota, log.Quota)
		balance, err := model.GetUserQuota(user.Id, true)
		require.NoError(t, err)
		assert.Equal(t, expectedBalance, balance)
		var stored model.Token
		require.NoError(t, model.DB.First(&stored, tokens[0].Id).Error)
		assert.Equal(t, expectedBalance, stored.RemainQuota)
	}

	inFlight := relayContext(tokens[0].Id)
	requireChannel(inFlight, channels[0].Id, lines[0].Id)
	originalBilling := prepareCharge(inFlight, "gpt-5", 100_000)
	track(tokens[0].Id, slot.Id, "one", false)
	track(tokens[0].Id, slot.Id, "one", false)
	track(tokens[0].Id, slot.Id, "stream", true)
	track(tokens[0].Id, otherSlot.Id, "same-channel-other-slot", false)
	track(tokens[1].Id, slot.Id, "other", false)
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)

	track(tokens[0].Id, slot.Id, "two", false)
	requireChannel(inFlight, channels[0].Id, lines[0].Id)
	settleCharge(inFlight, originalBilling, 100_000, 1_900_000)
	switched := relayContext(tokens[0].Id)
	requireChannel(switched, channels[1].Id, lines[1].Id)
	targetBilling := prepareCharge(switched, "gpt-5", 300_000)
	assert.Equal(t, lines[1].Id, targetBilling.PriceData.RouteLineId)
	other := relayContext(tokens[0].Id)
	otherChannel, _, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: other, ModelName: "gpt-other", RequestPath: path,
	})
	require.NoError(t, err)
	require.True(t, matched)
	require.NotNil(t, otherChannel)
	assert.Equal(t, channels[2].Id, otherChannel.Id)
	otherBilling := prepareCharge(other, "gpt-other", 200_000)
	settleCharge(other, otherBilling, 200_000, 1_400_000)
	requireChannel(relayContext(tokens[1].Id), channels[0].Id, lines[0].Id)
	track(tokens[2].Id, slot.Id, "locked-one", false)
	track(tokens[2].Id, slot.Id, "locked-two", false)
	requireChannel(relayContext(tokens[2].Id), channels[0].Id, lines[0].Id)

	now := common.GetTimestamp()
	rules, active, err := model.ListRouteSwitchRules(ctx, now)
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.Equal(t, ruleId, rules[0].Id)
	assert.Equal(t, 1, active)
	assert.Equal(t, 2, rules[0].Hits24h)
	assert.Equal(t, channels[0].Name, rules[0].ChannelName)
	options, err := model.GetRouteSwitchOptions(ctx)
	require.NoError(t, err)
	require.Len(t, options.Lines, 3)
	assert.Equal(t, slot.Id, options.Lines[1].SlotId)

	records, total, err := model.ListRouteSwitchRecords(ctx, model.RouteSwitchActive, 0, 20, now)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, tokens[0].Name, records[0].TokenName)
	assert.Equal(t, lines[0].Name, records[0].FromLineName)
	assert.Equal(t, 2, records[0].ObservedCount)
	expired, _, err := model.ListRouteSwitchRecords(ctx, model.RouteSwitchAutoRestored, 0, 20, records[0].ExpiresAt)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	assert.Equal(t, records[0].ExpiresAt, expired[0].RestoredAt)
	override, err := model.GetActiveRouteSwitchOverride(ctx, tokens[0].Id, slot.Id, records[0].ExpiresAt)
	require.NoError(t, err)
	assert.Nil(t, override)

	require.NoError(t, model.DB.Model(&channels[1]).Update("status", common.ChannelStatusManuallyDisabled).Error)
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)
	require.NoError(t, model.DB.Model(&channels[1]).Update("status", common.ChannelStatusEnabled).Error)

	require.NoError(t, model.DB.Create(&model.ApiKeyRouteOverride{
		TokenId: tokens[0].Id, RouteSlotId: slot.Id, RouteLineId: lines[0].Id,
	}).Error)
	require.NoError(t, model.RestoreRouteSwitch(ctx, records[0].Id, now))
	retryChannel, relayErr := getChannel(switched, targetBilling, &service.RetryParam{
		Ctx: switched, ModelName: "gpt-5", RequestPath: path, Retry: common.GetPointer(1),
	})
	require.Nil(t, relayErr)
	require.NotNil(t, retryChannel)
	assert.Equal(t, channels[1].Id, retryChannel.Id)
	assert.Equal(t, lines[1].Id, targetBilling.PriceData.RouteLineId)
	settleCharge(switched, targetBilling, 300_000, 1_400_000)
	restored := relayContext(tokens[0].Id)
	requireChannel(restored, channels[0].Id, lines[0].Id)
	restoredBilling := prepareCharge(restored, "gpt-5", 100_000)
	settleCharge(restored, restoredBilling, 100_000, 1_300_000)
	preferences, err := model.ListTokenRouteOverridesByTokenIds([]int{tokens[0].Id})
	require.NoError(t, err)
	require.Len(t, preferences, 1)
	assert.Equal(t, lines[0].Id, preferences[0].RouteLineId)

	config.Mode = model.RouteSwitchObserve
	_, err = model.SaveRouteSwitchRule(ctx, ruleId, config)
	require.NoError(t, err)
	service.InvalidateRouteSwitchRules()
	track(tokens[1].Id, slot.Id, "observe-one", false)
	track(tokens[1].Id, slot.Id, "observe-two", false)
	observed, _, err := model.ListRouteSwitchRecords(ctx, model.RouteSwitchObserved, 0, 20, now)
	require.NoError(t, err)
	require.Len(t, observed, 1)
	assert.Equal(t, tokens[1].Id, observed[0].TokenId)
	requireChannel(relayContext(tokens[1].Id), channels[0].Id, lines[0].Id)
}
