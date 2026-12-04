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
	getSubsiteReferralSettings(c, false)
}

func AdminGetSubsiteReferrals(c *gin.Context) {
	getSubsiteReferralSettings(c, true)
}

func getSubsiteReferralSettings(c *gin.Context, admin bool) {
	siteID, ownerID, ok := subsiteReadOwnerIDs(c, admin)
	if !ok {
		return
	}
	settings, err := model.GetOwnedSubsiteReferralSettings(c.Request.Context(), siteID, ownerID)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, settings)
}

func ListOwnedSubsiteReferralMembers(c *gin.Context) {
	listSubsiteReferralMembers(c, false)
}

func AdminListSubsiteReferralMembers(c *gin.Context) {
	listSubsiteReferralMembers(c, true)
}

func listSubsiteReferralMembers(c *gin.Context, admin bool) {
	siteID, ownerID, ok := subsiteReadOwnerIDs(c, admin)
	if !ok {
		return
	}
	username := strings.TrimSpace(c.Query("username"))
	if len(username) > 128 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	page := common.GetPageQuery(c)
	if err := model.ListOwnedSubsiteReferralMembers(c.Request.Context(), siteID, ownerID, username, page); err != nil {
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
	onSubsite := site != nil
	if site == nil {
		siteID, err := middleware.SelfAfterSalesSiteID(c)
		if err != nil {
			subsiteError(c, err)
			return
		}
		if siteID <= 0 {
			subsiteError(c, gorm.ErrRecordNotFound)
			return
		}
		site = &model.Subsite{}
		if err := model.DB.WithContext(c.Request.Context()).Select("id", "status", "mixed_rebates").First(site, siteID).Error; err != nil {
			subsiteError(c, err)
			return
		}
	}
	summary, err := model.GetSubsiteReferralSummary(c.Request.Context(), site, c.GetInt("id"), onSubsite && middleware.SubsiteCommerceAvailable(c))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

func ListMySubsiteReferralRecords(c *gin.Context) {
	siteID, err := middleware.SelfAfterSalesSiteID(c)
	if err != nil {
		subsiteError(c, err)
		return
	}
	page := common.GetPageQuery(c)
	if err := model.ListMySubsiteReferralRecords(c.Request.Context(), siteID, c.GetInt("id"), page); err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, page)
}
