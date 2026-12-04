package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// usageLogPage 从日志库和发码账本取同一页。userID 为 0 时使用管理员范围。
func usageLogPage(filter LogFilter, userID, offset, limit int) ([]*Log, int64, error) {
	batches, err := subsiteCodeUsageQuery(context.Background(), userID, filter)
	if err != nil {
		return nil, 0, err
	}
	var batchCount int64
	if batches != nil {
		if err := batches.Session(&gorm.Session{}).Count(&batchCount).Error; err != nil {
			return nil, 0, err
		}
	}
	offset = max(offset, 0)
	if filter.Type == LogTypeSubsiteCodeIssuance {
		if int64(offset) >= batchCount || limit <= 0 {
			return []*Log{}, batchCount, nil
		}
		rows, err := readSubsiteCodeUsageLogs(batches, offset, limit)
		return rows, batchCount, err
	}

	native := LOG_DB.Model(&Log{})
	if userID > 0 {
		native = native.Where("logs.user_id = ?", userID)
	}
	native, err = filter.apply(native)
	if err != nil {
		return nil, 0, err
	}
	count := native.Session(&gorm.Session{})
	if userID > 0 {
		count = count.Limit(logSearchCountLimit)
	}
	var nativeCount int64
	if err := count.Count(&nativeCount).Error; err != nil {
		return nil, 0, err
	}
	total := nativeCount + batchCount
	if int64(offset) >= total || limit <= 0 {
		return []*Log{}, total, nil
	}
	if nativeCount == 0 {
		rows, err := readSubsiteCodeUsageLogs(batches, offset, limit)
		return rows, total, err
	}
	order := "logs.created_at DESC, logs.id DESC"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	} else if batchCount == 0 && userID > 0 {
		order = "logs.id DESC"
	}
	native = native.Order(order)
	batchOffset := 0
	if batchCount > 0 && offset > 0 {
		batchOffset, err = skippedSubsiteCodeBatches(native, batches, nativeCount, batchCount, offset)
		if err != nil {
			return nil, 0, err
		}
	}
	var logs []*Log
	if err := native.Session(&gorm.Session{}).Offset(offset - batchOffset).Limit(limit).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	if int64(batchOffset) >= batchCount {
		return logs, total, nil
	}
	issued, err := readSubsiteCodeUsageLogs(batches, batchOffset, limit)
	if err != nil {
		return nil, 0, err
	}
	size := min(limit, len(logs)+len(issued))
	rows := make([]*Log, 0, size)
	for range size {
		// 同秒先放原生日志，两侧各自维持数据库的稳定次序。
		if len(issued) == 0 || len(logs) > 0 && logs[0].CreatedAt >= issued[0].CreatedAt {
			rows = append(rows, logs[0])
			logs = logs[1:]
		} else {
			rows = append(rows, issued[0])
			issued = issued[1:]
		}
	}
	return rows, total, nil
}

// skippedSubsiteCodeBatches 求合并结果前 offset 条中有多少条发码记录。
// 二分只取边界记录，深页无需从头读取两库所有明细。
func skippedSubsiteCodeBatches(native, batches *gorm.DB, nativeCount, batchCount int64, offset int) (int, error) {
	low := int(max(0, int64(offset)-nativeCount))
	high := int(min(int64(offset), batchCount))
	for low < high {
		index := low + (high-low)/2
		var batchTime []int64
		if err := batches.Session(&gorm.Session{}).Order("op.created_at DESC, op.id DESC").Offset(index).Limit(1).Pluck("op.created_at", &batchTime).Error; err != nil {
			return 0, err
		}
		if len(batchTime) == 0 {
			high = index
			continue
		}
		var nativeTime []int64
		if err := native.Session(&gorm.Session{}).Offset(offset-index-1).Limit(1).Pluck("logs.created_at", &nativeTime).Error; err != nil {
			return 0, err
		}
		if len(nativeTime) == 0 || batchTime[0] > nativeTime[0] {
			low = index + 1
		} else {
			high = index
		}
	}
	return low, nil
}
