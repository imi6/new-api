package model

import (
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteReferralRequirements struct {
	DownstreamMinimum int      `json:"downstream_minimum"`
	UpstreamMinimum   int      `json:"upstream_minimum"`
	RebateGroups      []string `json:"rebate_groups"`
}

func subsiteReferralRequirements() SubsiteReferralRequirements {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return SubsiteReferralRequirements{
		DownstreamMinimum: max(0, common.AffiliateRebateDownstreamQuota),
		UpstreamMinimum:   max(0, common.AffiliateRebateUpstreamQuota),
		RebateGroups:      rebateGroupsFromSetting(common.AffiliateRebateGroups),
	}
}

// subsiteReferralPaidConsumption 按个人实付批次统计已完成的消费，近七天按消费完成日期计算。
func subsiteReferralPaidConsumption(tx *gorm.DB, siteID, userID int, windowStart, now int64) (total, recent int, err error) {
	if siteID <= 0 || userID <= 0 {
		return 0, 0, ErrSubsiteInvalidFinance
	}
	var batches []struct {
		NetUnits     int64
		NetLossUnits int64
		Quota        int64
		RecentQuota  int64
	}
	holdTable := tx.NamingStrategy.TableName("SubsiteWalletHold")
	allocationTable := tx.NamingStrategy.TableName("SubsiteWalletAllocation")
	batchTable := tx.NamingStrategy.TableName("SubsiteRechargeBatch")
	err = tx.Table(holdTable+" AS h").
		Select(`b.net_units, b.net_loss_units, SUM(a.consumed - a.reversed_quota) AS quota,
			SUM(CASE WHEN h.finished_at >= ? THEN a.consumed - a.reversed_quota ELSE 0 END) AS recent_quota`, windowStart).
		Joins("JOIN "+allocationTable+" AS a ON a.hold_id = h.id").
		Joins("JOIN "+batchTable+" AS b ON b.id = a.batch_id AND b.site_id = h.site_id AND b.user_id = h.user_id").
		Where("h.site_id = ? AND h.user_id = ? AND h.team_id = 0 AND h.status = ? AND h.finished_at > 0 AND h.finished_at <= ?", siteID, userID, "settled", now).
		Where("a.consumed > a.reversed_quota AND b.source = ? AND b.cleared_at > 0 AND b.cleared_at <= ? AND b.disputed_at = 0", "payment", now).
		Group("b.id, b.net_units, b.net_loss_units").Scan(&batches).Error
	if err != nil {
		return 0, 0, err
	}
	for _, batch := range batches {
		if !validSubsiteMoney(batch.NetUnits) || batch.NetLossUnits < 0 || batch.NetLossUnits > batch.NetUnits ||
			batch.Quota < 0 || batch.Quota > common.MaxWalletQuota || batch.RecentQuota < 0 || batch.RecentQuota > batch.Quota {
			return 0, 0, ErrSubsiteFinanceConflict
		}
		if batch.NetUnits == 0 {
			continue
		}
		netUnits := batch.NetUnits - batch.NetLossUnits
		paidQuota := subsiteProportion(batch.Quota, netUnits, batch.NetUnits)
		recentPaidQuota := subsiteProportion(batch.RecentQuota, netUnits, batch.NetUnits)
		// 账户历史累计可超过余额上限，返利资格计算只需保留上限内的数值。
		total += int(min(paidQuota, int64(common.MaxWalletQuota-total)))
		recent += int(min(recentPaidQuota, int64(common.MaxWalletQuota-recent)))
	}
	return total, recent, nil
}

// subsiteReferralWeeklyAllowance 统计当期已发放的原金额，退款冲回额度不会恢复当期发放空间。
func subsiteReferralWeeklyAllowance(tx *gorm.DB, siteID, userID, rateBPS, recentPaid int, windowStart, now int64) (int, error) {
	if siteID <= 0 || userID <= 0 || rateBPS < 0 || rateBPS > maxSubsiteReferralRateBPS || recentPaid < 0 || recentPaid > common.MaxWalletQuota {
		return 0, ErrSubsiteInvalidFinance
	}
	limit := subsiteProportion(int64(recentPaid), int64(rateBPS), 10000)
	if limit == 0 {
		return 0, nil
	}
	var granted int64
	err := tx.Model(&SubsiteInvitationRebate{}).
		Where("site_id = ? AND inviter_id = ? AND finished_at > 0 AND finished_at >= ? AND finished_at <= ?", siteID, userID, windowStart, now).
		Select("COALESCE(SUM(grant_quota), 0)").Scan(&granted).Error
	if err != nil {
		return 0, err
	}
	if granted < 0 {
		return 0, ErrSubsiteFinanceConflict
	}
	return int(max(0, limit-granted)), nil
}
