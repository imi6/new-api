package model_setting

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
)

const (
	ClaudeRefusalOptionKey   = "ClaudeRefusalBilling"
	ClaudeRefusalConfigLimit = 256 << 10

	ClaudeRefusalModeDisabled = "disabled"
	ClaudeRefusalModeUpstream = "upstream"
	ClaudeRefusalModeCustom   = "custom"
)

type ClaudeRefusalConfig struct {
	Revision string                       `json:"revision"`
	Platform ClaudeRefusalRule            `json:"platform"`
	Groups   map[string]ClaudeRefusalRule `json:"groups"`
}

type ClaudeRefusalRule struct {
	Mode                string            `json:"mode"`
	BillableCategories  []string          `json:"billable_categories"`
	BillEmptyCategory   bool              `json:"bill_empty_category"`
	BillMissingCategory bool              `json:"bill_missing_category"`
	BillUnknownCategory bool              `json:"bill_unknown_category"`
	Messages            map[string]string `json:"messages"`
}

var defaultClaudeRefusalConfig = &ClaudeRefusalConfig{
	Revision: "0",
	Platform: ClaudeRefusalRule{
		Mode:                ClaudeRefusalModeDisabled,
		BillableCategories:  []string{"bio", "frontier_llm", "reasoning_extraction"},
		BillMissingCategory: true,
		Messages:            map[string]string{},
	},
	Groups: map[string]ClaudeRefusalRule{},
}

var claudeRefusalConfig atomic.Pointer[ClaudeRefusalConfig]

// GetClaudeRefusalConfig 返回共享只读快照。请求可保留它直到结算。
func GetClaudeRefusalConfig() *ClaudeRefusalConfig {
	if snapshot := claudeRefusalConfig.Load(); snapshot != nil {
		return snapshot
	}
	return defaultClaudeRefusalConfig
}

func (config *ClaudeRefusalConfig) RuleForGroup(group string) (ClaudeRefusalRule, string) {
	if rule, ok := common.LookupRenamedGroup(group, func(name string) (ClaudeRefusalRule, bool) {
		rule, exists := config.Groups[name]
		return rule, exists
	}); ok {
		return rule, common.CurrentGroupName(group)
	}
	return config.Platform, "platform"
}

var claudeRefusalCategoryPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func ValidClaudeRefusalCategory(category string) bool {
	return category != "default" && claudeRefusalCategoryPattern.MatchString(category)
}

// NormalizeClaudeRefusalConfig 校验并复制管理员配置，供持久化与节点同步共用。
func NormalizeClaudeRefusalConfig(input ClaudeRefusalConfig) (ClaudeRefusalConfig, error) {
	invalid := common.NewMessage("Invalid parameters")
	revision, err := strconv.ParseUint(input.Revision, 10, 64)
	if err != nil || strconv.FormatUint(revision, 10) != input.Revision || len(input.Groups) > 256 {
		return ClaudeRefusalConfig{}, invalid
	}
	platform, ok := normalizeClaudeRefusalRule(input.Platform)
	if !ok {
		return ClaudeRefusalConfig{}, invalid
	}
	groups := make(map[string]ClaudeRefusalRule, len(input.Groups))
	for group, rule := range input.Groups {
		if group == "" || group == "auto" || group != strings.TrimSpace(group) || !utf8.ValidString(group) ||
			utf8.RuneCountInString(group) > 64 || strings.ContainsRune(group, ',') || strings.ContainsFunc(group, unicode.IsControl) {
			return ClaudeRefusalConfig{}, invalid
		}
		normalized, valid := normalizeClaudeRefusalRule(rule)
		if !valid {
			return ClaudeRefusalConfig{}, invalid
		}
		groups[group] = normalized
	}
	return ClaudeRefusalConfig{Revision: input.Revision, Platform: platform, Groups: groups}, nil
}

func normalizeClaudeRefusalRule(rule ClaudeRefusalRule) (ClaudeRefusalRule, bool) {
	switch rule.Mode {
	case ClaudeRefusalModeDisabled, ClaudeRefusalModeUpstream, ClaudeRefusalModeCustom:
	default:
		return ClaudeRefusalRule{}, false
	}
	if len(rule.BillableCategories) > 64 || len(rule.Messages) > 64 {
		return ClaudeRefusalRule{}, false
	}
	rule.BillableCategories = append([]string{}, rule.BillableCategories...)
	slices.Sort(rule.BillableCategories)
	for index, category := range rule.BillableCategories {
		if !ValidClaudeRefusalCategory(category) || index > 0 && rule.BillableCategories[index-1] == category {
			return ClaudeRefusalRule{}, false
		}
	}
	messages := make(map[string]string, len(rule.Messages))
	for category, message := range rule.Messages {
		if category != "default" && !ValidClaudeRefusalCategory(category) || !utf8.ValidString(message) ||
			utf8.RuneCountInString(message) > 512 || strings.ContainsFunc(message, unicode.IsControl) {
			return ClaudeRefusalRule{}, false
		}
		if message = strings.TrimSpace(message); message != "" {
			messages[category] = message
		}
	}
	rule.Messages = messages
	return rule, true
}

func ParseClaudeRefusalConfig(value string) (ClaudeRefusalConfig, error) {
	if value == "" {
		config := *defaultClaudeRefusalConfig
		config.Platform.BillableCategories = slices.Clone(config.Platform.BillableCategories)
		config.Platform.Messages = maps.Clone(config.Platform.Messages)
		config.Groups = maps.Clone(config.Groups)
		return config, nil
	}
	var config ClaudeRefusalConfig
	if err := common.UnmarshalJsonStr(value, &config); err != nil {
		return ClaudeRefusalConfig{}, err
	}
	return NormalizeClaudeRefusalConfig(config)
}

// ApplyClaudeRefusalConfig 防止并发的节点同步或旧保存覆盖已生效的较新版本。
func ApplyClaudeRefusalConfig(value string) error {
	config, err := ParseClaudeRefusalConfig(value)
	if err != nil {
		return err
	}
	revision, _ := strconv.ParseUint(config.Revision, 10, 64)
	for {
		previous := claudeRefusalConfig.Load()
		if previous != nil {
			previousRevision, _ := strconv.ParseUint(previous.Revision, 10, 64)
			if previousRevision >= revision {
				return nil
			}
		}
		if claudeRefusalConfig.CompareAndSwap(previous, &config) {
			return nil
		}
	}
}
