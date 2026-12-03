package model

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/constant"
	"gorm.io/gorm"
)

const SubsiteSupplyLimit = 100

const subsiteSupplyGroupPrefix = "subsite-supply:"

func SubsiteSupplyGroupID(key string) int {
	value, ok := strings.CutPrefix(key, subsiteSupplyGroupPrefix)
	if !ok {
		return 0
	}
	id, err := strconv.Atoi(value)
	if err != nil || id <= 0 || strconv.Itoa(id) != value {
		return 0
	}
	return id
}

func SubsiteSupplyRelayChannelType(platform string) int {
	switch platform {
	case "openai":
		return constant.ChannelTypeOpenAI
	case "anthropic":
		return constant.ChannelTypeAnthropic
	case "gemini":
		return constant.ChannelTypeGemini
	default:
		return 0
	}
}

func GetSubsiteSupplyRelayAccounts(ctx context.Context, siteID int, quote SubsiteQuote) ([]SubsiteSupplyAccount, error) {
	var accounts []SubsiteSupplyAccount
	db := DB.WithContext(ctx)
	activeSite := db.Model(&Subsite{}).Select("id").Where("id = ? AND status = ?", siteID, SubsiteActive)
	groups := db.Model(&SubsiteSupplyGroup{}).Select("id").
		Where("id = ? AND site_id IN (?) AND platform = ? AND version = ? AND enabled = ? AND admin_disabled = ?",
			quote.GroupID, activeSite, quote.SupplyPlatform, quote.Revision, true, false)
	memberships := db.Model(&SubsiteSupplyMembership{}).Select("account_id").
		Where("site_id = ? AND group_id IN (?)", siteID, groups)
	err := db.Where("site_id = ? AND platform = ? AND enabled = ? AND admin_disabled = ? AND has_api_key = ? AND id IN (?)",
		siteID, quote.SupplyPlatform, true, false, true, memberships).Order("id").Find(&accounts).Error
	return accounts, err
}

var (
	ErrSubsiteSupplyAttached    = errors.New("subsite supply group has attached accounts")
	ErrSubsiteSupplyName        = errors.New("duplicate subsite supply name")
	ErrSubsiteSupplyLimit       = errors.New("subsite supply limit reached")
	ErrSubsiteSupplyRekey       = errors.New("new upstream credential required")
	ErrSubsiteSupplyMembership  = errors.New("invalid subsite supply membership")
	ErrSubsiteSupplyDisabled    = errors.New("subsite supply disabled by administrator")
	ErrSubsiteSupplyBillingMode = errors.New("subsite supply billing mode cannot be changed")
)

// 自营配置独立存储，不向平台渠道、能力缓存或分销报价发布。
type SubsiteSupplyGroup struct {
	ID            int     `json:"id" gorm:"primaryKey"`
	SiteID        int     `json:"-" gorm:"not null;uniqueIndex:uq_ss_supply_group_name,priority:1"`
	Name          string  `json:"name" gorm:"size:100;not null"`
	Description   *string `json:"description,omitempty" gorm:"size:512"`
	NameKey       string  `json:"-" gorm:"size:64;not null;uniqueIndex:uq_ss_supply_group_name,priority:2"`
	Platform      string  `json:"platform" gorm:"size:16;not null"`
	BillingMode   string  `json:"billing_mode" gorm:"size:16;not null"`
	Ratio         float64 `json:"ratio" gorm:"not null"`
	Enabled       bool    `json:"enabled"`
	AdminDisabled bool    `json:"admin_disabled"`
	Version       int64   `json:"version" gorm:"not null"`
}

