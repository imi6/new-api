package model

import (
	"context"
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// SubsiteCommissionEntry 保留计费版本形成的毛差价及归属。
// 佣金按已消费的付费额度自动确认，支付争议仍可冻结或冲回。
type SubsiteCommissionEntry struct {
	ID               int64  `json:"id" gorm:"primaryKey"`
	SiteID           int    `json:"site_id" gorm:"not null;index:idx_subsite_commission_owner,priority:1"`
	OwnerID          int    `json:"owner_id" gorm:"not null;index:idx_subsite_commission_owner,priority:2"`
	HoldID           int64  `json:"-" gorm:"not null;uniqueIndex"`
	Reference        string `json:"reference" gorm:"size:100;not null;uniqueIndex"`
	GrossUnits       int64  `json:"gross_units" gorm:"type:bigint;not null"`
	ProcurementUnits int64  `json:"procurement_units" gorm:"type:bigint;not null"`
	AvailableAt      int64  `json:"available_at" gorm:"type:bigint;not null"`
	ConfirmedUnits   int64  `json:"confirmed_units" gorm:"type:bigint;not null"`
	ReversedUnits    int64  `json:"reversed_units" gorm:"type:bigint;not null;default:0"`
	ConfirmedAt      int64  `json:"confirmed_at" gorm:"type:bigint;not null"`
	SpentUnits       int64  `json:"spent_units" gorm:"type:bigint;not null"`
	FrozenAt         int64  `json:"frozen_at" gorm:"type:bigint;not null"`
}

type SubsiteCommissionTransfer struct {
	ID          int64  `json:"id" gorm:"primaryKey"`
	SiteID      int    `json:"site_id" gorm:"not null;uniqueIndex:idx_subsite_commission_transfer,priority:1;index"`
	OwnerID     int    `json:"owner_id" gorm:"not null;uniqueIndex:idx_subsite_commission_transfer,priority:2;index"`
	Reference   string `json:"reference" gorm:"size:100;not null;uniqueIndex:idx_subsite_commission_transfer,priority:3"`
	AmountUnits int64  `json:"amount_units" gorm:"type:bigint;not null"`
	Purpose     string `json:"purpose" gorm:"size:16;not null"`
	Quota       int    `json:"quota" gorm:"type:bigint;not null"`
	CreatedAt   int64  `json:"created_at" gorm:"type:bigint;autoCreateTime:false"`
}

type SubsiteCommissionTransferAllocation struct {
	TransferID    int64 `gorm:"primaryKey;autoIncrement:false"`
	CommissionID  int64 `gorm:"primaryKey;autoIncrement:false;index"`
	AmountUnits   int64 `gorm:"type:bigint;not null"`
	RestoredUnits int64 `gorm:"type:bigint;not null"`
}

type SubsiteCommissionSummary struct {
	AvailableUnits        int64 `json:"available_units"`
	PendingUnits          int64 `json:"pending_units"`
	FrozenUnits           int64 `json:"frozen_units"`
	DebtUnits             int64 `json:"debt_units"`
	TransferredUnits      int64 `json:"transferred_units"`
	OperatingSpentUnits   int64 `json:"operating_spent_units"`
	WithdrawalFrozenUnits int64 `json:"withdrawal_frozen_units"`
	WithdrawalPaidUnits   int64 `json:"withdrawal_paid_units"`
}

// refreshSubsiteCommissions 在调用方持有分站行锁时确认已满足账期和支付清算的佣金。
// 记录尚未就绪时仍保留原始费用，重复执行使用同一个确认结果。
func refreshSubsiteCommissions(tx *gorm.DB, siteID, ownerID int, now int64, walletChanges subsiteRebateWalletChanges) error {
	var afterID int64
	for {
		var entries []SubsiteCommissionEntry
		if err := tx.Where("site_id = ? AND owner_id = ? AND id > ? AND confirmed_at = ? AND frozen_at = ? AND available_at <= ?",
			siteID, ownerID, afterID, 0, 0, now).Order("id ASC").Limit(100).Find(&entries).Error; err != nil {
			return err
		}
		if len(entries) == 0 {
			return nil
		}
		for _, entry := range entries {
			afterID = entry.ID
			confirmed, cleared, err := calculateSubsiteCommissionCap(tx, &entry)
			if err != nil {
				return err
			}
			if !cleared {
				continue
			}
			rebateUnits, granted, err := grantSubsiteRebateTx(tx, &entry, confirmed, now, walletChanges)
			if err != nil {
				return err
			}
			if !granted {
				continue
			}
			confirmed -= rebateUnits
			result := tx.Model(&SubsiteCommissionEntry{}).Where("id = ? AND confirmed_at = ? AND frozen_at = ?", entry.ID, 0, 0).
				Updates(map[string]any{"confirmed_at": now, "confirmed_units": confirmed})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrSubsiteFinanceConflict
			}
		}
	}
}

