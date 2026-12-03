package model

import (
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// 日志库可独立部署。待结算日志的最新实收金额由主库账本提供。
func refreshSubsiteLogSettlements(logs []*Log) error {
	references := make([]string, 0)
	for _, log := range logs {
		if log.SiteID > 0 && log.Type == LogTypeConsume && log.RequestId != "" &&
			strings.Contains(log.Other, `"billing_pending":true`) {
			references = append(references, log.RequestId)
		}
	}
	if len(references) == 0 {
		return nil
	}
	var holds []SubsiteWalletHold
	if err := DB.Select("site_id", "user_id", "reference", "quota", "pending_settlement").
		Where("reference IN ? AND status = ? AND task_id = 0 AND pending_settlement <> ''", references, "settled").Find(&holds).Error; err != nil {
		return err
	}
	type settlement struct {
		siteID, userID, actual, expected int
	}
	settled := make(map[string]settlement, len(holds))
	for _, hold := range holds {
		var pending SubsiteUsageSettlement
		if err := common.UnmarshalJsonStr(hold.PendingSettlement, &pending); err != nil {
			return err
		}
		settled[hold.Reference] = settlement{siteID: hold.SiteID, userID: hold.UserID, actual: hold.Quota, expected: pending.Quota}
	}
	subscriptionReferences := make([]string, 0, len(references))
	for _, reference := range references {
		if _, ok := settled[reference]; !ok {
			subscriptionReferences = append(subscriptionReferences, reference)
		}
	}
	if len(subscriptionReferences) > 0 {
		var resolutions []SubsiteSubscriptionSettlementResolution
		if err := DB.Select("site_id", "user_id", "request_id", "expected_quota", "actual_quota").
			Where("request_id IN ? AND user_id > 0", subscriptionReferences).Find(&resolutions).Error; err != nil {
			return err
		}
		for _, resolution := range resolutions {
			if resolution.ExpectedQuota < 0 || resolution.ExpectedQuota > common.MaxQuota || resolution.ActualQuota < 0 || resolution.ActualQuota > resolution.ExpectedQuota {
				return ErrSubsiteFinanceConflict
			}
			settled[resolution.RequestID] = settlement{
				siteID: resolution.SiteID, userID: resolution.UserID, actual: int(resolution.ActualQuota), expected: int(resolution.ExpectedQuota),
			}
		}
		legacyReferences := make([]string, 0, len(subscriptionReferences))
		for _, reference := range subscriptionReferences {
			if _, ok := settled[reference]; !ok {
				legacyReferences = append(legacyReferences, reference)
			}
		}
		if len(legacyReferences) > 0 {
			var legacy []SubsiteSubscriptionSettlementResolution
			records := DB.NamingStrategy.TableName("SubscriptionPreConsumeRecord")
			plans := DB.NamingStrategy.TableName("UserSubscription")
			resolutionTable := DB.NamingStrategy.TableName("SubsiteSubscriptionSettlementResolution")
			if err := DB.Table(resolutionTable+" AS w").
				Select("w.site_id, r.user_id, w.request_id, r.final_quota AS expected_quota, CASE WHEN w.action = 'waive' THEN r.pre_consumed ELSE r.final_quota END AS actual_quota").
				Joins("JOIN "+records+" AS r ON r.id = w.id AND r.request_id = w.request_id").
				Joins("JOIN "+plans+" AS s ON s.id = r.user_subscription_id AND s.site_id = w.site_id AND s.user_id = r.user_id").
				Where("w.request_id IN ? AND w.user_id = 0 AND r.status = ?", legacyReferences, "settled").
				Scan(&legacy).Error; err != nil {
				return err
			}
			for _, resolution := range legacy {
				if resolution.ExpectedQuota < 0 || resolution.ExpectedQuota > common.MaxQuota || resolution.ActualQuota < 0 || resolution.ActualQuota > resolution.ExpectedQuota {
					return ErrSubsiteFinanceConflict
				}
				settled[resolution.RequestID] = settlement{
					siteID: resolution.SiteID, userID: resolution.UserID, actual: int(resolution.ActualQuota), expected: int(resolution.ExpectedQuota),
				}
			}
		}
	}
	for _, log := range logs {
		charge, ok := settled[log.RequestId]
		if !ok || log.SiteID != charge.siteID || log.UserId != charge.userID || log.Type != LogTypeConsume {
			continue
		}
		var other map[string]json.RawMessage
		if err := common.UnmarshalJsonStr(log.Other, &other); err != nil || string(other["billing_pending"]) != "true" {
			continue
		}
		delete(other, "billing_pending")
		delete(other, "subsite_pending_quota")
		delete(other, "subsite_reserved_quota")
		if string(other["billing_source"]) == `"subscription"` {
			other["subscription_consumed"], _ = common.Marshal(charge.actual)
		}
		other["subsite_expected_quota"], _ = common.Marshal(charge.expected)
		if charge.expected > charge.actual {
			other["subsite_waived_quota"], _ = common.Marshal(charge.expected - charge.actual)
		}
		data, err := common.Marshal(other)
		if err != nil {
			return err
		}
		log.Other, log.Quota = string(data), charge.actual
	}
	return nil
}
