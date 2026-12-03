package model

import (
	"errors"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteRefund struct {
	ID        int64  `json:"id" gorm:"primaryKey"`
	SiteID    int    `json:"site_id" gorm:"not null;index"`
	UserID    int    `json:"user_id" gorm:"not null;index"`
	BatchID   int64  `json:"batch_id" gorm:"not null;index"`
	Reference string `json:"reference" gorm:"size:100;not null;uniqueIndex"`
	Quota     int    `json:"quota" gorm:"type:bigint;not null"`
	PaidMinor int64  `json:"paid_minor" gorm:"type:bigint;not null"`
	Currency  string `json:"currency" gorm:"size:12;not null"`
	Status    string `json:"status" gorm:"size:16;not null"`
	Evidence  string `json:"evidence" gorm:"size:191"`
	CreatedAt int64  `json:"created_at" gorm:"autoCreateTime:false"`
	UpdatedAt int64  `json:"updated_at" gorm:"autoUpdateTime:false"`
}

type SubsiteRefundAllocation struct {
	RefundID int64 `gorm:"primaryKey;autoIncrement:false"`
	BatchID  int64 `gorm:"primaryKey;autoIncrement:false;index"`
	Quota    int   `gorm:"type:bigint;not null"`
}

var subsiteUnresolvedRefundStatuses = []string{"pending", "queued", "processing"}

// ReserveSubsiteRefund 冻结原单中未消费的实付额度，结果待确认期间继续占用。
func ReserveSubsiteRefund(siteID, userID int, orderNo, reference string, quota int) (*SubsiteRefund, error) {
	return reserveSubsiteRefund(siteID, userID, orderNo, reference, quota, 0)
}

func reserveSubsiteRefund(siteID, userID int, orderNo, reference string, quota int, closureBatchID int64) (*SubsiteRefund, error) {
	if siteID <= 0 || userID <= 0 || !validSubsiteFinancialReference(orderNo) || !validSubsiteFinancialReference(reference) ||
		quota <= 0 || quota > common.MaxWalletQuota {
		return nil, ErrSubsiteInvalidFinance
	}
	var refund SubsiteRefund
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("status", "takeover_enabled").First(&site, siteID).Error; err != nil {
			return err
		}
		if closureBatchID > 0 {
			if site.Status != SubsiteClosed {
				return ErrSubsiteConflict
			}
			if site.TakeoverEnabled {
				var accepted int64
				if err := tx.Model(&SubsiteTakeover{}).Where("site_id = ? AND user_id = ?", siteID, userID).Count(&accepted).Error; err != nil {
					return err
				}
				if accepted == 0 {
					return ErrSubsiteFinanceConflict
				}
			}
		}
		wallet, err := lockSubsiteWallet(tx, siteID, userID, false)
		if err != nil {
			return err
		}
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND order_no = ? AND source = ?", siteID, userID, orderNo, "payment").First(&batch).Error; err != nil {
			return err
		}
		err = tx.Where("reference = ?", reference).First(&refund).Error
		if err == nil {
			if refund.SiteID != siteID || refund.UserID != userID || refund.BatchID != batch.ID || refund.Quota != quota {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if batch.DisputedAt > 0 {
			return ErrSubsiteFinanceConflict
		}
		if closureBatchID > 0 {
			if batch.ID != closureBatchID {
				return ErrSubsiteFinanceConflict
			}
			var available int
			if err := availableSubsiteRefundBatches(tx, &batch).Select("COALESCE(SUM(available), 0)").Scan(&available).Error; err != nil {
				return err
			}
			if available != quota {
				return ErrSubsiteFinanceConflict
			}
			var holds int64
			if err := tx.Model(&SubsiteWalletHold{}).Where("site_id = ? AND user_id = ? AND status = ?", siteID, userID, "held").Count(&holds).Error; err != nil {
				return err
			}
			if holds > 0 {
				return ErrSubsiteFinanceConflict
			}
		}
		if wallet.Available < quota {
			return ErrSubsiteInsufficientQuota
		}
		var count int64
		if err := tx.Model(&SubsiteRefund{}).Where("batch_id = ? AND status IN ?", batch.ID, subsiteUnresolvedRefundStatuses).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrSubsiteFinanceConflict
		}
		var refunded int64
		if err := tx.Model(&SubsiteRefund{}).Where("batch_id = ? AND status = ?", batch.ID, "refunded").
			Select("COALESCE(SUM(quota), 0)").Scan(&refunded).Error; err != nil {
			return err
		}
		if batch.OriginalQuota <= 0 || refunded < 0 || refunded > int64(batch.OriginalQuota-quota) {
			return ErrSubsiteInsufficientQuota
		}
		before := subsiteProportion(batch.PaidMinor, refunded, int64(batch.OriginalQuota))
		after := subsiteProportion(batch.PaidMinor, refunded+int64(quota), int64(batch.OriginalQuota))
		if after <= before {
			return ErrSubsiteInvalidFinance
		}
		now := common.GetTimestamp()
		refund = SubsiteRefund{SiteID: siteID, UserID: userID, BatchID: batch.ID, Reference: reference, Quota: quota,
			PaidMinor: after - before, Currency: batch.Currency, Status: "queued", CreatedAt: now, UpdatedAt: now}
		if err := tx.Create(&refund).Error; err != nil {
			return err
		}
		remaining := quota
		var afterID int64
		for remaining > 0 {
			var sources []SubsiteRechargeBatch
			if err := availableSubsiteRefundBatches(lockForUpdate(tx), &batch).Where("id > ?", afterID).
				Order("id ASC").Limit(50).Find(&sources).Error; err != nil {
				return err
			}
			if len(sources) == 0 {
				return ErrSubsiteInsufficientQuota
			}
			for _, source := range sources {
				part := min(remaining, source.Available)
				if err := tx.Model(&source).Updates(map[string]any{"available": source.Available - part, "held": source.Held + part}).Error; err != nil {
					return err
				}
				if err := tx.Create(&SubsiteRefundAllocation{RefundID: refund.ID, BatchID: source.ID, Quota: part}).Error; err != nil {
					return err
				}
				remaining -= part
				afterID = source.ID
				if remaining == 0 {
					break
				}
			}
		}
		return tx.Model(wallet).Updates(map[string]any{"available": wallet.Available - quota, "held": wallet.Held + quota}).Error
	})
	return &refund, err
}

