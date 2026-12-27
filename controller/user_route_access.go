package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

type userRouteAccessConfigDTO struct {
	UserId              int   `json:"user_id"`
	IsAdmin             bool  `json:"is_admin"`
	AllowedRouteLineIds []int `json:"allowed_route_line_ids"`
	DeniedRouteLineIds  []int `json:"denied_route_line_ids"`
}

type saveUserRouteAccessRequest struct {
	AllowedRouteLineIds *[]int `json:"allowed_route_line_ids"`
	DeniedRouteLineIds  *[]int `json:"denied_route_line_ids"`
}

// resolveRequestRouteLineActor resolves the current user's live admin role from
// the database (avoiding stale session roles after promotion/demotion) and
// loads an atomic (access_mode, access_type) snapshot in a single LEFT JOIN.
func resolveRequestRouteLineActor(c *gin.Context) (model.RouteLineAccessActor, map[int]model.RouteLineAccessSnapshot, error) {
	actor := model.RouteLineAccessActor{}
	if c == nil {
		return actor, nil, nil
	}
	if rawUserId, exists := c.Get("id"); exists {
		if userId, ok := rawUserId.(int); ok && userId > 0 {
			actor.UserId = userId
		}
	}
	if actor.UserId > 0 {
		actor.IsAdmin = model.IsAdmin(actor.UserId)
		if actor.IsAdmin {
			return actor, nil, nil
		}
	}

	snapshots, err := model.GetUserRouteLineAccessSnapshots(actor.UserId, nil)
	if err != nil {
		return actor, nil, err
	}
	return actor, snapshots, nil
}

func AdminGetUserRouteAccess(c *gin.Context) {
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

	profile, err := model.GetUserRouteAccessProfile(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, userRouteAccessConfigDTO{
		UserId:              userId,
		IsAdmin:             target.Role >= common.RoleAdminUser,
		AllowedRouteLineIds: profile.AllowedRouteLineIds,
		DeniedRouteLineIds:  profile.DeniedRouteLineIds,
	})
}

func AdminUpdateUserRouteAccess(c *gin.Context) {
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

	req := saveUserRouteAccessRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if req.AllowedRouteLineIds == nil || req.DeniedRouteLineIds == nil {
		common.ApiErrorMsg(c, "allowed_route_line_ids and denied_route_line_ids are required")
		return
	}

	if err := model.SaveUserRouteAccess(userId, *req.AllowedRouteLineIds, *req.DeniedRouteLineIds); err != nil {
		common.ApiError(c, err)
		return
	}
	profile, err := model.GetUserRouteAccessProfile(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, userRouteAccessConfigDTO{
		UserId:              userId,
		IsAdmin:             target.Role >= common.RoleAdminUser,
		AllowedRouteLineIds: profile.AllowedRouteLineIds,
		DeniedRouteLineIds:  profile.DeniedRouteLineIds,
	})
}
