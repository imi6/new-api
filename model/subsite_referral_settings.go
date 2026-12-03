package model

import (
	"context"
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxSubsiteReferralRateBPS = 10000

type SubsiteReferralUserRate struct {
	SiteID  int `gorm:"primaryKey;autoIncrement:false"`
	UserID  int `gorm:"primaryKey;autoIncrement:false"`
	RateBPS int `gorm:"not null"`
}

type SubsiteReferralSettings struct {
	Requirements             SubsiteReferralRequirements `json:"requirements"`
	Authorized               bool                        `json:"authorized"`
	Enabled                  bool                        `json:"enabled"`
	RateBPS                  *int                        `json:"rate_bps"`
	BaseRateBPS              int                         `json:"base_rate_bps"`
	MaxRateBPS               int                         `json:"max_rate_bps"`
	Version                  int64                       `json:"version"`
	AvailableCommissionUnits int64                       `json:"available_commission_units"`
	OwnerAvailableQuota      int                         `json:"owner_available_quota"`
}

type SubsiteReferralUpdate struct {
	Enabled *bool `json:"enabled"`
	RateBPS *int  `json:"rate_bps"`
	Version int64 `json:"version"`
}

type SubsiteReferralMember struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	RateBPS  *int   `json:"rate_bps"`
}

type SubsiteReferralSummary struct {
	Requirements               SubsiteReferralRequirements `json:"requirements"`
	OwnPaidQuota               int                         `json:"own_paid_quota"`
	WeeklyRebateAvailableQuota int                         `json:"weekly_rebate_available_quota"`
	Enabled                    bool                        `json:"enabled"`
	EffectiveRateBPS           int                         `json:"effective_rate_bps"`
	InviteCode                 string                      `json:"invite_code"`
	Invitees                   int64                       `json:"invitees"`
	CreditedQuota              int64                       `json:"credited_quota"`
	PendingQuota               int64                       `json:"pending_quota"`
	FrozenQuota                int64                       `json:"frozen_quota"`
	UnrecoveredQuota           int64                       `json:"unrecovered_quota"`
}

type SubsiteReferralRecord struct {
	ID            int64  `json:"id"`
	BusinessDate  string `json:"business_date"`
	FinishedAt    int64  `json:"finished_at"`
	Status        string `json:"status"`
	ProposedQuota int    `json:"proposed_quota"`
	CreditedQuota int    `json:"credited_quota"`
	ReversedQuota int    `json:"reversed_quota"`
}

func ListMySubsiteReferralRecords(ctx context.Context, siteID, userID int, page *common.PageInfo) error {
	if siteID <= 0 || userID <= 0 {
		return gorm.ErrRecordNotFound
	}
	if page == nil || page.Page < 1 || page.PageSize < 1 || page.PageSize > 100 {
		return ErrSubsiteInvalid
	}
	db := DB.WithContext(ctx)
	var member User
	if err := db.Select("id").Where("id = ? AND home_site_id = ? AND role = ?", userID, siteID, common.RoleCommonUser).Take(&member).Error; err != nil {
		return err
	}
	query := db.Model(&SubsiteInvitationRebate{}).Where("site_id = ? AND inviter_id = ?", siteID, userID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return err
	}
	rows := []SubsiteReferralRecord{}
	page.SetTotal(int(total))
	if total > 0 && int64(page.Page-1) <= (total-1)/int64(page.PageSize) {
		frozen := db.Model(&SubsiteCommissionEntry{}).Select("hold_id").Where("site_id = ? AND frozen_at > 0", siteID)
		err := query.Select(`hold_id AS id, business_date, finished_at, proposed_quota, grant_quota - reversed_quota AS credited_quota, reversed_quota,
			CASE WHEN finished_at = 0 AND hold_id IN (?) THEN 'frozen'
			WHEN finished_at = 0 THEN 'pending'
			WHEN grant_quota = 0 THEN 'ungranted'
			WHEN reversed_quota >= grant_quota THEN 'reversed'
			WHEN reversed_quota > 0 THEN 'partially_reversed'
			ELSE 'credited' END AS status`, frozen).
			Order("business_date DESC, hold_id DESC").Offset(page.GetStartIdx()).Limit(page.PageSize).Scan(&rows).Error
		if err != nil {
			return err
		}
	}
	page.SetItems(rows)
	return nil
}

