package model

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// SubsiteTaskSubmission 保留发往上游的任务提交意图和已收到的回执。
// 空回执代表接单结果未知，只保留给财务复核。
type SubsiteTaskSubmission struct {
	ID         int64  `gorm:"primaryKey"`
	SiteID     int    `gorm:"not null;index:idx_subsite_task_submission_reference"`
	UserID     int    `gorm:"not null"`
	ChannelID  int    `gorm:"not null"`
	TaskID     string `gorm:"size:64;not null;uniqueIndex"`
	Reference  string `gorm:"size:64;not null;index:idx_subsite_task_submission_reference"`
	ReceivedAt int64  `gorm:"not null;index"`
	Receipt    []byte
	CreatedAt  int64
}

type subsiteTaskReceipt struct {
	Task              Task
	PrivateData       TaskPrivateData
	SettlementPending bool
	ResultExpiresAt   int64
	KeyDigest         [sha256.Size]byte
}

func BeginSubsiteTaskSubmission(ctx context.Context, siteID, userID, channelID int, taskID, reference string) (int64, error) {
	if siteID <= 0 || userID <= 0 || channelID <= 0 || taskID == "" || len(taskID) > 64 || !validSubsiteFinancialReference(reference) {
		return 0, ErrSubsiteInvalidFinance
	}
	submission := SubsiteTaskSubmission{
		SiteID: siteID, UserID: userID, ChannelID: channelID, TaskID: taskID, Reference: reference,
	}
	err := DB.WithContext(ctx).Create(&submission).Error
	return submission.ID, err
}

func DiscardRejectedSubsiteTaskSubmission(ctx context.Context, id int64) error {
	return DB.WithContext(ctx).Where("id = ? AND received_at = 0", id).Delete(&SubsiteTaskSubmission{}).Error
}

func GetSubsiteTaskSubmission(ctx context.Context, siteID, userID int, taskID string) (*SubsiteTaskSubmission, error) {
	if siteID <= 0 {
		return nil, nil
	}
	var submission SubsiteTaskSubmission
	err := DB.WithContext(ctx).Select("task_id", "created_at", "received_at").
		Where("site_id = ? AND user_id = ? AND task_id = ?", siteID, userID, taskID).Take(&submission).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &submission, err
}