type SubsiteSupplyAccount struct {
	ID            int    `json:"id" gorm:"primaryKey"`
	SiteID        int    `json:"-" gorm:"not null;uniqueIndex:uq_ss_supply_account_name,priority:1"`
	Name          string `json:"name" gorm:"size:100;not null"`
	NameKey       string `json:"-" gorm:"size:64;not null;uniqueIndex:uq_ss_supply_account_name,priority:2"`
	Platform      string `json:"platform" gorm:"size:16;not null"`
	BaseURL       string `json:"base_url" gorm:"size:512;not null"`
	EncryptedKey  string `json:"-" gorm:"type:text;not null"`
	HasAPIKey     bool   `json:"has_api_key" gorm:"not null"`
	GroupIDs      []int  `json:"group_ids" gorm:"-"`
	Enabled       bool   `json:"enabled"`
	AdminDisabled bool   `json:"admin_disabled"`
	Version       int64  `json:"version" gorm:"not null"`
}

type SubsiteSupplyMembership struct {
	SiteID    int `gorm:"primaryKey;autoIncrement:false;index:ix_ss_supply_group,priority:1"`
	AccountID int `gorm:"primaryKey;autoIncrement:false"`
	GroupID   int `gorm:"primaryKey;autoIncrement:false;index:ix_ss_supply_group,priority:2"`
}

type SubsiteSupply struct {
	Groups   []SubsiteSupplyGroup   `json:"groups"`
	Accounts []SubsiteSupplyAccount `json:"accounts"`
}

func ListOwnedSubsiteSupply(ctx context.Context, siteID, ownerID int) (*SubsiteSupply, error) {
	if ownerID <= 0 {
		return nil, ErrSubsiteInvalid
	}
	return listSubsiteSupply(ctx, siteID, &ownerID)
}

func ListAdminSubsiteSupply(ctx context.Context, siteID int) (*SubsiteSupply, error) {
	return listSubsiteSupply(ctx, siteID, nil)
}

func listSubsiteSupply(ctx context.Context, siteID int, ownerID *int) (*SubsiteSupply, error) {
	if siteID <= 0 {
		return nil, ErrSubsiteInvalid
	}
	result := &SubsiteSupply{Groups: []SubsiteSupplyGroup{}, Accounts: []SubsiteSupplyAccount{}}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope := tx
		if ownerID != nil {
			scope = tx.Where("owner_id = ?", *ownerID)
		}
		if _, err := LockSubsite(scope, siteID); err != nil {
			return err
		}
		if err := tx.Where("site_id = ?", siteID).Order("id").Find(&result.Groups).Error; err != nil {
			return err
		}
		if err := tx.Omit("encrypted_key").Where("site_id = ?", siteID).Order("id").Find(&result.Accounts).Error; err != nil {
			return err
		}
		var memberships []SubsiteSupplyMembership
		if err := tx.Where("site_id = ?", siteID).Order("group_id").Find(&memberships).Error; err != nil {
			return err
		}
		groupsByAccount := make(map[int][]int)
		for _, membership := range memberships {
			groupsByAccount[membership.AccountID] = append(groupsByAccount[membership.AccountID], membership.GroupID)
		}
		for i := range result.Accounts {
			account := &result.Accounts[i]
			account.GroupIDs = groupsByAccount[account.ID]
			if account.GroupIDs == nil {
				account.GroupIDs = []int{}
			}
		}
		return nil
	})
	return result, err
}

func mutateSubsiteSupply(ctx context.Context, siteID, actorID int, admin bool, action string, write func(*gorm.DB) (int, error)) error {
	if siteID <= 0 || actorID <= 0 {
		return ErrSubsiteInvalid
	}
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope := tx
		if !admin {
			scope = tx.Where("owner_id = ?", actorID)
		}
		site, err := LockSubsite(scope, siteID)
		if err != nil {
			return err
		}
		if site.Status != SubsiteActive && site.Status != SubsitePending {
			return ErrSubsiteConflict
		}
		id, err := write(tx)
		if err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, SubjectID: id, Action: action}).Error
	})
}

