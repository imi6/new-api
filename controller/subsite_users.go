package controller

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func SendOwnedSubsiteUserPasswordReset(c *gin.Context) {
	setAuthNoStore(c)
	siteID, userID := subsiteParam(c, "id"), subsiteParam(c, "userId")
	if siteID == 0 || userID == 0 {
		return
	}
	site, domain, user, token, err := model.IssueOwnedSubsitePasswordReset(c.Request.Context(), siteID, userID, c.GetInt("id"))
	if errors.Is(err, model.ErrSubsitePasswordResetRequiresTwoFA) {
		common.ApiErrorT(c, "This user must enable two-factor authentication before you can send a password reset email through custom SMTP.")
		return
	}
	if err != nil {
		subsiteError(c, err)
		return
	}
	if err := deliverPasswordResetEmail(c, site, user, "https://"+domain.Host, token); err != nil {
		target := model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{Site: site, Domain: domain, Host: domain.Host})
		model.CancelSubsitePasswordReset(target, token)
		var message *common.Message
		if site.PasswordResetRequiresTwoFA() && errors.As(err, &message) {
			common.ApiError(c, message)
			return
		}
		common.ApiErrorT(c, "Failed to send reset email")
		return
	}
	common.ApiSuccess(c, nil)
}

func AdminIssueSubsiteAccountRecovery(c *gin.Context) {
	setAuthNoStore(c)
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	userID := subsiteParam(c, "userId")
	if userID == 0 {
		return
	}
	var req struct {
		Reference string `json:"verification_reference" binding:"required,max=128"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	host := middleware.SubsiteRequestHost(c)
	if !middleware.IsSubsiteMainHost(host) || !service.SubsiteAuthMailAvailable(nil) {
		subsiteError(c, model.ErrSubsiteConflict)
		return
	}
	user, token, expiresAt, err := model.IssueSubsiteAccountRecovery(c.Request.Context(), siteID, userID, c.GetInt("id"), req.Reference)
	if err != nil {
		subsiteError(c, err)
		return
	}
	link := url.URL{Scheme: "https", Host: host, Path: "/reset", Fragment: "recovery=" + token}
	if err := deliverAccountRecoveryEmail(c, nil, user, link.String(), int(model.SubsiteAccountRecoveryTTL/time.Minute)); err != nil {
		if cancelErr := model.CancelSubsiteAccountRecovery(c.Request.Context(), token); cancelErr != nil {
			subsiteError(c, cancelErr)
			return
		}
		common.ApiErrorT(c, "Failed to send reset email")
		return
	}
	common.ApiSuccess(c, gin.H{"expires_at": expiresAt.Unix()})
}

type subsiteUserView struct {
	ID             int                             `json:"id"`
	Username       string                          `json:"username"`
	DisplayName    string                          `json:"display_name"`
	Status         int                             `json:"status"`
	CreatedAt      int64                           `json:"created_at"`
	KeyCount       int64                           `json:"key_count"`
	PaidTopUpQuota int64                           `json:"paid_top_up_quota"`
	Wallet         *model.SubsiteMemberWalletStats `json:"wallet,omitempty" gorm:"-"`
}

func ownedSubsiteQuery(c *gin.Context, siteID int) *gorm.DB {
	return subsiteOwnerQuery(c, siteID, c.GetInt("id"))
}

func subsiteOwnerQuery(c *gin.Context, siteID, ownerID int) *gorm.DB {
	return model.DB.WithContext(c.Request.Context()).Where("site_id = ? AND site_id IN (?)", siteID,
		model.DB.Model(&model.Subsite{}).Select("id").Where("owner_id = ?", ownerID))
}

func AdminListSubsiteUsers(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	query := model.DB.Model(&model.User{}).Where("home_site_id = ?", siteID)
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		if id, err := strconv.Atoi(keyword); err == nil && id > 0 {
			query = query.Where("(username = ? OR id = ?)", keyword, id)
		} else {
			query = query.Where("username = ?", keyword)
		}
	}
	if c.Query("details") == "1" {
		ownerID, ok := adminSubsiteReadOwner(c, siteID)
		if ok {
			listSubsiteUserStats(c, siteID, ownerID, query)
		}
		return
	}
	type registeredUser struct {
		ID          int    `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Status      int    `json:"status"`
		CreatedAt   int64  `json:"created_at"`
	}
	listSubsiteQueryRows[registeredUser](c, query.Select("id", "username", "display_name", "status", "created_at"))
}

