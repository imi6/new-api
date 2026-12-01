package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GroupWatch struct {
	ID        int64  `gorm:"primaryKey"`
	SiteID    int    `gorm:"not null;uniqueIndex:uq_group_watch,priority:2;index:idx_group_watch_dispatch,priority:1"`
	UserID    int    `gorm:"not null;uniqueIndex:uq_group_watch,priority:1"`
	GroupKey  string `gorm:"size:64;not null;uniqueIndex:uq_group_watch,priority:3;index:idx_group_watch_dispatch,priority:2"`
	GroupName string `gorm:"type:text;not null"`
}

type GroupWatchEvent struct {
	ID          int64   `json:"id" gorm:"primaryKey"`
	SiteID      int     `json:"-" gorm:"not null;index:idx_group_watch_event_owner,priority:2"`
	UserID      int     `json:"-" gorm:"not null;index:idx_group_watch_event_owner,priority:1"`
	GroupKey    string  `json:"-" gorm:"size:64;not null;index"`
	GroupName   string  `json:"group_name" gorm:"type:text;not null"`
	DisplayName string  `json:"display_name" gorm:"size:128"`
	OldRatio    float64 `json:"old_ratio"`
	NewRatio    float64 `json:"new_ratio"`
	CreatedAt   int64   `json:"created_at" gorm:"index"`
	Read        bool    `json:"read" gorm:"not null"`
}

type GroupWatchOverview struct {
	Groups      []string          `json:"groups"`
	Events      []GroupWatchEvent `json:"events"`
	UnreadCount int64             `json:"unread_count"`
}

const groupWatchRetention = 30 * 24 * 60 * 60

var ErrGroupWatchUnavailable = errors.New("group watch is unavailable")

// 使用分组名的摘要作为索引，在所有数据库中区分大小写及重音。
func groupWatchKey(name string) string {
	digest := sha256.Sum256([]byte(name))
	return hex.EncodeToString(digest[:])
}

func scopeGroupWatchUser(tx *gorm.DB, siteID, userID int) (*User, error) {
	var user User
	err := tx.Select("id", "status", "group", "home_site_id").First(&user, userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && (user.Status != common.UserStatusEnabled || siteID != 0 && user.HomeSiteID != siteID) {
		return nil, ErrGroupWatchUnavailable
	}
	return &user, err
}

func groupWatchVisibleKeys(tx *gorm.DB, siteID int, user *User) ([]string, error) {
	current, err := telegramGroupRatioSettingsCurrent(tx)
	if err != nil {
		return nil, err
	}
	if !current {
		return nil, ErrGroupWatchUnavailable
	}
	var quotes map[string]SubsiteQuote
	if siteID > 0 {
		quotes, err = getSubsiteQuotes(tx, siteID, user.Id)
		if err != nil {
			return nil, err
		}
	}
	keys := []string{}
	for name := range setting.GetUserUsableGroupsForUser(user.Group) {
		name = common.CurrentGroupName(name)
		if name == "" || name == "auto" || !ratio_setting.ContainsGroupRatio(name) {
			continue
		}
		if _, ok := quotes[name]; quotes != nil && !ok {
			continue
		}
		keys = append(keys, groupWatchKey(name))
	}
	return keys, nil
}

func GetGroupWatches(ctx context.Context, siteID, userID int) (GroupWatchOverview, error) {
	overview := GroupWatchOverview{Groups: []string{}, Events: []GroupWatchEvent{}}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := scopeGroupWatchUser(tx, siteID, userID)
		if err != nil {
			return err
		}
		var names []string
		if err := tx.Model(&GroupWatch{}).Where("site_id = ? AND user_id = ?", siteID, userID).Pluck("group_name", &names).Error; err != nil {
			return err
		}
		for _, name := range names {
			name = common.CurrentGroupName(name)
			if !slices.Contains(overview.Groups, name) {
				overview.Groups = append(overview.Groups, name)
			}
		}
		slices.Sort(overview.Groups)
		keys, err := groupWatchVisibleKeys(tx, siteID, user)
		if err != nil || len(keys) == 0 {
			return err
		}
		cutoff := common.GetTimestamp() - groupWatchRetention
		events := tx.Model(&GroupWatchEvent{}).Where("site_id = ? AND user_id = ? AND group_key IN ? AND created_at >= ?", siteID, userID, keys, cutoff)
		if err := events.Session(&gorm.Session{}).Where(map[string]any{"read": false}).Count(&overview.UnreadCount).Error; err != nil {
			return err
		}
		return events.Order("id DESC").Limit(50).Find(&overview.Events).Error
	})
	return overview, err
}

