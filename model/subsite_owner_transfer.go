package model

import (
	"context"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteOwnerTransfer struct {
	ID        int    `json:"id" gorm:"primaryKey"`
	SiteID    int    `json:"site_id" gorm:"not null;index"`
	FromOwner int    `json:"from_owner_id" gorm:"not null"`
	ToOwner   int    `json:"to_owner_id" gorm:"not null"`
	ActorID   int    `json:"actor_id" gorm:"not null"`
	Reason    string `json:"reason" gorm:"size:512;not null"`
	CreatedAt int64  `json:"created_at"`
}

type SubsiteOwnerTransferStatus struct {
	OwnerID                  int    `json:"owner_id"`
	Status                   string `json:"status"`
	CanTransfer              bool   `json:"can_transfer"`
	OpenHolds                int64  `json:"open_holds"`
	PendingOrders            int64  `json:"pending_orders"`
	PendingRefunds           int64  `json:"pending_refunds"`
	OpenTickets              int64  `json:"open_tickets"`
	ActiveCodes              int64  `json:"active_codes"`
	OpenWithdrawals          int64  `json:"open_withdrawals"`
	PendingDisputes          int64  `json:"pending_disputes"`
	PendingCommissions       int64  `json:"pending_commissions"`
	AvailableCommissionUnits int64  `json:"available_commission_units"`
	DebtUnits                int64  `json:"debt_units"`
	SupplyCredentials        int64  `json:"supply_credentials"`
}

func GetSubsiteOwnerTransferStatus(ctx context.Context, siteID int) (*SubsiteOwnerTransferStatus, error) {
	var result *SubsiteOwnerTransferStatus
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		var err error
		result, err = readSubsiteOwnerTransferStatus(tx, &site)
		return err
	})
	return result, err
}

func TransferSubsiteOwnership(ctx context.Context, siteID, actorID, currentOwnerID, newOwnerID int, reason string) error {
	reason = strings.TrimSpace(reason)
	if siteID <= 0 || actorID <= 0 || currentOwnerID <= 0 || newOwnerID <= 0 || currentOwnerID == newOwnerID || reason == "" || len(reason) > 512 {
		return ErrSubsiteInvalid
	}
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		if site.OwnerID != currentOwnerID || site.Status != SubsiteSuspended && site.Status != SubsitePending {
			return ErrSubsiteConflict
		}
		if err := checkSubsiteOwnerAvailable(tx, newOwnerID); err != nil {
			return err
		}
		var pendingApplication int64
		if err := tx.Model(&SubsiteApplication{}).Where("user_id = ? AND status = ?", newOwnerID, SubsitePending).Count(&pendingApplication).Error; err != nil {
			return err
		}
		if pendingApplication > 0 {
			return ErrSubsiteConflict
		}
		if err := refreshSubsiteCommissions(tx, site.ID, currentOwnerID, common.GetTimestamp(), walletChanges); err != nil {
			return err
		}
		status, err := readSubsiteOwnerTransferStatus(tx, &site)
		if err != nil {
			return err
		}
		if !status.CanTransfer {
			return ErrSubsiteConflict
		}
		transfer := SubsiteOwnerTransfer{SiteID: siteID, FromOwner: currentOwnerID, ToOwner: newOwnerID, ActorID: actorID, Reason: reason}
		if err := tx.Create(&transfer).Error; err != nil {
			return err
		}
		if err := tx.Model(&site).Update("owner_id", newOwnerID).Error; err != nil {
			return err
		}
		// 站长个人上游凭据不能随站点交接给下一任。保留配置，让新站长自行填写。
		if err := tx.Model(&SubsiteSupplyAccount{}).Where("site_id = ? AND has_api_key = ?", site.ID, true).
			Updates(map[string]any{"enabled": false, "has_api_key": false, "encrypted_key": "", "version": gorm.Expr("version + 1")}).Error; err != nil {
			return err
		}
		if err := RecordSubsiteNoticeTx(tx, siteID, currentOwnerID, transfer.ID, "owner_transferred_out", 0); err != nil {
			return err
		}
		if err := RecordSubsiteNoticeTx(tx, siteID, newOwnerID, transfer.ID, "owner_transferred_in", 0); err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "owner_transfer", SubjectID: transfer.ID}).Error
	})
}

