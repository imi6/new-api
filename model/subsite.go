package model

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	SubsitePending   = "pending"
	SubsiteActive    = "active"
	SubsiteSuspended = "suspended"
	SubsiteClosed    = "closed"

	subsiteSystemActorID = 0
)

var (
	ErrSubsiteConflict           = errors.New("subsite state conflict")
	ErrSubsiteSlugInUse          = errors.New("subsite slug is already in use")
	ErrSubsiteInvalid            = errors.New("invalid subsite settings")
	ErrSubsiteApplicationsClosed = errors.New("subsite applications are closed")
	subsiteDNSLabel              = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
)

type Subsite struct {
	ID                       int     `json:"id" gorm:"primaryKey"`
	OwnerID                  int     `json:"owner_id" gorm:"not null;uniqueIndex"`
	Name                     string  `json:"name" gorm:"size:128;not null"`
	Slug                     string  `json:"slug" gorm:"size:63;not null;uniqueIndex"`
	Status                   string  `json:"status" gorm:"size:16;not null;index"`
	PrimaryDomainID          int     `json:"primary_domain_id"`
	Tagline                  string  `json:"tagline" gorm:"size:256"`
	Contact                  string  `json:"contact" gorm:"size:256"`
	LogoURL                  string  `json:"logo_url" gorm:"size:512"`
	Footer                   string  `json:"footer" gorm:"size:512"`
	ModelPlazaDescription    string  `json:"model_plaza_description,omitempty" gorm:"type:text"`
	ShowMainAnnouncements    bool    `json:"show_main_announcements"`
	SettlementDays           int     `json:"settlement_days"`
	CommissionBPS            int     `json:"commission_bps"`
	MaxMarkup                float64 `json:"max_markup"` // 保留旧版接口字段和存储值，现行报价规则不再读取它。
	WithdrawalsEnabled       bool    `json:"withdrawals_enabled"`
	InvoiceEnabled           bool    `json:"invoice_enabled"`
	MixedRebates             bool    `json:"mixed_rebates"`
	TakeoverEnabled          bool    `json:"takeover_enabled"`
	DailyOperatingLimitUnits int64   `json:"daily_operating_limit_units" gorm:"type:bigint"`
	MaxRedeemQuota           int     `json:"max_redeem_quota" gorm:"type:bigint"`
	TurnstileMode            string  `json:"-" gorm:"size:16"`
	TurnstileSiteKey         string  `json:"-" gorm:"size:128"`
	TurnstileSecret          string  `json:"-" gorm:"type:text"`
	CaptchaProvider          string  `json:"-" gorm:"size:16"`
	CaptchaPrefix            string  `json:"-" gorm:"size:128"`
	CaptchaCloudID           string  `json:"-" gorm:"column:captcha_cloud_id;size:128"`
	CaptchaCloudSecret       string  `json:"-" gorm:"type:text"`
	OAuthRevision            int64   `json:"-" gorm:"column:oauth_revision;not null;default:0"`
	GitHubMode               string  `json:"-" gorm:"column:github_mode;size:16"`
	GitHubClientID           string  `json:"-" gorm:"column:github_client_id;size:128"`
	GitHubClientSecret       string  `json:"-" gorm:"column:github_client_secret;type:text"`
	GoogleMode               string  `json:"-" gorm:"size:16"`
	GoogleClientID           string  `json:"-" gorm:"size:128"`
	GoogleClientSecret       string  `json:"-" gorm:"type:text"`
	OIDCMode                 string  `json:"-" gorm:"column:oidc_mode;size:16"`
	OIDCClientID             string  `json:"-" gorm:"column:oidc_client_id;size:128"`
	OIDCClientSecret         string  `json:"-" gorm:"column:oidc_client_secret;type:text"`
	LinuxDOMode              string  `json:"-" gorm:"column:linuxdo_mode;size:16"`
	LinuxDOClientID          string  `json:"-" gorm:"column:linuxdo_client_id;size:128"`
	LinuxDOClientSecret      string  `json:"-" gorm:"column:linuxdo_client_secret;type:text"`
	WeChatMode               string  `json:"-" gorm:"column:wechat_mode;size:16"`
	WeChatClientID           string  `json:"-" gorm:"column:wechat_client_id;size:128"`
	WeChatClientSecret       string  `json:"-" gorm:"column:wechat_client_secret;type:text"`
	DingTalkMode             string  `json:"-" gorm:"column:dingtalk_mode;size:16"`
	DingTalkClientID         string  `json:"-" gorm:"column:dingtalk_client_id;size:128"`
	DingTalkClientSecret     string  `json:"-" gorm:"column:dingtalk_client_secret;type:text"`
	MailMode                 string  `json:"-" gorm:"size:16"`
	MailHost                 string  `json:"-" gorm:"size:253"`
	MailPort                 int     `json:"-"`
	MailAddress              string  `json:"-" gorm:"size:254"`
	MailAccount              string  `json:"-" gorm:"size:254"`
	MailPassword             string  `json:"-" gorm:"type:text"`
	CreatedAt                int64   `json:"created_at"`
	UpdatedAt                int64   `json:"updated_at"`

	DeletedAt gorm.DeletedAt `json:"-"`
}