func SetGroupWatch(ctx context.Context, siteID, userID int, name string, enabled bool) error {
	if name == "" || name == "auto" || strings.TrimSpace(name) != name || len(name) > 1024 {
		return ErrGroupWatchUnavailable
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if siteID > 0 {
			var site Subsite
			if err := lockForUpdate(tx).Select("id", "status").First(&site, siteID).Error; err != nil {
				return err
			}
			if site.Status != SubsiteActive {
				return ErrGroupWatchUnavailable
			}
		}
		aliases, err := lockGroupRenameAliases(tx)
		if err != nil {
			return err
		}
		user, err := scopeGroupWatchUser(lockForUpdate(tx), siteID, userID)
		if err != nil {
			return err
		}
		originalName := name
		name := aliases.LiveNameOf(name)
		key := groupWatchKey(name)
		if !enabled {
			return tx.Where("site_id = ? AND user_id = ? AND group_key IN ?", siteID, userID,
				[]string{key, groupWatchKey(originalName)}).Delete(&GroupWatch{}).Error
		}
		if _, active := aliases.ActiveAlias(); active {
			return ErrGroupWatchUnavailable
		}
		keys, err := groupWatchVisibleKeys(tx, siteID, user)
		if err != nil {
			return err
		}
		if !slices.Contains(keys, key) {
			return ErrGroupWatchUnavailable
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&GroupWatch{
			SiteID: siteID, UserID: userID, GroupKey: key, GroupName: name,
		}).Error
	})
}

func MarkGroupWatchEventsRead(ctx context.Context, siteID, userID int, eventID int64) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := scopeGroupWatchUser(tx, siteID, userID)
		if err != nil {
			return err
		}
		keys, err := groupWatchVisibleKeys(tx, siteID, user)
		if err != nil || len(keys) == 0 {
			return err
		}
		cutoff := common.GetTimestamp() - groupWatchRetention
		query := tx.Model(&GroupWatchEvent{}).Where("site_id = ? AND user_id = ? AND group_key IN ? AND created_at >= ?", siteID, userID, keys, cutoff)
		if eventID > 0 {
			query = query.Where("id = ?", eventID)
		}
		return query.Update("read", true).Error
	})
}

// CleanupGroupWatchEvents 分批移除过期通知，每次最多删除一千条。
func CleanupGroupWatchEvents(now int64) error {
	var ids []int64
	if err := DB.Model(&GroupWatchEvent{}).Where("created_at < ?", now-groupWatchRetention).Order("created_at, id").Limit(1000).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return DB.Delete(&GroupWatchEvent{}, ids).Error
}

// deleteUserGroupWatches 由已锁定用户的删除事务调用。
func deleteUserGroupWatches(tx *gorm.DB, userID int) error {
	for _, record := range []any{&GroupWatch{}, &GroupWatchEvent{}} {
		if err := tx.Where("user_id = ?", userID).Delete(record).Error; err != nil {
			return err
		}
	}
	return nil
}

func recordGroupWatchEvents(tx *gorm.DB, siteID int, groupName, displayName string, ratios func(User) (float64, float64, bool)) error {
	key := groupWatchKey(groupName)
	now := common.GetTimestamp()
	watches := tx.Model(&GroupWatch{}).Select("id", "user_id").Where("site_id = ? AND group_key = ?", siteID, key)
	groups := setting.GetUserUsableGroupsCopy()
	rules := ratio_setting.GetGroupRatioSetting().GroupSpecialUsableGroup.ReadAll()
	var options []Option
	if err := tx.Where(map[string]any{"key": []string{"UserUsableGroups", "group_ratio_setting.group_special_usable_group"}}).Find(&options).Error; err != nil {
		return err
	}
	for _, option := range options {
		switch option.Key {
		case "UserUsableGroups":
			groups = map[string]string{}
			if err := common.UnmarshalJsonStr(option.Value, &groups); err != nil {
				return err
			}
		case "group_ratio_setting.group_special_usable_group":
			rules = nil
			if err := common.UnmarshalJsonStr(option.Value, &rules); err != nil {
				return err
			}
		}
	}
	access := make(map[string]bool)
	lastID := int64(0)
	for {
		var candidates []GroupWatch
		if err := watches.Session(&gorm.Session{}).Where("id > ?", lastID).Order("id ASC").Limit(250).Find(&candidates).Error; err != nil {
			return err
		}
		if len(candidates) == 0 {
			return nil
		}
		lastID = candidates[len(candidates)-1].ID
		userIDs := make([]int, 0, len(candidates))
		watchIDs := make([]int64, 0, len(candidates))
		for _, watch := range candidates {
			userIDs = append(userIDs, watch.UserID)
			watchIDs = append(watchIDs, watch.ID)
		}
		// 先锁用户再检查关注行，与账号删除的锁顺序一致。
		query := lockForUpdate(tx).Select("id", "group").Where("id IN ? AND status = ?", userIDs, common.UserStatusEnabled)
		if siteID > 0 {
			query = query.Where("home_site_id = ?", siteID)
		}
		var recipients []User
		if err := query.Order("id ASC").Find(&recipients).Error; err != nil {
			return err
		}
		if len(recipients) == 0 {
			continue
		}
		var currentUserIDs []int
		if err := lockForUpdate(tx).Model(&GroupWatch{}).Where("id IN ?", watchIDs).Pluck("user_id", &currentUserIDs).Error; err != nil {
			return err
		}
		events := make([]GroupWatchEvent, 0, len(recipients))
		for _, recipient := range recipients {
			if !slices.Contains(currentUserIDs, recipient.Id) {
				continue
			}
			usable, cached := access[recipient.Group]
			if !cached {
				authorized := make(map[string]string, len(groups))
				maps.Copy(authorized, groups)
				setting.ResolveUserUsableGroups(recipient.Group, authorized, func(name string) (map[string]string, bool) {
					rule, ok := rules[name]
					return rule, ok
				})
				_, usable = common.LookupRenamedGroup(groupName, func(name string) (string, bool) {
					description, ok := authorized[name]
					return description, ok
				})
				access[recipient.Group] = usable
			}
			if !usable {
				continue
			}
			oldRatio, newRatio, visible := ratios(recipient)
			if !visible || oldRatio < 0 || newRatio < 0 || math.IsNaN(oldRatio) || math.IsNaN(newRatio) ||
				math.IsInf(oldRatio, 0) || math.IsInf(newRatio, 0) || oldRatio == newRatio {
				continue
			}
			events = append(events, GroupWatchEvent{SiteID: siteID, UserID: recipient.Id, GroupKey: key,
				GroupName: groupName, DisplayName: displayName, OldRatio: oldRatio, NewRatio: newRatio, CreatedAt: now})
		}
		if len(events) > 0 {
			if err := tx.Create(&events).Error; err != nil {
				return err
			}
		}
	}
}

