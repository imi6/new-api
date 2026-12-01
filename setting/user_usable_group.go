package setting

import (
	"maps"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

// The default descriptions are English source keys that the web console
// translates; descriptions an administrator saves are shown as written.
var userUsableGroups = map[string]string{
	"default": "Default group",
	"vip":     "VIP group",
}
var userUsableGroupsMutex sync.RWMutex

func GetUserUsableGroupsCopy() map[string]string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	copyUserUsableGroups := make(map[string]string)
	maps.Copy(copyUserUsableGroups, userUsableGroups)
	return copyUserUsableGroups
}

// GetUserUsableGroupsForUser 统一解析用户组可见分组，供接口与后台通知共同使用。
func GetUserUsableGroupsForUser(userGroup string) map[string]string {
	return ResolveUserUsableGroups(userGroup, GetUserUsableGroupsCopy(), ratio_setting.GetGroupRatioSetting().GroupSpecialUsableGroup.Get)
}

// ResolveUserUsableGroups 将用户组规则应用于调用方独占的分组副本。
func ResolveUserUsableGroups(userGroup string, groups map[string]string, specialRules func(string) (map[string]string, bool)) map[string]string {
	if userGroup == "" {
		return groups
	}
	if specialGroups, ok := common.LookupRenamedGroup(userGroup, specialRules); ok {
		for group, description := range specialGroups {
			if name, ok := strings.CutPrefix(group, "-:"); ok {
				delete(groups, name)
			} else if name, ok := strings.CutPrefix(group, "+:"); ok {
				groups[name] = description
			} else {
				groups[group] = description
			}
		}
	}
	// 改名期间用户缓存里可能还是别名，配置已列出同一分组时不再重复添加。
	_, listed := common.LookupRenamedGroup(userGroup, func(name string) (string, bool) {
		description, ok := groups[name]
		return description, ok
	})
	if !listed {
		groups[userGroup] = "User group"
	}
	return groups
}

func UserUsableGroups2JSONString() string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	jsonBytes, err := common.Marshal(userUsableGroups)
	if err != nil {
		common.SysLog(common.LogText("error marshalling user groups: %s", err.Error()))
	}
	return string(jsonBytes)
}

func UpdateUserUsableGroupsByJSONString(jsonStr string) error {
	userUsableGroupsMutex.Lock()
	defer userUsableGroupsMutex.Unlock()

	userUsableGroups = make(map[string]string)
	return common.UnmarshalJsonStr(jsonStr, &userUsableGroups)
}

func GetUsableGroupDescription(groupName string) string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	desc, ok := common.LookupRenamedGroup(groupName, func(name string) (string, bool) {
		desc, ok := userUsableGroups[name]
		return desc, ok
	})
	if ok {
		return desc
	}
	return groupName
}
