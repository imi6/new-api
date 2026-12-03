package model

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// SubsiteSubscriptionOffer 由平台授权套餐销售，并单独保存易支付使用的人民币分。
type SubsiteSubscriptionOffer struct {
	SiteID     int   `json:"-" gorm:"primaryKey;autoIncrement:false"`
	PlanID     int   `json:"plan_id" gorm:"primaryKey;autoIncrement:false"`
	PriceMinor int64 `json:"price_minor" gorm:"not null"`
}

type SubsiteSubscriptionRefund struct {
	OrderID   int    `json:"order_id" gorm:"primaryKey;autoIncrement:false"`
	SiteID    int    `json:"site_id" gorm:"not null;index"`
	Gateway   string `json:"gateway" gorm:"size:64;not null;uniqueIndex:uq_subsite_subscription_refund_proof,priority:1"`
	Merchant  string `json:"-" gorm:"size:128;not null;uniqueIndex:uq_subsite_subscription_refund_proof,priority:2"`
	Evidence  string `json:"evidence" gorm:"size:128;not null;uniqueIndex:uq_subsite_subscription_refund_proof,priority:3"`
	PaidMinor int64  `json:"paid_minor" gorm:"not null"`
	ActorID   int    `json:"actor_id" gorm:"not null"`
	CreatedAt int64  `json:"created_at"`
}

func ListSubsiteSubscriptionOffers(ctx context.Context, siteID int) ([]SubsiteSubscriptionOffer, error) {
	rows := []SubsiteSubscriptionOffer{}
	err := DB.WithContext(ctx).Where("site_id = ?", siteID).Order("plan_id ASC").Find(&rows).Error
	return rows, err
}

func ReplaceSubsiteSubscriptionOffers(tx *gorm.DB, site *Subsite, offers []SubsiteSubscriptionOffer) error {
	if offers == nil || len(offers) > 100 {
		return ErrSubsiteInvalid
	}
	seen := make(map[int]bool, len(offers))
	for i := range offers {
		offer := &offers[i]
		if offer.PlanID <= 0 || offer.PriceMinor <= 0 || offer.PriceMinor > 999900 || seen[offer.PlanID] {
			return ErrSubsiteInvalid
		}
		var plan SubscriptionPlan
		if err := tx.First(&plan, offer.PlanID).Error; err != nil {
			return err
		}
		if !subsiteSubscriptionPlanSupported(&plan) {
			return ErrSubsiteInvalid
		}
		seen[offer.PlanID] = true
		offer.SiteID = site.ID
	}
	if err := tx.Where("site_id = ?", site.ID).Delete(&SubsiteSubscriptionOffer{}).Error; err != nil {
		return err
	}
	if len(offers) > 0 {
		return tx.Create(&offers).Error
	}
	return nil
}

// 首次支持沿用当前授权分组消费。套餐升降组不得写入主站用户分组。
func subsiteSubscriptionPlanSupported(plan *SubscriptionPlan) bool {
	return strings.TrimSpace(plan.UpgradeGroup) == "" && strings.TrimSpace(plan.DowngradeGroup) == ""
}

func ListSubsiteSubscriptionPlans(ctx context.Context, siteID int) ([]SubscriptionPlan, error) {
	allowed := DB.Model(&SubsiteSubscriptionOffer{}).Select("plan_id").Where("site_id = ?", siteID)
	plans := []SubscriptionPlan{}
	if err := DB.WithContext(ctx).Where("enabled = ? AND id IN (?)", true, allowed).Order("sort_order DESC, id DESC").Find(&plans).Error; err != nil {
		return nil, err
	}
	offers, err := ListSubsiteSubscriptionOffers(ctx, siteID)
	if err != nil {
		return nil, err
	}
	prices := make(map[int]int64, len(offers))
	for _, offer := range offers {
		prices[offer.PlanID] = offer.PriceMinor
	}
	visible := make([]SubscriptionPlan, 0, len(plans))
	for _, plan := range plans {
		if prices[plan.Id] <= 0 || !subsiteSubscriptionPlanSupported(&plan) {
			continue
		}
		plan.PriceAmount = float64(prices[plan.Id]) / 100
		plan.Currency = "CNY"
		plan.AllowBalancePay = common.GetPointer(false)
		plan.AllowWalletOverflow = common.GetPointer(true)
		plan.StripePriceId = ""
		plan.CreemProductId = ""
		plan.WaffoPancakeProductId = ""
		visible = append(visible, plan)
	}
	return visible, nil
}

