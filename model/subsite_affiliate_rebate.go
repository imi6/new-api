package model

import (
	"errors"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const subsiteReferralReward = "consume_rebate"

// SubsiteInvitationRebate 将营销预算、受益人及原消费的已付分配关联到同一账项。
type SubsiteInvitationRebate struct {
	HoldID         int64  `json:"hold_id" gorm:"primaryKey;autoIncrement:false"`
	SiteID         int    `json:"site_id" gorm:"not null;index"`
	InviteeID      int    `json:"invitee_id" gorm:"not null"`
	InviterID      int    `json:"inviter_id" gorm:"not null;index"`
	ProposedQuota  int    `json:"proposed_quota" gorm:"type:bigint;not null"`
	DailyLimit     int    `json:"-" gorm:"type:bigint;not null"`
	TotalLimit     int    `json:"-" gorm:"type:bigint;not null"`
	BusinessDate   string `json:"business_date" gorm:"size:10;not null"`
	GrantQuota     int    `json:"grant_quota" gorm:"type:bigint;not null"`
	GrantUnits     int64  `json:"grant_units" gorm:"type:bigint;not null"`
	ReversedQuota  int    `json:"reversed_quota" gorm:"type:bigint;not null;default:0"`
	RecoveredQuota int    `json:"recovered_quota" gorm:"type:bigint;not null;default:0"`
	FinishedAt     int64  `json:"finished_at" gorm:"type:bigint;not null"`
}

// reverseSubsiteRebateTx 只收回原奖励批次中尚可用的余额，已占用或已花掉的部分单独记损失。
func reverseSubsiteRebateTx(tx *gorm.DB, rebate *SubsiteInvitationRebate, capUnits int64, quotaCap int) (int64, int64, error) {
	if rebate.GrantQuota == 0 || rebate.GrantUnits == 0 {
		return 0, 0, nil
	}
	if rebate.ReversedQuota < 0 || rebate.ReversedQuota > rebate.GrantQuota || rebate.RecoveredQuota > rebate.ReversedQuota || rebate.RecoveredQuota < 0 {
		return 0, 0, ErrSubsiteFinanceConflict
	}
	allowed := int(subsiteProportion(int64(rebate.GrantQuota), min(capUnits, rebate.GrantUnits), rebate.GrantUnits))
	remaining := max(0, rebate.GrantQuota-min(quotaCap, allowed)-rebate.ReversedQuota)
	if remaining == 0 {
		return 0, 0, nil
	}
	var origin SubsiteRechargeBatch
	if err := tx.Where("site_id = ? AND user_id = ? AND source = ? AND order_no = ?", rebate.SiteID, rebate.InviterID, subsiteReferralReward,
		"subsite-referral:"+strconv.FormatInt(rebate.HoldID, 10)).Take(&origin).Error; err != nil {
		return 0, 0, err
	}
	var available []SubsiteRechargeBatch
	if err := tx.Where("site_id = ? AND (id = ? OR origin_batch_id = ? OR correction_batch_id = ?) AND available > 0 AND disputed_at = 0",
		rebate.SiteID, origin.ID, origin.ID, origin.ID).Order("id ASC").Find(&available).Error; err != nil {
		return 0, 0, err
	}
	recovered := 0
	for _, batch := range available {
		wallet, err := lockSubsiteWallet(tx, rebate.SiteID, batch.UserID, false)
		if err != nil {
			return 0, 0, err
		}
		part := min(batch.Available, remaining-recovered)
		update := tx.Model(&batch).Where("available >= ? AND disputed_at = 0", part).
			Updates(map[string]any{"available": gorm.Expr("available - ?", part), "refunded": gorm.Expr("refunded + ?", part)})
		if update.Error != nil {
			return 0, 0, update.Error
		}
		if update.RowsAffected != 1 || part > wallet.Available {
			return 0, 0, ErrSubsiteFinanceConflict
		}
		if err := tx.Model(wallet).Update("available", wallet.Available-part).Error; err != nil {
			return 0, 0, err
		}
		recovered += part
		if recovered == remaining {
			break
		}
	}
	before := subsiteProportion(rebate.GrantUnits, int64(rebate.ReversedQuota), int64(rebate.GrantQuota))
	recoveredThrough := subsiteProportion(rebate.GrantUnits, int64(rebate.ReversedQuota+recovered), int64(rebate.GrantQuota))
	reversedThrough := subsiteProportion(rebate.GrantUnits, int64(rebate.ReversedQuota+remaining), int64(rebate.GrantQuota))
	err := tx.Model(rebate).Updates(map[string]any{"reversed_quota": rebate.ReversedQuota + remaining, "recovered_quota": rebate.RecoveredQuota + recovered}).Error
	return recoveredThrough - before, reversedThrough - recoveredThrough, err
}

func snapshotSubsiteRebateTx(tx *gorm.DB, hold *SubsiteWalletHold) error {
	policy, err := readSubsiteRewardPolicy(tx, hold.SiteID)
	if err != nil || !policy.referralsEnabled() {
		return err
	}
	var user User
	if err := tx.Select("id", "inviter_id").First(&user, hold.UserID).Error; err != nil {
		return err
	}
	if user.InviterId <= 0 || user.InviterId == hold.UserID || user.InviterId == hold.OwnerID {
		return nil
	}
	var inviter User
	err = tx.Select("id").Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", user.InviterId, hold.SiteID, common.UserStatusEnabled, common.RoleCommonUser).Take(&inviter).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	rate, err := effectiveSubsiteReferralRate(tx, policy, inviter.Id)
	if err != nil || rate == 0 {
		return err
	}
	hold.RebateInviterID = inviter.Id
	hold.RebateBPS = rate
	hold.RebateDailyLimit = policy.ConsumeRebateDailyLimit
	hold.RebateTotalLimit = policy.ConsumeRebateTotalLimit
	return nil
}

func recordSubsiteRebateTx(tx *gorm.DB, hold *SubsiteWalletHold, entry *SubsiteCommissionEntry, paidQuota int, group string) error {
	if hold.RebateInviterID <= 0 || hold.RebateBPS <= 0 || paidQuota <= 0 || !IsGroupRebateEligible(group) {
		return nil
	}
	quota := int(subsiteProportion(int64(paidQuota), int64(hold.RebateBPS), 10000))
	if quota == 0 {
		return nil
	}
	now := time.Unix(entry.AvailableAt-int64(hold.SettlementDays)*86400, 0)
	record := SubsiteInvitationRebate{HoldID: hold.ID, SiteID: hold.SiteID, InviteeID: hold.UserID, InviterID: hold.RebateInviterID,
		ProposedQuota: quota, DailyLimit: hold.RebateDailyLimit, TotalLimit: hold.RebateTotalLimit, BusinessDate: CheckinBusinessDate(now)}
	return tx.Create(&record).Error
}

// grantSubsiteRebateTx 在站点锁、清算与账期校验下发放营销额度，和佣金共用可分配差价。
func grantSubsiteRebateTx(tx *gorm.DB, entry *SubsiteCommissionEntry, availableUnits int64) (int64, error) {
	var row SubsiteInvitationRebate
	result := tx.Where("hold_id = ? AND site_id = ?", entry.HoldID, entry.SiteID).Find(&row)
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected == 0 {
		return 0, nil
	}
	if row.FinishedAt > 0 {
		return row.GrantUnits, nil
	}
	var count int64
	if err := tx.Model(&User{}).Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", row.InviterID, row.SiteID, common.UserStatusEnabled, common.RoleCommonUser).Count(&count).Error; err != nil {
		return 0, err
	}
	quota := 0
	var units int64
	if availableUnits > 0 && count == 1 {
		budget, err := common.WalletQuotaFromDecimalStrict(decimal.NewFromInt(availableUnits).Mul(decimal.NewFromFloat(common.QuotaPerUnit)).Shift(-6))
		if err != nil {
			return 0, err
		}
		daily, total, err := subsiteRewardUsage(tx, row.SiteID, subsiteReferralReward, row.BusinessDate)
		if err != nil {
			return 0, err
		}
		quota = int(max(0, min(int64(row.ProposedQuota), int64(budget), int64(row.DailyLimit)-daily, int64(row.TotalLimit)-total)))
		if quota > 0 {
			wallet, err := lockSubsiteWallet(tx, row.SiteID, row.InviterID, true)
			if err != nil {
				return 0, err
			}
			quota = max(0, min(quota, common.MaxWalletQuota-wallet.Available-wallet.Held))
		}
		if quota > 0 {
			units, err = SubsiteQuotaToMoneyUnits(quota)
			if err != nil || units > availableUnits {
				return 0, errors.Join(err, ErrSubsiteInvalidFinance)
			}
			reference := "subsite-referral:" + strconv.FormatInt(row.HoldID, 10)
			grant := SubsiteRewardGrant{SiteID: row.SiteID, UserID: row.InviterID, Kind: subsiteReferralReward,
				Reference: reference, Quota: quota, BusinessDate: row.BusinessDate}
			if err := tx.Create(&grant).Error; err != nil {
				return 0, err
			}
			if err := creditSubsiteNonPaymentWalletTx(tx, row.SiteID, row.InviterID, quota, subsiteReferralReward, reference); err != nil {
				return 0, err
			}
		}
	}
	err := tx.Model(&row).Updates(map[string]any{"grant_quota": quota, "grant_units": units, "finished_at": common.GetTimestamp()}).Error
	return units, err
}
