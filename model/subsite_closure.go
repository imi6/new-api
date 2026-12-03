package model

import (
	"context"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteTakeover struct {
	UserID     int   `json:"-" gorm:"primaryKey;autoIncrement:false"`
	SiteID     int   `json:"site_id" gorm:"not null;index"`
	Quota      int   `json:"transferred_quota" gorm:"type:bigint;not null"`
	AcceptedAt int64 `json:"accepted_at" gorm:"not null"`
}

type SubsiteTakeoverStatus struct {
	SiteID     int   `json:"site_id"`
	Allowed    bool  `json:"allowed"`
	AcceptedAt int64 `json:"accepted_at"`
	Available  int   `json:"available"`
	Held       int   `json:"held"`
	Disputed   int   `json:"disputed"`
}

func HasAcceptedSubsiteTakeover(ctx context.Context, siteID, userID int) (bool, error) {
	var count int64
	err := DB.WithContext(ctx).Model(&SubsiteTakeover{}).Where("user_id = ? AND site_id = ?", userID, siteID).Count(&count).Error
	return count == 1, err
}

func GetSubsiteTakeoverStatus(ctx context.Context, userID int) (SubsiteTakeoverStatus, error) {
	var result SubsiteTakeoverStatus
	var user User
	if err := DB.WithContext(ctx).Select("id", "home_site_id").First(&user, userID).Error; err != nil || user.HomeSiteID == 0 {
		return result, err
	}
	result.SiteID = user.HomeSiteID
	var site Subsite
	if err := DB.WithContext(ctx).Select("id", "status", "takeover_enabled").First(&site, result.SiteID).Error; err != nil {
		return result, err
	}
	var accepted SubsiteTakeover
	err := DB.WithContext(ctx).Where("user_id = ? AND site_id = ?", userID, result.SiteID).Take(&accepted).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	result.AcceptedAt = accepted.AcceptedAt
	wallet, err := GetSubsiteWallet(result.SiteID, userID)
	if err != nil {
		return result, err
	}
	result.Available, result.Held, result.Disputed = wallet.Spendable(), wallet.Held, wallet.Disputed
	result.Allowed = site.Status == SubsiteClosed && site.TakeoverEnabled && accepted.AcceptedAt == 0 && wallet.Held == 0 && wallet.BonusHeld == 0 && wallet.Disputed == 0
	return result, nil
}

// AcceptSubsiteTakeover 由本人确认。资金批次留在原站点，转移的额度有对应流水。
func AcceptSubsiteTakeover(ctx context.Context, userID int) error {
	var user User
	if err := DB.WithContext(ctx).Select("id", "home_site_id").First(&user, userID).Error; err != nil {
		return err
	}
	siteID := user.HomeSiteID
	if siteID <= 0 {
		return ErrSubsiteInvalid
	}
	var credited int
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		var accepted SubsiteTakeover
		err := tx.Where("user_id = ? AND site_id = ?", userID, siteID).Take(&accepted).Error
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if site.Status != SubsiteClosed || !site.TakeoverEnabled {
			return ErrSubsiteConflict
		}
		wallet, err := lockSubsiteWallet(tx, siteID, userID, true)
		if err != nil {
			return err
		}
		var openHolds int64
		if err := tx.Model(&SubsiteWalletHold{}).Where("site_id = ? AND user_id = ? AND status = ?", siteID, userID, "held").Count(&openHolds).Error; err != nil {
			return err
		}
		if wallet.Held != 0 || wallet.BonusHeld != 0 || openHolds != 0 {
			return ErrSubsiteFinanceConflict
		}
		origins := tx.Model(&SubsiteRechargeBatch{}).Select("id").Where("site_id = ? AND user_id = ?", siteID, userID)
		var teamCredits int64
		if err := tx.Model(&SubsiteRechargeBatch{}).Where("site_id = ? AND origin_batch_id IN (?) AND (available > 0 OR held > 0)", siteID, origins).
			Count(&teamCredits).Error; err != nil {
			return err
		}
		if teamCredits != 0 {
			return ErrSubsiteFinanceConflict
		}
		if err := lockForUpdate(tx).First(&user, userID).Error; err != nil {
			return err
		}
		if user.HomeSiteID != siteID || user.Status != common.UserStatusEnabled {
			return ErrSubsiteInvalid
		}
		var batches []SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND available > 0", siteID, userID).Find(&batches).Error; err != nil {
			return err
		}
		total, unpaid := 0, 0
		for _, batch := range batches {
			if batch.DisputedAt > 0 {
				return ErrSubsiteFinanceConflict
			}
			if batch.Available > wallet.Available-total {
				return ErrSubsiteFinanceConflict
			}
			total += batch.Available
			if batch.Source != "payment" && batch.Source != subsiteInvoiceTaxRefundSource {
				unpaid += batch.Available
			}
			if err := tx.Model(&batch).Updates(map[string]any{"transferred": batch.Transferred + batch.Available, "available": 0}).Error; err != nil {
				return err
			}
		}
		if total != wallet.Available {
			return ErrSubsiteFinanceConflict
		}
		if total > common.MaxWalletQuota-user.Quota || unpaid > common.MaxQuota-user.UnpaidQuotaBalance {
			return ErrWalletQuotaLimitExceeded
		}
		if total > 0 {
			if err := tx.Model(&user).Updates(map[string]any{
				"quota": gorm.Expr("quota + ?", total), "unpaid_quota_balance": gorm.Expr("unpaid_quota_balance + ?", unpaid),
			}).Error; err != nil {
				return err
			}
			if err := tx.Model(wallet).Update("available", 0).Error; err != nil {
				return err
			}
		}
		accepted = SubsiteTakeover{SiteID: siteID, UserID: userID, Quota: total, AcceptedAt: common.GetTimestamp()}
		if err := tx.Create(&accepted).Error; err != nil {
			return err
		}
		if err := tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: userID, Action: "takeover_accept", SubjectID: userID}).Error; err != nil {
			return err
		}
		credited = total
		return nil
	})
	if err == nil && credited != 0 {
		syncCreditUserQuotaCache(userID, credited, "subsite takeover")
	}
	return err
}

