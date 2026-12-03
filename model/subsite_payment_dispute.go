package model

import (
	"context"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsitePaymentDispute struct {
	ID                 int    `json:"id" gorm:"primaryKey"`
	SiteID             int    `json:"site_id" gorm:"not null;index"`
	BatchID            int64  `json:"batch_id" gorm:"not null;index"`
	OrderNo            string `json:"order_no" gorm:"size:100;not null"`
	Reference          string `json:"reference" gorm:"size:100;not null;uniqueIndex"`
	Reason             string `json:"reason" gorm:"size:512;not null"`
	Status             string `json:"status" gorm:"size:16;not null"`
	Evidence           string `json:"evidence" gorm:"size:100"`
	LossMinor          int64  `json:"loss_minor" gorm:"type:bigint;not null;default:0"`
	NetLossUnits       int64  `json:"net_loss_units" gorm:"type:bigint;not null;default:0"`
	SettlementEvidence string `json:"settlement_evidence" gorm:"size:100"`
	CreatedAt          int64  `json:"created_at"`
	ResolvedAt         int64  `json:"resolved_at"`
}

// SubsiteDisputeCorrection 逐笔关联原佣金和已发奖励，保留原清算、划转、打款记录。
type SubsiteDisputeCorrection struct {
	DisputeID            int   `json:"dispute_id" gorm:"primaryKey;autoIncrement:false"`
	CommissionID         int64 `json:"commission_id" gorm:"primaryKey;autoIncrement:false"`
	ReversedUnits        int64 `json:"reversed_units" gorm:"type:bigint;not null"`
	RebateLossUnits      int64 `json:"rebate_loss_units" gorm:"type:bigint;not null"`
	RebateRecoveredUnits int64 `json:"rebate_recovered_units" gorm:"type:bigint;not null;default:0"`
}

func OpenSubsitePaymentDispute(ctx context.Context, siteID, actorID int, orderNo, reference, reason string) error {
	reason = strings.TrimSpace(reason)
	if siteID <= 0 || actorID <= 0 || !validSubsiteFinancialReference(orderNo) || !validSubsiteFinancialReference(reference) || reason == "" || len(reason) > 512 {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var existing SubsitePaymentDispute
		err := tx.Where("reference = ?", reference).Take(&existing).Error
		if err == nil {
			if existing.SiteID != siteID || existing.OrderNo != orderNo || existing.Reason != reason {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND order_no = ? AND origin_batch_id = 0 AND source = ?", siteID, orderNo, "payment").Take(&batch).Error; err != nil {
			return err
		}
		var pending int64
		if err := tx.Model(&SubsitePaymentDispute{}).Where("site_id = ? AND batch_id = ? AND status IN ?", siteID, batch.ID, []string{"open", "loss_review"}).Count(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return ErrSubsiteFinanceConflict
		}
		now := common.GetTimestamp()
		dispute := SubsitePaymentDispute{SiteID: siteID, BatchID: batch.ID, OrderNo: orderNo, Reference: reference, Reason: reason, Status: "open", CreatedAt: now}
		if err := tx.Create(&dispute).Error; err != nil {
			return err
		}
		frozenAt := batch.DisputedAt
		if frozenAt == 0 {
			frozenAt = now
		}
		if err := updateSubsiteDisputeFreezeTx(tx, siteID, batch.ID, frozenAt); err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "payment_dispute_open", SubjectID: dispute.ID}).Error
	})
}

// ResolveSubsitePaymentDispute 登记本次原币损失。无损结案保留此前核销造成的冻结。
func ResolveSubsitePaymentDispute(ctx context.Context, siteID, actorID, disputeID int, evidence string, lossMinor int64) error {
	if siteID <= 0 || actorID <= 0 || disputeID <= 0 || !validSubsiteFinancialReference(evidence) || lossMinor < 0 {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var dispute SubsitePaymentDispute
		if err := lockForUpdate(tx).Where("site_id = ?", siteID).First(&dispute, disputeID).Error; err != nil {
			return err
		}
		if dispute.Status != "open" {
			if dispute.Evidence == evidence && dispute.LossMinor == lossMinor {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ?", siteID).First(&batch, dispute.BatchID).Error; err != nil {
			return err
		}
		status := "loss_review"
		if lossMinor == 0 {
			status = "cleared"
			var applied int64
			if err := tx.Model(&SubsitePaymentDispute{}).Where("site_id = ? AND batch_id = ? AND status = ?", siteID, batch.ID, "applied").Count(&applied).Error; err != nil {
				return err
			}
			if applied == 0 {
				if err := updateSubsiteDisputeFreezeTx(tx, siteID, batch.ID, 0); err != nil {
					return err
				}
			} else if err := releaseSubsiteDisputeCommissions(tx, siteID, batch.ID); err != nil {
				return err
			}
		} else {
			if err := ensureUnusedSubsitePaymentEvidenceTx(tx, siteID, batch.ID, evidence); err != nil {
				return err
			}
			if err := validateSubsiteDisputeLossMinor(tx, &batch, lossMinor); err != nil {
				return err
			}
		}
		if err := tx.Model(&dispute).Updates(map[string]any{"status": status, "evidence": evidence, "loss_minor": lossMinor, "resolved_at": common.GetTimestamp()}).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "payment_dispute_review", SubjectID: dispute.ID}).Error
	})
}

