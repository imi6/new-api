package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SystemTaskTypeSubsiteDomainRecheck = "subsite_domain_recheck"
	SubsiteDomainDisabled              = "disabled"
	SubsiteDomainRetired               = "retired"
	SubsiteDomainInitialAuthRevision   = 1
	SubsiteDomainRecheckInterval       = 5 * time.Minute
	SubsiteDomainActivationWindow      = 30 * time.Minute
	subsiteDomainFailureGrace          = 30 * time.Minute
	subsiteDomainReuseDelay            = 30 * 24 * time.Hour
)

type SubsiteDomainCooldown struct {
	HostHash   string `gorm:"size:64;primaryKey"`
	ReuseAfter int64  `gorm:"not null;index"`
}

var ErrSubsiteAddressReserved = errors.New("subsite address is temporarily reserved")

func subsiteDomainHostHash(host string) string {
	digest := sha256.Sum256([]byte(host))
	return hex.EncodeToString(digest[:])
}

func (domain SubsiteDomain) authScope() string {
	digest := sha256.Sum256([]byte(domain.Host + "\x00" + strconv.Itoa(domain.ID) + "/" + strconv.FormatInt(domain.AuthRevision, 10)))
	return "subsite-domain:" + hex.EncodeToString(digest[:])
}

// FindSubsiteTLSDomain 返回可以申请或续签证书的自定义域名。
func FindSubsiteTLSDomain(ctx context.Context, host string) (SubsiteDomain, error) {
	db := DB.WithContext(ctx)
	newSites := db.Model(&Subsite{}).Select("id").Where("status IN ?", []string{SubsitePending, SubsiteActive})
	servingSites := db.Model(&Subsite{}).Select("id").Where("status IN ?", []string{SubsitePending, SubsiteActive, SubsiteSuspended, SubsiteClosed})
	var domain SubsiteDomain
	err := db.Where("host = ? AND platform = ? AND txt_name <> '' AND txt_value <> ''", host, false).
		Where("((status = ? AND site_id IN (?)) OR (status = ? AND site_id IN (?)))", SubsitePending, newSites, SubsiteActive, servingSites).
		Take(&domain).Error
	return domain, err
}

func ListDueSubsiteDomains(ctx context.Context, now int64) ([]SubsiteDomain, error) {
	var domains []SubsiteDomain
	err := DB.WithContext(ctx).Where("status = ? AND platform = ? AND recheck_at <= ?", SubsiteActive, false, now).
		Order("recheck_at, id").Limit(8).Find(&domains).Error
	return domains, err
}

// NextSubsiteDomainActivationRetry 独立于在用域名的复查配额，每轮至多处理一个首次登记的域名。
func NextSubsiteDomainActivationRetry(ctx context.Context, now time.Time) (*SubsiteDomain, error) {
	db := DB.WithContext(ctx)
	eligibleSites := db.Model(&Subsite{}).Select("id").Where("status IN ?", []string{SubsitePending, SubsiteActive})
	var domain SubsiteDomain
	// 首次绑定从登记即开始复查，沿用旧记录的到期时间，也能接手从未排期的域名。
	result := db.Where("status = ? AND platform = ? AND auth_revision = ? AND recheck_at <= ?", SubsitePending, false, SubsiteDomainInitialAuthRevision, now.Unix()).
		Where("txt_name <> '' AND txt_value <> '' AND site_id IN (?)", eligibleSites).
		Order("recheck_at, id").Limit(1).Find(&domain)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &domain, nil
}

func LockSubsiteDomain(tx *gorm.DB, siteID, domainID int) (*SubsiteDomain, error) {
	var domain SubsiteDomain
	err := lockForUpdate(tx).Where("id = ? AND site_id = ?", domainID, siteID).Take(&domain).Error
	return &domain, err
}

// ActivateSubsiteForVerifiedDomainTx 仅用于已完整验证自定义域名的事务，调用方持有分站锁。
func ActivateSubsiteForVerifiedDomainTx(tx *gorm.DB, site *Subsite, domainID, actor int) error {
	if site.Status == SubsiteActive {
		return EnsureSubsitePlatformGroupsTx(tx, site)
	}
	if site.Status != SubsitePending {
		return nil
	}
	if err := EnsureSubsitePlatformGroupsTx(tx, site); err != nil {
		return err
	}
	result := tx.Model(site).Where("status = ?", SubsitePending).Update("status", SubsiteActive)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	return tx.Create(&SubsiteAudit{SiteID: site.ID, ActorID: actor, Action: "site_auto_active", SubjectID: domainID}).Error
}

