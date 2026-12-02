package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"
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
	sites := db.Model(&Subsite{}).Select("id").Where("status = ?", SubsiteActive)
	var domain SubsiteDomain
	result := db.Where("status = ? AND platform = ? AND recheck_at > 0 AND recheck_at <= ?", SubsitePending, false, now.Unix()).
		Where("auth_revision = ? AND verified_at > ? AND cname_ready_at > 0 AND site_id IN (?)",
			SubsiteDomainInitialAuthRevision, now.Add(-SubsiteDomainActivationWindow).Unix(), sites).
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

func AddSubsiteDomainTx(tx *gorm.DB, domain *SubsiteDomain, now time.Time) error {
	var previous SubsiteDomain
	err := lockForUpdate(tx).Where("host = ?", domain.Host).Take(&previous).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil {
		if previous.Status != SubsiteDomainRetired || previous.RetiredAt <= 0 || now.Unix()-previous.RetiredAt < int64(subsiteDomainReuseDelay/time.Second) {
			return ErrSubsiteConflict
		}
		if err := tx.Model(&previous).Update("host", "retired-"+strconv.Itoa(previous.ID)+".invalid").Error; err != nil {
			return err
		}
	}
	return tx.Create(domain).Error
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
	return tx.Model(domain).Updates(map[string]any{
		"status": SubsiteDomainRetired, "retired_host": domain.Host, "retired_at": now.Unix(),
		"auth_revision": gorm.Expr("auth_revision + ?", 1),
		"verified_at":   0, "cname_ready_at": 0, "https_ready_at": 0, "txt_value": "", "txt_name": "",
	}).Error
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
		result := tx.Model(&SubsiteDomain{}).Where("id = ? AND status = ? AND platform = ? AND auth_revision = ? AND recheck_at = ?",
			domain.ID, SubsiteActive, false, domain.AuthRevision, domain.RecheckAt).Updates(updates)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		if disable || failedSince != 0 && domain.FailedSince == 0 {
			var site Subsite
			if err := tx.Select("owner_id").First(&site, domain.SiteID).Error; err != nil {
				return err
			}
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
