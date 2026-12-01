package model

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type SubsiteTeam struct {
	ID        int    `json:"id" gorm:"primaryKey"`
	SiteID    int    `json:"site_id" gorm:"not null;index"`
	OwnerID   int    `json:"owner_id" gorm:"not null;index"`
	Name      string `json:"name" gorm:"size:128;not null"`
	Status    string `json:"status" gorm:"size:16;not null"`
	CreatedAt int64  `json:"created_at"`
}

type SubsiteTeamMember struct {
	TeamID     int    `json:"team_id" gorm:"primaryKey;autoIncrement:false"`
	UserID     int    `json:"user_id" gorm:"primaryKey;autoIncrement:false;index"`
	Role       string `json:"role" gorm:"size:16;not null"`
	Status     string `json:"status" gorm:"size:16;not null"`
	QuotaLimit int    `json:"quota_limit" gorm:"type:bigint;not null"`
}

type SubsiteTeamFunding struct {
	ID        int64  `json:"id" gorm:"primaryKey"`
	TeamID    int    `json:"team_id" gorm:"not null;index"`
	UserID    int    `json:"user_id" gorm:"not null"`
	Quota     int    `json:"quota" gorm:"type:bigint;not null"`
	Reference string `json:"reference" gorm:"size:100;not null;uniqueIndex"`
	CreatedAt int64  `json:"created_at"`
}

type SubsiteTeamSummary struct {
	SubsiteTeam
	Role       string `json:"role"`
	Membership string `json:"membership"`
}

type SubsiteTeamDetail struct {
	SubsiteTeamSummary
	Available int                  `json:"available"`
	Held      int                  `json:"held"`
	Disputed  int                  `json:"disputed"`
	Used      int64                `json:"used"`
	Members   []SubsiteTeamMember  `json:"members"`
	Funding   []SubsiteTeamFunding `json:"funding"`
}

func CreateSubsiteTeam(ctx context.Context, siteID, userID int, name string) (*SubsiteTeam, error) {
	name = strings.TrimSpace(name)
	if siteID <= 0 || userID <= 0 || name == "" || len(name) > 128 || !utf8.ValidString(name) {
		return nil, ErrSubsiteInvalid
	}
	team := &SubsiteTeam{SiteID: siteID, OwnerID: userID, Name: name, Status: SubsiteActive}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").Where("status = ?", SubsiteActive).First(&site, siteID).Error; err != nil {
			return err
		}
		if err := checkSubsiteWalletMember(tx, siteID, userID, true); err != nil {
			return err
		}
		if err := tx.Create(team).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteTeamMember{TeamID: team.ID, UserID: userID, Role: "owner", Status: SubsiteActive}).Error
	})
	return team, err
}

func subsiteTeamMembership(db *gorm.DB, siteID, userID, teamID int) (*SubsiteTeam, *SubsiteTeamMember, error) {
	if siteID <= 0 || userID <= 0 || teamID <= 0 {
		return nil, nil, ErrSubsiteInvalid
	}
	var team SubsiteTeam
	if err := db.Where("site_id = ?", siteID).First(&team, teamID).Error; err != nil {
		return nil, nil, err
	}
	var member SubsiteTeamMember
	err := db.Where("team_id = ? AND user_id = ? AND status IN ?", teamID, userID, []string{SubsiteActive, "invited"}).Take(&member).Error
	return &team, &member, err
}

func ActiveSubsiteTeamMember(ctx context.Context, siteID, userID, teamID int) error {
	team, member, err := subsiteTeamMembership(DB.WithContext(ctx), siteID, userID, teamID)
	if err != nil {
		return err
	}
	if team.Status != SubsiteActive || member.Status != SubsiteActive {
		return ErrSubsiteConflict
	}
	return nil
}

func GetSubsiteTeamWallet(siteID, userID, teamID int) (*SubsiteWallet, error) {
	if err := ActiveSubsiteTeamMember(context.Background(), siteID, userID, teamID); err != nil {
		return nil, err
	}
	return readSubsiteWallet(DB, siteID, -teamID)
}