// validateSubsiteDisputeLossMinor 预留已支付及在途原路退款金额，防止同一笔实付被重复核销。
func validateSubsiteDisputeLossMinor(tx *gorm.DB, batch *SubsiteRechargeBatch, lossMinor int64) error {
	var applied, refunded int64
	if err := tx.Model(&SubsitePaymentDispute{}).Where("site_id = ? AND batch_id = ? AND status = ?", batch.SiteID, batch.ID, "applied").
		Select("COALESCE(SUM(loss_minor), 0)").Scan(&applied).Error; err != nil {
		return err
	}
	if err := tx.Model(&SubsiteRefund{}).Where("site_id = ? AND batch_id = ? AND status IN ?", batch.SiteID, batch.ID, []string{"pending", "processing", "refunded"}).
		Select("COALESCE(SUM(paid_minor), 0)").Scan(&refunded).Error; err != nil {
		return err
	}
	if !validSubsiteMoney(batch.PaidMinor) || applied < 0 || refunded < 0 || applied > batch.PaidMinor || refunded > batch.PaidMinor-applied || lossMinor > batch.PaidMinor-applied-refunded {
		return ErrSubsiteInvalidFinance
	}
	return nil
}

// ApplySubsitePaymentDispute 核销本次实际清算净损失，并按累计净损失重算原分配。
func ApplySubsitePaymentDispute(ctx context.Context, siteID, actorID, disputeID int, evidence string, netLossUnits int64) error {
	if siteID <= 0 || actorID <= 0 || disputeID <= 0 || !validSubsiteFinancialReference(evidence) || !validSubsiteMoney(netLossUnits) {
		return ErrSubsiteInvalidFinance
	}
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var dispute SubsitePaymentDispute
		if err := lockForUpdate(tx).Where("site_id = ?", siteID).First(&dispute, disputeID).Error; err != nil {
			return err
		}
		if dispute.Status == "applied" && dispute.NetLossUnits == netLossUnits && dispute.SettlementEvidence == evidence {
			return nil
		}
		if dispute.Status != "loss_review" || dispute.LossMinor == 0 {
			return ErrSubsiteFinanceConflict
		}
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ?", siteID).First(&batch, dispute.BatchID).Error; err != nil {
			return err
		}
		if batch.ClearedAt == 0 || batch.OriginalQuota <= 0 || batch.DisputedAt == 0 || !validSubsiteMoney(batch.NetUnits) ||
			batch.NetLossUnits < 0 || batch.NetLossUnits > batch.NetUnits || netLossUnits > batch.NetUnits-batch.NetLossUnits {
			return ErrSubsiteFinanceConflict
		}
		if err := validateSubsiteDisputeLossMinor(tx, &batch, dispute.LossMinor); err != nil {
			return err
		}
		totalNetLoss := batch.NetLossUnits + netLossUnits
		var refunds []SubsiteRefund
		if err := lockForUpdate(tx).Where("site_id = ? AND batch_id = ? AND status IN ?", siteID, batch.ID, subsiteUnresolvedRefundStatuses).
			Order("id ASC").Find(&refunds).Error; err != nil {
			return err
		}
		for _, refund := range refunds {
			if refund.Status != "queued" {
				return ErrSubsiteFinanceConflict
			}
			// 未领取的退款可以结束，同源额度继续受支付争议冻结。
			if err := finishSubsiteRefundTx(tx, &refund, actorID, "payment_dispute:"+dispute.Reference, "failed"); err != nil {
				return err
			}
		}
		var batches []SubsiteRechargeBatch
		if err := subsiteDisputeBatches(lockForUpdate(tx), siteID, batch.ID).Order("id ASC").Find(&batches).Error; err != nil {
			return err
		}
		for _, affected := range batches {
			if affected.Held != 0 || affected.DisputedAt == 0 {
				return ErrSubsiteFinanceConflict
			}
			loss := totalNetLoss
			if affected.ID != batch.ID && affected.Source == "payment" {
				remainingNet := subsiteProportion(batch.NetUnits-totalNetLoss, int64(affected.OriginalQuota), int64(batch.OriginalQuota))
				loss = max(0, affected.NetUnits-remainingNet)
			} else if affected.ID != batch.ID {
				continue
			}
			if affected.NetLossUnits < 0 || loss < affected.NetLossUnits || loss > affected.NetUnits {
				return ErrSubsiteFinanceConflict
			}
			if err := tx.Model(&affected).Update("net_loss_units", loss).Error; err != nil {
				return err
			}
		}
		affected := subsiteDisputeCommissions(tx, siteID, batch.ID)
		transferIDs := tx.Model(&SubsiteWithdrawal{}).Select("transfer_id").Where("site_id = ? AND status IN ?", siteID, []string{"pending", "approved", "paying"})
		var reserved int64
		if err := tx.Model(&SubsiteCommissionTransferAllocation{}).Where("commission_id IN (?) AND transfer_id IN (?) AND amount_units > restored_units", affected.Select("id"), transferIDs).
			Count(&reserved).Error; err != nil {
			return err
		}
		if reserved > 0 {
			return ErrSubsiteFinanceConflict
		}
		if err := recordSubsiteDisputeCorrections(tx, siteID, &dispute, walletChanges); err != nil {
			return err
		}
		if err := tx.Model(&dispute).Updates(map[string]any{"status": "applied", "settlement_evidence": evidence, "net_loss_units": netLossUnits, "resolved_at": common.GetTimestamp()}).Error; err != nil {
			return err
		}
		// 原支付剩余额度继续冻结，关站退款和接管也不得将其视为有效实付余额。
		if err := releaseSubsiteDisputeCommissions(tx, siteID, batch.ID); err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "payment_dispute_apply", SubjectID: dispute.ID}).Error
	})
}