type SubsiteApplication struct {
	ID         int                `json:"id" gorm:"primaryKey"`
	UserID     int                `json:"user_id" gorm:"not null;index;uniqueIndex:uq_subsite_application_request,priority:1"`
	RequestID  *string            `json:"-" gorm:"size:36;uniqueIndex:uq_subsite_application_request,priority:2"`
	Name       string             `json:"name" gorm:"size:128;not null"`
	Slug       string             `json:"slug" gorm:"size:63;not null"`
	Contact    string             `json:"contact" gorm:"size:256"`
	Reason     string             `json:"reason,omitempty" gorm:"type:text"`
	Status     string             `json:"status" gorm:"size:16;not null;index"`
	ReviewNote string             `json:"review_note" gorm:"size:512"`
	ReviewerID int                `json:"reviewer_id"`
	CreatedAt  int64              `json:"created_at"`
	UpdatedAt  int64              `json:"updated_at"`
	Fee        *SubsiteOpeningFee `json:"fee,omitempty" gorm:"-"`
}

type SubsiteDomain struct {
	ID                       int    `json:"id" gorm:"primaryKey"`
	SiteID                   int    `json:"site_id" gorm:"not null;index"`
	Host                     string `json:"host" gorm:"size:253;not null;uniqueIndex"`
	Status                   string `json:"status" gorm:"size:16;not null;index:idx_subsite_domain_recheck,priority:1"`
	TXTName                  string `json:"txt_name"`
	TXTValue                 string `json:"txt_value"`
	DNSZoneHint              string `json:"dns_zone_hint,omitempty" gorm:"-"`
	VerifiedAt               int64  `json:"verified_at"`
	CNAMEReadyAt             int64  `json:"cname_ready_at" gorm:"column:cname_ready_at"`
	HTTPSReadyAt             int64  `json:"https_ready_at" gorm:"column:https_ready_at"`
	Platform                 bool   `json:"platform" gorm:"index:idx_subsite_domain_recheck,priority:2"`
	RecheckAt                int64  `json:"-" gorm:"not null;default:0;index:idx_subsite_domain_recheck,priority:3"`
	ActivationRetryUntil     int64  `json:"activation_retry_until,omitempty" gorm:"-"`
	ActivationRecheckPending bool   `json:"activation_recheck_pending,omitempty" gorm:"-"`
	FailedSince              int64  `json:"failed_since,omitempty" gorm:"not null;default:0"`
	AuthRevision             int64  `json:"-" gorm:"not null;default:1"`
	RetiredHost              string `json:"retired_host,omitempty" gorm:"size:253"`
	RetiredAt                int64  `json:"retired_at"`
}

