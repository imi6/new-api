package controller

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
	"gorm.io/gorm"
)

type subsiteApplicationRequest struct {
	Name      string  `json:"name" binding:"required,max=128"`
	Slug      string  `json:"slug" binding:"required,max=63"`
	Contact   string  `json:"contact" binding:"max=256"`
	Reason    string  `json:"reason"`
	OwnerID   int     `json:"owner_id"`
	AcceptFee bool    `json:"accept_fee"`
	FeeQuota  int     `json:"fee_quota"`
	RequestID *string `json:"request_id" binding:"omitempty,uuid4"`
}

func subsiteError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrSubsiteApplicationsClosed):
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("Subsite applications are closed"))
	case errors.Is(err, model.ErrSubsiteRemovalMembers):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("This subsite still has registered users."))
	case errors.Is(err, model.ErrSubsiteRemovalObligations):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Settle outstanding balances and pending business before removing this subsite."))
	case errors.Is(err, model.ErrSubsiteOpeningNotFound):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("This subsite has no approved opening application."))
	case errors.Is(err, model.ErrSubsiteAddressReserved):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("This subsite address is temporarily reserved. Choose a different site identifier or try again later."))
	case errors.Is(err, model.ErrSubsiteSlugInUse):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("This slug is already in use"))
	case errors.Is(err, model.ErrTopUpQuotaLimitExceeded):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Wallet quota limit exceeded"))
	case errors.Is(err, model.ErrSubsiteOperatingLimitExceeded):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Daily subsite credit limit reached. Transfers and redemption codes share this limit."))
	case errors.Is(err, model.ErrSubsiteTransferTargetUnavailable):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Target user is not an active member of this subsite."))
	case errors.Is(err, model.ErrSubsiteTransferSelf):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("You cannot transfer credits to yourself."))
	case errors.Is(err, model.ErrSubsitePlatformFundingUnavailable):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Platform balance funding is currently unavailable."))
	case errors.Is(err, model.ErrSubsiteInactive):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("This subsite is not active and cannot issue credits."))
	case errors.Is(err, model.ErrSubsiteInvalid), errors.Is(err, model.ErrSubsiteInvalidFinance), errors.Is(err, model.ErrSubsiteInsufficientQuota):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid request"))
	case errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorStatus(c, http.StatusNotFound, common.NewMessage("Not found"))
	case errors.Is(err, model.ErrSubsiteConflict), errors.Is(err, model.ErrSubsiteFinanceConflict), errors.Is(err, gorm.ErrDuplicatedKey):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("The data has changed. Please refresh and try again."))
	default:
		var message *common.Message
		if errors.As(err, &message) {
			status := http.StatusBadRequest
			if message.Key == "Unauthorized, insufficient privileges" || message.Key == "You do not have permission to perform this action." {
				status = http.StatusForbidden
			}
			common.ApiErrorStatus(c, status, message)
			return
		}
		_ = c.Error(err)
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Please try again later."))
	}
}

func SubsiteBrowserSession(c *gin.Context) {
	if _, ok := middleware.GetSessionAuthIdentity(c); !ok || middleware.CurrentSubsiteID(c) != 0 {
		c.Abort()
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("You do not have permission to perform this action."))
		return
	}
	c.Next()
}

func SubsiteProof(action string, siteParam bool) gin.HandlerFunc {
	scope := service.VerificationScopeSubsiteAction
	if action == "domain_delete" {
		scope = service.VerificationScopeSubsiteDomainDelete
	} else if !siteParam {
		switch action {
		case "application_fee":
			scope = service.VerificationScopeSubsiteApplicationFee
		case "application_review":
			scope = service.VerificationScopeSubsiteApplicationReview
		}
	}
	return func(c *gin.Context) {
		siteID := 0
		if siteParam {
			siteID = subsiteParam(c, "id")
			if siteID == 0 {
				c.Abort()
				return
			}
		}
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10))
		if err != nil {
			subsiteError(c, model.ErrSubsiteInvalid)
			c.Abort()
			return
		}
		_ = c.Request.Body.Close()
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		digest := sha256.Sum256(body)
		actionForRequest := action
		params := []string{"domainId", "orderId", "userId", "tokenId", "resourceId"}
		if !siteParam {
			params = append(params, "id")
		}
		for _, param := range params {
			if target := c.Param(param); target != "" {
				n, err := strconv.ParseInt(target, 10, 64)
				if err != nil || n <= 0 {
					subsiteError(c, model.ErrSubsiteInvalid)
					c.Abort()
					return
				}
				actionForRequest += "/" + strconv.FormatInt(n, 10)
			}
		}
		operation, err := common.Marshal(service.SubsiteActionContext{SiteID: siteID, Action: actionForRequest, Digest: hex.EncodeToString(digest[:])})
		if err != nil {
			subsiteError(c, err)
			c.Abort()
			return
		}
		if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: scope, Context: operation}) != nil {
			c.Next()
		}
	}
}

