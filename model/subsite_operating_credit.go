package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	SubsiteRedeemKindBonus  = "bonus"
	subsiteBonusCodePrefix  = "bonus-"
	maxSubsiteCodesPerBatch = 300
)

type SubsiteOperatingCredit struct {
	ID         int64  `json:"id" gorm:"primaryKey"`
	SiteID     int    `json:"site_id" gorm:"not null;uniqueIndex:uq_subsite_operating_credit,priority:1;index"`
	OwnerID    int    `json:"owner_id" gorm:"not null"`
	Reference  string `json:"reference" gorm:"size:100;not null;uniqueIndex:uq_subsite_operating_credit,priority:2"`
	Source     string `json:"source" gorm:"size:16;not null"`
	UserID     int    `json:"user_id"`
	Quota      int    `json:"quota" gorm:"type:bigint;not null"`
	Count      int    `json:"count" gorm:"not null"`
	ExpiresAt  int64  `json:"expires_at"`
	TransferID int64  `json:"transfer_id"`
	Remark     string `json:"remark,omitempty" gorm:"size:200"`
	CreatedAt  int64  `json:"created_at" gorm:"autoCreateTime:false;index"`
}

type SubsiteRedeemCode struct {
	ID          int64  `json:"id" gorm:"primaryKey"`
	SiteID      int    `json:"site_id" gorm:"not null;index"`
	OperationID int64  `json:"operation_id" gorm:"not null;index"`
	CodeHash    string `json:"-" gorm:"size:64;not null;uniqueIndex"`
	Code        string `json:"code,omitempty" gorm:"-"`
	Kind        string `json:"kind,omitempty" gorm:"size:16"`
	Quota       int    `json:"quota" gorm:"type:bigint;not null"`
	CostUnits   int64  `json:"cost_units" gorm:"type:bigint;not null"`
	ExpiresAt   int64  `json:"expires_at" gorm:"index:idx_subsite_code_expiry,priority:2"`
	Status      string `json:"status" gorm:"size:16;not null;index:idx_subsite_code_expiry,priority:1"`
	UsedBy      int    `json:"used_by"`
	UsedAt      int64  `json:"used_at,omitempty" gorm:"type:bigint;not null;default:0"`
	Remark      string `json:"remark,omitempty" gorm:"size:200"`
}

type OwnedSubsiteRedeemCode struct {
	SubsiteRedeemCode
	OwnerID   int    `json:"owner_id,omitempty" gorm:"-"`
	Source    string `json:"source,omitempty" gorm:"-"`
	CreatedAt int64  `json:"created_at,omitempty" gorm:"-"`
}

