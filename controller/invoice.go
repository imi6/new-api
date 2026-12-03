package controller

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

// invoicePayMethods lists the Epay methods offered for tax payment: the same
// methods top-up offers, without Stripe, Creem, Waffo, hidden methods, and
// methods whose Epay site is not configured.
func invoicePayMethods() []map[string]string {
	methods := make([]map[string]string, 0)
	if !operation_setting.IsPaymentComplianceConfirmed() {
		return methods
	}
	for _, method := range operation_setting.PayMethods {
		switch method["type"] {
		case model.PaymentMethodStripe, model.PaymentMethodCreem, model.PaymentMethodWaffo, model.PaymentMethodWaffoPancake:
			continue
		}
		if operation_setting.PayMethodHidden(method) {
			continue
		}
		if !operation_setting.EpayConfigured(operation_setting.NormalizeEpayGateway(method["gateway"])) {
			continue
		}
		methods = append(methods, map[string]string{
			"name":    method["name"],
			"type":    method["type"],
			"color":   method["color"],
			"gateway": operation_setting.NormalizeEpayGateway(method["gateway"]),
		})
	}
	return methods
}

func invoiceIdParam(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return 0, false
	}
	return id, true
}

func invoiceApplicationsEnabled(c *gin.Context) bool {
	site := middleware.CurrentSubsite(c)
	return operation_setting.GetInvoiceSetting().Enabled && (site == nil || (middleware.SubsiteCommerceAvailable(c) && site.InvoiceEnabled))
}

func GetInvoiceConfig(c *gin.Context) {
	setting := operation_setting.GetInvoiceSetting()
	common.ApiSuccess(c, gin.H{
		"enabled":          invoiceApplicationsEnabled(c),
		"tax_rate":         operation_setting.InvoiceTaxRate(),
		"special_tax_rate": operation_setting.InvoiceSpecialTaxRate(),
		"order_days":       operation_setting.InvoiceOrderDays(),
		"categories":       operation_setting.InvoiceCategories(),
		"normal_enabled":   setting.NormalEnabled,
		"special_enabled":  setting.SpecialEnabled,
		"payment_timeout":  operation_setting.InvoicePaymentTimeoutMinutes(),
		"max_orders":       model.InvoiceMaxOrders,
		"pay_methods":      invoicePayMethods(),
	})
}