func readSubsiteApplication(c *gin.Context) (subsiteApplicationRequest, bool) {
	var req subsiteApplicationRequest
	if err := c.ShouldBindJSON(&req); err == nil {
		req.Name = strings.TrimSpace(req.Name)
		req.Slug = strings.ToLower(strings.TrimSpace(req.Slug))
		req.Contact = strings.TrimSpace(req.Contact)
		if _, valid := model.NormalizeSubsiteHost(req.Slug + ".example"); valid && !strings.Contains(req.Slug, ".") && req.Name != "" {
			return req, true
		}
	}
	subsiteError(c, model.ErrSubsiteInvalid)
	return req, false
}

func GetMySubsiteApplication(c *gin.Context) {
	application, err := model.FindSubsiteApplication(c.Request.Context(), c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, application)
}

func ListMySubsiteNotices(c *gin.Context) {
	listSubsiteRows[model.SubsiteNotice](c, model.DB.Where("recipient_id = ?", c.GetInt("id")))
}

func ApplyForSubsite(c *gin.Context) {
	req, ok := readSubsiteApplication(c)
	if !ok {
		return
	}
	application := &model.SubsiteApplication{
		UserID:  c.GetInt("id"),
		Name:    req.Name,
		Slug:    req.Slug,
		Contact: req.Contact,
		Reason:  req.Reason,
	}
	if req.RequestID != nil {
		application.RequestID = new(strings.ToLower(*req.RequestID))
	}
	platformHost := common.GetEnvOrDefaultString("SUBSITE_PLATFORM_DOMAIN", "")
	if err := model.SubmitSubsiteApplication(c.Request.Context(), application, req.AcceptFee, req.FeeQuota, platformHost); err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, application)
}

func AdminCreateSubsite(c *gin.Context) {
	req, ok := readSubsiteApplication(c)
	if !ok {
		return
	}
	if req.OwnerID <= 0 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	site := &model.Subsite{OwnerID: req.OwnerID, Name: req.Name, Slug: req.Slug, Contact: req.Contact}
	if err := model.CreateSubsite(c.Request.Context(), site, c.GetInt("id"), common.GetEnvOrDefaultString("SUBSITE_PLATFORM_DOMAIN", "")); err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, site)
}

func AdminListSubsites(c *gin.Context) {
	listSubsiteRows[model.Subsite](c, model.DB)
}

func AdminListSubsiteApplications(c *gin.Context) {
	listSubsiteRows[model.SubsiteApplication](c, model.DB)
}

func listSubsiteRows[T any](c *gin.Context, db *gorm.DB) {
	listSubsiteQueryRows[T](c, db.Model(new(T)))
}

func listSubsiteQueryRows[T any](c *gin.Context, db *gorm.DB) {
	page := common.GetPageQuery(c)
	page.Page = min(max(page.Page, 1), 1000000)
	page.PageSize = min(max(page.PageSize, 1), 100)
	rows := []T{}
	query := db.WithContext(c.Request.Context())
	var total int64
	if err := query.Count(&total).Error; err != nil {
		subsiteError(c, err)
		return
	}
	if err := query.Order("id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&rows).Error; err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(rows)
	common.ApiSuccess(c, page)
}

func subsiteParam(c *gin.Context, name string) int {
	id, err := strconv.Atoi(c.Param(name))
	if err != nil || id <= 0 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return 0
	}
	return id
}

