package model

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SubsiteUserGroup 的存在表示本站用户拥有显式分组设置，可覆盖针对该组的访问和售价。
type SubsiteUserGroup struct {
	ID             int     `json:"id" gorm:"primaryKey"`
	SiteID         int     `json:"site_id" gorm:"not null;uniqueIndex:uq_subsite_user_group,priority:1"`
	UserID         int     `json:"user_id" gorm:"not null;uniqueIndex:uq_subsite_user_group,priority:2"`
	SubsiteGroupID int     `json:"subsite_group_id" gorm:"not null;uniqueIndex:uq_subsite_user_group,priority:3;index"`
	Enabled        bool    `json:"enabled"`
	Ratio          float64 `json:"ratio"`
}

type SubsiteQuote struct {
	GroupID         int
	GroupName       string
	DisplayName     string
	SortOrder       int
	Description     string
	Revision        int64
	FloorRatio      float64
	RetailRatio     float64
	UserRatio       float64
	ProcurementRate *float64
	SupplyPlatform  string
	BonusOnly       bool
}

type SubsiteQuoteImpact struct {
	GroupID           int     `json:"group_id"`
	GroupName         string  `json:"group_name"`
	SiteID            int     `json:"site_id"`
	CurrentBaseRatio  float64 `json:"current_base_ratio"`
	NextBaseRatio     float64 `json:"next_base_ratio"`
	RetailRatio       float64 `json:"retail_ratio"`
	WillDisable       bool    `json:"will_disable"`
	AffectedUserCount int64   `json:"affected_user_count"`
	AffectedUserIDs   []int   `json:"affected_user_ids"`
}

