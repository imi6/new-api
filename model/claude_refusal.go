package model

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

var ErrClaudeRefusalConfigConflict = errors.New("claude refusal billing configuration conflict")

func LoadClaudeRefusalConfig(ctx context.Context) (model_setting.ClaudeRefusalConfig, error) {
	return readClaudeRefusalConfig(DB.WithContext(ctx))
}

func readClaudeRefusalConfig(db *gorm.DB) (model_setting.ClaudeRefusalConfig, error) {
	var option Option
	if err := db.Where(&Option{Key: model_setting.ClaudeRefusalOptionKey}).Limit(1).Find(&option).Error; err != nil {
		return model_setting.ClaudeRefusalConfig{}, err
	}
	return model_setting.ParseClaudeRefusalConfig(option.Value)
}

func SaveClaudeRefusalConfig(ctx context.Context, input model_setting.ClaudeRefusalConfig) (model_setting.ClaudeRefusalConfig, error) {
	config, err := model_setting.NormalizeClaudeRefusalConfig(input)
	if err != nil {
		return model_setting.ClaudeRefusalConfig{}, err
	}
	var published string
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 和分组改名共用写锁，也串行化多个节点的首次保存。
		aliases, err := lockGroupRenameAliases(tx)
		if err != nil {
			return err
		}
		current, err := readClaudeRefusalConfig(lockForUpdate(tx))
		if err != nil {
			return err
		}
		if config.Revision != current.Revision {
			return ErrClaudeRefusalConfigConflict
		}
		options, err := loadGroupRenameOptionValues(tx, "GroupRatio", "group_ratio_setting.group_ratio")
		if err != nil {
			return err
		}
		groupNames, err := claudeRefusalGroupNames(options["GroupRatio"], aliases)
		if err != nil {
			return err
		}
		groups := make(map[string]model_setting.ClaudeRefusalRule, len(config.Groups))
		for name, rule := range config.Groups {
			name = aliases.LiveNameOf(name)
			if _, exists := groupNames[name]; !exists {
				return common.NewMessage("Invalid parameters")
			}
			if _, exists := groups[name]; exists {
				return common.NewMessage("Invalid parameters")
			}
			groups[name] = rule
		}
		config.Groups = groups
		if err := advanceClaudeRefusalRevision(&config); err != nil {
			return err
		}
		encoded, err := common.Marshal(config)
		if err != nil {
			return err
		}
		if len(encoded) > model_setting.ClaudeRefusalConfigLimit {
			return common.NewMessage("Invalid parameters")
		}
		published = string(encoded)
		return upsertOptions(tx, map[string]string{model_setting.ClaudeRefusalOptionKey: published})
	})
	if err != nil {
		return model_setting.ClaudeRefusalConfig{}, err
	}
	if err := model_setting.ApplyClaudeRefusalConfig(published); err != nil {
		return model_setting.ClaudeRefusalConfig{}, err
	}
	BumpSyncTopic(SyncTopicOptions)
	return config, nil
}

func claudeRefusalGroupNames(rawRatios string, aliases *common.GroupRenameAliasConfig) (map[string]struct{}, error) {
	var ratios map[string]float64
	if rawRatios == "" {
		ratios = ratio_setting.GetGroupRatioCopy()
	} else if err := common.UnmarshalJsonStr(rawRatios, &ratios); err != nil {
		return nil, err
	}
	names := make(map[string]struct{}, len(ratios))
	for name := range ratios {
		names[aliases.LiveNameOf(name)] = struct{}{}
	}
	return names, nil
}

// pruneClaudeRefusalGroups 随平台分组删除覆盖，避免同名新分组继承历史收费规则。
func pruneClaudeRefusalGroups(rawConfig, rawRatios string, aliases *common.GroupRenameAliasConfig) (string, error) {
	if rawConfig == "" {
		return "", nil
	}
	config, err := model_setting.ParseClaudeRefusalConfig(rawConfig)
	if err != nil {
		return "", err
	}
	groupNames, err := claudeRefusalGroupNames(rawRatios, aliases)
	if err != nil {
		return "", err
	}
	previousCount := len(config.Groups)
	for name := range config.Groups {
		if _, exists := groupNames[aliases.LiveNameOf(name)]; !exists {
			delete(config.Groups, name)
		}
	}
	if len(config.Groups) == previousCount {
		return "", nil
	}
	if err := advanceClaudeRefusalRevision(&config); err != nil {
		return "", err
	}
	encoded, err := common.Marshal(config)
	return string(encoded), err
}

func advanceClaudeRefusalRevision(config *model_setting.ClaudeRefusalConfig) error {
	revision, err := strconv.ParseUint(config.Revision, 10, 64)
	if err != nil || revision == math.MaxUint64 {
		return errors.New("invalid Claude refusal billing revision")
	}
	config.Revision = strconv.FormatUint(revision+1, 10)
	return nil
}