// GetSubsiteTeamQuota 返回当前团队的钱包可用额度及已结算用量。
func GetSubsiteTeamQuota(ctx context.Context, siteID, userID, teamID int) (int, int64, error) {
	if err := ActiveSubsiteTeamMember(ctx, siteID, userID, teamID); err != nil {
		return 0, 0, err
	}
	db := DB.WithContext(ctx)
	wallet, err := readSubsiteWallet(db, siteID, -teamID)
	if err != nil {
		return 0, 0, err
	}
	used, err := subsiteTeamUsedQuota(db, siteID, teamID, 0, 0, []string{"settled"})
	return wallet.Spendable(), used, err
}

func ListSubsiteTeams(ctx context.Context, siteID, userID int, page *common.PageInfo) ([]SubsiteTeamSummary, int64, error) {
	var rows []SubsiteTeamSummary
	var total int64
	teams := DB.NamingStrategy.TableName("SubsiteTeam")
	members := DB.NamingStrategy.TableName("SubsiteTeamMember")
	query := DB.WithContext(ctx).Table(teams+" AS t").Joins("JOIN "+members+" AS m ON m.team_id = t.id").
		Where("t.site_id = ? AND m.user_id = ? AND m.status IN ?", siteID, userID, []string{SubsiteActive, "invited"})
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := query.Select("t.*, m.role, m.status AS membership").Order("t.id DESC").Offset(page.GetStartIdx()).Limit(page.PageSize).Find(&rows).Error
	return rows, total, err
}

func GetSubsiteTeamDetail(ctx context.Context, siteID, userID, teamID int) (*SubsiteTeamDetail, error) {
	db := DB.WithContext(ctx)
	team, member, err := subsiteTeamMembership(db, siteID, userID, teamID)
	if err != nil {
		return nil, err
	}
	detail := &SubsiteTeamDetail{SubsiteTeamSummary: SubsiteTeamSummary{SubsiteTeam: *team, Role: member.Role, Membership: member.Status}}
	if member.Status != SubsiteActive {
		return detail, nil
	}
	wallet, err := readSubsiteWallet(db, siteID, -teamID)
	if err != nil {
		return nil, err
	}
	detail.Available, detail.Held, detail.Disputed = wallet.Spendable(), wallet.Held, wallet.Disputed
	if err := db.Where("team_id = ? AND status IN ?", teamID, []string{SubsiteActive, "invited"}).Order("user_id").Limit(200).Find(&detail.Members).Error; err != nil {
		return nil, err
	}
	if member.Role == "owner" || member.Role == "admin" {
		if err := db.Where("team_id = ?", teamID).Order("id DESC").Limit(100).Find(&detail.Funding).Error; err != nil {
			return nil, err
		}
	}
	detail.Used, err = subsiteTeamUsedQuota(db, siteID, teamID, 0, 0, []string{"settled"})
	return detail, err
}

func lockSubsiteTeam(tx *gorm.DB, siteID, teamID int) (*SubsiteTeam, error) {
	var site Subsite
	if err := lockForUpdate(tx).Select("id").Where("status = ?", SubsiteActive).First(&site, siteID).Error; err != nil {
		return nil, err
	}
	var team SubsiteTeam
	err := lockForUpdate(tx).Where("site_id = ? AND status = ?", siteID, SubsiteActive).First(&team, teamID).Error
	return &team, err
}

func checkSubsiteTeamQuota(tx *gorm.DB, hold *SubsiteWalletHold, quota int) error {
	var member SubsiteTeamMember
	if err := tx.Where("team_id = ? AND user_id = ? AND status = ?", hold.TeamID, hold.UserID, SubsiteActive).Take(&member).Error; err != nil {
		return err
	}
	if member.QuotaLimit == 0 {
		return nil
	}
	used, err := subsiteTeamUsedQuota(tx, hold.SiteID, hold.TeamID, hold.UserID, hold.ID, []string{"held", "settled"})
	if err != nil {
		return err
	}
	if int64(quota) > int64(member.QuotaLimit)-used {
		return ErrSubsiteInsufficientQuota
	}
	return nil
}

func subsiteTeamUsedQuota(tx *gorm.DB, siteID, teamID, userID int, excludedHoldID int64, states []string) (int64, error) {
	query := subsiteWalletHoldsWithCorrections(tx, siteID).Where("h.team_id = ? AND h.status IN ?", teamID, states)
	if userID > 0 {
		query = query.Where("h.user_id = ? AND h.id <> ?", userID, excludedHoldID)
	}
	var used int64
	err := query.Select("COALESCE(SUM(COALESCE(c.remaining_quota, h.quota)), 0)").Scan(&used).Error
	return used, err
}

