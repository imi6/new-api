package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// SubsiteTaskBillingLogDelivery 保留已结算任务待写入独立日志库的消费记录。
type SubsiteTaskBillingLogDelivery struct {
	TaskID     int64  `gorm:"primaryKey;autoIncrement:false"`
	Payload    string `gorm:"not null"`
	LeaseUntil int64  `gorm:"not null;default:0"`
}

func (t *Task) recordSubsiteTaskBillingLogTx(tx *gorm.DB, chargedQuota int, other *LogOther) error {
	if other == nil {
		other = NewLogOther()
		other.SetPublic("is_task", true)
		other.SetPublic("task_id", t.TaskID)
	}
	if chargedQuota < t.Quota {
		other.SetPublic("subsite_expected_quota", t.Quota)
		other.SetPublic("subsite_waived_quota", t.Quota-chargedQuota)
	}
	modelName := t.Properties.OriginModelName
	if bc := t.PrivateData.BillingContext; bc != nil && bc.OriginModelName != "" {
		modelName = bc.OriginModelName
	}
	log := Log{
		UserId: t.UserId, SiteID: t.SiteID, ChannelId: t.ChannelId, TokenId: t.PrivateData.TokenId,
		Type: LogTypeConsume, CreatedAt: common.GetTimestamp(), ModelName: modelName, Quota: chargedQuota,
		Group: t.Group, RequestId: common.NewRequestId(), Other: other.JSONString(),
	}
	if err := tx.Model(&User{}).Where("id = ?", log.UserId).Select("username").Find(&log.Username).Error; err != nil {
		return err
	}
	if log.TokenId > 0 {
		if err := tx.Model(&Token{}).Where("id = ?", log.TokenId).Select("name").Find(&log.TokenName).Error; err != nil {
			return err
		}
	}
	if common.DataExportEnabled {
		nodeName := t.PrivateData.NodeName
		if nodeName == "" {
			nodeName = common.NodeName
		}
		quotaData := hourlyQuotaData(QuotaDataLogParams{
			SiteID: log.SiteID, UserID: log.UserId, Username: log.Username, ModelName: log.ModelName,
			Quota: log.Quota, CreatedAt: log.CreatedAt, UseGroup: log.Group, TokenID: log.TokenId,
			ChannelID: log.ChannelId, NodeName: nodeName,
		})
		if err := persistHourlyQuotaData(tx, quotaData); err != nil {
			return err
		}
	}
	if LOG_DB == DB {
		return tx.Create(&log).Error
	}
	payload, err := common.Marshal(&log)
	if err != nil {
		return err
	}
	return tx.Create(&SubsiteTaskBillingLogDelivery{TaskID: t.ID, Payload: string(payload)}).Error
}

func RetrySubsiteTaskBillingLogs(ctx context.Context) error {
	var afterID int64
	var failures []error
	for {
		var deliveries []SubsiteTaskBillingLogDelivery
		now := getDBTimestamp(DB.WithContext(ctx))
		err := DB.WithContext(ctx).Where("task_id > ? AND lease_until <= ?", afterID, now).Order("task_id ASC").Limit(100).Find(&deliveries).Error
		if err != nil || len(deliveries) == 0 {
			return errors.Join(append(failures, err)...)
		}
		for _, delivery := range deliveries {
			afterID = delivery.TaskID
			if err := delivery.writeLog(ctx); err != nil {
				failures = append(failures, fmt.Errorf("分站任务 %d 消费日志写入失败: %w", delivery.TaskID, err))
			}
		}
	}
}

func (delivery SubsiteTaskBillingLogDelivery) writeLog(ctx context.Context) error {
	var log Log
	if err := common.UnmarshalJsonStr(delivery.Payload, &log); err != nil {
		return err
	}
	// 先认领再写日志，避免两个数据库连接实际上共用同一个 SQLite 文件时阻塞。
	now := getDBTimestamp(DB.WithContext(ctx))
	until := now + 30
	result := DB.WithContext(ctx).Model(&delivery).Where("lease_until <= ?", now).UpdateColumn("lease_until", until)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	logCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	logDB := LOG_DB.WithContext(logCtx)
	// 日志库已写入但主库确认失败时，按持久化的请求号恢复投递。
	var existing int64
	if err := logDB.Model(&Log{}).Where("request_id = ? AND site_id = ? AND user_id = ? AND type = ?",
		log.RequestId, log.SiteID, log.UserId, log.Type).Count(&existing).Error; err != nil {
		return err
	}
	if existing == 0 {
		if err := logDB.Create(&log).Error; err != nil {
			return err
		}
	}
	return DB.WithContext(ctx).Where("lease_until = ?", until).Delete(&delivery).Error
}
