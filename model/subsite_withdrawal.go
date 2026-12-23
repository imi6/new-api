package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type SubsiteWithdrawal struct {
	AffiliateWithdrawal  `gorm:"embedded"`
	SiteID               int   `json:"site_id" gorm:"not null;index"`
	CommissionDebitUnits int64 `json:"commission_debit_units" gorm:"type:bigint;not null"`
	TransferID           int64 `json:"-" gorm:"not null;uniqueIndex"`
}

type SubsiteWithdrawalEvent struct {
	AffiliateWithdrawalEvent `gorm:"embedded"`
}

type SubsiteWithdrawalPreview struct {
	AffiliateWithdrawalPreview
	CommissionDebitUnits int64 `json:"commission_debit_units"`
}

type SubsiteWithdrawalDetail struct {
	Withdrawal  SubsiteWithdrawal          `json:"withdrawal"`
	Attempts    []AffiliateWithdrawalEvent `json:"attempts"`
	Corrections []AffiliateWithdrawalEvent `json:"corrections"`
}

func (site *Subsite) AllowsCommissionWithdrawals() bool {
	return site.WithdrawalsEnabled && slices.Contains([]string{SubsiteActive, SubsiteSuspended, SubsiteClosed}, site.Status)
}

func migrateSubsiteWithdrawalProof(db *gorm.DB) error {
	proof := &AffiliateWithdrawalProof{}
	migrator := db.Migrator()
	if !migrator.HasTable(proof) {
		return nil
	}
	columns, err := migrator.ColumnTypes(proof)
	if err != nil {
		return err
	}
	for _, column := range columns {
		if column.Name() != "withdrawal_id" {
			continue
		}
		if nullable, ok := column.Nullable(); ok && nullable {
			return nil
		}
		// 旧版凭据列为 NOT NULL。首次迁移后常规 AutoMigrate 补建 SQLite 重建时移除的索引。
		return migrator.AlterColumn(proof, "WithdrawalID")
	}
	return nil
}

// subsiteWithdrawalDebit 向上取整保证固定的 USDT 出款不会超过对应的 USD 佣金。
func subsiteWithdrawalDebit(amount int64, rate string) (int64, error) {
	conversion, err := decimal.NewFromString(rate)
	if err != nil || !conversion.IsPositive() {
		return 0, ErrSubsiteInvalidFinance
	}
	value, remainder := decimal.NewFromInt(amount).QuoRem(conversion, 0)
	if !remainder.IsZero() {
		value = value.Add(decimal.NewFromInt(1))
	}
	units, err := common.WalletQuotaFromDecimalStrict(value)
	return int64(units), err
}

func PreviewSubsiteWithdrawal(siteID, ownerID int, req AffiliateWithdrawalRequest) (*SubsiteWithdrawalPreview, error) {
	var site Subsite
	if err := DB.Where("id = ? AND owner_id = ?", siteID, ownerID).First(&site).Error; err != nil {
		return nil, err
	}
	if !site.AllowsCommissionWithdrawals() {
		return nil, ErrSubsiteInvalidFinance
	}
	settings, err := GetAffiliateCashSettings()
	if err != nil {
		return nil, err
	}
	amount, fee, err := calculateAffiliateWithdrawal(settings, req)
	if err != nil {
		return nil, err
	}
	units, err := subsiteWithdrawalDebit(amount, settings.ExchangeRate)
	if err != nil {
		return nil, err
	}
	summary, err := GetSubsiteCommissionSummary(siteID, ownerID)
	if err != nil {
		return nil, err
	}
	preview := &SubsiteWithdrawalPreview{CommissionDebitUnits: units, AffiliateWithdrawalPreview: AffiliateWithdrawalPreview{
		Amount: formatAffiliateCashAmount(amount), Fee: formatAffiliateCashAmount(fee), NetAmount: formatAffiliateCashAmount(amount - fee),
		Network: req.Network, Address: strings.TrimSpace(req.Address), ConfigVersion: settings.Version, CancelFeePolicy: "refund", FailedFeePolicy: "refund",
		CanSubmit: summary.AvailableUnits >= units}}
	if !preview.CanSubmit {
		preview.Reason = "Insufficient balance"
	}
	return preview, nil
}

