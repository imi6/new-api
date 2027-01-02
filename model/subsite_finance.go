package model

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strings"

	"github.com/QuantumNous/new-api/common"
	commonRelay "github.com/QuantumNous/new-api/relay/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const SubsiteMoneyScale = 1_000_000

var (
	ErrSubsiteInsufficientQuota          = errors.New("insufficient subsite quota")
	ErrSubsiteFinanceConflict            = errors.New("subsite financial operation conflicts with its existing record")
	ErrSubsiteInvalidFinance             = errors.New("invalid subsite financial operation")
	ErrSubsiteTransferTargetUnavailable  = errors.New("subsite transfer target is unavailable")
	ErrSubsiteTransferSelf               = errors.New("subsite owner cannot transfer to self")
	ErrSubsiteOperatingLimitExceeded     = errors.New("subsite daily operating limit exceeded")
	ErrSubsitePlatformFundingUnavailable = errors.New("subsite platform funding is unavailable")
	ErrSubsiteInactive                   = errors.New("subsite is not active")
)

// SubsiteBalanceCharged 由服务层初始化时注册，在普通个人钱包扣费提交后接收余额变化。
var SubsiteBalanceCharged func(siteID, userID int, before, after int64)

type SubsiteWallet struct {
	SiteID    int `json:"site_id" gorm:"primaryKey;autoIncrement:false"`
	UserID    int `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	Available int `json:"available" gorm:"type:bigint;not null"`
	// 赠金独立于普通钱包，分销消费、团队转账和退款只能使用普通余额。
	BonusAvailable int `json:"bonus_available" gorm:"type:bigint;not null;default:0"`
	BonusHeld      int `json:"-" gorm:"type:bigint;not null;default:0"`
	Held           int `json:"held" gorm:"type:bigint;not null"`
	Disputed       int `json:"disputed" gorm:"-"`
}

func (wallet SubsiteWallet) Spendable() int {
	return max(0, wallet.Available-wallet.Disputed)
}

type SubsiteRechargeBatch struct {
	ID                int64  `json:"id" gorm:"primaryKey"`
	SiteID            int    `json:"site_id" gorm:"not null;index:idx_subsite_batch_wallet,priority:1"`
	UserID            int    `json:"user_id" gorm:"not null;index:idx_subsite_batch_wallet,priority:2"`
	OrderNo           string `json:"order_no" gorm:"size:100;not null;uniqueIndex"`
	Source            string `json:"source" gorm:"size:16;not null"`
	Currency          string `json:"currency" gorm:"size:12;not null"`
	PaidMinor         int64  `json:"paid_minor" gorm:"type:bigint;not null"`
	NetUnits          int64  `json:"net_units" gorm:"type:bigint;not null"`
	NetLossUnits      int64  `json:"net_loss_units" gorm:"type:bigint;not null;default:0"`
	ClearedAt         int64  `json:"cleared_at" gorm:"type:bigint;not null"`
	DisputedAt        int64  `json:"disputed_at" gorm:"type:bigint;not null;default:0"`
	OriginalQuota     int    `json:"original_quota" gorm:"type:bigint;not null"`
	Available         int    `json:"available" gorm:"type:bigint;not null"`
	Held              int    `json:"held" gorm:"type:bigint;not null"`
	Consumed          int    `json:"consumed" gorm:"type:bigint;not null"`
	Refunded          int    `json:"refunded" gorm:"type:bigint;not null"`
	Transferred       int    `json:"transferred" gorm:"type:bigint;not null;default:0"`
	OriginBatchID     int64  `json:"-" gorm:"not null;default:0;index"`
	CorrectionBatchID int64  `json:"-" gorm:"not null;default:0;index"`
	CreatedAt         int64  `json:"created_at" gorm:"autoCreateTime:false"`
}

type SubsiteTopUpCredit struct {
	SiteID, UserID, Quota          int
	OrderNo, Currency              string
	PaidMinor, NetUnits, ClearedAt int64
}

type SubsiteWalletHold struct {
	ID                   int64  `gorm:"primaryKey"`
	SiteID               int    `gorm:"not null;index"`
	UserID               int    `gorm:"not null;index"`
	TeamID               int    `gorm:"not null;default:0;index"`
	TokenID              int    `gorm:"not null;default:0"`
	Reference            string `gorm:"size:100;not null;uniqueIndex"`
	Status               string `gorm:"size:16;not null"`
	InitialQuota         int    `gorm:"type:bigint;not null"`
	BonusOnly            bool   `gorm:"not null;default:false"`
	Quota                int    `gorm:"type:bigint;not null"`
	OwnerID              int    `gorm:"not null"`
	SettlementDays       int    `gorm:"not null"`
	CommissionBPS        int    `gorm:"not null"`
	RebateInviterID      int    `gorm:"not null;default:0"`
	RebatePlatformFunded bool   `gorm:"not null;default:false"`
	RebatePlatformBPS    int    `gorm:"not null;default:0"`
	RebateBPS            int    `gorm:"not null;default:0"`
	RebateDailyLimit     int    `gorm:"type:bigint;not null;default:0"`
	RebateTotalLimit     int    `gorm:"type:bigint;not null;default:0"`
	FloorUnits           int64  `gorm:"type:bigint;not null"`
	ProcurementUnits     int64  `gorm:"type:bigint;not null"`
	CommissionEligible   bool   `gorm:"not null"`
	GroupID              int
	GroupName            string `gorm:"size:191"`
	QuoteRevision        int64
	RetailRatio          float64
	FloorRatio           float64
	CreatedAt            int64  `gorm:"autoCreateTime:false"`
	FinishedAt           int64  `gorm:"not null;default:0"`
	PendingSettlement    string `json:"-" gorm:"type:text"`
	PricingSnapshot      string `json:"-" gorm:"type:text"`
	LeaseUntil           int64  `gorm:"not null;default:0"`
	TaskID               int64  `gorm:"not null;default:0"`
	ReviewedBy           int    `gorm:"not null;default:0"`
	ReviewEvidence       string `gorm:"type:text"`
}

type SubsiteWalletAllocation struct {
	ID             int64 `gorm:"primaryKey"`
	HoldID         int64 `gorm:"not null;uniqueIndex:idx_subsite_hold_batch,priority:1"`
	BatchID        int64 `gorm:"not null;uniqueIndex:idx_subsite_hold_batch,priority:2;index"`
	Quota          int   `gorm:"type:bigint;not null"`
	Consumed       int   `gorm:"type:bigint;not null"`
	ConsumedBefore int   `gorm:"type:bigint;not null"`
	ReversedQuota  int   `gorm:"type:bigint;not null;default:0"`
}

type SubsiteUsageSettlement struct {
	SiteID, UserID, Quota        int
	Reference                    string
	FloorUnits, ProcurementUnits int64
	CommissionEligible           bool
	GroupID                      int
	GroupName                    string
	QuoteRevision                int64
	RetailRatio, FloorRatio      float64
	TokenID                      int
	TaskID                       int64 `json:"task_id,omitempty"`
	TrackUsage                   bool  `json:"track_usage,omitempty"`
	ChannelID                    int   `json:"channel_id,omitempty"`
}

func validSubsiteFinancialReference(ref string) bool {
	return ref != "" && len(ref) <= 100 && ref == strings.TrimSpace(ref)
}

func validSubsiteMoney(units int64) bool {
	return units >= 0 && units <= common.MaxWalletQuota
}

// subsiteProportion 对非负定点金额分摊，乘积以大整数计算以避免中间值溢出。
func subsiteProportion(units, part, total int64) int64 {
	var value big.Int
	value.Mul(big.NewInt(units), big.NewInt(part))
	return value.Quo(&value, big.NewInt(total)).Int64()
}

func lockSubsiteWallet(tx *gorm.DB, siteID, userID int, create bool) (*SubsiteWallet, error) {
	if create {
		wallet := SubsiteWallet{SiteID: siteID, UserID: userID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&wallet).Error; err != nil {
			return nil, err
		}
	}
	var wallet SubsiteWallet
	err := lockForUpdate(tx).Where("site_id = ? AND user_id = ?", siteID, userID).First(&wallet).Error
	return &wallet, err
}

func GetSubsiteWallet(siteID, userID int) (*SubsiteWallet, error) {
	if siteID <= 0 || userID <= 0 {
		return nil, ErrSubsiteInvalidFinance
	}
	if err := checkSubsiteWalletMember(DB, siteID, userID, false); err != nil {
		return nil, err
	}
	return readSubsiteWallet(DB, siteID, userID)
}

func readSubsiteWallet(db *gorm.DB, siteID, userID int) (*SubsiteWallet, error) {
	wallet := SubsiteWallet{SiteID: siteID, UserID: userID}
	err := db.Where("site_id = ? AND user_id = ?", siteID, userID).Take(&wallet).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &wallet, nil
	}
	if err != nil {
		return nil, err
	}
	var disputed int
	if err := db.Model(&SubsiteRechargeBatch{}).Where("site_id = ? AND user_id = ? AND disputed_at > 0 AND available > 0", siteID, userID).
		Select("COALESCE(SUM(available), 0)").Scan(&disputed).Error; err != nil {
		return nil, err
	}
	wallet.Disputed = min(wallet.Available, disputed)
	return &wallet, nil
}

func checkSubsiteWalletMember(tx *gorm.DB, siteID, userID int, active bool) error {
	var user User
	if err := tx.Select("id", "home_site_id", "status").First(&user, userID).Error; err != nil {
		return err
	}
	if user.HomeSiteID != siteID || (active && user.Status != common.UserStatusEnabled) {
		return ErrSubsiteInvalidFinance
	}
	return nil
}

// CreditSubsiteTopUpTx 与经核验的原支付单同事务入账。
func CreditSubsiteTopUpTx(tx *gorm.DB, input SubsiteTopUpCredit) error {
	if input.SiteID <= 0 || input.UserID <= 0 || input.Quota <= 0 || input.Quota > common.MaxWalletQuota ||
		!validSubsiteFinancialReference(input.OrderNo) || len(input.Currency) < 3 || len(input.Currency) > 12 ||
		!validSubsiteMoney(input.PaidMinor) || input.PaidMinor == 0 || !validSubsiteMoney(input.NetUnits) ||
		(input.ClearedAt == 0 && input.NetUnits != 0) || input.ClearedAt < 0 || input.ClearedAt > common.GetTimestamp() {
		return ErrSubsiteInvalidFinance
	}
	wallet, err := lockSubsiteWallet(tx, input.SiteID, input.UserID, true)
	if err != nil {
		return err
	}
	var previous SubsiteRechargeBatch
	err = tx.Where("order_no = ?", input.OrderNo).First(&previous).Error
	if err == nil {
		if previous.SiteID != input.SiteID || previous.UserID != input.UserID || previous.OriginalQuota != input.Quota ||
			previous.PaidMinor != input.PaidMinor || previous.Currency != input.Currency ||
			(input.ClearedAt != 0 && (previous.ClearedAt != input.ClearedAt || previous.NetUnits != input.NetUnits)) {
			return ErrSubsiteFinanceConflict
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if input.Quota > common.MaxWalletQuota-wallet.Available-wallet.Held {
		return ErrWalletQuotaLimitExceeded
	}
	if err := checkSubsiteWalletMember(tx, input.SiteID, input.UserID, false); err != nil {
		return err
	}
	batch := SubsiteRechargeBatch{SiteID: input.SiteID, UserID: input.UserID, OrderNo: input.OrderNo, Currency: input.Currency,
		Source: "payment", PaidMinor: input.PaidMinor, NetUnits: input.NetUnits, ClearedAt: input.ClearedAt, OriginalQuota: input.Quota,
		Available: input.Quota, CreatedAt: common.GetTimestamp()}
	if err := tx.Create(&batch).Error; err != nil {
		return err
	}
	return tx.Model(wallet).Update("available", wallet.Available+input.Quota).Error
}

// MarkSubsiteRechargeCleared 保存来自支付清算的固定净额和完成时间。
func MarkSubsiteRechargeCleared(siteID, actorID int, orderNo string, netUnits, clearedAt int64) error {
	if siteID <= 0 || actorID <= 0 || !validSubsiteFinancialReference(orderNo) || !validSubsiteMoney(netUnits) || clearedAt <= 0 || clearedAt > common.GetTimestamp() {
		return ErrSubsiteInvalidFinance
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, siteID).Error; err != nil {
			return err
		}
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND order_no = ? AND source = ? AND user_id > 0 AND origin_batch_id = 0", siteID, orderNo, "payment").First(&batch).Error; err != nil {
			return err
		}
		if batch.ClearedAt != 0 {
			if batch.ClearedAt == clearedAt && batch.NetUnits == netUnits {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		if err := tx.Model(&batch).Updates(map[string]any{"cleared_at": clearedAt, "net_units": netUnits}).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: "recharge_clear", SubjectID: int(batch.ID)}).Error
	})
}

func reserveSubsiteBatches(tx *gorm.DB, wallet *SubsiteWallet, hold *SubsiteWalletHold, quota int) error {
	if quota == 0 {
		return nil
	}
	if wallet.Available < quota {
		return ErrSubsiteInsufficientQuota
	}
	remaining := quota
	var afterID int64
	for remaining > 0 {
		var batches []SubsiteRechargeBatch
		if err := lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND id > ? AND available > 0 AND disputed_at = 0", wallet.SiteID, wallet.UserID, afterID).
			Order("id ASC").Limit(32).Find(&batches).Error; err != nil {
			return err
		}
		if len(batches) == 0 {
			return ErrSubsiteInsufficientQuota
		}
		for _, batch := range batches {
			part := min(remaining, batch.Available)
			if err := tx.Model(&batch).Updates(map[string]any{"available": batch.Available - part, "held": batch.Held + part}).Error; err != nil {
				return err
			}
			updated := tx.Model(&SubsiteWalletAllocation{}).Where("hold_id = ? AND batch_id = ?", hold.ID, batch.ID).
				Update("quota", gorm.Expr("quota + ?", part))
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected == 0 {
				allocation := SubsiteWalletAllocation{HoldID: hold.ID, BatchID: batch.ID, Quota: part}
				if err := tx.Create(&allocation).Error; err != nil {
					return err
				}
			}
			remaining -= part
			afterID = batch.ID
			if remaining == 0 {
				break
			}
		}
	}
	wallet.Available -= quota
	wallet.Held += quota
	return tx.Model(wallet).Updates(map[string]any{"available": wallet.Available, "held": wallet.Held}).Error
}

var ErrSubsiteTokenQuota = errors.New("subsite API key quota is unavailable")

func ReserveSubsiteQuota(siteID, userID int, reference string, quota, teamID, tokenID int, quote ...commonRelay.SubsiteRequestQuote) error {
	if siteID <= 0 || userID <= 0 || quota < 0 || quota > common.MaxWalletQuota || !validSubsiteFinancialReference(reference) {
		return ErrSubsiteInvalidFinance
	}
	var pricingSnapshot string
	var selfOperated, bonusOnly bool
	if len(quote) > 0 {
		selfOperated, bonusOnly = quote[0].SelfOperated, quote[0].BonusOnly
		if bonusOnly && (!selfOperated || teamID != 0) {
			return ErrSubsiteInvalidFinance
		}
		body, err := common.Marshal(quote[0])
		if err != nil {
			return err
		}
		pricingSnapshot = string(body)
	}
	var tokenKey string
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		walletUserID := userID
		if teamID > 0 {
			team, member, err := subsiteTeamMembership(tx, siteID, userID, teamID)
			if err != nil {
				return err
			}
			if team.Status != SubsiteActive || member.Status != SubsiteActive {
				return ErrSubsiteConflict
			}
			walletUserID = -teamID
		}
		wallet, err := lockSubsiteWallet(tx, siteID, walletUserID, true)
		if err != nil {
			return err
		}
		var hold SubsiteWalletHold
		err = tx.Where("reference = ?", reference).First(&hold).Error
		if err == nil {
			if hold.SiteID != siteID || hold.UserID != userID || hold.TeamID != teamID || hold.TokenID != tokenID || hold.InitialQuota != quota || hold.Status != "held" || hold.BonusOnly != bonusOnly {
				return ErrSubsiteFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if site.Status != SubsiteActive || site.OwnerID <= 0 || site.CommissionBPS < 0 || site.CommissionBPS > 10000 || site.SettlementDays < 0 || site.SettlementDays > 365 {
			return ErrSubsiteInvalidFinance
		}
		if err := checkSubsiteWalletMember(tx, siteID, userID, true); err != nil {
			return err
		}
		open := tx.Model(&SubsiteWalletHold{}).Where("site_id = ? AND team_id = ? AND status = ? AND bonus_only = ? AND pending_settlement <> ''",
			siteID, teamID, "held", bonusOnly)
		if teamID == 0 {
			open = open.Where("user_id = ?", userID)
		}
		var awaiting int64
		if err := open.Count(&awaiting).Error; err != nil {
			return err
		}
		if awaiting > 0 {
			return ErrSubsiteInsufficientQuota
		}
		hold = SubsiteWalletHold{SiteID: siteID, UserID: userID, TeamID: teamID, TokenID: tokenID, Reference: reference, Status: "held", InitialQuota: quota,
			Quota: quota, OwnerID: site.OwnerID, CommissionBPS: site.CommissionBPS, SettlementDays: site.SettlementDays, CreatedAt: common.GetTimestamp(),
			LeaseUntil: common.GetTimestamp() + subsiteHoldLeaseSeconds, PricingSnapshot: pricingSnapshot, PendingSettlement: "", BonusOnly: bonusOnly}
		if site.MixedRebates && teamID == 0 && !selfOperated {
			if err := snapshotSubsiteRebateTx(tx, &hold); err != nil {
				return err
			}
		}
		if teamID > 0 {
			if err := checkSubsiteTeamQuota(tx, &hold, quota); err != nil {
				return err
			}
		}
		if err := tx.Create(&hold).Error; err != nil {
			return err
		}
		if bonusOnly {
			if err := changeSubsiteBonusHold(tx, wallet, quota, 0); err != nil {
				return err
			}
		} else if err := reserveSubsiteBatches(tx, wallet, &hold, quota); err != nil {
			return err
		}
		tokenKey, err = adjustSubsiteTokenQuotaTx(tx, &hold, quota, true)
		return err
	})
	if err == nil {
		syncSubsiteTokenQuota(tokenKey)
	}
	return err
}

// changeSubsiteBonusHold 调整赠金冻结，完成结算时将已用赠金直接从冻结中扣除。
func changeSubsiteBonusHold(tx *gorm.DB, wallet *SubsiteWallet, heldDelta, consumed int) error {
	if heldDelta == 0 && consumed == 0 {
		return nil
	}
	availableDelta := -heldDelta - consumed
	if wallet.BonusAvailable+availableDelta < 0 {
		return ErrSubsiteInsufficientQuota
	}
	if wallet.BonusHeld+heldDelta < 0 {
		return ErrSubsiteFinanceConflict
	}
	return tx.Model(wallet).Updates(map[string]any{
		"bonus_available": wallet.BonusAvailable + availableDelta,
		"bonus_held":      wallet.BonusHeld + heldDelta,
	}).Error
}

// adjustSubsiteTokenQuotaTx 将令牌和资金预扣放到同一个主库事务。
func adjustSubsiteTokenQuotaTx(tx *gorm.DB, hold *SubsiteWalletHold, debit int, reserve bool) (string, error) {
	if hold.TokenID <= 0 || debit == 0 && !reserve {
		return "", nil
	}
	var token Token
	query := lockForUpdate(tx).Select("id", "key", "status", "remain_quota", "unlimited_quota").
		Where("user_id = ? AND site_id = ? AND team_id = ?", hold.UserID, hold.SiteID, hold.TeamID)
	if err := query.First(&token, hold.TokenID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if reserve {
				return "", ErrSubsiteTokenQuota
			}
			return "", nil
		}
		return "", err
	}
	if reserve && (token.Status != common.TokenStatusEnabled || !token.UnlimitedQuota && debit > token.RemainQuota) {
		return "", ErrSubsiteTokenQuota
	}
	if debit == 0 {
		return "", nil
	}
	err := tx.Model(&token).Updates(map[string]any{"remain_quota": gorm.Expr("remain_quota - ?", debit),
		"used_quota": gorm.Expr("used_quota + ?", debit), "accessed_time": common.GetTimestamp()}).Error
	return token.Key, err
}

func syncSubsiteTokenQuota(key string) {
	// 主库已提交，删除缓存避免对并发加载的最新余额重复应用变化。
	if err := invalidateTokenCacheForMutation(key); err != nil {
		common.SysError(common.LogText("failed to invalidate subsite token quota cache: %s", err.Error()))
	}
}

func lockSubsiteUsage(tx *gorm.DB, siteID, userID int, reference string) (*SubsiteWallet, *SubsiteWalletHold, error) {
	var hold SubsiteWalletHold
	query := tx.Where("site_id = ? AND user_id = ? AND reference = ?", siteID, userID, reference)
	if err := query.Select("team_id").Take(&hold).Error; err != nil {
		return nil, nil, err
	}
	walletUserID := userID
	if hold.TeamID > 0 {
		walletUserID = -hold.TeamID
	}
	wallet, err := lockSubsiteWallet(tx, siteID, walletUserID, false)
	if err != nil {
		return nil, nil, err
	}
	err = lockForUpdate(tx).Where("site_id = ? AND user_id = ? AND reference = ?", siteID, userID, reference).Take(&hold).Error
	return wallet, &hold, err
}

func ReleaseSubsiteQuota(siteID, userID int, reference string) error {
	return finishSubsiteHold(SubsiteUsageSettlement{SiteID: siteID, UserID: userID, Reference: reference}, true)
}

func ReleaseSubsiteTaskQuota(siteID, userID int, reference string, taskID int64) error {
	if taskID <= 0 {
		return ErrSubsiteInvalidFinance
	}
	return finishSubsiteHold(SubsiteUsageSettlement{SiteID: siteID, UserID: userID, Reference: reference, TaskID: taskID}, true)
}

// ResizeSubsiteQuota 调整原预扣，调整后仍沿用原请求与站点资金政策快照。
func ResizeSubsiteQuota(siteID, userID int, reference string, quota int, quote ...commonRelay.SubsiteRequestQuote) error {
	if siteID <= 0 || userID <= 0 || quota < 0 || quota > common.MaxWalletQuota || !validSubsiteFinancialReference(reference) {
		return ErrSubsiteInvalidFinance
	}
	var tokenKey string
	err := DB.Transaction(func(tx *gorm.DB) error {
		wallet, hold, err := lockSubsiteUsage(tx, siteID, userID, reference)
		if err != nil {
			return err
		}
		if hold.Status != "held" || hold.TaskID != 0 || hold.PendingSettlement != "" {
			return ErrSubsiteFinanceConflict
		}
		if hold.TeamID > 0 {
			if err := checkSubsiteTeamQuota(tx, hold, quota); err != nil {
				return err
			}
		}
		if len(quote) > 0 {
			if hold.BonusOnly != quote[0].BonusOnly {
				return ErrSubsiteFinanceConflict
			}
			body, err := common.Marshal(quote[0])
			if err != nil {
				return err
			}
			if hold.PricingSnapshot != string(body) {
				if err := tx.Model(hold).Update("pricing_snapshot", string(body)).Error; err != nil {
					return err
				}
			}
		}
		delta := quota - hold.Quota
		if delta == 0 {
			return nil
		}
		if hold.BonusOnly {
			if err := changeSubsiteBonusHold(tx, wallet, delta, 0); err != nil {
				return err
			}
		} else if delta >= 0 {
			if err := reserveSubsiteBatches(tx, wallet, hold, delta); err != nil {
				return err
			}
		} else {
			remaining := -delta
			var allocations []SubsiteWalletAllocation
			if err := tx.Where("hold_id = ? AND quota > 0", hold.ID).Order("batch_id DESC").Find(&allocations).Error; err != nil {
				return err
			}
			for _, allocation := range allocations {
				part := min(remaining, allocation.Quota)
				result := tx.Model(&SubsiteRechargeBatch{}).Where("id = ? AND site_id = ? AND user_id = ? AND held >= ?", allocation.BatchID, siteID, wallet.UserID, part).
					Updates(map[string]any{"available": gorm.Expr("available + ?", part), "held": gorm.Expr("held - ?", part)})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return ErrSubsiteFinanceConflict
				}
				if err := tx.Model(&allocation).Update("quota", allocation.Quota-part).Error; err != nil {
					return err
				}
				remaining -= part
				if remaining == 0 {
					break
				}
			}
			if remaining != 0 || wallet.Held < -delta {
				return ErrSubsiteFinanceConflict
			}
			if err := tx.Model(wallet).Updates(map[string]any{"available": wallet.Available - delta, "held": wallet.Held + delta}).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(hold).Update("quota", quota).Error; err != nil {
			return err
		}
		tokenKey, err = adjustSubsiteTokenQuotaTx(tx, hold, delta, delta > 0)
		return err
	})
	if err == nil {
		syncSubsiteTokenQuota(tokenKey)
	}
	return err
}

func SettleSubsiteQuota(input SubsiteUsageSettlement) error {
	return finishSubsiteHold(input, false)
}

// SettleOrStageSubsiteQuota 在同一站点锁内结算，余额不足时提交已确认用量。
func SettleOrStageSubsiteQuota(input SubsiteUsageSettlement) error {
	return applySubsiteHold(input, false, true)
}

// StageSubsiteSettlement 保留已确认的上游用量，待补扣时仍保留原占用与报价。
func StageSubsiteSettlement(input SubsiteUsageSettlement) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		return stageSubsiteSettlementTx(tx, input)
	})
}

func stageSubsiteSettlementTx(tx *gorm.DB, input SubsiteUsageSettlement) error {
	_, hold, err := lockSubsiteUsage(tx, input.SiteID, input.UserID, input.Reference)
	if err != nil {
		return err
	}
	if hold.TaskID != 0 && hold.TaskID != input.TaskID {
		return ErrSubsiteFinanceConflict
	}
	input.TaskID = hold.TaskID
	body, err := common.Marshal(input)
	if err != nil {
		return err
	}
	if hold.PendingSettlement == string(body) {
		return nil
	}
	if hold.Status != "held" || hold.PendingSettlement != "" {
		return ErrSubsiteFinanceConflict
	}
	return tx.Model(hold).Updates(map[string]any{"pending_settlement": string(body), "lease_until": 0}).Error
}

func RetrySubsiteSettlements(ctx context.Context) error {
	var lastID int64
	var failures []error
	now := common.GetTimestamp()
	for {
		var holds []SubsiteWalletHold
		if err := DB.WithContext(ctx).Select("id", "pending_settlement").
			Where("status = ? AND pending_settlement <> '' AND created_at < ? AND id > ?", "held", now-60, lastID).
			Order("id ASC").Limit(100).Find(&holds).Error; err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(holds) == 0 {
			return errors.Join(failures...)
		}
		for _, hold := range holds {
			lastID = hold.ID
			var entry SubsiteUsageSettlement
			if err := common.UnmarshalJsonStr(hold.PendingSettlement, &entry); err != nil {
				failures = append(failures, err)
				continue
			}
			if err := SettleSubsiteQuota(entry); err != nil && !errors.Is(err, ErrSubsiteInsufficientQuota) && !errors.Is(err, ErrSubsiteTokenQuota) {
				failures = append(failures, err)
			}
		}
	}
}

func finishSubsiteHold(input SubsiteUsageSettlement, release bool, review ...subsiteHoldReview) error {
	return applySubsiteHold(input, release, false, review...)
}

func applySubsiteHold(input SubsiteUsageSettlement, release, stageOnFailure bool, review ...subsiteHoldReview) error {
	if input.SiteID <= 0 || input.UserID <= 0 || input.Quota < 0 || input.Quota > common.MaxWalletQuota ||
		!validSubsiteFinancialReference(input.Reference) || !validSubsiteMoney(input.FloorUnits) || !validSubsiteMoney(input.ProcurementUnits) {
		return ErrSubsiteInvalidFinance
	}
	var tokenKey string
	onBalanceCharged := SubsiteBalanceCharged
	var balanceBefore, balanceAfter int64
	settle := func(tx *gorm.DB) error {
		input := input
		wallet, hold, err := lockSubsiteUsage(tx, input.SiteID, input.UserID, input.Reference)
		if err != nil {
			return err
		}
		if len(review) == 0 && hold.TaskID != 0 && hold.TaskID != input.TaskID {
			return ErrSubsiteFinanceConflict
		}
		input.TaskID = hold.TaskID
		waive := false
		if len(review) > 0 {
			request := review[0]
			waive = request.waive
			if hold.ID != request.id {
				return ErrSubsiteFinanceConflict
			}
			if hold.ReviewedBy != 0 {
				if hold.ReviewedBy == request.actor && hold.ReviewEvidence == request.evidence &&
					((release && hold.Status == "released") || (!release && hold.Status == "settled" &&
						(waive && hold.PendingSettlement != "" || !waive && hold.PendingSettlement == "" && hold.Quota == input.Quota))) {
					return nil
				}
				return ErrSubsiteFinanceConflict
			}
			var pending SubsiteUsageSettlement
			if waive {
				if hold.Status != "held" || common.UnmarshalJsonStr(hold.PendingSettlement, &pending) != nil ||
					pending.Quota <= hold.Quota || pending.TaskID != hold.TaskID ||
					(hold.TaskID == 0 && hold.LeaseUntil > common.GetTimestamp()) {
					return ErrSubsiteFinanceConflict
				}
				input.Quota = hold.Quota
				input.TrackUsage = pending.TrackUsage
				input.ChannelID = pending.ChannelID
			} else {
				if !subsiteUnknownHoldReviewable(hold, common.GetTimestamp()) {
					return ErrSubsiteFinanceConflict
				}
				linked, err := hasSubsiteHoldTask(tx, hold)
				if err != nil {
					return err
				}
				if linked {
					return ErrSubsiteFinanceConflict
				}
			}
			if !release {
				if hold.PricingSnapshot == "" {
					return ErrSubsiteInvalidFinance
				}
				var quote commonRelay.SubsiteRequestQuote
				if err := common.UnmarshalJsonStr(hold.PricingSnapshot, &quote); err != nil {
					return err
				}
				usage, err := SubsiteUsageForQuote(hold.SiteID, hold.UserID, hold.TokenID, hold.Reference, input.Quota, quote)
				if err != nil {
					return err
				}
				usage.TaskID, usage.TrackUsage, usage.ChannelID = input.TaskID, input.TrackUsage, input.ChannelID
				if waive {
					// 少收用户差额不会减少平台已发生的采购成本。
					usage.FloorUnits, usage.ProcurementUnits = pending.FloorUnits, pending.ProcurementUnits
				}
				input = usage
			}
			if err := tx.Model(hold).Updates(map[string]any{"reviewed_by": request.actor, "review_evidence": request.evidence}).Error; err != nil {
				return err
			}
			action := "wallet_hold_settle"
			if release {
				action = "wallet_hold_release"
			} else if waive {
				action = "wallet_hold_waive"
			}
			if err := tx.Create(&SubsiteAudit{SiteID: hold.SiteID, ActorID: request.actor, Action: action, SubjectID: int(hold.ID)}).Error; err != nil {
				return err
			}
		}
		if !release && hold.TokenID != input.TokenID {
			return ErrSubsiteFinanceConflict
		}
		if hold.Status == "held" && hold.PendingSettlement != "" && !waive {
			data, err := common.Marshal(input)
			if err != nil {
				return err
			}
			if release || string(data) != hold.PendingSettlement {
				return ErrSubsiteFinanceConflict
			}
		}
		if !release && !hold.BonusOnly && hold.TaskID == 0 && input.Quota > hold.Quota && hold.PricingSnapshot != "" {
			var quote commonRelay.SubsiteRequestQuote
			if err := common.UnmarshalJsonStr(hold.PricingSnapshot, &quote); err != nil {
				return err
			}
			if quote.UsesLocalTextUsage() {
				// 自营普通余额仅消耗本次已冻结的额度，按封顶金额派生入账字段。
				usage, err := SubsiteUsageForQuote(hold.SiteID, hold.UserID, hold.TokenID, hold.Reference, hold.Quota, quote)
				if err != nil {
					return err
				}
				usage.TaskID, usage.TrackUsage, usage.ChannelID = input.TaskID, input.TrackUsage, input.ChannelID
				input = usage
			}
		}
		if hold.Status != "held" {
			if release && hold.Status == "released" || !release && hold.Status == "settled" && hold.Quota == input.Quota &&
				hold.FloorUnits == input.FloorUnits && hold.ProcurementUnits == input.ProcurementUnits && hold.CommissionEligible == input.CommissionEligible &&
				hold.GroupID == input.GroupID && hold.GroupName == input.GroupName && hold.QuoteRevision == input.QuoteRevision &&
				hold.RetailRatio == input.RetailRatio && hold.FloorRatio == input.FloorRatio {
				return nil
			}
			return ErrSubsiteFinanceConflict
		}
		if input.Quota > hold.Quota && hold.TeamID > 0 {
			if err := checkSubsiteTeamQuota(tx, hold, input.Quota); err != nil {
				return err
			}
		}
		paidQuota := 0
		var disputedAt int64
		if hold.BonusOnly {
			if input.CommissionEligible || input.FloorUnits != 0 || input.ProcurementUnits != 0 {
				return ErrSubsiteFinanceConflict
			}
			if err := changeSubsiteBonusHold(tx, wallet, -hold.Quota, input.Quota); err != nil {
				return err
			}
		} else {
			if onBalanceCharged != nil && !release && hold.TeamID == 0 && input.Quota > 0 {
				// 普通余额包含预扣冻结额度，预扣本身不产生余额提醒。
				balanceBefore = int64(wallet.Available) + int64(wallet.Held)
				balanceAfter = balanceBefore - int64(input.Quota)
			}
			paidQuota, disputedAt, err = finishSubsiteBatches(tx, wallet, hold, input.Quota)
			if err != nil {
				return err
			}
		}
		status := "settled"
		if release {
			status = "released"
		}
		delta := input.Quota - hold.Quota
		if err := tx.Model(hold).Updates(map[string]any{"status": status, "quota": input.Quota, "finished_at": common.GetTimestamp(),
			"floor_units": input.FloorUnits, "procurement_units": input.ProcurementUnits, "commission_eligible": input.CommissionEligible,
			"group_id": input.GroupID, "group_name": input.GroupName, "quote_revision": input.QuoteRevision,
			"retail_ratio": input.RetailRatio, "floor_ratio": input.FloorRatio}).Error; err != nil {
			return err
		}
		tokenKey, err = adjustSubsiteTokenQuotaTx(tx, hold, delta, delta > 0)
		if err != nil {
			return err
		}
		if !release && input.TrackUsage {
			if err := recordSubsiteUsageTx(tx, input.UserID, input.ChannelID, input.Quota); err != nil {
				return err
			}
		}
		if release || paidQuota == 0 || hold.OwnerID == input.UserID {
			return nil
		}
		commissionEligible := input.CommissionEligible && hold.CommissionBPS > 0
		if !commissionEligible && !hold.RebatePlatformFunded {
			return nil
		}
		var gross int64
		if commissionEligible {
			sales, err := SubsiteQuotaToMoneyUnits(input.Quota)
			if err != nil {
				return err
			}
			spread := subsiteProportion(max(0, sales-input.FloorUnits), int64(paidQuota), int64(input.Quota))
			gross = subsiteProportion(spread, int64(hold.CommissionBPS), 10000)
		}
		var rebateQuota int
		var downstreamMinimum int
		if hold.RebateInviterID > 0 && hold.RebateBPS > 0 {
			rules := subsiteReferralRequirements()
			if matchesRebateGroup(input.GroupName, rules.RebateGroups) {
				rebateQuota = int(subsiteProportion(int64(paidQuota), int64(hold.RebateBPS), 10000))
				downstreamMinimum = rules.DownstreamMinimum
			}
		}
		if gross == 0 && (!hold.RebatePlatformFunded || rebateQuota == 0) {
			return nil
		}
		commission := SubsiteCommissionEntry{SiteID: input.SiteID, OwnerID: hold.OwnerID, HoldID: hold.ID,
			Reference: input.Reference, GrossUnits: gross,
			ProcurementUnits: input.ProcurementUnits, AvailableAt: common.GetTimestamp() + int64(hold.SettlementDays)*86400, FrozenAt: disputedAt}
		if err := tx.Create(&commission).Error; err != nil {
			return err
		}
		return recordSubsiteRebateTx(tx, hold, &commission, rebateQuota, downstreamMinimum)
	}
	var settleErr error
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Select("id").First(&site, input.SiteID).Error; err != nil {
			return err
		}
		if !stageOnFailure {
			return settle(tx)
		}
		// 保存点回滚未完成的扣费，外层事务仍持有分站锁。
		settleErr = tx.Transaction(settle)
		if settleErr == nil {
			return nil
		}
		return stageSubsiteSettlementTx(tx, input)
	})
	if err != nil || settleErr != nil {
		return errors.Join(err, settleErr)
	}
	syncSubsiteTokenQuota(tokenKey)
	if balanceBefore > balanceAfter {
		onBalanceCharged(input.SiteID, input.UserID, balanceBefore, balanceAfter)
	}
	return nil
}

func recordSubsiteUsageTx(tx *gorm.DB, userID, channelID, quota int) error {
	if err := applyUserQuotaUsage(tx, userID, quota, 0, 0, 1); err != nil {
		return err
	}
	if channelID <= 0 || quota == 0 {
		return nil
	}
	return tx.Model(&Channel{}).Where("id = ?", channelID).
		UpdateColumn("used_quota", gorm.Expr("used_quota + ?", quota)).Error
}

func finishSubsiteBatches(tx *gorm.DB, wallet *SubsiteWallet, hold *SubsiteWalletHold, quota int) (paidQuota int, disputedAt int64, err error) {
	heldQuota := max(hold.Quota, quota)
	if err := reserveSubsiteBatches(tx, wallet, hold, heldQuota-hold.Quota); err != nil {
		return 0, 0, err
	}
	var allocations []SubsiteWalletAllocation
	if err := tx.Where("hold_id = ?", hold.ID).Order("batch_id ASC").Find(&allocations).Error; err != nil {
		return 0, 0, err
	}
	remaining := quota
	for i := range allocations {
		allocation := &allocations[i]
		var batch SubsiteRechargeBatch
		if err := lockForUpdate(tx).First(&batch, allocation.BatchID).Error; err != nil {
			return 0, 0, err
		}
		if batch.Held < allocation.Quota || batch.SiteID != hold.SiteID || batch.UserID != wallet.UserID {
			return 0, 0, ErrSubsiteFinanceConflict
		}
		part := min(remaining, allocation.Quota)
		if batch.Source == "payment" {
			paidQuota += part
			if part > 0 && batch.DisputedAt > 0 {
				disputedAt = batch.DisputedAt
			}
		}
		// 保存每笔消费对应的充值批次份额，供退款和拒付核对。
		if err := tx.Model(allocation).Updates(map[string]any{"consumed": part, "consumed_before": batch.Consumed}).Error; err != nil {
			return 0, 0, err
		}
		if err := tx.Model(&batch).Updates(map[string]any{"held": batch.Held - allocation.Quota,
			"available": batch.Available + allocation.Quota - part, "consumed": batch.Consumed + part}).Error; err != nil {
			return 0, 0, err
		}
		remaining -= part
	}
	if remaining != 0 || wallet.Held < heldQuota {
		return 0, 0, ErrSubsiteFinanceConflict
	}
	err = tx.Model(wallet).Updates(map[string]any{"available": wallet.Available + heldQuota - quota, "held": wallet.Held - heldQuota}).Error
	return paidQuota, disputedAt, err
}

func SubsiteQuotaToMoneyUnits(quota int) (int64, error) {
	if quota < 0 || quota > common.MaxWalletQuota || common.QuotaPerUnit <= 0 || math.IsNaN(common.QuotaPerUnit) || math.IsInf(common.QuotaPerUnit, 0) {
		return 0, ErrSubsiteInvalidFinance
	}
	units, _ := decimal.NewFromInt(int64(quota)).Mul(decimal.NewFromInt(SubsiteMoneyScale)).QuoRem(decimal.NewFromFloat(common.QuotaPerUnit), 0)
	result, err := common.WalletQuotaFromDecimalStrict(units)
	return int64(result), err
}
