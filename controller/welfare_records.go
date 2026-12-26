package controller

import (
	"math"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func welfareRecordPage(c *gin.Context) *common.PageInfo {
	page := common.GetPageQuery(c)
	if page.PageSize <= 0 || page.Page <= 0 || page.Page > math.MaxInt/page.PageSize {
		common.ApiErrorT(c, "Invalid parameters")
		return nil
	}
	return page
}

func ListMyWelfareWheelPrizes(c *gin.Context) {
	page := welfareRecordPage(c)
	if page == nil {
		return
	}
	if err := model.ListWelfareWheelPrizes(c.Request.Context(), c.GetInt("id"), middleware.CurrentSubsiteID(c), page); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, page)
}

func RedeemMyWelfareWheelPrize(c *gin.Context) {
	drawID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || drawID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	quota, err := model.RedeemWelfareWheelPrize(c.Request.Context(), c.GetInt("id"), middleware.CurrentSubsiteID(c), drawID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"quota": quota})
}

func AdminListWelfareWheelDraws(c *gin.Context) {
	page := welfareRecordPage(c)
	if page == nil {
		return
	}
	var filter model.WelfareWheelLedgerFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	ledger, err := model.ListWelfareWheelDraws(c.Request.Context(), filter, page)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, ledger)
}