// PreferredSubsiteDomain 返回已启用的主域，失效时优先回退到平台子域。
func PreferredSubsiteDomain(tx *gorm.DB, site *Subsite) (*SubsiteDomain, error) {
	var domain SubsiteDomain
	query := tx.Where("site_id = ? AND status = ?", site.ID, SubsiteActive)
	err := query.Session(&gorm.Session{}).Where("id = ?", site.PrimaryDomainID).Take(&domain).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = query.Order("platform DESC, id ASC").Take(&domain).Error
	}
	return &domain, err
}

// 申请可能先扣费再人工审批，已删除域名的冷却期应在首次扣费前检查。
func checkSubsiteApplicationAddress(tx *gorm.DB, slug, platformHost string) error {
	if platformHost == "" {
		return nil
	}
	host, ok := NormalizeSubsiteHost(slug + "." + platformHost)
	if !ok {
		return ErrSubsiteInvalid
	}
	var domain SubsiteDomain
	if err := lockForUpdate(tx).Select("status", "retired_at").Where("host = ?", host).Limit(1).Find(&domain).Error; err != nil {
		return err
	}
	now := time.Now().Unix()
	if domain.Status == SubsiteDomainRetired && now < legacySubsiteDomainReuseAfter(domain.RetiredAt) {
		return ErrSubsiteAddressReserved
	}
	var cooldown SubsiteDomainCooldown
	if err := lockForUpdate(tx).Select("reuse_after").Where("host_hash = ?", subsiteDomainHostHash(host)).Limit(1).Find(&cooldown).Error; err != nil {
		return err
	}
	if now < cooldown.ReuseAfter {
		return ErrSubsiteAddressReserved
	}
	return nil
}

func AddSubsiteDomainTx(tx *gorm.DB, domain *SubsiteDomain, now time.Time) error {
	var previous SubsiteDomain
	err := lockForUpdate(tx).Where("host = ?", domain.Host).Take(&previous).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil {
		if previous.Status != SubsiteDomainRetired || now.Unix() < legacySubsiteDomainReuseAfter(previous.RetiredAt) {
			return ErrSubsiteConflict
		}
		// 兼容尚未迁移的旧绑定。到期后连同旧验证记录一起移除。
		if err := tx.Delete(&previous).Error; err != nil {
			return err
		}
	}
	// 先取得 host 的唯一索引，再读取冷却记录。并发删除提交后才能插入同名绑定。
	candidate := *domain
	if !candidate.Platform && candidate.Status == SubsitePending {
		candidate.RecheckAt = now.Unix()
	}
	if err := tx.Create(&candidate).Error; err != nil {
		return err
	}
	var cooldown SubsiteDomainCooldown
	err = lockForUpdate(tx).Where("host_hash = ?", subsiteDomainHostHash(domain.Host)).Take(&cooldown).Error
	if err == nil {
		if now.Unix() < cooldown.ReuseAfter {
			return ErrSubsiteConflict
		}
		if err := tx.Delete(&cooldown).Error; err != nil {
			return err
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	*domain = candidate
	return nil
}

func RetireSubsiteDomainTx(tx *gorm.DB, site *Subsite, domain *SubsiteDomain, platform bool, now time.Time) error {
	if domain.Platform || domain.Status == SubsiteDomainRetired || domain.Status == SubsiteActive && !platform ||
		site.PrimaryDomainID == domain.ID {
		return ErrSubsiteConflict
	}
	if domain.Status == SubsiteActive {
		var count int64
		if err := tx.Model(&SubsiteDomain{}).Where("site_id = ? AND status = ? AND id <> ?", site.ID, SubsiteActive, domain.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrSubsiteConflict
		}
	}
	if err := reserveDeletedSubsiteHost(tx, domain.Host, now.Add(subsiteDomainReuseDelay).Unix()); err != nil {
		return err
	}
	return tx.Delete(domain).Error
}

// 隔离记录仅保存主机名摘要，已有的更长隔离期优先。
func reserveDeletedSubsiteHost(tx *gorm.DB, host string, reuseAfter int64) error {
	cooldown := SubsiteDomainCooldown{HostHash: subsiteDomainHostHash(host), ReuseAfter: reuseAfter}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&cooldown).Error; err != nil {
		return err
	}
	return tx.Model(&cooldown).Where("reuse_after < ?", reuseAfter).Update("reuse_after", reuseAfter).Error
}

func reserveLegacyRetiredSubsiteHost(tx *gorm.DB, domain *SubsiteDomain, now int64) error {
	// 域名已复用时，旧版会将历史行的主机改为保留的 .invalid 占位名。
	if domain.Host == "retired-"+strconv.Itoa(domain.ID)+".invalid" {
		return nil
	}
	reuseAfter := legacySubsiteDomainReuseAfter(domain.RetiredAt)
	if reuseAfter <= now {
		return nil
	}
	return reserveDeletedSubsiteHost(tx, domain.Host, reuseAfter)
}

func legacySubsiteDomainReuseAfter(retiredAt int64) int64 {
	// 旧版对缺少退役时间的域名一直禁止重绑。
	delay := int64(subsiteDomainReuseDelay / time.Second)
	if retiredAt <= 0 || retiredAt > math.MaxInt64-delay {
		return math.MaxInt64
	}
	return retiredAt + delay
}

// 旧版把删除记录留在绑定表。每批先保留剩余隔离期，再删除旧记录。
func migrateRetiredSubsiteDomains(db *gorm.DB, now int64) error {
	for {
		var domains []SubsiteDomain
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := lockForUpdate(tx).Where("status = ?", SubsiteDomainRetired).Order("id").Limit(100).Find(&domains).Error; err != nil {
				return err
			}
			for _, domain := range domains {
				if err := reserveLegacyRetiredSubsiteHost(tx, &domain, now); err != nil {
					return err
				}
			}
			if len(domains) == 0 {
				return nil
			}
			return tx.Delete(&domains).Error
		})
		if err != nil {
			return err
		}
		if len(domains) < 100 {
			break
		}
	}
	return db.Where("reuse_after <= ?", now).Delete(&SubsiteDomainCooldown{}).Error
}