// 管理员读站长数据时从数据库取站长归属，保留实际登录人的会话身份。
func adminSubsiteReadOwner(c *gin.Context, siteID int) (int, bool) {
	var site model.Subsite
	if err := model.DB.WithContext(c.Request.Context()).Select("owner_id").Where("id = ?", siteID).Take(&site).Error; err != nil {
		subsiteError(c, err)
		return 0, false
	}
	if site.OwnerID <= 0 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return 0, false
	}
	return site.OwnerID, true
}

func AdminReviewSubsiteApplication(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		Status     string `json:"status" binding:"required,oneof=approved rejected closed"`
		ReviewNote string `json:"review_note" binding:"max=512"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	application, err := model.ReviewSubsiteApplication(c.Request.Context(), id, c.GetInt("id"), req.Status, strings.TrimSpace(req.ReviewNote), common.GetEnvOrDefaultString("SUBSITE_PLATFORM_DOMAIN", ""))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, application)
}

func GetOwnedSubsite(c *gin.Context) {
	subsiteDetail(c, 0, c.GetInt("id"))
}

func AdminGetSubsite(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		subsiteDetail(c, id, 0)
	}
}

func AdminRemoveSubsite(revokeOpening bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := subsiteParam(c, "id")
		if id == 0 {
			return
		}
		refunded, err := model.RemoveSubsite(c.Request.Context(), id, c.GetInt("id"), revokeOpening)
		if err != nil {
			subsiteError(c, err)
			return
		}
		common.ApiSuccess(c, gin.H{"refunded_quota": refunded})
	}
}

func GetOwnedSubsiteOverview(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	overview, err := model.GetOwnedSubsiteOverview(c.Request.Context(), id, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

func OwnerSubsiteAudit(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	if _, err := model.GetSubsiteDetail(c.Request.Context(), id, c.GetInt("id")); err != nil {
		subsiteError(c, err)
		return
	}
	listSubsiteRows[model.SubsiteAudit](c, model.DB.Omit("payment_evidence").Where("site_id = ? AND action NOT IN ?", id, []string{model.SubsiteRecoveryIssueAudit, model.SubsiteRecoveryCompleteAudit}))
}

func AdminSubsiteAudit(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		listSubsiteRows[model.SubsiteAudit](c, model.DB.Where("site_id = ?", id))
	}
}

func GetOwnedSubsiteCommission(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	summary, err := model.GetSubsiteCommissionSummary(id, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func ListOwnedSubsiteCommissionEntries(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		type commissionLine struct {
			ID             int64  `json:"id"`
			Reference      string `json:"reference"`
			GrossUnits     int64  `json:"gross_units"`
			ConfirmedUnits int64  `json:"confirmed_units"`
			ReversedUnits  int64  `json:"reversed_units"`
			SpentUnits     int64  `json:"spent_units"`
			AvailableAt    int64  `json:"available_at"`
			ConfirmedAt    int64  `json:"confirmed_at"`
			FrozenAt       int64  `json:"frozen_at"`
		}
		// 站点转让后，旧站长的结算记录仍归原受益人。
		query := ownedSubsiteQuery(c, id).Table(model.DB.NamingStrategy.TableName("SubsiteCommissionEntry")).
			Where("owner_id = ?", c.GetInt("id")).
			Select("id", "reference", "gross_units", "confirmed_units", "reversed_units", "spent_units", "available_at", "confirmed_at", "frozen_at")
		listSubsiteRows[commissionLine](c, query)
	}
}

func TransferOwnedSubsiteCommission(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		Reference   string `json:"reference" binding:"required,max=100"`
		AmountUnits int64  `json:"amount_units" binding:"required,gt=0"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.TransferSubsiteCommissionToPlatform(id, c.GetInt("id"), req.Reference, req.AmountUnits)
	subsiteMutationResult(c, err)
}