func GetInvoiceSummary(c *gin.Context) {
	model.ExpireStaleInvoices()
	summary, err := model.GetInvoiceSummary(c.GetInt("id"), middleware.CurrentSubsiteID(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func GetInvoiceableOrders(c *gin.Context) {
	model.ExpireStaleInvoices()
	orders, err := model.ListInvoiceableOrders(c.GetInt("id"), middleware.CurrentSubsiteID(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, orders)
}

func GetUserInvoices(c *gin.Context) {
	model.ExpireStaleInvoices()
	pageInfo := common.GetPageQuery(c)
	invoices, total, err := model.ListInvoices(model.InvoiceQuery{UserId: c.GetInt("id"), SiteID: middleware.CurrentSubsiteID(c), Status: c.Query("status")}, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, invoice := range invoices {
		invoice.AdminRemark = ""
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(invoices)
	common.ApiSuccess(c, pageInfo)
}

func GetUserInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	model.ExpireStaleInvoices()
	invoice, err := model.GetUserInvoice(c.GetInt("id"), middleware.CurrentSubsiteID(c), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items, err := model.GetInvoiceItems(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	invoice.AdminRemark = ""
	common.ApiSuccess(c, gin.H{"invoice": invoice, "items": items})
}

// resolveInvoicePayMethod finds the Epay method the user picked for tax.
func resolveInvoicePayMethod(paymentMethod, gateway string) (method string, site string, err error) {
	payMethod, ok := operation_setting.FindPayMethod(paymentMethod, gateway)
	if !ok {
		return "", "", common.NewMessage("Payment method does not exist")
	}
	switch payMethod["type"] {
	case model.PaymentMethodStripe, model.PaymentMethodCreem, model.PaymentMethodWaffo, model.PaymentMethodWaffoPancake:
		return "", "", common.NewMessage("Payment method does not exist")
	}
	if operation_setting.PayMethodHidden(payMethod) {
		return "", "", common.NewMessage("This payment method is hidden")
	}
	site = operation_setting.NormalizeEpayGateway(payMethod["gateway"])
	if !operation_setting.EpayConfigured(site) {
		return "", "", common.NewMessage("Payment information has not been configured by administrator")
	}
	return payMethod["type"], site, nil
}

// startInvoiceTaxPayment builds the Epay checkout for an application that
// waits for payment. The amount is the tax itself, in CNY, without the
// gateway's top-up unit price.
func startInvoiceTaxPayment(c *gin.Context, invoice *model.Invoice) (string, map[string]string, error) {
	if invoice.TaxTradeNo == nil || *invoice.TaxTradeNo == "" {
		return "", nil, common.NewMessage("Failed to start payment")
	}
	client := GetEpayClientFor(invoice.TaxGateway)
	if client == nil {
		return "", nil, common.NewMessage("Payment information has not been configured by administrator")
	}
	notifyUrl, err := url.Parse(service.GetCallbackAddress() + operation_setting.EpayInvoiceNotifyPath(invoice.TaxGateway))
	if err != nil {
		return "", nil, common.NewMessage("Callback URL configuration error")
	}
	returnUrl, err := url.Parse(paymentReturnPath("/invoice?pay=return"))
	if err != nil {
		return "", nil, common.NewMessage("Callback URL configuration error")
	}
	if invoice.SiteID > 0 {
		site, ok := model.GetSubsiteRequest(c.Request.Context())
		if !ok || site.Site == nil || site.Site.ID != invoice.SiteID || site.Host == "" ||
			notifyUrl.Scheme != "https" || notifyUrl.Hostname() == "" || notifyUrl.User != nil || notifyUrl.RawQuery != "" || notifyUrl.Fragment != "" {
			return "", nil, common.NewMessage("Callback URL configuration error")
		}
		returnUrl = &url.URL{Scheme: "https", Host: site.Host, Path: "/invoice", RawQuery: "pay=return"}
	}
	uri, params, err := client.Purchase(&epay.PurchaseArgs{
		Type:           invoice.TaxPaymentMethod,
		ServiceTradeNo: *invoice.TaxTradeNo,
		Name:           fmt.Sprintf("INV%d", invoice.Id),
		Money:          invoice.TaxAmount,
		Device:         epay.PC,
		NotifyUrl:      notifyUrl,
		ReturnUrl:      returnUrl,
	})
	if err != nil {
		common.SysError(common.LogText("Epay failed to start invoice tax payment invoice_id=%d trade_no=%s error=%q", invoice.Id, *invoice.TaxTradeNo, err.Error()))
		return "", nil, common.NewMessage("Failed to start payment")
	}
	return uri, params, nil
}

func CreateInvoice(c *gin.Context) {
	if !invoiceApplicationsEnabled(c) {
		common.ApiError(c, model.ErrInvoiceDisabled)
		return
	}
	var input model.InvoiceInput
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := input.Normalize(); err != nil {
		common.ApiError(c, err)
		return
	}
	userId := c.GetInt("id")
	siteID := middleware.CurrentSubsiteID(c)
	model.ExpireStaleInvoices()
	quote, err := model.QuoteInvoice(userId, siteID, input.Orders, input.InvoiceType)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if quote.TaxAmount.IsPositive() {
		if !requirePaymentCompliance(c) {
			return
		}
		// Balance is taken from the wallet inside CreateInvoice, with no
		// Epay checkout and no gateway fee.
		if input.PaymentMethod == model.PaymentMethodBalance {
			input.TaxPaymentMethod = model.PaymentMethodBalance
		} else {
			method, site, err := resolveInvoicePayMethod(input.PaymentMethod, input.Gateway)
			if err != nil {
				common.ApiError(c, err)
				return
			}
			input.TaxPaymentMethod, input.TaxGateway = method, site
		}
	}

	invoice, items, err := model.CreateInvoice(userId, siteID, &input)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	data := gin.H{"invoice": invoice, "items": items}
	if invoice.Status != model.InvoiceStatusPendingPayment {
		common.ApiSuccess(c, data)
		return
	}
	uri, params, err := startInvoiceTaxPayment(c, invoice)
	if err != nil {
		// Release the orders at once instead of holding them until timeout.
		_ = model.CancelInvoice(userId, siteID, invoice.Id)
		common.ApiError(c, err)
		return
	}
	data["url"] = uri
	data["params"] = params
	common.ApiSuccess(c, data)
}

type invoicePayRequest struct {
	PaymentMethod string `json:"payment_method"`
	Gateway       string `json:"gateway"`
}

// PayInvoice starts a new payment attempt, with a new order number, for an
// application that still waits for payment. Epay sites refuse an order number
// they have already seen. An earlier attempt paid late is settled or refunded
// on its own.
func PayInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	if middleware.CurrentSubsiteID(c) != 0 && !invoiceApplicationsEnabled(c) {
		common.ApiError(c, model.ErrInvoiceDisabled)
		return
	}
	if !requirePaymentCompliance(c) {
		return
	}
	var req invoicePayRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	userId := c.GetInt("id")
	siteID := middleware.CurrentSubsiteID(c)
	model.ExpireStaleInvoices()
	invoice, err := model.GetUserInvoice(userId, siteID, id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if invoice.Status != model.InvoiceStatusPendingPayment {
		common.ApiError(c, model.ErrInvoiceAlreadyProcessed)
		return
	}
	paymentMethod, gateway := req.PaymentMethod, req.Gateway
	if paymentMethod == "" {
		paymentMethod, gateway = invoice.TaxPaymentMethod, invoice.TaxGateway
	}
	if paymentMethod == model.PaymentMethodBalance {
		if invoice, err = model.PayInvoiceTaxWithBalance(userId, siteID, id); err != nil {
			common.ApiError(c, err)
			return
		}
		common.ApiSuccess(c, gin.H{"invoice": invoice})
		return
	}
	method, site, err := resolveInvoicePayMethod(paymentMethod, gateway)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if invoice, err = model.NewInvoiceTaxPaymentAttempt(userId, siteID, id, method, site); err != nil {
		common.ApiError(c, err)
		return
	}
	uri, params, err := startInvoiceTaxPayment(c, invoice)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"url": uri, "params": params})
}

func CancelInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	if err := model.CancelInvoice(c.GetInt("id"), middleware.CurrentSubsiteID(c), id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// DownloadInvoiceFile serves an invoice file as an attachment. A user gets
// only an issued invoice of their own. An administrator signed in through the
// browser gets any uploaded file; an access token never widens past the
// owner, because this route only asks for the wallet scope.
func DownloadInvoiceFile(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	var (
		invoice *model.Invoice
		err     error
	)
	if middleware.CurrentSubsiteID(c) == 0 && c.GetInt("role") >= common.RoleAdminUser && !c.GetBool("use_access_token") {
		invoice, err = model.GetInvoiceById(id)
	} else {
		invoice, err = model.GetUserInvoice(c.GetInt("id"), middleware.CurrentSubsiteID(c), id)
		if err == nil && invoice.Status != model.InvoiceStatusIssued {
			err = model.ErrInvoiceNotFound
		}
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if invoice.FileKey == "" {
		common.ApiError(c, model.ErrInvoiceFileMissing)
		return
	}
	file, size, err := service.OpenInvoiceFile(invoice.FileKey)
	if err != nil {
		common.SysError(common.LogText("failed to open invoice file of application %d: %s", invoice.Id, err.Error()))
		common.ApiErrorT(c, "The invoice file is not available")
		return
	}
	defer file.Close()
	name := invoice.FileName
	if name == "" {
		name = invoice.FileKey
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if disposition == "" {
		disposition = "attachment"
	}
	c.Header("Content-Disposition", disposition)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.DataFromReader(http.StatusOK, size, invoice.FileMime, file, nil)
}

func InvoiceEpayNotify(c *gin.Context) {
	handleInvoiceEpayNotify(c, operation_setting.EpayGatewayPrimary)
}

func InvoiceEpayNotifyByGateway(c *gin.Context) {
	handleInvoiceEpayNotify(c, c.Param("id"))
}

// handleInvoiceEpayNotify verifies the callback with the key of the gateway
// in the route, then settles the tax order. Epay retries until it reads
// "success", so a mismatch answers "fail" and is left to an administrator.
func handleInvoiceEpayNotify(c *gin.Context, gateway string) {
	var params map[string]string
	if c.Request.Method == http.MethodPost {
		if err := c.Request.ParseForm(); err != nil {
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		params = lo.Reduce(lo.Keys(c.Request.PostForm), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.PostForm.Get(t)
			return r
		}, map[string]string{})
	} else {
		params = lo.Reduce(lo.Keys(c.Request.URL.Query()), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.URL.Query().Get(t)
			return r
		}, map[string]string{})
	}
	if len(params) == 0 {
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	client := GetEpayClientFor(gateway)
	if client == nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay invoice callback rejected: gateway %s is not configured", gateway))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	verifyInfo, err := client.Verify(params)
	if err != nil || !verifyInfo.VerifyStatus {
		logger.LogWarn(c.Request.Context(), common.LogText("Epay invoice callback signature verification failed gateway=%s client_ip=%s", gateway, c.ClientIP()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	if verifyInfo.TradeStatus != epay.StatusTradeSuccess {
		_, _ = c.Writer.Write([]byte("success"))
		return
	}

	LockOrder(verifyInfo.ServiceTradeNo)
	defer UnlockOrder(verifyInfo.ServiceTradeNo)
	result, err := model.CompleteInvoiceTaxPayment(verifyInfo.ServiceTradeNo, verifyInfo.Money, gateway)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInvoiceNotFound):
			logger.LogWarn(c.Request.Context(), common.LogText("Epay invoice callback order not found trade_no=%s gateway=%s", verifyInfo.ServiceTradeNo, gateway))
		case errors.Is(err, model.ErrInvoiceCallbackMismatch):
			logger.LogError(c.Request.Context(), common.LogText("Epay invoice callback does not match the application trade_no=%s paid_money=%s gateway=%s", verifyInfo.ServiceTradeNo, verifyInfo.Money, gateway))
		default:
			logger.LogError(c.Request.Context(), common.LogText("Epay invoice callback processing failed trade_no=%s error=%q", verifyInfo.ServiceTradeNo, err.Error()))
		}
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	switch {
	case result.Refunded:
		logger.LogWarn(c.Request.Context(), common.LogText("Epay invoice tax arrived after the application was cancelled; refunded trade_no=%s invoice_id=%d quota=%d", verifyInfo.ServiceTradeNo, result.Invoice.Id, result.RefundQuota))
	case result.AlreadyDone:
		logger.LogInfo(c.Request.Context(), common.LogText("Epay invoice duplicate callback ignored trade_no=%s", verifyInfo.ServiceTradeNo))
	default:
		logger.LogInfo(c.Request.Context(), common.LogText("Epay invoice tax paid trade_no=%s invoice_id=%d", verifyInfo.ServiceTradeNo, result.Invoice.Id))
	}
	_, _ = c.Writer.Write([]byte("success"))
}

func AdminListInvoices(c *gin.Context) {
	model.ExpireStaleInvoices()
	pageInfo := common.GetPageQuery(c)
	query := model.InvoiceQuery{Status: c.Query("status"), Keyword: c.Query("keyword")}
	invoices, total, err := model.ListInvoices(query, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(invoices)
	common.ApiSuccess(c, pageInfo)
}

func AdminGetInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	invoice, err := model.GetInvoiceById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items, err := model.GetInvoiceItems(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	username, _ := model.GetUsernameById(invoice.UserId, false)
	common.ApiSuccess(c, gin.H{"invoice": invoice, "items": items, "username": username})
}

// invoiceUploadOverhead leaves room for multipart headers and boundaries on
// top of the file size limit.
const invoiceUploadOverhead = 16 << 10

// AdminUploadInvoiceFile stores or replaces the invoice file of an application
// under review. The body is cut off at the configured size while it is read.
func AdminUploadInvoiceFile(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	maxBytes := int64(operation_setting.InvoiceFileMaxKB()) << 10
	tooLarge := common.NewMessage("The file cannot be larger than {{max}} KB", map[string]any{"max": operation_setting.InvoiceFileMaxKB()})
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+invoiceUploadOverhead)
	header, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || c.Request.ContentLength > maxBytes+invoiceUploadOverhead {
			common.ApiError(c, tooLarge)
			return
		}
		common.ApiErrorT(c, "Select a file to upload")
		return
	}
	if header.Size > maxBytes {
		common.ApiError(c, tooLarge)
		return
	}
	upload, err := header.Open()
	if err != nil {
		common.ApiErrorT(c, "Select a file to upload")
		return
	}
	content, err := io.ReadAll(io.LimitReader(upload, maxBytes+1))
	_ = upload.Close()
	if err != nil {
		common.ApiErrorT(c, "Select a file to upload")
		return
	}
	if int64(len(content)) > maxBytes {
		common.ApiError(c, tooLarge)
		return
	}

	invoice, err := model.GetInvoiceById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if invoice.Status != model.InvoiceStatusPendingReview {
		common.ApiErrorT(c, "Invoice files can only be uploaded while the application is under review")
		return
	}
	stored, err := service.SaveInvoiceFile(header.Filename, content)
	if err != nil {
		var message *common.Message
		if !errors.As(err, &message) {
			common.SysError(common.LogText("failed to save invoice file of application %d: %s", id, err.Error()))
			common.ApiErrorT(c, "Failed to save the invoice file")
			return
		}
		common.ApiError(c, err)
		return
	}
	oldKey, err := model.SetInvoiceFile(id, stored)
	if err != nil {
		service.RemoveInvoiceFile(stored.Key)
		common.ApiError(c, err)
		return
	}
	service.RemoveInvoiceFile(oldKey)
	common.ApiSuccess(c, gin.H{"file_name": stored.Name, "file_size": stored.Size, "file_mime": stored.Mime})
}

func AdminIssueInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	invoice, err := model.IssueInvoice(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordSiteLog(invoice.SiteID, invoice.UserId, model.LogTypeSystem, common.NewMessage("Invoice application {{id}} has been issued", map[string]any{"id": invoice.Id}))
	go service.NotifyInvoiceIssued(model.GetUserLanguage(invoice.UserId), invoice)
	common.ApiSuccess(c, invoice)
}

type invoiceRejectRequest struct {
	Reason string `json:"reason"`
}

func AdminRejectInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	var req invoiceRejectRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	result, err := model.RejectInvoice(id, req.Reason)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.RemoveInvoiceFile(result.OldFileKey)
	go service.NotifyInvoiceRejected(model.GetUserLanguage(result.Invoice.UserId), result.Invoice, result.RefundQuota > 0)
	common.ApiSuccess(c, gin.H{"invoice": result.Invoice, "refund_quota": result.RefundQuota})
}

// AdminDeleteInvoice 只删除已开票申请；附件清理失败不回滚已经完成的删除。
func AdminDeleteInvoice(c *gin.Context) {
	id, ok := invoiceIdParam(c)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	deletion, err := model.DeleteIssuedInvoice(id, c.GetInt("id"), req.Reason)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cleanupPending := false
	if err := service.CleanupDeletedInvoiceFile(deletion); err != nil {
		cleanupPending = true
		common.SysError(common.LogText("failed to clean up deleted invoice attachment invoice_id=%d: %s", id, err.Error()))
	}
	common.ApiSuccess(c, gin.H{"file_cleanup_pending": cleanupPending})
}

// AdminBatchDeleteInvoices 逐项复用单条删除规则，返回每条结果，避免部分失败被误报为全部成功。
func AdminBatchDeleteInvoices(c *gin.Context) {
	var req struct {
		IDs    []int  `json:"ids"`
		Reason string `json:"reason"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := common.DecodeJsonBody(c.Request.Body, &req); err != nil || len(req.IDs) == 0 || len(req.IDs) > 100 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	ids := make([]int, 0, len(req.IDs))
	seen := make(map[int]struct{}, len(req.IDs))
	for _, id := range req.IDs {
		if id <= 0 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		common.ApiErrorT(c, "Enter the deletion reason")
		return
	}
	if utf8.RuneCountInString(req.Reason) > 500 {
		common.ApiErrorT(c, "The deletion reason can have at most {{max}} characters", map[string]any{"max": 500})
		return
	}

	results := make([]gin.H, 0, len(ids))
	for _, id := range ids {
		result := gin.H{"id": id, "success": false, "file_cleanup_pending": false}
		deletion, err := model.DeleteIssuedInvoice(id, c.GetInt("id"), req.Reason)
		if err != nil {
			var message *common.Message
			if !errors.As(err, &message) {
				common.SysError(common.LogText("failed to delete invoice application invoice_id=%d: %s", id, err.Error()))
				message = common.NewMessage("Failed to delete the invoice application")
			}
			result["message"] = message.Error()
			maps.Copy(result, message.Fields())
			results = append(results, result)
			continue
		}
		result["success"] = true
		if err := service.CleanupDeletedInvoiceFile(deletion); err != nil {
			result["file_cleanup_pending"] = true
			common.SysError(common.LogText("failed to clean up deleted invoice attachment invoice_id=%d: %s", id, err.Error()))
		}
		results = append(results, result)
	}
	common.ApiSuccess(c, gin.H{"results": results})
}