// MutateSubsiteTeamMembership 角色、邀请、换主和成员额度在团队行锁下更新。
func MutateSubsiteTeamMembership(ctx context.Context, siteID, teamID, actorID, targetID, quotaLimit int, action, role string) error {
	if siteID <= 0 || teamID <= 0 || actorID <= 0 || targetID <= 0 || quotaLimit < 0 || quotaLimit > common.MaxWalletQuota {
		return ErrSubsiteInvalid
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		team, err := lockSubsiteTeam(tx, siteID, teamID)
		if err != nil {
			return err
		}
		if err := checkSubsiteWalletMember(tx, siteID, targetID, true); err != nil {
			return err
		}
		var member SubsiteTeamMember
		memberQuery := tx.Where("team_id = ? AND user_id = ?", teamID, targetID)
		lookupErr := memberQuery.Take(&member).Error
		switch action {
		case "join":
			if targetID != actorID || lookupErr != nil || member.Status != "invited" {
				return ErrSubsiteConflict
			}
			return tx.Model(&member).Update("status", SubsiteActive).Error
		case "transfer":
			if team.OwnerID != actorID || targetID == actorID || lookupErr != nil || member.Status != SubsiteActive {
				return ErrSubsiteConflict
			}
			if err := tx.Model(&SubsiteTeamMember{}).Where("team_id = ? AND user_id = ?", teamID, actorID).Update("role", "admin").Error; err != nil {
				return err
			}
			if err := tx.Model(&member).Update("role", "owner").Error; err != nil {
				return err
			}
			return tx.Model(team).Update("owner_id", targetID).Error
		case "member":
			if team.OwnerID != actorID || targetID == actorID || role != "member" && role != "admin" && role != "removed" {
				return ErrSubsiteConflict
			}
			if errors.Is(lookupErr, gorm.ErrRecordNotFound) && role != "removed" {
				var size int64
				if err := tx.Model(&SubsiteTeamMember{}).Where("team_id = ?", teamID).Count(&size).Error; err != nil {
					return err
				}
				if size >= 200 {
					return ErrSubsiteConflict
				}
				return tx.Create(&SubsiteTeamMember{TeamID: teamID, UserID: targetID, Role: role, Status: "invited", QuotaLimit: quotaLimit}).Error
			}
			if lookupErr != nil {
				return lookupErr
			}
			if role == "removed" {
				return tx.Model(&member).Update("status", "removed").Error
			}
			status := member.Status
			if status == "removed" {
				status = "invited"
			}
			return tx.Model(&member).Updates(map[string]any{"status": status, "role": role, "quota_limit": quotaLimit}).Error
		default:
			return ErrSubsiteInvalid
		}
	})
}

func FundSubsiteTeam(ctx context.Context, siteID, teamID, userID, quota int, reference string) error {
	if quota <= 0 || quota > common.MaxWalletQuota || !validSubsiteFinancialReference(reference) || siteID <= 0 || teamID <= 0 || userID <= 0 {
		return ErrSubsiteInvalidFinance
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockSubsiteTeam(tx, siteID, teamID); err != nil {
			return err
		}
		var member SubsiteTeamMember
		if err := tx.Where("team_id = ? AND user_id = ? AND status = ? AND role IN ?", teamID, userID, SubsiteActive, []string{"owner", "admin"}).Take(&member).Error; err != nil {
			return err
		}
		var record SubsiteTeamFunding
		err := tx.Where("reference = ?", reference).Take(&record).Error
		if err == nil {
			if record.TeamID == teamID && record.UserID == userID && record.Quota == quota {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		personal, err := lockSubsiteWallet(tx, siteID, userID, false)
		if err != nil {
			return err
		}
		wallet, err := lockSubsiteWallet(tx, siteID, -teamID, true)
		if err != nil {
			return err
		}
		if quota > personal.Available {
			return ErrSubsiteInsufficientQuota
		}
		if quota > common.MaxWalletQuota-wallet.Available-wallet.Held {
			return ErrWalletQuotaLimitExceeded
		}
		if err := tx.Model(&SubsiteWalletHold{}).Where("site_id = ? AND user_id = ? AND team_id = 0 AND status = ? AND pending_settlement <> ''", siteID, userID, "held").Take(&SubsiteWalletHold{}).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
			if err == nil {
				return ErrSubsiteFinanceConflict
			}
			return err
		}
		record = SubsiteTeamFunding{TeamID: teamID, UserID: userID, Quota: quota, Reference: reference}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		remaining := quota
		var batches []SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND available > 0 AND disputed_at = 0 AND (source <> ? OR cleared_at > 0)", siteID, userID, "payment").
			Order("id ASC").Find(&batches).Error; err != nil {
			return err
		}
		for _, batch := range batches {
			part := min(batch.Available, remaining)
			credit := SubsiteRechargeBatch{SiteID: siteID, UserID: -teamID, OrderNo: fmt.Sprintf("team:%d:%d", record.ID, batch.ID),
				OriginBatchID: batch.ID, CorrectionBatchID: batch.CorrectionBatchID, Source: batch.Source, Currency: batch.Currency, OriginalQuota: part, Available: part, ClearedAt: batch.ClearedAt,
				CreatedAt: common.GetTimestamp()}
			if batch.Source == "payment" {
				credit.NetUnits = subsiteProportion(batch.NetUnits, int64(part), int64(batch.OriginalQuota))
			}
			if err := tx.Create(&credit).Error; err != nil {
				return err
			}
			if err := tx.Model(&batch).Updates(map[string]any{"available": batch.Available - part, "transferred": batch.Transferred + part}).Error; err != nil {
				return err
			}
			remaining -= part
			if remaining == 0 {
				break
			}
		}
		if remaining != 0 {
			return ErrSubsiteInsufficientQuota
		}
		if err := tx.Model(personal).Update("available", personal.Available-quota).Error; err != nil {
			return err
		}
		return tx.Model(wallet).Update("available", wallet.Available+quota).Error
	})
}