func availableSubsiteRefundBatches(tx *gorm.DB, root *SubsiteRechargeBatch) *gorm.DB {
	return tx.Model(&SubsiteRechargeBatch{}).Where("site_id = ? AND user_id = ? AND disputed_at = 0 AND available > 0 AND (id = ? OR correction_batch_id = ?)",
		root.SiteID, root.UserID, root.ID, root.ID)
}

// StartSubsiteRefund 在实际操作支付商前领取一张新退款单。
func StartSubsiteRefund(siteID, userID, actorID int, reference string) error {
	if siteID <= 0 || userID <= 0 || actorID <= 0 || !validSubsiteFinancialReference(reference) {
		return ErrSubsiteInvalidFinance
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var refund SubsiteRefund
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND reference = ?", siteID, userID, reference).First(&refund).Error; err != nil {
			return err
		}
		if refund.Status != "queued" {
			return ErrSubsiteFinanceConflict
		}
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ?", siteID, userID).First(&batch, refund.BatchID).Error; err != nil {
			return err
		}
		if batch.DisputedAt > 0 {
			return ErrSubsiteFinanceConflict
		}
		updated := tx.Model(&refund).Where("status = ?", "queued").Updates(map[string]any{"status": "processing", "updated_at": common.GetTimestamp()})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return ErrSubsiteFinanceConflict
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "refund_start", SubjectID: int(refund.ID)}).Error
	})
}