func recordSubsiteDisputeCorrections(tx *gorm.DB, siteID int, dispute *SubsitePaymentDispute, walletChanges subsiteRebateWalletChanges) error {
	now := common.GetTimestamp()
	var entries []SubsiteCommissionEntry
	return subsiteDisputeCommissions(tx, siteID, dispute.BatchID).Where("confirmed_at > 0").Order("id ASC").
		FindInBatches(&entries, 100, func(_ *gorm.DB, _ int) error {
			for _, entry := range entries {
				capUnits, cleared, err := calculateSubsiteCommissionCap(tx, &entry, now)
				if err != nil {
					return err
				}
				if !cleared {
					return ErrSubsiteFinanceConflict
				}
				var rebate SubsiteInvitationRebate
				if err := tx.Where("hold_id = ? AND site_id = ?", entry.HoldID, siteID).Find(&rebate).Error; err != nil {
					return err
				}
				recoveredUnits, lossUnits, err := reverseSubsiteRebateTx(tx, &entry, &rebate, capUnits, rebate.GrantQuota, walletChanges)
				if err != nil {
					return err
				}
				correction := SubsiteDisputeCorrection{DisputeID: dispute.ID, CommissionID: entry.ID,
					ReversedUnits:   max(0, entry.ConfirmedUnits-entry.ReversedUnits-max(0, capUnits-rebate.commissionShare())),
					RebateLossUnits: lossUnits, RebateRecoveredUnits: recoveredUnits}
				if correction.ReversedUnits == 0 && correction.RebateLossUnits == 0 && correction.RebateRecoveredUnits == 0 {
					continue
				}
				if err := tx.Create(&correction).Error; err != nil {
					return err
				}
				if err := tx.Model(&entry).Update("reversed_units", entry.ReversedUnits+correction.ReversedUnits).Error; err != nil {
					return err
				}
			}
			return nil
		}).Error
}

func updateSubsiteDisputeFreezeTx(tx *gorm.DB, siteID int, batchID, frozenAt int64) error {
	if err := subsiteDisputeBatches(tx, siteID, batchID).
		Update("disputed_at", frozenAt).Error; err != nil {
		return err
	}
	if frozenAt == 0 {
		return releaseSubsiteDisputeCommissions(tx, siteID, batchID)
	}
	return subsiteDisputeCommissions(tx, siteID, batchID).Update("frozen_at", frozenAt).Error
}

func subsiteDisputeBatches(tx *gorm.DB, siteID int, batchID int64) *gorm.DB {
	return tx.Model(&SubsiteRechargeBatch{}).Where("site_id = ? AND (id = ? OR origin_batch_id = ? OR correction_batch_id = ?)", siteID, batchID, batchID, batchID)
}

func subsiteDisputeCommissions(tx *gorm.DB, siteID int, batchID int64) *gorm.DB {
	batches := subsiteDisputeBatches(tx, siteID, batchID).Select("id").Where("source = ?", "payment")
	holds := tx.Model(&SubsiteWalletAllocation{}).Select("hold_id").Where("batch_id IN (?) AND consumed > reversed_quota", batches)
	return tx.Model(&SubsiteCommissionEntry{}).Where("site_id = ? AND hold_id IN (?)", siteID, holds)
}

func releaseSubsiteDisputeCommissions(tx *gorm.DB, siteID int, batchID int64) error {
	// 已核销批次保持信用额冻结，与待查批次分别处理佣金。
	pending := tx.Model(&SubsitePaymentDispute{}).Select("batch_id").Where("site_id = ? AND batch_id <> ? AND status IN ?", siteID, batchID, []string{"open", "loss_review"})
	batches := tx.Model(&SubsiteRechargeBatch{}).Select("id").Where("site_id = ? AND source = ? AND (id IN (?) OR origin_batch_id IN (?) OR correction_batch_id IN (?))", siteID, "payment", pending, pending, pending)
	holds := tx.Model(&SubsiteWalletAllocation{}).Select("hold_id").Where("batch_id IN (?) AND consumed > reversed_quota", batches)
	return subsiteDisputeCommissions(tx, siteID, batchID).Where("hold_id NOT IN (?)", holds).Update("frozen_at", 0).Error
}
