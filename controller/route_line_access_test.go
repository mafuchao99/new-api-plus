package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRouteLineAccessTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)

	oldDB := model.DB
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Token{},
		&model.Channel{},
		&model.RouteSlot{},
		&model.RouteLine{},
		&model.RouteLineUserAccess{},
		&model.RouteLineModelPrice{},
		&model.ChannelRouteBinding{},
		&model.ApiKeyRouteOverride{},
		&model.RouteSwitchRule{},
		&model.RouteSwitchOverride{},
		&model.RouteSwitchRecord{},
	))
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
		common.RedisEnabled = oldRedis
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func TestExclusiveSingleSlotRouteLineVisibilityAndRelayProtection(t *testing.T) {
	db := setupRouteLineAccessTestDB(t)

	admin := model.User{Username: "admin-u", DisplayName: "Admin", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, Group: "default", AffCode: "aff-admin-u"}
	vip := model.User{Username: "vip-u", DisplayName: "VIP", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AffCode: "aff-vip-u"}
	other := model.User{Username: "other-u", DisplayName: "Other", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AffCode: "aff-other-u"}
	require.NoError(t, db.Create(&admin).Error)
	require.NoError(t, db.Create(&vip).Error)
	require.NoError(t, db.Create(&other).Error)

	adminToken := model.Token{UserId: admin.Id, Name: "admin-key", Key: "admin-key-1", Status: common.TokenStatusEnabled}
	vipToken := model.Token{UserId: vip.Id, Name: "vip-key", Key: "vip-key-1", Status: common.TokenStatusEnabled}
	otherToken := model.Token{UserId: other.Id, Name: "other-key", Key: "other-key-1", Status: common.TokenStatusEnabled}
	require.NoError(t, db.Create(&adminToken).Error)
	require.NoError(t, db.Create(&vipToken).Error)
	require.NoError(t, db.Create(&otherToken).Error)

	vipChannel := model.Channel{Name: "VIP Upstream", Key: "sk-vip", Type: constant.ChannelTypeOpenAI, Models: "vip-only-model", Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(&vipChannel).Error)

	slot := model.RouteSlot{Code: "vip-slot", Name: "VIP Slot", Enabled: true, Sort: 1}
	require.NoError(t, db.Create(&slot).Error)

	vipLine := model.RouteLine{
		SlotId:     &slot.Id,
		Code:       "vip-line",
		Name:       "Secret VIP Line",
		AccessMode: model.RouteLineAccessModeExclusive,
		Visible:    true,
		Enabled:    true,
	}
	require.NoError(t, db.Create(&vipLine).Error)
	require.NoError(t, db.Model(&slot).Update("default_route_line_id", vipLine.Id).Error)
	require.NoError(t, db.Create(&model.ChannelRouteBinding{
		RouteLineId: vipLine.Id, ChannelId: vipChannel.Id, Enabled: true, Priority: 10, Weight: 100,
	}).Error)

	// Grant access only to vip user
	mode, err := model.SaveRouteLineUserAccess(vipLine.Id, nil, []int{vip.Id})
	require.NoError(t, err)
	assert.Equal(t, model.RouteLineAccessModeExclusive, mode)

	// 1. Token route options: admin and vip see the slot + line; other sees nothing (whole slot hidden).
	getOptions := func(userId int, role int) ([]routeSlotDTO, []routeLineDTO) {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/token/route-options", nil)
		c.Set("id", userId)
		c.Set("role", role)
		GetTokenRouteOptions(c)
		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				Slots []routeSlotDTO `json:"slots"`
				Lines []routeLineDTO `json:"lines"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &resp))
		require.True(t, resp.Success)
		return resp.Data.Slots, resp.Data.Lines
	}

	adminSlots, adminLines := getOptions(admin.Id, admin.Role)
	require.Len(t, adminSlots, 1)
	require.Len(t, adminLines, 1)
	require.NotNil(t, adminSlots[0].DefaultRouteLineId)
	assert.Equal(t, vipLine.Id, *adminSlots[0].DefaultRouteLineId)

	vipSlots, vipLines := getOptions(vip.Id, vip.Role)
	require.Len(t, vipSlots, 1)
	require.Len(t, vipLines, 1)

	otherSlots, otherLines := getOptions(other.Id, other.Role)
	assert.Empty(t, otherSlots)
	assert.Empty(t, otherLines)

	// 2. Token effective route lines: other user's token hides the exclusive slot completely.
	tokens := []*model.Token{&adminToken, &vipToken, &otherToken}
	require.NoError(t, enrichTokensWithRouteStrategies(tokens))
	require.Len(t, adminToken.EffectiveRouteLines, 1)
	require.NotNil(t, adminToken.EffectiveRouteLines[0].RouteLine)
	require.Len(t, vipToken.EffectiveRouteLines, 1)
	require.NotNil(t, vipToken.EffectiveRouteLines[0].RouteLine)
	assert.Empty(t, otherToken.EffectiveRouteLines)

	// 3. Route pricing response: guest and other user do not see the exclusive line or category.
	loadedLines, err := model.ListRouteLines()
	require.NoError(t, err)
	pricings := []model.Pricing{{ModelName: "vip-only-model", ModelRatio: 1}}
	guestResp := buildRoutePricingResponseWithAccess(pricings, nil, loadedLines, nil, model.RouteLineAccessActor{}, nil)
	assert.Empty(t, guestResp.Routes)
	assert.Empty(t, guestResp.Categories)

	vipAccess, err := model.GetUserRouteLineAccessSnapshots(vip.Id, nil)
	require.NoError(t, err)
	vipResp := buildRoutePricingResponseWithAccess(pricings, nil, loadedLines, nil, model.RouteLineAccessActor{UserId: vip.Id}, vipAccess)
	require.Len(t, vipResp.Routes, 1)
	assert.Equal(t, vipLine.Name, vipResp.Routes[0].Name)

	adminResp := buildRoutePricingResponseWithAccess(pricings, nil, loadedLines, nil, model.RouteLineAccessActor{UserId: admin.Id, IsAdmin: true}, nil)
	require.Len(t, adminResp.Routes, 1)

	// 4. Relay selection: admin & vip succeed; other user is blocked (matched=true, err!=nil) and line name is not leaked.
	callRelay := func(tok model.Token, modelName string) (*model.Channel, bool, error) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		common.SetContextKey(c, constant.ContextKeyTokenId, tok.Id)
		common.SetContextKey(c, constant.ContextKeyUserId, tok.UserId)
		ch, _, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
			Ctx:         c,
			ModelName:   modelName,
			RequestPath: "/v1/chat/completions",
			IsStream:    true,
			Retry:       common.GetPointer(0),
		})
		return ch, matched, err
	}

	ch, matched, err := callRelay(adminToken, "vip-only-model")
	require.NoError(t, err)
	require.True(t, matched)
	assert.Equal(t, vipChannel.Id, ch.Id)

	ch, matched, err = callRelay(vipToken, "vip-only-model")
	require.NoError(t, err)
	require.True(t, matched)
	assert.Equal(t, vipChannel.Id, ch.Id)

	ch, matched, err = callRelay(otherToken, "vip-only-model")
	assert.Nil(t, ch)
	assert.True(t, matched, "unauthorized user must be intercepted instead of falling back to legacy channel pool")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), vipLine.Name)

	// 5. Even if the slot has NO default line configured, unauthorized user still cannot bypass to legacy pool.
	require.NoError(t, db.Model(&slot).Update("default_route_line_id", nil).Error)
	ch, matched, err = callRelay(otherToken, "vip-only-model")
	assert.Nil(t, ch)
	assert.True(t, matched)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), vipLine.Name)

	// 6. Revoking VIP's access after VIP had explicitly overridden the token triggers Scheme A error (no fallback).
	require.NoError(t, db.Create(&model.ApiKeyRouteOverride{
		TokenId: vipToken.Id, RouteSlotId: slot.Id, RouteLineId: vipLine.Id,
	}).Error)
	_, err = model.SaveRouteLineUserAccess(vipLine.Id, nil, []int{})
	require.NoError(t, err)

	ch, matched, err = callRelay(vipToken, "vip-only-model")
	assert.Nil(t, ch)
	assert.True(t, matched)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "无权使用所选线路")
}

func TestPublicLineDenyAndCoexistingExclusivePublicSlots(t *testing.T) {
	db := setupRouteLineAccessTestDB(t)

	vip := model.User{Username: "vip-co", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "aff-vip-co"}
	normal := model.User{Username: "norm-co", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "aff-norm-co"}
	denied := model.User{Username: "deny-co", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "aff-deny-co"}
	require.NoError(t, db.Create(&vip).Error)
	require.NoError(t, db.Create(&normal).Error)
	require.NoError(t, db.Create(&denied).Error)

	vipToken := model.Token{UserId: vip.Id, Name: "vip-t", Key: "vip-t-key", Status: common.TokenStatusEnabled}
	normalToken := model.Token{UserId: normal.Id, Name: "norm-t", Key: "norm-t-key", Status: common.TokenStatusEnabled}
	deniedToken := model.Token{UserId: denied.Id, Name: "deny-t", Key: "deny-t-key", Status: common.TokenStatusEnabled}
	require.NoError(t, db.Create(&vipToken).Error)
	require.NoError(t, db.Create(&normalToken).Error)
	require.NoError(t, db.Create(&deniedToken).Error)

	chVIP := model.Channel{Name: "VIP Ch", Key: "k1", Type: constant.ChannelTypeOpenAI, Models: "shared-gpt", Status: common.ChannelStatusEnabled}
	chPubDefault := model.Channel{Name: "Pub Def Ch", Key: "k2", Type: constant.ChannelTypeOpenAI, Models: "shared-gpt", Status: common.ChannelStatusEnabled}
	chPubAlt := model.Channel{Name: "Pub Alt Ch", Key: "k3", Type: constant.ChannelTypeOpenAI, Models: "shared-gpt", Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(&chVIP).Error)
	require.NoError(t, db.Create(&chPubDefault).Error)
	require.NoError(t, db.Create(&chPubAlt).Error)

	slotVIP := model.RouteSlot{Code: "s-vip", Name: "VIP Slot", Enabled: true, Sort: 1}
	slotPub := model.RouteSlot{Code: "s-pub", Name: "Public Slot", Enabled: true, Sort: 10}
	require.NoError(t, db.Create(&slotVIP).Error)
	require.NoError(t, db.Create(&slotPub).Error)

	lineVIP := model.RouteLine{SlotId: &slotVIP.Id, Code: "l-vip", Name: "VIP Line", AccessMode: model.RouteLineAccessModeExclusive, Visible: true, Enabled: true}
	linePubDef := model.RouteLine{SlotId: &slotPub.Id, Code: "l-pub-def", Name: "Public Default", AccessMode: model.RouteLineAccessModePublic, Visible: true, Enabled: true}
	linePubAlt := model.RouteLine{SlotId: &slotPub.Id, Code: "l-pub-alt", Name: "Public Alt", AccessMode: model.RouteLineAccessModePublic, Visible: true, Enabled: true}
	require.NoError(t, db.Create(&lineVIP).Error)
	require.NoError(t, db.Create(&linePubDef).Error)
	require.NoError(t, db.Create(&linePubAlt).Error)
	require.NoError(t, db.Model(&slotVIP).Update("default_route_line_id", lineVIP.Id).Error)
	require.NoError(t, db.Model(&slotPub).Update("default_route_line_id", linePubDef.Id).Error)

	require.NoError(t, db.Create(&model.ChannelRouteBinding{RouteLineId: lineVIP.Id, ChannelId: chVIP.Id, Enabled: true, Priority: 10, Weight: 100}).Error)
	require.NoError(t, db.Create(&model.ChannelRouteBinding{RouteLineId: linePubDef.Id, ChannelId: chPubDefault.Id, Enabled: true, Priority: 10, Weight: 100}).Error)
	require.NoError(t, db.Create(&model.ChannelRouteBinding{RouteLineId: linePubAlt.Id, ChannelId: chPubAlt.Id, Enabled: true, Priority: 10, Weight: 100}).Error)

	_, err := model.SaveRouteLineUserAccess(lineVIP.Id, nil, []int{vip.Id})
	require.NoError(t, err)
	_, err = model.SaveRouteLineUserAccess(linePubDef.Id, nil, []int{denied.Id})
	require.NoError(t, err)

	callRelay := func(tok model.Token) (*model.Channel, bool, error) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		common.SetContextKey(c, constant.ContextKeyTokenId, tok.Id)
		common.SetContextKey(c, constant.ContextKeyUserId, tok.UserId)
		ch, _, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
			Ctx: c, ModelName: "shared-gpt", RequestPath: "/v1/chat/completions", IsStream: true, Retry: common.GetPointer(0),
		})
		return ch, matched, err
	}

	// VIP hits VIP slot (sort=1); normal user skips VIP slot and hits Public slot seamlessly.
	ch, matched, err := callRelay(vipToken)
	require.NoError(t, err)
	require.True(t, matched)
	assert.Equal(t, chVIP.Id, ch.Id)

	ch, matched, err = callRelay(normalToken)
	require.NoError(t, err)
	require.True(t, matched)
	assert.Equal(t, chPubDefault.Id, ch.Id)

	// Denied user sees Public Slot (because linePubAlt is visible), but DefaultRouteLineId is cleared.
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/token/route-options", nil)
	c.Set("id", denied.Id)
	c.Set("role", denied.Role)
	GetTokenRouteOptions(c)
	var optResp struct {
		Success bool `json:"success"`
		Data    struct {
			Slots []routeSlotDTO `json:"slots"`
			Lines []routeLineDTO `json:"lines"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &optResp))
	require.True(t, optResp.Success)
	require.Len(t, optResp.Data.Slots, 1)
	assert.Equal(t, slotPub.Id, optResp.Data.Slots[0].Id)
	assert.Nil(t, optResp.Data.Slots[0].DefaultRouteLineId)
	require.Len(t, optResp.Data.Lines, 1)
	assert.Equal(t, linePubAlt.Id, optResp.Data.Lines[0].Id)

	// Denied user without override is blocked on default line instead of leaking to legacy pool.
	ch, matched, err = callRelay(deniedToken)
	assert.Nil(t, ch)
	assert.True(t, matched)
	require.Error(t, err)

	// Once denied user selects linePubAlt, requests succeed on linePubAlt.
	require.NoError(t, db.Create(&model.ApiKeyRouteOverride{
		TokenId: deniedToken.Id, RouteSlotId: slotPub.Id, RouteLineId: linePubAlt.Id,
	}).Error)
	ch, matched, err = callRelay(deniedToken)
	require.NoError(t, err)
	require.True(t, matched)
	assert.Equal(t, chPubAlt.Id, ch.Id)
}

