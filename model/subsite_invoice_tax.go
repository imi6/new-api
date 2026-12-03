package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const subsiteInvoiceTaxRefundSource = "invoice_refund"

// 审核期间按原批次冻结分站普通余额，独立赠金和有争议的充值不能用来付税。
func reserveSubsiteInvoiceTax(tx *gorm.DB, siteID int, payment *InvoiceTaxPayment) error {
	wallet, err := lockSubsiteWallet(tx, siteID, payment.UserId, true)
	if err != nil {
		return err
	}
	hold := SubsiteWalletHold{
		SiteID: siteID, UserID: payment.UserId, Reference: payment.TradeNo,
		Status: "invoice_tax", Quota: payment.ChargedQuota, InitialQuota: payment.ChargedQuota, CreatedAt: payment.CreateTime,
	}
	if err := tx.Create(&hold).Error; err != nil {
		return err
	}
	err = reserveSubsiteBatches(tx, wallet, &hold, hold.Quota)
	if errors.Is(err, ErrSubsiteInsufficientQuota) {
		return common.NewMessage("Insufficient balance")
	}
	return err
}

// 开票时结清税费，驳回时解冻原批次。两者均与发票状态更新处于同一事务。
func finishSubsiteInvoiceTax(tx *gorm.DB, invoice *Invoice, issued bool) error {
	if invoice.TaxTradeNo == nil {
		return ErrSubsiteFinanceConflict
	}
	wallet, hold, err := lockSubsiteUsage(tx, invoice.SiteID, invoice.UserId, *invoice.TaxTradeNo)
	if err != nil {
		return err
	}
	if hold.Status != "invoice_tax" {
		return ErrSubsiteFinanceConflict
	}
	charged, status := 0, "invoice_released"
	if issued {
		charged, status = hold.Quota, "invoice_issued"
	}
	if _, _, err := finishSubsiteBatches(tx, wallet, hold, charged); err != nil {
		return err
	}
	return tx.Model(hold).Updates(map[string]any{"status": status, "finished_at": common.GetTimestamp()}).Error
}

// 易支付实付税款退回对应钱包。用户完成关站接管后，其收款钱包已经转至主站。
func refundExternalInvoiceTax(tx *gorm.DB, invoice *Invoice, tradeNo string, quota int) (platformWallet bool, err error) {
	if quota <= 0 {
		return false, nil
	}
	if invoice.SiteID > 0 {
		if _, err := lockSubsiteWallet(tx, invoice.SiteID, invoice.UserId, true); err != nil {
			return false, err
		}
		var takeover SubsiteTakeover
		err := lockForUpdate(tx).Where("site_id = ? AND user_id = ?", invoice.SiteID, invoice.UserId).Take(&takeover).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, creditSubsiteNonPaymentWalletTx(tx, invoice.SiteID, invoice.UserId, quota, subsiteInvoiceTaxRefundSource, "invoice-refund:"+tradeNo)
		}
		if err != nil {
			return false, err
		}
	}
	return true, creditInvoiceTaxRefund(tx, invoice.UserId, quota, 0)
}