func InsertSubsiteSubscriptionOrder(ctx context.Context, order *SubscriptionOrder) error {
	if order.SiteID <= 0 || order.EpayMerchantID == "" || order.PaymentProvider != PaymentProviderEpay || order.Status != common.TopUpStatusPending {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id", "status").First(&site, order.SiteID).Error; err != nil {
			return err
		}
		if site.Status != SubsiteActive {
			return ErrSubsiteConflict
		}
		var user User
		if err := lockForUpdate(tx).Select("id").Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", order.UserId, site.ID, common.UserStatusEnabled, common.RoleCommonUser).Take(&user).Error; err != nil {
			return err
		}
		var offer SubsiteSubscriptionOffer
		if err := tx.Where("site_id = ? AND plan_id = ?", site.ID, order.PlanId).Take(&offer).Error; err != nil {
			return err
		}
		var plan SubscriptionPlan
		if err := lockForUpdate(tx).Where("enabled = ?", true).First(&plan, offer.PlanID).Error; err != nil {
			return err
		}
		if offer.PriceMinor <= 0 || !subsiteSubscriptionPlanSupported(&plan) {
			return ErrSubsiteInvalid
		}
		if plan.MaxPurchasePerUser > 0 {
			var orders int64
			if err := tx.Model(&SubscriptionOrder{}).Where("user_id = ? AND site_id = ? AND plan_id = ? AND status IN ?", order.UserId, site.ID, plan.Id, []string{common.TopUpStatusPending, common.TopUpStatusSuccess}).Count(&orders).Error; err != nil {
				return err
			}
			if orders >= int64(plan.MaxPurchasePerUser) {
				return common.NewMessage("Purchase limit for this plan has been reached")
			}
		}
		plan.AllowWalletOverflow = common.GetPointer(true)
		snapshot, err := common.Marshal(plan)
		if err != nil {
			return err
		}
		order.PlanSnapshot = string(snapshot)
		order.PaidMinor = offer.PriceMinor
		order.Money = float64(offer.PriceMinor) / 100
		return tx.Create(order).Error
	})
}

func subsiteSubscriptionOrderPlan(order *SubscriptionOrder) (*SubscriptionPlan, error) {
	var plan SubscriptionPlan
	if err := common.UnmarshalJsonStr(order.PlanSnapshot, &plan); err != nil {
		return nil, err
	}
	if plan.Id != order.PlanId || !subsiteSubscriptionPlanSupported(&plan) {
		return nil, errors.New("invalid subsite subscription order plan")
	}
	// 下单时已占用购买名额，有效回调按当时的权益履约。
	plan.MaxPurchasePerUser = 0
	return &plan, nil
}

func subscriptionPlanForQuotaReset(tx *gorm.DB, sub *UserSubscription) (*SubscriptionPlan, error) {
	if sub.SiteID == 0 {
		return getSubscriptionPlanByIdTx(tx, sub.PlanId)
	}
	return &SubscriptionPlan{QuotaResetPeriod: sub.SubsiteResetPeriod, QuotaResetCustomSeconds: sub.SubsiteResetSeconds}, nil
}

func GetUserSubscriptionSummariesForSite(ctx context.Context, userID, siteID int) ([]SubscriptionSummary, error) {
	var subscriptions []UserSubscription
	if err := DB.WithContext(ctx).Where("user_id = ? AND site_id = ?", userID, siteID).Order("end_time DESC, id DESC").Find(&subscriptions).Error; err != nil {
		return nil, err
	}
	return buildSubscriptionSummaries(subscriptions), nil
}

