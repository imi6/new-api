package model

import (
	"context"
	"strings"

	"github.com/QuantumNous/new-api/common"
	commonRelay "github.com/QuantumNous/new-api/relay/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const subsiteHoldLeaseSeconds = 120

const SubsiteWalletBillingSource = "subsite_wallet"

type SubsiteHoldReviewItem struct {
	ID             int64  `json:"id"`
	UserID         int    `json:"user_id"`
	TeamID         int    `json:"team_id"`
	Reference      string `json:"reference"`
	Quota          int    `json:"quota"`
	CreatedAt      int64  `json:"created_at"`
	Status         string `json:"status"`
	ReviewedBy     int    `json:"reviewed_by"`
	ReviewEvidence string `json:"review_evidence"`
	KnownResult    bool   `json:"known_result"`
	CanReview      bool   `json:"can_review"`
	CanSettle      bool   `json:"can_settle"`
	CanWaive       bool   `json:"can_waive"`
	ExpectedQuota  *int   `json:"expected_quota,omitempty"`
}

type subsiteHoldReview struct {
	id       int64
	actor    int
	evidence string
	waive    bool
}

func RenewSubsiteHoldLease(ctx context.Context, siteID, userID int, reference string) (bool, error) {
	result := DB.WithContext(ctx).Model(&SubsiteWalletHold{}).
		Where("site_id = ? AND user_id = ? AND reference = ? AND status = ? AND task_id = 0 AND COALESCE(pending_settlement, '') = ''", siteID, userID, reference, "held").
		Update("lease_until", common.GetTimestamp()+subsiteHoldLeaseSeconds)
	return result.RowsAffected == 1, result.Error
}

func SubsiteHoldReviewQuery(db *gorm.DB, siteID int, now int64) *gorm.DB {
	return db.Model(&SubsiteWalletHold{}).Where("site_id = ?", siteID).
		Where("reviewed_by > 0 OR (status = ? AND (pending_settlement <> '' OR (task_id = 0 AND lease_until <= ? AND created_at <= ?)))",
			"held", now, now-subsiteHoldLeaseSeconds)
}

func FormatSubsiteHoldReviews(db *gorm.DB, holds []SubsiteWalletHold, now int64) ([]SubsiteHoldReviewItem, error) {
	items := make([]SubsiteHoldReviewItem, 0, len(holds))
	for _, hold := range holds {
		canReview := subsiteUnknownHoldReviewable(&hold, now)
		var linked bool
		if canReview {
			var err error
			linked, err = hasSubsiteHoldTask(db, &hold)
			if err != nil {
				return nil, err
			}
			canReview = !linked
		}
		var expectedQuota *int
		if hold.PendingSettlement != "" {
			var pending SubsiteUsageSettlement
			if err := common.UnmarshalJsonStr(hold.PendingSettlement, &pending); err != nil {
				return nil, err
			}
			expectedQuota = &pending.Quota
		}
		items = append(items, SubsiteHoldReviewItem{ID: hold.ID, UserID: hold.UserID, TeamID: hold.TeamID,
			Reference: hold.Reference, Quota: hold.Quota, CreatedAt: hold.CreatedAt, Status: hold.Status, ReviewedBy: hold.ReviewedBy,
			ReviewEvidence: hold.ReviewEvidence, KnownResult: hold.PendingSettlement != "" || linked,
			CanReview: canReview, CanSettle: canReview && hold.PricingSnapshot != "",
			CanWaive: hold.Status == "held" && hold.PricingSnapshot != "" && expectedQuota != nil && *expectedQuota > hold.Quota &&
				(hold.TaskID != 0 || hold.LeaseUntil <= now),
			ExpectedQuota: expectedQuota})
	}
	return items, nil
}

func subsiteUnknownHoldReviewable(hold *SubsiteWalletHold, now int64) bool {
	return hold.Status == "held" && hold.PendingSettlement == "" && hold.TaskID == 0 && hold.LeaseUntil <= now &&
		hold.CreatedAt <= now-subsiteHoldLeaseSeconds
}

// 复核前检查已收到的提交回执和旧版本仍未显式关联的任务。
func hasSubsiteHoldTask(db *gorm.DB, hold *SubsiteWalletHold) (bool, error) {
	var submission SubsiteTaskSubmission
	result := db.Select("id").Where("site_id = ? AND user_id = ? AND reference = ? AND received_at > 0",
		hold.SiteID, hold.UserID, hold.Reference).Limit(1).Find(&submission)
	if result.Error != nil || result.RowsAffected > 0 {
		return result.RowsAffected > 0, result.Error
	}
	if hold.PricingSnapshot != "" {
		return false, nil
	}
	var afterID int64
	for {
		var tasks []Task
		if err := db.Select("id", "private_data").Where("site_id = ? AND user_id = ? AND created_at >= ? AND id > ?",
			hold.SiteID, hold.UserID, hold.CreatedAt, afterID).Order("id ASC").Limit(100).Find(&tasks).Error; err != nil {
			return false, err
		}
		for _, task := range tasks {
			if bc := task.PrivateData.BillingContext; bc != nil && bc.SubsiteReference == hold.Reference {
				return true, nil
			}
			afterID = task.ID
		}
		if len(tasks) < 100 {
			return false, nil
		}
	}
}

func ResolveSubsiteWalletHold(ctx context.Context, siteID int, holdID int64, actor int, action string, quota *int, evidence string) error {
	evidence = strings.TrimSpace(evidence)
	if siteID <= 0 || holdID <= 0 || actor <= 0 || evidence == "" || len(evidence) > 512 {
		return ErrSubsiteInvalidFinance
	}
	var actual int
	switch action {
	case "settle":
		if quota == nil || *quota < 0 || *quota > common.MaxWalletQuota {
			return ErrSubsiteInvalidFinance
		}
		actual = *quota
	case "release", "waive":
		if quota != nil {
			return ErrSubsiteInvalidFinance
		}
	default:
		return ErrSubsiteInvalidFinance
	}
	var hold SubsiteWalletHold
	if err := DB.WithContext(ctx).Select("reference", "user_id").Where("site_id = ?", siteID).First(&hold, holdID).Error; err != nil {
		return err
	}
	return finishSubsiteHold(SubsiteUsageSettlement{SiteID: siteID, UserID: hold.UserID, Reference: hold.Reference, Quota: actual},
		action == "release", subsiteHoldReview{id: holdID, actor: actor, evidence: evidence, waive: action == "waive"})
}

// SubsiteUsageForQuote 按原请求的报价折算已核实的实际扣费。
func SubsiteUsageForQuote(siteID, userID, tokenID int, reference string, actual int, quote commonRelay.SubsiteRequestQuote) (SubsiteUsageSettlement, error) {
	saleUnits, err := SubsiteQuotaToMoneyUnits(actual)
	if err != nil {
		return SubsiteUsageSettlement{}, err
	}
	if quote.GroupID <= 0 || !validSubsiteRatio(quote.RetailRatio) ||
		(!quote.SelfOperated && (!validSubsiteRatio(quote.FloorRatio) || quote.BonusOnly)) ||
		(quote.SelfOperated && (quote.FloorRatio != 0 || quote.ProcurementRate != nil)) ||
		(quote.ProcurementRate != nil && !validSubsiteRatio(*quote.ProcurementRate)) {
		return SubsiteUsageSettlement{}, ErrSubsiteInvalidFinance
	}
	baseUnits, remainder := decimal.NewFromInt(saleUnits).
		Mul(decimal.NewFromFloat(quote.FloorRatio)).QuoRem(decimal.NewFromFloat(quote.RetailRatio), 0)
	if !remainder.IsZero() {
		baseUnits = baseUnits.Add(decimal.NewFromInt(1))
	}
	floor, err := common.WalletQuotaFromDecimalStrict(baseUnits)
	if err != nil {
		return SubsiteUsageSettlement{}, err
	}
	var procurement int
	if quote.ProcurementRate != nil {
		units, remaining := decimal.NewFromInt(saleUnits).
			Mul(decimal.NewFromFloat(*quote.ProcurementRate)).QuoRem(decimal.NewFromFloat(quote.RetailRatio), 0)
		if !remaining.IsZero() {
			units = units.Add(decimal.NewFromInt(1))
		}
		procurement, err = common.WalletQuotaFromDecimalStrict(units)
		if err != nil {
			return SubsiteUsageSettlement{}, err
		}
	}
	return SubsiteUsageSettlement{
		SiteID: siteID, UserID: userID, TokenID: tokenID, Reference: reference, Quota: actual,
		FloorUnits: int64(floor), ProcurementUnits: int64(procurement), CommissionEligible: quote.ProcurementRate != nil || quote.SelfOperated && !quote.BonusOnly,
		GroupID: quote.GroupID, GroupName: quote.GroupName, QuoteRevision: quote.Revision,
		RetailRatio: quote.RetailRatio, FloorRatio: quote.FloorRatio,
	}, nil
}