// 三个早期平台沿用原有标识，以保留账号挂载关系和加密密钥的关联信息。
// 其余平台使用主站分组定价中可选的渠道类型编号。
func validSubsiteSupplyPlatform(platform string) bool {
	switch platform {
	case "openai", "anthropic", "gemini":
		return true
	}
	channelType, err := strconv.Atoi(platform)
	if err != nil || strconv.Itoa(channelType) != platform {
		return false
	}
	switch channelType {
	case constant.ChannelTypeOpenAI, constant.ChannelTypeAnthropic, constant.ChannelTypeGemini,
		constant.ChannelTypeUnknown, constant.ChannelTypeTaskPlugin,
		constant.ChannelTypeOpenAIMax, constant.ChannelTypeAILS, constant.ChannelTypeAIProxy, constant.ChannelTypePaLM,
		constant.ChannelTypeAPI2GPT, constant.ChannelTypeAIGC2D, constant.ChannelTypeAIProxyLibrary:
		return false
	}
	_, known := constant.ChannelTypeNames[channelType]
	return known
}

// 使用规范名称的摘要建立唯一索引，使三个数据库的大小写和重音排序规则不影响名称判重。
func subsiteSupplyNameKey(tx *gorm.DB, resource any, siteID, id int, name, platform string) (string, error) {
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsFunc(name, unicode.IsControl) || !validSubsiteSupplyPlatform(platform) {
		return "", ErrSubsiteInvalid
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(name))))
	var count int64
	if err := tx.Model(resource).Where("site_id = ? AND name_key = ? AND id <> ?", siteID, key, id).Count(&count).Error; err != nil {
		return "", err
	}
	if count != 0 {
		return "", ErrSubsiteSupplyName
	}
	if id == 0 {
		if err := tx.Model(resource).Where("site_id = ?", siteID).Count(&count).Error; err != nil {
			return "", err
		}
		if count >= SubsiteSupplyLimit {
			return "", ErrSubsiteSupplyLimit
		}
	}
	return key, nil
}

func SaveOwnedSubsiteSupplyGroup(ctx context.Context, siteID, ownerID, id int, draft SubsiteSupplyGroup) error {
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Description != nil {
		text := *draft.Description
		if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) || utf8.RuneCountInString(text) > 512 {
			return ErrSubsiteInvalid
		}
		draft.Description = new(strings.TrimSpace(text))
	}
	if !validSubsiteRatio(draft.Ratio) || (draft.BillingMode != "balance_only" && draft.BillingMode != "bonus_only") ||
		(id == 0 && draft.Version != 0) || (id > 0 && draft.Version <= 0) {
		return ErrSubsiteInvalid
	}
	action := "supply_group_update"
	if id == 0 {
		action = "supply_group_create"
	}
	return mutateSubsiteSupply(ctx, siteID, ownerID, false, action, func(tx *gorm.DB) (int, error) {
		nameKey, err := subsiteSupplyNameKey(tx, &SubsiteSupplyGroup{}, siteID, id, draft.Name, draft.Platform)
		if err != nil {
			return 0, err
		}
		if id == 0 {
			draft.ID, draft.SiteID, draft.NameKey, draft.Version = 0, siteID, nameKey, 1
			draft.AdminDisabled = false
			err := tx.Create(&draft).Error
			return draft.ID, err
		}
		var current SubsiteSupplyGroup
		if err := tx.Where("site_id = ?", siteID).First(&current, id).Error; err != nil {
			return 0, err
		}
		if current.Version != draft.Version {
			return 0, ErrSubsiteConflict
		}
		if current.AdminDisabled {
			return 0, ErrSubsiteSupplyDisabled
		}
		if current.BillingMode != draft.BillingMode {
			return 0, ErrSubsiteSupplyBillingMode
		}
		if current.Platform != draft.Platform {
			if err := ensureDetachedSubsiteSupplyGroup(tx, siteID, id); err != nil {
				return 0, err
			}
		}
		changes := map[string]any{
			"name": draft.Name, "name_key": nameKey, "platform": draft.Platform,
			"ratio": draft.Ratio, "enabled": draft.Enabled, "version": current.Version + 1,
		}
		// 兼容未提供描述的旧客户端。显式提交空字符串时才清空原有描述。
		if draft.Description != nil {
			changes["description"] = *draft.Description
		}
		change := tx.Model(&current).Where("site_id = ? AND version = ?", siteID, draft.Version).Updates(changes)
		return id, subsiteSupplyChangeError(change)
	})
}

