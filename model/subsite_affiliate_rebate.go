package model

import (
	"errors"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const subsiteReferralReward = "consume_rebate"
const subsiteReferralEligibilityRetrySeconds = 5 * 60

type subsiteRebateWalletChanges map[int]struct{}

func (changes subsiteRebateWalletChanges) invalidate() {
	for ownerID := range changes {
		if err := invalidateUserCache(ownerID); err != nil {
			common.SysError("failed to refresh quota cache after subsite referral settlement")
		}
	}
}

// SubsiteInvitationRebate 将营销预算、受益人及原消费的已付分配关联到同一账项。
type SubsiteInvitationRebate struct {
	HoldID                    int64  `json:"hold_id" gorm:"primaryKey;autoIncrement:false"`
	SiteID                    int    `json:"site_id" gorm:"not null;index"`
	InviteeID                 int    `json:"invitee_id" gorm:"not null"`
	InviterID                 int    `json:"inviter_id" gorm:"not null;index"`
	ProposedQuota             int    `json:"proposed_quota" gorm:"type:bigint;not null"`
	DailyLimit                int    `json:"-" gorm:"type:bigint;not null"`
	TotalLimit                int    `json:"-" gorm:"type:bigint;not null"`
	BusinessDate              string `json:"business_date" gorm:"size:10;not null"`
	GrantQuota                int    `json:"grant_quota" gorm:"type:bigint;not null"`
	GrantUnits                int64  `json:"grant_units" gorm:"type:bigint;not null"`
	ReversedQuota             int    `json:"reversed_quota" gorm:"type:bigint;not null;default:0"`
	RecoveredQuota            int    `json:"recovered_quota" gorm:"type:bigint;not null;default:0"`
	FinishedAt                int64  `json:"finished_at" gorm:"type:bigint;not null"`
	RequestedBPS              int    `gorm:"not null;default:0"`
	PlatformBPS               int    `gorm:"not null;default:0"`
	GrantPaidQuota            int    `gorm:"type:bigint;not null;default:0"`
	OwnerCommissionTransferID int64  `gorm:"type:bigint;not null;default:0"`
	OwnerCommissionUnits      int64  `gorm:"type:bigint;not null;default:0"`
	OwnerPlatformQuota        int    `gorm:"type:bigint;not null;default:0"`
	DownstreamMinimum         *int   `json:"-" gorm:"type:bigint"`
	EligibilityCheckAt        int64  `json:"-" gorm:"type:bigint;not null;default:0;index"`
}

// reverseSubsiteRebateTx 只收回原奖励批次中尚可用的余额，已占用或已花掉的部分单独记损失。
func reverseSubsiteRebateTx(tx *gorm.DB, entry *SubsiteCommissionEntry, rebate *SubsiteInvitationRebate, capUnits int64, quotaCap int, walletChanges subsiteRebateWalletChanges) (int64, int64, error) {
	if rebate.GrantQuota == 0 {
		return 0, 0, nil
	}
	if rebate.ReversedQuota < 0 || rebate.ReversedQuota > rebate.GrantQuota || rebate.RecoveredQuota > rebate.ReversedQuota || rebate.RecoveredQuota < 0 {
		return 0, 0, ErrSubsiteFinanceConflict
	}
	if rebate.RequestedBPS > 0 {
		paid, cleared, err := subsiteClearedRebateQuota(tx, rebate.HoldID, common.GetTimestamp())
		if err != nil {
			return 0, 0, err
		}
		if !cleared || rebate.GrantPaidQuota <= 0 {
			return 0, 0, ErrSubsiteFinanceConflict
		}
		quotaCap = int(subsiteProportion(int64(rebate.GrantQuota), int64(min(paid, rebate.GrantPaidQuota)), int64(rebate.GrantPaidQuota)))
	} else {
		if rebate.GrantUnits == 0 {
			return 0, 0, nil
		}
		allowed := int(subsiteProportion(int64(rebate.GrantQuota), min(capUnits, rebate.GrantUnits), rebate.GrantUnits))
		quotaCap = min(quotaCap, allowed)
	}
	remaining := max(0, rebate.GrantQuota-quotaCap-rebate.ReversedQuota)
	if remaining == 0 {
		return 0, 0, nil
	}
	var origin SubsiteRechargeBatch
	if err := tx.Where("site_id = ? AND user_id = ? AND source = ? AND order_no = ?", rebate.SiteID, rebate.InviterID, subsiteReferralReward,
		"subsite-referral:"+strconv.FormatInt(rebate.HoldID, 10)).Take(&origin).Error; err != nil {
		return 0, 0, err
	}
	var available []SubsiteRechargeBatch
	if err := tx.Where("site_id = ? AND (id = ? OR origin_batch_id = ? OR correction_batch_id = ?) AND available > 0 AND disputed_at = 0",
		rebate.SiteID, origin.ID, origin.ID, origin.ID).Order("id ASC").Find(&available).Error; err != nil {
		return 0, 0, err
	}
	recovered := 0
	for _, batch := range available {
		wallet, err := lockSubsiteWallet(tx, rebate.SiteID, batch.UserID, false)
		if err != nil {
			return 0, 0, err
		}
		part := min(batch.Available, remaining-recovered)
		update := tx.Model(&batch).Where("available >= ? AND disputed_at = 0", part).
			Updates(map[string]any{"available": gorm.Expr("available - ?", part), "refunded": gorm.Expr("refunded + ?", part)})
		if update.Error != nil {
			return 0, 0, update.Error
		}
		if update.RowsAffected != 1 || part > wallet.Available {
			return 0, 0, ErrSubsiteFinanceConflict
		}
		if err := tx.Model(wallet).Update("available", wallet.Available-part).Error; err != nil {
			return 0, 0, err
		}
		recovered += part
		if recovered == remaining {
			break
		}
	}
	if rebate.RequestedBPS > 0 {
		part := func(units int64) int64 {
			total := int64(rebate.GrantQuota)
			before := subsiteProportion(units, int64(rebate.ReversedQuota), total)
			after := subsiteProportion(units, int64(rebate.ReversedQuota+remaining), total)
			return after - before
		}
		if err := restoreSubsiteCommissionTx(tx, rebate.OwnerCommissionTransferID, part(rebate.OwnerCommissionUnits)); err != nil {
			return 0, 0, err
		}
		if quota := int(part(int64(rebate.OwnerPlatformQuota))); quota > 0 {
			if err := creditTopUpQuota(tx, entry.OwnerID, quota, quota, nil); err != nil {
				return 0, 0, err
			}
			walletChanges[entry.OwnerID] = struct{}{}
		}
	}
	before := subsiteProportion(rebate.GrantUnits, int64(rebate.ReversedQuota), int64(rebate.GrantQuota))
	recoveredThrough := subsiteProportion(rebate.GrantUnits, int64(rebate.ReversedQuota+recovered), int64(rebate.GrantQuota))
	reversedThrough := subsiteProportion(rebate.GrantUnits, int64(rebate.ReversedQuota+remaining), int64(rebate.GrantQuota))
	err := tx.Model(rebate).Updates(map[string]any{"reversed_quota": rebate.ReversedQuota + remaining, "recovered_quota": rebate.RecoveredQuota + recovered}).Error
	return recoveredThrough - before, reversedThrough - recoveredThrough, err
}

func (rebate SubsiteInvitationRebate) commissionShare() int64 {
	if rebate.RequestedBPS > 0 {
		return 0
	}
	return rebate.GrantUnits
}

func snapshotSubsiteRebateTx(tx *gorm.DB, hold *SubsiteWalletHold) error {
	policy, err := readSubsiteRewardPolicy(tx, hold.SiteID)
	if err != nil || !policy.referralsEnabled() {
		return err
	}
	var user User
	if err := tx.Select("id", "inviter_id").First(&user, hold.UserID).Error; err != nil {
		return err
	}
	if user.InviterId <= 0 || user.InviterId == hold.UserID || user.InviterId == hold.OwnerID {
		return nil
	}
	var inviter User
	err = tx.Select("id").Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", user.InviterId, hold.SiteID, common.UserStatusEnabled, common.RoleCommonUser).Take(&inviter).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	baseRate := SubsitePlatformRebateBPS()
	rate, err := effectiveSubsiteReferralRate(tx, policy, inviter.Id, baseRate)
	if err != nil || rate == 0 {
		return err
	}
	hold.RebateInviterID = inviter.Id
	hold.RebatePlatformFunded = true
	hold.RebatePlatformBPS = baseRate
	hold.RebateBPS = rate
	hold.RebateDailyLimit = policy.ConsumeRebateDailyLimit
	hold.RebateTotalLimit = policy.ConsumeRebateTotalLimit
	return nil
}

func recordSubsiteRebateTx(tx *gorm.DB, hold *SubsiteWalletHold, entry *SubsiteCommissionEntry, quota, downstreamMinimum int) error {
	if quota == 0 {
		return nil
	}
	now := time.Unix(entry.AvailableAt-int64(hold.SettlementDays)*86400, 0)
	record := SubsiteInvitationRebate{HoldID: hold.ID, SiteID: hold.SiteID, InviteeID: hold.UserID, InviterID: hold.RebateInviterID,
		ProposedQuota: quota, DailyLimit: hold.RebateDailyLimit, TotalLimit: hold.RebateTotalLimit, BusinessDate: CheckinBusinessDate(now)}
	if hold.RebatePlatformFunded {
		record.RequestedBPS = hold.RebateBPS
		record.PlatformBPS = min(hold.RebatePlatformBPS, hold.RebateBPS)
		record.DownstreamMinimum = &downstreamMinimum
	}
	return tx.Create(&record).Error
}

// grantSubsiteRebateTx 返回旧账项从当前消费分润中扣除的金额。
func grantSubsiteRebateTx(tx *gorm.DB, entry *SubsiteCommissionEntry, availableUnits int64, now int64, walletChanges subsiteRebateWalletChanges) (int64, bool, error) {
	var row SubsiteInvitationRebate
	result := tx.Where("hold_id = ? AND site_id = ?", entry.HoldID, entry.SiteID).Find(&row)
	if result.Error != nil {
		return 0, false, result.Error
	}
	if result.RowsAffected == 0 {
		return 0, true, nil
	}
	if row.FinishedAt > 0 {
		if row.RequestedBPS > 0 {
			return 0, true, nil
		}
		return row.GrantUnits, true, nil
	}
	var paidQuota int
	ceiling := row.ProposedQuota
	if row.RequestedBPS > 0 {
		var cleared bool
		var err error
		paidQuota, cleared, err = subsiteClearedRebateQuota(tx, row.HoldID, now)
		if err != nil || !cleared {
			return 0, false, err
		}
		ceiling = int(subsiteProportion(int64(paidQuota), int64(row.RequestedBPS), 10000))
	} else if availableUnits > 0 {
		budget, err := common.WalletQuotaFromDecimalStrict(decimal.NewFromInt(availableUnits).Mul(decimal.NewFromFloat(common.QuotaPerUnit)).Shift(-6))
		if err != nil {
			return 0, false, err
		}
		ceiling = min(ceiling, budget)
	} else {
		ceiling = 0
	}
	var count int64
	if err := tx.Model(&User{}).Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", row.InviterID, row.SiteID, common.UserStatusEnabled, common.RoleCommonUser).Count(&count).Error; err != nil {
		return 0, false, err
	}
	quota := 0
	var units int64
	if ceiling > 0 && count == 1 {
		var site Subsite
		var err error
		quota = ceiling
		// 兼容旧快照，现行返利的零预算表示未设限。
		legacyBudget := row.RequestedBPS == 0 || row.DownstreamMinimum == nil
		if legacyBudget || row.DailyLimit > 0 || row.TotalLimit > 0 {
			daily, total, usageErr := subsiteRewardUsage(tx, row.SiteID, subsiteReferralReward, row.BusinessDate)
			if usageErr != nil {
				return 0, false, usageErr
			}
			if legacyBudget || row.DailyLimit > 0 {
				quota = int(max(0, min(int64(quota), int64(row.DailyLimit)-daily)))
			}
			if legacyBudget || row.TotalLimit > 0 {
				quota = int(max(0, min(int64(quota), int64(row.TotalLimit)-total)))
			}
		}
		if quota > 0 && row.DownstreamMinimum != nil {
			if err := tx.Select("status", "owner_id").First(&site, row.SiteID).Error; err != nil {
				return 0, false, err
			}
			if site.Status == SubsiteClosed {
				// 接管完成后，原分站钱包不能再次迁移。
				var accepted int64
				if err := tx.Model(&SubsiteTakeover{}).Where("site_id = ? AND user_id = ?", row.SiteID, row.InviterID).Count(&accepted).Error; err != nil {
					return 0, false, err
				}
				if accepted > 0 {
					quota = 0
				}
			}
		}
		if quota > 0 {
			wallet, err := lockSubsiteWallet(tx, row.SiteID, row.InviterID, true)
			if err != nil {
				return 0, false, err
			}
			quota = max(0, min(quota, common.MaxWalletQuota-wallet.Available-wallet.Held))
		}
		if row.RequestedBPS > 0 && quota > 0 {
			baseQuota := min(quota, int(subsiteProportion(int64(paidQuota), int64(row.PlatformBPS), 10000)))
			originalOwner := row.DownstreamMinimum == nil || site.OwnerID == entry.OwnerID
			if row.DownstreamMinimum != nil {
				eligibilityQuota := quota
				if !originalOwner {
					// 交接后不再从原站长扣款，按平台承担部分检查发放资格。
					eligibilityQuota = baseQuota
				}
				if eligibilityQuota > 0 {
					eligible, err := subsiteRebatePayoutEligible(tx, &row, eligibilityQuota, now)
					if err != nil {
						return 0, false, err
					}
					if !eligible {
						err := tx.Model(&row).Update("eligibility_check_at", now+subsiteReferralEligibilityRetrySeconds).Error
						return 0, true, err
					}
				}
			}
			if quota > baseQuota {
				funded := false
				if originalOwner {
					funded, err = debitSubsiteRebateSupplement(tx, entry, &row, quota-baseQuota, now, walletChanges)
					if err != nil {
						return 0, false, err
					}
				}
				if !funded {
					quota = baseQuota
					if err := tx.Create(&SubsiteAudit{SiteID: row.SiteID, ActorID: entry.OwnerID, SubjectID: int(row.HoldID), Action: "referral_subsidy_fallback"}).Error; err != nil {
						return 0, false, err
					}
				}
			}
		}
		if quota > 0 {
			units, err = SubsiteQuotaToMoneyUnits(quota)
			if err != nil || row.RequestedBPS == 0 && units > availableUnits {
				return 0, false, errors.Join(err, ErrSubsiteInvalidFinance)
			}
			reference := "subsite-referral:" + strconv.FormatInt(row.HoldID, 10)
			grant := SubsiteRewardGrant{SiteID: row.SiteID, UserID: row.InviterID, Kind: subsiteReferralReward,
				Reference: reference, Quota: quota, BusinessDate: row.BusinessDate}
			if err := tx.Create(&grant).Error; err != nil {
				return 0, false, err
			}
			if err := creditSubsiteNonPaymentWalletTx(tx, row.SiteID, row.InviterID, quota, subsiteReferralReward, reference); err != nil {
				return 0, false, err
			}
		}
	}
	err := tx.Model(&row).Updates(map[string]any{
		"grant_quota": quota, "grant_units": units, "finished_at": now, "grant_paid_quota": paidQuota, "eligibility_check_at": 0,
		"owner_commission_transfer_id": row.OwnerCommissionTransferID, "owner_commission_units": row.OwnerCommissionUnits,
		"owner_platform_quota": row.OwnerPlatformQuota,
	}).Error
	if row.RequestedBPS > 0 {
		return 0, true, err
	}
	return units, true, err
}

