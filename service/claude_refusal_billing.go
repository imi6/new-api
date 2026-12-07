package service

import (
	"slices"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/model_setting"
)

const (
	claudeRefusalLegacy      = "legacy"
	claudeRefusalAfterOutput = "after_output"
	claudeRefusalNoUsage     = "no_usage"
	claudeRefusalWaived      = "waived"
	claudeRefusalChargeUsage = "usage"
)

func decideClaudeRefusalBilling(facts relaycommon.ClaudeRefusalFacts, rule model_setting.ClaudeRefusalRule, hasBillableTools bool) string {
	if !facts.Refused {
		return ""
	}
	if rule.Mode == model_setting.ClaudeRefusalModeDisabled {
		return claudeRefusalLegacy
	}
	if facts.HasOutput || hasBillableTools {
		return claudeRefusalAfterOutput
	}
	if !facts.HasUsage {
		return claudeRefusalNoUsage
	}
	var bill bool
	if rule.Mode == model_setting.ClaudeRefusalModeUpstream {
		// 分类缺失的兼容上游沿用正常用量报价。提供方明确返回空分类时免收。
		bill = facts.CategoryState == relaycommon.ClaudeRefusalCategoryMissing ||
			facts.CategoryState == relaycommon.ClaudeRefusalCategoryNamed &&
				slices.Contains([]string{"bio", "frontier_llm", "reasoning_extraction"}, facts.Category)
	} else {
		switch facts.CategoryState {
		case relaycommon.ClaudeRefusalCategoryEmpty:
			bill = rule.BillEmptyCategory
		case relaycommon.ClaudeRefusalCategoryNamed:
			bill = slices.Contains(rule.BillableCategories, facts.Category)
			if !bill && !slices.Contains([]string{"bio", "frontier_llm", "reasoning_extraction", "cyber", "general_harms"}, facts.Category) {
				bill = rule.BillUnknownCategory
			}
		default:
			bill = rule.BillMissingCategory
		}
	}
	if bill {
		return claudeRefusalChargeUsage
	}
	return claudeRefusalWaived
}
