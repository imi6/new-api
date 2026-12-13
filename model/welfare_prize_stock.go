package model

import (
	"encoding/hex"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const welfareWheelMaxConfiguredCodes = 1000

type WelfareWheelManualCode struct {
	ID        int64  `gorm:"primaryKey"`
	PrizeName string `gorm:"size:191;not null"`
	Code      string `gorm:"size:191;not null"`
	CodeHash  string `gorm:"size:64;not null;uniqueIndex"`
	DrawID    *int64 `gorm:"uniqueIndex"`
}

type welfareWheelPrizeCode struct {
	redemption Redemption
	manual     WelfareWheelManualCode
	legacy     bool
}

type welfareWheelPrizeCodes []welfareWheelPrizeCode

type welfareWheelStock map[string]welfareWheelPrizeCodes

func (codes welfareWheelPrizeCodes) adminItem(setting WelfareWheelPrizeSetting) WelfareWheelPrizeAdminItem {
	setting.RedemptionIDs = nil
	item := WelfareWheelPrizeAdminItem{
		WelfareWheelPrizeInput: WelfareWheelPrizeInput{WelfareWheelPrizeSetting: setting, ManualCodes: []string{}},
		StockCount:             len(codes),
	}
	for _, code := range codes {
		switch {
		case code.legacy:
			item.LegacyStockCount++
		case code.manual.ID != 0:
			item.ManualCodes = append(item.ManualCodes, code.manual.Code)
		default:
			item.RedemptionIDs = append(item.RedemptionIDs, code.redemption.Id)
		}
	}
	return item
}

func normalizeWelfareWheelManualCodes(prizes []WelfareWheelPrizeInput) ([]WelfareWheelManualCode, error) {
	codes := make([]WelfareWheelManualCode, 0)
	seen := make(map[string]struct{})
	for _, prize := range prizes {
		for _, raw := range prize.ManualCodes {
			code := strings.TrimSpace(raw)
			if code == "" || !utf8.ValidString(code) || utf8.RuneCountInString(code) > 191 || strings.ContainsFunc(code, unicode.IsControl) {
				return nil, common.NewMessage("Wheel prize codes must contain between 1 and 191 characters")
			}
			if len(codes) == welfareWheelMaxConfiguredCodes {
				return nil, common.NewMessage("You can configure up to 1000 manually entered wheel prize codes")
			}
			hash := hex.EncodeToString(common.Sha256Raw([]byte(code)))
			if _, exists := seen[hash]; exists {
				return nil, common.NewMessage("Invalid or duplicate wheel prize codes")
			}
			seen[hash] = struct{}{}
			codes = append(codes, WelfareWheelManualCode{PrizeName: strings.TrimSpace(prize.Name), Code: code, CodeHash: hash})
		}
	}
	return codes, nil
}

func replaceWelfareWheelManualStock(tx *gorm.DB, codes []WelfareWheelManualCode) error {
	if len(codes) > 0 {
		hashes := make([]string, 0, len(codes))
		keys := make([]string, 0, len(codes))
		for _, code := range codes {
			hashes = append(hashes, code.CodeHash)
			keys = append(keys, code.Code)
		}
		var count int64
		if err := tx.Model(&WelfareWheelManualCode{}).Where("draw_id IS NOT NULL AND code_hash IN ?", hashes).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return common.NewMessage("This wheel prize code has already been awarded")
		}
		if err := tx.Unscoped().Model(&Redemption{}).Where(commonKeyCol+" IN ?", keys).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return common.NewMessage("Select existing platform codes from the list")
		}
	}
	// 保留已发放的记录用于中奖历史和去重。
	if err := tx.Where("draw_id IS NULL").Delete(&WelfareWheelManualCode{}).Error; err != nil {
		return err
	}
	if len(codes) == 0 {
		return nil
	}
	return tx.CreateInBatches(&codes, 100).Error
}

func welfareSelectedRedemptions(tx *gorm.DB, settings []WelfareWheelPrizeSetting, now int64) ([]Redemption, map[int]string, error) {
	names := make(map[int]string)
	ids := make([]int, 0)
	for _, prize := range settings {
		for _, id := range prize.RedemptionIDs {
			names[id] = prize.Name
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, names, nil
	}
	var codes []Redemption
	err := tx.Select("id", "name", "quota").
		Where("id IN ? AND status = ? AND reserved_user_id = 0 AND (expired_time = 0 OR expired_time > ?)",
			ids, common.RedemptionCodeStatusEnabled, now).
		Order("id ASC").Find(&codes).Error
	return codes, names, err
}

func validateWelfareWheelRedemptions(tx *gorm.DB, settings []WelfareWheelPrizeSetting, now int64) error {
	codes, names, err := welfareSelectedRedemptions(tx, settings, now)
	if err != nil {
		return err
	}
	if len(codes) != len(names) {
		return common.NewMessage("A selected redemption code is unavailable")
	}
	for _, code := range codes {
		if welfarePrizeLabel(code.Name) != "" {
			return common.NewMessage("A selected redemption code is unavailable")
		}
	}
	return nil
}

func loadWelfareWheelStock(tx *gorm.DB, now int64, settings []WelfareWheelPrizeSetting, includeManualSecrets bool) (welfareWheelStock, error) {
	legacy, err := welfareLegacyPrizeStock(tx, now)
	if err != nil {
		return nil, err
	}
	stock := make(welfareWheelStock)
	for _, code := range legacy {
		label := welfarePrizeLabel(code.Name)
		stock[label] = append(stock[label], welfareWheelPrizeCode{redemption: code, legacy: true})
	}
	selected, names, err := welfareSelectedRedemptions(tx, settings, now)
	if err != nil {
		return nil, err
	}
	for _, code := range selected {
		if welfarePrizeLabel(code.Name) == "" {
			label := names[code.Id]
			stock[label] = append(stock[label], welfareWheelPrizeCode{redemption: code})
		}
	}
	var manual []WelfareWheelManualCode
	columns := []string{"id", "prize_name"}
	if includeManualSecrets {
		columns = append(columns, "code")
	}
	if err := tx.Select(columns).Where("draw_id IS NULL").Order("id ASC").Find(&manual).Error; err != nil {
		return nil, err
	}
	for _, code := range manual {
		stock[code.PrizeName] = append(stock[code.PrizeName], welfareWheelPrizeCode{manual: code})
	}
	return stock, nil
}