// subsiteRebatePayoutEligible 保留每笔返利与原消费的对应关系，满足门槛和近七日上限后整笔入账。
func subsiteRebatePayoutEligible(tx *gorm.DB, row *SubsiteInvitationRebate, quota int, now int64) (bool, error) {
	windowStart := affiliateRebateWindowStart()
	if *row.DownstreamMinimum > 0 {
		total, _, err := subsiteReferralPaidConsumption(tx, row.SiteID, row.InviteeID, windowStart, now)
		if err != nil || total < *row.DownstreamMinimum {
			return false, err
		}
	}
	total, recent, err := subsiteReferralPaidConsumption(tx, row.SiteID, row.InviterID, windowStart, now)
	if err != nil || total < subsiteReferralRequirements().UpstreamMinimum || recent == 0 {
		return false, err
	}
	policy, err := readSubsiteRewardPolicy(tx, row.SiteID)
	if err != nil {
		return false, err
	}
	rate, err := effectiveSubsiteReferralRate(tx, policy, row.InviterID, SubsitePlatformRebateBPS())
	if err != nil {
		return false, err
	}
	remaining, err := subsiteReferralWeeklyAllowance(tx, row.SiteID, row.InviterID, rate, recent, windowStart, now)
	return remaining >= quota, err
}