func ListOwnedSubsiteUsers(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	query := model.DB.WithContext(c.Request.Context()).Model(&model.User{}).
		Where("home_site_id = ? AND home_site_id IN (?)", siteID,
			model.DB.Model(&model.Subsite{}).Select("id").Where("owner_id = ?", c.GetInt("id")))
	if name := strings.TrimSpace(c.Query("username")); name != "" {
		query = query.Where("username = ?", name)
	}
	listSubsiteUserStats(c, siteID, c.GetInt("id"), query)
}

func listSubsiteUserStats(c *gin.Context, siteID, ownerID int, query *gorm.DB) {
	query = query.WithContext(c.Request.Context())
	page := common.GetPageQuery(c)
	page.Page = min(max(page.Page, 1), 1000000)
	page.PageSize = min(max(page.PageSize, 1), 100)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		subsiteError(c, err)
		return
	}
	items := []subsiteUserView{}
	if err := query.Select("id", "username", "display_name", "status", "created_at").Order("id DESC").
		Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&items).Error; err != nil {
		subsiteError(c, err)
		return
	}
	if len(items) > 0 {
		users := make(map[int]*subsiteUserView, len(items))
		ids := make([]int, len(items))
		for i := range items {
			ids[i] = items[i].ID
			users[ids[i]] = &items[i]
		}
		var counts []struct {
			UserID int
			Total  int64
		}
		if err := subsiteOwnerQuery(c, siteID, ownerID).Model(&model.Token{}).Where("user_id IN ?", ids).
			Select("user_id, COUNT(*) AS total").Group("user_id").Scan(&counts).Error; err != nil {
			subsiteError(c, err)
			return
		}
		for _, row := range counts {
			users[row.UserID].KeyCount = row.Total
		}
		// 只累计原始支付批次到账的额度，排除团队划拨、纠错、发码、赠送和主站充值。
		var credits []struct {
			UserID int
			Total  int64
		}
		if err := subsiteOwnerQuery(c, siteID, ownerID).Model(&model.SubsiteRechargeBatch{}).
			Where("user_id IN ? AND source = ? AND origin_batch_id = 0 AND correction_batch_id = 0 AND paid_minor > 0", ids, "payment").
			Select("user_id, SUM(original_quota) AS total").Group("user_id").Scan(&credits).Error; err != nil {
			subsiteError(c, err)
			return
		}
		for _, row := range credits {
			users[row.UserID].PaidTopUpQuota = row.Total
		}
		wallets, err := model.ListOwnedSubsiteMemberWalletStats(c.Request.Context(), siteID, ownerID, ids)
		if err != nil {
			logger.LogWarn(c.Request.Context(), "failed to read subsite %d member wallet statistics: %v", siteID, err)
		} else {
			for i := range wallets {
				users[wallets[i].UserID].Wallet = &wallets[i]
			}
		}
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

type subsitePaymentOrderView struct {
	ID            int    `json:"id"`
	UserID        int    `json:"user_id"`
	OrderNo       string `json:"order_no"`
	Status        string `json:"status"`
	Currency      string `json:"currency"`
	PaidMinor     *int64 `json:"paid_minor"`
	RefundedMinor *int64 `json:"refunded_minor"`
	OriginalQuota *int64 `json:"original_quota"`
	Available     *int64 `json:"available"`
	CreatedAt     int64  `json:"created_at"`
}

func ListOwnedSubsiteOrders(c *gin.Context) {
	listSubsitePaymentOrders(c, false)
}

func AdminListSubsiteOrders(c *gin.Context) {
	listSubsitePaymentOrders(c, true)
}

func subsiteReadOwnerIDs(c *gin.Context, admin bool) (int, int, bool) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return 0, 0, false
	}
	if admin {
		ownerID, ok := adminSubsiteReadOwner(c, siteID)
		return siteID, ownerID, ok
	}
	return siteID, c.GetInt("id"), true
}

