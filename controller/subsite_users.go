package controller

import (
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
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
	if !service.SubsiteAuthMailAvailable(nil) {
		subsiteError(c, model.ErrSubsiteConflict)
		return
	}
	site, domain, user, token, err := model.IssueOwnedSubsitePasswordReset(c.Request.Context(), siteID, userID, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	if err := deliverPasswordResetEmail(c, user, "https://"+domain.Host, site.Name, token); err != nil {
		target := model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{Site: site, Domain: domain, Host: domain.Host})
		model.CancelSubsitePasswordReset(target, token)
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
	if err := deliverAccountRecoveryEmail(c, user, common.SystemName, link.String(), int(model.SubsiteAccountRecoveryTTL/time.Minute)); err != nil {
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
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Status      int    `json:"status"`
}

func ownedSubsiteQuery(c *gin.Context, siteID int) *gorm.DB {
	return model.DB.WithContext(c.Request.Context()).Where("site_id = ? AND site_id IN (?)", siteID,
		model.DB.Model(&model.Subsite{}).Select("id").Where("owner_id = ?", c.GetInt("id")))
}

func ListOwnedSubsiteUsers(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	query := model.DB.WithContext(c.Request.Context()).Model(&model.User{}).
		Where("home_site_id = ? AND home_site_id IN (?)", siteID,
			model.DB.Model(&model.Subsite{}).Select("id").Where("owner_id = ?", c.GetInt("id")))
	page := common.GetPageQuery(c)
	if name := strings.TrimSpace(c.Query("username")); name != "" {
		query = query.Where("username = ?", name)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		subsiteError(c, err)
		return
	}
	items := []subsiteUserView{}
	if err := query.Select("id", "username", "display_name", "status").Order("id DESC").
		Offset(page.GetStartIdx()).Limit(page.GetPageSize()).Find(&items).Error; err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(items)
	common.ApiSuccess(c, page)
}

func ListOwnedSubsiteOrders(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.SubsiteRechargeBatch](c, ownedSubsiteQuery(c, siteID).Where("source = ? AND user_id > 0 AND origin_batch_id = 0", "payment"))
	}
}

func ListOwnedSubsiteUserGroups(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	userID := subsiteParam(c, "userId")
	if userID == 0 {
		return
	}
	members := model.DB.Model(&model.User{}).Select("id").Where("id = ? AND home_site_id = ?", userID, siteID)
	listSubsiteRows[model.SubsiteUserGroup](c, ownedSubsiteQuery(c, siteID).Where("user_id IN (?)", members))
}

func ListOwnedSubsiteUserTokens(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	userID := subsiteParam(c, "userId")
	if userID == 0 {
		return
	}
	if err := verifySubsiteOwnerMember(c, siteID, userID); err != nil {
		subsiteError(c, err)
		return
	}
	page := common.GetPageQuery(c)
	tokens, total, err := model.ListUserTokensAtSite(c.Request.Context(), userID, siteID, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(buildMaskedTokenResponses(tokens))
	common.ApiSuccess(c, page)
}

func verifySubsiteOwnerMember(c *gin.Context, siteID, userID int) error {
	owned := model.DB.Model(&model.Subsite{}).Select("id").Where("id = ? AND owner_id = ?", siteID, c.GetInt("id"))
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
	var req model.SubsiteUserGroup
	if err := c.ShouldBindJSON(&req); err != nil || req.UserID <= 0 || req.SubsiteGroupID <= 0 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.MutateSubsite(c.Request.Context(), siteID, c.GetInt("id"), true, "user_group", req.UserID, func(tx *gorm.DB, site *model.Subsite) error {
		return model.SetSubsiteUserGroup(tx, site, req)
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