// calculateSubsiteCommissionCap 按已消费的付费额度核定佣金，并计入已登记的拒付损失。
func calculateSubsiteCommissionCap(tx *gorm.DB, entry *SubsiteCommissionEntry) (int64, bool, error) {
	var correction SubsiteUsageCorrection
	if err := tx.Where("hold_id = ? AND site_id = ?", entry.HoldID, entry.SiteID).Find(&correction).Error; err != nil {
		return 0, false, err
	}
	gross, procurement := entry.GrossUnits, entry.ProcurementUnits
	if correction.HoldID != 0 {
		gross, procurement = correction.GrossUnits, correction.ProcurementUnits
	}
	if gross == 0 {
		return 0, true, nil
	}
	var allocations []struct {
		Consumed       int
		ConsumedBefore int
		OriginalQuota  int
		NetLossUnits   int64
	}
	allocationTable := tx.NamingStrategy.TableName("SubsiteWalletAllocation")
	batchTable := tx.NamingStrategy.TableName("SubsiteRechargeBatch")
	if err := tx.Table(allocationTable+" AS a").
		Select("a.consumed - a.reversed_quota AS consumed, a.consumed_before, b.original_quota, b.net_loss_units").
		Joins("JOIN "+batchTable+" AS b ON b.id = a.batch_id").
		Where("a.hold_id = ? AND a.consumed > a.reversed_quota AND b.source = ?", entry.HoldID, "payment").
		Scan(&allocations).Error; err != nil {
		return 0, false, err
	}
	if len(allocations) == 0 {
		return 0, false, ErrSubsiteFinanceConflict
	}
	var fundedConsumedUnits int64
	for _, allocation := range allocations {
		if allocation.OriginalQuota <= 0 || allocation.ConsumedBefore < 0 || allocation.ConsumedBefore > allocation.OriginalQuota-allocation.Consumed ||
			!validSubsiteMoney(allocation.NetLossUnits) {
			return 0, false, ErrSubsiteFinanceConflict
		}
		// Payment callbacks verify the wallet credit, not the provider's later
		// merchant settlement. Use the paid quota's face value as the automatic
		// commission funding basis so commission release does not depend on a
		// manual net-settlement entry. Gateway fees are borne by the platform.
		fundedUnits, err := SubsiteQuotaToMoneyUnits(allocation.OriginalQuota)
		if err != nil {
			return 0, false, ErrSubsiteFinanceConflict
		}
		effectiveFundedUnits := max(0, fundedUnits-allocation.NetLossUnits)
		before := subsiteProportion(effectiveFundedUnits, int64(allocation.ConsumedBefore), int64(allocation.OriginalQuota))
		after := subsiteProportion(effectiveFundedUnits, int64(allocation.ConsumedBefore+allocation.Consumed), int64(allocation.OriginalQuota))
		fundedConsumedUnits = min(procurement+gross, fundedConsumedUnits+after-before)
	}
	return max(0, fundedConsumedUnits-procurement), true, nil
}

