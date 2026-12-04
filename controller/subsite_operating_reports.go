package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func AdminGetSubsiteOverview(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	owner, ok := adminSubsiteReadOwner(c, id)
	if !ok {
		return
	}
	overview, err := model.GetOwnedSubsiteOverview(c.Request.Context(), id, owner)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

func AdminGetSubsiteCommission(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	owner, ok := adminSubsiteReadOwner(c, id)
	if !ok {
		return
	}
	summary, err := model.ReadSubsiteCommissionSummary(c.Request.Context(), id, owner)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func AdminListSubsiteCommissionEntries(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		listSubsiteRows[model.SubsiteCommissionEntry](c, model.DB.Where("site_id = ?", id))
	}
}

func AdminListSubsiteTransfers(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		type transferReport struct {
			ID        int64  `json:"id"`
			OwnerID   int    `json:"owner_id"`
			UserID    int    `json:"user_id"`
			Quota     int    `json:"quota"`
			Source    string `json:"source"`
			CreatedAt int64  `json:"created_at"`
		}
		query := model.DB.Model(&model.SubsiteOperatingCredit{}).
			Where("site_id = ? AND user_id > 0", id).
			Select("id", "owner_id", "user_id", "quota", "source", "created_at")
		listSubsiteQueryRows[transferReport](c, query)
	}
}

// 实际到期后立即显示过期；资金退还仍由独立的到期任务处理。
const reportedCodeStatus = "CASE WHEN c.status = 'unused' AND c.expires_at > 0 AND c.expires_at <= ? THEN 'expired' ELSE c.status END"

func AdminSubsiteRedeemCodeSummary(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	type codeCount struct {
		Kind   string `json:"kind"`
		Status string `json:"status"`
		Total  int64  `json:"total"`
	}
	rows := []codeCount{}
	db := model.DB.WithContext(c.Request.Context())
	codes := db.Table(db.NamingStrategy.TableName("SubsiteRedeemCode")+" AS c").Where("c.site_id = ?", id).
		Select("COALESCE(c.kind, '') AS kind, "+reportedCodeStatus+" AS status", common.GetTimestamp())
	err := db.Table("(?) AS codes", codes).Select("kind, status, COUNT(*) AS total").
		Group("kind, status").Scan(&rows).Error
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, rows)
}

func AdminListSubsiteRedeemCodes(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	type codeReport struct {
		ID          int64  `json:"id"`
		OperationID int64  `json:"operation_id"`
		Quota       int    `json:"quota"`
		Status      string `json:"status"`
		ExpiresAt   int64  `json:"expires_at"`
		UsedBy      int    `json:"used_by"`
		UsedAt      int64  `json:"used_at"`
		Remark      string `json:"remark"`
		OwnerID     int    `json:"owner_id"`
		Source      string `json:"source"`
		CreatedAt   int64  `json:"created_at"`
	}
	db := model.DB
	query := db.Table(db.NamingStrategy.TableName("SubsiteRedeemCode")+" AS c").
		Joins("LEFT JOIN "+db.NamingStrategy.TableName("SubsiteOperatingCredit")+" AS o ON o.id = c.operation_id AND o.site_id = c.site_id").
		Select("c.id AS id, c.operation_id, c.quota, "+reportedCodeStatus+" AS status, c.expires_at, c.used_by, c.used_at, c.remark, o.owner_id, o.source, o.created_at", common.GetTimestamp()).
		Where("c.site_id = ?", id)
	switch c.Query("kind") {
	case "", "standard":
		query = query.Where("(c.kind IS NULL OR c.kind = '')")
	case model.SubsiteRedeemKindBonus:
		query = query.Where("c.kind = ?", model.SubsiteRedeemKindBonus)
	default:
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	listSubsiteQueryRows[codeReport](c, db.Table("(?) AS codes", query))
}
