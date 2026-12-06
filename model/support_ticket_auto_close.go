package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

const SystemTaskTypeSupportTicketAutoClose = "support_ticket_auto_close"

const supportTicketAutoCloseBatchSize = 100

// AutoCloseSupportTickets 关闭等待用户回复满 48 小时的工单。
// 客服再次回复或手动设为待回复时，工单更新时间会重新开始计时。
func AutoCloseSupportTickets(ctx context.Context, now time.Time) (int64, error) {
	deadline := now.Add(-48 * time.Hour).Unix()
	var closed int64
	for afterID := 0; ; {
		var ids []int
		if err := DB.WithContext(ctx).Model(&SupportTicket{}).
			Where("id > ? AND status = ? AND updated_at > 0 AND updated_at <= ?", afterID, SupportTicketWaitingUser, deadline).
			Order("id ASC").Limit(supportTicketAutoCloseBatchSize).Pluck("id", &ids).Error; err != nil {
			return closed, err
		}
		if len(ids) == 0 {
			return closed, nil
		}

		// 写入时重新检查状态和时间，保留选取工单后提交的回复或状态变更。
		result := DB.WithContext(ctx).Model(&SupportTicket{}).
			Where("id IN ? AND status = ? AND updated_at > 0 AND updated_at <= ?", ids, SupportTicketWaitingUser, deadline).
			Updates(map[string]any{"status": SupportTicketClosed, "updated_at": now.Unix(), "version": gorm.Expr("version + 1")})
		if result.Error != nil {
			return closed, result.Error
		}
		closed += result.RowsAffected
		if len(ids) < supportTicketAutoCloseBatchSize {
			return closed, nil
		}
		afterID = ids[len(ids)-1]
	}
}