// subsiteClearedRebateQuota 只计仍保有已清算净收入的原实付分配，排除赠金及已冲回部分。
func subsiteClearedRebateQuota(tx *gorm.DB, holdID, now int64) (int, bool, error) {
	var allocations []struct {
		Quota        int
		NetUnits     int64
		NetLossUnits int64
		ClearedAt    int64
	}
	allocTable := tx.NamingStrategy.TableName("SubsiteWalletAllocation")
	batchTable := tx.NamingStrategy.TableName("SubsiteRechargeBatch")
	err := tx.Table(allocTable+" AS a").
		Select("a.consumed - a.reversed_quota AS quota, b.net_units, b.net_loss_units, b.cleared_at").
		Joins("JOIN "+batchTable+" AS b ON b.id = a.batch_id").
		Where("a.hold_id = ? AND a.consumed > a.reversed_quota AND b.source = ?", holdID, "payment").Scan(&allocations).Error
	if err != nil {
		return 0, false, err
	}
	quota := 0
	for _, allocation := range allocations {
		if allocation.ClearedAt == 0 || allocation.ClearedAt > now {
			return 0, false, nil
		}
		if allocation.Quota < 0 || !validSubsiteMoney(allocation.NetUnits) || allocation.NetLossUnits < 0 || allocation.NetLossUnits > allocation.NetUnits {
			return 0, false, ErrSubsiteFinanceConflict
		}
		if allocation.NetUnits == 0 {
			continue
		}
		part := subsiteProportion(int64(allocation.Quota), allocation.NetUnits-allocation.NetLossUnits, allocation.NetUnits)
		if part > int64(common.MaxWalletQuota-quota) {
			return 0, false, ErrSubsiteFinanceConflict
		}
		quota += int(part)
	}
	return quota, true, nil
}

