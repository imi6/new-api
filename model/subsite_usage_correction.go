package model

import (
	"context"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteUsageCorrection struct {
	ID                   int64  `json:"id" gorm:"primaryKey"`
	SiteID               int    `json:"site_id" gorm:"not null;index"`
	HoldID               int64  `json:"hold_id" gorm:"not null;uniqueIndex"`
	UserID               int    `json:"user_id" gorm:"not null"`
	TeamID               int    `json:"team_id" gorm:"not null;default:0"`
	ActorID              int    `json:"actor_id" gorm:"not null"`
	Reference            string `json:"reference" gorm:"size:100;not null"`
	Evidence             string `json:"evidence" gorm:"size:100;not null"`
	RemainingQuota       int    `json:"remaining_quota" gorm:"type:bigint;not null"`
	ReturnedQuota        int    `json:"returned_quota" gorm:"type:bigint;not null"`
	FloorUnits           int64  `json:"floor_units" gorm:"type:bigint;not null"`
	ProcurementUnits     int64  `json:"procurement_units" gorm:"type:bigint;not null"`
	GrossUnits           int64  `json:"gross_units" gorm:"type:bigint;not null"`
	ReversedUnits        int64  `json:"reversed_units" gorm:"type:bigint;not null"`
	RebateLossUnits      int64  `json:"rebate_loss_units" gorm:"type:bigint;not null"`
	RebateRecoveredUnits int64  `json:"rebate_recovered_units" gorm:"type:bigint;not null;default:0"`
	CreatedAt            int64  `json:"created_at"`
}

// CorrectSubsiteUsage 返还原消费多扣额度，原扣费、资金分摊和外部出款凭据继续可核对。
func CorrectSubsiteUsage(ctx context.Context, siteID, actorID int, input SubsiteUsageCorrection) error {
	if siteID <= 0 || actorID <= 0 || input.RemainingQuota < 0 || input.RemainingQuota > common.MaxWalletQuota ||
		!validSubsiteFinancialReference(input.Reference) || !validSubsiteFinancialReference(input.Evidence) ||
		!validSubsiteMoney(input.FloorUnits) || !validSubsiteMoney(input.ProcurementUnits) ||
		input.RemainingQuota == 0 && (input.FloorUnits != 0 || input.ProcurementUnits != 0) {
		return ErrSubsiteInvalidFinance
	}
	var tokenKey string
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var hold SubsiteWalletHold
		if err := tx.Select("user_id", "team_id").Where("site_id = ? AND reference = ? AND status = ?", siteID, input.Reference, "settled").Take(&hold).Error; err != nil {
			return err
		}
		var team SubsiteTeam
		if hold.TeamID > 0 {
			if err := lockForUpdate(tx).Where("site_id = ?", siteID).First(&team, hold.TeamID).Error; err != nil {
				return err
			}
		}
		wallet, lockedHold, err := lockSubsiteUsage(tx, siteID, hold.UserID, input.Reference)
		if err != nil {
			return err
		}
		hold = *lockedHold
		if hold.Status != "settled" || hold.TeamID != team.ID {
			return ErrSubsiteFinanceConflict
		}
		if input.RemainingQuota >= hold.Quota || input.FloorUnits > hold.FloorUnits || input.ProcurementUnits > hold.ProcurementUnits {
			return ErrSubsiteInvalidFinance
		}
		var existing SubsiteUsageCorrection
		result := tx.Where("hold_id = ?", hold.ID).Find(&existing)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			if existing.Evidence == input.Evidence && existing.RemainingQuota == input.RemainingQuota && existing.FloorUnits == input.FloorUnits && existing.ProcurementUnits == input.ProcurementUnits {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		correction := SubsiteUsageCorrection{SiteID: siteID, HoldID: hold.ID, UserID: hold.UserID, TeamID: hold.TeamID, ActorID: actorID,
			Reference: hold.Reference, Evidence: input.Evidence, RemainingQuota: input.RemainingQuota, ReturnedQuota: hold.Quota - input.RemainingQuota,
			FloorUnits: input.FloorUnits, ProcurementUnits: input.ProcurementUnits}
		var paid int
		if hold.BonusOnly {
			if hold.TeamID != 0 || hold.FloorUnits != 0 || hold.ProcurementUnits != 0 || hold.CommissionEligible ||
				wallet.BonusAvailable < 0 || wallet.BonusHeld < 0 {
				return ErrSubsiteFinanceConflict
			}
			if correction.ReturnedQuota > common.MaxWalletQuota-wallet.BonusAvailable-wallet.BonusHeld {
				return ErrWalletQuotaLimitExceeded
			}
			if err := tx.Model(wallet).Update("bonus_available", wallet.BonusAvailable+correction.ReturnedQuota).Error; err != nil {
				return err
			}
		} else {
			paid, err = reverseSubsiteUsageAllocationsTx(tx, &hold, wallet, &team, correction.RemainingQuota)
			if err != nil {
				return err
			}
		}
		if paid > 0 && hold.CommissionEligible {
			retail, err := SubsiteQuotaToMoneyUnits(input.RemainingQuota)
			if err != nil {
				return err
			}
			spread := subsiteProportion(max(0, retail-input.FloorUnits), int64(paid), int64(input.RemainingQuota))
			correction.GrossUnits = subsiteProportion(spread, int64(hold.CommissionBPS), 10000)
		}
		if err := tx.Create(&correction).Error; err != nil {
			return err
		}
		if !hold.BonusOnly {
			if err := reverseSubsiteUsageCommission(tx, &correction, paid, hold.RebateBPS, walletChanges); err != nil {
				return err
			}
		}
		tokenKey, err = adjustSubsiteTokenQuotaTx(tx, &hold, -correction.ReturnedQuota, false)
		if err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "usage_correction", SubjectID: int(correction.ID)}).Error
	})
	if err == nil {
		syncSubsiteTokenQuota(tokenKey)
	}
	return err
}