type SubsiteGroup struct {
	ID                 int      `json:"id" gorm:"primaryKey"`
	SiteID             int      `json:"site_id" gorm:"not null;uniqueIndex:uq_subsite_group,priority:1"`
	GroupName          string   `json:"group_name" gorm:"size:191;not null;uniqueIndex:uq_subsite_group,priority:2"`
	DisplayName        string   `json:"display_name" gorm:"size:128"`
	Description        string   `json:"description" gorm:"size:512"`
	Enabled            bool     `json:"enabled"`
	Authorized         bool     `json:"authorized"`
	OwnerConfigured    *bool    `json:"configured"`
	NeedsReconfigure   bool     `json:"needs_reconfigure,omitempty" gorm:"-"`
	Platform           string   `json:"platform,omitempty" gorm:"-"`
	CreateOnly         bool     `json:"create_only,omitempty" gorm:"-"`
	CommissionEligible bool     `json:"commission_eligible" gorm:"-"`
	RebateEligible     bool     `json:"rebate_eligible" gorm:"-"`
	BaseRatio          float64  `json:"base_ratio"`
	RetailRatio        float64  `json:"retail_ratio"`
	ProcurementRate    *float64 `json:"procurement_rate,omitempty"`
	Revision           int64    `json:"revision"`
	SortOrder          int      `json:"sort_order"`
}

// 未单独设置售价和上下架的分组跟随平台授权，兼容旧版保存为关闭的默认记录。
func (group *SubsiteGroup) applyAuthorizationDefaults() {
	if group.OwnerConfigured != nil && !*group.OwnerConfigured {
		group.Enabled = group.Authorized
		group.RetailRatio = group.BaseRatio
	}
}

func (group *SubsiteGroup) AfterFind(_ *gorm.DB) error {
	group.applyAuthorizationDefaults()
	return nil
}

// 平台负责授权、底价及采购成本，站长已设置的售价和上下架意愿独立保存。
func (stored SubsiteGroup) withPlatformAuthorization(siteID int, proposal SubsiteGroup) SubsiteGroup {
	if stored.ID == 0 {
		stored.SiteID = siteID
		stored.GroupName = proposal.GroupName
		stored.OwnerConfigured = new(false)
	}
	stored.Authorized = proposal.Authorized
	stored.BaseRatio = proposal.BaseRatio
	stored.ProcurementRate = proposal.ProcurementRate
	stored.applyAuthorizationDefaults()
	return stored
}

type SubsiteAudit struct {
	ID                    int    `json:"id" gorm:"primaryKey"`
	SiteID                int    `json:"site_id" gorm:"index"`
	ActorID               int    `json:"actor_id" gorm:"not null"`
	Action                string `json:"action" gorm:"size:64;not null"`
	SubjectID             int    `json:"subject_id"`
	VerificationReference string `json:"verification_reference,omitempty" gorm:"size:128"`
	PaymentEvidence       string `json:"payment_evidence,omitempty" gorm:"size:100"`
	CreatedAt             int64  `json:"created_at"`
}

type SubsiteDetail struct {
	Site                   *Subsite           `json:"site"`
	Domains                []SubsiteDomain    `json:"domains"`
	Groups                 []SubsiteGroup     `json:"groups"`
	PlatformFundingEnabled bool               `json:"platform_funding_enabled"`
	PlatformGroupRatios    map[string]float64 `json:"platform_group_ratios,omitempty"`
}

func NormalizeSubsiteHost(host string) (string, bool) {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if len(host) > 253 || !strings.Contains(host, ".") {
		return "", false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !subsiteDNSLabel.MatchString(label) {
			return "", false
		}
	}
	return host, true
}

func ResolveSubsiteHost(ctx context.Context, host string) (*Subsite, *SubsiteDomain, error) {
	host, ok := NormalizeSubsiteHost(host)
	if !ok {
		return nil, nil, gorm.ErrRecordNotFound
	}
	var domain SubsiteDomain
	if err := DB.WithContext(ctx).Where("host = ? AND status = ?", host, SubsiteActive).Take(&domain).Error; err != nil {
		return nil, nil, err
	}
	var site Subsite
	if err := DB.WithContext(ctx).First(&site, domain.SiteID).Error; err != nil {
		return nil, nil, err
	}
	return &site, &domain, nil
}

