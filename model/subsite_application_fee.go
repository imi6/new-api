package model

import (
	"context"
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const SubsiteApplicationFeeOptionKey = "SubsiteApplicationFee"

var ErrSubsiteApplicationFeeAmountRequired = errors.New("subsite application fee or threshold required")

type SubsiteApplicationFeeSettings struct {
	Enabled             bool   `json:"enabled"`
	MinimumPaidQuota    int    `json:"minimum_paid_quota"`
	FeeQuota            int    `json:"fee_quota"`
	ApplicationEnabled  *bool  `json:"application_enabled"`
	AutomaticApproval   *bool  `json:"automatic_approval,omitempty"`
	Version             *int64 `json:"version"`
	DefaultMixedRebates *bool  `json:"default_mixed_rebates,omitempty"`
}

type SubsiteApplicationFeeOffer struct {
	SubsiteApplicationFeeSettings
	// 兼容旧客户端读取开通费门槛进度的字段。
	VerifiedPaidQuota     int  `json:"verified_paid_quota"`
	EligibleRechargeQuota int  `json:"eligible_recharge_quota"`
	TotalPaidQuota        int  `json:"total_paid_quota"`
	RedeemedQuota         int  `json:"redeemed_quota"`
	ChargeQuota           int  `json:"charge_quota"`
	CanApply              bool `json:"can_apply"`
}

type SubsiteOpeningFee struct {
	ApplicationID     int    `json:"application_id" gorm:"primaryKey;autoIncrement:false"`
	UserID            int    `json:"-" gorm:"not null;index"`
	MinimumPaidQuota  int    `json:"minimum_paid_quota" gorm:"type:bigint;not null"`
	VerifiedPaidQuota int    `json:"verified_paid_quota" gorm:"type:bigint;not null"`
	ChargedQuota      int    `json:"charged_quota" gorm:"type:bigint;not null"`
	UnpaidQuota       int    `json:"-" gorm:"type:bigint;not null"`
	Status            string `json:"status" gorm:"size:16;not null"`
	RefundedAt        int64  `json:"refunded_at,omitempty"`
}

func GetSubsiteApplicationFeeSettings(ctx context.Context) (SubsiteApplicationFeeSettings, error) {
	settings, _, err := readSubsiteApplicationFeeSettings(DB.WithContext(ctx))
	return settings, err
}

func readSubsiteApplicationFeeSettings(tx *gorm.DB) (SubsiteApplicationFeeSettings, *Option, error) {
	var settings SubsiteApplicationFeeSettings
	var option Option
	err := tx.Where(&Option{Key: SubsiteApplicationFeeOptionKey}).First(&option).Error
	if err == nil {
		err = common.UnmarshalJsonStr(option.Value, &settings)
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return settings, nil, err
	}
	if settings.ApplicationEnabled == nil {
		settings.ApplicationEnabled = new(true)
	}
	if settings.AutomaticApproval == nil {
		settings.AutomaticApproval = new(true)
	}
	if settings.DefaultMixedRebates == nil {
		settings.DefaultMixedRebates = new(true)
	}
	if settings.Version == nil {
		settings.Version = new(int64)
	}
	if option.Key == "" {
		return settings, nil, nil
	}
	return settings, &option, err
}

func SaveSubsiteApplicationFeeSettings(ctx context.Context, actor int, settings SubsiteApplicationFeeSettings) error {
	if actor <= 0 || settings.MinimumPaidQuota < 0 || settings.MinimumPaidQuota > common.MaxWalletQuota ||
		settings.FeeQuota < 0 || settings.FeeQuota > common.MaxWalletQuota {
		return ErrSubsiteInvalid
	}
	if settings.Enabled && settings.MinimumPaidQuota == 0 && settings.FeeQuota == 0 {
		return ErrSubsiteApplicationFeeAmountRequired
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, option, err := readSubsiteApplicationFeeSettings(lockForUpdate(tx))
		if err != nil {
			return err
		}
		if settings.Version != nil && *settings.Version != *current.Version {
			return ErrSubsiteConflict
		}
		if settings.ApplicationEnabled == nil {
			settings.ApplicationEnabled = current.ApplicationEnabled
		}
		if settings.AutomaticApproval == nil {
			settings.AutomaticApproval = current.AutomaticApproval
		}
		if settings.DefaultMixedRebates == nil {
			settings.DefaultMixedRebates = current.DefaultMixedRebates
		}
		settings.Version = new(*current.Version + 1)
		value, err := common.Marshal(settings)
		if err != nil {
			return err
		}
		if option == nil {
			if err := tx.Create(&Option{Key: SubsiteApplicationFeeOptionKey, Value: string(value)}).Error; err != nil {
				return err
			}
		} else if err := tx.Model(option).Update("value", string(value)).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{ActorID: actor, Action: "application_fee_settings"}).Error
	})
}