// PreviewSubsiteQuoteImpact 预览指定分站的公开报价和现行用户专属报价。
func PreviewSubsiteQuoteImpact(ctx context.Context, siteID int, changes []SubsiteGroup) ([]SubsiteQuoteImpact, error) {
	if siteID <= 0 || len(changes) == 0 {
		return nil, ErrSubsiteInvalid
	}
	result := []SubsiteQuoteImpact{}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("status").First(&site, siteID).Error; err != nil {
			return err
		}
		if site.Status == SubsiteClosed {
			return ErrSubsiteConflict
		}
		aliases, err := lockGroupRenameAliases(tx)
		if err != nil {
			return err
		}
		var current []SubsiteGroup
		if err := tx.Where("site_id = ?", siteID).Order("id ASC").Find(&current).Error; err != nil {
			return err
		}
		proposals := make(map[string]SubsiteGroup, len(changes))
		platformGroupRatios := subsitePlatformGroupRatios()
		for _, group := range changes {
			name := aliases.LiveNameOf(group.GroupName)
			_, enabled := platformGroupRatios[common.CurrentGroupName(name)]
			if _, exists := proposals[name]; exists || !enabled ||
				!validSubsiteRatio(group.BaseRatio) || group.ProcurementRate != nil && !validSubsiteRatio(*group.ProcurementRate) {
				return ErrSubsiteInvalid
			}
			proposals[name] = group
		}
		for _, group := range current {
			proposal, changed := proposals[group.GroupName]
			if !changed {
				continue
			}
			delete(proposals, group.GroupName)
			if err := checkSubsiteGroupRevision(proposal, group); err != nil {
				return err
			}
			proposal = group.withPlatformAuthorization(siteID, proposal)
			if !subsiteGroupHasPublicPrice(group) {
				continue
			}
			willDisable := !subsiteGroupHasPublicPrice(proposal)
			row := SubsiteQuoteImpact{GroupID: group.ID, GroupName: group.GroupName, SiteID: siteID, CurrentBaseRatio: group.BaseRatio,
				NextBaseRatio: proposal.BaseRatio, RetailRatio: proposal.RetailRatio, WillDisable: willDisable, AffectedUserIDs: []int{}}
			users := tx.Model(&User{}).Select("id").Where("home_site_id = ?", siteID)
			query := tx.Model(&SubsiteUserGroup{}).Where("site_id = ? AND subsite_group_id = ? AND enabled = ? AND ratio >= ? AND ratio <= ? AND user_id IN (?)",
				siteID, group.ID, true, group.BaseRatio, maxSubsiteRatio, users)
			if !willDisable {
				query = query.Where("ratio < ?", proposal.BaseRatio)
			}
			if err := query.Count(&row.AffectedUserCount).Error; err != nil {
				return err
			}
			if err := query.Order("user_id ASC").Limit(50).Pluck("user_id", &row.AffectedUserIDs).Error; err != nil {
				return err
			}
			if row.WillDisable || row.AffectedUserCount > 0 {
				result = append(result, row)
			}
		}
		for _, proposal := range proposals {
			if err := checkSubsiteGroupRevision(proposal, SubsiteGroup{}); err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}

func checkSubsiteGroupRevision(proposal, stored SubsiteGroup) error {
	if proposal.CreateOnly && stored.ID != 0 || proposal.Revision != 0 && proposal.Revision != stored.Revision {
		return ErrSubsiteConflict
	}
	return nil
}

func validSubsitePlatformGroup(name string, ratio float64) bool {
	return name != "" && name != "auto" && SubsiteSupplyGroupID(name) == 0 && validSubsiteRatio(ratio) &&
		utf8.RuneCountInString(name) <= 191 && !strings.ContainsRune(name, 0)
}

// subsitePlatformGroupRatios 返回主站当前允许分发给分站的分组。保留分站原有授权和价格记录，供重新启用时恢复。
func subsitePlatformGroupRatios() map[string]float64 {
	usableGroups := setting.GetUserUsableGroupsCopy()
	ratios := make(map[string]float64, len(usableGroups))
	for name := range usableGroups {
		name = common.CurrentGroupName(name)
		if ratio, ok := ratio_setting.LookupGroupRatio(name); ok && validSubsitePlatformGroup(name, ratio) {
			ratios[name] = ratio
		}
	}
	return ratios
}

// subsitePlatformGroupRatiosFromOptions 根据数据库里的最新平台配置生成分站可用底价。
func subsitePlatformGroupRatiosFromOptions(options map[string]string, aliases *common.GroupRenameAliasConfig) (map[string]float64, error) {
	ratios := ratio_setting.GetGroupRatioCopy()
	if raw := options["GroupRatio"]; raw != "" {
		if err := common.UnmarshalJsonStr(raw, &ratios); err != nil {
			return nil, err
		}
	}
	usableGroups := setting.GetUserUsableGroupsCopy()
	if raw := options["UserUsableGroups"]; raw != "" {
		if err := common.UnmarshalJsonStr(raw, &usableGroups); err != nil {
			return nil, err
		}
	}
	selectable := make(map[string]struct{}, len(usableGroups))
	for name := range usableGroups {
		selectable[common.CurrentGroupName(aliases.LiveNameOf(name))] = struct{}{}
	}
	platformRatios := make(map[string]float64, len(ratios))
	for name, ratio := range ratios {
		name = common.CurrentGroupName(name)
		if aliases.LiveNameOf(name) != name {
			continue
		}
		if _, ok := selectable[name]; !ok || !validSubsitePlatformGroup(name, ratio) {
			continue
		}
		platformRatios[name] = ratio
	}
	return platformRatios, nil
}

func lockSubsiteGroupBaseRatioSites(tx *gorm.DB) ([]Subsite, error) {
	var sites []Subsite
	err := lockForUpdate(tx).Select("id", "owner_id", "status").Order("id ASC").Find(&sites).Error
	return sites, err
}

// syncSubsiteGroupBaseRatiosTx 将平台底价同步到已有分站，调用方需先锁定分站行，再锁定分组配置。
// 分站售价保留；低于新底价的分组按平台更新规则停用。
func syncSubsiteGroupBaseRatiosTx(tx *gorm.DB, aliases *common.GroupRenameAliasConfig, sites []Subsite) error {
	options, err := loadGroupRenameOptionValues(tx, "GroupRatio", "group_ratio_setting.group_ratio", "UserUsableGroups")
	if err != nil {
		return err
	}
	ratios, err := subsitePlatformGroupRatiosFromOptions(options, aliases)
	if err != nil || len(ratios) == 0 {
		return err
	}
	for i := range sites {
		var stored []SubsiteGroup
		if err := tx.Where("site_id = ?", sites[i].ID).Order("id ASC").Find(&stored).Error; err != nil {
			return err
		}
		updates := make([]SubsiteGroup, 0, len(stored))
		for _, group := range stored {
			if aliases.LiveNameOf(group.GroupName) != group.GroupName {
				continue
			}
			ratio, ok := ratios[common.CurrentGroupName(group.GroupName)]
			if !ok || ratio == group.BaseRatio && (!group.Enabled || group.RetailRatio >= ratio) {
				continue
			}
			group.BaseRatio = ratio
			updates = append(updates, group)
		}
		if len(updates) > 0 {
			if err := updateSubsiteGroups(tx, &sites[i], updates, true, ratios); err != nil {
				return err
			}
		}
	}
	return nil
}

// SyncSubsiteGroupBaseRatios 修复历史分站底价，并保证重启时可安全重复执行。
func SyncSubsiteGroupBaseRatios() error {
	return DB.Transaction(func(tx *gorm.DB) error {
		sites, err := lockSubsiteGroupBaseRatioSites(tx)
		if err != nil {
			return err
		}
		aliases, err := lockGroupRenameAliases(tx)
		if err != nil {
			return err
		}
		return syncSubsiteGroupBaseRatiosTx(tx, aliases, sites)
	})
}

// EnsureSubsitePlatformGroupsTx 为已验证域名补齐平台可选分组。调用方持有分站锁，已有记录保留人工设置。
func EnsureSubsitePlatformGroupsTx(tx *gorm.DB, site *Subsite) error {
	aliases, err := lockGroupRenameAliases(tx)
	if err != nil {
		return err
	}
	options, err := loadGroupRenameOptionValues(tx, "GroupRatio", "group_ratio_setting.group_ratio", "UserUsableGroups")
	if err != nil {
		return err
	}
	var ratios map[string]float64
	if raw := options["GroupRatio"]; raw != "" {
		if err := common.UnmarshalJsonStr(raw, &ratios); err != nil {
			return err
		}
	} else {
		ratios = ratio_setting.GetGroupRatioCopy()
	}
	var usableGroups map[string]string
	if raw := options["UserUsableGroups"]; raw != "" {
		if err := common.UnmarshalJsonStr(raw, &usableGroups); err != nil {
			return err
		}
	} else {
		usableGroups = setting.GetUserUsableGroupsCopy()
	}
	selectable := make(map[string]struct{}, len(usableGroups))
	for name := range usableGroups {
		selectable[aliases.LiveNameOf(name)] = struct{}{}
	}
	var existing []string
	if err := tx.Model(&SubsiteGroup{}).Where("site_id = ?", site.ID).Pluck("group_name", &existing).Error; err != nil {
		return err
	}
	for _, name := range existing {
		delete(ratios, aliases.LiveNameOf(name))
	}
	var groups []SubsiteGroup
	for _, name := range slices.Sorted(maps.Keys(ratios)) {
		ratio := ratios[name]
		if _, ok := selectable[name]; !ok || aliases.ReservesName(name) || !validSubsitePlatformGroup(name, ratio) {
			continue
		}
		group := (SubsiteGroup{}).withPlatformAuthorization(site.ID, SubsiteGroup{GroupName: name, Authorized: true, BaseRatio: ratio})
		group.Revision = 1
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&groups, 50).Error
}

func GetSubsiteQuotes(ctx context.Context, siteID, userID int) (map[string]SubsiteQuote, error) {
	return getSubsiteQuotes(DB.WithContext(ctx), siteID, userID)
}

func listedSubsiteGroups(db *gorm.DB, siteID int) ([]SubsiteGroup, error) {
	platformGroupRatios := subsitePlatformGroupRatios()
	if len(platformGroupRatios) == 0 {
		return nil, nil
	}
	var offers []SubsiteGroup
	if err := db.Where("site_id = ? AND authorized = ? AND base_ratio > 0 AND base_ratio <= ? AND (enabled = ? OR owner_configured = ?)",
		siteID, true, maxSubsiteRatio, true, false).Find(&offers).Error; err != nil {
		return nil, err
	}
	return slices.DeleteFunc(offers, func(offer SubsiteGroup) bool {
		_, enabled := platformGroupRatios[common.CurrentGroupName(offer.GroupName)]
		return !enabled || !subsiteGroupHasPublicPrice(offer)
	}), nil
}

func CountListedSubsiteGroups(db *gorm.DB, siteID int) (int64, error) {
	offers, err := listedSubsiteGroups(db, siteID)
	return int64(len(offers)), err
}

// subsiteGroupHasPublicPrice 用于报价和改价提醒，判断当前配置是否可对外展示。
func subsiteGroupHasPublicPrice(offer SubsiteGroup) bool {
	return offer.ID > 0 && offer.Authorized && offer.Enabled &&
		ratio_setting.ContainsGroupRatio(common.CurrentGroupName(offer.GroupName)) &&
		validSubsiteRatio(offer.BaseRatio) && validSubsiteRatio(offer.RetailRatio) &&
		offer.RetailRatio >= offer.BaseRatio
}

func getSubsiteQuotes(db *gorm.DB, siteID, userID int) (map[string]SubsiteQuote, error) {
	var site Subsite
	if err := db.Select("id", "status").First(&site, siteID).Error; err != nil {
		return nil, err
	}
	quotes := make(map[string]SubsiteQuote)
	if site.Status != SubsiteActive {
		return quotes, nil
	}
	offers, err := listedSubsiteGroups(db, siteID)
	if err != nil {
		return nil, err
	}
	overrides := make(map[int]SubsiteUserGroup)
	if userID > 0 && len(offers) > 0 {
		var rows []SubsiteUserGroup
		if err := db.Where("site_id = ? AND user_id = ?", siteID, userID).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			overrides[row.SubsiteGroupID] = row
		}
	}
	for _, offer := range offers {
		groupName := common.CurrentGroupName(offer.GroupName)
		sale := offer.RetailRatio
		if override, ok := overrides[offer.ID]; ok {
			if !override.Enabled {
				continue
			}
			if override.Ratio != 0 {
				if !validSubsiteRatio(override.Ratio) || override.Ratio < offer.BaseRatio {
					continue
				}
				sale = override.Ratio
			}
		}
		quotes[groupName] = SubsiteQuote{GroupID: offer.ID, GroupName: groupName, DisplayName: offer.DisplayName, SortOrder: offer.SortOrder, Description: offer.Description, Revision: offer.Revision,
			FloorRatio: offer.BaseRatio, RetailRatio: offer.RetailRatio, UserRatio: sale, ProcurementRate: offer.ProcurementRate}
	}
	accounts := db.Model(&SubsiteSupplyAccount{}).Select("id").
		Where("site_id = ? AND enabled = ? AND admin_disabled = ? AND has_api_key = ?", siteID, true, false, true)
	memberships := db.Model(&SubsiteSupplyMembership{}).Select("group_id").
		Where("site_id = ? AND account_id IN (?)", siteID, accounts)
	var supplyGroups []SubsiteSupplyGroup
	if err := db.Where("site_id = ? AND enabled = ? AND admin_disabled = ? AND id IN (?)",
		siteID, true, false, memberships).Find(&supplyGroups).Error; err != nil {
		return nil, err
	}
	for _, group := range supplyGroups {
		if SubsiteSupplyRelayChannelType(group.Platform) == 0 || !validSubsiteRatio(group.Ratio) {
			continue
		}
		key := subsiteSupplyGroupPrefix + strconv.Itoa(group.ID)
		description := ""
		if group.Description != nil {
			description = *group.Description
		}
		quotes[key] = SubsiteQuote{GroupID: group.ID, GroupName: key, DisplayName: group.Name, Description: description, Revision: group.Version,
			RetailRatio: group.Ratio, UserRatio: group.Ratio, SupplyPlatform: group.Platform, BonusOnly: group.BillingMode == "bonus_only"}
	}
	return quotes, nil
}