func CreateSubsiteWithdrawal(siteID, ownerID int, req AffiliateWithdrawalRequest) (*SubsiteWithdrawal, error) {
	if siteID <= 0 || ownerID <= 0 || !affiliateCashIdentifierPattern.MatchString(req.RequestID) {
		return nil, ErrSubsiteInvalidFinance
	}
	req.Address = strings.TrimSpace(req.Address)
	hash, err := affiliateCashRequestHash(req)
	if err != nil {
		return nil, err
	}
	var order SubsiteWithdrawal
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	err = DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Where("id = ? AND owner_id = ?", siteID, ownerID).First(&site).Error; err != nil {
			return err
		}
		err := tx.Where("site_id = ? AND user_id = ? AND request_id = ?", siteID, ownerID, req.RequestID).First(&order).Error
		if err == nil {
			if hash != order.RequestHash {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if !site.AllowsCommissionWithdrawals() {
			return ErrSubsiteInvalidFinance
		}
		if err := checkSubsiteWalletMember(tx, 0, ownerID, true); err != nil {
			return err
		}
		settings, err := readAffiliateCashSettings(lockForUpdate(tx))
		if err != nil {
			return err
		}
		if settings.Version != req.ConfigVersion {
			return ErrSubsiteFinanceConflict
		}
		amount, fee, err := calculateAffiliateWithdrawal(settings, req)
		if err != nil {
			return err
		}
		units, err := subsiteWithdrawalDebit(amount, settings.ExchangeRate)
		if err != nil {
			return err
		}
		now := common.GetTimestamp()
		if err := refreshSubsiteCommissions(tx, siteID, ownerID, now, walletChanges); err != nil {
			return err
		}
		transfer := SubsiteCommissionTransfer{SiteID: siteID, OwnerID: ownerID, Reference: "withdrawal:" + req.RequestID, Purpose: "withdrawal", AmountUnits: units, CreatedAt: now}
		if err := debitSubsiteCommissionTx(tx, &transfer); err != nil {
			return err
		}
		snapshot, err := common.Marshal(settings)
		if err != nil {
			return err
		}
		order = SubsiteWithdrawal{SiteID: siteID, CommissionDebitUnits: units, TransferID: transfer.ID, AffiliateWithdrawal: AffiliateWithdrawal{
			UserID: ownerID, RequestID: req.RequestID, RequestHash: hash, AmountUnits: amount, FeeUnits: fee, NetUnits: amount - fee,
			Network: req.Network, Address: req.Address, Status: "pending", Version: 1, ConfigVersion: settings.Version, ConfigSnapshot: string(snapshot),
			CancelFeePolicy: "refund", FailedFeePolicy: "refund", CreatedAt: now, UpdatedAt: now}}
		return tx.Create(&order).Error
	})
	order.amountsForDisplay()
	return &order, err
}