func listSubsitePaymentOrders(c *gin.Context, admin bool) {
	siteID, ownerID, ok := subsiteReadOwnerIDs(c, admin)
	if !ok {
		return
	}
	if c.Query("view") != "payments" {
		listSubsiteRows[model.SubsiteRechargeBatch](c, subsiteOwnerQuery(c, siteID, ownerID).Where("source = ? AND user_id > 0 AND origin_batch_id = 0", "payment"))
		return
	}
	db := model.DB.WithContext(c.Request.Context())
	owned := db.Model(&model.Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, ownerID)
	orders := db.Table(db.NamingStrategy.TableName("TopUp")+" AS o").Where("o.site_id IN (?)", owned)
	if orderNo := strings.TrimSpace(c.Query("order_no")); orderNo != "" {
		if len(orderNo) > 255 {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		orders = orders.Where("o.trade_no = ?", orderNo)
	}
	if value := strings.TrimSpace(c.Query("user_id")); value != "" {
		userID, err := strconv.Atoi(value)
		if err != nil || userID <= 0 {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		orders = orders.Where("o.user_id = ?", userID)
	}
	// 原支付单贯穿所有支付状态。只有原单已到账时，才展示真实入账和退款金额。
	orders = orders.Joins("LEFT JOIN "+db.NamingStrategy.TableName("SubsiteRechargeBatch")+
		" AS b ON b.site_id = o.site_id AND b.user_id = o.user_id AND b.order_no = o.trade_no AND b.source = ? AND b.origin_batch_id = 0 AND b.correction_batch_id = 0 AND o.status = ?", "payment", common.TopUpStatusSuccess)
	refunds := db.Table(db.NamingStrategy.TableName("SubsiteRefund")+" AS r").
		Where("r.batch_id = b.id AND r.site_id = b.site_id AND r.user_id = b.user_id AND r.currency = b.currency AND r.status = ?", "refunded")
	switch status := strings.TrimSpace(c.Query("status")); status {
	case "":
	case common.TopUpStatusPending, common.TopUpStatusSuccess, common.TopUpStatusFailed, common.TopUpStatusExpired:
		orders = orders.Where("o.status = ?", status)
	case "refunded":
		orders = orders.Where("EXISTS (?)", refunds.Session(&gorm.Session{}).Select("1"))
	default:
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	page := common.GetPageQuery(c)
	page.Page = min(max(page.Page, 1), 1000000)
	page.PageSize = min(max(page.PageSize, 1), 100)
	var total int64
	if err := orders.Count(&total).Error; err != nil {
		subsiteError(c, err)
		return
	}
	rows := []subsitePaymentOrderView{}
	err := orders.Select(`o.id, o.user_id, o.trade_no AS order_no, o.status, o.create_time AS created_at,
		COALESCE(b.currency, o.paid_currency, '') AS currency, b.paid_minor, b.original_quota, b.available,
		CASE WHEN b.id IS NOT NULL THEN (?) END AS refunded_minor`, refunds.Select("COALESCE(SUM(r.paid_minor), 0)")).
		Order("o.id DESC").Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Scan(&rows).Error
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(rows)
	common.ApiSuccess(c, page)
}

func ListOwnedSubsiteUserGroups(c *gin.Context) {
	listSubsiteUserGroups(c, false)
}

func AdminListSubsiteUserGroups(c *gin.Context) {
	listSubsiteUserGroups(c, true)
}

func listSubsiteUserGroups(c *gin.Context, admin bool) {
	siteID, ownerID, ok := subsiteReadOwnerIDs(c, admin)
	if !ok {
		return
	}
	userID := subsiteParam(c, "userId")
	if userID == 0 {
		return
	}
	members := model.DB.Model(&model.User{}).Select("id").Where("id = ? AND home_site_id = ?", userID, siteID)
	listSubsiteRows[model.SubsiteUserGroup](c, subsiteOwnerQuery(c, siteID, ownerID).Where("user_id IN (?)", members))
}

func ListOwnedSubsiteUserTokens(c *gin.Context) {
	listSubsiteUserTokens(c, false)
}

func AdminListSubsiteUserTokens(c *gin.Context) {
	listSubsiteUserTokens(c, true)
}

func listSubsiteUserTokens(c *gin.Context, admin bool) {
	siteID, ownerID, ok := subsiteReadOwnerIDs(c, admin)
	if !ok {
		return
	}
	userID := subsiteParam(c, "userId")
	if userID == 0 {
		return
	}
	if err := verifySubsiteOwnerMember(c, siteID, userID, ownerID); err != nil {
		subsiteError(c, err)
		return
	}
	page := common.GetPageQuery(c)
	page.Page = min(max(page.Page, 1), 1000000)
	page.PageSize = min(max(page.PageSize, 1), 100)
	tokens, total, err := model.ListUserTokensAtSite(c.Request.Context(), userID, siteID, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(buildMaskedTokenResponses(tokens))
	common.ApiSuccess(c, page)
}

func verifySubsiteOwnerMember(c *gin.Context, siteID, userID, ownerID int) error {
	owned := model.DB.Model(&model.Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, ownerID)
	var user model.User
	return model.DB.WithContext(c.Request.Context()).Select("id").
		Where("id = ? AND home_site_id IN (?)", userID, owned).Take(&user).Error
}

func DisableOwnedSubsiteUserToken(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	userID := subsiteParam(c, "userId")
	if userID == 0 {
		return
	}
	tokenID := subsiteParam(c, "tokenId")
	if tokenID == 0 {
		return
	}
	err := model.MutateSubsite(c.Request.Context(), siteID, c.GetInt("id"), true, "user_token_disable", tokenID, func(tx *gorm.DB, site *model.Subsite) error {
		member := tx.Model(&model.User{}).Select("id").Where("home_site_id = ? AND id = ?", site.ID, userID)
		var token model.Token
		if err := tx.Where("id = ? AND site_id = ? AND user_id IN (?)", tokenID, site.ID, member).Take(&token).Error; err != nil {
			return err
		}
		return token.DisableWithTx(tx)
	})
	subsiteMutationResult(c, err)
}

func SetOwnedSubsiteUserGroup(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		model.SubsiteUserGroup
		Previous *model.SubsiteUserGroupRate `json:"previous"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.UserID <= 0 || req.SubsiteGroupID <= 0 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.MutateSubsite(c.Request.Context(), siteID, c.GetInt("id"), true, "user_group", req.UserID, func(tx *gorm.DB, site *model.Subsite) error {
		return model.SetSubsiteUserGroup(tx, site, req.SubsiteUserGroup, req.Previous)
	})
	subsiteMutationResult(c, err)
}

func SetOwnedSubsiteUserStatus(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	var req struct {
		UserID int `json:"user_id" binding:"required,min=1"`
		Status int `json:"status" binding:"required,oneof=1 2"`
	}
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.MutateSubsite(c.Request.Context(), siteID, c.GetInt("id"), true, "user_status", req.UserID, func(tx *gorm.DB, site *model.Subsite) error {
		return model.SetSubsiteMemberStatus(tx, site.ID, req.UserID, req.Status)
	})
	if err == nil {
		err = model.PublishUserAuthCache(req.UserID)
	}
	subsiteMutationResult(c, err)
}