func SaveSubsiteTaskReceipt(ctx context.Context, id int64, task *Task) error {
	bc := task.PrivateData.BillingContext
	if bc == nil || bc.SubsiteReference == "" {
		return ErrSubsiteInvalidFinance
	}
	receipt := subsiteTaskReceipt{Task: *task, PrivateData: task.PrivateData, SettlementPending: task.SubsiteSettlementPending, ResultExpiresAt: task.SubsiteResultExpiresAt}
	if report := receipt.PrivateData.RequestPlugins; report != nil {
		reportCopy := *report
		reportCopy.Request = nil
		reportCopy.Media = nil
		receipt.PrivateData.RequestPlugins = &reportCopy
	}
	if receipt.PrivateData.Key != "" {
		receipt.KeyDigest = sha256.Sum256([]byte(receipt.PrivateData.Key))
		receipt.PrivateData.Key = ""
	}
	var parts []byte
	if task.SubsiteResultExpiresAt < 0 && len(task.Data)+len(task.PrivateData.ResultURL) > subsiteTaskResultChunkSize {
		var err error
		parts, err = common.Marshal(subsiteTaskResultPayload{Data: task.Data, URL: task.PrivateData.ResultURL})
		if err != nil {
			return err
		}
		receipt.Task.Data = nil
		receipt.PrivateData.ResultURL = ""
		receipt.PrivateData.ChunkedResult = true
	}
	payload, err := common.Marshal(receipt)
	if err != nil {
		return err
	}
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if task.PrivateData.BillingSource == SubsiteWalletBillingSource {
			var hold SubsiteWalletHold
			if err := lockForUpdate(tx).Select("id", "status", "task_id", "pending_settlement").
				Where("site_id = ? AND user_id = ? AND reference = ?", task.SiteID, task.UserId, bc.SubsiteReference).Take(&hold).Error; err != nil {
				return err
			}
			if hold.Status != "held" || hold.TaskID != 0 || hold.PendingSettlement != "" {
				return ErrSubsiteFinanceConflict
			}
		}
		result := tx.Model(&SubsiteTaskSubmission{}).
			Where("id = ? AND site_id = ? AND user_id = ? AND channel_id = ? AND task_id = ? AND reference = ? AND received_at = 0",
				id, task.SiteID, task.UserId, task.ChannelId, task.TaskID, bc.SubsiteReference).
			Updates(map[string]any{"received_at": common.GetTimestamp(), "receipt": payload})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSubsiteFinanceConflict
		}
		for part, offset := 0, 0; offset < len(parts); part, offset = part+1, offset+subsiteTaskResultChunkSize {
			end := min(len(parts), offset+subsiteTaskResultChunkSize)
			chunk := SubsiteTaskResultChunk{TaskID: task.TaskID, Part: part, Data: parts[offset:end]}
			if err := tx.Create(&chunk).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

// RecoverSubsiteTaskReceipt 原子创建任务和关联资金预扣，支持提交请求与后台同时恢复。
func RecoverSubsiteTaskReceipt(ctx context.Context, id int64, liveTask *Task) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var submission SubsiteTaskSubmission
		err := lockForUpdate(tx).Where("id = ? AND received_at > 0", id).Take(&submission).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if liveTask == nil {
				return nil
			}
			return tx.Select("id", "created_at", "updated_at").
				Where("site_id = ? AND user_id = ? AND task_id = ?", liveTask.SiteID, liveTask.UserId, liveTask.TaskID).
				Take(liveTask).Error
		}
		if err != nil {
			return err
		}
		var receipt subsiteTaskReceipt
		if err := common.Unmarshal(submission.Receipt, &receipt); err != nil {
			return err
		}
		task := &receipt.Task
		task.SiteID = submission.SiteID
		task.PrivateData = receipt.PrivateData
		task.SubsiteSettlementPending = receipt.SettlementPending
		task.SubsiteResultExpiresAt = receipt.ResultExpiresAt
		if task.TaskID != submission.TaskID || task.UserId != submission.UserID || task.ChannelId != submission.ChannelID ||
			task.PrivateData.BillingContext == nil || task.PrivateData.BillingContext.SubsiteReference != submission.Reference {
			return ErrSubsiteFinanceConflict
		}
		if liveTask != nil {
			task.PrivateData.Key = liveTask.PrivateData.Key
			task.PrivateData.RequestPlugins = liveTask.PrivateData.RequestPlugins
		} else if receipt.KeyDigest != ([sha256.Size]byte{}) {
			var channel Channel
			if err := tx.Select("id", "key", "channel_info").Take(&channel, task.ChannelId).Error; err != nil {
				return err
			}
			keys := []string{channel.Key}
			if channel.ChannelInfo.IsMultiKey {
				keys = channel.GetKeys()
			}
			for _, key := range keys {
				if sha256.Sum256([]byte(key)) == receipt.KeyDigest {
					task.PrivateData.Key = key
					break
				}
			}
			if task.PrivateData.Key == "" {
				return ErrSubsiteFinanceConflict
			}
		}
		if err := task.insertWithTx(tx); err != nil {
			return err
		}
		if err := tx.Delete(&submission).Error; err != nil {
			return err
		}
		if liveTask != nil {
			liveTask.ID, liveTask.CreatedAt, liveTask.UpdatedAt = task.ID, task.CreatedAt, task.UpdatedAt
		}
		return nil
	})
}

func RecoverSubsiteTaskReceipts(ctx context.Context) error {
	var afterID int64
	var failures []error
	for {
		var ids []int64
		err := DB.WithContext(ctx).Model(&SubsiteTaskSubmission{}).
			Where("id > ? AND received_at > 0", afterID).Order("id ASC").Limit(100).Pluck("id", &ids).Error
		if err != nil || len(ids) == 0 {
			return errors.Join(append(failures, err)...)
		}
		for _, id := range ids {
			afterID = id
			if err := RecoverSubsiteTaskReceipt(ctx, id, nil); err != nil {
				failures = append(failures, err)
			}
		}
	}
}