func FindSubsiteApplication(ctx context.Context, userID int) (*SubsiteApplication, error) {
	var application SubsiteApplication
	db := DB.WithContext(ctx)
	err := db.Where("user_id = ?", userID).Order("id DESC").Take(&application).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := loadSubsiteOpeningFee(db, &application); err != nil {
		return nil, err
	}
	return &application, nil
}

func SubmitSubsiteApplication(ctx context.Context, application *SubsiteApplication, acceptFee bool, feeQuota int, platformHost string) error {
	application.Reason = strings.TrimSpace(application.Reason)
	if !utf8.ValidString(application.Reason) || utf8.RuneCountInString(application.Reason) > 1000 ||
		strings.ContainsRune(application.Reason, 0) {
		return ErrSubsiteInvalid
	}
	charged := 0
	automaticApproval := false
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSubsiteOwnerAccount(tx, application.UserID); err != nil {
			return err
		}
		if application.RequestID != nil {
			var existing SubsiteApplication
			err := tx.Where("user_id = ? AND request_id = ?", application.UserID, *application.RequestID).Take(&existing).Error
			if err == nil {
				if existing.Name != application.Name || existing.Slug != application.Slug ||
					existing.Contact != application.Contact || existing.Reason != application.Reason {
					return ErrSubsiteConflict
				}
				if err := loadSubsiteOpeningFee(tx, &existing); err != nil {
					return err
				}
				*application = existing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		offer, err := subsiteApplicationFeeOffer(tx, application.UserID, false)
		if err != nil {
			return err
		}
		if !*offer.ApplicationEnabled {
			return ErrSubsiteApplicationsClosed
		}
		if err := checkSubsiteOwnerHasNoSite(tx, application.UserID); err != nil {
			return err
		}
		var pending int64
		if err := tx.Model(&SubsiteApplication{}).Where("user_id = ? AND status = ?", application.UserID, SubsitePending).Count(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return ErrSubsiteConflict
		}
		if !offer.CanApply {
			return ErrSubsiteInvalid
		}
		if offer.ChargeQuota > 0 && (!acceptFee || offer.ChargeQuota != feeQuota) {
			return ErrSubsiteConflict
		}
		if err := checkSubsiteApplicationAddress(tx, application.Slug, platformHost); err != nil {
			return err
		}
		application.Status = SubsitePending
		if err := tx.Create(application).Error; err != nil {
			return err
		}
		if offer.Enabled {
			if err := chargeSubsiteOpeningFeeTx(tx, application, offer); err != nil {
				return err
			}
			charged = offer.ChargeQuota
		}
		automaticApproval = *offer.AutomaticApproval
		return tx.Create(&SubsiteAudit{ActorID: application.UserID, Action: "application_submit", SubjectID: application.ID}).Error
	})
	if err != nil {
		return err
	}
	if charged > 0 {
		if cacheErr := cacheDecrUserQuota(application.UserID, int64(charged)); cacheErr != nil {
			common.SysError(common.LogText("failed to decrease user quota: %s", cacheErr.Error()))
		}
	}
	if automaticApproval {
		// 先提交申请和费用冻结。审批事务失败时，仍可人工处理这笔申请。
		reviewed, err := finishSubsiteApplication(ctx, application.ID, subsiteSystemActorID, false, "approved", "", platformHost)
		if err != nil {
			common.SysError(common.LogText("failed to automatically approve subsite application %d: %s", application.ID, err.Error()))
		} else {
			*application = *reviewed
		}
	}
	return nil
}

func checkSubsiteOwnerAvailable(tx *gorm.DB, ownerID int) error {
	if err := lockSubsiteOwnerAccount(tx, ownerID); err != nil {
		return err
	}
	return checkSubsiteOwnerHasNoSite(tx, ownerID)
}

func lockSubsiteOwnerAccount(tx *gorm.DB, ownerID int) error {
	var user User
	if err := lockForUpdate(tx).Select("id", "status", "home_site_id").First(&user, ownerID).Error; err != nil {
		return err
	}
	if user.Status != common.UserStatusEnabled || user.HomeSiteID != 0 {
		return ErrSubsiteInvalid
	}
	return nil
}