// SubsitePlatformRebateBPS 将主站的邀请返利百分比转换为分站结算使用的基点。
func SubsitePlatformRebateBPS() int {
	common.OptionMapRWMutex.RLock()
	percent := common.AffiliateRebatePercent
	common.OptionMapRWMutex.RUnlock()
	if math.IsNaN(percent) || percent <= 0 || percent > 100 {
		return 0
	}
	return int(math.Round(percent * 100))
}

func (policy SubsiteRewardPolicy) referralBudgetAuthorized() bool {
	return policy.ConsumeRebateDailyLimit > 0 && policy.ConsumeRebateTotalLimit >= policy.ConsumeRebateDailyLimit
}

func (policy SubsiteRewardPolicy) referralsEnabled() bool {
	return (policy.ReferralPaused == nil || !*policy.ReferralPaused) && policy.referralBudgetAuthorized()
}

func (policy SubsiteRewardPolicy) ReferralsEnabled(site *Subsite) bool {
	return site.MixedRebates && site.Status == SubsiteActive && policy.referralsEnabled()
}

func effectiveSubsiteReferralRate(tx *gorm.DB, policy *SubsiteRewardPolicy, userID, baseRateBPS int) (int, error) {
	var userRate SubsiteReferralUserRate
	err := tx.Where("site_id = ? AND user_id = ?", policy.SiteID, userID).Take(&userRate).Error
	if err == nil {
		return min(max(userRate.RateBPS, 0), maxSubsiteReferralRateBPS), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}
	if policy.ReferralRateBPS != nil {
		return min(max(*policy.ReferralRateBPS, 0), maxSubsiteReferralRateBPS), nil
	}
	return baseRateBPS, nil
}

// InsertSubsiteRegistrant 在站点锁下写入邀请归属，渠道登录沿用同一解析规则。
func (user *User) InsertSubsiteRegistrant(ctx context.Context, affiliate string) error {
	if err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, user.HomeSiteID).Error; err != nil {
			return err
		}
		if site.Status != SubsiteActive {
			return ErrSubsiteConflict
		}
		inviterID, err := resolveSubsiteInviterTx(tx, &site, affiliate)
		if err != nil {
			return err
		}
		user.InviterId = inviterID
		return user.InsertWithTx(tx, 0)
	}); err != nil {
		return err
	}
	user.FinalizeOAuthUserCreation(0)
	return nil
}

// resolveSubsiteInviterTx 仅在创建账号时解析邀请码，调用方已锁定所属分站。
func resolveSubsiteInviterTx(tx *gorm.DB, site *Subsite, affiliate string) (int, error) {
	if affiliate == "" || len(affiliate) > 32 || !site.MixedRebates || !common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false) {
		return 0, nil
	}
	policy, err := readSubsiteRewardPolicy(tx, site.ID)
	if err != nil || !policy.ReferralsEnabled(site) {
		return 0, err
	}
	id, err := getUserIdByAffCodeForSite(tx, affiliate, site.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return id, err
}

