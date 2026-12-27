package controller

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

type routeLineChannelDTO struct {
	Id       int    `json:"id"`
	Name     string `json:"name"`
	Type     int    `json:"type"`
	TypeName string `json:"type_name"`
	Models   string `json:"models"`
	Status   int    `json:"status"`
}

type routeLineBindingDTO struct {
	Id                int                  `json:"id"`
	ChannelId         int                  `json:"channel_id"`
	RouteLineId       int                  `json:"route_line_id"`
	IsDefault         bool                 `json:"is_default"`
	Enabled           bool                 `json:"enabled"`
	Priority          int                  `json:"priority"`
	NonStreamPriority *int                 `json:"non_stream_priority"`
	Weight            int                  `json:"weight"`
	Description       string               `json:"description"`
	Channel           *routeLineChannelDTO `json:"channel,omitempty"`
}

type routeSlotDTO struct {
	Id                 int    `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Icon               string `json:"icon,omitempty"`
	Description        string `json:"description"`
	DefaultRouteLineId *int   `json:"default_route_line_id,omitempty"`
	Enabled            bool   `json:"enabled"`
	Sort               int    `json:"sort"`
	Remark             string `json:"remark"`
}

type routeLineSlotDTO struct {
	Id   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
}

type routeLineDTO struct {
	Id               int                         `json:"id"`
	SlotId           *int                        `json:"slot_id,omitempty"`
	Code             string                      `json:"code"`
	Name             string                      `json:"name"`
	Description      string                      `json:"description"`
	DefaultRatio     *float64                    `json:"default_ratio,omitempty"`
	AccessMode       string                      `json:"access_mode"`
	AllowedUserCount int                         `json:"allowed_user_count"`
	DeniedUserCount  int                         `json:"denied_user_count"`
	Visible          bool                        `json:"visible"`
	Enabled          bool                        `json:"enabled"`
	Sort             int                         `json:"sort"`
	Remark           string                      `json:"remark"`
	ModelPrices      []model.RouteLineModelPrice `json:"model_prices"`
	Bindings         []routeLineBindingDTO       `json:"bindings"`
	Slot             *routeLineSlotDTO           `json:"slot,omitempty"`
}

type routeLineAccessDTO struct {
	RouteLineId int                             `json:"route_line_id"`
	AccessMode  string                          `json:"access_mode"`
	AccessType  string                          `json:"access_type"`
	Users       []model.RouteLineAccessUserItem `json:"users"`
}

type saveRouteLineAccessRequest struct {
	AccessMode *string `json:"access_mode"`
	UserIds    *[]int  `json:"user_ids"`
}

type saveRouteSlotRequest struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	Icon               string `json:"icon"`
	Description        string `json:"description"`
	DefaultRouteLineId *int   `json:"default_route_line_id"`
	Enabled            *bool  `json:"enabled"`
	Sort               int    `json:"sort"`
	Remark             string `json:"remark"`
}

type createRouteLineRequest struct {
	SlotId       *int     `json:"slot_id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	DefaultRatio *float64 `json:"default_ratio"`
	AccessMode   *string  `json:"access_mode"`
	Visible      *bool    `json:"visible"`
	Enabled      *bool    `json:"enabled"`
	Sort         int      `json:"sort"`
	Remark       string   `json:"remark"`
}

type saveRouteLineModelPriceRequest struct {
	ModelName       string   `json:"model_name"`
	BillingMode     string   `json:"billing_mode"`
	Ratio           *float64 `json:"ratio"`
	PerRequestPrice *float64 `json:"per_request_price"`
	PriceExpression *string  `json:"price_expression"`
	Description     string   `json:"description"`
	Enabled         *bool    `json:"enabled"`
}

type saveChannelRouteBindingRequest struct {
	ChannelId         int             `json:"channel_id"`
	IsDefault         *bool           `json:"is_default"`
	Enabled           *bool           `json:"enabled"`
	Priority          int             `json:"priority"`
	NonStreamPriority json.RawMessage `json:"non_stream_priority"`
	Weight            int             `json:"weight"`
	Description       string          `json:"description"`
}