// reverseSubsiteUsageAllocationsTx 按原扣费顺序保留实收额度，归还超扣部分并返回实付消费额度。
func reverseSubsiteUsageAllocationsTx(tx *gorm.DB, hold *SubsiteWalletHold, wallet *SubsiteWallet, team *SubsiteTeam, remaining int) (int, error) {
	var allocations []SubsiteWalletAllocation
	if err := tx.Where("hold_id = ? AND consumed > 0", hold.ID).Order("batch_id ASC").Find(&allocations).Error; err != nil {
		return 0, err
	}
	paid := 0
	for _, allocation := range allocations {
		part := min(remaining, allocation.Consumed)
		remaining -= part
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ?", hold.SiteID, wallet.UserID).First(&batch, allocation.BatchID).Error; err != nil {
			return 0, err
		}
		if batch.DisputedAt > 0 {
			return 0, ErrSubsiteFinanceConflict
		}
		if batch.Source == "payment" {
			paid += part
		}
		reversed := allocation.Consumed - part
		if reversed == 0 {
			continue
		}
		if err := tx.Model(&allocation).Update("reversed_quota", reversed).Error; err != nil {
			return 0, err
		}
		if hold.TeamID > 0 {
			if err := creditSubsiteTeamCorrectionTx(tx, team, wallet, &batch, hold.ID, reversed); err != nil {
				return 0, err
			}
		} else if err := creditSubsiteCorrectionBatchTx(tx, wallet, &batch, hold.ID, reversed); err != nil {
			return 0, err
		}
	}
	if remaining != 0 {
		return 0, ErrSubsiteFinanceConflict
	}
	return paid, nil
}

// creditSubsiteCorrectionBatchTx 保存原资金关联，避免同一实付收入重复计提。
func creditSubsiteCorrectionBatchTx(tx *gorm.DB, wallet *SubsiteWallet, batch *SubsiteRechargeBatch, holdID int64, quota int) error {
	if quota > common.MaxWalletQuota-wallet.Available-wallet.Held {
		return ErrWalletQuotaLimitExceeded
	}
	var takeover int64
	if err := tx.Model(&SubsiteTakeover{}).Where("site_id = ? AND user_id = ?", wallet.SiteID, wallet.UserID).Count(&takeover).Error; err != nil {
		return err
	}
	if takeover > 0 {
		return ErrSubsiteFinanceConflict
	}
	rootBatch := batch.ID
	if batch.CorrectionBatchID > 0 {
		rootBatch = batch.CorrectionBatchID
	}
	credit := SubsiteRechargeBatch{SiteID: wallet.SiteID, UserID: wallet.UserID, Source: "usage_correction", OriginalQuota: quota, Available: quota,
		OrderNo: fmt.Sprintf("usage-correction:%d:%d", holdID, batch.ID), CorrectionBatchID: rootBatch, CreatedAt: common.GetTimestamp()}
	if err := tx.Create(&credit).Error; err != nil {
		return err
	}
	return tx.Model(wallet).Update("available", wallet.Available+quota).Error
}

