package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestFilterRouteLineBindingsSupportsGPT56CodexResponses(t *testing.T) {
	channel := &model.Channel{
		Id:     56,
		Type:   constant.ChannelTypeCodex,
		Status: common.ChannelStatusEnabled,
		Models: "gpt-5.6-sol,gpt-5.6-sol-compact",
	}
	bindings := []model.ChannelRouteBinding{
		{RouteLineId: 7, ChannelId: channel.Id, Enabled: true, Channel: channel},
	}

	normal := filterRouteLineBindings(bindings, "gpt-5.6-sol", "/v1/responses", false)
	require.Len(t, normal, 1)
	assert.Equal(t, channel.Id, normal[0].ChannelId)

	compact := filterRouteLineBindings(bindings, "gpt-5.6-sol-compact", "/v1/responses/compact", false)
	require.Len(t, compact, 1)
	assert.Equal(t, channel.Id, compact[0].ChannelId)

	assert.Empty(t, filterRouteLineBindings(bindings, "gpt-5.6-terra", "/v1/responses", false))
	assert.Empty(t, filterRouteLineBindings(bindings, "gpt-5.6-sol", "/v1/responses", true))

	wsSetting := `{"responses_websocket_enabled":true}`
	azureWS := &model.Channel{
		Id:      57,
		Type:    constant.ChannelTypeAzure,
		Status:  common.ChannelStatusEnabled,
		Models:  "gpt-5.6-sol",
		Setting: &wsSetting,
	}
	bindings = append(bindings, model.ChannelRouteBinding{RouteLineId: 7, ChannelId: azureWS.Id, Enabled: true, Channel: azureWS})
	wsOnly := filterRouteLineBindings(bindings, "gpt-5.6-sol", "/v1/responses", true)
	require.Len(t, wsOnly, 1)
	assert.Equal(t, azureWS.Id, wsOnly[0].ChannelId)

	// P1-1: routeSwitchTargetBindings also filters by requireResponsesWS.
	switchAll := routeSwitchTargetBindings(bindings, 999, "gpt-5.6-sol", "/v1/responses", false)
	assert.Len(t, switchAll, 2)
	switchWS := routeSwitchTargetBindings(bindings, 999, "gpt-5.6-sol", "/v1/responses", true)
	require.Len(t, switchWS, 1)
	assert.Equal(t, azureWS.Id, switchWS[0].ChannelId)
}

func TestValidateLockedRouteLineChannel(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.Channel{},
		&model.Token{},
		&model.RouteSlot{},
		&model.RouteLine{},
		&model.RouteLineUserAccess{},
		&model.ChannelRouteBinding{},
		&model.RouteLineModelPrice{},
		&model.ApiKeyRouteOverride{},
		&model.RouteSwitchOverride{},
		&model.RouteSwitchRule{},
	))

	prevDB := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = prevDB
	})

	require.NoError(t, db.Create(&model.Token{Id: 55, UserId: 1, Key: "tk-55", Status: common.TokenStatusEnabled}).Error)
	wsEnabled := `{"responses_websocket_enabled":true}`
	ch1 := &model.Channel{Id: 101, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Models: "gpt-5", Setting: &wsEnabled}
	ch2 := &model.Channel{Id: 102, Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Models: "gpt-5", Setting: &wsEnabled}
	require.NoError(t, db.Create(ch1).Error)
	require.NoError(t, db.Create(ch2).Error)

	slot := &model.RouteSlot{Id: 1, Code: "slot-1", Name: "default-slot", Enabled: true}
	require.NoError(t, db.Create(slot).Error)
	slotID := slot.Id
	line1 := &model.RouteLine{Id: 10, Code: "line-1", Name: "line-1", SlotId: &slotID, Enabled: true}
	line2 := &model.RouteLine{Id: 11, Code: "line-2", Name: "line-2", SlotId: &slotID, Enabled: true}
	require.NoError(t, db.Create(line1).Error)
	require.NoError(t, db.Create(line2).Error)
	require.NoError(t, db.Model(slot).Update("default_route_line_id", line1.Id).Error)

	binding1 := &model.ChannelRouteBinding{RouteLineId: line1.Id, ChannelId: ch1.Id, Enabled: true}
	binding2 := &model.ChannelRouteBinding{RouteLineId: line2.Id, ChannelId: ch2.Id, Enabled: true}
	require.NoError(t, db.Create(binding1).Error)
	require.NoError(t, db.Create(binding2).Error)

	newCtx := func(tokenID int) *gin.Context {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		common.SetContextKey(c, constant.ContextKeyTokenId, tokenID)
		return c
	}

	// Active binding on effective route line succeeds and refreshes context.
	c := newCtx(55)
	require.NoError(t, ValidateLockedRouteLineChannel(c, "gpt-5", "/v1/responses", ch1.Id, line1.Id, slot.Id, true))
	assert.Equal(t, line1.Id, common.GetContextKeyInt(c, constant.ContextKeyRouteLineId))

	// A previously non-route-line connection must fail once a route line claims the model.
	require.Error(t, ValidateLockedRouteLineChannel(newCtx(55), "gpt-5", "/v1/responses", ch1.Id, 0, 0, true))

	// Switching token preference to line2 invalidates a connection locked to line1.
	require.NoError(t, db.Create(&model.ApiKeyRouteOverride{TokenId: 55, RouteSlotId: slot.Id, RouteLineId: line2.Id}).Error)
	require.Error(t, ValidateLockedRouteLineChannel(newCtx(55), "gpt-5", "/v1/responses", ch1.Id, line1.Id, slot.Id, true))

	// Disabling channel binding on line2 invalidates a connection locked to line2/ch2.
	require.NoError(t, ValidateLockedRouteLineChannel(newCtx(55), "gpt-5", "/v1/responses", ch2.Id, line2.Id, slot.Id, true))
	require.NoError(t, db.Model(binding2).Update("enabled", false).Error)
	require.Error(t, ValidateLockedRouteLineChannel(newCtx(55), "gpt-5", "/v1/responses", ch2.Id, line2.Id, slot.Id, true))
}