func subsiteDetail(c *gin.Context, siteID, ownerID int) {
	detail, err := model.GetSubsiteDetail(c.Request.Context(), siteID, ownerID)
	if err != nil {
		subsiteError(c, err)
		return
	}
	for i := range detail.Domains {
		domain := &detail.Domains[i]
		if !domain.Platform {
			domain.DNSZoneHint, _ = publicsuffix.EffectiveTLDPlusOne(domain.Host)
		}
	}
	target := service.SubsiteCNAMETarget()
	var openingApplicationID *int
	if ownerID == 0 {
		id, _, err := model.FindSubsiteOpeningApproval(model.DB.WithContext(c.Request.Context()), siteID)
		if err == nil {
			openingApplicationID = &id
		} else if !errors.Is(err, model.ErrSubsiteConflict) {
			subsiteError(c, err)
			return
		}
	}
	common.ApiSuccess(c, struct {
		*model.SubsiteDetail
		CNAMETarget          string `json:"cname_target"`
		CNAMEClaimEnabled    bool   `json:"cname_claim_enabled"`
		OpeningApplicationID *int   `json:"opening_application_id,omitempty"`
	}{detail, target, service.SubsiteCNAMEClaimEnabled(), openingApplicationID})
}

type subsiteBrandRequest struct {
	Name                  string  `json:"name" binding:"required,max=128"`
	Tagline               string  `json:"tagline" binding:"max=256"`
	Contact               string  `json:"contact" binding:"max=256"`
	LogoURL               string  `json:"logo_url" binding:"max=512"`
	Footer                string  `json:"footer" binding:"max=512"`
	ShowMainAnnouncements bool    `json:"show_main_announcements"`
	ModelPlazaDescription *string `json:"model_plaza_description" binding:"omitempty,max=10000"`
}

func validSubsiteLogoURL(value string) bool {
	if value == "" {
		return true
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil ||
		strings.Contains(value, "\\") || strings.HasSuffix(parsed.Host, ":") {
		return false
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return false
		}
	}
	ascii, err := idna.Lookup.ToASCII(parsed.Hostname())
	if err != nil {
		return false
	}
	host, ok := model.NormalizeSubsiteHost(ascii)
	if !ok {
		return false
	}
	// 徽标由浏览器加载。这里只校验公开域名格式，并保留原始查询参数。
	tld := host[strings.LastIndexByte(host, '.')+1:]
	_, public := publicsuffix.PublicSuffix(tld)
	return public && tld != "arpa"
}

func UpdateSubsiteBrand(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req subsiteBrandRequest
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	if req.ModelPlazaDescription != nil && (!utf8.ValidString(*req.ModelPlazaDescription) || strings.ContainsRune(*req.ModelPlazaDescription, 0)) {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	req.LogoURL = strings.TrimSpace(req.LogoURL)
	if !validSubsiteLogoURL(req.LogoURL) {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Enter a valid HTTPS URL."))
		return
	}
	err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), true, "brand_update", id, func(tx *gorm.DB, site *model.Subsite) error {
		updates := map[string]any{
			"name": strings.TrimSpace(req.Name), "tagline": strings.TrimSpace(req.Tagline), "contact": strings.TrimSpace(req.Contact),
			"logo_url": req.LogoURL, "footer": strings.TrimSpace(req.Footer), "show_main_announcements": req.ShowMainAnnouncements,
		}
		if req.ModelPlazaDescription != nil {
			updates["model_plaza_description"] = strings.TrimSpace(*req.ModelPlazaDescription)
		}
		return tx.Model(site).Updates(updates).Error
	})
	subsiteMutationResult(c, err)
}