// RecordSubsiteDomainRecheck 仅应用当前启用版本的检查结果，并为短暂故障保留缓冲时间。
func RecordSubsiteDomainRecheck(ctx context.Context, domain SubsiteDomain, ready bool, now int64) (bool, error) {
	failedSince := int64(0)
	if !ready {
		failedSince = domain.FailedSince
		if failedSince == 0 {
			failedSince = now
		}
	}
	updates := map[string]any{"recheck_at": now + int64(SubsiteDomainRecheckInterval/time.Second), "failed_since": failedSince}
	disable := failedSince != 0 && now-failedSince >= int64(subsiteDomainFailureGrace/time.Second)
	if disable {
		updates["status"] = SubsiteDomainDisabled
		updates["auth_revision"] = gorm.Expr("auth_revision + ?", 1)
		updates["verified_at"] = 0
		updates["cname_ready_at"] = 0
		updates["https_ready_at"] = 0
	}
	changed := false
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		site, err := LockSubsite(tx, domain.SiteID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if ready && site.Status == SubsitePending {
			updates["verified_at"], updates["cname_ready_at"], updates["https_ready_at"] = now, now, now
		}
		result := tx.Model(&SubsiteDomain{}).Where("id = ? AND site_id = ? AND status = ? AND platform = ? AND auth_revision = ? AND recheck_at = ?",
			domain.ID, site.ID, SubsiteActive, false, domain.AuthRevision, domain.RecheckAt).Updates(updates)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		if ready {
			return ActivateSubsiteForVerifiedDomainTx(tx, site, domain.ID, subsiteSystemActorID)
		}
		if disable || failedSince != 0 && domain.FailedSince == 0 {
			action := "domain_recheck_failed"
			if disable {
				action = "domain_recheck_disabled"
			}
			if err := RecordSubsiteNoticeTx(tx, domain.SiteID, site.OwnerID, domain.ID, action, failedSince); err != nil {
				return err
			}
		}
		if !disable {
			return nil
		}
		changed = true
		return tx.Create(&SubsiteAudit{SiteID: domain.SiteID, Action: "domain_recheck_disabled", SubjectID: domain.ID}).Error
	})
	return err == nil && changed, err
}
