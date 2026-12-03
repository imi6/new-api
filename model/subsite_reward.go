package model

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SubsiteRewardCheckin       = "checkin"
	SubsiteRewardTelegramTrial = "telegram_trial"
)

type SubsiteRewardRule struct {
	Enabled    bool `json:"enabled"`
	Quota      int  `json:"quota" gorm:"type:bigint;not null"`
	DailyLimit int  `json:"daily_limit" gorm:"type:bigint;not null"`
	TotalLimit int  `json:"total_limit" gorm:"type:bigint;not null"`
}

type SubsiteRewardPolicy struct {
	SiteID                  int               `json:"site_id" gorm:"primaryKey;autoIncrement:false"`
	TelegramNotifications   bool              `json:"telegram_notifications"`
	Checkin                 SubsiteRewardRule `json:"checkin" gorm:"embedded;embeddedPrefix:checkin_"`
	TelegramTrial           SubsiteRewardRule `json:"telegram_trial" gorm:"embedded;embeddedPrefix:telegram_trial_"`
	ConsumeRebateBPS        int               `json:"consume_rebate_bps" gorm:"not null;default:0"`
	BaseRateBPS             int               `json:"base_rate_bps" gorm:"-"`
	ConsumeRebateDailyLimit int               `json:"consume_rebate_daily_limit" gorm:"type:bigint;not null;default:0"`
	ConsumeRebateTotalLimit int               `json:"consume_rebate_total_limit" gorm:"type:bigint;not null;default:0"`
	ReferralPaused          *bool             `json:"-"`
	ReferralRateBPS         *int              `json:"-"`
	Version                 int64             `json:"version" gorm:"type:bigint;not null"`
}

type SubsiteRewardGrant struct {
	ID           int64  `json:"id" gorm:"primaryKey"`
	SiteID       int    `json:"site_id" gorm:"not null;index:idx_subsite_reward_budget,priority:1"`
	UserID       int    `json:"user_id" gorm:"not null"`
	Kind         string `json:"kind" gorm:"size:20;not null;index:idx_subsite_reward_budget,priority:2"`
	Reference    string `json:"reference" gorm:"size:100;not null;uniqueIndex"`
	Quota        int    `json:"quota" gorm:"type:bigint;not null"`
	BusinessDate string `json:"business_date" gorm:"size:10;not null;index:idx_subsite_reward_budget,priority:3"`
	CreatedAt    int64  `json:"created_at"`
}

func GetSubsiteRewardPolicy(siteID int) (*SubsiteRewardPolicy, error) {
	policy, err := readSubsiteRewardPolicy(DB, siteID)
	if err != nil {
		return nil, err
	}
	policy.BaseRateBPS = SubsitePlatformRebateBPS()
	return policy, nil
}

func readSubsiteRewardPolicy(tx *gorm.DB, siteID int) (*SubsiteRewardPolicy, error) {
	policy := SubsiteRewardPolicy{SiteID: siteID}
	err := tx.Where("site_id = ?", siteID).First(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return &policy, err
}

func subsiteTelegramNotificationsEnabled(tx *gorm.DB, siteID int) (bool, error) {
	if siteID == 0 {
		return true, nil
	}
	policy, err := activeSubsiteTelegramPolicy(tx, siteID)
	return policy.TelegramNotifications, err
}

func SubsiteTelegramBotAvailable(tx *gorm.DB, siteID int) (bool, error) {
	if siteID == 0 {
		return true, nil
	}
	policy, err := activeSubsiteTelegramPolicy(tx, siteID)
	return policy.TelegramNotifications || policy.TelegramTrial.Enabled, err
}

func activeSubsiteTelegramPolicy(tx *gorm.DB, siteID int) (*SubsiteRewardPolicy, error) {
	policy := &SubsiteRewardPolicy{SiteID: siteID}
	if !common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false) {
		return policy, nil
	}
	var site Subsite
	if err := tx.Select("id", "status").First(&site, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return policy, nil
		}
		return policy, err
	}
	if site.Status != SubsiteActive {
		return policy, nil
	}
	return readSubsiteRewardPolicy(tx, siteID)
}

