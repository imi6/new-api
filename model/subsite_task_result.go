package model

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const subsiteTaskResultChunkSize = 1 << 20

type SubsiteTaskResultChunk struct {
	TaskID string `gorm:"size:64;primaryKey"`
	Part   int    `gorm:"primaryKey;autoIncrement:false"`
	Data   []byte `gorm:"not null"`
}

type subsiteTaskResultPayload struct {
	Data json.RawMessage
	URL  string
}

// LoadSubsiteTaskResult 保持读取权限和结算门禁，只有显式查取成果时才加载大图。
func (t *Task) LoadSubsiteTaskResult(ctx context.Context) error {
	if !t.PrivateData.ChunkedResult || len(t.Data) > 0 || !t.ResultRetrievable() {
		return nil
	}
	var chunks []SubsiteTaskResultChunk
	if err := DB.WithContext(ctx).Where("task_id = ?", t.TaskID).Order("part ASC").Find(&chunks).Error; err != nil {
		return err
	}
	size := 0
	for i, chunk := range chunks {
		if chunk.Part != i {
			return ErrSubsiteFinanceConflict
		}
		size += len(chunk.Data)
	}
	if size == 0 {
		return gorm.ErrRecordNotFound
	}
	data := make([]byte, 0, size)
	for _, chunk := range chunks {
		data = append(data, chunk.Data...)
	}
	var result subsiteTaskResultPayload
	if err := common.Unmarshal(data, &result); err != nil {
		return err
	}
	t.Data = result.Data
	t.PrivateData.ResultURL = result.URL
	return nil
}

func DeleteExpiredSubsiteTaskResults(ctx context.Context) error {
	now := common.GetTimestamp()
	var cursor int64
	var failures []error
	for {
		var tasks []Task
		err := DB.WithContext(ctx).Select("id", "task_id", "private_data").
			Where("id > ? AND subsite_result_expires_at > 0 AND subsite_result_expires_at <= ?", cursor, now).
			Order("id ASC").Limit(100).Find(&tasks).Error
		if err != nil || len(tasks) == 0 {
			return errors.Join(append(failures, err)...)
		}
		for _, task := range tasks {
			cursor = task.ID
			err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				task.PrivateData.ResultDiscarded = true
				task.PrivateData.ResultURL = ""
				if err := tx.Model(&task).Updates(map[string]any{
					"data": nil, "private_data": task.PrivateData, "subsite_result_expires_at": 0,
				}).Error; err != nil {
					return err
				}
				if task.PrivateData.ChunkedResult {
					return tx.Where("task_id = ?", task.TaskID).Delete(&SubsiteTaskResultChunk{}).Error
				}
				return nil
			})
			if err != nil {
				failures = append(failures, err)
			}
		}
	}
}