func GetOwnedSubsiteReferralSettings(ctx context.Context, siteID, actorID int) (*SubsiteReferralSettings, error) {
	tx := DB.WithContext(ctx)
	var site Subsite
	if err := tx.Where("id = ? AND owner_id = ?", siteID, actorID).Take(&site).Error; err != nil {
		return nil, err
	}
	policy, err := readSubsiteRewardPolicy(tx, siteID)
	if err != nil {
		return nil, err
	}
	authorized := site.MixedRebates && policy.referralBudgetAuthorized() && common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false)
	settings := &SubsiteReferralSettings{
		Requirements: subsiteReferralRequirements(),
		Authorized:   authorized,
		Enabled:      authorized && policy.referralsEnabled(),
		RateBPS:      policy.ReferralRateBPS,
		BaseRateBPS:  SubsitePlatformRebateBPS(),
		MaxRateBPS:   maxSubsiteReferralRateBPS,
		Version:      policy.Version,
	}
	if !authorized {
		return settings, nil
	}
	commissionUnits, err := subsiteAvailableCommissionUnits(tx, siteID, actorID)
	if err != nil {
		return nil, err
	}
	settings.AvailableCommissionUnits = max(0, commissionUnits)
	if !SubsitePlatformFundingAvailable() {
		return settings, nil
	}
	var owner User
	if err := tx.Select("quota", "unpaid_quota_balance").Where("id = ? AND status = ? AND home_site_id = 0", actorID, common.UserStatusEnabled).Find(&owner).Error; err != nil {
		return nil, err
	}
	settings.OwnerAvailableQuota = max(0, owner.Quota-max(0, owner.UnpaidQuotaBalance))
	return settings, nil
}

func ListOwnedSubsiteReferralMembers(ctx context.Context, siteID, actorID int, username string, page *common.PageInfo) error {
	if page == nil || page.Page < 1 || page.PageSize < 1 || page.PageSize > 100 {
		return ErrSubsiteInvalid
	}
	db := DB.WithContext(ctx)
	var site Subsite
	if err := db.Select("id").Where("id = ? AND owner_id = ?", siteID, actorID).Take(&site).Error; err != nil {
		return err
	}
	query := db.Model(&User{}).Where("home_site_id = ? AND role = ?", siteID, common.RoleCommonUser)
	if username != "" {
		query = query.Where("username = ?", username)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return err
	}
	items := []SubsiteReferralMember{}
	if total > 0 && int64(page.Page-1) <= (total-1)/int64(page.PageSize) {
		if err := query.Select("id", "username").Order("id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&items).Error; err != nil {
			return err
		}
	}
	ids := make([]int, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	var rates []SubsiteReferralUserRate
	if len(ids) > 0 {
		if err := db.Where("site_id = ? AND user_id IN ?", siteID, ids).Find(&rates).Error; err != nil {
			return err
		}
	}
	rateByUser := make(map[int]*int, len(rates))
	for _, rate := range rates {
		rateByUser[rate.UserID] = &rate.RateBPS
	}
	for i := range items {
		items[i].RateBPS = rateByUser[items[i].ID]
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	return nil
}

func UpdateOwnedSubsiteReferral(ctx context.Context, siteID, actorID, userID int, input SubsiteReferralUpdate) error {
	if siteID <= 0 || actorID <= 0 || userID < 0 || input.Version <= 0 || input.Version >= common.MaxWalletQuota ||
		(userID == 0) != (input.Enabled != nil) || input.RateBPS != nil && (*input.RateBPS < 0 || *input.RateBPS > maxSubsiteReferralRateBPS) {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Where("id = ? AND owner_id = ?", siteID, actorID).Take(&site).Error; err != nil {
			return err
		}
		policy, err := readSubsiteRewardPolicy(tx, siteID)
		if err != nil {
			return err
		}
		if !site.MixedRebates || !common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false) || site.Status == SubsiteSuspended || site.Status == SubsiteClosed ||
			!policy.referralBudgetAuthorized() || policy.Version != input.Version {
			return ErrSubsiteConflict
		}
		changes := map[string]any{"version": policy.Version + 1}
		audit := SubsiteAudit{SiteID: siteID, ActorID: actorID, SubjectID: siteID, Action: "referral_policy"}
		if userID == 0 {
			changes["referral_paused"] = !*input.Enabled
			changes["referral_rate_bps"] = input.RateBPS
		} else {
			var member User
			if err := tx.Select("id").Where("id = ? AND home_site_id = ? AND role = ?", userID, siteID, common.RoleCommonUser).Take(&member).Error; err != nil {
				return err
			}
			if input.RateBPS == nil {
				if err := tx.Where("site_id = ? AND user_id = ?", siteID, userID).Delete(&SubsiteReferralUserRate{}).Error; err != nil {
					return err
				}
			} else {
				rate := SubsiteReferralUserRate{SiteID: siteID, UserID: userID, RateBPS: *input.RateBPS}
				if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&rate).Error; err != nil {
					return err
				}
			}
			audit.SubjectID, audit.Action = userID, "referral_user_rate"
		}
		result := tx.Model(&SubsiteRewardPolicy{}).Where("site_id = ? AND version = ?", siteID, policy.Version).Updates(changes)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSubsiteConflict
		}
		return tx.Create(&audit).Error
	})
}