type SubsiteClosureFinance struct {
	AvailablePaidQuota             int64 `json:"available_paid_quota"`
	HeldPaidQuota                  int64 `json:"held_paid_quota"`
	PendingTopUps                  int64 `json:"pending_topups"`
	PendingRefunds                 int64 `json:"pending_refunds"`
	UnusedCodes                    int64 `json:"unused_codes"`
	OpenWithdrawals                int64 `json:"open_withdrawals"`
	OpenUsageHolds                 int64 `json:"open_usage_holds"`
	PendingSubscriptionOrders      int64 `json:"pending_subscription_orders"`
	PendingSubscriptionRefunds     int64 `json:"pending_subscription_refunds"`
	PendingSubscriptionSettlements int64 `json:"pending_subscription_settlements"`
	OpenAsyncTasks                 int64 `json:"open_async_tasks"`
	PaymentDisputes                int64 `json:"payment_disputes"`
}

func GetSubsiteClosureFinance(siteID int) (*SubsiteClosureFinance, error) {
	if siteID <= 0 {
		return nil, ErrSubsiteInvalidFinance
	}
	var result SubsiteClosureFinance
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := tx.Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		paymentRoots := tx.Model(&SubsiteRechargeBatch{}).Select("id").Where("site_id = ? AND source = ? AND user_id > 0 AND origin_batch_id = 0", siteID, "payment")
		if err := tx.Model(&SubsiteRechargeBatch{}).Where("site_id = ? AND (source = ? OR correction_batch_id IN (?))", siteID, "payment", paymentRoots).
			Select("COALESCE(SUM(available), 0) AS available_paid_quota, COALESCE(SUM(held), 0) AS held_paid_quota").Scan(&result).Error; err != nil {
			return err
		}
		for _, query := range []struct {
			model  any
			states []string
			count  *int64
		}{
			{&TopUp{}, []string{common.TopUpStatusPending}, &result.PendingTopUps},
			{&SubsiteRefund{}, subsiteUnresolvedRefundStatuses, &result.PendingRefunds},
			{&SubsiteRedeemCode{}, []string{"unused"}, &result.UnusedCodes},
			{&SubsiteWithdrawal{}, []string{"pending", "approved", "paying"}, &result.OpenWithdrawals},
			{&SubsiteWalletHold{}, []string{"held"}, &result.OpenUsageHolds},
			{&SubscriptionOrder{}, []string{common.TopUpStatusPending}, &result.PendingSubscriptionOrders},
			{&SubsitePaymentDispute{}, []string{"open", "loss_review"}, &result.PaymentDisputes},
		} {
			if err := tx.Model(query.model).Where("site_id = ? AND status IN ?", siteID, query.states).Count(query.count).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&SubscriptionOrder{}).Where("site_id = ? AND closure_refund IN ?", siteID, []string{"review", "processing"}).Count(&result.PendingSubscriptionRefunds).Error; err != nil {
			return err
		}
		if err := SubsitePendingSubscriptionSettlements(tx, siteID).Count(&result.PendingSubscriptionSettlements).Error; err != nil {
			return err
		}
		return tx.Model(&Task{}).Where("site_id = ? AND (status NOT IN ? OR subsite_settlement_pending = ?)", siteID, []string{TaskStatusSuccess, TaskStatusFailure}, true).Count(&result.OpenAsyncTasks).Error
	})
	return &result, err
}

