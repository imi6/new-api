package controller

import (
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// GetCheckinStatus 获取用户签到状态和历史记录
func GetCheckinStatus(c *gin.Context) {
	setting := operation_setting.GetCheckinSetting()
	minQuota, maxQuota, enabled := setting.MinQuota, setting.MaxQuota, setting.Enabled
	if siteID := middleware.CurrentSubsiteID(c); siteID > 0 {
		policy, err := model.GetSubsiteRewardPolicy(siteID)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		minQuota, maxQuota, enabled = policy.Checkin.Quota, policy.Checkin.Quota, policy.Checkin.Enabled
	}
	if !enabled {
		common.ApiErrorT(c, "Check-in feature is not enabled")
		return
	}
	userId := c.GetInt("id")
	// 获取月份参数，默认为当前月份
	month := c.DefaultQuery("month", time.Now().Format("2006-01"))

	stats, err := model.GetUserCheckinStats(userId, month)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"enabled":           enabled,
			"min_quota":         minQuota,
			"max_quota":         maxQuota,
			"stats":             stats,
			"business_date":     model.CheckinBusinessDate(time.Now()),
			"business_timezone": time.Local.String(),
		},
	})
}

// DoCheckin 执行用户签到
func DoCheckin(c *gin.Context) {
	userId := c.GetInt("id")

	checkin, err := model.UserCheckin(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage("Daily check-in, received {{quota}}", map[string]any{"quota": logger.FormatQuota(checkin.QuotaAwarded)}))
	common.ApiSuccessT(c, "Check-in successful", gin.H{
		"quota_awarded": checkin.QuotaAwarded,
		"checkin_date":  checkin.CheckinDate,
	})
}

// AdminGetCheckinRecords 管理员查询签到记录
// GET /api/user/checkin/admin?date=2026-11-03&p=1&page_size=20
func AdminGetCheckinRecords(c *gin.Context) {
	date := c.DefaultQuery("date", time.Now().Format("2006-01-02"))
	pageInfo := common.GetPageQuery(c)

	records, total, err := model.GetAdminCheckinRecords(date, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(records)
	common.ApiSuccess(c, pageInfo)
}
