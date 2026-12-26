package model

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type WelfareWheelPrizeRecord struct {
	WelfareWheelHistory
	RedemptionStatus string `json:"redemption_status"`
}

type WelfareWheelLedgerRow struct {
	ID               int64  `json:"id"`
	UserID           int    `json:"user_id"`
	DrawType         string `json:"draw_type"`
	PrizeName        string `json:"prize_name"`
	PrizeQuota       int    `json:"prize_quota"`
	Won              bool   `json:"won"`
	CreatedAt        int64  `json:"created_at"`
	RedemptionStatus string `json:"redemption_status"`
}

type WelfareWheelLedgerFilter struct {
	StartDate string `form:"start_date"`
	EndDate   string `form:"end_date"`
	UserID    int    `form:"user_id"`
	DrawType  string `form:"draw_type"`
	PrizeName string `form:"prize_name"`
}

type WelfareWheelLedger struct {
	Records      *common.PageInfo `json:"records" gorm:"-"`
	Participants int              `json:"participants"`
	Draws        int              `json:"draws"`
	Awarded      int              `json:"awarded"`
	Redeemed     int              `json:"redeemed"`
}

type welfareWheelRecordRow struct {
	WelfareWheelLedgerRow `gorm:"embedded"`
	RedemptionID          int
	CodeStatus            int
	CodeUsedUserID        int
	CodeExpiredTime       int64
	PlatformCode          string
	ExternalCode          string
}

func (row welfareWheelRecordRow) redemptionStatus(now int64) string {
	if !row.Won {
		return ""
	}
	if row.RedemptionID == 0 {
		return "external"
	}
	if row.CodeStatus == common.RedemptionCodeStatusUsed && row.CodeUsedUserID == row.UserID {
		return "redeemed"
	}
	if row.CodeStatus == common.RedemptionCodeStatusEnabled && (row.CodeExpiredTime == 0 || row.CodeExpiredTime >= now) {
		return "available"
	}
	return "unavailable"
}

const welfareWheelRecordColumns = `wheel_draw.id, wheel_draw.user_id, wheel_draw.draw_type,
	wheel_draw.prize_name, wheel_draw.prize_quota, wheel_draw.won, wheel_draw.created_at,
	wheel_draw.redemption_id, prize.status AS code_status, prize.used_user_id AS code_used_user_id, prize.expired_time AS code_expired_time`

func welfareWheelRecordsQuery(ctx context.Context) *gorm.DB {
	return DB.WithContext(ctx).Model(&WelfareWheelDraw{}).
		Table(DB.NamingStrategy.TableName("WelfareWheelDraw")+" AS wheel_draw").
		Joins(`LEFT JOIN ? AS prize ON prize.id = wheel_draw.redemption_id
			AND prize.reserved_user_id = wheel_draw.user_id AND prize.deleted_at IS NULL`,
			clause.Table{Name: DB.NamingStrategy.TableName("Redemption")})
}

func welfareMainAccount(ctx context.Context, userID, requestSiteID int) (bool, error) {
	if userID <= 0 || requestSiteID != 0 {
		return false, nil
	}
	var count int64
	err := DB.WithContext(ctx).Model(&User{}).Where("id = ? AND home_site_id = 0 AND status = ?", userID, common.UserStatusEnabled).Count(&count).Error
	return count == 1, err
}

func ListWelfareWheelPrizes(ctx context.Context, userID, requestSiteID int, page *common.PageInfo) error {
	allowed, err := welfareMainAccount(ctx, userID, requestSiteID)
	if err != nil {
		return err
	}
	if !allowed {
		return common.NewMessage("This activity is available to main-site accounts only")
	}
	query := welfareWheelRecordsQuery(ctx).Where("wheel_draw.user_id = ? AND wheel_draw.won = ?", userID, true)
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return err
	}
	var rows []welfareWheelRecordRow
	if err := query.Joins("LEFT JOIN ? AS external_prize ON external_prize.draw_id = wheel_draw.id",
		clause.Table{Name: DB.NamingStrategy.TableName("WelfareWheelManualCode")}).
		Select(welfareWheelRecordColumns + ", prize." + commonKeyCol + " AS platform_code, external_prize.code AS external_code").
		Order("wheel_draw.id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Scan(&rows).Error; err != nil {
		return err
	}
	now := common.GetTimestamp()
	items := make([]WelfareWheelPrizeRecord, 0, len(rows))
	for _, row := range rows {
		status := row.redemptionStatus(now)
		code := ""
		switch status {
		case "available":
			code = row.PlatformCode
		case "external":
			code = row.ExternalCode
			if code == "" {
				status = "unavailable"
			}
		}
		items = append(items, WelfareWheelPrizeRecord{
			WelfareWheelHistory: WelfareWheelHistory{ID: row.ID, DrawType: row.DrawType, PrizeName: row.PrizeName,
				PrizeQuota: row.PrizeQuota, RedemptionCode: code, Won: row.Won, CreatedAt: row.CreatedAt},
			RedemptionStatus: status,
		})
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	return nil
}

