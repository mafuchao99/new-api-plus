package controller

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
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
		&model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineUserAccess{}, &model.RouteLineModelPrice{}, &model.ChannelRouteBinding{},
		&model.UserRouteRatio{}, &model.UserRouteRatioMeta{},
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

	// A manually restored timed override must stay inactive and allow a new hit.
	override, err = model.GetActiveRouteSwitchOverride(ctx, tokens[0].Id, slot.Id, now)
	require.NoError(t, err)
	require.Nil(t, override)

	config.Mode = model.RouteSwitchAuto
	config.RestoreMinutes = 0
	body, err := common.Marshal(config)
	require.NoError(t, err)
	endpoint := gin.New()
	endpoint.PUT("/:id", UpdateRouteSwitchRule)
	rulePath := "/" + strconv.Itoa(ruleId)
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, httptest.NewRequest(http.MethodPut, rulePath, bytes.NewReader(body)))
	var result struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	require.True(t, result.Success, result.Message)
	savedRule, err := model.GetRouteSwitchRule(ctx, ruleId)
	require.NoError(t, err)
	assert.Zero(t, savedRule.RestoreMinutes)

	var omittedDuration map[string]any
	require.NoError(t, common.Unmarshal(body, &omittedDuration))
	delete(omittedDuration, "restore_minutes")
	body, err = common.Marshal(omittedDuration)
	require.NoError(t, err)
	response = httptest.NewRecorder()
	endpoint.ServeHTTP(response, httptest.NewRequest(http.MethodPut, rulePath, bytes.NewReader(body)))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	assert.False(t, result.Success)
	assert.Contains(t, result.Message, "RestoreMinutes")

	track(tokens[0].Id, slot.Id, "permanent-one", false)
	track(tokens[0].Id, slot.Id, "permanent-two", false)
	requireChannel(relayContext(tokens[0].Id), channels[1].Id, lines[1].Id)
	requireChannel(relayContext(tokens[1].Id), channels[0].Id, lines[0].Id)

	config.RestoreMinutes = 15
	_, err = model.SaveRouteSwitchRule(ctx, ruleId, config)
	require.NoError(t, err)
	service.InvalidateRouteSwitchRules()
	track(tokens[0].Id, slot.Id, "timed-one", false)
	track(tokens[0].Id, slot.Id, "timed-two", false)

	future := now + 2*86400
	permanent, total, err := model.ListRouteSwitchRecords(ctx, model.RouteSwitchActive, 0, 20, future)
	require.NoError(t, err)
	require.Len(t, permanent, 1)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, tokens[0].Id, permanent[0].TokenId)
	assert.Zero(t, permanent[0].ExpiresAt)
	records, total, err = model.ListRouteSwitchRecords(ctx, model.RouteSwitchAutoRestored, 0, 20, future)
	require.NoError(t, err)
	assert.Empty(t, records)
	assert.Zero(t, total)
	rules, active, err = model.ListRouteSwitchRules(ctx, future)
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.Equal(t, 1, active)
	assert.Equal(t, 1, rules[0].ActiveCount)
	override, err = model.GetActiveRouteSwitchOverride(ctx, tokens[0].Id, slot.Id, future)
	require.NoError(t, err)
	require.NotNil(t, override)
	assert.Equal(t, permanent[0].Id, override.RecordId)
	assert.Equal(t, lines[1].Id, override.TargetLineId)

	require.NoError(t, model.RestoreRouteSwitch(ctx, permanent[0].Id, future))
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)
	require.NoError(t, model.DB.Where("token_id = ?", tokens[0].Id).Delete(&model.ApiKeyRouteOverride{}).Error)

	config.ChannelId = 0
	config.SourceLineId = lines[0].Id
	config.RestoreMinutes = 0
	config.LockOnSwitch = true
	require.NoError(t, service.ValidateRouteSwitchRule(ctx, &config))
	_, err = model.SaveRouteSwitchRule(ctx, ruleId, config)
	require.NoError(t, err)
	service.InvalidateRouteSwitchRules()

	attempt := service.RouteSwitchAttempt{
		TokenId: tokens[0].Id, ChannelId: channels[0].Id, ChannelName: channels[0].Name,
		RouteSlotId: slot.Id, RouteLineId: lines[1].Id, RouteLine: lines[1].Name,
		RequestId: "shared-channel-wrong-line", ModelName: "gpt-5", RequestPath: path,
	}
	beforeLock := relayContext(tokens[0].Id)
	requireChannel(beforeLock, channels[0].Id, lines[0].Id)
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, attempt))
	attempt.RouteLineId, attempt.RouteLine = lines[0].Id, lines[0].Name
	attempt.RequestId = "line-first-channel"
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, attempt))
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)
	attempt.ChannelId, attempt.ChannelName = channels[1].Id, channels[1].Name
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, attempt))
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)
	attempt.RequestId = "line-second-channel"
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, attempt))
	requireChannel(beforeLock, channels[0].Id, lines[0].Id)

	lockedContext := relayContext(tokens[0].Id)
	requireChannel(lockedContext, channels[0].Id, lines[1].Id)
	requireChannel(relayContext(tokens[1].Id), channels[0].Id, lines[0].Id)
	lockedInfo := prepareCharge(lockedContext, "gpt-5", 300_000)
	assert.Equal(t, lines[1].Id, lockedInfo.PriceData.RouteLineId)
	settleCharge(lockedContext, lockedInfo, 300_000, 1_000_000)
	_, selection, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: relayContext(tokens[0].Id), ModelName: "gpt-other", RequestPath: path,
	})
	require.NoError(t, err)
	require.True(t, matched)
	require.NotNil(t, selection)
	assert.Equal(t, lines[2].Id, selection.Line.Id)

	editedToken, err := model.GetTokenByIds(tokens[0].Id, user.Id)
	require.NoError(t, err)
	require.NoError(t, enrichTokensWithRouteStrategies([]*model.Token{editedToken}))
	require.Len(t, editedToken.EffectiveRouteLines, 2)
	assert.True(t, editedToken.EffectiveRouteLines[0].IsLocked)
	require.NotNil(t, editedToken.EffectiveRouteLines[0].RouteLine)
	assert.Equal(t, lines[1].Id, editedToken.EffectiveRouteLines[0].RouteLine.Id)
	assert.False(t, editedToken.EffectiveRouteLines[1].IsLocked)

	alternate := model.RouteLine{Name: "Alternate", Code: "alternate-switch-test", Enabled: true, Visible: true, SlotId: &slot.Id}
	require.NoError(t, model.DB.Create(&alternate).Error)
	tokenEndpoint := gin.New()
	tokenEndpoint.PUT("/", func(c *gin.Context) {
		c.Set("id", user.Id)
		UpdateToken(c)
	})
	body, err = common.Marshal(tokenSaveRequest{
		Id: editedToken.Id, Name: editedToken.Name, RemainQuota: editedToken.RemainQuota,
		RouteOverrides: &[]tokenRouteOverrideRequest{{RouteSlotId: slot.Id, RouteLineId: alternate.Id}},
	})
	require.NoError(t, err)
	response = httptest.NewRecorder()
	tokenEndpoint.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(body)))
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	assert.False(t, result.Success)
	assert.Contains(t, result.Message, "锁定")

	require.NoError(t, editedToken.UpdateWithRouteOverrides([]model.ApiKeyRouteOverrideInput{
		{RouteSlotId: otherSlot.Id, RouteLineId: lines[2].Id},
	}))
	preferences, err = model.ListTokenRouteOverridesByTokenIds([]int{tokens[0].Id})
	require.NoError(t, err)
	require.Len(t, preferences, 1)
	assert.Equal(t, lines[2].Id, preferences[0].RouteLineId)

	require.NoError(t, model.DB.Model(&channels[0]).Update("status", common.ChannelStatusManuallyDisabled).Error)
	requireChannel(relayContext(tokens[0].Id), channels[1].Id, lines[1].Id)
	require.NoError(t, model.DB.Model(&lines[0]).Update("enabled", false).Error)
	requireChannel(relayContext(tokens[0].Id), channels[1].Id, lines[1].Id)
	_, _, matched, err = service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: relayContext(tokens[1].Id), ModelName: "gpt-5", RequestPath: path,
	})
	require.NoError(t, err)
	assert.False(t, matched)

	require.NoError(t, model.DB.Model(&lines[1]).Update("enabled", false).Error)
	_, _, matched, err = service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: relayContext(tokens[0].Id), ModelName: "gpt-5", RequestPath: path,
	})
	require.ErrorContains(t, err, "锁定")
	assert.True(t, matched)
	require.NoError(t, model.DB.Model(&channels[0]).Update("status", common.ChannelStatusEnabled).Error)
	require.NoError(t, model.DB.Model(&lines[0]).Update("enabled", true).Error)
	require.NoError(t, model.DB.Model(&lines[1]).Update("enabled", true).Error)

	// Cleaning up the retired default source line (removing its bindings and model prices)
	// must NOT break the active lock on tokens[0], while still leaving unlocked tokens and
	// unrelated models unaffected.
	require.NoError(t, model.DB.Where("route_line_id = ?", lines[0].Id).Delete(&model.ChannelRouteBinding{}).Error)
	require.NoError(t, model.DB.Where("route_line_id = ?", lines[0].Id).Delete(&model.RouteLineModelPrice{}).Error)
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[1].Id)
	_, _, matched, err = service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: relayContext(tokens[1].Id), ModelName: "gpt-5", RequestPath: path,
	})
	require.NoError(t, err)
	assert.False(t, matched)
	_, _, matched, err = service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: relayContext(tokens[0].Id), ModelName: "gpt-unrelated", RequestPath: path,
	})
	require.NoError(t, err)
	assert.False(t, matched)
	// Restore lines[0] binding and price for subsequent restore assertions
	require.NoError(t, model.DB.Create(&model.ChannelRouteBinding{
		RouteLineId: lines[0].Id, ChannelId: channels[0].Id, Enabled: true, Weight: 1,
	}).Error)
	require.NoError(t, model.DB.Create(&model.RouteLineModelPrice{
		RouteLineId: lines[0].Id, ModelName: "gpt-5", BillingMode: model.RouteLineBillingModePerRequest, PerRequestPrice: &originalPrice, Enabled: true,
	}).Error)

	lockedRecords, _, err := model.ListRouteSwitchRecords(ctx, model.RouteSwitchActive, 0, 20, future)
	require.NoError(t, err)
	require.Len(t, lockedRecords, 1)
	assert.True(t, lockedRecords[0].LockOnSwitch)
	require.NoError(t, model.RestoreRouteSwitch(ctx, lockedRecords[0].Id, future))
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)
	require.NoError(t, editedToken.UpdateWithRouteOverrides([]model.ApiKeyRouteOverrideInput{
		{RouteSlotId: slot.Id, RouteLineId: alternate.Id},
	}))

	config.RestoreMinutes = 1
	_, err = model.SaveRouteSwitchRule(ctx, ruleId, config)
	require.NoError(t, err)
	timedRule, err := model.GetRouteSwitchRule(ctx, ruleId)
	require.NoError(t, err)
	require.NoError(t, model.RecordRouteSwitchHit(ctx, timedRule, model.RouteSwitchRecord{
		RuleId: ruleId, TokenId: tokens[0].Id, Status: model.RouteSwitchActive,
	}, now-120))
	require.NoError(t, editedToken.UpdateWithRouteOverrides(nil))
	requireChannel(relayContext(tokens[0].Id), channels[0].Id, lines[0].Id)
}