func ListOwnedSubsiteRedeemCodes(ctx context.Context, siteID, ownerID int, kind string, page *common.PageInfo) ([]OwnedSubsiteRedeemCode, int64, error) {
	if siteID <= 0 || ownerID <= 0 || page == nil || page.Page < 1 || page.Page > 1000000 || page.PageSize < 1 || page.PageSize > 100 {
		return nil, 0, ErrSubsiteInvalid
	}
	db := DB.WithContext(ctx)
	ownedSite := db.Model(&Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, ownerID)
	query := db.Model(&SubsiteRedeemCode{}).Where("site_id IN (?)", ownedSite)
	switch kind {
	case "", "standard":
		query = query.Where("(kind IS NULL OR kind = '')")
	case SubsiteRedeemKindBonus:
		query = query.Where("kind = ?", kind)
	default:
		return nil, 0, ErrSubsiteInvalid
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []OwnedSubsiteRedeemCode{}
	if err := query.Order("id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 || kind == SubsiteRedeemKindBonus {
		return rows, total, nil
	}

	batches := make(map[int64]map[string]*OwnedSubsiteRedeemCode)
	for i := range rows {
		row := &rows[i]
		if batches[row.OperationID] == nil {
			batches[row.OperationID] = make(map[string]*OwnedSubsiteRedeemCode)
		}
		batches[row.OperationID][row.CodeHash] = row
	}
	var operations []SubsiteOperatingCredit
	if err := db.Where("site_id IN (?) AND id IN ?", ownedSite, slices.Collect(maps.Keys(batches))).Find(&operations).Error; err != nil {
		return nil, 0, err
	}
	for _, operation := range operations {
		batch := batches[operation.ID]
		for _, row := range batch {
			row.OwnerID, row.Source, row.CreatedAt = operation.OwnerID, operation.Source, operation.CreatedAt
		}
		if operation.OwnerID != ownerID || operation.Count < 1 || operation.Count > maxSubsiteCodesPerBatch {
			continue
		}
		// 批次可能跨页，按原始序号重建并核对哈希。历史记录缺少必要信息时保留空码。
		for index := range operation.Count {
			value := subsiteRedeemCodeValue(&operation, index)
			hash := sha256.Sum256([]byte(value))
			key := hex.EncodeToString(hash[:])
			if row := batch[key]; row != nil {
				row.Code = value
				delete(batch, key)
				if len(batch) == 0 {
					break
				}
			}
		}
	}
	return rows, total, nil
}

func (code *SubsiteRedeemCode) setCode(value string) {
	hash := sha256.Sum256([]byte(value))
	code.CodeHash = hex.EncodeToString(hash[:])
}

func subsiteRedeemCodeValue(operation *SubsiteOperatingCredit, index int) string {
	// 由固定密钥重建响应，数据库只保存完整兑换码的哈希。
	input := fmt.Sprintf("new-api/subsite/redeem/v1:%d:%d:%d:%s:%d", operation.SiteID, operation.OwnerID, operation.ID, operation.Reference, index)
	value := common.GenerateHMAC(input)[:32]
	if operation.Source == SubsiteRedeemKindBonus {
		// 旧版只接受 32 位普通码，滚动升级期间也不会把赠金计入普通钱包。
		return subsiteBonusCodePrefix + value
	}
	return value
}

func SubsitePlatformFundingAvailable() bool {
	return common.SubsiteSQLWalletEnabled || !common.RedisEnabled && !common.BatchUpdateEnabled
}

func TransferSubsiteOperatingQuota(siteID, ownerID, targetUserID, quota int, source, reference string) error {
	if targetUserID == ownerID && ownerID > 0 {
		return ErrSubsiteTransferSelf
	}
	if targetUserID <= 0 {
		return ErrSubsiteInvalidFinance
	}
	operation := SubsiteOperatingCredit{SiteID: siteID, OwnerID: ownerID, UserID: targetUserID, Quota: quota, Count: 1, Source: source, Reference: reference}
	_, err := commitSubsiteOperatingCredit(&operation)
	return err
}

func CreateSubsiteRedeemCodes(siteID, ownerID, quota, count int, expiresAt int64, source, reference, remark string) ([]SubsiteRedeemCode, error) {
	if source != "platform" && source != "commission" {
		return nil, ErrSubsiteInvalidFinance
	}
	return createSubsiteCodeBatch(siteID, ownerID, quota, count, expiresAt, source, reference, remark)
}

func CreateSubsiteBonusCodes(siteID, ownerID, quota, count int, expiresAt int64, reference, remark string) ([]SubsiteRedeemCode, error) {
	return createSubsiteCodeBatch(siteID, ownerID, quota, count, expiresAt, SubsiteRedeemKindBonus, reference, remark)
}

func createSubsiteCodeBatch(siteID, ownerID, quota, count int, expiresAt int64, source, reference, remark string) ([]SubsiteRedeemCode, error) {
	remark = strings.TrimSpace(remark)
	if expiresAt < 0 || utf8.RuneCountInString(remark) > 200 {
		return nil, ErrSubsiteInvalidFinance
	}
	operation := SubsiteOperatingCredit{SiteID: siteID, OwnerID: ownerID, Quota: quota, Count: count, ExpiresAt: expiresAt, Source: source, Reference: reference, Remark: remark}
	return commitSubsiteOperatingCredit(&operation)
}

func subsitePlatformQuotaDebitTx(tx *gorm.DB, userID, quota int) error {
	result := tx.Model(&User{}).Where("id = ? AND quota >= ? AND quota - unpaid_quota_balance >= ?", userID, quota, quota).
		Update("quota", gorm.Expr("quota - ?", quota))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrSubsiteInsufficientQuota
	}
	return nil
}

