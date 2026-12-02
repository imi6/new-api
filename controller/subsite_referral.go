package controller

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GetOwnedSubsiteReferrals(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	settings, err := model.GetOwnedSubsiteReferralSettings(c.Request.Context(), siteID, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, settings)
}

func ListOwnedSubsiteReferralMembers(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	username := strings.TrimSpace(c.Query("username"))
	if len(username) > 128 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	page := common.GetPageQuery(c)
	if err := model.ListOwnedSubsiteReferralMembers(c.Request.Context(), siteID, c.GetInt("id"), username, page); err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, page)
}

func UpdateOwnedSubsiteReferrals(userRate bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		siteID := subsiteParam(c, "id")
		if siteID == 0 {
			return
		}
		userID := 0
		if userRate {
			userID = subsiteParam(c, "userId")
			if userID == 0 {
				return
			}
		}
		var input model.SubsiteReferralUpdate
		if c.ShouldBindJSON(&input) != nil {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		subsiteMutationResult(c, model.UpdateOwnedSubsiteReferral(c.Request.Context(), siteID, c.GetInt("id"), userID, input))
	}
}

func GetMySubsiteReferral(c *gin.Context) {
	site := middleware.CurrentSubsite(c)
	if site == nil {
		subsiteError(c, gorm.ErrRecordNotFound)
		return
	}
	summary, err := model.GetSubsiteReferralSummary(c.Request.Context(), site, c.GetInt("id"), middleware.SubsiteCommerceAvailable(c))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func ListMySubsiteReferralRecords(c *gin.Context) {
	page := common.GetPageQuery(c)
	if err := model.ListMySubsiteReferralRecords(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), page); err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, page)
}