func ActOnSubsiteWithdrawal(siteID int, orderID int64, actorID int, admin bool, req AffiliateWithdrawalAction) (*SubsiteWithdrawal, error) {
	if siteID <= 0 || orderID <= 0 || actorID <= 0 || !affiliateCashIdentifierPattern.MatchString(req.RequestID) || (!admin && req.Action != "cancel") {
		return nil, ErrSubsiteInvalidFinance
	}
	req.Address = strings.TrimSpace(req.Address)
	req.TransactionID = strings.TrimSpace(req.TransactionID)
	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) > 4096 || (slices.Contains([]string{"reject", "fail_release", "fail_retry", "correct"}, req.Action) && req.Reason == "") {
		return nil, ErrSubsiteInvalidFinance
	}
	hash, err := affiliateCashRequestHash(req)
	if err != nil {
		return nil, err
	}
	var order SubsiteWithdrawal
	err = DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		query := lockForUpdate(tx).Where("site_id = ? AND id = ?", siteID, orderID)
		if !admin {
			query = query.Where("user_id = ?", actorID)
		}
		if err := query.First(&order).Error; err != nil {
			return err
		}
		var existing SubsiteWithdrawalEvent
		err := tx.Where("withdrawal_id = ? AND request_id = ?", orderID, req.RequestID).First(&existing).Error
		if err == nil {
			if existing.RequestHash != hash || existing.OperatorID != actorID {
				return ErrSubsiteFinanceConflict
			}
			if existing.OrderVersion != order.Version {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if order.Version != req.ExpectedVersion || order.Version >= common.MaxWalletQuota {
			return ErrSubsiteFinanceConflict
		}
		before := order.Status
		var restore bool
		switch req.Action {
		case "approve":
			if before != "pending" {
				return ErrSubsiteFinanceConflict
			}
			order.Status = "approved"
		case "cancel", "reject":
			if before != "pending" && (before != "approved" || req.Action != "reject") {
				return ErrSubsiteFinanceConflict
			}
			order.Status, restore = "cancelled", true
			if req.Action == "reject" {
				order.Status = "rejected"
			}
		case "start":
			if before != "approved" || !site.WithdrawalsEnabled {
				return ErrSubsiteFinanceConflict
			}
			entries := tx.Model(&SubsiteCommissionTransferAllocation{}).Select("commission_id").Where("transfer_id = ? AND amount_units > restored_units", order.TransferID)
			var frozen int64
			if err := tx.Model(&SubsiteCommissionEntry{}).Where("id IN (?) AND frozen_at > 0", entries).Count(&frozen).Error; err != nil {
				return err
			}
			if frozen > 0 {
				return ErrSubsiteFinanceConflict
			}
			available, err := subsiteAvailableCommissionUnits(tx, siteID, order.UserID)
			if err != nil {
				return err
			}
			if available < 0 {
				return ErrSubsiteFinanceConflict
			}
			settings, err := readAffiliateCashSettings(lockForUpdate(tx))
			if err != nil {
				return err
			}
			if !settings.WithdrawalEnabled || !slices.ContainsFunc(settings.Networks, func(network AffiliateCashNetwork) bool {
				return network.Enabled && network.ID == order.Network
			}) {
				return ErrSubsiteFinanceConflict
			}
			order.Status = "paying"
		case "complete":
			if before != "paying" || req.Network != order.Network || req.Address != order.Address || !affiliateTransactionPattern.MatchString(req.TransactionID) {
				return ErrSubsiteFinanceConflict
			}
			amount, err := parseAffiliateCashAmount(req.ActualAmount)
			if err != nil || amount != order.NetUnits {
				return ErrSubsiteFinanceConflict
			}
			txID := strings.TrimPrefix(strings.ToLower(req.TransactionID), "0x")
			if err := tx.Create(&AffiliateWithdrawalProof{TransactionID: txID, SubsiteWithdrawalID: &order.ID}).Error; err != nil {
				return fmt.Errorf("record withdrawal proof: %w", err)
			}
			order.Status, order.TransactionID, order.PaidAt = "completed", req.TransactionID, common.GetTimestamp()
		case "fail_release", "fail_retry":
			if before != "paying" || !req.UnpaidConfirmed {
				return ErrSubsiteFinanceConflict
			}
			if req.Action == "fail_release" {
				order.Status, restore = "failed", true
			} else {
				order.Status = "approved"
			}
		case "correct":
			if before != "completed" {
				return ErrSubsiteFinanceConflict
			}
		default:
			return ErrSubsiteInvalidFinance
		}
		if restore {
			if err := restoreSubsiteCommissionTx(tx, order.TransferID, order.CommissionDebitUnits); err != nil {
				return err
			}
		}
		order.Version++
		order.UpdatedAt = common.GetTimestamp()
		updates := map[string]any{"status": order.Status, "version": order.Version, "paid_at": order.PaidAt, "transaction_id": order.TransactionID, "updated_at": order.UpdatedAt}
		if req.Action != "correct" {
			order.Reason = req.Reason
			updates["reason"] = order.Reason
		}
		result := tx.Model(&SubsiteWithdrawal{}).Where("site_id = ? AND id = ? AND status = ? AND version = ?", siteID, order.ID, before, req.ExpectedVersion).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSubsiteFinanceConflict
		}
		event := SubsiteWithdrawalEvent{AffiliateWithdrawalEvent: AffiliateWithdrawalEvent{WithdrawalID: orderID, RequestID: req.RequestID,
			RequestHash: hash, OperatorID: actorID, Action: req.Action, Status: order.Status, OrderVersion: order.Version, Reason: req.Reason,
			TransactionID: req.TransactionID, ActualAmount: req.ActualAmount, Network: req.Network, Address: req.Address, CreatedAt: order.UpdatedAt}}
		return tx.Create(&event).Error
	})
	order.amountsForDisplay()
	return &order, err
}

