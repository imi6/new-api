package model

import (
	"context"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const subsiteCodeLogPrefix = "subsite-code-"

// 发码支出归属发码时的主站站长账户。直接读已提交的批次，可同时查到历史流水和新流水。
func subsiteCodeUsageQuery(ctx context.Context, userID int, filter LogFilter) (*gorm.DB, error) {
	if filter.Type != LogTypeUnknown && filter.Type != LogTypeConsume && filter.Type != LogTypeSubsiteCodeIssuance ||
		filter.SiteID != nil && *filter.SiteID != 0 || filter.TokenName != "" || filter.Channel != 0 ||
		filter.ModelName != "" || filter.Group != "" || filter.UpstreamRequestId != "" {
		return nil, nil
	}
	var batchID int64
	if filter.RequestId != "" {
		id, found := strings.CutPrefix(filter.RequestId, subsiteCodeLogPrefix)
		n, err := strconv.ParseInt(id, 10, 64)
		if !found || err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
			return nil, nil
		}
		batchID = n
	}
	db := DB.WithContext(ctx)
	query := db.Table(db.NamingStrategy.TableName("SubsiteOperatingCredit")+" AS op").
		Where("op.user_id = 0 AND op.source IN ?", []string{"platform", "commission"})
	if userID != 0 {
		query = query.Where("op.owner_id = ?", userID)
	}
	if batchID != 0 {
		query = query.Where("op.id = ?", batchID)
	}
	if filter.StartTimestamp != 0 {
		query = query.Where("op.created_at >= ?", filter.StartTimestamp)
	}
	if filter.EndTimestamp != 0 {
		query = query.Where("op.created_at <= ?", filter.EndTimestamp)
	}
	if filter.Username != "" {
		owners := db.Unscoped().Model(&User{}).Select("id")
		if strings.Contains(filter.Username, "%") {
			pattern, err := sanitizeLikePattern(filter.Username)
			if err != nil {
				return nil, err
			}
			owners = owners.Where("username LIKE ? ESCAPE '!'", pattern)
		} else {
			owners = owners.Where("username = ?", filter.Username)
		}
		query = query.Where("op.owner_id IN (?)", owners)
	}
	return query.Session(&gorm.Session{}), nil
}

func readSubsiteCodeUsageLogs(query *gorm.DB, offset, limit int) ([]*Log, error) {
	var batches []struct {
		ID, CreatedAt                 int64
		SiteID, OwnerID, Count, Quota int
		Source, Username              string
		CommissionUnits               *int64
	}
	err := query.Session(&gorm.Session{}).
		Select("op.id, op.created_at, op.site_id, op.owner_id, op.count, op.quota, op.source, u.username, funding.amount_units AS commission_units").
		Joins("LEFT JOIN "+query.NamingStrategy.TableName("User")+" AS u ON u.id = op.owner_id").
		Joins("LEFT JOIN "+query.NamingStrategy.TableName("SubsiteCommissionTransfer")+" AS funding ON funding.id = op.transfer_id AND funding.site_id = op.site_id AND funding.owner_id = op.owner_id AND funding.purpose = ?", "operating").
		Order("op.created_at DESC, op.id DESC").Offset(offset).Limit(limit).Scan(&batches).Error
	if err != nil {
		return nil, err
	}
	logs := make([]*Log, 0, len(batches))
	for _, batch := range batches {
		if batch.Quota <= 0 || batch.Count <= 0 || batch.Quota > common.MaxWalletQuota/batch.Count {
			return nil, ErrSubsiteInvalidFinance
		}
		fields := map[string]any{
			"site_id": batch.SiteID, "batch_id": batch.ID, "count": batch.Count,
			"unit_quota": batch.Quota, "source": batch.Source,
		}
		if batch.Source == "commission" && batch.CommissionUnits != nil {
			fields["commission_units"] = *batch.CommissionUnits
		}
		other := NewLogOther()
		other.SetPublic("subsite_code_issuance", fields)
		logs = append(logs, &Log{
			Id: -int(batch.ID), Type: LogTypeSubsiteCodeIssuance, UserId: batch.OwnerID, Username: batch.Username,
			CreatedAt: batch.CreatedAt, Quota: batch.Quota * batch.Count, Content: "Subsite code issuance",
			RequestId: subsiteCodeLogPrefix + strconv.FormatInt(batch.ID, 10), Other: other.JSONString(),
		})
	}
	return logs, nil
}