type SubsiteUserGroupRate struct {
	Enabled bool    `json:"enabled"`
	Ratio   float64 `json:"ratio"`
}

func SetSubsiteUserGroup(tx *gorm.DB, site *Subsite, setting SubsiteUserGroup, previous *SubsiteUserGroupRate) error {
	if err := checkSubsiteWalletMember(tx, site.ID, setting.UserID, false); err != nil {
		return err
	}
	var group SubsiteGroup
	if err := tx.Where("site_id = ? AND authorized = ?", site.ID, true).First(&group, setting.SubsiteGroupID).Error; err != nil {
		return err
	}
	if _, enabled := subsitePlatformGroupRatios()[common.CurrentGroupName(group.GroupName)]; !enabled {
		return ErrSubsiteInvalid
	}
	if setting.Ratio != 0 && (!validSubsiteRatio(setting.Ratio) || setting.Ratio < group.BaseRatio) {
		return ErrSubsiteInvalid
	}
	// 调用方已锁定分站，在同一事务内比对页面读取的旧值，避免恢复默认价时覆盖另一位操作者的修改。
	scope := tx.Where("site_id = ? AND user_id = ? AND subsite_group_id = ?", site.ID, setting.UserID, group.ID)
	var current SubsiteUserGroup
	err := scope.Take(&current).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	old := SubsiteUserGroupRate{Enabled: true}
	if current.ID != 0 {
		old = SubsiteUserGroupRate{Enabled: current.Enabled, Ratio: current.Ratio}
	}
	if previous != nil && *previous != old {
		return ErrSubsiteConflict
	}
	if setting.Enabled && setting.Ratio == 0 {
		if current.ID == 0 {
			return nil
		}
		return tx.Delete(&current).Error
	}
	if current.ID != 0 {
		return tx.Model(&current).Updates(map[string]any{"enabled": setting.Enabled, "ratio": setting.Ratio}).Error
	}
	return tx.Create(&SubsiteUserGroup{SiteID: site.ID, UserID: setting.UserID, SubsiteGroupID: group.ID, Enabled: setting.Enabled, Ratio: setting.Ratio}).Error
}