func checkSubsiteOwnerHasNoSite(tx *gorm.DB, ownerID int) error {
	var count int64
	if err := tx.Model(&Subsite{}).Where("owner_id = ?", ownerID).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrSubsiteConflict
	}
	return nil
}

func createSubsite(tx *gorm.DB, site *Subsite, actor int, platformHost string) error {
	if err := checkSubsiteOwnerAvailable(tx, site.OwnerID); err != nil {
		return err
	}
	// 旧版本软删除的站点可能仍占用标识，需要按数据库唯一索引的范围检查。
	var existing Subsite
	err := tx.Unscoped().Select("id").Where("slug = ?", site.Slug).Take(&existing).Error
	if err == nil {
		return ErrSubsiteSlugInUse
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	settings, _, err := readSubsiteApplicationFeeSettings(tx)
	if err != nil {
		return err
	}
	site.MixedRebates = site.MixedRebates || *settings.DefaultMixedRebates
	site.Status = SubsitePending
	site.SettlementDays = 3
	site.CommissionBPS = 9600
	site.WithdrawalsEnabled = true
	site.MaxMarkup = 3
	if err := tx.Create(site).Error; err != nil {
		return subsiteCreationError(tx, err)
	}
	if platformHost != "" {
		host, ok := NormalizeSubsiteHost(site.Slug + "." + platformHost)
		if !ok {
			return ErrSubsiteInvalid
		}
		domain := SubsiteDomain{SiteID: site.ID, Host: host, Status: SubsitePending, Platform: true}
		if err := AddSubsiteDomainTx(tx, &domain, time.Now()); err != nil {
			return subsiteCreationError(tx, err)
		}
	}
	return tx.Create(&SubsiteAudit{SiteID: site.ID, ActorID: actor, Action: "site_create", SubjectID: site.ID}).Error
}

func subsiteCreationError(tx *gorm.DB, err error) error {
	// 并发建站和历史唯一键冲突以数据库结果为准。
	if translator, ok := tx.Dialector.(gorm.ErrorTranslator); ok && errors.Is(translator.Translate(err), gorm.ErrDuplicatedKey) {
		return ErrSubsiteConflict
	}
	return err
}

func CreateSubsite(ctx context.Context, site *Subsite, actor int, platformHost string) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return createSubsite(tx, site, actor, platformHost)
	})
}

func ReviewSubsiteApplication(ctx context.Context, id, actor int, status, note, platformHost string) (*SubsiteApplication, error) {
	if actor <= 0 {
		return nil, ErrSubsiteInvalid
	}
	return finishSubsiteApplication(ctx, id, actor, false, status, note, platformHost)
}

func WithdrawSubsiteApplication(ctx context.Context, id, userID int) (*SubsiteApplication, error) {
	return finishSubsiteApplication(ctx, id, userID, true, "withdrawn", "", "")
}

func finishSubsiteApplication(ctx context.Context, id, actor int, ownerOnly bool, status, note, platformHost string) (*SubsiteApplication, error) {
	var application SubsiteApplication
	var refund int
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := lockForUpdate(tx)
		if ownerOnly {
			query = query.Where("user_id = ?", actor)
		}
		if err := query.First(&application, id).Error; err != nil {
			return err
		}
		if application.Status != SubsitePending {
			if actor == subsiteSystemActorID && !ownerOnly {
				return loadSubsiteOpeningFee(tx, &application)
			}
			if ownerOnly && application.Status == status {
				_, err := settleSubsiteOpeningFeeTx(tx, &application, false)
				return err
			}
			return ErrSubsiteConflict
		}
		var siteID int
		switch status {
		case "approved":
			site := Subsite{OwnerID: application.UserID, Name: application.Name, Slug: application.Slug, Contact: application.Contact}
			if err := createSubsite(tx, &site, actor, platformHost); err != nil {
				return err
			}
			siteID = site.ID
		case "rejected", SubsiteClosed:
		case "withdrawn":
			if !ownerOnly {
				return ErrSubsiteInvalid
			}
		default:
			return ErrSubsiteInvalid
		}
		var err error
		refund, err = settleSubsiteOpeningFeeTx(tx, &application, status == "approved")
		if err != nil {
			return err
		}
		if err := tx.Model(&application).Updates(map[string]any{"status": status, "review_note": note, "reviewer_id": actor}).Error; err != nil {
			return err
		}
		action := "application_" + status
		if !ownerOnly {
			if err := RecordSubsiteNoticeTx(tx, siteID, application.UserID, id, action, 0); err != nil {
				return err
			}
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actor, Action: action, SubjectID: id}).Error
	})
	if err == nil && refund > 0 {
		syncCreditUserQuotaCache(application.UserID, refund, "subsite opening fee refund")
	}
	return &application, err
}

