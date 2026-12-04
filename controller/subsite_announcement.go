package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func ListOwnedSubsiteAnnouncements(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.Announcement](c, ownedSubsiteQuery(c, siteID))
	}
}

func AdminListSubsiteAnnouncements(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.Announcement](c, model.DB.Where("site_id = ?", siteID))
	}
}

func AdminListSubsiteNotices(c *gin.Context) {
	if siteID := subsiteParam(c, "id"); siteID > 0 {
		listSubsiteRows[model.SubsiteNotice](c, model.DB.Where("site_id = ?", siteID))
	}
}

func SaveOwnedSubsiteAnnouncement(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	id := 0
	if c.Param("announcementId") != "" {
		id = subsiteParam(c, "announcementId")
		if id == 0 {
			return
		}
	}
	var req announcementRequest
	if c.ShouldBindJSON(&req) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	actorID := c.GetInt("id")
	item := model.Announcement{SiteID: siteID}
	err := model.MutateSubsite(c.Request.Context(), siteID, actorID, true, "announcement_save", id, func(tx *gorm.DB, site *model.Subsite) error {
		if id > 0 {
			if err := tx.Where("site_id = ? AND id = ?", site.ID, id).First(&item).Error; err != nil {
				return err
			}
		}
		if err := validateAnnouncement(req, &item); err != nil {
			return model.ErrSubsiteInvalid
		}
		now := common.GetTimestamp()
		item.UpdatedBy = actorID
		item.UpdatedAt = now
		if item.Status == model.AnnouncementStatusPublished && item.PublishedAt == 0 {
			item.PublishedAt = now
		}
		if id == 0 {
			item.CreatedBy = actorID
			item.CreatedAt = now
			return tx.Create(&item).Error
		}
		return tx.Save(&item).Error
	})
	if err != nil {
		subsiteError(c, err)
		return
	}
	model.InvalidateSubsiteAnnouncementCache()
	common.ApiSuccess(c, item)
}

func DeleteOwnedSubsiteAnnouncement(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	if id := subsiteParam(c, "announcementId"); id > 0 {
		err := model.MutateSubsite(c.Request.Context(), siteID, c.GetInt("id"), true, "announcement_delete", id, func(tx *gorm.DB, site *model.Subsite) error {
			return model.DeleteSubsiteAnnouncementTx(tx, site.ID, id)
		})
		if err == nil {
			model.InvalidateSubsiteAnnouncementCache()
		}
		subsiteMutationResult(c, err)
	}
}
