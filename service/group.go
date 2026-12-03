package service

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

const subsiteQuotesKey = "subsite_quotes"

// TokenModelLimitAllows 按精确名称、通配模型名称和路由归一化名称校验密钥的模型权限。
func TokenModelLimitAllows(limit map[string]bool, modelName string) bool {
	return limit[modelName] || limit[ratio_setting.FormatMatchingModelName(modelName)] ||
		limit[ratio_setting.RoutingMatchModelName(modelName)]
}

func RequestSubsiteQuotes(c *gin.Context) (map[string]model.SubsiteQuote, error) {
	if c == nil || c.Request == nil {
		return nil, nil
	}
	request, _ := model.GetSubsiteRequest(c.Request.Context())
	if request.Site == nil {
		return nil, nil
	}
	if cached, ok := c.Get(subsiteQuotesKey); ok {
		return cached.(map[string]model.SubsiteQuote), nil
	}
	quotes, err := model.GetSubsiteQuotes(c.Request.Context(), request.Site.ID, c.GetInt("id"))
	if err == nil {
		c.Set(subsiteQuotesKey, quotes)
	}
	return quotes, err
}

func RequestSubsiteQuote(c *gin.Context, group string) (model.SubsiteQuote, error) {
	quotes, err := RequestSubsiteQuotes(c)
	if err != nil {
		return model.SubsiteQuote{}, err
	}
	if model.SubsiteSupplyGroupID(group) == 0 {
		group = common.CurrentGroupName(group)
	}
	quote, ok := quotes[group]
	if !ok {
		return model.SubsiteQuote{}, errors.New("subsite group is unavailable")
	}
	return quote, nil
}

func GetUserUsableGroups(userGroup string) map[string]string {
	return setting.GetUserUsableGroupsForUser(userGroup)
}

func GetRequestUsableGroups(c *gin.Context, userGroup string) (map[string]string, map[string]model.SubsiteQuote, error) {
	quotes, err := RequestSubsiteQuotes(c)
	if err != nil {
		return nil, nil, err
	}
	usable := GetUserUsableGroups(userGroup)
	if quotes == nil {
		return usable, nil, nil
	}
	result := make(map[string]string, len(quotes))
	for group, quote := range quotes {
		if quote.SupplyPlatform != "" {
			result[group] = quote.Description
			continue
		}
		if description, ok := common.LookupRenamedGroup(group, func(name string) (string, bool) {
			description, exists := usable[name]
			return description, exists
		}); ok {
			if quote.Description != "" {
				description = quote.Description
			}
			result[group] = description
		}
	}
	if description, ok := usable["auto"]; ok && len(GetRequestAutoGroups(c, userGroup)) > 0 {
		result["auto"] = description
	}
	return result, quotes, nil
}

// RequestUsesSubsiteSupplyGroup 仅在本分站的上下文中识别自营分组键。
func RequestUsesSubsiteSupplyGroup(c *gin.Context, group string) bool {
	if c == nil || c.Request == nil || model.SubsiteSupplyGroupID(group) == 0 {
		return false
	}
	request, _ := model.GetSubsiteRequest(c.Request.Context())
	return request.Site != nil
}

// GroupInUserUsableGroups 改名期间同一分组可能以别名出现在令牌或配置里，任一名字可用即可。
func GroupInUserUsableGroups(userGroup, groupName string) bool {
	usable := GetUserUsableGroups(userGroup)
	_, ok := common.LookupRenamedGroup(groupName, func(name string) (string, bool) {
		description, ok := usable[name]
		return description, ok
	})
	return ok
}

func IsUserSelectableGroup(userGroup, groupName string) bool {
	if groupName == "" || groupName == "auto" {
		return false
	}
	return GroupInUserUsableGroups(userGroup, groupName) && ratio_setting.ContainsGroupRatio(groupName)
}

// GetUserAutoGroup 根据用户分组获取自动分组设置
func GetUserAutoGroup(userGroup string) []string {
	autoGroups := make([]string, 0)
	seen := make(map[string]struct{})
	for _, group := range setting.GetAutoGroups() {
		if !IsUserSelectableGroup(userGroup, group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		autoGroups = append(autoGroups, group)
	}
	return autoGroups
}

// FilterUserTokenAutoGroups applies current permissions before the current
// per-token limit. It intentionally does not fall back to the global Auto list.
func FilterUserTokenAutoGroups(userGroup string, groups []string) []string {
	maxCount := setting.GetMaxTokenAutoGroups()
	filtered := make([]string, 0, min(len(groups), maxCount))
	seen := make(map[string]struct{})
	for _, group := range groups {
		if !IsUserSelectableGroup(userGroup, group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		filtered = append(filtered, group)
		if len(filtered) == maxCount {
			break
		}
	}
	return filtered
}

// GetRequestAutoGroups resolves the ordered Auto groups for the current token.
// The absence of the context value means that the token inherits the complete
// global Auto list; a present (even empty) value is an explicit token snapshot.
func GetRequestAutoGroups(c *gin.Context, userGroup string) []string {
	value, ok := common.GetContextKey(c, constant.ContextKeyTokenAutoGroups)
	var result []string
	if !ok {
		result = GetUserAutoGroup(userGroup)
	} else {
		groups, valid := value.([]string)
		if !valid {
			return []string{}
		}
		result = FilterUserTokenAutoGroups(userGroup, groups)
	}
	quotes, err := RequestSubsiteQuotes(c)
	if err != nil {
		return []string{}
	}
	if quotes == nil {
		return result
	}
	authorized := make([]string, 0, len(result))
	for _, group := range result {
		// Auto 选用平台渠道，报价也必须来自平台分组。
		if quote, ok := quotes[common.CurrentGroupName(group)]; ok && quote.SupplyPlatform == "" {
			authorized = append(authorized, group)
		}
	}
	return authorized
}

// GetGroupsEnabledModels 按 groups 顺序获取各分组启用的模型并去重
func GetGroupsEnabledModels(groups []string) []string {
	seen := make(map[string]struct{})
	models := make([]string, 0)
	for _, group := range groups {
		for _, modelName := range model.GetGroupEnabledModels(group) {
			if _, ok := seen[modelName]; !ok {
				seen[modelName] = struct{}{}
				models = append(models, modelName)
			}
		}
	}
	return models
}

// GetUserGroupRatio 获取用户使用某个分组的倍率
// userGroup 用户分组
// group 需要获取倍率的分组
func GetUserGroupRatio(userGroup, group string) float64 {
	ratio, ok := ratio_setting.GetGroupGroupRatio(userGroup, group)
	if ok {
		return ratio
	}
	return ratio_setting.GetGroupRatio(group)
}
