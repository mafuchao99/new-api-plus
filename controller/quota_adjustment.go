package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func GetQuotaAdjustments(c *gin.Context) {
	var query model.QuotaAdjustmentQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		common.ApiErrorMsg(c, "Invalid quota adjustment filters.")
		return
	}
	result, err := model.GetQuotaAdjustments(c.Request.Context(), query, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func GetSelfQuotaAdjustments(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		common.ApiErrorMsg(c, "Unauthorized.")
		return
	}
	var query model.QuotaAdjustmentQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		common.ApiErrorMsg(c, "Invalid quota adjustment filters.")
		return
	}
	query.UserID = userID
	query.Username = ""
	query.AdminUsername = ""

	result, err := model.GetQuotaAdjustments(c.Request.Context(), query, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}