func ResizeSubsiteSubscriptionPreConsume(requestID string, subscriptionID, siteID, userID int, amount int64) (*SubscriptionPreConsumeResult, error) {
	if amount <= 0 || amount > common.MaxQuota || siteID <= 0 || subscriptionID <= 0 || userID <= 0 {
		return nil, ErrSubsiteInvalidFinance
	}
	var result SubscriptionPreConsumeResult
	var tokenKey string
	err := DB.Transaction(func(tx *gorm.DB) error {
		var record SubscriptionPreConsumeRecord
		if err := lockForUpdate(tx).Where("request_id = ? AND user_subscription_id = ? AND user_id = ?", requestID, subscriptionID, userID).Take(&record).Error; err != nil {
			return err
		}
		if record.Status != "consumed" {
			return ErrSubsiteFinanceConflict
		}
		var sub UserSubscription
		if err := lockForUpdate(tx).Where("id = ? AND site_id = ? AND user_id = ?", subscriptionID, siteID, userID).Take(&sub).Error; err != nil {
			return err
		}
		if sub.LastResetTime != record.CycleStartedAt || record.PreConsumed > sub.AmountUsed {
			return ErrSubsiteFinanceConflict
		}
		before := sub.AmountUsed - record.PreConsumed
		if amount > common.MaxWalletQuota-before || sub.AmountTotal > 0 && amount > sub.AmountTotal-before {
			return ErrSubsiteInsufficientQuota
		}
		after := before + amount
		debit := int(amount - record.PreConsumed)
		var err error
		tokenKey, err = adjustSubsiteTokenQuotaTx(tx, &SubsiteWalletHold{SiteID: siteID, UserID: userID, TokenID: record.SettlementTokenID}, debit, debit > 0)
		if err != nil {
			return err
		}
		if err := tx.Model(&sub).Update("amount_used", after).Error; err != nil {
			return err
		}
		if err := tx.Model(&record).Update("pre_consumed", amount).Error; err != nil {
			return err
		}
		result = SubscriptionPreConsumeResult{UserSubscriptionId: sub.Id, PreConsumed: amount, AmountTotal: sub.AmountTotal, AmountUsedBefore: before, AmountUsedAfter: after}
		return nil
	})
	if err == nil {
		syncSubsiteTokenQuota(tokenKey)
	}
	return &result, err
}

// SettleSubsiteSubscriptionPreConsume 用原预扣记录结算。周期切换后不能从新周期退回旧预扣。
func SettleSubsiteSubscriptionPreConsume(requestID string, subscriptionID, siteID, userID int, actual int64) error {
	_, err := SettleSubsiteSubscriptionPreConsumeWithDelta(requestID, subscriptionID, siteID, userID, actual)
	return err
}

// SettleSubsiteSubscriptionPreConsumeWithDelta 返回本次事务实际写入订阅用量的差额。
func SettleSubsiteSubscriptionPreConsumeWithDelta(requestID string, subscriptionID, siteID, userID int, actual int64) (int64, error) {
	return SettleSubsiteSubscriptionWithToken(requestID, subscriptionID, siteID, userID, 0, actual, nil)
}

// SubsiteSubscriptionUsage 保存同步请求的消费统计归属。
type SubsiteSubscriptionUsage struct {
	ChannelID int
}

func SettleSubsiteSubscriptionWithToken(requestID string, subscriptionID, siteID, userID, tokenID int, actual int64, usage *SubsiteSubscriptionUsage) (int64, error) {
	if siteID <= 0 || userID <= 0 || subscriptionID <= 0 || tokenID < 0 || actual < 0 || actual > common.MaxQuota ||
		usage != nil && usage.ChannelID < 0 {
		return 0, ErrSubsiteInvalidFinance
	}
	var result subsiteSubscriptionSettlementCharge
	err := DB.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = settleSubsiteSubscriptionPreConsumeTx(tx, requestID, subscriptionID, siteID, userID, tokenID, actual, false, usage)
		return err
	})
	if err != nil {
		return 0, err
	}
	if result.pending {
		return 0, ErrSubsiteInsufficientQuota
	}
	syncSubsiteTokenQuota(result.tokenKey)
	return result.applied, nil
}

type subsiteSubscriptionSettlementCharge struct {
	charged  int64
	applied  int64
	pending  bool
	tokenKey string
}