func commitSubsiteOperatingCredit(operation *SubsiteOperatingCredit) ([]SubsiteRedeemCode, error) {
	if operation.SiteID <= 0 || operation.OwnerID <= 0 || operation.Count < 1 || operation.Count > maxSubsiteCodesPerBatch ||
		operation.Quota <= 0 || operation.Quota > common.MaxWalletQuota/operation.Count || !validSubsiteFinancialReference(operation.Reference) {
		return nil, ErrSubsiteInvalidFinance
	}
	if operation.Source != "platform" && operation.Source != "commission" &&
		(operation.Source != SubsiteRedeemKindBonus || operation.UserID != 0) {
		return nil, ErrSubsiteInvalidFinance
	}
	totalQuota := operation.Count * operation.Quota
	var codes []SubsiteRedeemCode
	var platformDebited bool
	walletChanges := make(subsiteRebateWalletChanges)
	defer walletChanges.invalidate()
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Where("id = ? AND owner_id = ?", operation.SiteID, operation.OwnerID).First(&site).Error; err != nil {
			return err
		}
		var existing SubsiteOperatingCredit
		err := tx.Where("site_id = ? AND reference = ?", operation.SiteID, operation.Reference).First(&existing).Error
		if err == nil {
			if existing.OwnerID != operation.OwnerID || existing.UserID != operation.UserID || existing.Source != operation.Source ||
				existing.Count != operation.Count || existing.Quota != operation.Quota || existing.ExpiresAt != operation.ExpiresAt || existing.Remark != operation.Remark {
				return ErrSubsiteFinanceConflict
			}
			if err := tx.Where("operation_id = ?", existing.ID).Order("id ASC").Find(&codes).Error; err != nil {
				return err
			}
			for i := range codes {
				value := subsiteRedeemCodeValue(&existing, i)
				hash := sha256.Sum256([]byte(value))
				if codes[i].Status == "unused" && codes[i].CodeHash == hex.EncodeToString(hash[:]) {
					codes[i].Code = value
				}
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if site.Status != SubsiteActive {
			return ErrSubsiteInactive
		}
		if operation.ExpiresAt != 0 && operation.ExpiresAt <= common.GetTimestamp() ||
			operation.UserID == 0 && site.MaxRedeemQuota > 0 && operation.Quota > site.MaxRedeemQuota {
			return ErrSubsiteInvalidFinance
		}
		if err := checkSubsiteWalletMember(tx, 0, operation.OwnerID, true); err != nil {
			return err
		}
		if operation.UserID > 0 {
			if err := checkSubsiteWalletMember(tx, site.ID, operation.UserID, true); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrSubsiteInvalidFinance) {
					return ErrSubsiteTransferTargetUnavailable
				}
				return err
			}
		}
		now := time.Now().UTC()
		dayStart := now.Truncate(24 * time.Hour).Unix()
		limitUnits := site.DailyOperatingLimitUnits
		if limitUnits == 0 {
			limitUnits = 1000 * SubsiteMoneyScale
		}
		var usedQuota int64
		if err := tx.Model(&SubsiteOperatingCredit{}).Where("site_id = ? AND created_at >= ?", site.ID, dayStart).
			Select("COALESCE(SUM(quota * count), 0)").Scan(&usedQuota).Error; err != nil {
			return err
		}
		if usedQuota > common.MaxWalletQuota-int64(totalQuota) {
			return ErrSubsiteInvalidFinance
		}
		usedUnits, err := SubsiteQuotaToMoneyUnits(int(usedQuota) + totalQuota)
		if err != nil {
			return ErrSubsiteInvalidFinance
		}
		if usedUnits > limitUnits {
			return ErrSubsiteOperatingLimitExceeded
		}
		operation.CreatedAt = now.Unix()
		if err := tx.Create(operation).Error; err != nil {
			return err
		}
		var units int64
		if operation.Source == "platform" {
			if !SubsitePlatformFundingAvailable() {
				return ErrSubsitePlatformFundingUnavailable
			}
			if err := subsitePlatformQuotaDebitTx(tx, operation.OwnerID, totalQuota); err != nil {
				return err
			}
			platformDebited = true
		} else if operation.Source == "commission" {
			units, err = SubsiteQuotaToMoneyUnits(totalQuota)
			if err != nil || units == 0 {
				return ErrSubsiteInvalidFinance
			}
			if err := refreshSubsiteCommissions(tx, site.ID, operation.OwnerID, now.Unix(), walletChanges); err != nil {
				return err
			}
			transfer := SubsiteCommissionTransfer{SiteID: site.ID, OwnerID: operation.OwnerID, Reference: fmt.Sprintf("operating:%d", operation.ID), AmountUnits: units, Purpose: "operating", Quota: totalQuota, CreatedAt: now.Unix()}
			if err := debitSubsiteCommissionTx(tx, &transfer); err != nil {
				return err
			}
			if err := tx.Model(operation).Update("transfer_id", transfer.ID).Error; err != nil {
				return err
			}
		}
		if operation.UserID > 0 {
			if err := creditSubsiteOperatingWalletTx(tx, site.ID, operation.UserID, operation.Quota, fmt.Sprintf("operating:%d", operation.ID)); err != nil {
				return err
			}
			return tx.Create(&SubsiteAudit{SiteID: site.ID, ActorID: operation.OwnerID, Action: "operating_transfer", SubjectID: int(operation.ID)}).Error
		}
		codes = make([]SubsiteRedeemCode, operation.Count)
		kind := ""
		action := "redeem_create"
		if operation.Source == SubsiteRedeemKindBonus {
			kind, action = SubsiteRedeemKindBonus, "bonus_create"
		}
		for i := range codes {
			code := &codes[i]
			*code = SubsiteRedeemCode{SiteID: site.ID, OperationID: operation.ID, Code: subsiteRedeemCodeValue(operation, i), Status: "unused", Kind: kind, Quota: operation.Quota, ExpiresAt: operation.ExpiresAt, Remark: operation.Remark}
			code.setCode(code.Code)
			code.CostUnits = subsiteProportion(units, int64(i+1), int64(operation.Count)) - subsiteProportion(units, int64(i), int64(operation.Count))
		}
		if err := tx.CreateInBatches(&codes, 50).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: site.ID, ActorID: operation.OwnerID, Action: action, SubjectID: int(operation.ID)}).Error
	})
	if err == nil && platformDebited {
		if err := cacheDecrUserQuota(operation.OwnerID, int64(totalQuota)); err != nil {
			common.SysError(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	return codes, err
}

func creditSubsiteOperatingWalletTx(tx *gorm.DB, siteID, userID, quota int, reference string) error {
	return creditSubsiteNonPaymentWalletTx(tx, siteID, userID, quota, "operating", reference)
}

func creditSubsiteNonPaymentWalletTx(tx *gorm.DB, siteID, userID, quota int, source, reference string) error {
	wallet, err := lockSubsiteWallet(tx, siteID, userID, true)
	if err != nil {
		return err
	}
	if quota > common.MaxWalletQuota-wallet.Available-wallet.Held {
		return ErrWalletQuotaLimitExceeded
	}
	batch := SubsiteRechargeBatch{SiteID: siteID, UserID: userID, OrderNo: reference, Source: source, OriginalQuota: quota, Available: quota, CreatedAt: common.GetTimestamp()}
	if err := tx.Create(&batch).Error; err != nil {
		return err
	}
	return tx.Model(wallet).Update("available", wallet.Available+quota).Error
}

func RedeemSubsiteCode(siteID, userID int, code string) (int, error) {
	quota, _, err := RedeemSubsiteCodeWithKind(siteID, userID, code)
	return quota, err
}

func RedeemSubsiteCodeWithKind(siteID, userID int, code string) (int, string, error) {
	value, bonus := strings.CutPrefix(code, subsiteBonusCodePrefix)
	if siteID <= 0 || userID <= 0 || len(value) != 32 {
		return 0, "", ErrSubsiteInvalidFinance
	}
	var redeem SubsiteRedeemCode
	redeem.setCode(code)
	codeHash := redeem.CodeHash
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).Where("id = ? AND status = ?", siteID, SubsiteActive).First(&site).Error; err != nil {
			return err
		}
		if err := checkSubsiteWalletMember(tx, siteID, userID, true); err != nil {
			return err
		}
		if err := lockForUpdate(tx).Where("site_id = ? AND code_hash = ?", siteID, codeHash).First(&redeem).Error; err != nil {
			return err
		}
		if (bonus && redeem.Kind != SubsiteRedeemKindBonus) || (!bonus && redeem.Kind != "") || redeem.Quota <= 0 || redeem.Quota > common.MaxWalletQuota {
			return ErrSubsiteInvalidFinance
		}
		if redeem.Status == "used" && redeem.UsedBy == userID {
			return nil
		}
		if redeem.Status != "unused" || redeem.ExpiresAt > 0 && redeem.ExpiresAt <= common.GetTimestamp() {
			return ErrSubsiteFinanceConflict
		}
		if bonus {
			wallet, err := lockSubsiteWallet(tx, siteID, userID, true)
			if err != nil {
				return err
			}
			if redeem.Quota > common.MaxWalletQuota-wallet.BonusAvailable-wallet.BonusHeld {
				return ErrWalletQuotaLimitExceeded
			}
			if err := tx.Model(wallet).Update("bonus_available", wallet.BonusAvailable+redeem.Quota).Error; err != nil {
				return err
			}
		} else if err := creditSubsiteOperatingWalletTx(tx, siteID, userID, redeem.Quota, fmt.Sprintf("redeem:%d", redeem.ID)); err != nil {
			return err
		}
		return tx.Model(&redeem).Updates(map[string]any{"status": "used", "used_by": userID, "used_at": common.GetTimestamp()}).Error
	})
	if err != nil {
		return 0, "", err
	}
	return redeem.Quota, redeem.Kind, nil
}

