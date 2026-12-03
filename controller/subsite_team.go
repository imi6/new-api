package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func SubsiteTeamSession(c *gin.Context) {
	if _, ok := middleware.GetSessionAuthIdentity(c); !ok || middleware.CurrentSubsiteID(c) == 0 || !middleware.SubsiteCommerceAvailable(c) {
		c.Abort()
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("Access Forbidden"))
		return
	}
	c.Next()
}

func ListMySubsiteTeams(c *gin.Context) {
	page := common.GetPageQuery(c)
	rows, total, err := model.ListSubsiteTeams(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), page)
	if err != nil {
		subsiteError(c, err)
		return
	}
	page.SetItems(rows)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func CreateMySubsiteTeam(c *gin.Context) {
	var input struct {
		Name string `json:"name" binding:"required,max=128"`
	}
	if c.ShouldBindJSON(&input) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	team, err := model.CreateSubsiteTeam(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), input.Name)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, team)
}

func GetMySubsiteTeam(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		detail, err := model.GetSubsiteTeamDetail(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), id)
		if err != nil {
			subsiteError(c, err)
			return
		}
		response := struct {
			*model.SubsiteTeamDetail
			Groups map[string]string `json:"groups,omitempty"`
		}{SubsiteTeamDetail: detail}
		if detail.Membership == model.SubsiteActive && detail.Status == model.SubsiteActive {
			group, err := getTokenRequestUserGroup(c)
			if err != nil {
				subsiteError(c, err)
				return
			}
			var quotes map[string]model.SubsiteQuote
			response.Groups, quotes, err = service.GetRequestUsableGroups(c, group)
			if err != nil {
				subsiteError(c, err)
				return
			}
			for key, quote := range quotes {
				if quote.BonusOnly {
					delete(response.Groups, key)
				} else if quote.SupplyPlatform != "" {
					response.Groups[key] = quote.DisplayName
				}
			}
		}
		common.ApiSuccess(c, response)
	}
}

func ListMySubsiteTeamUsage(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		page := common.GetPageQuery(c)
		rows, total, err := model.ListSubsiteTeamUsage(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), id, page)
		if err != nil {
			subsiteError(c, err)
			return
		}
		page.SetItems(rows)
		page.SetTotal(int(total))
		common.ApiSuccess(c, page)
	}
}

func ChangeSubsiteTeamMember(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := subsiteParam(c, "id")
		if id == 0 {
			return
		}
		var input struct {
			UserID     int    `json:"user_id"`
			Role       string `json:"role"`
			QuotaLimit int    `json:"quota_limit"`
		}
		userID := c.GetInt("id")
		if action == "join" {
			input.UserID = userID
		} else if c.ShouldBindJSON(&input) != nil {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		err := model.MutateSubsiteTeamMembership(c.Request.Context(), middleware.CurrentSubsiteID(c), id, userID, input.UserID, input.QuotaLimit, action, input.Role)
		subsiteMutationResult(c, err)
	}
}

func FundMySubsiteTeam(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var input struct {
		Quota     int    `json:"quota"`
		Reference string `json:"reference"`
	}
	if c.ShouldBindJSON(&input) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.FundSubsiteTeam(c.Request.Context(), middleware.CurrentSubsiteID(c), id, c.GetInt("id"), input.Quota, input.Reference)
	subsiteMutationResult(c, err)
}

func CloseMySubsiteTeam(c *gin.Context) {
	if id := subsiteParam(c, "id"); id > 0 {
		subsiteMutationResult(c, model.CloseSubsiteTeam(c.Request.Context(), middleware.CurrentSubsiteID(c), id, c.GetInt("id"), false))
	}
}
