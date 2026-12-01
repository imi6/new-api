package model

import (
	"context"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteTeamUsage struct {
	ID         int64  `json:"id"`
	UserID     int    `json:"user_id"`
	GroupName  string `json:"group_name"`
	Quota      int    `json:"quota"`
	FinishedAt int64  `json:"finished_at"`
}

func subsiteWalletHoldsWithCorrections(db *gorm.DB, siteID int) *gorm.DB {
	holds := db.NamingStrategy.TableName("SubsiteWalletHold")
	corrections := db.NamingStrategy.TableName("SubsiteUsageCorrection")
	return db.Table(holds+" AS h").Joins("LEFT JOIN "+corrections+" AS c ON c.hold_id = h.id").Where("h.site_id = ?", siteID)
}

func ListSubsiteTeamUsage(ctx context.Context, siteID, userID, teamID int, page *common.PageInfo) ([]SubsiteTeamUsage, int64, error) {
	db := DB.WithContext(ctx)
	_, member, err := subsiteTeamMembership(db, siteID, userID, teamID)
	if err != nil {
		return nil, 0, err
	}
	if member.Status != SubsiteActive {
		return nil, 0, ErrSubsiteConflict
	}
	query := subsiteWalletHoldsWithCorrections(db, siteID).Where("h.team_id = ? AND h.status = ?", teamID, "settled")
	if member.Role != "owner" && member.Role != "admin" {
		query = query.Where("h.user_id = ?", userID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []SubsiteTeamUsage
	err = query.Select("h.id, h.user_id, h.group_name, COALESCE(c.remaining_quota, h.quota) AS quota, h.finished_at").Order("h.id DESC").
		Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&rows).Error
	return rows, total, err
}
