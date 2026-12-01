package controller

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GroupWatchBrowserSession(c *gin.Context) {
	if _, ok := middleware.GetSessionAuthIdentity(c); !ok {
		c.Abort()
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("You do not have permission to perform this action."))
		return
	}
	c.Next()
}

func groupWatchError(c *gin.Context, err error) {
	if errors.Is(err, model.ErrGroupWatchUnavailable) || errors.Is(err, gorm.ErrRecordNotFound) {
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("You do not have permission to perform this action."))
		return
	}
	_ = c.Error(err)
	common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Please try again later."))
}

func GetGroupWatches(c *gin.Context) {
	overview, err := model.GetGroupWatches(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"))
	if err != nil {
		groupWatchError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

func SetGroupWatch(c *gin.Context) {
	var request struct {
		GroupName string `json:"group_name" binding:"required"`
		Enabled   *bool  `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid request"))
		return
	}
	if err := model.SetGroupWatch(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), request.GroupName, *request.Enabled); err != nil {
		groupWatchError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func MarkGroupWatchEventsRead(c *gin.Context) {
	var request struct {
		ID int64 `json:"id" binding:"min=0"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid request"))
		return
	}
	if err := model.MarkGroupWatchEventsRead(c.Request.Context(), middleware.CurrentSubsiteID(c), c.GetInt("id"), request.ID); err != nil {
		groupWatchError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