// settleSubsiteSubscriptionPreConsumeTx 结算原请求所属周期，返回实收金额与本次写入的差额。
func settleSubsiteSubscriptionPreConsumeTx(tx *gorm.DB, requestID string, subscriptionID, siteID, userID, tokenID int, actual int64, reconcileLegacyTaskToken bool, usage *SubsiteSubscriptionUsage) (subsiteSubscriptionSettlementCharge, error) {
	var result subsiteSubscriptionSettlementCharge
	var record SubscriptionPreConsumeRecord
	if err := lockForUpdate(tx).Where("request_id = ? AND user_subscription_id = ? AND user_id = ?", requestID, subscriptionID, userID).Take(&record).Error; err != nil {
		return result, err
	}
	if record.PreConsumed < 0 || record.PreConsumed > common.MaxQuota {
		return result, ErrSubsiteFinanceConflict
	}
	var sub UserSubscription
	if err := lockForUpdate(tx).Where("id = ? AND site_id = ? AND user_id = ?", subscriptionID, siteID, userID).Take(&sub).Error; err != nil {
		return result, err
	}
	if record.SettlementTokenID > 0 && record.SettlementTokenID != tokenID {
		return result, ErrSubsiteFinanceConflict
	}
	result.charged = actual
	if record.Status == "settled" && record.FinalQuota == actual {
		if !reconcileLegacyTaskToken {
			return result, nil
		}
		var resolution SubsiteSubscriptionSettlementResolution
		if err := tx.Select("action", "deficit_quota").Where("request_id = ? AND site_id = ?", requestID, siteID).Find(&resolution).Error; err != nil {
			return result, err
		}
		if resolution.Action == "waive" {
			if resolution.DeficitQuota <= 0 || resolution.DeficitQuota != actual-record.PreConsumed {
				return result, ErrSubsiteFinanceConflict
			}
			result.charged -= resolution.DeficitQuota
		}
		if record.SettlementTokenID == 0 {
			debit := int(result.charged - record.PreConsumed)
			key, err := adjustSubsiteTokenQuotaTx(tx, &SubsiteWalletHold{SiteID: siteID, UserID: userID, TokenID: tokenID}, debit, debit > 0)
			result.tokenKey = key
			return result, err
		}
		return result, nil
	}
	if record.Status != "consumed" && !(record.Status == "settlement_pending" && record.FinalQuota == actual) {
		return result, ErrSubsiteFinanceConflict
	}
	if record.Status == "consumed" && usage != nil {
		record.TrackUsage = true
		record.UsageChannelID = usage.ChannelID
	}
	delta := actual - record.PreConsumed
	status := "settled"
	if sub.LastResetTime != record.CycleStartedAt {
		result.pending = delta > 0
	} else if delta > common.MaxWalletQuota-sub.AmountUsed || sub.AmountTotal > 0 && delta > sub.AmountTotal-sub.AmountUsed {
		result.pending = true
	}
	if !result.pending {
		debit := int(delta)
		key, err := adjustSubsiteTokenQuotaTx(tx, &SubsiteWalletHold{SiteID: siteID, UserID: userID, TokenID: tokenID}, debit, debit > 0)
		if errors.Is(err, ErrSubsiteTokenQuota) {
			result.pending = true
		} else if err != nil {
			return result, err
		} else {
			result.tokenKey = key
		}
	}
	if !result.pending && delta != 0 && sub.LastResetTime == record.CycleStartedAt {
		newUsed := max(0, sub.AmountUsed+delta)
		result.applied = newUsed - sub.AmountUsed
		if err := tx.Model(&sub).Update("amount_used", newUsed).Error; err != nil {
			return result, err
		}
	}
	if result.pending {
		status = "settlement_pending"
	} else if record.TrackUsage {
		if err := recordSubsiteUsageTx(tx, userID, record.UsageChannelID, int(result.charged)); err != nil {
			return result, err
		}
	}
	return result, tx.Model(&record).Updates(map[string]any{
		"status": status, "final_quota": actual, "settlement_token_id": tokenID,
		"track_usage": record.TrackUsage, "usage_channel_id": record.UsageChannelID,
	}).Error
}

type SubsiteSubscriptionSettlement struct {
	ID                 int    `json:"id"`
	RequestID          string `json:"request_id"`
	UserID             int    `json:"user_id"`
	UserSubscriptionID int    `json:"user_subscription_id"`
	PreConsumed        int64  `json:"pre_consumed"`
	FinalQuota         int64  `json:"final_quota"`
	CycleStartedAt     int64  `json:"cycle_started_at"`
	UpdatedAt          int64  `json:"updated_at"`
}

type SubsiteSubscriptionSettlementResolution struct {
	ID            int    `json:"id" gorm:"primaryKey;autoIncrement:false"`
	SiteID        int    `json:"site_id" gorm:"not null;index"`
	RequestID     string `json:"request_id" gorm:"size:64;not null;uniqueIndex"`
	UserID        int    `json:"user_id" gorm:"not null;default:0"`
	Action        string `json:"action" gorm:"size:16;not null"`
	Evidence      string `json:"evidence" gorm:"size:100;not null"`
	ActorID       int    `json:"actor_id" gorm:"not null"`
	DeficitQuota  int64  `json:"deficit_quota" gorm:"type:bigint;not null"`
	ExpectedQuota int64  `json:"expected_quota" gorm:"type:bigint;not null;default:0"`
	ActualQuota   int64  `json:"actual_quota" gorm:"type:bigint;not null;default:0"`
	CreatedAt     int64  `json:"created_at"`
}