func ReconcileDueSubsiteCommissions(ctx context.Context) error {
	now := common.GetTimestamp()
	var failures []error
	for lastSite := 0; ; {
		var siteIDs []int
		db := DB.WithContext(ctx)
		sites := db.Model(&Subsite{}).Select("id")
		deferred := db.Model(&SubsiteInvitationRebate{}).Select("hold_id").
			Where("eligibility_check_at > 0 AND eligibility_check_at <= ? AND finished_at = 0", now)
		err := db.Model(&SubsiteCommissionEntry{}).
			Where("site_id > ? AND site_id IN (?) AND frozen_at = 0", lastSite, sites).
			Where("((confirmed_at = 0 AND available_at <= ?) OR (confirmed_at > 0 AND hold_id IN (?)))", now, deferred).
			Distinct("site_id").Order("site_id ASC").Limit(50).Pluck("site_id", &siteIDs).Error
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(siteIDs) == 0 {
			return errors.Join(failures...)
		}
		for _, siteID := range siteIDs {
			lastSite = siteID
			walletChanges := make(subsiteRebateWalletChanges)
			err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				var site Subsite
				if err := lockForUpdate(tx).Select("id", "owner_id").First(&site, siteID).Error; err != nil {
					return err
				}
				if err := refreshSubsiteCommissions(tx, site.ID, site.OwnerID, now, walletChanges); err != nil {
					return err
				}
				return refreshDeferredSubsiteRebates(tx, site.ID, now, walletChanges)
			})
			walletChanges.invalidate()
			if err != nil {
				failures = append(failures, err)
			}
		}
	}
}

