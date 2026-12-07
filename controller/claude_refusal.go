package controller

import (
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func GetClaudeRefusalConfig(c *gin.Context) {
	if _, ok := requireBrowserSession(c); !ok {
		return
	}
	config, err := model.LoadClaudeRefusalConfig(c.Request.Context())
	if err != nil {
		logger.LogError(c, common.LogText("failed to load Claude refusal billing settings: %v", err))
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Failed to load"))
		return
	}
	common.ApiSuccess(c, config)
}

func SaveClaudeRefusalConfig(c *gin.Context) {
	if _, ok := requireBrowserSession(c); !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, model_setting.ClaudeRefusalConfigLimit)
	var raw common.RawMessage
	var input model_setting.ClaudeRefusalConfig
	if err := common.DecodeJsonBody(c.Request.Body, &raw); err != nil ||
		!validClaudeRefusalJSONKeys(gjson.ParseBytes(raw), 0, true) || common.Unmarshal(raw, &input) != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	config, err := model.SaveClaudeRefusalConfig(c.Request.Context(), input)
	if errors.Is(err, model.ErrClaudeRefusalConfigConflict) {
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("The data has changed. Please refresh and try again."))
		return
	}
	if err != nil {
		var message *common.Message
		if errors.As(err, &message) && message.Key == "Invalid parameters" {
			common.ApiErrorStatus(c, http.StatusBadRequest, message)
			return
		}
		logger.LogError(c, common.LogText("failed to save Claude refusal billing settings: %v", err))
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Failed to save"))
		return
	}
	groups := slices.Sorted(maps.Keys(config.Groups))
	recordManageAudit(c, "option.update", map[string]any{
		"key":            model_setting.ClaudeRefusalOptionKey,
		"revision":       config.Revision,
		"prior_revision": input.Revision,
		"platform_mode":  config.Platform.Mode,
		"group_count":    len(groups),
		"groups":         groups[:min(len(groups), 50)],
	})
	common.ApiSuccess(c, config)
}

// 检查原文中的重复键和结构体字段名，避免解码时覆盖配置或误把拼写错误当成缺省值。
func validClaudeRefusalJSONKeys(value gjson.Result, depth int, structFields bool) bool {
	if depth > 4 || depth == 0 && !value.IsObject() {
		return false
	}
	if !value.IsObject() && !value.IsArray() {
		return true
	}
	unique := true
	seen := make(map[string]struct{})
	value.ForEach(func(key, item gjson.Result) bool {
		if value.IsObject() {
			if structFields {
				if depth == 0 && !slices.Contains([]string{"revision", "platform", "groups"}, key.Str) {
					unique = false
					return false
				}
				if depth > 0 && !slices.Contains([]string{"mode", "billable_categories", "bill_empty_category", "bill_missing_category", "bill_unknown_category", "messages"}, key.Str) {
					unique = false
					return false
				}
			}
			if _, exists := seen[key.Str]; exists {
				unique = false
				return false
			}
			seen[key.Str] = struct{}{}
		}
		isRule := depth == 0 && key.Str == "platform" || depth == 1 && !structFields
		unique = validClaudeRefusalJSONKeys(item, depth+1, isRule)
		return unique
	})
	return unique
}