func SaveSubsiteRewardPolicy(siteID, actor int, policy SubsiteRewardPolicy) error {
	if siteID <= 0 || actor <= 0 || policy.Version < 0 || policy.Version >= common.MaxWalletQuota {
		return ErrSubsiteInvalidFinance
	}
	if policy.ConsumeRebateBPS < 0 || policy.ConsumeRebateBPS > maxSubsiteReferralRateBPS || policy.ConsumeRebateDailyLimit < 0 ||
		policy.ConsumeRebateTotalLimit < policy.ConsumeRebateDailyLimit || policy.ConsumeRebateTotalLimit > common.MaxWalletQuota {
		return ErrSubsiteInvalidFinance
	}
	for _, rule := range []SubsiteRewardRule{policy.Checkin, policy.TelegramTrial} {
		if rule.Quota < 0 || rule.DailyLimit < 0 || rule.TotalLimit < 0 || rule.Quota > common.MaxWalletQuota ||
			rule.DailyLimit > common.MaxWalletQuota || rule.TotalLimit > common.MaxWalletQuota ||
			rule.Enabled && (rule.Quota == 0 || rule.DailyLimit < rule.Quota || rule.TotalLimit < rule.Quota) {
			return ErrSubsiteInvalidFinance
		}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		if site.Status == SubsiteClosed {
			return ErrSubsiteConflict
		}
		current, err := readSubsiteRewardPolicy(tx, siteID)
		if err != nil {
			return err
		}
		if current.Version != policy.Version {
			return ErrSubsiteConflict
		}
		policy.SiteID, policy.Version = siteID, current.Version+1
		policy.ConsumeRebateBPS = current.ConsumeRebateBPS
		policy.ReferralPaused, policy.ReferralRateBPS = current.ReferralPaused, current.ReferralRateBPS
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&policy).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actor, SubjectID: siteID, Action: "reward_policy"}).Error
	})
}

func subsiteRewardUsage(tx *gorm.DB, siteID int, kind, date string) (daily, total int64, err error) {
	var usage struct{ Daily, Total int64 }
	err = tx.Model(&SubsiteRewardGrant{}).Where("site_id = ? AND kind = ?", siteID, kind).
		Select("COALESCE(SUM(CASE WHEN business_date = ? THEN quota ELSE 0 END), 0) AS daily, COALESCE(SUM(quota), 0) AS total", date).Scan(&usage).Error
	return usage.Daily, usage.Total, err
}

// 调用方先锁站点并验证当前启用的策略。所有额度只记入本站钱包。
func grantSubsiteRewardTx(tx *gorm.DB, siteID, userID int, kind, reference string, rule SubsiteRewardRule) error {
	if !rule.Enabled || rule.Quota <= 0 || rule.DailyLimit < rule.Quota || rule.TotalLimit < rule.Quota || !validSubsiteFinancialReference(reference) {
		return ErrTelegramTrialUnavailable
	}
	now := time.Now()
	grant := SubsiteRewardGrant{SiteID: siteID, UserID: userID, Kind: kind, Reference: reference,
		Quota: rule.Quota, BusinessDate: CheckinBusinessDate(now), CreatedAt: now.Unix()}
	daily, total, err := subsiteRewardUsage(tx, siteID, kind, grant.BusinessDate)
	if err != nil {
		return err
	}
	if daily > int64(rule.DailyLimit-rule.Quota) || total > int64(rule.TotalLimit-rule.Quota) {
		return ErrTelegramTrialBudgetExceeded
	}
	if err := tx.Create(&grant).Error; err != nil {
		return err
	}
	return creditSubsiteNonPaymentWalletTx(tx, siteID, userID, grant.Quota, kind, reference)
}
