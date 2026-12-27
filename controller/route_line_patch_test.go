package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestPatchRouteLineEnabledAndSlotDefaultPreserveOtherFields(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineUserAccess{}, &model.RouteLineModelPrice{}, &model.ChannelRouteBinding{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
	})

	slot := model.RouteSlot{Code: "claude", Name: "Claude Slot", Description: "Updated by admin A", Enabled: true}
	require.NoError(t, db.Create(&slot).Error)

	ratio := 2.0 // Already updated to 2.0 by admin A
	line := model.RouteLine{
		SlotId:       &slot.Id,
		Code:         "claude-pro",
		Name:         "Claude Pro",
		DefaultRatio: &ratio,
		Visible:      true,
		Enabled:      true,
		Remark:       "Updated by admin A",
	}
	require.NoError(t, db.Create(&line).Error)

	router := gin.New()
	router.PATCH("/api/route-lines/:id/enabled", SetRouteLineEnabled)
	router.PATCH("/api/route-lines/slots/:slot_id/default-route-line", SetRouteSlotDefaultLine)

	// Admin B toggles enabled via PATCH; default_ratio (2.0) and remark must remain intact.
	req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/route-lines/%d/enabled", line.Id), bytes.NewBufferString(`{"enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		Success bool `json:"success"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &resp))
	require.True(t, resp.Success)

	updatedLine, err := model.GetRouteLineById(line.Id)
	require.NoError(t, err)
	assert.False(t, updatedLine.Enabled)
	require.NotNil(t, updatedLine.DefaultRatio)
	assert.InDelta(t, 2.0, *updatedLine.DefaultRatio, 1e-9)
	assert.Equal(t, "Updated by admin A", updatedLine.Remark)

	// Admin B sets slot default line via PATCH; slot name & description must remain intact.
	reqSlot := httptest.NewRequest(
		http.MethodPatch,
		fmt.Sprintf("/api/route-lines/slots/%d/default-route-line", slot.Id),
		bytes.NewBufferString(fmt.Sprintf(`{"default_route_line_id":%d}`, line.Id)),
	)
	reqSlot.Header.Set("Content-Type", "application/json")
	recSlot := httptest.NewRecorder()
	router.ServeHTTP(recSlot, reqSlot)
	require.Equal(t, http.StatusOK, recSlot.Code)

	require.NoError(t, common.Unmarshal(recSlot.Body.Bytes(), &resp))
	require.True(t, resp.Success)

	updatedSlot, err := model.GetRouteSlotById(slot.Id)
	require.NoError(t, err)
	require.NotNil(t, updatedSlot.DefaultRouteLineId)
	assert.Equal(t, line.Id, *updatedSlot.DefaultRouteLineId)
	assert.Equal(t, "Claude Slot", updatedSlot.Name)
	assert.Equal(t, "Updated by admin A", updatedSlot.Description)
}

func TestChannelBindingNonStreamPriority(t *testing.T) {
	oldDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(
		&model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineUserAccess{}, &model.RouteLineModelPrice{}, &model.ChannelRouteBinding{},
		&model.User{}, &model.Channel{}, &model.Token{}, &model.ApiKeyRouteOverride{}, &model.RouteSwitchRule{}, &model.RouteSwitchOverride{},
	))

	slot := model.RouteSlot{Code: "gpt-chat", Name: "GPT Chat", Enabled: true}
	require.NoError(t, db.Create(&slot).Error)
	line := model.RouteLine{SlotId: &slot.Id, Code: "default-chat", Name: "Default Chat", Enabled: true}
	require.NoError(t, db.Create(&line).Error)
	require.NoError(t, db.Model(&slot).Update("default_route_line_id", line.Id).Error)
	token := model.Token{Key: "test-chat-token"}
	require.NoError(t, db.Create(&token).Error)
	channels := []model.Channel{
		{Name: "A", Key: "upstream-a", Type: constant.ChannelTypeOpenAI, Models: "gpt-test"},
		{Name: "B", Key: "upstream-b", Type: constant.ChannelTypeOpenAI, Models: "gpt-test"},
	}
	require.NoError(t, db.Create(&channels).Error)
	require.NoError(t, db.Create(&model.ChannelRouteBinding{
		RouteLineId: line.Id, ChannelId: channels[1].Id, Enabled: true, Priority: 5, Weight: 100,
	}).Error)

	router := gin.New()
	router.POST("/api/route-lines/:id/bindings", SaveChannelRouteBinding)
	router.GET("/api/route-lines", GetRouteLines)
	router.POST("/v1/chat/completions", middleware.BodyStorageCleanup(), func(c *gin.Context) {
		common.SetContextKey(c, constant.ContextKeyTokenId, token.Id)
	}, middleware.Distribute(), func(c *gin.Context) {
		var request struct {
			Stream bool `json:"stream"`
		}
		if err := common.UnmarshalBodyReusable(c, &request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		firstChannelId := common.GetContextKeyInt(c, constant.ContextKeyChannelId)
		retry, _, matched, err := service.GetRouteLineSatisfiedChannel(&service.RetryParam{
			Ctx: c, ModelName: "gpt-test", RequestPath: c.Request.URL.Path, IsStream: request.Stream, Retry: common.GetPointer(1),
		})
		if err != nil || !matched || retry == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": fmt.Sprint(err)})
			return
		}
		c.JSON(http.StatusOK, []int{firstChannelId, retry.Id})
	})

	bindingURL := fmt.Sprintf("/api/route-lines/%d/bindings", line.Id)
	savePriority := func(extra string) {
		t.Helper()
		body := fmt.Sprintf(`{"channel_id":%d,"priority":5%s}`, channels[0].Id, extra)
		req := httptest.NewRequest(http.MethodPost, bindingURL, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var response struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
		require.True(t, response.Success, rec.Body.String())
	}
	checkStoredPriority := func(want *int) {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/route-lines", nil))
		var response struct {
			Success bool `json:"success"`
			Data    struct {
				Items []routeLineDTO `json:"items"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
		require.True(t, response.Success, rec.Body.String())
		require.Len(t, response.Data.Items, 1)
		require.Len(t, response.Data.Items[0].Bindings, 2)
		for _, binding := range response.Data.Items[0].Bindings {
			if binding.ChannelId == channels[0].Id {
				assert.Equal(t, want, binding.NonStreamPriority)
				return
			}
		}
		t.Fatal("missing channel A binding")
	}

	savePriority(`,"non_stream_priority":15`)
	savePriority("") // Older clients omit the new field.
	checkStoredPriority(common.GetPointer(15))
	for _, tc := range []struct {
		name string
		body string
		want []int
	}{
		{"streaming keeps weighted selection", `{"model":"gpt-test","stream":true}`, []int{channels[1].Id, channels[1].Id}},
		{"non-streaming", `{"model":"gpt-test","stream":false}`, []int{channels[0].Id, channels[1].Id}},
		{"stream omitted", `{"model":"gpt-test"}`, []int{channels[0].Id, channels[1].Id}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var got []int
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &got))
			assert.Equal(t, tc.want, got)
		})
	}

	savePriority(`,"non_stream_priority":0`)
	checkStoredPriority(common.GetPointer(0))
	savePriority(`,"non_stream_priority":null`)
	checkStoredPriority(nil)
}
