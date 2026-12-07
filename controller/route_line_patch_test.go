package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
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
	require.NoError(t, db.AutoMigrate(&model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineModelPrice{}, &model.ChannelRouteBinding{}))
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