func GetSubsiteApplicationFeeOffer(ctx context.Context, userID int) (SubsiteApplicationFeeOffer, error) {
	return subsiteApplicationFeeOffer(DB.WithContext(ctx), userID, true)
}

// 遍历这些主站用户的实付充值本金；找到所需数据后，调用方可提前停止。
func visitPaidRecharges(tx *gorm.DB, forUsers func(*gorm.DB) *gorm.DB, visit func(userID, quota int) bool) error {
	subscriptions := forUsers(tx.Model(&SubscriptionOrder{})).Select("user_id, trade_no").Where("trade_no IS NOT NULL")
	rows, err := forUsers(tx.Model(&TopUp{})).
		Where("site_id = ? AND status = ?", 0, common.TopUpStatusSuccess).
		Where("(verified_paid_quota > 0 OR amount > 0 OR (money > 0 AND (payment_provider = ? OR (COALESCE(payment_provider, '') = '' AND payment_method = ?))))",
			PaymentProviderStripe, PaymentMethodStripe).
		Where("(user_id, trade_no) NOT IN (?)", subscriptions).
		Select("user_id, COALESCE(amount, 0), COALESCE(money, 0), COALESCE(payment_provider, ''), COALESCE(payment_method, ''), verified_paid_quota").
		Order("user_id ASC").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var order TopUp
		if err := rows.Scan(&order.UserId, &order.Amount, &order.Money, &order.PaymentProvider, &order.PaymentMethod, &order.VerifiedPaidQuota); err != nil {
			return err
		}
		if order.PaymentProvider == PaymentProviderBalance || (order.PaymentProvider == "" && order.PaymentMethod == PaymentMethodBalance) {
			continue
		}
		quota := order.VerifiedPaidQuota
		if quota <= 0 {
			quota = legacyRechargePrincipal(order)
		}
		if quota > 0 && !visit(order.UserId, quota) {
			break
		}
	}
	return rows.Err()
}

func subsiteApplicationRechargeTotal(tx *gorm.DB, userID int) (int, error) {
	total := 0
	err := visitPaidRecharges(tx, func(query *gorm.DB) *gorm.DB {
		return query.Where("user_id = ?", userID)
	}, func(_ int, quota int) bool {
		total += min(quota, common.MaxWalletQuota-total)
		return total < common.MaxWalletQuota
	})
	return total, err
}

func paidRedemptions(tx *gorm.DB) *gorm.DB {
	// 清理兑换码会软删除已使用记录，已到账的历史额度仍应显示。
	return tx.Unscoped().Model(&Redemption{}).Where("redeemed_time > 0 AND quota > 0 AND is_gift = ?", false)
}

func subsiteApplicationRedeemedQuota(tx *gorm.DB, userID int) (int, error) {
	rows, err := paidRedemptions(tx).Select("quota").Where("used_user_id = ?", userID).
		Rows()
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	total := 0
	for rows.Next() {
		var quota int64
		if err := rows.Scan(&quota); err != nil {
			return 0, err
		}
		total += int(min(quota, int64(common.MaxWalletQuota-total)))
		if total == common.MaxWalletQuota {
			break
		}
	}
	return total, rows.Err()
}