func RedeemWelfareWheelPrize(ctx context.Context, userID, requestSiteID int, drawID int64) (int, error) {
	allowed, err := welfareMainAccount(ctx, userID, requestSiteID)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, common.NewMessage("This activity is available to main-site accounts only")
	}
	var redemption Redemption
	err = DB.WithContext(ctx).Model(&Redemption{}).
		Table(DB.NamingStrategy.TableName("Redemption")+" AS wheel_code").
		Joins("JOIN ? AS wheel_draw ON wheel_draw.redemption_id = wheel_code.id AND wheel_draw.user_id = wheel_code.reserved_user_id",
			clause.Table{Name: DB.NamingStrategy.TableName("WelfareWheelDraw")}).
		Where("wheel_draw.id = ? AND wheel_draw.won = ? AND wheel_draw.user_id = ? AND wheel_code.is_gift = ?", drawID, true, userID, true).
		Take(&redemption).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, common.NewMessage("This prize cannot be redeemed here")
	}
	if err != nil {
		return 0, err
	}
	if redemption.Status == common.RedemptionCodeStatusUsed && redemption.UsedUserId == userID {
		return redemption.Quota, nil
	}
	// 复用钱包兑奖的额度、赠金和审计逻辑。兑换码状态转换保证只入账一次。
	quota, err := Redeem(redemption.Key, userID)
	if err != nil {
		var used Redemption
		if readErr := DB.WithContext(ctx).Select("id", "quota").
			Where("id = ? AND reserved_user_id = ? AND used_user_id = ? AND status = ?", redemption.Id, userID, userID, common.RedemptionCodeStatusUsed).
			Take(&used).Error; readErr == nil {
			return used.Quota, nil
		}
		return 0, common.NewMessage("This prize cannot be redeemed here")
	}
	return quota, nil
}

func ListWelfareWheelDraws(ctx context.Context, filter WelfareWheelLedgerFilter, page *common.PageInfo) (*WelfareWheelLedger, error) {
	filter.PrizeName = strings.TrimSpace(filter.PrizeName)
	if filter.UserID < 0 || utf8.RuneCountInString(filter.PrizeName) > 191 {
		return nil, common.NewMessage("Invalid parameters")
	}
	for _, date := range []string{filter.StartDate, filter.EndDate} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return nil, common.NewMessage("Invalid parameters")
			}
		}
	}
	if filter.StartDate != "" && filter.EndDate != "" && filter.StartDate > filter.EndDate {
		return nil, common.NewMessage("Invalid parameters")
	}
	switch filter.DrawType {
	case "", welfareWheelDrawDaily, welfareWheelDrawInvite, welfareWheelDrawTask, welfareWheelDrawSeasonal:
	default:
		return nil, common.NewMessage("Invalid parameters")
	}
	query := welfareWheelRecordsQuery(ctx)
	if filter.StartDate != "" {
		query = query.Where("wheel_draw.business_date >= ?", filter.StartDate)
	}
	if filter.EndDate != "" {
		query = query.Where("wheel_draw.business_date <= ?", filter.EndDate)
	}
	if filter.UserID > 0 {
		query = query.Where("wheel_draw.user_id = ?", filter.UserID)
	}
	if filter.DrawType != "" {
		query = query.Where("wheel_draw.draw_type = ?", filter.DrawType)
	}
	if filter.PrizeName != "" {
		query = query.Where("wheel_draw.prize_name = ?", filter.PrizeName)
	}
	ledger := &WelfareWheelLedger{}
	if err := query.Session(&gorm.Session{}).Select(`COUNT(DISTINCT wheel_draw.user_id) AS participants, COUNT(*) AS draws,
		COALESCE(SUM(CASE WHEN wheel_draw.won = ? THEN 1 ELSE 0 END), 0) AS awarded,
		COALESCE(SUM(CASE WHEN wheel_draw.won = ? AND prize.status = ? AND prize.used_user_id = wheel_draw.user_id THEN 1 ELSE 0 END), 0) AS redeemed`,
		true, true, common.RedemptionCodeStatusUsed).
		Scan(ledger).Error; err != nil {
		return nil, err
	}
	var rows []welfareWheelRecordRow
	if err := query.Select(welfareWheelRecordColumns).Order("wheel_draw.id DESC").
		Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Scan(&rows).Error; err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	items := make([]WelfareWheelLedgerRow, 0, len(rows))
	for _, row := range rows {
		row.WelfareWheelLedgerRow.RedemptionStatus = row.redemptionStatus(now)
		items = append(items, row.WelfareWheelLedgerRow)
	}
	page.SetTotal(ledger.Draws)
	page.SetItems(items)
	ledger.Records = page
	return ledger, nil
}