func ensureDetachedSubsiteSupplyGroup(tx *gorm.DB, siteID, id int) error {
	var count int64
	if err := tx.Model(&SubsiteSupplyMembership{}).Where("site_id = ? AND group_id = ?", siteID, id).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrSubsiteSupplyAttached
	}
	return nil
}

func sortedSubsiteSupplyIDs(ids []int) ([]int, bool) {
	if len(ids) > SubsiteSupplyLimit {
		return nil, false
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	for i, id := range ids {
		if id <= 0 || (i > 0 && ids[i-1] == id) {
			return nil, false
		}
	}
	return ids, true
}

// 平台监管的分组会保留已有挂载，账号编辑和删除也要遵守同一规则。
func preserveModeratedSubsiteGroupLinks(tx *gorm.DB, siteID, accountID int, retainedGroupIDs []int) error {
	linked := tx.Model(&SubsiteSupplyMembership{}).Select("group_id").Where("site_id = ? AND account_id = ?", siteID, accountID)
	restricted := tx.Model(&SubsiteSupplyGroup{}).Where("site_id = ? AND admin_disabled = ? AND id IN (?)", siteID, true, linked)
	if len(retainedGroupIDs) > 0 {
		restricted = restricted.Where("id NOT IN ?", retainedGroupIDs)
	}
	var count int64
	if err := restricted.Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ErrSubsiteSupplyDisabled
	}
	return nil
}

func SetOwnedSubsiteSupplyGroupAccounts(ctx context.Context, siteID, ownerID, groupID int, version int64, previousAccountIDs, accountIDs []int) error {
	if groupID <= 0 || version <= 0 || previousAccountIDs == nil || accountIDs == nil {
		return ErrSubsiteInvalid
	}
	previous, previousValid := sortedSubsiteSupplyIDs(previousAccountIDs)
	target, targetValid := sortedSubsiteSupplyIDs(accountIDs)
	if !previousValid || !targetValid {
		return ErrSubsiteSupplyMembership
	}
	return mutateSubsiteSupply(ctx, siteID, ownerID, false, "supply_group_accounts", func(tx *gorm.DB) (int, error) {
		var group SubsiteSupplyGroup
		if err := tx.Where("site_id = ?", siteID).First(&group, groupID).Error; err != nil {
			return 0, err
		}
		if group.Version != version {
			return 0, ErrSubsiteConflict
		}
		if group.AdminDisabled {
			return 0, ErrSubsiteSupplyDisabled
		}
		// 账号管理也能修改关联。仅校验分组版本无法发现账号端在打开弹窗后的变更。
		var current []int
		if err := tx.Model(&SubsiteSupplyMembership{}).Where("site_id = ? AND group_id = ?", siteID, groupID).
			Order("account_id").Pluck("account_id", &current).Error; err != nil {
			return 0, err
		}
		if !slices.Equal(current, previous) {
			return 0, ErrSubsiteConflict
		}
		var removed, changed []int
		var added []SubsiteSupplyMembership
		for _, id := range current {
			if _, keep := slices.BinarySearch(target, id); !keep {
				removed = append(removed, id)
				changed = append(changed, id)
			}
		}
		for _, id := range target {
			if _, exists := slices.BinarySearch(current, id); !exists {
				added = append(added, SubsiteSupplyMembership{SiteID: siteID, GroupID: groupID, AccountID: id})
				changed = append(changed, id)
			}
		}
		if len(changed) == 0 {
			return groupID, nil
		}
		accounts := tx.Model(&SubsiteSupplyAccount{}).Where("site_id = ? AND platform = ? AND id IN ?", siteID, group.Platform, changed)
		var count int64
		if err := accounts.Count(&count).Error; err != nil {
			return 0, err
		}
		if count != int64(len(changed)) {
			return 0, ErrSubsiteSupplyMembership
		}
		// 提升发生变更的账号版本，阻止用账号编辑页的旧快照覆盖此次挂载。
		update := accounts.Where("admin_disabled = ?", false).UpdateColumn("version", gorm.Expr("version + 1"))
		if update.Error != nil {
			return 0, update.Error
		}
		if update.RowsAffected != count {
			return 0, ErrSubsiteSupplyDisabled
		}
		if len(removed) > 0 {
			if err := tx.Where("site_id = ? AND group_id = ? AND account_id IN ?", siteID, groupID, removed).Delete(&SubsiteSupplyMembership{}).Error; err != nil {
				return 0, err
			}
		}
		if len(added) > 0 {
			if err := tx.Create(&added).Error; err != nil {
				return 0, err
			}
		}
		update = tx.Model(&group).Where("site_id = ? AND version = ?", siteID, version).UpdateColumn("version", version+1)
		return groupID, subsiteSupplyChangeError(update)
	})
}