func RevokeSubsiteRedeemCode(siteID, ownerID int, codeID int64) error {
	return closeUnusedSubsiteCode(siteID, ownerID, codeID, false)
}

func ExpireSubsiteRedeemCodes() error {
	now := common.GetTimestamp()
	var failures []error
	for afterID := int64(0); ; {
		var codes []SubsiteRedeemCode
		if err := DB.Select("id", "site_id").Where("status = ? AND expires_at > 0 AND expires_at <= ? AND id > ?", "unused", now, afterID).
			Order("id ASC").Limit(100).Find(&codes).Error; err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(codes) == 0 {
			return errors.Join(failures...)
		}
		for _, code := range codes {
			afterID = code.ID
			if err := closeUnusedSubsiteCode(code.SiteID, 0, code.ID, true); err != nil && !errors.Is(err, ErrSubsiteFinanceConflict) {
				failures = append(failures, err)
			}
		}
	}
}

func closeUnusedSubsiteCode(siteID, ownerID int, codeID int64, expired bool) error {
	var restoredQuota, restoreOwnerID int
	err := DB.Transaction(func(tx *gorm.DB) error {
		var site Subsite
		if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
			return err
		}
		if !expired && site.OwnerID != ownerID {
			return ErrSubsiteInvalidFinance
		}
		var redeem SubsiteRedeemCode
		if err := lockForUpdate(tx).Where("id = ? AND site_id = ?", codeID, siteID).First(&redeem).Error; err != nil {
			return err
		}
		if redeem.Status == "revoked" || redeem.Status == "expired" {
			return nil
		}
		if redeem.Status != "unused" || expired && (redeem.ExpiresAt == 0 || redeem.ExpiresAt > common.GetTimestamp()) {
			return ErrSubsiteFinanceConflict
		}
		status := "revoked"
		if expired {
			status = "expired"
		}
		var err error
		restoredQuota, restoreOwnerID, err = releaseSubsiteRedeemCodeTx(tx, &redeem, status)
		if err != nil || expired {
			return err
		}
		action := "redeem_revoke"
		if redeem.Kind == SubsiteRedeemKindBonus {
			action = "bonus_revoke"
		}
		return tx.Create(&SubsiteAudit{SiteID: site.ID, ActorID: ownerID, Action: action, SubjectID: int(redeem.ID)}).Error
	})
	if err == nil && restoredQuota != 0 {
		syncCreditUserQuotaCache(restoreOwnerID, restoredQuota, "subsite redeem code released")
	}
	return err
}

func releaseSubsiteRedeemCodeTx(tx *gorm.DB, redeem *SubsiteRedeemCode, status string) (quota, userID int, err error) {
	var operation SubsiteOperatingCredit
	if err = tx.First(&operation, redeem.OperationID).Error; err != nil {
		return 0, 0, err
	}
	if operation.SiteID != redeem.SiteID || (redeem.Kind == SubsiteRedeemKindBonus) != (operation.Source == SubsiteRedeemKindBonus) {
		return 0, 0, ErrSubsiteFinanceConflict
	}
	switch operation.Source {
	case "platform":
		if err = creditTopUpQuota(tx, operation.OwnerID, redeem.Quota, redeem.Quota, nil); err != nil {
			return 0, 0, err
		}
		quota, userID = redeem.Quota, operation.OwnerID
	case "commission":
		if err = restoreSubsiteCommissionTx(tx, operation.TransferID, redeem.CostUnits); err != nil {
			return 0, 0, err
		}
	case SubsiteRedeemKindBonus:
		// 赠金发码没有出资扣款，撤销、过期和关站仅改变码状态。
	default:
		return 0, 0, ErrSubsiteFinanceConflict
	}
	err = tx.Model(redeem).Update("status", status).Error
	return quota, userID, err
}
