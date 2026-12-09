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
