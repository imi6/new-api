package model

import (
	"context"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"
)

var (
	ErrSubsiteOpeningNotFound    = errors.New("subsite has no approved opening application")
	ErrSubsiteRemovalMembers     = errors.New("subsite still has registered users")
	ErrSubsiteRemovalObligations = errors.New("subsite has outstanding balances or pending business")
)

// RemoveSubsite 将撤销申请、按实扣退款、解除站点绑定与操作记录一并提交。
func RemoveSubsite(ctx context.Context, siteID, actorID int, revokeOpening bool) (int, error) {
	if siteID <= 0 || actorID <= 0 {
		return 0, ErrSubsiteInvalid
	}
	var applicantID, refunded int
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		site, err := LockSubsite(tx, siteID)
		if err != nil {
			return err
		}
		if err := prepareSubsiteRemovalTx(tx, site); err != nil {
			return err
		}
		applicantID, refunded, err = revokeSubsiteOpeningTx(tx, site)
		if err != nil {
			return err
		}
		action := "site_delete"
		if revokeOpening {
			if applicantID == 0 {
				return ErrSubsiteOpeningNotFound
			}
			action = "opening_revoke"
		}
		// 转让过的站点需分别通知现任站长与原申请人，收件人参与通知去重。
		if err := RecordSubsiteNoticeTx(tx, siteID, site.OwnerID, siteID, action, int64(site.OwnerID)); err != nil {
			return err
		}
		if applicantID > 0 && applicantID != site.OwnerID {
			if err := RecordSubsiteNoticeTx(tx, siteID, applicantID, siteID, action, int64(applicantID)); err != nil {
				return err
			}
		}
		if err := tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: action, SubjectID: siteID}).Error; err != nil {
			return err
		}
		// 保留编号以免新站继承旧站流水。清空凭据与配置，并释放站长及站点标识的唯一索引。
		removed := Subsite{OwnerID: -siteID, Slug: "#" + strconv.Itoa(siteID), Status: SubsiteClosed}
		if err := tx.Model(site).Select("*").Omit("id", "created_at", "deleted_at").Updates(&removed).Error; err != nil {
			return err
		}
		result := tx.Delete(site)
		if result.Error == nil && result.RowsAffected != 1 {
			return ErrSubsiteConflict
		}
		return result.Error
	})
	if err != nil {
		return 0, err
	}
	if refunded > 0 {
		syncCreditUserQuotaCache(applicantID, refunded, "subsite opening fee refund")
	}
	InvalidateSubsiteAnnouncementCache()
	return refunded, nil
}

// 调用方需先锁定站点，并在同一事务内移除站点。历史资金流水继续保留原站点 ID。
func prepareSubsiteRemovalTx(tx *gorm.DB, site *Subsite) error {
	var members int64
	if err := tx.Model(&User{}).Where("home_site_id = ?", site.ID).Count(&members).Error; err != nil {
		return err
	}
	if members != 0 {
		return ErrSubsiteRemovalMembers
	}

	status, err := readSubsiteOwnerTransferStatus(tx, site)
	if err != nil {
		return err
	}
	if status.hasOutstandingBusiness() {
		return ErrSubsiteRemovalObligations
	}
	now := time.Now()
	subscriptions := tx.Model(&UserSubscription{}).Select("id").Where("site_id = ?", site.ID)
	var pendingUsage int64
	if err := tx.Model(&SubscriptionPreConsumeRecord{}).Where("user_subscription_id IN (?) AND status = ?", subscriptions, "consumed").Count(&pendingUsage).Error; err != nil {
		return err
	}
	if pendingUsage != 0 {
		return ErrSubsiteRemovalObligations
	}
	for _, query := range []*gorm.DB{
		tx.Model(&SubsiteWallet{}).Where("(available <> 0 OR held <> 0 OR bonus_held <> 0)"),
		tx.Model(&SubsiteRechargeBatch{}).Where("(available <> 0 OR held <> 0 OR (source = ? AND origin_batch_id = 0 AND cleared_at = 0))", "payment"),
		tx.Model(&UserSubscription{}).Where("status = ? AND end_time > ?", "active", now.Unix()),
		tx.Model(&SubsiteCommissionEntry{}).Where("(confirmed_at = 0 OR (frozen_at <> 0 AND confirmed_units - reversed_units > spent_units))"),
		// 按受益人分别核对，避免曾转让的站点用前任的应得佣金抵消另一人的欠款。
		tx.Model(&SubsiteCommissionEntry{}).Where("confirmed_at > 0").Group("owner_id").
			Having("SUM(confirmed_units - reversed_units - spent_units) <> 0"),
	} {
		var found int
		if err := query.Where("site_id = ?", site.ID).Select("1").Limit(1).Scan(&found).Error; err != nil {
			return err
		}
		if found != 0 {
			return ErrSubsiteRemovalObligations
		}
	}

	// 已无注册用户且没有冻结金额时，解绑站点并注销仅限本站消费的赠金。
	if err := tx.Model(&SubsiteWallet{}).Where("site_id = ? AND bonus_available > 0", site.ID).Update("bonus_available", 0).Error; err != nil {
		return err
	}

	var domains []SubsiteDomain
	if err := lockForUpdate(tx).Where("site_id = ?", site.ID).Order("id").Find(&domains).Error; err != nil {
		return err
	}
	for _, domain := range domains {
		if domain.Status == SubsiteDomainRetired {
			if err := reserveLegacyRetiredSubsiteHost(tx, &domain, now.Unix()); err != nil {
				return err
			}
			continue
		}
		// 平台初始待确认地址尚未提供访问，可以随相同站点标识立即重新申请。
		if domain.Platform && domain.Status == SubsitePending && domain.AuthRevision == SubsiteDomainInitialAuthRevision {
			continue
		}
		if err := reserveDeletedSubsiteHost(tx, domain.Host, now.Add(subsiteDomainReuseDelay).Unix()); err != nil {
			return err
		}
	}
	announcements := tx.Model(&Announcement{}).Select("id").Where("site_id = ?", site.ID)
	if err := tx.Where("announcement_id IN (?)", announcements).Delete(&AnnouncementRead{}).Error; err != nil {
		return err
	}
	for _, record := range []any{
		&SubsiteDomain{}, &SubsiteSupplyMembership{}, &SubsiteSupplyAccount{}, &SubsiteSupplyGroup{},
		&SubsiteUserGroup{}, &SubsiteGroup{}, &SubsiteSubscriptionOffer{}, &SubsiteReferralUserRate{}, &SubsiteRewardPolicy{},
		&SubsiteOAuthIdentity{}, &GroupWatch{}, &Announcement{}, &Token{},
	} {
		if err := tx.Unscoped().Where("site_id = ?", site.ID).Delete(record).Error; err != nil {
			return err
		}
	}
	return nil
}