// CloseSubsiteTeam 将各批剩余额度退到原始个人批次。占用结清后才能关闭。
func CloseSubsiteTeam(ctx context.Context, siteID, teamID, userID int, siteClosed bool) error {
	if siteID <= 0 || teamID <= 0 || userID <= 0 && !siteClosed {
		return ErrSubsiteInvalid
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		if siteClosed && site.Status != SubsiteClosed {
			return ErrSubsiteConflict
		}
		var team SubsiteTeam
		if err := lockForUpdate(tx).Where("site_id = ?", siteID).First(&team, teamID).Error; err != nil {
			return err
		}
		if !siteClosed && team.OwnerID != userID {
			return gorm.ErrRecordNotFound
		}
		if team.Status == SubsiteClosed {
			return nil
		}
		wallet, err := lockSubsiteWallet(tx, siteID, -teamID, true)
		if err != nil {
			return err
		}
		var openHolds int64
		if err := tx.Model(&SubsiteWalletHold{}).Where("site_id = ? AND team_id = ? AND status = ?", siteID, teamID, "held").Count(&openHolds).Error; err != nil {
			return err
		}
		if openHolds != 0 || wallet.Held != 0 {
			return ErrSubsiteFinanceConflict
		}
		var credits []SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND available > 0", siteID, -teamID).Order("id ASC").Find(&credits).Error; err != nil {
			return err
		}
		returned := 0
		for _, credit := range credits {
			amount := credit.Available
			var origin SubsiteRechargeBatch
			if err := tx.Where("site_id = ? AND user_id > 0", siteID).First(&origin, credit.OriginBatchID).Error; err != nil {
				return err
			}
			personal, err := lockSubsiteWallet(tx, siteID, origin.UserID, false)
			if err != nil {
				return err
			}
			if amount > common.MaxWalletQuota-personal.Available-personal.Held {
				return ErrWalletQuotaLimitExceeded
			}
			if amount > wallet.Available-returned || amount > origin.Transferred {
				return ErrSubsiteFinanceConflict
			}
			if err := tx.Model(&origin).Updates(map[string]any{"available": gorm.Expr("available + ?", amount), "transferred": gorm.Expr("transferred - ?", amount)}).Error; err != nil {
				return err
			}
			if err := tx.Model(personal).Update("available", personal.Available+amount).Error; err != nil {
				return err
			}
			if err := tx.Model(&credit).Updates(map[string]any{"available": 0, "transferred": amount}).Error; err != nil {
				return err
			}
			returned += amount
		}
		if returned != wallet.Available {
			return ErrSubsiteFinanceConflict
		}
		if err := tx.Model(wallet).Update("available", 0).Error; err != nil {
			return err
		}
		return tx.Model(&team).Update("status", SubsiteClosed).Error
	})
}
