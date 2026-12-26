package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type WelfareWheelDrawRequest struct {
	Type      string `json:"type" binding:"required"`
	RequestID string `json:"request_id"`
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
	result, err := model.DoWelfareWheelDrawWithRequest(c.GetInt("id"), middleware.CurrentSubsiteID(c), request.Type, c.ClientIP(), request.RequestID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func GetWelfareWheelDrawResult(c *gin.Context) {
	result, err := model.GetWelfareWheelDrawResult(c.GetInt("id"), middleware.CurrentSubsiteID(c), c.Query("request_id"))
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
	// 独立暂停不保存表单中尚未提交的奖品、库存或活动配置。
	if request.Paused != nil && request.NoPrizePercentage == nil && request.Prizes == nil &&
		request.WelfareWheelEligibilityUpdate == (model.WelfareWheelEligibilityUpdate{Paused: request.Paused}) {
		if err := model.SetWelfareWheelPaused(*request.Paused); err != nil {
			common.ApiError(c, err)
			return
		}
		common.ApiSuccess(c, nil)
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