func SubsitePendingSubscriptionSettlements(tx *gorm.DB, siteID int) *gorm.DB {
	subscriptions := tx.Model(&UserSubscription{}).Select("id").Where("site_id = ?", siteID)
	return tx.Model(&SubscriptionPreConsumeRecord{}).Where("user_subscription_id IN (?) AND status = ?", subscriptions, "settlement_pending")
}

func ResolveSubsiteSubscriptionSettlement(ctx context.Context, siteID, actorID, recordID int, action, evidence string) error {
	if siteID <= 0 || actorID <= 0 || recordID <= 0 || action != "retry" && action != "waive" || !validSubsiteFinancialReference(evidence) {
		return ErrSubsiteInvalidFinance
	}
	var tokenKey string
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var previous SubsiteSubscriptionSettlementResolution
		if result := tx.Where("id = ? AND site_id = ?", recordID, siteID).Find(&previous); result.Error != nil {
			return result.Error
		} else if result.RowsAffected > 0 {
			if previous.Action == action && previous.Evidence == evidence {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		var record SubscriptionPreConsumeRecord
		if err := lockForUpdate(SubsitePendingSubscriptionSettlements(tx, siteID)).Where("id = ?", recordID).Take(&record).Error; err != nil {
			return err
		}
		delta := record.FinalQuota - record.PreConsumed
		if record.PreConsumed < 0 || record.FinalQuota > common.MaxQuota || delta <= 0 || delta > common.MaxQuota {
			return ErrSubsiteFinanceConflict
		}
		charged := record.PreConsumed
		if action == "retry" {
			settlement, err := settleSubsiteSubscriptionPreConsumeTx(tx, record.RequestId, record.UserSubscriptionId,
				siteID, record.UserId, record.SettlementTokenID, record.FinalQuota, false, nil)
			if err != nil {
				return err
			}
			if settlement.pending {
				return ErrSubsiteFinanceConflict
			}
			tokenKey = settlement.tokenKey
			charged = settlement.charged
		} else if record.TrackUsage {
			if err := recordSubsiteUsageTx(tx, record.UserId, record.UsageChannelID, int(record.PreConsumed)); err != nil {
				return err
			}
		}
		resolution := SubsiteSubscriptionSettlementResolution{
			ID: record.Id, SiteID: siteID, RequestID: record.RequestId, UserID: record.UserId, Action: action,
			Evidence: evidence, ActorID: actorID, DeficitQuota: delta, ExpectedQuota: record.FinalQuota, ActualQuota: charged,
		}
		if err := tx.Create(&resolution).Error; err != nil {
			return err
		}
		// 已豁免的单按原最终用量幂等返回，保留实际豁免额和外部凭据。
		if err := tx.Model(&record).Update("status", "settled").Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "subscription_settlement_" + action, SubjectID: recordID}).Error
	})
	if err == nil {
		syncSubsiteTokenQuota(tokenKey)
	}
	return err
}

// CloseSubsiteSubscriptionSalesTx 保留已付款订单，并把关站时尚未到期的权益转交平台售后核实。
func CloseSubsiteSubscriptionSalesTx(tx *gorm.DB, siteID int) error {
	owned := tx.Model(&UserSubscription{}).Select("id").Where("site_id = ? AND end_time > ?", siteID, common.GetTimestamp())
	return tx.Model(&SubscriptionOrder{}).
		Where("site_id = ? AND status = ? AND COALESCE(closure_refund, '') = '' AND subscription_id IN (?)", siteID, common.TopUpStatusSuccess, owned).
		Update("closure_refund", "review").Error
}