// ReconcileClosedSubsite 为已关闭的站点归还未用代码资金，并将可退的本金登记为待核实退款。
func ReconcileClosedSubsite(siteID int) error {
	var site Subsite
	if err := DB.Where("status = ?", SubsiteClosed).First(&site, siteID).Error; err != nil {
		return err
	}
	var failures []error
	for afterID := 0; ; {
		var teams []SubsiteTeam
		if err := DB.Select("id").Where("site_id = ? AND status <> ? AND id > ?", siteID, SubsiteClosed, afterID).
			Order("id ASC").Limit(100).Find(&teams).Error; err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(teams) == 0 {
			break
		}
		for _, team := range teams {
			afterID = team.ID
			if err := CloseSubsiteTeam(context.Background(), siteID, team.ID, 0, true); err != nil && !errors.Is(err, ErrSubsiteFinanceConflict) {
				failures = append(failures, err)
			}
		}
	}
	for afterID := int64(0); ; {
		var codes []SubsiteRedeemCode
		if err := DB.Select("id").Where("site_id = ? AND status = ? AND id > ?", siteID, "unused", afterID).Order("id ASC").Limit(100).Find(&codes).Error; err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(codes) == 0 {
			break
		}
		for _, code := range codes {
			afterID = code.ID
			if err := closeUnusedSubsiteCode(siteID, site.OwnerID, code.ID, false); err != nil {
				failures = append(failures, err)
			}
		}
	}
	for afterID := int64(0); ; {
		var batches []SubsiteRechargeBatch
		correctionRoots := DB.Model(&SubsiteRechargeBatch{}).Select("correction_batch_id").
			Where("site_id = ? AND user_id > 0 AND available > 0 AND disputed_at = 0 AND correction_batch_id > 0", siteID)
		query := DB.Where("site_id = ? AND user_id > 0 AND source = ? AND id > ? AND disputed_at = 0 AND (available > 0 OR id IN (?))", siteID, "payment", afterID, correctionRoots)
		if site.TakeoverEnabled {
			accepted := DB.Model(&SubsiteTakeover{}).Select("user_id").Where("site_id = ?", siteID)
			query = query.Where("user_id IN (?)", accepted)
		}
		if err := query.
			Order("id ASC").Limit(100).Find(&batches).Error; err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(batches) == 0 {
			break
		}
		for _, batch := range batches {
			afterID = batch.ID
			if batch.OriginalQuota <= 0 {
				failures = append(failures, ErrSubsiteFinanceConflict)
				continue
			}
			var quota int
			if err := availableSubsiteRefundBatches(DB, &batch).Select("COALESCE(SUM(available), 0)").Scan(&quota).Error; err != nil {
				failures = append(failures, err)
				continue
			}
			if quota <= 0 {
				continue
			}
			var last int64
			if err := DB.Model(&SubsiteRefund{}).Where("batch_id = ?", batch.ID).Select("COALESCE(MAX(id), 0)").Scan(&last).Error; err != nil {
				failures = append(failures, err)
				continue
			}
			reference := fmt.Sprintf("closure:%d:%d", batch.ID, last)
			_, err := reserveSubsiteRefund(siteID, batch.UserID, batch.OrderNo, reference, quota, batch.ID)
			if err != nil && !errors.Is(err, ErrSubsiteFinanceConflict) && !errors.Is(err, ErrSubsiteInsufficientQuota) && !errors.Is(err, ErrSubsiteInvalidFinance) {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func ReconcileClosedSubsites() error {
	var failures []error
	for afterID := 0; ; {
		var sites []Subsite
		if err := DB.Select("id").Where("status = ? AND id > ?", SubsiteClosed, afterID).Order("id ASC").Limit(100).Find(&sites).Error; err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(sites) == 0 {
			return errors.Join(failures...)
		}
		for _, site := range sites {
			afterID = site.ID
			if err := ReconcileClosedSubsite(site.ID); err != nil {
				failures = append(failures, err)
			}
		}
	}
}