func recordSubsiteGroupWatchEvents(tx *gorm.DB, site *Subsite, before, after SubsiteGroup) error {
	if site.Status != SubsiteActive || before.RetailRatio == after.RetailRatio ||
		!subsiteGroupHasPublicPrice(before, site.MaxMarkup) || !subsiteGroupHasPublicPrice(after, site.MaxMarkup) {
		return nil
	}
	var overrides []SubsiteUserGroup
	if err := tx.Where("site_id = ? AND subsite_group_id = ?", site.ID, after.ID).Find(&overrides).Error; err != nil {
		return err
	}
	excluded := make(map[int]bool, len(overrides))
	for _, row := range overrides {
		excluded[row.UserID] = !row.Enabled || row.Ratio != 0
	}
	return recordGroupWatchEvents(tx, site.ID, after.GroupName, after.DisplayName, func(recipient User) (float64, float64, bool) {
		return before.RetailRatio, after.RetailRatio, !excluded[recipient.Id]
	})
}

func recordMainGroupWatchEvents(tx *gorm.DB, previous, next map[string]string) error {
	type ratios struct {
		base    map[string]float64
		special map[string]map[string]float64
	}
	load := func(values map[string]string) (ratios, error) {
		result := ratios{base: ratio_setting.GetGroupRatioCopy(), special: ratio_setting.GetGroupRatioSetting().GroupGroupRatio.ReadAll()}
		if raw := values["GroupRatio"]; raw != "" {
			result.base = nil
			if err := common.UnmarshalJsonStr(raw, &result.base); err != nil {
				return ratios{}, err
			}
		}
		if raw := values["GroupGroupRatio"]; raw != "" {
			result.special = nil
			if err := common.UnmarshalJsonStr(raw, &result.special); err != nil {
				return ratios{}, err
			}
		}
		return result, nil
	}
	before, err := load(previous)
	if err != nil {
		return err
	}
	after, err := load(next)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for group, ratio := range after.base {
		if old, ok := before.base[group]; ok && old != ratio {
			changed[group] = true
		}
	}
	for _, snapshots := range []map[string]map[string]float64{before.special, after.special} {
		for userGroup, groups := range snapshots {
			for group := range groups {
				old, hadOld := before.special[userGroup][group]
				updated, hasNew := after.special[userGroup][group]
				if old != updated || hadOld != hasNew {
					changed[group] = true
				}
			}
		}
	}
	for group := range changed {
		old, hadOld := before.base[group]
		updated, hasNew := after.base[group]
		if group == "auto" || !hadOld || !hasNew {
			continue
		}
		err := recordGroupWatchEvents(tx, 0, group, "", func(recipient User) (float64, float64, bool) {
			from, to := old, updated
			lookup := func(special map[string]map[string]float64) (float64, bool) {
				userRates, ok := common.LookupRenamedGroup(recipient.Group, func(name string) (map[string]float64, bool) {
					rates, found := special[name]
					return rates, found
				})
				if !ok {
					return 0, false
				}
				return common.LookupRenamedGroup(group, func(name string) (float64, bool) {
					rate, found := userRates[name]
					return rate, found
				})
			}
			if value, ok := lookup(before.special); ok {
				from = value
			}
			if value, ok := lookup(after.special); ok {
				to = value
			}
			return from, to, true
		})
		if err != nil {
			return err
		}
	}
	return nil
}