func GetRouteLines(c *gin.Context) {
	lines, err := model.ListRouteLines()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	lineIds := make([]int, 0, len(lines))
	for _, line := range lines {
		lineIds = append(lineIds, line.Id)
	}
	accessCounts, err := model.CountRouteLineUserAccessByLineIds(lineIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	items := make([]routeLineDTO, 0, len(lines))
	for _, line := range lines {
		dto := routeLineToDTO(line)
		counts := accessCounts[line.Id]
		if dto.AccessMode == model.RouteLineAccessModeExclusive {
			dto.AllowedUserCount = counts.AllowCount
		} else {
			dto.DeniedUserCount = counts.DenyCount
		}
		items = append(items, dto)
	}

	common.ApiSuccess(c, gin.H{
		"items": items,
		"total": len(items),
	})
}

func GetRouteSlots(c *gin.Context) {
	slots, err := model.ListRouteSlots()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	items := make([]routeSlotDTO, 0, len(slots))
	for _, slot := range slots {
		items = append(items, routeSlotToDTO(slot))
	}

	common.ApiSuccess(c, gin.H{
		"items": items,
		"total": len(items),
	})
}

func CreateRouteSlot(c *gin.Context) {
	req := saveRouteSlotRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	icon := strings.TrimSpace(req.Icon)
	if !validateRouteSlotBasics(c, code, name, icon) {
		return
	}
	req.DefaultRouteLineId = normalizeOptionalPositiveId(req.DefaultRouteLineId)
	if req.DefaultRouteLineId != nil && *req.DefaultRouteLineId > 0 {
		common.ApiErrorMsg(c, "create the route slot before assigning its default route line")
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	slot := model.RouteSlot{
		Code:        code,
		Name:        name,
		Icon:        icon,
		Description: strings.TrimSpace(req.Description),
		Enabled:     enabled,
		Sort:        req.Sort,
		Remark:      strings.TrimSpace(req.Remark),
	}
	if err := model.CreateRouteSlot(&slot); err != nil {
		common.ApiError(c, err)
		return
	}

	common.ApiSuccess(c, routeSlotToDTO(slot))
}

func UpdateRouteSlot(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("slot_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}

	req := saveRouteSlotRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	slot, err := model.GetRouteSlotById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	icon := strings.TrimSpace(req.Icon)
	if !validateRouteSlotBasics(c, code, name, icon) {
		return
	}
	req.DefaultRouteLineId = normalizeOptionalPositiveId(req.DefaultRouteLineId)
	if !validateSlotDefaultRouteLine(c, slot.Id, req.DefaultRouteLineId) {
		return
	}

	slot.Code = code
	slot.Name = name
	slot.Icon = icon
	slot.Description = strings.TrimSpace(req.Description)
	slot.DefaultRouteLineId = req.DefaultRouteLineId
	slot.Sort = req.Sort
	slot.Remark = strings.TrimSpace(req.Remark)
	if req.Enabled != nil {
		slot.Enabled = *req.Enabled
	}

	if err := model.UpdateRouteSlot(slot); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, routeSlotToDTO(*slot))
}

func SetRouteSlotDefaultLine(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("slot_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}

	var req struct {
		DefaultRouteLineId *int `json:"default_route_line_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	slot, err := model.GetRouteSlotById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	defaultRouteLineId := normalizeOptionalPositiveId(req.DefaultRouteLineId)
	if !validateSlotDefaultRouteLine(c, slot.Id, defaultRouteLineId) {
		return
	}
	if err := model.SetRouteSlotDefaultLine(slot.Id, defaultRouteLineId); err != nil {
		common.ApiError(c, err)
		return
	}
	slot.DefaultRouteLineId = defaultRouteLineId
	common.ApiSuccess(c, routeSlotToDTO(*slot))
}

func CreateRouteLine(c *gin.Context) {
	req := createRouteLineRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	if !validateRouteLineBasics(c, code, name) {
		return
	}
	if !validateDefaultRatio(c, req.DefaultRatio) {
		return
	}
	req.SlotId = normalizeOptionalPositiveId(req.SlotId)
	if !validateRouteLineSlot(c, req.SlotId) {
		return
	}
	defaultRatio := normalizeDefaultRatio(req.DefaultRatio)
	accessMode, ok := parseRouteLineAccessMode(c, req.AccessMode, model.RouteLineAccessModePublic)
	if !ok {
		return
	}

	visible := true
	if req.Visible != nil {
		visible = *req.Visible
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	line := model.RouteLine{
		SlotId:       req.SlotId,
		Code:         code,
		Name:         name,
		Description:  strings.TrimSpace(req.Description),
		DefaultRatio: defaultRatio,
		AccessMode:   accessMode,
		Visible:      visible,
		Enabled:      enabled,
		Sort:         req.Sort,
		Remark:       strings.TrimSpace(req.Remark),
		ModelPrices:  make([]model.RouteLineModelPrice, 0),
		Bindings:     make([]model.ChannelRouteBinding, 0),
	}
	if err := model.CreateRouteLine(&line); err != nil {
		common.ApiError(c, err)
		return
	}

	common.ApiSuccess(c, routeLineToDTO(line))
}

func UpdateRouteLine(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}

	req := createRouteLineRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	line, err := model.GetRouteLineById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	if !validateRouteLineBasics(c, code, name) {
		return
	}
	if !validateDefaultRatio(c, req.DefaultRatio) {
		return
	}
	req.SlotId = normalizeOptionalPositiveId(req.SlotId)
	if !validateRouteLineSlot(c, req.SlotId) {
		return
	}
	defaultRatio := normalizeDefaultRatio(req.DefaultRatio)
	accessMode, ok := parseRouteLineAccessMode(c, req.AccessMode, line.EffectiveAccessMode())
	if !ok {
		return
	}

	line.SlotId = req.SlotId
	line.Code = code
	line.Name = name
	line.Description = strings.TrimSpace(req.Description)
	line.DefaultRatio = defaultRatio
	line.AccessMode = accessMode
	line.Sort = req.Sort
	line.Remark = strings.TrimSpace(req.Remark)
	if req.Visible != nil {
		line.Visible = *req.Visible
	}
	if req.Enabled != nil {
		line.Enabled = *req.Enabled
	}

	if err := model.UpdateRouteLine(line); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, routeLineToDTO(*line))
}

func SetRouteLineEnabled(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}

	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.Enabled == nil {
		common.ApiErrorMsg(c, "enabled is required")
		return
	}

	line, err := model.GetRouteLineById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SetRouteLineEnabled(line.Id, *req.Enabled); err != nil {
		common.ApiError(c, err)
		return
	}
	line.Enabled = *req.Enabled
	common.ApiSuccess(c, routeLineToDTO(*line))
}

func GetRouteLineAccess(c *gin.Context) {
	routeLineId, err := strconv.Atoi(c.Param("id"))
	if err != nil || routeLineId <= 0 {
		common.ApiErrorMsg(c, "invalid route line id")
		return
	}
	line, err := model.GetRouteLineById(routeLineId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	mode := line.EffectiveAccessMode()
	accessType := model.RouteLineUserAccessTypeForMode(mode)
	users, err := model.ListRouteLineAccessUsers(line.Id, accessType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, routeLineAccessDTO{
		RouteLineId: line.Id,
		AccessMode:  mode,
		AccessType:  accessType,
		Users:       users,
	})
}

func UpdateRouteLineAccess(c *gin.Context) {
	routeLineId, err := strconv.Atoi(c.Param("id"))
	if err != nil || routeLineId <= 0 {
		common.ApiErrorMsg(c, "invalid route line id")
		return
	}
	req := saveRouteLineAccessRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.UserIds == nil {
		common.ApiErrorMsg(c, "user_ids is required")
		return
	}
	var modePtr *string
	if req.AccessMode != nil {
		parsedMode, ok := parseRouteLineAccessMode(c, req.AccessMode, "")
		if !ok {
			return
		}
		modePtr = &parsedMode
	}

	effectiveMode, err := model.SaveRouteLineUserAccess(routeLineId, modePtr, *req.UserIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	accessType := model.RouteLineUserAccessTypeForMode(effectiveMode)
	users, err := model.ListRouteLineAccessUsers(routeLineId, accessType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, routeLineAccessDTO{
		RouteLineId: routeLineId,
		AccessMode:  effectiveMode,
		AccessType:  accessType,
		Users:       users,
	})
}

func SaveRouteLineModelPrice(c *gin.Context) {
	routeLineId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if _, err := model.GetRouteLineById(routeLineId); err != nil {
		common.ApiError(c, err)
		return
	}

	req := saveRouteLineModelPriceRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	modelName := strings.TrimSpace(req.ModelName)
	if modelName == "" {
		common.ApiErrorMsg(c, "model name cannot be empty")
		return
	}
	if len(modelName) > 191 {
		common.ApiErrorMsg(c, "model name is too long")
		return
	}

	billingMode := strings.TrimSpace(req.BillingMode)
	priceExpression := ""
	if req.PriceExpression != nil {
		priceExpression = strings.TrimSpace(*req.PriceExpression)
	}
	switch billingMode {
	case model.RouteLineBillingModeRatio:
		if req.Ratio == nil || *req.Ratio < 0 || math.IsNaN(*req.Ratio) || math.IsInf(*req.Ratio, 0) {
			common.ApiErrorMsg(c, "ratio must be greater than or equal to 0")
			return
		}
		req.PerRequestPrice = nil
		req.PriceExpression = nil
	case model.RouteLineBillingModePerRequest:
		if req.PerRequestPrice == nil || *req.PerRequestPrice < 0 || math.IsNaN(*req.PerRequestPrice) || math.IsInf(*req.PerRequestPrice, 0) {
			common.ApiErrorMsg(c, "per-request price must be greater than or equal to 0")
			return
		}
		req.Ratio = nil
		req.PriceExpression = nil
	case model.RouteLineBillingModeExpression:
		if priceExpression == "" {
			common.ApiErrorMsg(c, "price expression cannot be empty")
			return
		}
		req.Ratio = nil
		req.PerRequestPrice = nil
		req.PriceExpression = &priceExpression
	default:
		common.ApiErrorMsg(c, "unsupported billing mode")
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	price := model.RouteLineModelPrice{
		RouteLineId:     routeLineId,
		ModelName:       modelName,
		BillingMode:     billingMode,
		Ratio:           req.Ratio,
		PerRequestPrice: req.PerRequestPrice,
		PriceExpression: req.PriceExpression,
		Description:     strings.TrimSpace(req.Description),
		Enabled:         enabled,
	}
	if err := model.SaveRouteLineModelPrice(&price); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, price)
}

func SaveChannelRouteBinding(c *gin.Context) {
	routeLineId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if _, err := model.GetRouteLineById(routeLineId); err != nil {
		common.ApiError(c, err)
		return
	}

	req := saveChannelRouteBindingRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.ChannelId <= 0 {
		common.ApiErrorMsg(c, "channel cannot be empty")
		return
	}
	if _, err := model.GetChannelById(req.ChannelId, false); err != nil {
		common.ApiError(c, err)
		return
	}
	var nonStreamPriority *int
	if req.NonStreamPriority != nil {
		if err := common.Unmarshal(req.NonStreamPriority, &nonStreamPriority); err != nil {
			common.ApiError(c, err)
			return
		}
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	isDefault := false
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	binding := model.ChannelRouteBinding{
		ChannelId:         req.ChannelId,
		RouteLineId:       routeLineId,
		IsDefault:         isDefault,
		Enabled:           enabled,
		Priority:          req.Priority,
		NonStreamPriority: nonStreamPriority,
		Weight:            req.Weight,
		Description:       strings.TrimSpace(req.Description),
	}
	if err := model.SaveChannelRouteBinding(&binding, req.NonStreamPriority != nil); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, binding)
}

func DeleteRouteLineModelPrice(c *gin.Context) {
	routeLineId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	priceId, err := strconv.Atoi(c.Param("price_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteRouteLineModelPrice(routeLineId, priceId); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func DeleteChannelRouteBinding(c *gin.Context) {
	routeLineId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	bindingId, err := strconv.Atoi(c.Param("binding_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteChannelRouteBinding(routeLineId, bindingId); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func routeLineToDTO(line model.RouteLine) routeLineDTO {
	item := routeLineDTO{
		Id:           line.Id,
		SlotId:       line.SlotId,
		Code:         line.Code,
		Name:         line.Name,
		Description:  line.Description,
		DefaultRatio: normalizeDefaultRatio(line.DefaultRatio),
		AccessMode:   line.EffectiveAccessMode(),
		Visible:      line.Visible,
		Enabled:      line.Enabled,
		Sort:         line.Sort,
		Remark:       line.Remark,
		ModelPrices:  line.ModelPrices,
		Bindings:     make([]routeLineBindingDTO, 0, len(line.Bindings)),
	}
	if line.Slot != nil {
		item.Slot = &routeLineSlotDTO{
			Id:   line.Slot.Id,
			Code: line.Slot.Code,
			Name: line.Slot.Name,
			Icon: line.Slot.Icon,
		}
	}
	for _, binding := range line.Bindings {
		bindingDTO := routeLineBindingDTO{
			Id:                binding.Id,
			ChannelId:         binding.ChannelId,
			RouteLineId:       binding.RouteLineId,
			IsDefault:         binding.IsDefault,
			Enabled:           binding.Enabled,
			Priority:          binding.Priority,
			NonStreamPriority: binding.NonStreamPriority,
			Weight:            binding.Weight,
			Description:       binding.Description,
		}
		if binding.Channel != nil {
			bindingDTO.Channel = &routeLineChannelDTO{
				Id:       binding.Channel.Id,
				Name:     binding.Channel.Name,
				Type:     binding.Channel.Type,
				TypeName: constant.GetChannelTypeName(binding.Channel.Type),
				Models:   strings.TrimSpace(binding.Channel.Models),
				Status:   binding.Channel.Status,
			}
		}
		item.Bindings = append(item.Bindings, bindingDTO)
	}
	return item
}

func routeSlotToDTO(slot model.RouteSlot) routeSlotDTO {
	return routeSlotDTO{
		Id:                 slot.Id,
		Code:               slot.Code,
		Name:               slot.Name,
		Icon:               slot.Icon,
		Description:        slot.Description,
		DefaultRouteLineId: slot.DefaultRouteLineId,
		Enabled:            slot.Enabled,
		Sort:               slot.Sort,
		Remark:             slot.Remark,
	}
}

func validateRouteLineBasics(c *gin.Context, code string, name string) bool {
	if code == "" || name == "" {
		common.ApiErrorMsg(c, "route line code and name cannot be empty")
		return false
	}
	if len(code) > 64 || len(name) > 128 {
		common.ApiErrorMsg(c, "route line code or name is too long")
		return false
	}
	for _, r := range code {
		if (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '_' ||
			r == '-' ||
			r == '.' {
			continue
		}
		common.ApiErrorMsg(c, "route line code can only contain letters, numbers, dots, underscores, and hyphens")
		return false
	}
	return true
}

func validateRouteSlotBasics(c *gin.Context, code string, name string, icon string) bool {
	if code == "" || name == "" {
		common.ApiErrorMsg(c, "route slot code and name cannot be empty")
		return false
	}
	if len(code) > 64 || len(name) > 128 {
		common.ApiErrorMsg(c, "route slot code or name is too long")
		return false
	}
	if len(icon) > 128 {
		common.ApiErrorMsg(c, "route slot icon is too long")
		return false
	}
	for _, r := range code {
		if (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '_' ||
			r == '-' ||
			r == '.' {
			continue
		}
		common.ApiErrorMsg(c, "route slot code can only contain letters, numbers, dots, underscores, and hyphens")
		return false
	}
	return true
}

func normalizeOptionalPositiveId(id *int) *int {
	if id == nil || *id <= 0 {
		return nil
	}
	return id
}

func validateRouteLineSlot(c *gin.Context, slotId *int) bool {
	if slotId == nil || *slotId <= 0 {
		return true
	}
	if _, err := model.GetRouteSlotById(*slotId); err != nil {
		common.ApiError(c, err)
		return false
	}
	return true
}

func validateSlotDefaultRouteLine(c *gin.Context, slotId int, routeLineId *int) bool {
	if routeLineId == nil || *routeLineId <= 0 {
		return true
	}
	line, err := model.GetRouteLineById(*routeLineId)
	if err != nil {
		common.ApiError(c, err)
		return false
	}
	if line.SlotId == nil || *line.SlotId != slotId {
		common.ApiErrorMsg(c, "default route line must belong to the same route slot")
		return false
	}
	return true
}

func validateDefaultRatio(c *gin.Context, ratio *float64) bool {
	if ratio != nil && (*ratio < 0 || math.IsNaN(*ratio) || math.IsInf(*ratio, 0)) {
		common.ApiErrorMsg(c, "default ratio must be greater than or equal to 0")
		return false
	}
	return true
}

func normalizeDefaultRatio(ratio *float64) *float64 {
	if ratio != nil {
		return ratio
	}
	defaultRatio := 1.0
	return &defaultRatio
}

func parseRouteLineAccessMode(c *gin.Context, raw *string, fallback string) (string, bool) {
	if raw == nil {
		return model.NormalizeRouteLineAccessMode(fallback), true
	}
	mode := strings.TrimSpace(strings.ToLower(*raw))
	if mode != model.RouteLineAccessModePublic && mode != model.RouteLineAccessModeExclusive {
		common.ApiErrorMsg(c, "unsupported route line access mode")
		return "", false
	}
	return mode, true
}
