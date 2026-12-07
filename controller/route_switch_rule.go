package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func GetRouteSwitchRules(c *gin.Context) {
	rules, activeCount, err := model.ListRouteSwitchRules(c.Request.Context(), common.GetTimestamp())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"rules": rules, "active_count": activeCount})
}

func GetRouteSwitchOptions(c *gin.Context) {
	options, err := model.GetRouteSwitchOptions(c.Request.Context())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, options)
}

func routeSwitchPathId(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid id")
		return 0, false
	}
	return id, true
}

type routeSwitchRuleInput struct {
	model.RouteSwitchRuleConfig
	RestoreMinutes *int `json:"restore_minutes" binding:"required"`
}

func saveRouteSwitchRule(c *gin.Context, id int) {
	var input routeSwitchRuleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		common.ApiError(c, err)
		return
	}
	config := input.RouteSwitchRuleConfig
	config.RestoreMinutes = *input.RestoreMinutes
	if err := service.ValidateRouteSwitchRule(c.Request.Context(), &config); err != nil {
		common.ApiError(c, err)
		return
	}
	id, err := model.SaveRouteSwitchRule(c.Request.Context(), id, config)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteSwitchRules()
	common.ApiSuccess(c, id)
}

func CreateRouteSwitchRule(c *gin.Context) {
	saveRouteSwitchRule(c, 0)
}

func UpdateRouteSwitchRule(c *gin.Context) {
	if id, ok := routeSwitchPathId(c); ok {
		saveRouteSwitchRule(c, id)
	}
}

func SetRouteSwitchRuleEnabled(c *gin.Context) {
	id, ok := routeSwitchPathId(c)
	if !ok {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		common.ApiError(c, err)
		return
	}
	rule, err := model.GetRouteSwitchRule(c.Request.Context(), id)
	if err == nil && *input.Enabled {
		err = service.ValidateRouteSwitchRule(c.Request.Context(), &rule.RouteSwitchRuleConfig)
	}
	if err == nil {
		err = model.SetRouteSwitchRuleEnabled(c.Request.Context(), id, *input.Enabled, rule.Revision)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteSwitchRules()
	common.ApiSuccess(c, nil)
}

func DeleteRouteSwitchRule(c *gin.Context) {
	id, ok := routeSwitchPathId(c)
	if !ok {
		return
	}
	if err := model.DeleteRouteSwitchRule(c.Request.Context(), id); err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRouteSwitchRules()
	common.ApiSuccess(c, nil)
}

func GetRouteSwitchRecords(c *gin.Context) {
	status := c.Query("status")
	switch status {
	case "", model.RouteSwitchActive, model.RouteSwitchObserved, model.RouteSwitchAutoRestored, model.RouteSwitchManualRestored, model.RouteSwitchSkipped:
	default:
		common.ApiErrorMsg(c, "invalid route switch status")
		return
	}
	page := common.GetPageQuery(c)
	if page.Page < 1 || page.PageSize < 1 || page.Page > int(^uint(0)>>1)/page.PageSize {
		common.ApiErrorMsg(c, "invalid pagination")
		return
	}
	records, total, err := model.ListRouteSwitchRecords(c.Request.Context(), status, page.GetStartIdx(), page.GetPageSize(), common.GetTimestamp())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(records)
	common.ApiSuccess(c, page)
}

func RestoreRouteSwitchRecord(c *gin.Context) {
	id, ok := routeSwitchPathId(c)
	if !ok {
		return
	}
	if err := model.RestoreRouteSwitch(c.Request.Context(), id, common.GetTimestamp()); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func SimulateRouteSwitchRule(c *gin.Context) {
	var input struct {
		RuleId      int                   `json:"rule_id"`
		Rule        *routeSwitchRuleInput `json:"rule"`
		Count       int                   `json:"count"`
		RequestType string                `json:"request_type"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		common.ApiError(c, err)
		return
	}
	if input.Count < 0 || (input.RequestType != model.RouteSwitchNonStream && input.RequestType != model.RouteSwitchStream) ||
		(input.RuleId > 0) == (input.Rule != nil) || input.RuleId < 0 {
		common.ApiErrorMsg(c, "select a rule or a draft and provide a non-negative count and request type")
		return
	}
	var config model.RouteSwitchRuleConfig
	if input.Rule != nil {
		config = input.Rule.RouteSwitchRuleConfig
		config.RestoreMinutes = *input.Rule.RestoreMinutes
		if err := service.ValidateRouteSwitchRule(c.Request.Context(), &config); err != nil {
			common.ApiError(c, err)
			return
		}
	} else {
		rule, err := model.GetRouteSwitchRule(c.Request.Context(), input.RuleId)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		config = rule.RouteSwitchRuleConfig
	}
	result, err := service.SimulateRouteSwitchRule(c.Request.Context(), config, input.Count, input.RequestType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}
