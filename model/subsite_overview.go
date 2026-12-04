package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteOverviewPeriod struct {
	Start         int64 `json:"start"`
	End           int64 `json:"end"`
	RechargeMinor int64 `json:"recharge_minor"`
	ChargedQuota  int64 `json:"charged_quota"`
	Requests      int64 `json:"requests"`
	Tokens        int64 `json:"tokens"`
}

type SubsiteOverview struct {
	Users                      int64                 `json:"users"`
	EnabledGroups              int64                 `json:"enabled_groups"`
	OpenTickets                int64                 `json:"open_tickets"`
	PendingRefunds             int64                 `json:"pending_refunds"`
	UnsettledRecharges         int64                 `json:"unsettled_recharges"`
	OpenPaymentDisputes        int64                 `json:"open_payment_disputes"`
	PendingReconciliationQuota int64                 `json:"pending_reconciliation_quota"`
	TokenLogsEnabled           bool                  `json:"token_logs_enabled"`
	Today                      SubsiteOverviewPeriod `json:"today"`
	Last7Days                  SubsiteOverviewPeriod `json:"last_7_days"`
	Last30Days                 SubsiteOverviewPeriod `json:"last_30_days"`
}

type SubsiteMemberWalletStats struct {
	UserID          int   `json:"-"`
	AvailableQuota  int64 `json:"available_quota"`
	SpentQuota      int64 `json:"spent_quota"`
	SettledRequests int64 `json:"settled_requests"`
	LastSettledAt   int64 `json:"last_settled_at"`
}

// ListOwnedSubsiteMemberWalletStats 只汇总当前页成员的个人钱包，余额、争议冻结和结算记录取自同一次主库读取。
func ListOwnedSubsiteMemberWalletStats(ctx context.Context, siteID, ownerID int, userIDs []int) ([]SubsiteMemberWalletStats, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	db := DB.WithContext(ctx)
	owned := db.Model(&Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, ownerID)
	members := db.Model(&User{}).Select("id").Where("home_site_id IN (?) AND id IN ?", owned, userIDs)
	disputed := db.Model(&SubsiteRechargeBatch{}).Select("user_id, SUM(available) AS quota").
		Where("site_id = ? AND user_id IN ? AND disputed_at > 0 AND available > 0", siteID, userIDs).Group("user_id")
	usage := subsiteWalletHoldsWithCorrections(db, siteID).
		Select("h.user_id, SUM(COALESCE(c.remaining_quota, h.quota)) AS spent, COUNT(*) AS requests, MAX(h.finished_at) AS last_settled_at").
		Where("h.user_id IN ? AND h.team_id = 0 AND h.status = ?", userIDs, "settled").Group("h.user_id")
	var rows []SubsiteMemberWalletStats
	err := db.Table("(?) AS m", members).
		Joins("LEFT JOIN "+db.NamingStrategy.TableName("SubsiteWallet")+" AS w ON w.user_id = m.id AND w.site_id = ?", siteID).
		Joins("LEFT JOIN (?) AS d ON d.user_id = m.id", disputed).
		Joins("LEFT JOIN (?) AS u ON u.user_id = m.id", usage).
		Select(`m.id AS user_id,
			CASE WHEN w.available > COALESCE(d.quota, 0) THEN w.available - COALESCE(d.quota, 0) ELSE 0 END AS available_quota,
			COALESCE(u.spent, 0) AS spent_quota, COALESCE(u.requests, 0) AS settled_requests,
			COALESCE(u.last_settled_at, 0) AS last_settled_at`).Scan(&rows).Error
	return rows, err
}

func GetOwnedSubsiteOverview(ctx context.Context, siteID, ownerID int) (*SubsiteOverview, error) {
	db := DB.WithContext(ctx)
	var site Subsite
	if err := db.Select("id").Where("owner_id = ?", ownerID).First(&site, siteID).Error; err != nil {
		return nil, err
	}
	enabledGroups, err := CountListedSubsiteGroups(db, siteID)
	if err != nil {
		return nil, err
	}
	common.OptionMapRWMutex.RLock()
	result := SubsiteOverview{EnabledGroups: enabledGroups, TokenLogsEnabled: common.LogConsumeEnabled}
	common.OptionMapRWMutex.RUnlock()
	for _, entry := range []struct {
		query *gorm.DB
		count *int64
	}{
		{db.Model(&User{}).Where("home_site_id = ?", siteID), &result.Users},
		{supportTicketScope(db, ownerID, true, siteID).Where("status <> ?", SupportTicketClosed), &result.OpenTickets},
		{db.Model(&SubsiteRefund{}).Where("site_id = ? AND status IN ?", siteID, subsiteUnresolvedRefundStatuses), &result.PendingRefunds},
		{db.Model(&SubsiteRechargeBatch{}).Where("site_id = ? AND source = ? AND cleared_at = 0", siteID, "payment"), &result.UnsettledRecharges},
		{db.Model(&SubsitePaymentDispute{}).Where("site_id = ? AND status IN ?", siteID, []string{"open", "loss_review"}), &result.OpenPaymentDisputes},
	} {
		if err := entry.query.Count(entry.count).Error; err != nil {
			return nil, err
		}
	}
	if err := db.Model(&SubsiteWalletHold{}).Where("site_id = ? AND status = ? AND pending_settlement <> ''", siteID, "held").
		Select("COALESCE(SUM(quota), 0)").Scan(&result.PendingReconciliationQuota).Error; err != nil {
		return nil, err
	}
	now := time.Now().In(time.FixedZone("UTC+8", 8*60*60))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	days := [3]int{0, -6, -29}
	for i, period := range []*SubsiteOverviewPeriod{&result.Today, &result.Last7Days, &result.Last30Days} {
		period.Start, period.End = today.AddDate(0, 0, days[i]).Unix(), now.Unix()
		if err := db.Model(&TopUp{}).Where("site_id = ? AND status = ? AND complete_time BETWEEN ? AND ?", siteID, common.TopUpStatusSuccess, period.Start, period.End).
			Select("COALESCE(SUM(paid_minor), 0)").Scan(&period.RechargeMinor).Error; err != nil {
			return nil, err
		}
		var usage struct {
			Requests     int64
			ChargedQuota int64
		}
		if err := subsiteWalletHoldsWithCorrections(db, siteID).Where("h.status = ? AND h.finished_at BETWEEN ? AND ?", "settled", period.Start, period.End).
			Select("COUNT(*) AS requests, COALESCE(SUM(COALESCE(c.remaining_quota, h.quota)), 0) AS charged_quota").Scan(&usage).Error; err != nil {
			return nil, err
		}
		period.Requests, period.ChargedQuota = usage.Requests, usage.ChargedQuota
		if err := LOG_DB.WithContext(ctx).Model(&Log{}).Where("site_id = ? AND type = ? AND created_at BETWEEN ? AND ?", siteID, LogTypeConsume, period.Start, period.End).
			Select("COALESCE(SUM(prompt_tokens), 0) + COALESCE(SUM(completion_tokens), 0)").Scan(&period.Tokens).Error; err != nil {
			return nil, err
		}
	}
	return &result, nil
}
