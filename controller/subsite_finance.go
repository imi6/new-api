package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type subsiteOperatingRequest struct {
	TargetUserID int    `json:"target_user_id"`
	Quota        int    `json:"quota"`
	Count        int    `json:"count"`
	ExpiresAt    int64  `json:"expires_at"`
	Source       string `json:"source"`
	Reference    string `json:"reference"`
	Remark       string `json:"remark"`
}

func TransferSubsiteOperatingQuota(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req subsiteOperatingRequest
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.TransferSubsiteOperatingQuota(siteID, c.GetInt("id"), req.TargetUserID, req.Quota, req.Source, req.Reference)
	subsiteTransferMutationResult(c, req.Source, err)
}

func ListSubsiteRedeemCodes(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	page := affiliateCashPage(c)
	rows, total, err := model.ListOwnedSubsiteRedeemCodes(c.Request.Context(), siteID, c.GetInt("id"), c.Query("kind"), page)
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(rows)
	common.ApiSuccess(c, page)
}

func CreateSubsiteRedeemCodes(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		subsiteOperatingRequest
		Kind string `json:"kind"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	var codes []model.SubsiteRedeemCode
	var err error
	switch req.Kind {
	case "", "standard":
		codes, err = model.CreateSubsiteRedeemCodes(siteID, c.GetInt("id"), req.Quota, req.Count, req.ExpiresAt, req.Source, req.Reference, req.Remark)
	case model.SubsiteRedeemKindBonus:
		if req.Source != "" {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		codes, err = model.CreateSubsiteBonusCodes(siteID, c.GetInt("id"), req.Quota, req.Count, req.ExpiresAt, req.Reference, req.Remark)
	default:
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, codes)
}

func RevokeSubsiteRedeemCode(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	if codeID := subsiteParam(c, "orderId"); codeID > 0 {
		subsiteMutationResult(c, model.RevokeSubsiteRedeemCode(siteID, c.GetInt("id"), int64(codeID)))
	}
}

func ListSubsiteWithdrawals(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	ownerID := 0
	if c.FullPath() == "/api/subsites/:id/owner/withdrawals" {
		ownerID = c.GetInt("id")
		if ownerID <= 0 {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
	}
	page := affiliateCashPage(c)
	rows, total, err := model.ListSubsiteWithdrawals(siteID, ownerID, page)
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(rows)
	common.ApiSuccess(c, page)
}

func GetSubsiteWithdrawalDetail(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		siteID := subsiteParam(c, "id")
		orderID := subsiteParam(c, "orderId")
		if siteID == 0 || orderID == 0 {
			return
		}
		ownerID := 0
		if !admin {
			ownerID = c.GetInt("id")
			if ownerID <= 0 {
				common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("You do not have permission to perform this action."))
				return
			}
		}
		detail, err := model.GetSubsiteWithdrawalDetail(c.Request.Context(), siteID, int64(orderID), ownerID, admin)
		if err != nil {
			subsiteError(c, err)
			return
		}
		common.ApiSuccess(c, detail)
	}
}

func AdminListSubsiteWithdrawals(c *gin.Context) {
	page := affiliateCashPage(c)
	if err := model.ListAllSubsiteWithdrawals(c.Request.Context(), c.Query("status"), page); err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, page)
}

func AdminGetSubsiteWithdrawalSummary(c *gin.Context) {
	summary, err := model.GetSubsiteWithdrawalSummary(c.Request.Context())
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func PreviewSubsiteWithdrawal(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req model.AffiliateWithdrawalRequest
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	preview, err := model.PreviewSubsiteWithdrawal(siteID, c.GetInt("id"), req)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, preview)
}

func GetSubsiteWithdrawalConfig(c *gin.Context) {
	getSubsiteWithdrawalConfig(c, false)
}

func AdminGetSubsiteWithdrawalConfig(c *gin.Context) {
	getSubsiteWithdrawalConfig(c, true)
}

func getSubsiteWithdrawalConfig(c *gin.Context, admin bool) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var site model.Subsite
	query := model.DB.WithContext(c.Request.Context()).Select("id", "status", "withdrawals_enabled").Where("id = ?", siteID)
	if !admin {
		query = query.Where("owner_id = ?", c.GetInt("id"))
	}
	if err := query.First(&site).Error; err != nil {
		subsiteError(c, err)
		return
	}
	config, err := model.GetAffiliateCashSettings()
	if err != nil {
		subsiteError(c, err)
		return
	}
	config.WithdrawalEnabled = config.SubsiteWithdrawalAvailable() && site.AllowsCommissionWithdrawals()
	common.ApiSuccess(c, config)
}

func CreateSubsiteWithdrawal(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req model.AffiliateWithdrawalRequest
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	order, err := model.CreateSubsiteWithdrawal(siteID, c.GetInt("id"), req)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, order)
}

func ActOnSubsiteWithdrawal(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		siteID := subsiteParam(c, "id")
		if siteID == 0 {
			return
		}
		orderID := subsiteParam(c, "orderId")
		if orderID == 0 {
			return
		}
		var req model.AffiliateWithdrawalAction
		if c.ShouldBindJSON(&req) != nil {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		order, err := model.ActOnSubsiteWithdrawal(siteID, int64(orderID), c.GetInt("id"), admin, req)
		if err != nil {
			subsiteError(c, err)
			return
		}
		common.ApiSuccess(c, order)
	}
}

func AdminClearSubsiteRecharge(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		OrderNo   string `json:"order_no"`
		NetUnits  *int64 `json:"net_units"`
		ClearedAt int64  `json:"cleared_at"`
	}
	if c.ShouldBindJSON(&req) != nil || req.NetUnits == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	subsiteMutationResult(c, model.MarkSubsiteRechargeCleared(siteID, c.GetInt("id"), req.OrderNo, *req.NetUnits, req.ClearedAt))
}

func AdminListSubsiteRecharges(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.SubsiteRechargeBatch](c, model.DB.Where("site_id = ? AND source = ? AND user_id > 0 AND origin_batch_id = 0", siteID, "payment"))
	}
}

func AdminListSubsiteRefunds(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.SubsiteRefund](c, model.DB.Where("site_id = ?", siteID))
	}
}

func AdminGetSubsiteRewards(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	policy, err := model.GetSubsiteRewardPolicy(siteID)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, policy)
}

func AdminSaveSubsiteRewards(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var policy model.SubsiteRewardPolicy
	if c.ShouldBindJSON(&policy) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	subsiteMutationResult(c, model.SaveSubsiteRewardPolicy(siteID, c.GetInt("id"), policy))
}

func AdminReserveSubsiteRefund(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		UserID    int    `json:"user_id"`
		OrderNo   string `json:"order_no"`
		Reference string `json:"reference"`
		Quota     int    `json:"quota"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	refund, err := model.ReserveSubsiteRefund(siteID, req.UserID, req.OrderNo, req.Reference, req.Quota)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, refund)
}