func TestRouteLineAccessAdminAPIsAndSwitchValidation(t *testing.T) {
	db := setupRouteLineAccessTestDB(t)

	root := model.User{Username: "root-a", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AffCode: "aff-root-a"}
	admin := model.User{Username: "admin-a", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AffCode: "aff-admin-a"}
	user := model.User{Username: "user-a", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "aff-user-a"}
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&admin).Error)
	require.NoError(t, db.Create(&user).Error)

	userToken := model.Token{UserId: user.Id, Name: "u-key", Key: "u-key-1", Status: common.TokenStatusEnabled}
	require.NoError(t, db.Create(&userToken).Error)

	slot := model.RouteSlot{Code: "s-api", Name: "Slot API", Enabled: true}
	require.NoError(t, db.Create(&slot).Error)
	exLine := model.RouteLine{SlotId: &slot.Id, Code: "ex-api", Name: "Exclusive API", AccessMode: model.RouteLineAccessModeExclusive, Visible: true, Enabled: true}
	pubLine := model.RouteLine{SlotId: &slot.Id, Code: "pub-api", Name: "Public API", AccessMode: model.RouteLineAccessModePublic, Visible: true, Enabled: true}
	require.NoError(t, db.Create(&exLine).Error)
	require.NoError(t, db.Create(&pubLine).Error)

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("id", root.Id)
		c.Set("role", root.Role)
		c.Next()
	})
	router.GET("/api/route-lines/", GetRouteLines)
	router.GET("/api/route-lines/:id/access", GetRouteLineAccess)
	router.PUT("/api/route-lines/:id/access", UpdateRouteLineAccess)
	router.GET("/api/user/:id/route-access", AdminGetUserRouteAccess)
	router.PUT("/api/user/:id/route-access", AdminUpdateUserRouteAccess)
	router.POST("/api/token/admin/route-switch", SwitchAdminTokenRoutes)

	// 1. Admin cannot switch user's token to an exclusive line before granting access.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/token/admin/route-switch", bytes.NewBufferString(
		fmt.Sprintf(`{"user_id":%d,"route_slot_id":%d,"route_line_id":%d}`, user.Id, slot.Id, exLine.Id),
	))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	var baseResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &baseResp))
	assert.False(t, baseResp.Success)
	assert.Contains(t, baseResp.Message, "无权使用")

	// 2. Grant exclusive line and deny public line via user route-access API.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/user/%d/route-access", user.Id), bytes.NewBufferString(
		fmt.Sprintf(`{"allowed_route_line_ids":[%d],"denied_route_line_ids":[%d]}`, exLine.Id, pubLine.Id),
	))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	var userAccessResp struct {
		Success bool                     `json:"success"`
		Data    userRouteAccessConfigDTO `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &userAccessResp))
	require.True(t, userAccessResp.Success, rec.Body.String())
	assert.Equal(t, []int{exLine.Id}, userAccessResp.Data.AllowedRouteLineIds)
	assert.Equal(t, []int{pubLine.Id}, userAccessResp.Data.DeniedRouteLineIds)

	// 3. GetRouteLines reflects accurate allowed_user_count and denied_user_count.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/route-lines/", nil))
	var listResp struct {
		Success bool `json:"success"`
		Data    struct {
			Items []routeLineDTO `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &listResp))
	require.True(t, listResp.Success)
	require.Len(t, listResp.Data.Items, 2)
	for _, item := range listResp.Data.Items {
		if item.Id == exLine.Id {
			assert.Equal(t, model.RouteLineAccessModeExclusive, item.AccessMode)
			assert.Equal(t, 1, item.AllowedUserCount)
			assert.Equal(t, 0, item.DeniedUserCount)
		} else if item.Id == pubLine.Id {
			assert.Equal(t, model.RouteLineAccessModePublic, item.AccessMode)
			assert.Equal(t, 0, item.AllowedUserCount)
			assert.Equal(t, 1, item.DeniedUserCount)
		}
	}

	// 4. Now admin switch to exclusive line succeeds.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/token/admin/route-switch", bytes.NewBufferString(
		fmt.Sprintf(`{"user_id":%d,"route_slot_id":%d,"route_line_id":%d}`, user.Id, slot.Id, exLine.Id),
	))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &baseResp))
	assert.True(t, baseResp.Success, rec.Body.String())

	// 5. Denying an admin user is rejected.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/route-lines/%d/access", pubLine.Id), bytes.NewBufferString(
		fmt.Sprintf(`{"user_ids":[%d]}`, admin.Id),
	))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &baseResp))
	assert.False(t, baseResp.Success)

	// 6. Malformed payloads (missing arrays, empty access_mode, non-positive IDs) are rejected without wiping rules.
	for _, tc := range []struct {
		url  string
		body string
	}{
		{fmt.Sprintf("/api/route-lines/%d/access", exLine.Id), `{}`},
		{fmt.Sprintf("/api/route-lines/%d/access", exLine.Id), `{"access_mode":"","user_ids":[]}`},
		{fmt.Sprintf("/api/route-lines/%d/access", exLine.Id), `{"user_ids":[0,-1]}`},
		{fmt.Sprintf("/api/user/%d/route-access", user.Id), `{}`},
		{fmt.Sprintf("/api/user/%d/route-access", user.Id), `{"allowed_route_line_ids":[]}`},
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPut, tc.url, bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &baseResp))
		assert.False(t, baseResp.Success, "expected rejection for %s %s", tc.url, tc.body)
	}
	profile, err := model.GetUserRouteAccessProfile(user.Id)
	require.NoError(t, err)
	assert.Equal(t, []int{exLine.Id}, profile.AllowedRouteLineIds, "malformed requests must not clear existing grants")
	assert.Equal(t, []int{pubLine.Id}, profile.DeniedRouteLineIds, "malformed requests must not clear existing denies")
}