// legacyRechargePrincipal 按旧渠道的订单字段还原充值本金，沿用各渠道的结算单位。
func legacyRechargePrincipal(order TopUp) int {
	provider := order.PaymentProvider
	if provider == "" {
		switch order.PaymentMethod {
		case PaymentMethodStripe, PaymentMethodCreem, PaymentMethodBalance:
			provider = order.PaymentMethod
		default:
			provider = PaymentProviderEpay
		}
	}
	var amount decimal.Decimal
	switch provider {
	case PaymentProviderCreem:
		// Creem 订单直接保存额度。
		return int(min(order.Amount, common.MaxWalletQuota))
	case PaymentProviderStripe:
		if order.Money <= 0 || math.IsNaN(order.Money) || math.IsInf(order.Money, 0) {
			return 0
		}
		amount = decimal.NewFromFloat(order.Money)
	case PaymentProviderEpay, PaymentProviderWaffo, PaymentProviderWaffoPancake:
		amount = decimal.NewFromInt(order.Amount)
	default:
		return 0
	}
	quota, err := paidQuotaForUSD(amount)
	if err != nil {
		return 0
	}
	return quota
}

func subsiteApplicationFeeOffer(tx *gorm.DB, userID int, includeRechargeDetails bool) (SubsiteApplicationFeeOffer, error) {
	settings, _, err := readSubsiteApplicationFeeSettings(tx)
	offer := SubsiteApplicationFeeOffer{SubsiteApplicationFeeSettings: settings}
	offer.DefaultMixedRebates = nil
	if err != nil || !*settings.ApplicationEnabled {
		return offer, err
	}
	hasThreshold := settings.Enabled && settings.MinimumPaidQuota > 0
	if hasThreshold || includeRechargeDetails {
		offer.TotalPaidQuota, err = subsiteApplicationRechargeTotal(tx, userID)
		if err != nil {
			return offer, err
		}
		offer.RedeemedQuota, err = subsiteApplicationRedeemedQuota(tx, userID)
		if err != nil {
			return offer, err
		}
		offer.EligibleRechargeQuota = offer.TotalPaidQuota + min(offer.RedeemedQuota, common.MaxWalletQuota-offer.TotalPaidQuota)
		offer.VerifiedPaidQuota = offer.EligibleRechargeQuota
	}
	if !settings.Enabled {
		offer.CanApply = true
		return offer, nil
	}
	if hasThreshold && offer.EligibleRechargeQuota >= settings.MinimumPaidQuota {
		offer.CanApply = true
		return offer, nil
	}
	offer.ChargeQuota = settings.FeeQuota
	offer.CanApply = offer.ChargeQuota > 0 && SubsitePlatformFundingAvailable()
	return offer, nil
}

func loadSubsiteOpeningFee(tx *gorm.DB, application *SubsiteApplication) error {
	var fee SubsiteOpeningFee
	err := tx.Where("application_id = ?", application.ID).First(&fee).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err == nil {
		application.Fee = &fee
	}
	return err
}

func chargeSubsiteOpeningFeeTx(tx *gorm.DB, application *SubsiteApplication, offer SubsiteApplicationFeeOffer) error {
	fee := &SubsiteOpeningFee{ApplicationID: application.ID, UserID: application.UserID, MinimumPaidQuota: offer.MinimumPaidQuota,
		VerifiedPaidQuota: offer.EligibleRechargeQuota, ChargedQuota: offer.ChargeQuota, Status: "waived"}
	if offer.ChargeQuota > 0 {
		var user User
		if err := lockForUpdate(tx).Select("id", "quota", "unpaid_quota_balance").First(&user, application.UserID).Error; err != nil {
			return err
		}
		if user.Quota < offer.ChargeQuota || user.UnpaidQuotaBalance < 0 {
			return ErrSubsiteInsufficientQuota
		}
		fee.UnpaidQuota = min(offer.ChargeQuota, user.UnpaidQuotaBalance)
		fee.Status = "held"
		if err := tx.Model(&user).Updates(map[string]any{"quota": gorm.Expr("quota - ?", fee.ChargedQuota),
			"unpaid_quota_balance": gorm.Expr("unpaid_quota_balance - ?", fee.UnpaidQuota)}).Error; err != nil {
			return err
		}
	}
	if err := tx.Create(fee).Error; err != nil {
		return err
	}
	application.Fee = fee
	return nil
}

func settleSubsiteOpeningFeeTx(tx *gorm.DB, application *SubsiteApplication, approved bool) (int, error) {
	var fee SubsiteOpeningFee
	err := lockForUpdate(tx).Where("application_id = ?", application.ID).First(&fee).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	application.Fee = &fee
	if fee.Status != "held" {
		return 0, nil
	}
	if approved {
		fee.Status = "paid"
		return 0, tx.Model(&fee).Update("status", fee.Status).Error
	}
	return refundSubsiteOpeningFeeTx(tx, application, &fee)
}

