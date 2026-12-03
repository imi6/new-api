package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func AdminSubsiteSubscriptionOffers(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID <= 0 {
		return
	}
	var site model.Subsite
	if err := model.DB.WithContext(c.Request.Context()).Select("id", "status").First(&site, siteID).Error; err != nil {
		subsiteError(c, err)
		return
	}
	offers, err := model.ListSubsiteSubscriptionOffers(c.Request.Context(), siteID)
	if err != nil {
		subsiteError(c, err)
		return
	}
	var plans []model.SubscriptionPlan
	if err := model.DB.WithContext(c.Request.Context()).Select("id", "title", "price_amount", "enabled").
		Where("COALESCE(upgrade_group, '') = '' AND COALESCE(downgrade_group, '') = ''").Order("id DESC").Find(&plans).Error; err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"offers": offers, "plans": plans,
		"sales_enabled": site.Status == model.SubsiteActive && common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false)})
}

func AdminSubsiteSubscriptionOrders(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		orders := model.DB.WithContext(c.Request.Context()).Where("site_id = ?", siteID).Omit("provider_payload", "epay_merchant_id", "plan_snapshot")
		listSubsiteRows[model.SubscriptionOrder](c, orders)
	}
}

func AdminSubsiteSubscriptionSettlements(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		db := model.DB.WithContext(c.Request.Context())
		rows := model.SubsitePendingSubscriptionSettlements(db, siteID).Table(db.NamingStrategy.TableName("SubscriptionPreConsumeRecord")).
			Select("id", "request_id", "user_id", "user_subscription_id", "pre_consumed", "final_quota", "cycle_started_at", "updated_at")
		listSubsiteRows[model.SubsiteSubscriptionSettlement](c, rows)
	}
}

func AdminResolveSubsiteSubscriptionSettlement(c *gin.Context) {
	siteID, recordID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID <= 0 || recordID <= 0 {
		return
	}
	var req struct {
		Action   string `json:"action"`
		Evidence string `json:"evidence"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.ResolveSubsiteSubscriptionSettlement(c.Request.Context(), siteID, c.GetInt("id"), recordID, req.Action, req.Evidence)
	subsiteMutationResult(c, err)
}

func AdminConfirmSubsiteSubscriptionRefund(c *gin.Context) {
	siteID, orderID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID <= 0 || orderID <= 0 {
		return
	}
	var req struct {
		PaidMinor int64  `json:"paid_minor"`
		Version   int    `json:"version"`
		Evidence  string `json:"evidence"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.ConfirmSubsiteSubscriptionRefund(c.Request.Context(), siteID, orderID, c.GetInt("id"), req.PaidMinor, req.Version, req.Evidence)
	subsiteMutationResult(c, err)
}

func AdminStartSubsiteSubscriptionRefund(c *gin.Context) {
	siteID, orderID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID <= 0 || orderID <= 0 {
		return
	}
	var req struct {
		PaidMinor int64 `json:"paid_minor"`
		Version   int   `json:"version"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.StartSubsiteSubscriptionRefund(c.Request.Context(), siteID, orderID, c.GetInt("id"), req.PaidMinor, req.Version)
	subsiteMutationResult(c, err)
}

func AdminFailSubsiteSubscriptionRefund(c *gin.Context) {
	siteID, orderID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID <= 0 || orderID <= 0 {
		return
	}
	var req struct {
		Version  *int   `json:"version"`
		Evidence string `json:"evidence"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Version == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.FailSubsiteSubscriptionRefund(c.Request.Context(), siteID, orderID, c.GetInt("id"), *req.Version, req.Evidence)
	subsiteMutationResult(c, err)
}

func AdminSaveSubsiteSubscriptionOffers(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID <= 0 {
		return
	}
	var req struct {
		Offers []model.SubsiteSubscriptionOffer `json:"offers"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.MutateSubsite(c.Request.Context(), siteID, c.GetInt("id"), false, "subscription_offers", siteID, func(tx *gorm.DB, site *model.Subsite) error {
		return model.ReplaceSubsiteSubscriptionOffers(tx, site, req.Offers)
	})
	subsiteMutationResult(c, err)
}