// ResolveSubsiteRefund 核对已领取或旧版待处理退款的外部结果。
func ResolveSubsiteRefund(siteID, userID, actorID int, reference, evidence string, paid bool) error {
	evidence = strings.TrimSpace(evidence)
	if siteID <= 0 || userID <= 0 || actorID <= 0 || !validSubsiteFinancialReference(reference) || evidence == "" || len(evidence) > 191 {
		return ErrSubsiteInvalidFinance
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var refund SubsiteRefund
		if err := tx.Where("site_id = ? AND user_id = ? AND reference = ?", siteID, userID, reference).First(&refund).Error; err != nil {
			return err
		}
		status := "failed"
		if paid {
			status = "refunded"
		}
		if refund.Status != "processing" && refund.Status != "pending" {
			if refund.Status == status && refund.Evidence == evidence {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		if paid {
			if err := ensureUnusedSubsitePaymentEvidenceTx(tx, siteID, refund.BatchID, evidence); err != nil {
				return err
			}
		}
		return finishSubsiteRefundTx(tx, &refund, actorID, evidence, status)
	})
}

// ensureUnusedSubsitePaymentEvidenceTx 在持有分站锁时核对原充值批次的外部退款或拒付流水。
func ensureUnusedSubsitePaymentEvidenceTx(tx *gorm.DB, siteID int, batchID int64, evidence string) error {
	var confirmedRefundEvidence, confirmedDisputeEvidence []string
	if err := tx.Model(&SubsiteRefund{}).Where("site_id = ? AND batch_id = ? AND status = ? AND evidence = ?",
		siteID, batchID, "refunded", evidence).Pluck("evidence", &confirmedRefundEvidence).Error; err != nil {
		return err
	}
	if err := tx.Model(&SubsitePaymentDispute{}).Where("site_id = ? AND batch_id = ? AND status IN ? AND evidence = ?",
		siteID, batchID, []string{"loss_review", "applied"}, evidence).Pluck("evidence", &confirmedDisputeEvidence).Error; err != nil {
		return err
	}
	// 按原始流水比较，避免数据库排序规则合并大小写有别的流水号。
	if slices.Contains(confirmedRefundEvidence, evidence) || slices.Contains(confirmedDisputeEvidence, evidence) {
		return ErrSubsiteFinanceConflict
	}
	return nil
}

func finishSubsiteRefundTx(tx *gorm.DB, refund *SubsiteRefund, actorID int, evidence, status string) error {
	wallet, err := lockSubsiteWallet(tx, refund.SiteID, refund.UserID, false)
	if err != nil {
		return err
	}
	var sources []SubsiteRefundAllocation
	if err := tx.Where("refund_id = ?", refund.ID).Order("batch_id ASC").Find(&sources).Error; err != nil {
		return err
	}
	if len(sources) == 0 {
		sources = append(sources, SubsiteRefundAllocation{RefundID: refund.ID, BatchID: refund.BatchID, Quota: refund.Quota})
	}
	if wallet.Held < refund.Quota {
		return ErrSubsiteFinanceConflict
	}
	remaining := refund.Quota
	for _, source := range sources {
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND (id = ? OR correction_batch_id = ?)", refund.SiteID, refund.UserID, refund.BatchID, refund.BatchID).
			First(&batch, source.BatchID).Error; err != nil {
			return err
		}
		if source.Quota <= 0 || source.Quota > remaining || batch.Held < source.Quota {
			return ErrSubsiteFinanceConflict
		}
		if status == "refunded" {
			batch.Refunded += source.Quota
		} else {
			batch.Available += source.Quota
			wallet.Available += source.Quota
		}
		if err := tx.Model(&batch).Updates(map[string]any{"refunded": batch.Refunded, "available": batch.Available, "held": batch.Held - source.Quota}).Error; err != nil {
			return err
		}
		remaining -= source.Quota
	}
	if remaining != 0 {
		return ErrSubsiteFinanceConflict
	}
	if err := tx.Model(wallet).Updates(map[string]any{"available": wallet.Available, "held": wallet.Held - refund.Quota}).Error; err != nil {
		return err
	}
	if err := tx.Model(refund).Updates(map[string]any{"status": status, "evidence": evidence, "updated_at": common.GetTimestamp()}).Error; err != nil {
		return err
	}
	return tx.Create(&SubsiteAudit{SiteID: refund.SiteID, ActorID: actorID, Action: "refund_" + status, SubjectID: int(refund.ID)}).Error
}