func readSubsiteOwnerTransferStatus(tx *gorm.DB, site *Subsite) (*SubsiteOwnerTransferStatus, error) {
	result := &SubsiteOwnerTransferStatus{OwnerID: site.OwnerID, Status: site.Status}
	for _, check := range []struct {
		query *gorm.DB
		count *int64
	}{
		{tx.Model(&SubsiteWalletHold{}).Where("status = ?", "held"), &result.OpenHolds},
		{tx.Model(&Task{}).Where("(status NOT IN ? OR subsite_settlement_pending = ?)", []string{TaskStatusSuccess, TaskStatusFailure}, true), &result.OpenHolds},
		{tx.Model(&TopUp{}).Where("status = ?", common.TopUpStatusPending), &result.PendingOrders},
		{tx.Model(&SubscriptionOrder{}).Where("status = ?", common.TopUpStatusPending), &result.PendingOrders},
		{tx.Model(&SubsiteRefund{}).Where("status IN ?", subsiteUnresolvedRefundStatuses), &result.PendingRefunds},
		{tx.Model(&SubscriptionOrder{}).Where("closure_refund IN ?", []string{"review", "processing"}), &result.PendingRefunds},
		{tx.Model(&SupportTicket{}).Where("status <> ?", SupportTicketClosed), &result.OpenTickets},
		{tx.Model(&SubsiteRedeemCode{}).Where("status = ?", "unused"), &result.ActiveCodes},
		{tx.Model(&SubsiteSupplyAccount{}).Where("has_api_key = ?", true), &result.SupplyCredentials},
		{tx.Model(&SubsiteWithdrawal{}).Where("status IN ?", []string{"pending", "approved", "paying"}), &result.OpenWithdrawals},
		{tx.Model(&SubsitePaymentDispute{}).Where("status IN ?", []string{"open", "loss_review"}), &result.PendingDisputes},
		{tx.Model(&SubsiteCommissionEntry{}).Where("owner_id = ? AND confirmed_at = ?", site.OwnerID, 0), &result.PendingCommissions},
	} {
		var count int64
		if err := check.query.Where("site_id = ?", site.ID).Count(&count).Error; err != nil {
			return nil, err
		}
		*check.count += count
	}
	var subscriptionSettlements int64
	if err := SubsitePendingSubscriptionSettlements(tx, site.ID).Count(&subscriptionSettlements).Error; err != nil {
		return nil, err
	}
	result.OpenHolds += subscriptionSettlements
	var balance int64
	if err := tx.Model(&SubsiteCommissionEntry{}).Where("site_id = ? AND owner_id = ? AND confirmed_at > 0", site.ID, site.OwnerID).
		Select("COALESCE(SUM(confirmed_units - reversed_units - spent_units), 0)").Scan(&balance).Error; err != nil {
		return nil, err
	}
	result.AvailableCommissionUnits = max(0, balance)
	result.DebtUnits = max(0, -balance)
	result.CanTransfer = (site.Status == SubsiteSuspended || site.Status == SubsitePending) && !result.hasOutstandingBusiness()
	return result, nil
}

func (s *SubsiteOwnerTransferStatus) hasOutstandingBusiness() bool {
	return s.OpenHolds != 0 || s.PendingOrders != 0 || s.PendingRefunds != 0 || s.OpenTickets != 0 ||
		s.ActiveCodes != 0 || s.OpenWithdrawals != 0 || s.PendingDisputes != 0 || s.PendingCommissions != 0 ||
		s.AvailableCommissionUnits != 0 || s.DebtUnits != 0
}