func AdminListSubsiteUsageCorrections(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.SubsiteUsageCorrection](c, model.DB.Where("site_id = ?", siteID))
	}
}

func AdminListSubsiteWalletHolds(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	db := model.DB.WithContext(c.Request.Context())
	page := common.GetPageQuery(c)
	page.Page = min(max(page.Page, 1), 1000000)
	page.PageSize = min(max(page.PageSize, 1), 100)
	now := common.GetTimestamp()
	query := model.SubsiteHoldReviewQuery(db, siteID, now)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		subsiteError(c, err)
		return
	}
	var holds []model.SubsiteWalletHold
	if err := query.Order("id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&holds).Error; err != nil {
		subsiteError(c, err)
		return
	}
	items, err := model.FormatSubsiteHoldReviews(db, holds, now)
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

func AdminResolveSubsiteWalletHold(c *gin.Context) {
	siteID, holdID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID == 0 || holdID == 0 {
		return
	}
	var req struct {
		Action   string `json:"action"`
		Quota    *int   `json:"quota"`
		Evidence string `json:"evidence"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalidFinance)
		return
	}
	subsiteMutationResult(c, model.ResolveSubsiteWalletHold(c.Request.Context(), siteID, int64(holdID),
		c.GetInt("id"), req.Action, req.Quota, req.Evidence))
}

func AdminCorrectSubsiteUsage(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID <= 0 {
		return
	}
	var req struct {
		Reference        string `json:"reference"`
		RemainingQuota   *int   `json:"remaining_quota"`
		FloorUnits       *int64 `json:"floor_units"`
		ProcurementUnits *int64 `json:"procurement_units"`
		Evidence         string `json:"evidence"`
	}
	if c.ShouldBindJSON(&req) != nil || req.RemainingQuota == nil || req.FloorUnits == nil || req.ProcurementUnits == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.CorrectSubsiteUsage(c.Request.Context(), siteID, c.GetInt("id"), model.SubsiteUsageCorrection{
		Reference: req.Reference, RemainingQuota: *req.RemainingQuota, FloorUnits: *req.FloorUnits, ProcurementUnits: *req.ProcurementUnits, Evidence: req.Evidence,
	})
	subsiteMutationResult(c, err)
}

func AdminStartSubsiteRefund(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		UserID    int    `json:"user_id"`
		Reference string `json:"reference"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	subsiteMutationResult(c, model.StartSubsiteRefund(siteID, req.UserID, c.GetInt("id"), req.Reference))
}

func AdminResolveSubsiteRefund(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		UserID    int    `json:"user_id"`
		Reference string `json:"reference"`
		Evidence  string `json:"evidence"`
		Paid      *bool  `json:"paid"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Paid == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	subsiteMutationResult(c, model.ResolveSubsiteRefund(siteID, req.UserID, c.GetInt("id"), req.Reference, req.Evidence, *req.Paid))
}
