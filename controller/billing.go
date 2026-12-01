package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

func GetSubscription(c *gin.Context) {
	var remainQuota, usedQuota int64
	var err error
	var token *model.Token
	var expiredTime int64
	siteID := middleware.CurrentSubsiteID(c)
	teamID := common.GetContextKeyInt(c, constant.ContextKeyTokenTeamID)
	useTeamQuota := teamID > 0 && (!common.DisplayTokenStatEnabled || common.GetContextKeyBool(c, constant.ContextKeyTokenUnlimited))
	if useTeamQuota {
		if !common.GetContextKeyBool(c, constant.ContextKeyTokenAllowUserQuotaQuery) {
			rejectSubsiteDashboardBilling(c)
			return
		}
		var available int
		available, usedQuota, err = model.GetSubsiteTeamQuota(c.Request.Context(), siteID, c.GetInt("id"), teamID)
		remainQuota = int64(available)
	} else if siteID > 0 && teamID <= 0 {
		rejectSubsiteDashboardBilling(c)
		return
	} else if common.DisplayTokenStatEnabled {
		tokenId := c.GetInt("token_id")
		token, err = model.GetTokenById(tokenId)
		if err == nil {
			expiredTime = token.ExpiredTime
			remainQuota, usedQuota = int64(token.RemainQuota), int64(token.UsedQuota)
		}
	} else {
		userID := c.GetInt("id")
		var available, used int
		available, err = model.GetUserQuota(userID, false)
		if err == nil {
			used, err = model.GetUserUsedQuota(userID)
		}
		remainQuota, usedQuota = int64(available), int64(used)
	}
	if expiredTime <= 0 {
		expiredTime = 0
	}
	if err != nil {
		openAIError := types.OpenAIError{
			Message: common.PublicError(err).Error(),
			Type:    "upstream_error",
		}
		c.JSON(200, gin.H{
			"error": openAIError,
		})
		return
	}
	amount := float64(remainQuota) + float64(usedQuota)
	// OpenAI 兼容接口中的 *_USD 字段含义保持“额度单位”对应值：
	// 我们将其解释为以“站点展示类型”为准：
	// - USD: 直接除以 QuotaPerUnit
	// - CNY: 先转 USD 再乘汇率
	// - TOKENS: 直接使用 tokens 数量
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		amount = amount / common.QuotaPerUnit * operation_setting.USDExchangeRate
	case operation_setting.QuotaDisplayTypeTokens:
		// amount 保持 tokens 数值
	default:
		amount = amount / common.QuotaPerUnit
	}
	if token != nil && token.UnlimitedQuota {
		amount = 100000000
	}
	subscription := OpenAISubscriptionResponse{
		Object:             "billing_subscription",
		HasPaymentMethod:   true,
		SoftLimitUSD:       amount,
		HardLimitUSD:       amount,
		SystemHardLimitUSD: amount,
		AccessUntil:        expiredTime,
	}
	c.JSON(200, subscription)
	return
}

func GetUsage(c *gin.Context) {
	var quota int64
	var err error
	siteID := middleware.CurrentSubsiteID(c)
	teamID := common.GetContextKeyInt(c, constant.ContextKeyTokenTeamID)
	useTeamQuota := teamID > 0 && (!common.DisplayTokenStatEnabled || common.GetContextKeyBool(c, constant.ContextKeyTokenUnlimited))
	if useTeamQuota {
		if !common.GetContextKeyBool(c, constant.ContextKeyTokenAllowUserQuotaQuery) {
			rejectSubsiteDashboardBilling(c)
			return
		}
		_, quota, err = model.GetSubsiteTeamQuota(c.Request.Context(), siteID, c.GetInt("id"), teamID)
	} else if siteID > 0 && teamID <= 0 {
		rejectSubsiteDashboardBilling(c)
		return
	} else if common.DisplayTokenStatEnabled {
		var token *model.Token
		token, err = model.GetTokenById(c.GetInt("token_id"))
		if err == nil {
			quota = int64(token.UsedQuota)
		}
	} else {
		var used int
		used, err = model.GetUserUsedQuota(c.GetInt("id"))
		quota = int64(used)
	}
	if err != nil {
		openAIError := types.OpenAIError{
			Message: common.PublicError(err).Error(),
			Type:    "new_api_error",
		}
		c.JSON(200, gin.H{
			"error": openAIError,
		})
		return
	}
	amount := float64(quota)
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		amount = amount / common.QuotaPerUnit * operation_setting.USDExchangeRate
	case operation_setting.QuotaDisplayTypeTokens:
		// tokens 保持原值
	default:
		amount = amount / common.QuotaPerUnit
	}
	usage := OpenAIUsageResponse{
		Object:     "list",
		TotalUsage: amount * 100,
	}
	c.JSON(200, usage)
	return
}

func rejectSubsiteDashboardBilling(c *gin.Context) {
	c.JSON(http.StatusForbidden, gin.H{"error": types.OpenAIError{
		Message: common.TranslateMessage(c, "Access Forbidden"),
		Type:    "new_api_error",
	}})
}