func TestRouteLineAccessSecurityAndRetryConsistency(t *testing.T) {
	db := setupRouteLineAccessTestDB(t)

	vip := model.User{Username: "vip-sec", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "aff-vip-sec"}
	other := model.User{Username: "other-sec", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "aff-other-sec"}
	require.NoError(t, db.Create(&vip).Error)
	require.NoError(t, db.Create(&other).Error)

	vipToken := model.Token{UserId: vip.Id, Name: "vip-sec-key", Key: "vip-sec-key-1", Status: common.TokenStatusEnabled}
	otherToken := model.Token{UserId: other.Id, Name: "other-sec-key", Key: "other-sec-key-1", Status: common.TokenStatusEnabled}
	require.NoError(t, db.Create(&vipToken).Error)
	require.NoError(t, db.Create(&otherToken).Error)

	chStd := model.Channel{Name: "Std Ch", Key: "k-std", Type: constant.ChannelTypeOpenAI, Models: "model-a", Status: common.ChannelStatusEnabled}
	chPrem := model.Channel{Name: "Prem Ch", Key: "k-prem", Type: constant.ChannelTypeOpenAI, Models: "model-b,shared-retry", Status: common.ChannelStatusEnabled}
	chPubShared := model.Channel{Name: "Pub Shared Ch", Key: "k-pub-shared", Type: constant.ChannelTypeOpenAI, Models: "shared-retry", Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(&chStd).Error)
	require.NoError(t, db.Create(&chPrem).Error)
	require.NoError(t, db.Create(&chPubShared).Error)

	// Mixed slot: public default serves model-a, exclusive sibling serves model-b & shared-retry.
	mixedSlot := model.RouteSlot{Code: "mixed", Name: "Mixed Slot", Enabled: true, Sort: 1}
	pubSlot := model.RouteSlot{Code: "pub-fallback", Name: "Public Slot", Enabled: true, Sort: 10}
	require.NoError(t, db.Create(&mixedSlot).Error)
	require.NoError(t, db.Create(&pubSlot).Error)

	stdLine := model.RouteLine{SlotId: &mixedSlot.Id, Code: "std", Name: "Standard", AccessMode: model.RouteLineAccessModePublic, Visible: true, Enabled: true}
	premLine := model.RouteLine{SlotId: &mixedSlot.Id, Code: "prem", Name: "Premium", AccessMode: model.RouteLineAccessModeExclusive, Visible: true, Enabled: true}
	pubSharedLine := model.RouteLine{SlotId: &pubSlot.Id, Code: "pub-shared", Name: "Public Shared", AccessMode: model.RouteLineAccessModePublic, Visible: true, Enabled: true}
	require.NoError(t, db.Create(&stdLine).Error)
	require.NoError(t, db.Create(&premLine).Error)
	require.NoError(t, db.Create(&pubSharedLine).Error)
	require.NoError(t, db.Model(&mixedSlot).Update("default_route_line_id", stdLine.Id).Error)
	require.NoError(t, db.Model(&pubSlot).Update("default_route_line_id", pubSharedLine.Id).Error)

	require.NoError(t, db.Create(&model.ChannelRouteBinding{RouteLineId: stdLine.Id, ChannelId: chStd.Id, Enabled: true, Priority: 10, Weight: 100}).Error)
	require.NoError(t, db.Create(&model.ChannelRouteBinding{RouteLineId: premLine.Id, ChannelId: chPrem.Id, Enabled: true, Priority: 10, Weight: 100}).Error)
	require.NoError(t, db.Create(&model.ChannelRouteBinding{RouteLineId: pubSharedLine.Id, ChannelId: chPubShared.Id, Enabled: true, Priority: 10, Weight: 100}).Error)

	// H2: Unauthorized user requesting model-b (owned by non-default exclusive sibling) must NOT fall through to legacy pool.
	cH2, _ := gin.CreateTestContext(httptest.NewRecorder())
	cH2.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(cH2, constant.ContextKeyTokenId, otherToken.Id)
	common.SetContextKey(cH2, constant.ContextKeyUserId, other.Id)
	ch, _, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: cH2, ModelName: "model-b", RequestPath: "/v1/chat/completions", IsStream: true, Retry: common.GetPointer(0),
	})
	assert.Nil(t, ch)
	assert.True(t, matched)
	require.Error(t, err)

	// H1: Playground request (tokenId = 0, userId > 0) must also enforce route access control.
	cPG, _ := gin.CreateTestContext(httptest.NewRecorder())
	cPG.Request = httptest.NewRequest(http.MethodPost, "/pg/chat/completions", nil)
	common.SetContextKey(cPG, constant.ContextKeyUserId, other.Id)
	ch, _, matched, err = service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: cPG, ModelName: "model-b", RequestPath: "/pg/chat/completions", IsStream: true, Retry: common.GetPointer(0),
	})
	assert.Nil(t, ch)
	assert.True(t, matched)
	require.Error(t, err)

	// H3: Retry must pin initial billing line and abort if access is revoked mid-request instead of drifting to another line.
	_, err = model.SaveRouteLineUserAccess(premLine.Id, nil, []int{vip.Id})
	require.NoError(t, err)
	require.NoError(t, db.Create(&model.ApiKeyRouteOverride{
		TokenId: vipToken.Id, RouteSlotId: mixedSlot.Id, RouteLineId: premLine.Id,
	}).Error)

	cRetry, _ := gin.CreateTestContext(httptest.NewRecorder())
	cRetry.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	common.SetContextKey(cRetry, constant.ContextKeyTokenId, vipToken.Id)
	common.SetContextKey(cRetry, constant.ContextKeyUserId, vip.Id)
	ch0, sel0, matched0, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: cRetry, ModelName: "shared-retry", RequestPath: "/v1/chat/completions", IsStream: true, Retry: common.GetPointer(0),
	})
	require.NoError(t, err)
	require.True(t, matched0)
	assert.Equal(t, chPrem.Id, ch0.Id)
	assert.Equal(t, premLine.Id, sel0.Line.Id)

	// Revoke VIP's access before retry attempt 1; retry must fail instead of silently billing pubSharedLine.
	_, err = model.SaveRouteLineUserAccess(premLine.Id, nil, []int{})
	require.NoError(t, err)
	ch1, _, matched1, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
		Ctx: cRetry, ModelName: "shared-retry", RequestPath: "/v1/chat/completions", IsStream: true, Retry: common.GetPointer(1),
	})
	assert.Nil(t, ch1)
	assert.True(t, matched1)
	require.Error(t, err)

	// H4: Automatic route switch targeting an exclusive line must skip unauthorized token owner instead of locking them.
	rule := model.RouteSwitchRule{
		RouteSwitchRuleConfig: model.RouteSwitchRuleConfig{
			Name: "auto-to-prem", Enabled: true, RouteSlotId: mixedSlot.Id, SourceLineId: stdLine.Id, TargetLineId: premLine.Id,
			WindowSeconds: 60, Threshold: 1, RequestType: model.RouteSwitchAll, Mode: model.RouteSwitchAuto, LockOnSwitch: true,
		},
		Revision: 1,
	}
	require.NoError(t, db.Create(&rule).Error)
	service.InvalidateRouteSwitchRules()
	require.NoError(t, service.TrackRouteSwitchAttempt(cH2.Request.Context(), service.RouteSwitchAttempt{
		UserId: other.Id, TokenId: otherToken.Id, ChannelId: chStd.Id, ChannelName: chStd.Name,
		RouteSlotId: mixedSlot.Id, RouteLineId: stdLine.Id, RouteLine: stdLine.Name,
		RequestId: "req-h4-skip", ModelName: "model-b", RequestPath: "/v1/chat/completions", IsStream: true,
	}))
	var recCount int64
	require.NoError(t, db.Model(&model.RouteSwitchRecord{}).
		Where("token_id = ? AND status = ? AND reason = ?", otherToken.Id, model.RouteSwitchSkipped, "route_access_denied").
		Count(&recCount).Error)
	assert.Equal(t, int64(1), recCount)
	var overrideCount int64
	require.NoError(t, db.Model(&model.RouteSwitchOverride{}).Where("token_id = ?", otherToken.Id).Count(&overrideCount).Error)
	assert.Equal(t, int64(0), overrideCount)

	// M3 & M5: Unrelated token edit (route_overrides omitted) succeeds and preserves revoked override in DB.
	router := gin.New()
	router.PUT("/api/token/", func(c *gin.Context) {
		c.Set("id", vip.Id)
		c.Set("role", vip.Role)
		UpdateToken(c)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/token/", bytes.NewBufferString(
		fmt.Sprintf(`{"id":%d,"name":"renamed-vip-key","expired_time":-1,"remain_quota":100,"unlimited_quota":true}`, vipToken.Id),
	))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	var updResp struct {
		Success bool        `json:"success"`
		Message string      `json:"message"`
		Data    model.Token `json:"data"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &updResp))
	require.True(t, updResp.Success, rec.Body.String())
	assert.Empty(t, updResp.Data.RouteOverrides, "revoked override must be masked from user response")
	// Verify DB still retains the revoked override so Scheme A continues blocking calls.
	savedOverrides, err := model.ListTokenRouteOverridesByTokenIds([]int{vipToken.Id})
	require.NoError(t, err)
	require.Len(t, savedOverrides, 1)
	assert.Equal(t, premLine.Id, savedOverrides[0].RouteLineId)
}
