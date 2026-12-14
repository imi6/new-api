package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type WelfareWheelDrawRequest struct {
	Type string `json:"type" binding:"required"`
}

func GetWelfareWheel(c *gin.Context) {
	status, err := model.GetWelfareWheelStatus(c.GetInt("id"), middleware.CurrentSubsiteID(c), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, status)
}

func DoWelfareWheelDraw(c *gin.Context) {
	var request WelfareWheelDrawRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := model.DoWelfareWheelDraw(c.GetInt("id"), middleware.CurrentSubsiteID(c), request.Type, c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func AdminGetWelfareWheelPrizes(c *gin.Context) {
	config, err := model.GetWelfareWheelPrizeAdminConfig()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, config)
}

func AdminSaveWelfareWheelPrizes(c *gin.Context) {
	var request struct {
		model.WelfareWheelEligibilityUpdate
		NoPrizePercentage *int                           `json:"no_prize_percentage"`
		Prizes            []model.WelfareWheelPrizeInput `json:"prizes"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if request.NoPrizePercentage == nil || request.Prizes == nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := model.SaveWelfareWheelPrizeConfiguration(*request.NoPrizePercentage, request.Prizes, request.WelfareWheelEligibilityUpdate); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