func GetSubsiteDetail(ctx context.Context, siteID, ownerID int) (*SubsiteDetail, error) {
	detail := &SubsiteDetail{Domains: []SubsiteDomain{}, Groups: []SubsiteGroup{}}
	query := DB.WithContext(ctx)
	if siteID > 0 {
		query = query.Where("id = ?", siteID)
	}
	if ownerID > 0 {
		query = query.Where("owner_id = ?", ownerID)
	}
	if siteID <= 0 && ownerID <= 0 {
		return nil, ErrSubsiteInvalid
	}
	var site Subsite
	if err := query.Take(&site).Error; err != nil {
		if siteID == 0 && errors.Is(err, gorm.ErrRecordNotFound) {
			return detail, nil
		}
		return nil, err
	}
	detail.Site = &site
	detail.PlatformFundingEnabled = SubsitePlatformFundingAvailable()
	if err := DB.WithContext(ctx).Where("site_id = ? AND status <> ?", site.ID, SubsiteDomainRetired).Order("id").Find(&detail.Domains).Error; err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	for i := range detail.Domains {
		domain := &detail.Domains[i]
		if domain.Platform || site.Status != SubsitePending && site.Status != SubsiteActive {
			continue
		}
		initial := domain.Status == SubsitePending && domain.AuthRevision == SubsiteDomainInitialAuthRevision
		domain.ActivationRecheckPending = initial || site.Status == SubsitePending && domain.Status == SubsiteActive
		until := domain.VerifiedAt + int64(SubsiteDomainActivationWindow/time.Second)
		if initial && domain.VerifiedAt > 0 && domain.CNAMEReadyAt > 0 && domain.RecheckAt > 0 && domain.RecheckAt <= until && now < until {
			domain.ActivationRetryUntil = until
		}
	}
	if err := DB.WithContext(ctx).Where("site_id = ?", site.ID).Order("sort_order, id").Find(&detail.Groups).Error; err != nil {
		return nil, err
	}
	platformGroupRatios := subsitePlatformGroupRatios()
	detail.Groups = slices.DeleteFunc(detail.Groups, func(group SubsiteGroup) bool {
		_, enabled := platformGroupRatios[common.CurrentGroupName(group.GroupName)]
		return !enabled
	})
	if ownerID == 0 {
		detail.PlatformGroupRatios = platformGroupRatios
	}
	common.OptionMapRWMutex.RLock()
	rawPlatforms := common.GroupPlatformMap
	common.OptionMapRWMutex.RUnlock()
	var platforms map[string]string
	if rawPlatforms != "" {
		_ = common.UnmarshalJsonStr(rawPlatforms, &platforms)
	}
	referralRequirements := subsiteReferralRequirements()
	referralsEnabled := false
	if site.MixedRebates && site.Status == SubsiteActive {
		policy, err := readSubsiteRewardPolicy(DB.WithContext(ctx), site.ID)
		if err != nil {
			return nil, err
		}
		referralsEnabled = policy.referralsEnabled()
	}
	for i := range detail.Groups {
		group := &detail.Groups[i]
		// 升级前的分组沿用现有上架状态，并在管理页作为已配置分组展示。
		if group.OwnerConfigured == nil {
			group.OwnerConfigured = new(true)
		}
		group.NeedsReconfigure = group.Authorized && group.RetailRatio < group.BaseRatio
		groupName := common.CurrentGroupName(group.GroupName)
		group.Platform = platforms[groupName]
		available := site.Status == SubsiteActive && subsiteGroupHasPublicPrice(*group)
		group.CommissionEligible = available && group.ProcurementRate != nil && site.CommissionBPS > 0
		group.RebateEligible = available && referralsEnabled &&
			matchesRebateGroup(groupName, referralRequirements.RebateGroups)
	}
	return detail, nil
}