func ListSubsiteWithdrawals(siteID, ownerID int, page *common.PageInfo) ([]SubsiteWithdrawal, int64, error) {
	query := DB.Model(&SubsiteWithdrawal{}).Where("site_id = ?", siteID)
	if ownerID > 0 {
		ownedSite := DB.Model(&Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, ownerID)
		query = query.Where("user_id = ? AND site_id IN (?)", ownerID, ownedSite)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	orders := make([]SubsiteWithdrawal, 0)
	if err := query.Order("id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	for i := range orders {
		orders[i].amountsForDisplay()
	}
	return orders, total, nil
}

func GetSubsiteWithdrawalDetail(ctx context.Context, siteID int, orderID int64, ownerID int, admin bool) (*SubsiteWithdrawalDetail, error) {
	if siteID <= 0 || orderID <= 0 || (!admin && ownerID <= 0) {
		return nil, ErrSubsiteInvalidFinance
	}
	db := DB.WithContext(ctx)
	detail := &SubsiteWithdrawalDetail{Attempts: []AffiliateWithdrawalEvent{}, Corrections: []AffiliateWithdrawalEvent{}}
	query := db.Where("site_id = ? AND id = ?", siteID, orderID)
	if !admin {
		ownedSite := db.Model(&Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, ownerID)
		query = query.Where("user_id = ? AND site_id IN (?)", ownerID, ownedSite)
	}
	if err := query.First(&detail.Withdrawal).Error; err != nil {
		return nil, err
	}
	detail.Withdrawal.amountsForDisplay()
	var events []SubsiteWithdrawalEvent
	if err := db.Where("withdrawal_id = ?", orderID).Order("id ASC").Find(&events).Error; err != nil {
		return nil, err
	}
	for _, event := range events {
		if event.Action == "correct" {
			detail.Corrections = append(detail.Corrections, event.AffiliateWithdrawalEvent)
		} else {
			detail.Attempts = append(detail.Attempts, event.AffiliateWithdrawalEvent)
		}
	}
	return detail, nil
}

type AdminSubsiteWithdrawal struct {
	SubsiteWithdrawal
	SiteName string `json:"site_name"`
}

type SubsiteWithdrawalSummary struct {
	CompletedNetAmount string `json:"completed_net_amount"`
	CompletedFee       string `json:"completed_fee"`
	PendingCount       int64  `json:"pending_count"`
}

func GetSubsiteWithdrawalSummary(ctx context.Context) (*SubsiteWithdrawalSummary, error) {
	var totals struct {
		NetUnits     decimal.Decimal
		FeeUnits     decimal.Decimal
		PendingCount int64
	}
	err := DB.WithContext(ctx).Model(&SubsiteWithdrawal{}).
		Where("status IN ?", []string{"completed", "pending"}).
		Select(`COALESCE(SUM(CASE WHEN status = 'completed' THEN net_units ELSE 0 END), 0) AS net_units,
			COALESCE(SUM(CASE WHEN status = 'completed' THEN fee_units ELSE 0 END), 0) AS fee_units,
			COUNT(CASE WHEN status = 'pending' THEN 1 END) AS pending_count`).Scan(&totals).Error
	if err != nil {
		return nil, err
	}
	scale := decimal.NewFromInt(affiliateCashScale)
	return &SubsiteWithdrawalSummary{
		CompletedNetAmount: totals.NetUnits.Div(scale).String(),
		CompletedFee:       totals.FeeUnits.Div(scale).String(),
		PendingCount:       totals.PendingCount,
	}, nil
}

func ListAllSubsiteWithdrawals(ctx context.Context, status string, page *common.PageInfo) error {
	db := DB.WithContext(ctx)
	query := db.Table(db.NamingStrategy.TableName("SubsiteWithdrawal") + " AS w")
	if status != "" {
		query = query.Where("w.status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return err
	}
	rows := make([]AdminSubsiteWithdrawal, 0)
	if err := query.Select("w.*, COALESCE(s.name, '') AS site_name").
		Joins("LEFT JOIN " + db.NamingStrategy.TableName("Subsite") + " AS s ON s.id = w.site_id").
		Order("w.id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Scan(&rows).Error; err != nil {
		return err
	}
	for i := range rows {
		rows[i].amountsForDisplay()
	}
	page.SetTotal(int(total))
	page.SetItems(rows)
	return nil
}