func SaveOwnedSubsiteSupplyAccount(ctx context.Context, siteID, ownerID, id int, draft SubsiteSupplyAccount, seal func(int) (string, error)) error {
	draft.Name = strings.TrimSpace(draft.Name)
	if len(draft.GroupIDs) > SubsiteSupplyLimit || (id == 0 && (seal == nil || draft.Version != 0)) ||
		(id > 0 && draft.Version <= 0) || draft.BaseURL == "" {
		return ErrSubsiteInvalid
	}
	ids, valid := sortedSubsiteSupplyIDs(draft.GroupIDs)
	if !valid {
		return ErrSubsiteSupplyMembership
	}
	action := "supply_account_update"
	if id == 0 {
		action = "supply_account_create"
	}
	return mutateSubsiteSupply(ctx, siteID, ownerID, false, action, func(tx *gorm.DB) (int, error) {
		nameKey, err := subsiteSupplyNameKey(tx, &SubsiteSupplyAccount{}, siteID, id, draft.Name, draft.Platform)
		if err != nil {
			return 0, err
		}
		if len(ids) > 0 {
			var count int64
			existing := tx.Model(&SubsiteSupplyMembership{}).Select("group_id").Where("site_id = ? AND account_id = ?", siteID, id)
			err := tx.Model(&SubsiteSupplyGroup{}).Where("site_id = ? AND platform = ? AND id IN ?", siteID, draft.Platform, ids).
				Where("(admin_disabled = ? OR id IN (?))", false, existing).Count(&count).Error
			if err != nil {
				return 0, err
			}
			if int64(len(ids)) != count {
				return 0, ErrSubsiteSupplyMembership
			}
		}
		changes := map[string]any{"name": draft.Name, "name_key": nameKey, "platform": draft.Platform, "base_url": draft.BaseURL, "enabled": draft.Enabled}
		version := draft.Version
		if id == 0 {
			draft.ID, draft.SiteID, draft.NameKey, draft.Version, draft.EncryptedKey = 0, siteID, nameKey, 1, ""
			draft.AdminDisabled = false
			if err := tx.Create(&draft).Error; err != nil {
				return 0, err
			}
			id, version = draft.ID, 1
		} else {
			var current SubsiteSupplyAccount
			if err := tx.Select("id", "version", "platform", "base_url", "admin_disabled", "has_api_key").Where("site_id = ?", siteID).First(&current, id).Error; err != nil {
				return 0, err
			}
			if current.Version != version {
				return 0, ErrSubsiteConflict
			}
			if current.AdminDisabled {
				return 0, ErrSubsiteSupplyDisabled
			}
			if err := preserveModeratedSubsiteGroupLinks(tx, siteID, id, ids); err != nil {
				return 0, err
			}
			if seal == nil && (!current.HasAPIKey || current.BaseURL != draft.BaseURL || current.Platform != draft.Platform) {
				return 0, ErrSubsiteSupplyRekey
			}
			changes["version"] = version + 1
		}
		if seal != nil {
			ciphertext, err := seal(id)
			if err != nil {
				return 0, err
			}
			if ciphertext == "" {
				return 0, ErrSubsiteInvalid
			}
			changes["encrypted_key"] = ciphertext
			changes["has_api_key"] = true
		}
		change := tx.Model(&SubsiteSupplyAccount{}).Where("site_id = ? AND id = ? AND version = ?", siteID, id, version).Updates(changes)
		if err := subsiteSupplyChangeError(change); err != nil {
			return 0, err
		}
		if err := tx.Where("site_id = ? AND account_id = ?", siteID, id).Delete(&SubsiteSupplyMembership{}).Error; err != nil {
			return 0, err
		}
		if len(ids) != 0 {
			memberships := make([]SubsiteSupplyMembership, len(ids))
			for i, groupID := range ids {
				memberships[i] = SubsiteSupplyMembership{SiteID: siteID, AccountID: id, GroupID: groupID}
			}
			if err := tx.Create(&memberships).Error; err != nil {
				return 0, err
			}
		}
		return id, nil
	})
}

