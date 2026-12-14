package model

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type WelfareSpendTier struct {
	ThresholdUSD string `json:"threshold_usd"`
	Draws        int    `json:"draws"`
}

type WelfareSpendTierProgress struct {
	WelfareSpendTier
	ThresholdQuota int `json:"threshold_quota"`
}

type WelfareEvent struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	DailyDraws int    `json:"daily_draws"`
}

var welfareSpendAmount = regexp.MustCompile(`^[0-9]{1,32}(\.[0-9]{1,2})?$`)

func (s WelfareWheelEligibilitySettings) activityRules() ([]WelfareSpendTierProgress, error) {
	const maxRules = 32
	const maxDraws = 10000
	if len(s.Events) > maxRules {
		return nil, common.NewMessage("Invalid seasonal events")
	}
	eventIDs := make(map[string]bool, len(s.Events))
	total := 0
	for _, event := range s.Events {
		_, startErr := time.Parse(time.DateOnly, event.StartDate)
		_, endErr := time.Parse(time.DateOnly, event.EndDate)
		if strings.TrimSpace(event.ID) == "" || len(event.ID) > 64 || eventIDs[event.ID] ||
			strings.TrimSpace(event.Title) == "" || utf8.RuneCountInString(event.Title) > 80 ||
			startErr != nil || endErr != nil || event.EndDate < event.StartDate ||
			event.DailyDraws <= 0 || event.DailyDraws > maxDraws-total {
			return nil, common.NewMessage("Invalid seasonal events")
		}
		eventIDs[event.ID] = true
		total += event.DailyDraws
	}
	if len(s.SpendTiers) > maxRules {
		return nil, common.NewMessage("Invalid daily spending tiers")
	}
	tiers := make([]WelfareSpendTierProgress, 0, len(s.SpendTiers))
	total = 0
	previousUSD := decimal.Zero
	for _, tier := range s.SpendTiers {
		if !welfareSpendAmount.MatchString(tier.ThresholdUSD) || tier.Draws <= 0 || tier.Draws > maxDraws-total ||
			common.QuotaPerUnit <= 0 || math.IsNaN(common.QuotaPerUnit) || math.IsInf(common.QuotaPerUnit, 0) {
			return nil, common.NewMessage("Invalid daily spending tiers")
		}
		dollars, err := decimal.NewFromString(tier.ThresholdUSD)
		if err != nil || !dollars.GreaterThan(previousUSD) {
			return nil, common.NewMessage("Invalid daily spending tiers")
		}
		// 向上取整，保证达到门槛所需的最小额度不会少算。
		quota, err := common.WalletQuotaFromDecimalStrict(dollars.Mul(decimal.NewFromFloat(common.QuotaPerUnit)).Ceil())
		if err != nil {
			return nil, common.NewMessage("Invalid daily spending tiers")
		}
		tiers = append(tiers, WelfareSpendTierProgress{WelfareSpendTier: tier, ThresholdQuota: quota})
		previousUSD = dollars
		total += tier.Draws
	}
	return tiers, nil
}

func (s WelfareWheelEligibilitySettings) seasonalDraws(date string) int {
	total := 0
	for _, event := range s.Events {
		if event.StartDate <= date && date <= event.EndDate {
			total += event.DailyDraws
		}
	}
	return total
}

// 按转盘的站点自然日读取实付消费日账。当天退款超过消费时，进度最低为零。
func welfareDailySpend(tx *gorm.DB, userID int, now time.Time) (int, error) {
	var day UserPaidConsumptionDay
	err := tx.Select("delta").Where("user_id = ? AND day_start = ?", userID, localDayStart(now.Unix())).Find(&day).Error
	return max(0, day.Delta), err
}

func welfareTaskProgress(tx *gorm.DB, userID int, now time.Time, tiers []WelfareSpendTierProgress) (spend, earned int, err error) {
	if len(tiers) == 0 {
		return 0, 0, nil
	}
	spend, err = welfareDailySpend(tx, userID, now)
	if err != nil {
		return 0, 0, err
	}
	for _, tier := range tiers {
		if spend < tier.ThresholdQuota {
			break
		}
		earned += tier.Draws
	}
	return spend, earned, nil
}

// 调用方已锁定用户，使用当日已消耗次数生成序号，避免配置变更或并发请求重复发奖。
func reserveWelfareActivityDraw(tx *gorm.DB, userID int, date, drawType string, earned int) (string, error) {
	remaining, err := welfareRemainingDailyDraws(lockForUpdate(tx), userID, date, drawType, earned)
	if err != nil {
		return "", err
	}
	if remaining == 0 {
		if drawType == welfareWheelDrawTask {
			return "", common.NewMessage("No spending challenge draws are available today")
		}
		return "", common.NewMessage("No seasonal draws are available today")
	}
	source := "welfare-wheel-" + drawType + ":" + date + ":" + strconv.Itoa(userID) + ":" + strconv.Itoa(earned-remaining+1)
	return common.GenerateHMAC(source), nil
}