func StartSubsiteSubscriptionRefund(ctx context.Context, siteID, orderID, actorID int, paidMinor int64, version int) error {
	if siteID <= 0 || orderID <= 0 || actorID <= 0 || paidMinor <= 0 || version < 0 || version >= common.MaxQuota {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("status").First(&site, siteID).Error; err != nil {
			return err
		}
		if site.Status != SubsiteClosed {
			return ErrSubsiteFinanceConflict
		}
		var order SubscriptionOrder
		if err := lockForUpdate(tx).Where("site_id = ? AND status = ?", siteID, common.TopUpStatusSuccess).First(&order, orderID).Error; err != nil {
			return err
		}
		if order.ClosureRefundVersion != version || order.ClosureRefund != "review" || paidMinor > order.PaidMinor {
			return ErrSubsiteFinanceConflict
		}
		if order.SubscriptionID > 0 {
			var unsettled int64
			if err := tx.Model(&SubscriptionPreConsumeRecord{}).Where("user_subscription_id = ? AND status IN ?",
				order.SubscriptionID, []string{"consumed", "settlement_pending"}).Count(&unsettled).Error; err != nil {
				return err
			}
			if unsettled > 0 {
				return ErrSubsiteFinanceConflict
			}
		}
		if err := tx.Model(&order).Updates(map[string]any{"closure_refund": "processing", "closure_refund_minor": paidMinor}).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, SubjectID: orderID, Action: "subscription_refund_start"}).Error
	})
}

func ConfirmSubsiteSubscriptionRefund(ctx context.Context, siteID, orderID, actorID int, paidMinor int64, version int, evidence string) error {
	evidence = strings.TrimSpace(evidence)
	if siteID <= 0 || orderID <= 0 || actorID <= 0 || !validSubsiteFinancialReference(evidence) || paidMinor <= 0 || version < 0 {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order SubscriptionOrder
		if err := lockForUpdate(tx).Where("site_id = ? AND status = ?", siteID, common.TopUpStatusSuccess).First(&order, orderID).Error; err != nil {
			return err
		}
		if order.ClosureRefundVersion != version {
			return ErrSubsiteFinanceConflict
		}
		if order.ClosureRefund == "refunded" {
			var previous SubsiteSubscriptionRefund
			if err := tx.First(&previous, "order_id = ?", orderID).Error; err != nil {
				return err
			}
			if previous.PaidMinor != paidMinor || previous.Evidence != evidence {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if order.ClosureRefund != "processing" || paidMinor != order.ClosureRefundMinor {
			return ErrSubsiteFinanceConflict
		}
		refund := SubsiteSubscriptionRefund{OrderID: orderID, SiteID: siteID, Gateway: order.Gateway,
			Merchant: order.EpayMerchantID, Evidence: evidence, PaidMinor: paidMinor, ActorID: actorID}
		if err := tx.Create(&refund).Error; err != nil {
			return err
		}
		if order.SubscriptionID > 0 {
			if err := tx.Model(&UserSubscription{}).Where("id = ? AND site_id = ? AND user_id = ?", order.SubscriptionID, siteID, order.UserId).
				Update("status", "cancelled").Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&order).Update("closure_refund", "refunded").Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, SubjectID: orderID, Action: "subscription_refund"}).Error
	})
}

// FailSubsiteSubscriptionRefund 在支付方确认未出款后，将这次退款退回复核。
func FailSubsiteSubscriptionRefund(ctx context.Context, siteID, orderID, actorID, version int, evidence string) error {
	evidence = strings.TrimSpace(evidence)
	if siteID <= 0 || orderID <= 0 || actorID <= 0 || version < 0 || version >= common.MaxQuota-1 || !validSubsiteFinancialReference(evidence) {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order SubscriptionOrder
		if err := lockForUpdate(tx).Where("site_id = ? AND status = ?", siteID, common.TopUpStatusSuccess).First(&order, orderID).Error; err != nil {
			return err
		}
		if order.ClosureRefund == "review" && order.ClosureRefundVersion == version+1 && order.ClosureRefundFailureEvidence == evidence {
			return nil
		}
		if order.ClosureRefund != "processing" || order.ClosureRefundVersion != version {
			return ErrSubsiteFinanceConflict
		}
		var previousEvidence []string
		if err := tx.Model(&SubsiteAudit{}).Where("site_id = ? AND subject_id = ? AND action = ? AND payment_evidence = ?",
			siteID, orderID, "subscription_refund_failed", evidence).Pluck("payment_evidence", &previousEvidence).Error; err != nil {
			return err
		}
		if slices.Contains(previousEvidence, evidence) {
			return ErrSubsiteFinanceConflict
		}
		if err := tx.Model(&order).Updates(map[string]any{
			"closure_refund": "review", "closure_refund_minor": 0, "closure_refund_version": version + 1,
			"closure_refund_failure_evidence": evidence,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, SubjectID: orderID, Action: "subscription_refund_failed", PaymentEvidence: evidence}).Error
	})
}
