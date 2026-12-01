package controller

import (
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func AdminListSubsitePaymentDisputes(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		query := model.DB.WithContext(c.Request.Context()).Where("site_id = ?", siteID)
		listSubsiteRows[model.SubsitePaymentDispute](c, query)
	}
}

func AdminOpenSubsitePaymentDispute(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		var req struct {
			OrderNo   string `json:"order_no"`
			Reference string `json:"reference"`
			Reason    string `json:"reason"`
		}
		if c.ShouldBindJSON(&req) != nil {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		err := model.OpenSubsitePaymentDispute(c.Request.Context(), siteID, c.GetInt("id"), req.OrderNo, req.Reference, req.Reason)
		subsiteMutationResult(c, err)
	}
}

func AdminResolveSubsitePaymentDispute(c *gin.Context) {
	siteID, disputeID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID == 0 || disputeID == 0 {
		return
	}
	var req struct {
		Evidence  string `json:"evidence"`
		LossMinor *int64 `json:"loss_minor"`
	}
	if c.ShouldBindJSON(&req) != nil || req.LossMinor == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.ResolveSubsitePaymentDispute(c.Request.Context(), siteID, c.GetInt("id"), disputeID, req.Evidence, *req.LossMinor)
	subsiteMutationResult(c, err)
}

func AdminApplySubsitePaymentDispute(c *gin.Context) {
	siteID, disputeID := subsiteParam(c, "id"), subsiteParam(c, "orderId")
	if siteID == 0 || disputeID == 0 {
		return
	}
	var req struct {
		Evidence     string `json:"evidence"`
		NetLossUnits *int64 `json:"net_loss_units"`
	}
	if c.ShouldBindJSON(&req) != nil || req.NetLossUnits == nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.ApplySubsitePaymentDispute(c.Request.Context(), siteID, c.GetInt("id"), disputeID, req.Evidence, *req.NetLossUnits)
	subsiteMutationResult(c, err)
}