// refreshDeferredSubsiteRebates 在分润确认后单独复查待满足消费门槛的返利。
func refreshDeferredSubsiteRebates(tx *gorm.DB, siteID int, now int64, walletChanges subsiteRebateWalletChanges) error {
	var entries []SubsiteCommissionEntry
	commissions := tx.NamingStrategy.TableName("SubsiteCommissionEntry")
	rebates := tx.NamingStrategy.TableName("SubsiteInvitationRebate")
	if err := tx.Table(rebates+" AS r").Select("c.*").
		Joins("JOIN "+commissions+" AS c ON c.hold_id = r.hold_id AND c.site_id = r.site_id").
		Where("r.site_id = ? AND r.eligibility_check_at > 0 AND r.eligibility_check_at <= ? AND r.finished_at = 0", siteID, now).
		Where("c.confirmed_at > 0 AND c.frozen_at = 0").
		Order("r.eligibility_check_at ASC, r.hold_id ASC").Limit(100).Scan(&entries).Error; err != nil {
		return err
	}
	for _, entry := range entries {
		_, ready, err := grantSubsiteRebateTx(tx, &entry, 0, now, walletChanges)
		if err != nil {
			return err
		}
		if !ready {
			if err := tx.Model(&SubsiteInvitationRebate{}).Where("hold_id = ? AND finished_at = 0", entry.HoldID).
				Update("eligibility_check_at", now+subsiteReferralEligibilityRetrySeconds).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func GetSubsiteCommissionSummary(siteID, ownerID int) (*SubsiteCommissionSummary, error) {
	if siteID <= 0 || ownerID <= 0 {
		return nil, ErrSubsiteInvalidFinance
	}
	var summary SubsiteCommissionSummary
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Where("id = ? AND owner_id = ?", siteID, ownerID).First(&site).Error; err != nil {
			return err
		}
		if err := refreshSubsiteCommissions(tx, siteID, ownerID, common.GetTimestamp(), walletChanges); err != nil {
			return err
		}
		return readSubsiteCommissionSummary(tx, siteID, ownerID, &summary)
	})
	return &summary, err
}

// 已入账的佣金快照供管理员查账，打开页面不会触发结算。
func ReadSubsiteCommissionSummary(ctx context.Context, siteID, ownerID int) (*SubsiteCommissionSummary, error) {
	var summary SubsiteCommissionSummary
	err := readSubsiteCommissionSummary(DB.WithContext(ctx), siteID, ownerID, &summary)
	return &summary, err
}

func readSubsiteCommissionSummary(tx *gorm.DB, siteID, ownerID int, summary *SubsiteCommissionSummary) error {
	if err := tx.Model(&SubsiteCommissionEntry{}).Where("site_id = ? AND owner_id = ?", siteID, ownerID).
		Select(`COALESCE(SUM(CASE WHEN confirmed_at > 0 AND (frozen_at = 0 OR confirmed_units - reversed_units < spent_units) THEN confirmed_units - reversed_units - spent_units ELSE 0 END), 0) AS available_units,
			COALESCE(SUM(CASE WHEN frozen_at = 0 AND confirmed_at = 0 THEN gross_units ELSE 0 END), 0) AS pending_units,
			COALESCE(SUM(CASE WHEN frozen_at <> 0 AND confirmed_at > 0 AND confirmed_units - reversed_units > spent_units THEN confirmed_units - reversed_units - spent_units WHEN frozen_at <> 0 AND confirmed_at = 0 THEN gross_units ELSE 0 END), 0) AS frozen_units`).Scan(summary).Error; err != nil {
		return err
	}
	if summary.AvailableUnits < 0 {
		summary.DebtUnits, summary.AvailableUnits = -summary.AvailableUnits, 0
	}
	if err := tx.Model(&SubsiteCommissionTransfer{}).Where("site_id = ? AND owner_id = ? AND purpose = ?", siteID, ownerID, "platform").
		Select("COALESCE(SUM(amount_units), 0)").Scan(&summary.TransferredUnits).Error; err != nil {
		return err
	}
	transferTable := tx.NamingStrategy.TableName("SubsiteCommissionTransfer")
	allocationTable := tx.NamingStrategy.TableName("SubsiteCommissionTransferAllocation")
	if err := tx.Table(allocationTable+" AS a").Joins("JOIN "+transferTable+" AS t ON t.id = a.transfer_id").
		Where("t.site_id = ? AND t.owner_id = ? AND t.purpose = ?", siteID, ownerID, "operating").
		Select("COALESCE(SUM(a.amount_units - a.restored_units), 0)").Scan(&summary.OperatingSpentUnits).Error; err != nil {
		return err
	}
	var withdrawals struct {
		WithdrawalFrozenUnits int64
		WithdrawalPaidUnits   int64
	}
	if err := tx.Model(&SubsiteWithdrawal{}).Where("site_id = ? AND user_id = ?", siteID, ownerID).
		Select(`COALESCE(SUM(CASE WHEN status IN ('pending', 'approved', 'paying') THEN commission_debit_units ELSE 0 END), 0) AS withdrawal_frozen_units,
			COALESCE(SUM(CASE WHEN status = 'completed' THEN commission_debit_units ELSE 0 END), 0) AS withdrawal_paid_units`).Scan(&withdrawals).Error; err != nil {
		return err
	}
	summary.WithdrawalFrozenUnits = withdrawals.WithdrawalFrozenUnits
	summary.WithdrawalPaidUnits = withdrawals.WithdrawalPaidUnits
	return nil
}

func TransferSubsiteCommissionToPlatform(siteID, ownerID int, reference string, amountUnits int64) error {
	if siteID <= 0 || ownerID <= 0 || !validSubsiteFinancialReference(reference) || !validSubsiteMoney(amountUnits) || amountUnits == 0 ||
		common.QuotaPerUnit <= 0 || math.IsNaN(common.QuotaPerUnit) || math.IsInf(common.QuotaPerUnit, 0) {
		return ErrSubsiteInvalidFinance
	}
	quota, err := common.WalletQuotaFromDecimalStrict(decimal.NewFromInt(amountUnits).Mul(decimal.NewFromFloat(common.QuotaPerUnit)).Shift(-6))
	if err != nil || quota == 0 {
		return ErrSubsiteInvalidFinance
	}
	credited := false
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	err = DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Where("id = ? AND owner_id = ?", siteID, ownerID).First(&site).Error; err != nil {
			return err
		}
		var previous SubsiteCommissionTransfer
		err := tx.Where("site_id = ? AND owner_id = ? AND reference = ?", siteID, ownerID, reference).First(&previous).Error
		if err == nil {
			if previous.AmountUnits != amountUnits || previous.Purpose != "platform" {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var user User
		if err := lockForUpdate(tx).Select("id", "status", "home_site_id").First(&user, ownerID).Error; err != nil {
			return err
		}
		if user.Status != common.UserStatusEnabled || user.HomeSiteID != 0 {
			return ErrSubsiteInvalidFinance
		}
		now := common.GetTimestamp()
		if err := refreshSubsiteCommissions(tx, siteID, ownerID, now, walletChanges); err != nil {
			return err
		}
		transfer := SubsiteCommissionTransfer{SiteID: siteID, OwnerID: ownerID, Reference: reference, AmountUnits: amountUnits, Purpose: "platform", Quota: quota, CreatedAt: now}
		if err := debitSubsiteCommissionTx(tx, &transfer); err != nil {
			return err
		}
		if err := creditTopUpQuota(tx, ownerID, quota, 0, nil); err != nil {
			return err
		}
		credited = true
		return nil
	})
	if err == nil && credited {
		syncCreditUserQuotaCache(ownerID, quota, "subsite commission transfer")
	}
	return err
}

func subsiteAvailableCommissionUnits(tx *gorm.DB, siteID, ownerID int) (int64, error) {
	var netAvailable int64
	err := tx.Model(&SubsiteCommissionEntry{}).Where("site_id = ? AND owner_id = ? AND confirmed_at > 0 AND (frozen_at = 0 OR confirmed_units - reversed_units < spent_units)", siteID, ownerID).
		Select("COALESCE(SUM(confirmed_units - reversed_units - spent_units), 0)").Scan(&netAvailable).Error
	return netAvailable, err
}

func debitSubsiteCommissionTx(tx *gorm.DB, transfer *SubsiteCommissionTransfer) error {
	netAvailable, err := subsiteAvailableCommissionUnits(tx, transfer.SiteID, transfer.OwnerID)
	if err != nil {
		return err
	}
	if transfer.AmountUnits > netAvailable {
		return ErrSubsiteInsufficientQuota
	}
	if err := tx.Create(transfer).Error; err != nil {
		return err
	}
	remaining := transfer.AmountUnits
	var afterID int64
	for remaining > 0 {
		var entries []SubsiteCommissionEntry
		if err := lockForUpdate(tx).Where("site_id = ? AND owner_id = ? AND id > ? AND frozen_at = ? AND confirmed_at > ? AND confirmed_units - reversed_units > spent_units",
			transfer.SiteID, transfer.OwnerID, afterID, 0, 0).Order("id ASC").Limit(50).Find(&entries).Error; err != nil {
			return err
		}
		if len(entries) == 0 {
			return ErrSubsiteInsufficientQuota
		}
		for _, entry := range entries {
			part := min(remaining, entry.ConfirmedUnits-entry.ReversedUnits-entry.SpentUnits)
			if err := tx.Model(&entry).Update("spent_units", entry.SpentUnits+part).Error; err != nil {
				return err
			}
			allocation := SubsiteCommissionTransferAllocation{TransferID: transfer.ID, CommissionID: entry.ID, AmountUnits: part}
			if err := tx.Create(&allocation).Error; err != nil {
				return err
			}
			remaining -= part
			afterID = entry.ID
			if remaining == 0 {
				break
			}
		}
	}
	return nil
}

// restoreSubsiteCommissionTx 只退回原支付占用的佣金明细；风控冻结仍然生效。
func restoreSubsiteCommissionTx(tx *gorm.DB, transferID, amountUnits int64) error {
	if amountUnits == 0 {
		return nil
	}
	var allocations []SubsiteCommissionTransferAllocation
	if err := lockForUpdate(tx).Where("transfer_id = ? AND amount_units > restored_units", transferID).
		Order("commission_id DESC").Find(&allocations).Error; err != nil {
		return err
	}
	for _, allocation := range allocations {
		part := min(amountUnits, allocation.AmountUnits-allocation.RestoredUnits)
		result := tx.Model(&SubsiteCommissionEntry{}).Where("id = ? AND spent_units >= ?", allocation.CommissionID, part).
			Update("spent_units", gorm.Expr("spent_units - ?", part))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSubsiteFinanceConflict
		}
		if err := tx.Model(&allocation).Update("restored_units", allocation.RestoredUnits+part).Error; err != nil {
			return err
		}
		amountUnits -= part
		if amountUnits == 0 {
			return nil
		}
	}
	return ErrSubsiteFinanceConflict
}