func refundSubsiteOpeningFeeTx(tx *gorm.DB, application *SubsiteApplication, fee *SubsiteOpeningFee) (int, error) {
	if fee.UserID != application.UserID || fee.ChargedQuota <= 0 || fee.UnpaidQuota < 0 ||
		fee.UnpaidQuota > fee.ChargedQuota || fee.RefundedAt != 0 {
		return 0, ErrSubsiteConflict
	}
	refundedAt := common.GetTimestamp()
	result := tx.Model(fee).Where("status = ?", fee.Status).
		Updates(map[string]any{"status": "refunded", "refunded_at": refundedAt})
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, ErrSubsiteConflict
	}
	if err := creditTopUpQuota(tx, fee.UserID, fee.ChargedQuota, fee.ChargedQuota-fee.UnpaidQuota, nil); err != nil {
		return 0, err
	}
	fee.Status, fee.RefundedAt = "refunded", refundedAt
	return fee.ChargedQuota, nil
}

// FindSubsiteOpeningApproval 从审批审计或通知追溯原申请。直建站没有申请，旧审计可能没有收件人。
func FindSubsiteOpeningApproval(tx *gorm.DB, siteID int) (applicationID, recipientID int, err error) {
	if siteID <= 0 {
		return 0, 0, ErrSubsiteInvalid
	}
	var audits []int
	if err := tx.Model(&SubsiteAudit{}).Where("site_id = ? AND action = ?", siteID, "application_approved").
		Limit(2).Pluck("subject_id", &audits).Error; err != nil {
		return 0, 0, err
	}
	if len(audits) > 1 || len(audits) == 1 && audits[0] <= 0 {
		return 0, 0, ErrSubsiteConflict
	}
	if len(audits) == 1 {
		applicationID = audits[0]
	}
	var notices []SubsiteNotice
	if err := tx.Select("subject_id", "recipient_id").Where("site_id = ? AND action = ?", siteID, "application_approved").
		Limit(2).Find(&notices).Error; err != nil {
		return 0, 0, err
	}
	if len(notices) == 0 {
		return applicationID, 0, nil
	}
	notice := notices[0]
	if len(notices) != 1 || notice.RecipientID <= 0 || notice.SubjectID <= 0 || applicationID != 0 && applicationID != notice.SubjectID {
		return 0, 0, ErrSubsiteConflict
	}
	return notice.SubjectID, notice.RecipientID, nil
}

// revokeSubsiteOpeningTx 在撤销事务中关闭原申请，分站转让后仍将费用退给原付款人。
func revokeSubsiteOpeningTx(tx *gorm.DB, site *Subsite) (applicantID, refundedQuota int, err error) {
	applicationID, recipientID, err := FindSubsiteOpeningApproval(tx, site.ID)
	if err != nil || applicationID == 0 {
		return 0, 0, err
	}
	var application SubsiteApplication
	if err := lockForUpdate(tx).First(&application, applicationID).Error; err != nil {
		return 0, 0, err
	}
	if application.Status != "approved" || application.UserID <= 0 || recipientID != 0 && recipientID != application.UserID {
		return 0, 0, ErrSubsiteConflict
	}
	if err := loadSubsiteOpeningFee(lockForUpdate(tx), &application); err != nil {
		return 0, 0, err
	}
	if fee := application.Fee; fee != nil {
		if fee.UserID != application.UserID {
			return 0, 0, ErrSubsiteConflict
		}
		switch fee.Status {
		case "paid":
			refundedQuota, err = refundSubsiteOpeningFeeTx(tx, &application, fee)
			if err != nil {
				return 0, 0, err
			}
		case "waived":
			if fee.ChargedQuota != 0 || fee.UnpaidQuota != 0 {
				return 0, 0, ErrSubsiteConflict
			}
		case "refunded":
			if fee.RefundedAt <= 0 {
				return 0, 0, ErrSubsiteConflict
			}
		default:
			return 0, 0, ErrSubsiteConflict
		}
	}
	result := tx.Model(&application).Where("status = ?", "approved").Update("status", "revoked")
	if result.Error != nil {
		return 0, 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, 0, ErrSubsiteConflict
	}
	return application.UserID, refundedQuota, nil
}