// debitSubsiteRebateSupplement 先检查整笔补贴是否可支付，再在同一事务记录两个资金来源。
func debitSubsiteRebateSupplement(tx *gorm.DB, entry *SubsiteCommissionEntry, rebate *SubsiteInvitationRebate, quota int, now int64, walletChanges subsiteRebateWalletChanges) (bool, error) {
	available, err := subsiteAvailableCommissionUnits(tx, entry.SiteID, entry.OwnerID)
	if err != nil || available < 0 {
		return false, err
	}
	var owner User
	err = lockForUpdate(tx).Select("id", "status", "quota", "unpaid_quota_balance").
		Where("id = ? AND home_site_id = ?", entry.OwnerID, 0).Take(&owner).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil || owner.Status != common.UserStatusEnabled {
		return false, err
	}
	totalUnits, err := SubsiteQuotaToMoneyUnits(quota)
	if err != nil {
		return false, err
	}
	commissionQuota := 0
	if totalUnits > 0 && available >= totalUnits {
		commissionQuota = quota
	} else if available > 0 {
		commissionQuota, err = common.WalletQuotaFromDecimalStrict(decimal.NewFromInt(available).Mul(decimal.NewFromFloat(common.QuotaPerUnit)).Shift(-6).Floor())
		if err != nil {
			return false, err
		}
	}
	commissionQuota = min(commissionQuota, quota)
	commissionUnits, err := SubsiteQuotaToMoneyUnits(commissionQuota)
	if err != nil {
		return false, err
	}
	if commissionUnits == 0 {
		commissionQuota = 0
	}
	walletQuota := quota - commissionQuota
	if walletQuota > 0 && (!SubsitePlatformFundingAvailable() || walletQuota > max(0, owner.Quota-max(0, owner.UnpaidQuotaBalance))) {
		return false, nil
	}
	if commissionUnits > 0 {
		transfer := SubsiteCommissionTransfer{SiteID: entry.SiteID, OwnerID: entry.OwnerID,
			Reference: "referral:" + strconv.FormatInt(rebate.HoldID, 10), AmountUnits: commissionUnits,
			Purpose: "referral", Quota: commissionQuota, CreatedAt: now}
		if err := debitSubsiteCommissionTx(tx, &transfer); err != nil {
			return false, err
		}
		rebate.OwnerCommissionTransferID = transfer.ID
		rebate.OwnerCommissionUnits = commissionUnits
	}
	if walletQuota > 0 {
		if err := subsitePlatformQuotaDebitTx(tx, entry.OwnerID, walletQuota); err != nil {
			return false, err
		}
		walletChanges[entry.OwnerID] = struct{}{}
	}
	rebate.OwnerPlatformQuota = walletQuota
	return true, nil
}
