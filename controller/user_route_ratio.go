package controller

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

type userRouteRatioOverrideDTO struct {
	RouteLineId int     `json:"route_line_id"`
	Ratio       float64 `json:"ratio"`
}

type userRouteRatioConfigDTO struct {
	UserId        int                         `json:"user_id"`
	GlobalRatio   *float64                    `json:"global_ratio,omitempty"`
	LineOverrides []userRouteRatioOverrideDTO `json:"line_overrides"`
	Remark        string                      `json:"remark"`
}

type saveUserRouteRatiosRequest struct {
	GlobalRatio   *float64                    `json:"global_ratio"`
	LineOverrides []userRouteRatioOverrideDTO `json:"line_overrides"`
	Remark        string                      `json:"remark"`
}

func userRouteRatioProfileToDTO(userId int, profile *model.UserRouteRatioProfile) userRouteRatioConfigDTO {
	dto := userRouteRatioConfigDTO{
		UserId:        userId,
		LineOverrides: make([]userRouteRatioOverrideDTO, 0),
	}
	if profile == nil {
		return dto
	}
	dto.GlobalRatio = profile.GlobalRatio
	dto.Remark = profile.Remark
	ids := make([]int, 0, len(profile.LineOverrides))
	for lineId := range profile.LineOverrides {
		ids = append(ids, lineId)
	}
	sort.Ints(ids)
	for _, lineId := range ids {
		dto.LineOverrides = append(dto.LineOverrides, userRouteRatioOverrideDTO{
			RouteLineId: lineId,
			Ratio:       profile.LineOverrides[lineId],
		})
	}
	return dto
}

func AdminGetUserRouteRatios(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	target, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, target.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}

	profile, err := model.GetUserRouteRatioProfile(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, userRouteRatioProfileToDTO(userId, profile))
}

func AdminUpdateUserRouteRatios(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	target, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, target.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}

	req := saveUserRouteRatiosRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}

	if req.GlobalRatio != nil && (*req.GlobalRatio < 0 || math.IsNaN(*req.GlobalRatio) || math.IsInf(*req.GlobalRatio, 0)) {
		common.ApiErrorMsg(c, "global ratio must be greater than or equal to 0")
		return
	}
	remark := strings.TrimSpace(req.Remark)
	if utf8.RuneCountInString(remark) > 255 {
		common.ApiErrorMsg(c, "remark must be less than 255 characters")
		return
	}

	overrides := make(map[int]float64, len(req.LineOverrides))
	for _, item := range req.LineOverrides {
		if item.RouteLineId <= 0 {
			common.ApiErrorMsg(c, "invalid route line id")
			return
		}
		if item.Ratio < 0 || math.IsNaN(item.Ratio) || math.IsInf(item.Ratio, 0) {
			common.ApiErrorMsg(c, "route line ratio must be greater than or equal to 0")
			return
		}
		if _, err := model.GetRouteLineById(item.RouteLineId); err != nil {
			common.ApiError(c, err)
			return
		}
		overrides[item.RouteLineId] = item.Ratio
	}

	err = model.SaveUserRouteRatios(userId, model.UserRouteRatioInput{
		GlobalRatio:   req.GlobalRatio,
		LineOverrides: overrides,
		Remark:        remark,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}

	profile, err := model.GetUserRouteRatioProfile(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, userRouteRatioProfileToDTO(userId, profile))
}
