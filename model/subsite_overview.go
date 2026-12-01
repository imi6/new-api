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

func GetOwnedSubsiteOverview(ctx context.Context, siteID, ownerID int) (*SubsiteOverview, error) {
	db := DB.WithContext(ctx)
	var site Subsite
	if err := db.Select("id").Where("owner_id = ?", ownerID).First(&site, siteID).Error; err != nil {
		return nil, err
	}
	common.OptionMapRWMutex.RLock()
	result := SubsiteOverview{TokenLogsEnabled: common.LogConsumeEnabled}
	common.OptionMapRWMutex.RUnlock()
	for _, entry := range []struct {
		query *gorm.DB
		count *int64
	}{
		{db.Model(&User{}).Where("home_site_id = ?", siteID), &result.Users},
		{db.Model(&SubsiteGroup{}).Where("site_id = ? AND enabled = ? AND authorized = ?", siteID, true, true), &result.EnabledGroups},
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