// creditSubsiteTeamCorrectionTx 按原团队扣费批次归还额度，保留关闭时要返还的原出资人。
func creditSubsiteTeamCorrectionTx(tx *gorm.DB, team *SubsiteTeam, teamWallet *SubsiteWallet, batch *SubsiteRechargeBatch, holdID int64, quota int) error {
	var origin SubsiteRechargeBatch
	if err := tx.Where("site_id = ? AND user_id > 0", team.SiteID).First(&origin, batch.OriginBatchID).Error; err != nil {
		return err
	}
	if origin.DisputedAt > 0 {
		return ErrSubsiteFinanceConflict
	}
	rootBatch := origin.ID
	if origin.CorrectionBatchID > 0 {
		rootBatch = origin.CorrectionBatchID
	}
	personal := SubsiteRechargeBatch{SiteID: team.SiteID, UserID: origin.UserID, Source: "usage_correction", OriginalQuota: quota,
		OrderNo: fmt.Sprintf("team-correction:%d:%d", holdID, batch.ID), CorrectionBatchID: rootBatch, CreatedAt: common.GetTimestamp()}
	if team.Status == SubsiteClosed {
		wallet, err := lockSubsiteWallet(tx, team.SiteID, origin.UserID, false)
		if err != nil {
			return err
		}
		originalAllocation := *batch
		originalAllocation.CorrectionBatchID = rootBatch
		return creditSubsiteCorrectionBatchTx(tx, wallet, &originalAllocation, holdID, quota)
	}
	if quota > common.MaxWalletQuota-teamWallet.Available-teamWallet.Held {
		return ErrWalletQuotaLimitExceeded
	}
	personal.Transferred = quota
	if err := tx.Create(&personal).Error; err != nil {
		return err
	}
	teamCredit := SubsiteRechargeBatch{SiteID: team.SiteID, UserID: -team.ID, Source: "usage_correction", OriginalQuota: quota, Available: quota,
		OrderNo: personal.OrderNo + ":team", OriginBatchID: personal.ID, CorrectionBatchID: rootBatch, CreatedAt: personal.CreatedAt}
	if err := tx.Create(&teamCredit).Error; err != nil {
		return err
	}
	return tx.Model(teamWallet).Update("available", teamWallet.Available+quota).Error
}

func reverseSubsiteUsageCommission(tx *gorm.DB, correction *SubsiteUsageCorrection, paidQuota, rebateBPS int, walletChanges subsiteRebateWalletChanges) error {
	var entry SubsiteCommissionEntry
	result := tx.Where("site_id = ? AND hold_id = ?", correction.SiteID, correction.HoldID).Find(&entry)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	if correction.GrossUnits > entry.GrossUnits || entry.FrozenAt != 0 {
		return ErrSubsiteFinanceConflict
	}
	proposedQuota := int(subsiteProportion(int64(paidQuota), int64(rebateBPS), 10000))
	if err := tx.Model(&SubsiteInvitationRebate{}).Where("site_id = ? AND hold_id = ? AND finished_at = 0", correction.SiteID, correction.HoldID).
		Update("proposed_quota", gorm.Expr("CASE WHEN proposed_quota > ? THEN ? ELSE proposed_quota END", proposedQuota, proposedQuota)).Error; err != nil {
		return err
	}
	if entry.ConfirmedAt == 0 {
		return nil
	}
	transferIDs := tx.Model(&SubsiteWithdrawal{}).Select("transfer_id").Where("site_id = ? AND status IN ?", correction.SiteID, []string{"pending", "approved", "paying"})
	var reserved int64
	if err := tx.Model(&SubsiteCommissionTransferAllocation{}).Where("commission_id = ? AND transfer_id IN (?) AND amount_units > restored_units", entry.ID, transferIDs).Count(&reserved).Error; err != nil {
		return err
	}
	if reserved > 0 {
		return ErrSubsiteFinanceConflict
	}
	capUnits, cleared, err := calculateSubsiteCommissionCap(tx, &entry, common.GetTimestamp())
	if err != nil {
		return err
	}
	if !cleared {
		return ErrSubsiteFinanceConflict
	}
	var rebate SubsiteInvitationRebate
	if err := tx.Where("hold_id = ? AND site_id = ?", entry.HoldID, correction.SiteID).Find(&rebate).Error; err != nil {
		return err
	}
	recoveredUnits, lossUnits, err := reverseSubsiteRebateTx(tx, &entry, &rebate, capUnits, proposedQuota, walletChanges)
	if err != nil {
		return err
	}
	correction.ReversedUnits = max(0, entry.ConfirmedUnits-entry.ReversedUnits-max(0, capUnits-rebate.commissionShare()))
	correction.RebateLossUnits = lossUnits
	correction.RebateRecoveredUnits = recoveredUnits
	if err := tx.Model(&entry).Update("reversed_units", entry.ReversedUnits+correction.ReversedUnits).Error; err != nil {
		return err
	}
	return tx.Model(correction).Updates(map[string]any{"reversed_units": correction.ReversedUnits, "rebate_loss_units": correction.RebateLossUnits,
		"rebate_recovered_units": correction.RebateRecoveredUnits}).Error
}