func AdminUpdateSubsite(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		Status                   *string `json:"status" binding:"omitempty,oneof=pending active suspended closed"`
		SettlementDays           *int    `json:"settlement_days" binding:"omitempty,min=0,max=365"`
		CommissionBPS            *int    `json:"commission_bps" binding:"omitempty,min=0,max=10000"`
		WithdrawalsEnabled       *bool   `json:"withdrawals_enabled"`
		InvoiceEnabled           *bool   `json:"invoice_enabled"`
		MixedRebates             *bool   `json:"mixed_rebates"`
		TakeoverEnabled          *bool   `json:"takeover_enabled"`
		DailyOperatingLimitUnits *int64  `json:"daily_operating_limit_units" binding:"omitempty,min=0,max=9007199254740991"`
		MaxRedeemQuota           *int    `json:"max_redeem_quota" binding:"omitempty,min=0,max=9007199254740991"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	action := "policy_update"
	if req.Status == nil && req.SettlementDays == nil && req.CommissionBPS == nil && req.InvoiceEnabled == nil && req.MixedRebates == nil &&
		req.DailyOperatingLimitUnits == nil && req.MaxRedeemQuota == nil {
		switch {
		case req.TakeoverEnabled != nil && req.WithdrawalsEnabled == nil:
			action = "takeover_policy"
		case req.WithdrawalsEnabled != nil && req.TakeoverEnabled == nil:
			action = "withdrawal_policy"
		}
	}
	err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), false, action, id, func(tx *gorm.DB, site *model.Subsite) error {
		if req.Status != nil && *req.Status != site.Status {
			switch *req.Status {
			case model.SubsiteActive:
				var domains int64
				if err := tx.Model(&model.SubsiteDomain{}).Where("site_id = ? AND status = ?", id, model.SubsiteActive).Count(&domains).Error; err != nil {
					return err
				}
				groups, err := model.CountListedSubsiteGroups(tx, id)
				if err != nil {
					return err
				}
				switch {
				case domains == 0 && groups == 0:
					return common.NewMessage("Enable at least one domain and authorize and enable at least one group before activating this subsite.")
				case domains == 0:
					return common.NewMessage("Enable at least one domain before activating this subsite.")
				case groups == 0:
					return common.NewMessage("Authorize and enable at least one group before activating this subsite.")
				}
			case model.SubsiteSuspended:
				if site.Status != model.SubsiteActive {
					return model.ErrSubsiteConflict
				}
			case model.SubsiteClosed:
				if err := model.CloseSubsiteSubscriptionSalesTx(tx, id); err != nil {
					return err
				}
				users := tx.Model(&model.User{}).Select("id").Where("home_site_id = ?", id)
				if err := tx.Model(&model.Token{}).Where("user_id IN (?)", users).Update("status", common.TokenStatusDisabled).Error; err != nil {
					return err
				}
				if err := model.RecordSubsiteNoticeTx(tx, id, site.OwnerID, id, "site_closed", 0); err != nil {
					return err
				}
			default:
				return model.ErrSubsiteConflict
			}
			site.Status = *req.Status
		}
		if req.SettlementDays != nil {
			site.SettlementDays = *req.SettlementDays
		}
		if req.CommissionBPS != nil {
			site.CommissionBPS = *req.CommissionBPS
		}
		if req.WithdrawalsEnabled != nil {
			site.WithdrawalsEnabled = *req.WithdrawalsEnabled
		}
		if req.InvoiceEnabled != nil {
			site.InvoiceEnabled = *req.InvoiceEnabled
		}
		if req.MixedRebates != nil {
			site.MixedRebates = *req.MixedRebates
		}
		if req.TakeoverEnabled != nil {
			site.TakeoverEnabled = *req.TakeoverEnabled
		}
		if req.DailyOperatingLimitUnits != nil {
			site.DailyOperatingLimitUnits = *req.DailyOperatingLimitUnits
		}
		if req.MaxRedeemQuota != nil {
			site.MaxRedeemQuota = *req.MaxRedeemQuota
		}
		return tx.Save(site).Error
	})
	var reason *common.Message
	if errors.As(err, &reason) {
		common.ApiErrorStatus(c, http.StatusConflict, reason)
		return
	}
	subsiteMutationResult(c, err)
}

func OwnerUpdateSubsiteGroups(c *gin.Context) { updateSubsiteGroups(c, false) }

func AdminGetSubsiteClosure(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	finance, err := model.GetSubsiteClosureFinance(id)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, finance)
}

func AdminGetSubsiteOwnerTransfer(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	result, err := model.GetSubsiteOwnerTransferStatus(c.Request.Context(), id)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func AdminTransferSubsiteOwner(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		ExpectedOwnerID int    `json:"expected_owner_id"`
		NewOwnerID      int    `json:"new_owner_id"`
		Reason          string `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.TransferSubsiteOwnership(c.Request.Context(), id, c.GetInt("id"), req.ExpectedOwnerID, req.NewOwnerID, req.Reason)
	subsiteMutationResult(c, err)
}

func AdminReconcileSubsiteClosure(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	err := model.DB.Create(&model.SubsiteAudit{SiteID: id, ActorID: c.GetInt("id"), Action: "closure_reconcile", SubjectID: id}).Error
	if err == nil {
		err = model.ReconcileClosedSubsite(id)
	}
	if err != nil {
		subsiteError(c, err)
		return
	}
	AdminGetSubsiteClosure(c)
}