func TestRouteSwitchRespectsLockedTokens(t *testing.T) {
	ctx := context.Background()
	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMainType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldPath, oldMaster := common.SQLitePath, common.IsMasterNode
	oldRedis := common.RedisEnabled
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMainType, oldLogType)
		common.SQLitePath, common.IsMasterNode = oldPath, oldMaster
		common.RedisEnabled = oldRedis
		service.InvalidateRouteSwitchRules()
	})
	common.SQLitePath = filepath.Join(t.TempDir(), "route-switch-lock.db")
	common.IsMasterNode = false
	common.RedisEnabled = false
	require.NoError(t, model.InitDB())
	sqlDB, err := model.DB.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, model.DB.AutoMigrate(
		&model.User{}, &model.Token{}, &model.Channel{},
		&model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineUserAccess{}, &model.RouteLineModelPrice{}, &model.ChannelRouteBinding{},
		&model.ApiKeyRouteOverride{}, &model.RouteSwitchRule{}, &model.RouteSwitchRecord{}, &model.RouteSwitchOverride{},
	))
	service.InvalidateRouteSwitchRules()

	slotA := model.RouteSlot{Name: "Slot A", Code: "slot-a-lock-test", Enabled: true, Sort: 1}
	slotB := model.RouteSlot{Name: "Slot B", Code: "slot-b-lock-test", Enabled: true, Sort: 2}
	require.NoError(t, model.DB.Create(&slotA).Error)
	require.NoError(t, model.DB.Create(&slotB).Error)

	lines := []model.RouteLine{
		{Name: "A1", Code: "a1-lock-test", Enabled: true, Visible: true, SlotId: &slotA.Id},
		{Name: "A2", Code: "a2-lock-test", Enabled: true, Visible: true, SlotId: &slotA.Id},
		{Name: "A3", Code: "a3-lock-test", Enabled: true, Visible: true, SlotId: &slotA.Id},
		{Name: "B1", Code: "b1-lock-test", Enabled: true, Visible: true, SlotId: &slotB.Id},
		{Name: "B2", Code: "b2-lock-test", Enabled: true, Visible: true, SlotId: &slotB.Id},
	}
	require.NoError(t, model.DB.Create(&lines).Error)
	require.NoError(t, model.DB.Model(&slotA).Update("default_route_line_id", lines[0].Id).Error)
	require.NoError(t, model.DB.Model(&slotB).Update("default_route_line_id", lines[3].Id).Error)

	channels := []model.Channel{
		{Name: "Ch-A1", Key: "k-a1", Type: constant.ChannelTypeOpenAI, Models: "gpt-a", Status: common.ChannelStatusEnabled},
		{Name: "Ch-A2", Key: "k-a2", Type: constant.ChannelTypeOpenAI, Models: "gpt-a", Status: common.ChannelStatusEnabled},
		{Name: "Ch-A3", Key: "k-a3", Type: constant.ChannelTypeOpenAI, Models: "gpt-a", Status: common.ChannelStatusEnabled},
		{Name: "Ch-B1", Key: "k-b1", Type: constant.ChannelTypeOpenAI, Models: "gpt-b", Status: common.ChannelStatusEnabled},
		{Name: "Ch-B2", Key: "k-b2", Type: constant.ChannelTypeOpenAI, Models: "gpt-b", Status: common.ChannelStatusEnabled},
	}
	require.NoError(t, model.DB.Create(&channels).Error)
	require.NoError(t, model.DB.Create(&[]model.ChannelRouteBinding{
		{RouteLineId: lines[0].Id, ChannelId: channels[0].Id, Enabled: true, Weight: 1},
		{RouteLineId: lines[1].Id, ChannelId: channels[1].Id, Enabled: true, Weight: 1},
		{RouteLineId: lines[2].Id, ChannelId: channels[2].Id, Enabled: true, Weight: 1},
		{RouteLineId: lines[3].Id, ChannelId: channels[3].Id, Enabled: true, Weight: 1},
		{RouteLineId: lines[4].Id, ChannelId: channels[4].Id, Enabled: true, Weight: 1},
	}).Error)

	user := model.User{Username: "lock-test-user"}
	require.NoError(t, model.DB.Create(&user).Error)
	tokens := []model.Token{
		{Name: "Admin locked on A", Key: "k-admin-locked", UserId: user.Id, RouteLocked: true, LockedRouteSlotId: &slotA.Id, LockedRouteLineId: &lines[0].Id},
		{Name: "Auto locked token", Key: "k-auto-locked", UserId: user.Id},
		{Name: "Pre-existing stale override", Key: "k-stale-override", UserId: user.Id, RouteLocked: true, LockedRouteSlotId: &slotA.Id, LockedRouteLineId: &lines[0].Id},
	}
	require.NoError(t, model.DB.Create(&tokens).Error)

	// Rule 1: auto-switch on Slot B (B1 -> B2), threshold 1.
	ruleSlotBConfig := model.RouteSwitchRuleConfig{
		Name: "Slot B auto", SourceLineId: lines[3].Id,
		RequestType: model.RouteSwitchAll, WindowSeconds: 60, Threshold: 1,
		RouteSlotId: slotB.Id, TargetLineId: lines[4].Id,
		Mode: model.RouteSwitchAuto, RestoreMinutes: 0, Enabled: true,
	}
	require.NoError(t, service.ValidateRouteSwitchRule(ctx, &ruleSlotBConfig))
	ruleSlotBId, err := model.SaveRouteSwitchRule(ctx, 0, ruleSlotBConfig)
	require.NoError(t, err)

	// Rule 2: observe-only on Slot A (A1 -> A2), threshold 1.
	ruleObserveAConfig := model.RouteSwitchRuleConfig{
		Name: "Slot A observe", SourceLineId: lines[0].Id,
		RequestType: model.RouteSwitchAll, WindowSeconds: 60, Threshold: 1,
		RouteSlotId: slotA.Id, TargetLineId: lines[1].Id,
		Mode: model.RouteSwitchObserve, RestoreMinutes: 15, Enabled: true,
	}
	require.NoError(t, service.ValidateRouteSwitchRule(ctx, &ruleObserveAConfig))
	ruleObserveAId, err := model.SaveRouteSwitchRule(ctx, 0, ruleObserveAConfig)
	require.NoError(t, err)

	// Rule 3: auto-switch with LockOnSwitch on Slot A (A1 -> A2), threshold 1.
	ruleAutoLockA1Config := model.RouteSwitchRuleConfig{
		Name: "Slot A auto lock A1->A2", SourceLineId: lines[0].Id,
		RequestType: model.RouteSwitchAll, WindowSeconds: 60, Threshold: 1,
		RouteSlotId: slotA.Id, TargetLineId: lines[1].Id,
		Mode: model.RouteSwitchAuto, RestoreMinutes: 0, LockOnSwitch: true, Enabled: true,
	}
	require.NoError(t, service.ValidateRouteSwitchRule(ctx, &ruleAutoLockA1Config))
	ruleAutoLockA1Id, err := model.SaveRouteSwitchRule(ctx, 0, ruleAutoLockA1Config)
	require.NoError(t, err)

	// Rule 4: secondary auto-switch on Slot A (A2 -> A3), threshold 1.
	ruleAutoA2ToA3Config := model.RouteSwitchRuleConfig{
		Name: "Slot A auto A2->A3", SourceLineId: lines[1].Id,
		RequestType: model.RouteSwitchAll, WindowSeconds: 60, Threshold: 1,
		RouteSlotId: slotA.Id, TargetLineId: lines[2].Id,
		Mode: model.RouteSwitchAuto, RestoreMinutes: 0, Enabled: true,
	}
	require.NoError(t, service.ValidateRouteSwitchRule(ctx, &ruleAutoA2ToA3Config))
	ruleAutoA2ToA3Id, err := model.SaveRouteSwitchRule(ctx, 0, ruleAutoA2ToA3Config)
	require.NoError(t, err)
	service.InvalidateRouteSwitchRules()

	path := "/v1/chat/completions"
	relayContext := func(tokenId int) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, path, nil)
		common.SetContextKey(c, constant.ContextKeyTokenId, tokenId)
		return c
	}
	requireLine := func(tokenId int, modelName string, expectedLineId int) {
		t.Helper()
		_, selection, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
			Ctx: relayContext(tokenId), ModelName: modelName, RequestPath: path,
		})
		require.NoError(t, err)
		require.True(t, matched)
		require.NotNil(t, selection)
		assert.Equal(t, expectedLineId, selection.Line.Id)
	}

	// 1. Admin-locked token (locked on Slot A) must NOT switch even on Slot B,
	// and must keep a skipped(locked) record.
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, service.RouteSwitchAttempt{
		TokenId: tokens[0].Id, ChannelId: channels[3].Id, ChannelName: channels[3].Name,
		RouteSlotId: slotB.Id, RouteLineId: lines[3].Id, RouteLine: lines[3].Name,
		RequestId: "admin-locked-slot-b", ModelName: "gpt-b", RequestPath: path,
	}))
	requireLine(tokens[0].Id, "gpt-b", lines[3].Id)
	var rec model.RouteSwitchRecord
	require.NoError(t, model.DB.Where("rule_id = ? AND token_id = ?", ruleSlotBId, tokens[0].Id).Take(&rec).Error)
	assert.Equal(t, model.RouteSwitchSkipped, rec.Status)
	assert.Equal(t, "locked", rec.Reason)

	// 2. Admin-locked token hitting an observe-only rule must record skipped(locked),
	// not observed.
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, service.RouteSwitchAttempt{
		TokenId: tokens[0].Id, ChannelId: channels[0].Id, ChannelName: channels[0].Name,
		RouteSlotId: slotA.Id, RouteLineId: lines[0].Id, RouteLine: lines[0].Name,
		RequestId: "admin-locked-observe-a", ModelName: "gpt-a", RequestPath: path,
	}))
	rec = model.RouteSwitchRecord{}
	require.NoError(t, model.DB.Where("rule_id = ? AND token_id = ?", ruleObserveAId, tokens[0].Id).Take(&rec).Error)
	assert.Equal(t, model.RouteSwitchSkipped, rec.Status)
	assert.Equal(t, "locked", rec.Reason)

	// 3. Auto-locked token (Rule 3 locks tokens[1] on Slot A -> A2) must NOT be
	// switched again by Rule 4 (A2 -> A3) and must preserve a skipped(locked) record.
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, service.RouteSwitchAttempt{
		TokenId: tokens[1].Id, ChannelId: channels[0].Id, ChannelName: channels[0].Name,
		RouteSlotId: slotA.Id, RouteLineId: lines[0].Id, RouteLine: lines[0].Name,
		RequestId: "auto-lock-trigger", ModelName: "gpt-a", RequestPath: path,
	}))
	requireLine(tokens[1].Id, "gpt-a", lines[1].Id)
	rec = model.RouteSwitchRecord{}
	require.NoError(t, model.DB.Where("rule_id = ? AND token_id = ?", ruleAutoLockA1Id, tokens[1].Id).Take(&rec).Error)
	assert.Equal(t, model.RouteSwitchActive, rec.Status)

	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, service.RouteSwitchAttempt{
		TokenId: tokens[1].Id, ChannelId: channels[1].Id, ChannelName: channels[1].Name,
		RouteSlotId: slotA.Id, RouteLineId: lines[1].Id, RouteLine: lines[1].Name,
		RequestId: "auto-lock-blocked-second-rule", ModelName: "gpt-a", RequestPath: path,
	}))
	requireLine(tokens[1].Id, "gpt-a", lines[1].Id)
	rec = model.RouteSwitchRecord{}
	require.NoError(t, model.DB.Where("rule_id = ? AND token_id = ?", ruleAutoA2ToA3Id, tokens[1].Id).Take(&rec).Error)
	assert.Equal(t, model.RouteSwitchSkipped, rec.Status)
	assert.Equal(t, "locked", rec.Reason)

	// Also auto-switch tokens[1] on Slot B so it has active overrides on both slots.
	require.NoError(t, service.TrackRouteSwitchAttempt(ctx, service.RouteSwitchAttempt{
		TokenId: tokens[1].Id, ChannelId: channels[3].Id, ChannelName: channels[3].Name,
		RouteSlotId: slotB.Id, RouteLineId: lines[3].Id, RouteLine: lines[3].Name,
		RequestId: "auto-switch-slot-b", ModelName: "gpt-b", RequestPath: path,
	}))
	requireLine(tokens[1].Id, "gpt-b", lines[4].Id)

	// 4. Admin manually locking tokens[1] on Slot A clears all active auto-switch
	// overrides/records across slots and unlocking later must NOT resurrect them.
	updated, err := model.BatchSetTokenRouteLock(user.Id, []int{tokens[1].Id}, slotA.Id, lines[0].Id, true)
	require.NoError(t, err)
	assert.Equal(t, 1, updated)
	now := common.GetTimestamp()
	overrideA, err := model.GetActiveRouteSwitchOverride(ctx, tokens[1].Id, slotA.Id, now)
	require.NoError(t, err)
	assert.Nil(t, overrideA)
	overrideB, err := model.GetActiveRouteSwitchOverride(ctx, tokens[1].Id, slotB.Id, now)
	require.NoError(t, err)
	assert.Nil(t, overrideB)
	locks, err := model.ListActiveRouteSwitchLocks([]int{tokens[1].Id})
	require.NoError(t, err)
	assert.Empty(t, locks)
	activeRecords, totalActive, err := model.ListRouteSwitchRecords(ctx, model.RouteSwitchActive, 0, 20, now)
	require.NoError(t, err)
	assert.Empty(t, activeRecords)
	assert.Zero(t, totalActive)
	requireLine(tokens[1].Id, "gpt-a", lines[0].Id)
	requireLine(tokens[1].Id, "gpt-b", lines[3].Id)

	updated, err = model.BatchSetTokenRouteLock(user.Id, []int{tokens[1].Id}, slotA.Id, 0, false)
	require.NoError(t, err)
	assert.Equal(t, 1, updated)
	requireLine(tokens[1].Id, "gpt-a", lines[0].Id)
	requireLine(tokens[1].Id, "gpt-b", lines[3].Id)

	// 5. Even if a pre-existing stale override existed on Slot B for an already
	// admin-locked token (locked on Slot A), it must stay ignored while locked
	// and be cleaned up when unlocked.
	require.NoError(t, model.DB.Create(&model.RouteSwitchOverride{
		TokenId: tokens[2].Id, RouteSlotId: slotB.Id, TargetLineId: lines[4].Id,
		ExpiresAt: -1, LockOnSwitch: true,
	}).Error)
	overrideStale, err := model.GetActiveRouteSwitchOverride(ctx, tokens[2].Id, slotB.Id, now)
	require.NoError(t, err)
	assert.Nil(t, overrideStale)
	staleLocks, err := model.ListActiveRouteSwitchLocks([]int{tokens[2].Id})
	require.NoError(t, err)
	assert.Empty(t, staleLocks)
	requireLine(tokens[2].Id, "gpt-b", lines[3].Id)

	updated, err = model.BatchSetTokenRouteLock(user.Id, []int{tokens[2].Id}, slotA.Id, 0, false)
	require.NoError(t, err)
	assert.Equal(t, 1, updated)
	requireLine(tokens[2].Id, "gpt-b", lines[3].Id)
}
