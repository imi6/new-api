package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func GetMySubsiteApplicationFee(c *gin.Context) {
	offer, err := model.GetSubsiteApplicationFeeOffer(c.Request.Context(), c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, offer)
}

func WithdrawMySubsiteApplication(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	application, err := model.WithdrawSubsiteApplication(c.Request.Context(), id, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, application)
}

func AdminGetSubsiteApplicationFee(c *gin.Context) {
	settings, err := model.GetSubsiteApplicationFeeSettings(c.Request.Context())
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, settings)
}

func AdminUpdateSubsiteApplicationFee(c *gin.Context) {
	var settings model.SubsiteApplicationFeeSettings
	if c.ShouldBindJSON(&settings) != nil || settings.Version == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	subsiteMutationResult(c, model.SaveSubsiteApplicationFeeSettings(c.Request.Context(), c.GetInt("id"), settings))
}