func subsiteSupplyChangeError(change *gorm.DB) error {
	if change.Error != nil {
		return change.Error
	}
	if change.RowsAffected != 1 {
		return ErrSubsiteConflict
	}
	return nil
}

func DeleteOwnedSubsiteSupply(ctx context.Context, siteID, ownerID, id int, version int64, account bool) error {
	if id <= 0 || version <= 0 {
		return ErrSubsiteInvalid
	}
	action := "supply_group_delete"
	if account {
		action = "supply_account_delete"
	}
	return mutateSubsiteSupply(ctx, siteID, ownerID, false, action, func(tx *gorm.DB) (int, error) {
		scoped := tx.Where("site_id = ? AND id = ? AND version = ? AND admin_disabled = ?", siteID, id, version, false)
		if account {
			if err := preserveModeratedSubsiteGroupLinks(tx, siteID, id, nil); err != nil {
				return 0, err
			}
			if err := subsiteSupplyChangeError(scoped.Delete(&SubsiteSupplyAccount{})); err != nil {
				return 0, err
			}
			err := tx.Where("site_id = ? AND account_id = ?", siteID, id).Delete(&SubsiteSupplyMembership{}).Error
			return id, err
		}
		if err := ensureDetachedSubsiteSupplyGroup(tx, siteID, id); err != nil {
			return 0, err
		}
		return id, subsiteSupplyChangeError(scoped.Delete(&SubsiteSupplyGroup{}))
	})
}

func SetAdminSubsiteSupplyStatus(ctx context.Context, siteID, actorID, id int, version int64, account, enabled bool) error {
	if id <= 0 || version <= 0 {
		return ErrSubsiteInvalid
	}
	action := "supply_group_status"
	var resource any = &SubsiteSupplyGroup{}
	if account {
		action = "supply_account_status"
		resource = &SubsiteSupplyAccount{}
	}
	return mutateSubsiteSupply(ctx, siteID, actorID, true, action, func(tx *gorm.DB) (int, error) {
		change := tx.Model(resource).Where("site_id = ? AND id = ? AND version = ?", siteID, id, version).
			Updates(map[string]any{"admin_disabled": !enabled, "version": version + 1})
		return id, subsiteSupplyChangeError(change)
	})
}