func GetMySubsiteTakeover(c *gin.Context) {
	result, err := model.GetSubsiteTakeoverStatus(c.Request.Context(), c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func AcceptMySubsiteTakeover(c *gin.Context) {
	if err := model.AcceptSubsiteTakeover(c.Request.Context(), c.GetInt("id")); err != nil {
		subsiteError(c, err)
		return
	}
	GetMySubsiteTakeover(c)
}

func AdminUpdateSubsiteGroups(c *gin.Context) { updateSubsiteGroups(c, true) }

func AdminPreviewSubsiteGroups(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		Groups []model.SubsiteGroup `json:"groups" binding:"required,min=1,max=300"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	for _, group := range req.Groups {
		if _, ok := boundedText(group.GroupName, 64, true); !ok || len(group.DisplayName) > 128 || len(group.Description) > 512 {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
	}
	result, err := model.PreviewSubsiteQuoteImpact(c.Request.Context(), id, req.Groups)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func updateSubsiteGroups(c *gin.Context, platform bool) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		Groups []model.SubsiteGroup `json:"groups" binding:"required,min=1,max=300"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	for _, group := range req.Groups {
		if _, ok := boundedText(group.GroupName, 64, true); !ok || len(group.DisplayName) > 128 || len(group.Description) > 512 {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
	}
	err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), !platform, "groups_update", id, func(tx *gorm.DB, site *model.Subsite) error {
		return model.UpdateSubsiteGroups(tx, site, req.Groups, platform)
	})
	subsiteMutationResult(c, err)
}

func AddSubsiteDomain(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var req struct {
		Host string `json:"host" binding:"required,max=254"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	host, ok := model.NormalizeSubsiteHost(req.Host)
	if !ok || strings.HasSuffix(host, ".invalid") || service.IsSubsiteEdgeHost(host, service.SubsiteCNAMETarget()) {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	for name := range strings.SplitSeq(common.GetEnvOrDefaultString("SUBSITE_MAIN_HOSTS", ""), ",") {
		if name, ok := model.NormalizeSubsiteHost(name); ok && name == host {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
	}
	platform, _ := model.NormalizeSubsiteHost(common.GetEnvOrDefaultString("SUBSITE_PLATFORM_DOMAIN", ""))
	if platform != "" && (host == platform || strings.HasSuffix(host, "."+platform)) {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	var challenge [24]byte
	if _, err := rand.Read(challenge[:]); err != nil {
		subsiteError(c, err)
		return
	}
	domain := &model.SubsiteDomain{SiteID: id, Host: host, Status: model.SubsitePending, TXTName: "_newapi-subsite." + host, TXTValue: "newapi-" + hex.EncodeToString(challenge[:])}
	err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), true, "domain_add", id, func(tx *gorm.DB, _ *model.Subsite) error {
		return model.AddSubsiteDomainTx(tx, domain, time.Now())
	})
	if err != nil {
		subsiteError(c, err)
		return
	}
	domain.DNSZoneHint, _ = publicsuffix.EffectiveTLDPlusOne(domain.Host)
	common.ApiSuccess(c, domain)
}

func VerifySubsiteDomain(c *gin.Context) {
	switch c.Query("stage") {
	case "":
		verifySubsiteDomain(c, service.CheckSubsiteDomainForActivation)
	case "dns":
		verifySubsiteDomain(c, service.CheckSubsiteDNSRecords)
	default:
		subsiteError(c, model.ErrSubsiteInvalid)
	}
}

func verifySubsiteDomain(c *gin.Context, checkDomain func(context.Context, model.SubsiteDomain) service.SubsiteDomainReadiness) {
	id, domainID := subsiteDomainParams(c)
	if id == 0 {
		return
	}
	detail, err := model.GetSubsiteDetail(c.Request.Context(), id, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	var domain model.SubsiteDomain
	for _, item := range detail.Domains {
		if item.ID == domainID {
			domain = item
			break
		}
	}
	if domain.ID == 0 || domain.Platform || domain.TXTValue == "" {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	if c.Query("stage") == "dns" {
		if detail.Site == nil || (detail.Site.Status != model.SubsitePending && detail.Site.Status != model.SubsiteActive) {
			subsiteError(c, model.ErrSubsiteConflict)
			return
		}
		// 这个结果仅供配置向导使用。最终验证会重新查询 DNS，并验证证书及回源。
		common.ApiSuccess(c, checkDomain(c.Request.Context(), domain))
		return
	}
	readiness := checkDomain(c.Request.Context(), domain)
	actor := c.GetInt("id")
	err = model.MutateSubsite(c.Request.Context(), id, actor, true, "domain_verify", domain.ID, func(tx *gorm.DB, site *model.Subsite) error {
		current, err := model.LockSubsiteDomain(tx, id, domain.ID)
		if err != nil {
			return err
		}
		if current.Host != domain.Host || current.TXTName != domain.TXTName || current.TXTValue != domain.TXTValue ||
			current.Platform != domain.Platform || current.AuthRevision != domain.AuthRevision {
			return model.ErrSubsiteConflict
		}
		if current.Status != domain.Status {
			if domain.Status == model.SubsitePending && current.Status == model.SubsiteActive && readiness.FullyVerified() {
				// 后台已在探测期间启用同一绑定，本次验证也可以成功返回。
				return nil
			}
			return model.ErrSubsiteConflict
		}
		// 管理员恢复停用域名时也会暂时置为待启用，仅首次登记的域名允许自助启用。
		initial := (site.Status == model.SubsitePending || site.Status == model.SubsiteActive) && current.Status == model.SubsitePending && current.AuthRevision == model.SubsiteDomainInitialAuthRevision
		activate := initial && readiness.FullyVerified()
		now := time.Now()
		updates := subsiteDomainCheckFields(readiness, activate, now)
		if initial && !activate {
			updates["recheck_at"] = now.Add(model.SubsiteDomainActivationWindow).Unix()
			if readiness.DNSVerified && readiness.CNAMEReady {
				updates["recheck_at"] = now.Add(time.Minute).Unix()
				readiness.ActivationRetryUntil = now.Add(model.SubsiteDomainActivationWindow).Unix()
			}
		}
		if err := tx.Model(current).Updates(updates).Error; err != nil {
			return err
		}
		if activate {
			if err := tx.Create(&model.SubsiteAudit{SiteID: id, ActorID: actor, Action: "domain_active", SubjectID: current.ID}).Error; err != nil {
				return err
			}
		}
		if readiness.FullyVerified() && (activate || current.Status == model.SubsiteActive) {
			return model.ActivateSubsiteForVerifiedDomainTx(tx, site, current.ID, actor)
		}
		return nil
	})
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, readiness)
}

func subsiteDomainCheckFields(readiness service.SubsiteDomainReadiness, activate bool, checkedAt time.Time) map[string]any {
	now := checkedAt.Unix()
	updates := map[string]any{"verified_at": int64(0), "cname_ready_at": int64(0), "https_ready_at": int64(0)}
	if readiness.DNSVerified {
		updates["verified_at"] = now
	}
	if readiness.CNAMEReady {
		updates["cname_ready_at"] = now
	}
	if readiness.HTTPSReady {
		updates["https_ready_at"] = now
	}
	if activate {
		updates["status"] = model.SubsiteActive
		updates["recheck_at"] = checkedAt.Add(model.SubsiteDomainRecheckInterval).Unix()
		updates["failed_since"] = 0
	}
	return updates
}

func DeleteSubsiteDomain(platform bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, domainID := subsiteDomainParams(c)
		if id == 0 {
			return
		}
		err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), !platform, "domain_delete", domainID, func(tx *gorm.DB, site *model.Subsite) error {
			domain, err := model.LockSubsiteDomain(tx, id, domainID)
			if err != nil {
				return err
			}
			return model.RetireSubsiteDomainTx(tx, site, domain, platform, time.Now())
		})
		subsiteMutationResult(c, err)
	}
}

func SetPrimarySubsiteDomain(platform bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, domainID := subsiteDomainParams(c)
		if id == 0 {
			return
		}
		err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), !platform, "domain_primary", domainID, func(tx *gorm.DB, site *model.Subsite) error {
			domain, err := model.LockSubsiteDomain(tx, id, domainID)
			if err != nil {
				return err
			}
			if domain.Status != model.SubsiteActive {
				return model.ErrSubsiteConflict
			}
			if err := tx.Model(site).Update("primary_domain_id", domainID).Error; err != nil {
				return err
			}
			return model.RecordSubsiteNoticeTx(tx, site.ID, site.OwnerID, domainID, "domain_primary", time.Now().Unix())
		})
		subsiteMutationResult(c, err)
	}
}

func AdminUpdateSubsiteDomain(c *gin.Context) {
	id, domainID := subsiteDomainParams(c)
	if id == 0 {
		return
	}
	var req struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	updates := map[string]any{"status": req.Status}
	var verified model.SubsiteDomain
	if req.Status == model.SubsiteActive {
		if err := model.DB.WithContext(c.Request.Context()).Where("id = ? AND site_id = ?", domainID, id).Take(&verified).Error; err != nil {
			subsiteError(c, err)
			return
		}
		if !verified.Platform {
			if verified.Status == model.SubsiteDomainDisabled && strings.TrimSpace(common.GetEnvOrDefaultString("SUBSITE_TLS_ASK_PORT", "")) != "" {
				err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), false, "domain_prepare_tls", domainID, func(tx *gorm.DB, _ *model.Subsite) error {
					current, err := model.LockSubsiteDomain(tx, id, domainID)
					if err != nil {
						return err
					}
					if current.Status != model.SubsiteDomainDisabled || current.AuthRevision != verified.AuthRevision {
						return model.ErrSubsiteConflict
					}
					return tx.Model(current).Updates(map[string]any{"status": model.SubsitePending, "auth_revision": gorm.Expr("auth_revision + ?", 1)}).Error
				})
				if err != nil {
					subsiteError(c, err)
					return
				}
				verified.AuthRevision++
				verified.Status = model.SubsitePending
			}
			readiness := service.CheckSubsiteDomainForActivation(c.Request.Context(), verified)
			if !readiness.FullyVerified() {
				subsiteError(c, model.ErrSubsiteConflict)
				return
			}
			updates = subsiteDomainCheckFields(readiness, true, time.Now())
		}
	}
	err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), false, "domain_"+req.Status, domainID, func(tx *gorm.DB, site *model.Subsite) error {
		domain, err := model.LockSubsiteDomain(tx, id, domainID)
		if err != nil {
			return err
		}
		if domain.Status == model.SubsiteDomainRetired || req.Status == model.SubsiteDomainDisabled && site.PrimaryDomainID == domain.ID {
			return model.ErrSubsiteConflict
		}
		if req.Status == model.SubsiteActive && (domain.Host != verified.Host || domain.TXTValue != verified.TXTValue || domain.Platform != verified.Platform || domain.AuthRevision != verified.AuthRevision || domain.Status != verified.Status) {
			return model.ErrSubsiteConflict
		}
		if req.Status == model.SubsiteDomainDisabled && domain.Status == model.SubsiteActive && site.Status != model.SubsitePending {
			var others int64
			if err := tx.Model(&model.SubsiteDomain{}).Where("site_id = ? AND status = ? AND id <> ?", id, model.SubsiteActive, domainID).Count(&others).Error; err != nil {
				return err
			}
			if others == 0 {
				return model.ErrSubsiteConflict
			}
		}
		if req.Status == model.SubsiteDomainDisabled {
			updates["auth_revision"] = gorm.Expr("auth_revision + ?", 1)
		}
		if err := tx.Model(domain).Updates(updates).Error; err != nil {
			return err
		}
		if req.Status == model.SubsiteActive && !domain.Platform {
			return model.ActivateSubsiteForVerifiedDomainTx(tx, site, domain.ID, c.GetInt("id"))
		}
		return nil
	})
	subsiteMutationResult(c, err)
}

func subsiteDomainParams(c *gin.Context) (int, int) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return 0, 0
	}
	domainID := subsiteParam(c, "domainId")
	if domainID == 0 {
		return 0, 0
	}
	return id, domainID
}

func subsiteMutationResult(c *gin.Context, err error) {
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func subsiteTransferMutationResult(c *gin.Context, source string, err error) {
	if errors.Is(err, model.ErrSubsiteInsufficientQuota) {
		message := "Platform balance is insufficient for this transfer."
		if source == "commission" {
			message = "Available commission is insufficient for this transfer. Select platform balance or reduce the amount."
		}
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage(message))
		return
	}
	subsiteMutationResult(c, err)
}