func GetSubsiteReferralSummary(ctx context.Context, site *Subsite, userID int, commerceEnabled bool) (*SubsiteReferralSummary, error) {
	db := DB.WithContext(ctx)
	var user User
	if err := db.Select("id", "aff_code").Where("id = ? AND home_site_id = ? AND role = ?", userID, site.ID, common.RoleCommonUser).Take(&user).Error; err != nil {
		return nil, err
	}
	policy, err := readSubsiteRewardPolicy(db, site.ID)
	if err != nil {
		return nil, err
	}
	summary := SubsiteReferralSummary{
		Enabled:      commerceEnabled && policy.ReferralsEnabled(site),
		Requirements: subsiteReferralRequirements(),
	}
	if summary.Enabled {
		summary.InviteCode = user.AffCode
		summary.EffectiveRateBPS, err = effectiveSubsiteReferralRate(db, policy, userID, SubsitePlatformRebateBPS())
		if err != nil {
			return nil, err
		}
		now, windowStart := common.GetTimestamp(), affiliateRebateWindowStart()
		total, recent, err := subsiteReferralPaidConsumption(db, site.ID, userID, windowStart, now)
		if err != nil {
			return nil, err
		}
		summary.OwnPaidQuota = total
		if total >= summary.Requirements.UpstreamMinimum {
			summary.WeeklyRebateAvailableQuota, err = subsiteReferralWeeklyAllowance(db, site.ID, userID, summary.EffectiveRateBPS, recent, windowStart, now)
			if err != nil {
				return nil, err
			}
		}
	}
	if err := db.Model(&User{}).Where("home_site_id = ? AND inviter_id = ?", site.ID, userID).Count(&summary.Invitees).Error; err != nil {
		return nil, err
	}
	// 待清算与冻结的金额以提议额度展示，实际返利受预算和站长补贴资金约束。
	var totals struct {
		CreditedQuota, PendingQuota, FrozenQuota, UnrecoveredQuota int64
	}
	err = db.Model(&SubsiteInvitationRebate{}).Where("site_id = ? AND inviter_id = ?", site.ID, userID).
		Select(`COALESCE(SUM(grant_quota - reversed_quota), 0) AS credited_quota,
			COALESCE(SUM(CASE WHEN finished_at = 0 AND hold_id IN (?) THEN proposed_quota ELSE 0 END), 0) AS pending_quota,
			COALESCE(SUM(CASE WHEN finished_at = 0 AND hold_id IN (?) THEN proposed_quota ELSE 0 END), 0) AS frozen_quota,
			COALESCE(SUM(reversed_quota - recovered_quota), 0) AS unrecovered_quota`,
			db.Model(&SubsiteCommissionEntry{}).Select("hold_id").Where("site_id = ? AND frozen_at = 0", site.ID),
			db.Model(&SubsiteCommissionEntry{}).Select("hold_id").Where("site_id = ? AND frozen_at > 0", site.ID)).Scan(&totals).Error
	summary.CreditedQuota, summary.PendingQuota = totals.CreditedQuota, totals.PendingQuota
	summary.FrozenQuota, summary.UnrecoveredQuota = totals.FrozenQuota, totals.UnrecoveredQuota
	return &summary, err
}