// MutateSubsite 将权限校验、写入和审计放在同一事务。
func MutateSubsite(ctx context.Context, siteID, actor int, ownerOnly bool, action string, subjectID int, update func(*gorm.DB, *Subsite) error) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ownedSite := tx
		if ownerOnly {
			ownedSite = tx.Where("owner_id = ?", actor)
		}
		site, err := LockSubsite(ownedSite, siteID)
		if err != nil {
			return err
		}
		if site.Status == SubsiteClosed && (ownerOnly || action != "takeover_policy" && action != "withdrawal_policy") || ownerOnly && site.Status == SubsiteSuspended {
			return ErrSubsiteConflict
		}
		if err := update(tx, site); err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: site.ID, ActorID: actor, Action: action, SubjectID: subjectID}).Error
	})
}

func LockSubsite(tx *gorm.DB, siteID int) (*Subsite, error) {
	var site Subsite
	err := lockForUpdate(tx).First(&site, siteID).Error
	return &site, err
}

// UpdateSubsiteGroups 保留平台授权，站长只能修改已授权分组的对外配置。
func UpdateSubsiteGroups(tx *gorm.DB, site *Subsite, groups []SubsiteGroup, platform bool) error {
	return updateSubsiteGroups(tx, site, groups, platform, subsitePlatformGroupRatios())
}

func updateSubsiteGroups(tx *gorm.DB, site *Subsite, groups []SubsiteGroup, platform bool, platformGroupRatios map[string]float64) error {
	aliases, err := lockGroupRenameAliases(tx)
	if err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		group.GroupName = aliases.LiveNameOf(group.GroupName)
		_, enabled := platformGroupRatios[common.CurrentGroupName(group.GroupName)]
		if _, found := seen[group.GroupName]; found || !enabled {
			return ErrSubsiteInvalid
		}
		seen[group.GroupName] = struct{}{}
		var stored SubsiteGroup
		err := tx.Where("site_id = ? AND group_name = ?", site.ID, group.GroupName).Take(&stored).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if group.CreateOnly && !platform {
			return ErrSubsiteInvalid
		}
		if err := checkSubsiteGroupRevision(group, stored); err != nil {
			return err
		}
		before := stored
		if platform {
			group = stored.withPlatformAuthorization(site.ID, group)
		} else {
			if !stored.Authorized {
				return ErrSubsiteInvalid
			}
			if group.Enabled != stored.Enabled || group.RetailRatio != stored.RetailRatio {
				stored.OwnerConfigured = new(true)
			}
			stored.DisplayName, stored.Description = group.DisplayName, group.Description
			stored.Enabled, stored.RetailRatio, stored.SortOrder = group.Enabled, group.RetailRatio, group.SortOrder
			group = stored
		}
		if !validSubsiteRatio(group.BaseRatio) || !validSubsiteRatio(group.RetailRatio) ||
			group.ProcurementRate != nil && !validSubsiteRatio(*group.ProcurementRate) {
			return ErrSubsiteInvalid
		}
		group.Revision = stored.Revision + 1
		invalidPrice := group.Authorized && group.Enabled && group.RetailRatio < group.BaseRatio
		if invalidPrice {
			if !platform || stored.ID == 0 {
				return ErrSubsiteInvalid
			}
			group.Enabled = false
			if err := RecordSubsiteNoticeTx(tx, site.ID, site.OwnerID, group.ID, "quote_disabled", group.Revision); err != nil {
				return err
			}
		}
		if err := tx.Save(&group).Error; err != nil {
			return err
		}
		if err := recordSubsiteGroupWatchEvents(tx, site, before, group); err != nil {
			return err
		}
	}
	return nil
}

const maxSubsiteRatio = 100000

func validSubsiteRatio(ratio float64) bool {
	return ratio > 0 && ratio <= maxSubsiteRatio && !math.IsNaN(ratio)
}
