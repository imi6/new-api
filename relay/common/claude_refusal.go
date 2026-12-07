package common

import (
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
)

const (
	ClaudeRefusalCategoryNamed   = "named"
	ClaudeRefusalCategoryEmpty   = "empty"
	ClaudeRefusalCategoryMissing = "missing"
)

// ClaudeRefusalFacts 保存响应适配器从当前上游尝试取得的原始拒答信息。
type ClaudeRefusalFacts struct {
	Refused       bool
	Category      string
	CategoryState string
	HasOutput     bool
	HasUsage      bool
}

// BeginClaudeRefusalAttempt 在渠道选定后冻结实际分组的规则，供本次响应和结算共用。
func (info *RelayInfo) BeginClaudeRefusalAttempt(config *model_setting.ClaudeRefusalConfig) {
	info.ClaudeRefusal = ClaudeRefusalFacts{}
	info.claudeRefusalRule, info.claudeRefusalScope = config.RuleForGroup(info.UsingGroup)
	info.claudeRefusalRevision = config.Revision
}

func (info *RelayInfo) ClaudeRefusalPolicy() (model_setting.ClaudeRefusalRule, string, string) {
	if info.claudeRefusalScope == "" {
		return model_setting.ClaudeRefusalRule{Mode: model_setting.ClaudeRefusalModeDisabled}, "platform", ""
	}
	return info.claudeRefusalRule, info.claudeRefusalScope, info.claudeRefusalRevision
}

func (info *RelayInfo) ClaudeRefusalBillingEnabled() bool {
	rule, _, _ := info.ClaudeRefusalPolicy()
	return rule.Mode != model_setting.ClaudeRefusalModeDisabled
}

// ClaudeRefusalMessage 返回供原协议响应使用的纯文本提示。
func (info *RelayInfo) ClaudeRefusalMessage(c *gin.Context) string {
	if !info.ClaudeRefusal.Refused {
		return ""
	}
	rule, _, _ := info.ClaudeRefusalPolicy()
	if rule.Mode == model_setting.ClaudeRefusalModeDisabled {
		return ""
	}
	if message := rule.Messages[info.ClaudeRefusal.Category]; message != "" {
		return message
	}
	if message := rule.Messages["default"]; message != "" {
		return message
	}
	return i18n.T(c, i18n.MsgRelayClaudeRefusal)
}
