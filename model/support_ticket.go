package model

import (
	"context"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SupportTicketOpen        = "open"
	SupportTicketWaitingUser = "waiting_user"
	SupportTicketClosed      = "closed"
	SupportTicketMaxContent  = 5000
	SupportTicketMaxImages   = 3
	SupportTicketMaxMessages = 100
	SupportTicketMaxOpen     = 10
	SupportTicketMaxDaily    = 20
	SupportTicketMaxBatch    = 100
	SupportRefundMinBalance  = 500
)

var (
	ErrSupportTicketNotFound     = common.NewMessage("Support ticket not found")
	ErrSupportTicketClosed       = common.NewMessage("This support ticket is closed")
	ErrSupportTicketLimit        = common.NewMessage("You can have at most 10 active support tickets")
	ErrSupportTicketDailyLimit   = common.NewMessage("You can submit at most 20 support tickets in 24 hours")
	ErrSupportMessageLimit       = common.NewMessage("This support ticket has reached the 100-message limit")
	ErrSupportContent            = common.NewMessage("Enter a description of 1 to 5000 characters")
	ErrSupportCategory           = common.NewMessage("Choose a valid support ticket category")
	ErrSupportImages             = common.NewMessage("Attach at most 3 screenshots per message")
	ErrSupportStatus             = common.NewMessage("Choose a valid support ticket status")
	ErrSupportSubmission         = common.NewMessage("Invalid support ticket submission")
	ErrSupportSubmissionConflict = common.NewMessage("This support ticket request ID has already been used for different content")
	ErrSupportTicketStorageLimit = common.NewMessage("This support ticket has reached its screenshot storage limit")
	ErrSupportUserStorageLimit   = common.NewMessage("Your support ticket screenshots have reached the account storage limit")
	ErrSupportTotalStorageLimit  = common.NewMessage("Support ticket screenshot storage is full")
)

// SupportTicketStorageLock 串行分配所有工单图片配额，避免不同进程同时检查后突破全站上限。
type SupportTicketStorageLock struct {
	ID      int   `gorm:"primaryKey;autoIncrement:false"`
	Version int64 `gorm:"type:bigint;not null"`
}

type SupportTicket struct {
	ID           int    `json:"id"`
	SiteID       int    `json:"site_id" gorm:"not null;default:0;index:idx_support_site_status,priority:1"`
	PlatformOnly bool   `json:"platform_only" gorm:"not null;default:false"`
	UserID       int    `json:"user_id" gorm:"index:idx_support_owner_status,priority:1;index:idx_support_owner_created,priority:1"`
	Category     string `json:"category" gorm:"type:varchar(16);index"`
	Status       string `json:"status" gorm:"type:varchar(16);index:idx_support_owner_status,priority:2;index:idx_support_site_status,priority:2"`
	CreatedAt    int64  `json:"created_at" gorm:"type:bigint;index:idx_support_owner_created,priority:2"`
	UpdatedAt    int64  `json:"updated_at" gorm:"type:bigint;index"`
	LastReplyAt  int64  `json:"last_reply_at" gorm:"type:bigint"`
	MessageCount int    `json:"message_count"`
	Version      int64  `json:"-" gorm:"type:bigint;not null"`
}

type SupportTicketMessage struct {
	ID          int                       `json:"id"`
	TicketID    int                       `json:"ticket_id" gorm:"index"`
	AuthorID    int                       `json:"author_id" gorm:"uniqueIndex:idx_support_author_request,priority:1"`
	IsAdmin     bool                      `json:"is_admin"`
	Content     string                    `json:"content" gorm:"type:text"`
	CreatedAt   int64                     `json:"created_at" gorm:"type:bigint"`
	RequestID   *string                   `json:"-" gorm:"type:varchar(36);uniqueIndex:idx_support_author_request,priority:2"`
	RequestHash string                    `json:"-" gorm:"type:varchar(64)"`
	RequestKind string                    `json:"-" gorm:"type:varchar(8)"`
	Transferred bool                      `json:"transferred,omitempty" gorm:"-"`
	Attachments []SupportTicketAttachment `json:"attachments" gorm:"-"`
}

type SupportTicketAttachment struct {
	ID        int    `json:"id"`
	TicketID  int    `json:"-" gorm:"index"`
	MessageID int    `json:"-" gorm:"index"`
	FileKey   string `json:"-" gorm:"type:varchar(40);uniqueIndex"`
	Mime      string `json:"mime" gorm:"type:varchar(16)"`
	Size      int64  `json:"size" gorm:"type:bigint"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}

type SupportTicketDetail struct {
	Ticket   *SupportTicket         `json:"ticket"`
	Messages []SupportTicketMessage `json:"messages"`
}

type SupportTicketFilter struct {
	Status   string
	Category string
	UserID   int
	SiteID   int
}

var subsiteSupportCategories = []string{"api_error", "other"}

func ValidSupportTicketCategory(category string) bool {
	return slices.Contains([]string{"api_error", "topup", "refund", "account", "invoice", "other"}, category)
}

func ValidSupportTicketStatus(status string) bool {
	return slices.Contains([]string{SupportTicketOpen, SupportTicketWaitingUser, SupportTicketClosed}, status)
}

func ValidateSupportTicketContent(content string, allowEmpty bool) (string, error) {
	content = strings.TrimSpace(content)
	if !utf8.ValidString(content) || (!allowEmpty && content == "") || utf8.RuneCountInString(content) > SupportTicketMaxContent || strings.ContainsRune(content, '\x00') {
		return "", ErrSupportContent
	}
	return content, nil
}

func supportTicketScope(db *gorm.DB, userID int, admin bool, ownerSite ...int) *gorm.DB {
	query := db.Model(&SupportTicket{})
	if len(ownerSite) != 0 && ownerSite[0] > 0 {
		sites := db.Session(&gorm.Session{NewDB: true}).Model(&Subsite{}).Select("id").
			Where("id = ? AND owner_id = ? AND status = ?", ownerSite[0], userID, SubsiteActive)
		return query.Where("site_id IN (?) AND platform_only = ? AND category IN ?", sites, false, subsiteSupportCategories)
	}
	if !admin {
		query = query.Where("user_id = ?", userID)
	}
	return query
}

func GetSupportTicket(ticketID, userID int, admin bool, ownerSite ...int) (*SupportTicket, error) {
	ticket := &SupportTicket{}
	err := supportTicketScope(DB, userID, admin, ownerSite...).Where("id = ?", ticketID).First(ticket).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSupportTicketNotFound
	}
	return ticket, err
}

func ListSupportTickets(userID int, admin bool, filter SupportTicketFilter, page *common.PageInfo, ownerSite ...int) ([]SupportTicket, int64, error) {
	query := supportTicketScope(DB, userID, admin, ownerSite...)
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Category != "" {
		query = query.Where("category = ?", filter.Category)
	}
	if admin && filter.UserID > 0 {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if admin && filter.SiteID > 0 {
		query = query.Where("site_id = ?", filter.SiteID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	tickets := make([]SupportTicket, 0, page.PageSize)
	err := query.Order("updated_at DESC").Order("id DESC").Offset(page.GetStartIdx()).Limit(page.PageSize).Find(&tickets).Error
	return tickets, total, err
}

func GetSupportTicketDetail(ticketID, userID int, admin bool, ownerSite ...int) (*SupportTicketDetail, error) {
	ticket, err := GetSupportTicket(ticketID, userID, admin, ownerSite...)
	if err != nil {
		return nil, err
	}
	messages := make([]SupportTicketMessage, 0, ticket.MessageCount)
	if err := DB.Where("ticket_id = ?", ticketID).Order("id ASC").Limit(SupportTicketMaxMessages + 1).Find(&messages).Error; err != nil {
		return nil, err
	}
	var attachments []SupportTicketAttachment
	if err := DB.Where("ticket_id = ?", ticketID).Order("id ASC").Find(&attachments).Error; err != nil {
		return nil, err
	}
	byMessage := make(map[int][]SupportTicketAttachment)
	for i := range attachments {
		attachment := attachments[i]
		byMessage[attachment.MessageID] = append(byMessage[attachment.MessageID], attachment)
	}
	for i := range messages {
		messages[i].Transferred = messages[i].RequestKind == "escalate"
		messages[i].Attachments = byMessage[messages[i].ID]
		if messages[i].Attachments == nil {
			messages[i].Attachments = []SupportTicketAttachment{}
		}
	}
	return &SupportTicketDetail{Ticket: ticket, Messages: messages}, nil
}

func GetSupportTicketAttachment(ticketID, attachmentID, userID int, admin bool, ownerSite ...int) (*SupportTicketAttachment, error) {
	if _, err := GetSupportTicket(ticketID, userID, admin, ownerSite...); err != nil {
		return nil, err
	}
	attachment := &SupportTicketAttachment{}
	err := DB.Where("id = ? AND ticket_id = ?", attachmentID, ticketID).First(attachment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSupportTicketNotFound
	}
	return attachment, err
}

func validateSupportTicketSubmission(requestID, requestHash string) error {
	id, err := uuid.Parse(requestID)
	if err != nil || id.String() != requestID || len(requestHash) != 64 || strings.ToLower(requestHash) != requestHash {
		return ErrSupportSubmission
	}
	if _, err := hex.DecodeString(requestHash); err != nil {
		return ErrSupportSubmission
	}
	return nil
}

// FindSupportTicketSubmission 只重放同一作者、操作、目标和原始内容的请求，并重新检查当前读取权限。
func FindSupportTicketSubmission(userID int, requestID, requestHash string, ticketID int, creating bool, ownerSite ...int) (*SupportTicketMessage, error) {
	if err := validateSupportTicketSubmission(requestID, requestHash); err != nil {
		return nil, err
	}
	var user User
	if err := DB.Select("id", "role").Where("id = ? AND status = ?", userID, common.UserStatusEnabled).First(&user).Error; err != nil {
		return nil, err
	}
	message, err := findSupportTicketSubmission(DB, userID, requestID, requestHash, ticketID, creating)
	if err != nil || message == nil {
		return message, err
	}
	var ticket SupportTicket
	if err := supportTicketScope(DB, userID, !creating && user.Role >= common.RoleAdminUser, ownerSite...).
		Where("id = ?", message.TicketID).First(&ticket).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupportTicketNotFound
		}
		return nil, err
	}
	return message, nil
}

func findSupportTicketSubmission(tx *gorm.DB, userID int, requestID, requestHash string, ticketID int, creating bool) (*SupportTicketMessage, error) {
	message := &SupportTicketMessage{}
	if err := tx.Where("author_id = ? AND request_id = ?", userID, requestID).First(message).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if message.RequestKind == "deleted" {
		return nil, ErrSupportSubmissionConflict
	}
	kind := "reply"
	if creating {
		kind = "create"
	}
	if message.RequestHash != requestHash || message.RequestKind != kind || (!creating && message.TicketID != ticketID) {
		return nil, ErrSupportSubmissionConflict
	}
	message.Attachments = make([]SupportTicketAttachment, 0)
	if err := tx.Where("message_id = ? AND ticket_id = ?", message.ID, message.TicketID).Order("id ASC").Find(&message.Attachments).Error; err != nil {
		return nil, err
	}
	return message, nil
}

func lockSupportTicketStorage(tx *gorm.DB) error {
	storageLock := SupportTicketStorageLock{ID: 1}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&storageLock).Error; err != nil {
		return err
	}
	return tx.Model(&SupportTicketStorageLock{}).Where("id = ?", 1).UpdateColumn("version", gorm.Expr("version + 1")).Error
}

// UnreferencedSupportScreenshots 等待持有全站锁的原事务结束，避免提交成功但响应丢失时误删附件。
func UnreferencedSupportScreenshots(attachments []SupportTicketAttachment) ([]SupportTicketAttachment, error) {
	if len(attachments) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(attachments))
	for _, attachment := range attachments {
		keys = append(keys, attachment.FileKey)
	}
	var unreferenced []SupportTicketAttachment
	if err := DB.Transaction(func(tx *gorm.DB) error {
		if err := lockSupportTicketStorage(tx); err != nil {
			return err
		}
		var referenced []string
		if err := tx.Model(&SupportTicketAttachment{}).Where("file_key IN ?", keys).Pluck("file_key", &referenced).Error; err != nil {
			return err
		}
		used := make(map[string]struct{}, len(referenced))
		for _, key := range referenced {
			used[key] = struct{}{}
		}
		for _, attachment := range attachments {
			if _, exists := used[attachment.FileKey]; !exists {
				unreferenced = append(unreferenced, attachment)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return unreferenced, nil
}

func supportTicketStorageLimit(envName string, fallback, maximum int64) int64 {
	value, err := strconv.ParseInt(os.Getenv(envName), 10, 64)
	if err != nil || value <= 0 || value > maximum {
		return fallback
	}
	return value
}

// checkSupportTicketAttachmentQuota 在全站写锁内按已入库附件统计配额，客服回复计入工单所属用户。
func checkSupportTicketAttachmentQuota(tx *gorm.DB, ticketID, ownerID int, attachments []SupportTicketAttachment) error {
	if len(attachments) == 0 {
		return nil
	}
	var addedBytes int64
	for _, attachment := range attachments {
		if attachment.Size <= 0 || attachment.Size > 3<<20 {
			return ErrSupportSubmission
		}
		addedBytes += attachment.Size
	}
	type storageUsage struct {
		Bytes int64
		Files int64
	}
	var ticketUsage, userUsage, totalUsage storageUsage
	if ticketID > 0 {
		if err := tx.Model(&SupportTicketAttachment{}).Select("COALESCE(SUM(size), 0) AS bytes, COUNT(*) AS files").
			Where("ticket_id = ?", ticketID).Scan(&ticketUsage).Error; err != nil {
			return err
		}
	}
	if ticketUsage.Bytes > supportTicketStorageLimit("SUPPORT_TICKET_MAX_TICKET_BYTES", 30<<20, 1<<50)-addedBytes {
		return ErrSupportTicketStorageLimit
	}
	ownerTickets := tx.Model(&SupportTicket{}).Select("id").Where("user_id = ?", ownerID)
	allAttachments := tx.Model(&SupportTicketAttachment{}).Select("ticket_id", "size")
	if err := tx.Table("(?) AS storage_files", allAttachments).
		Joins("JOIN (?) AS owner_tickets ON owner_tickets.id = storage_files.ticket_id", ownerTickets).
		Select("COALESCE(SUM(storage_files.size), 0) AS bytes, COUNT(*) AS files").Scan(&userUsage).Error; err != nil {
		return err
	}
	addedFiles := int64(len(attachments))
	if userUsage.Bytes > supportTicketStorageLimit("SUPPORT_TICKET_MAX_USER_BYTES", 200<<20, 1<<50)-addedBytes ||
		userUsage.Files > supportTicketStorageLimit("SUPPORT_TICKET_MAX_USER_FILES", 1000, 1_000_000_000)-addedFiles {
		return ErrSupportUserStorageLimit
	}
	if err := tx.Model(&SupportTicketAttachment{}).Select("COALESCE(SUM(size), 0) AS bytes, COUNT(*) AS files").Scan(&totalUsage).Error; err != nil {
		return err
	}
	if totalUsage.Bytes > supportTicketStorageLimit("SUPPORT_TICKET_MAX_TOTAL_BYTES", 5<<30, 1<<50)-addedBytes ||
		totalUsage.Files > supportTicketStorageLimit("SUPPORT_TICKET_MAX_TOTAL_FILES", 50000, 1_000_000_000)-addedFiles {
		return ErrSupportTotalStorageLimit
	}
	return nil
}

// CreateSupportTicket 先取得全站配额锁和用户锁，再检查幂等、创建次数及图片累计配额。
func CreateSupportTicket(userID int, category, content string, attachments []SupportTicketAttachment, requestID, requestHash string, siteID ...int) (*SupportTicket, bool, error) {
	if err := validateSupportTicketSubmission(requestID, requestHash); err != nil {
		return nil, false, err
	}
	if !ValidSupportTicketCategory(category) {
		return nil, false, ErrSupportCategory
	}
	platformRequest := len(siteID) > 0 && siteID[0] > 0
	content, err := ValidateSupportTicketContent(content, platformRequest && len(attachments) > 0)
	if err != nil {
		return nil, false, err
	}
	if len(attachments) > SupportTicketMaxImages {
		return nil, false, ErrSupportImages
	}
	ticket := &SupportTicket{}
	replayed := false
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := lockSupportTicketStorage(tx); err != nil {
			return err
		}
		var site Subsite
		if platformRequest {
			if !slices.Contains(subsiteSupportCategories, category) {
				return ErrSupportCategory
			}
			if err := lockForUpdate(tx).Select("id").Where("owner_id = ?", userID).First(&site, siteID[0]).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrSupportTicketNotFound
				}
				return err
			}
		} else if category == "invoice" {
			// 先锁归属分站再锁用户，关停授权和创建开票工单按同一站点串行。
			homeSite := tx.Model(&User{}).Select("home_site_id").Where("id = ?", userID)
			if err := lockForUpdate(tx).Select("id", "status", "invoice_enabled").Where("id IN (?)", homeSite).Find(&site).Error; err != nil {
				return err
			}
		}
		var user User
		if err := lockForUpdate(tx).Select("id", "quota", "home_site_id").Where("id = ? AND status = ?", userID, common.UserStatusEnabled).First(&user).Error; err != nil {
			return err
		}
		ticketSiteID := user.HomeSiteID
		if platformRequest {
			ticketSiteID = site.ID
		}
		previous, err := findSupportTicketSubmission(tx, userID, requestID, requestHash, 0, true)
		if err != nil {
			return err
		}
		if previous != nil {
			if err := supportTicketScope(tx, userID, false).Where("id = ?", previous.TicketID).First(ticket).Error; err != nil {
				return err
			}
			if ticket.SiteID != ticketSiteID || platformRequest && !ticket.PlatformOnly {
				return ErrSupportSubmissionConflict
			}
			replayed = true
			return nil
		}
		if category == "invoice" && user.HomeSiteID > 0 && (site.ID != user.HomeSiteID || site.Status != SubsiteActive ||
			!site.InvoiceEnabled || !operation_setting.GetInvoiceSetting().Enabled || !common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false)) {
			return ErrInvoiceDisabled
		}
		if category == "refund" {
			quota := user.Quota
			if user.HomeSiteID != 0 {
				var wallet SubsiteWallet
				err := tx.Where("site_id = ? AND user_id = ?", user.HomeSiteID, user.Id).Take(&wallet).Error
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				quota = wallet.Available
			}
			// 按钱包展示单位比较原始余额，不使用显示舍入值，也不扣款或冻结余额。
			balance := decimal.NewFromInt(int64(quota))
			minimum := decimal.NewFromInt(SupportRefundMinBalance)
			if operation_setting.GetQuotaDisplayType() != operation_setting.QuotaDisplayTypeTokens {
				rate := operation_setting.GetUsdToCurrencyRate(operation_setting.USDExchangeRate)
				if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) || common.QuotaPerUnit <= 0 || math.IsNaN(common.QuotaPerUnit) || math.IsInf(common.QuotaPerUnit, 0) {
					return common.NewMessage("Failed to process support ticket request")
				}
				balance = balance.Mul(decimal.NewFromFloat(rate))
				minimum = minimum.Mul(decimal.NewFromFloat(common.QuotaPerUnit))
			}
			if balance.LessThanOrEqual(minimum) {
				return common.NewMessage("Your wallet balance must be greater than {{amount}} to submit a refund ticket.", map[string]any{"amount": strconv.Itoa(SupportRefundMinBalance)})
			}
		}
		var count int64
		if err := tx.Model(&SupportTicket{}).Where("user_id = ? AND status <> ?", userID, SupportTicketClosed).Count(&count).Error; err != nil {
			return err
		}
		if count >= SupportTicketMaxOpen {
			return ErrSupportTicketLimit
		}
		now := time.Now().Unix()
		if err := tx.Model(&SupportTicket{}).Where("user_id = ? AND created_at >= ?", userID, now-24*60*60).Count(&count).Error; err != nil {
			return err
		}
		if count >= SupportTicketMaxDaily {
			return ErrSupportTicketDailyLimit
		}
		if err := checkSupportTicketAttachmentQuota(tx, 0, userID, attachments); err != nil {
			return err
		}
		*ticket = SupportTicket{UserID: userID, SiteID: ticketSiteID, PlatformOnly: platformRequest, Category: category, Status: SupportTicketOpen, CreatedAt: now, UpdatedAt: now, MessageCount: 1, Version: 1}
		if err := tx.Create(ticket).Error; err != nil {
			return err
		}
		if platformRequest {
			if err := tx.Create(&SubsiteAudit{SiteID: ticketSiteID, ActorID: userID, Action: "ticket_platform_request", SubjectID: ticket.ID}).Error; err != nil {
				return err
			}
		}
		message := &SupportTicketMessage{TicketID: ticket.ID, AuthorID: userID, Content: content, CreatedAt: now,
			RequestID: &requestID, RequestHash: requestHash, RequestKind: "create"}
		return createSupportTicketMessage(tx, message, attachments)
	})
	return ticket, replayed, err
}

func createSupportTicketMessage(tx *gorm.DB, message *SupportTicketMessage, attachments []SupportTicketAttachment) error {
	if err := tx.Create(message).Error; err != nil {
		return err
	}
	message.Attachments = make([]SupportTicketAttachment, 0, len(attachments))
	for i := range attachments {
		attachment := attachments[i]
		attachment.ID = 0
		attachment.TicketID = message.TicketID
		attachment.MessageID = message.ID
		if err := tx.Create(&attachment).Error; err != nil {
			return err
		}
		message.Attachments = append(message.Attachments, attachment)
	}
	return nil
}

// ReplySupportTicket 按全站、作者、工单的顺序取得锁，原样重试可重放已关闭工单中的回复。
func ReplySupportTicket(ticketID, userID int, admin bool, content string, attachments []SupportTicketAttachment, requestID, requestHash string, ownerSite ...int) (*SupportTicketMessage, bool, error) {
	if err := validateSupportTicketSubmission(requestID, requestHash); err != nil {
		return nil, false, err
	}
	ownerReply := admin && len(ownerSite) > 0 && ownerSite[0] > 0
	content, err := ValidateSupportTicketContent(content, ownerReply && len(attachments) > 0)
	if err != nil {
		return nil, false, err
	}
	if len(attachments) > SupportTicketMaxImages {
		return nil, false, ErrSupportImages
	}
	message := &SupportTicketMessage{}
	replayed := false
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := lockSupportTicketStorage(tx); err != nil {
			return err
		}
		var user User
		if err := lockForUpdate(tx).Select("id", "role").Where("id = ? AND status = ?", userID, common.UserStatusEnabled).First(&user).Error; err != nil {
			return err
		}
		if admin && !ownerReply && user.Role < common.RoleAdminUser {
			return common.NewMessage("Unauthorized, insufficient privileges")
		}
		var ticket SupportTicket
		if err := lockForUpdate(supportTicketScope(tx, userID, admin, ownerSite...)).Where("id = ?", ticketID).First(&ticket).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSupportTicketNotFound
			}
			return err
		}
		previous, err := findSupportTicketSubmission(tx, userID, requestID, requestHash, ticketID, false)
		if err != nil {
			return err
		}
		if previous != nil {
			message = previous
			replayed = true
			return nil
		}
		if ticket.Status == SupportTicketClosed {
			return ErrSupportTicketClosed
		}
		if ticket.MessageCount >= SupportTicketMaxMessages {
			return ErrSupportMessageLimit
		}
		if err := checkSupportTicketAttachmentQuota(tx, ticket.ID, ticket.UserID, attachments); err != nil {
			return err
		}
		now := time.Now().Unix()
		*message = SupportTicketMessage{TicketID: ticketID, AuthorID: userID, IsAdmin: admin, Content: content, CreatedAt: now,
			RequestID: &requestID, RequestHash: requestHash, RequestKind: "reply"}
		if err := createSupportTicketMessage(tx, message, attachments); err != nil {
			return err
		}
		status := SupportTicketOpen
		if admin {
			status = SupportTicketWaitingUser
		}
		if len(ownerSite) > 0 && ownerSite[0] > 0 {
			if err := tx.Create(&SubsiteAudit{SiteID: ownerSite[0], ActorID: userID, Action: "ticket_reply", SubjectID: ticketID}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&SupportTicket{}).Where("id = ?", ticketID).Updates(map[string]any{
			"status": status, "updated_at": now, "last_reply_at": now, "message_count": gorm.Expr("message_count + 1"), "version": gorm.Expr("version + 1"),
		}).Error
	})
	return message, replayed, err
}

func SetSupportTicketStatus(ticketID, userID int, admin bool, status string, ownerSite ...int) (*SupportTicket, error) {
	if !ValidSupportTicketStatus(status) || (!admin && status != SupportTicketClosed) {
		return nil, ErrSupportStatus
	}
	ticket := &SupportTicket{}
	err := DB.Transaction(func(tx *gorm.DB) error {
		result := supportTicketScope(tx, userID, admin, ownerSite...).Where("id = ?", ticketID).Updates(map[string]any{
			"status": status, "updated_at": time.Now().Unix(), "version": gorm.Expr("version + 1"),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSupportTicketNotFound
		}
		if len(ownerSite) > 0 && ownerSite[0] > 0 {
			if err := tx.Create(&SubsiteAudit{SiteID: ownerSite[0], ActorID: userID, Action: "ticket_status", SubjectID: ticketID}).Error; err != nil {
				return err
			}
		}
		return tx.First(ticket, ticketID).Error
	})
	return ticket, err
}

// BatchSetSupportTicketStatus 只改变符合目标操作的工单状态，重复提交不会刷新未发生变化的工单。
func BatchSetSupportTicketStatus(ctx context.Context, ticketIDs []int, adminID int, status string) (int, int64, error) {
	var sourceStatuses []string
	switch status {
	case SupportTicketClosed:
		sourceStatuses = []string{SupportTicketOpen, SupportTicketWaitingUser}
	case SupportTicketOpen:
		sourceStatuses = []string{SupportTicketClosed}
	default:
		return 0, 0, ErrSupportStatus
	}
	ids, err := normalizeSupportTicketBatchIDs(ticketIDs)
	if err != nil {
		return 0, 0, err
	}
	var updated int64
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSupportTicketStorage(tx); err != nil {
			return err
		}
		if err := lockSupportTicketAdmin(tx, adminID); err != nil {
			return err
		}
		result := tx.Model(&SupportTicket{}).Where("id IN ? AND status IN ?", ids, sourceStatuses).
			Updates(map[string]any{"status": status, "updated_at": common.GetTimestamp(), "version": gorm.Expr("version + 1")})
		updated = result.RowsAffected
		return result.Error
	})
	if err != nil {
		return 0, 0, err
	}
	return len(ids), updated, nil
}

func EscalateSubsiteSupportTicket(siteID, ticketID, userID int) error {
	if siteID <= 0 || ticketID <= 0 || userID <= 0 {
		return ErrSupportTicketNotFound
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := lockSupportTicketStorage(tx); err != nil {
			return err
		}
		now := common.GetTimestamp()
		result := supportTicketScope(tx, userID, true, siteID).Where("id = ?", ticketID).
			Where("status <> ?", SupportTicketClosed).
			Updates(map[string]any{"platform_only": true, "status": SupportTicketOpen, "updated_at": now, "version": gorm.Expr("version + 1")})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSupportTicketNotFound
		}
		if err := tx.Create(&SupportTicketMessage{TicketID: ticketID, AuthorID: userID, CreatedAt: now, RequestKind: "escalate", IsAdmin: true}).Error; err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: userID, Action: "ticket_escalate", SubjectID: ticketID}).Error
	})
}

func normalizeSupportTicketBatchIDs(ticketIDs []int) ([]int, error) {
	if len(ticketIDs) == 0 || len(ticketIDs) > SupportTicketMaxBatch {
		return nil, ErrSupportSubmission
	}
	ids := slices.Clone(ticketIDs)
	for _, id := range ids {
		if id <= 0 {
			return nil, ErrSupportSubmission
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func lockSupportTicketAdmin(tx *gorm.DB, adminID int) error {
	var admin User
	if err := lockForUpdate(tx).Select("id", "role").Where("id = ? AND status = ?", adminID, common.UserStatusEnabled).First(&admin).Error; err != nil {
		return err
	}
	if admin.Role < common.RoleAdminUser {
		return common.NewMessage("Unauthorized, insufficient privileges")
	}
	return nil
}

// DeleteSupportTickets 与创建、回复共用全站写锁，提交后才能删除截图文件。
func DeleteSupportTickets(ticketIDs []int, adminID int) ([]int, []SupportTicketAttachment, error) {
	ids, err := normalizeSupportTicketBatchIDs(ticketIDs)
	if err != nil {
		return nil, nil, err
	}
	var attachments []SupportTicketAttachment
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := lockSupportTicketStorage(tx); err != nil {
			return err
		}
		if err := lockSupportTicketAdmin(tx, adminID); err != nil {
			return err
		}
		var tickets []SupportTicket
		if err := lockForUpdate(tx).Where("id IN ?", ids).Order("id ASC").Find(&tickets).Error; err != nil {
			return err
		}
		if len(tickets) == 0 {
			return nil
		}
		existingIDs := make([]int, 0, len(tickets))
		for _, ticket := range tickets {
			existingIDs = append(existingIDs, ticket.ID)
		}
		if err := tx.Where("ticket_id IN ?", existingIDs).Find(&attachments).Error; err != nil {
			return err
		}
		if err := tx.Where("ticket_id IN ?", existingIDs).Delete(&SupportTicketAttachment{}).Error; err != nil {
			return err
		}
		if err := tx.Where("ticket_id IN ?", existingIDs).Delete(&SupportTicketRead{}).Error; err != nil {
			return err
		}
		if err := tx.Where("ticket_id IN ?", existingIDs).Delete(&SupportTicketUserRead{}).Error; err != nil {
			return err
		}
		var latestMessageID int
		if err := tx.Model(&SupportTicketMessage{}).Select("COALESCE(MAX(id), 0)").Scan(&latestMessageID).Error; err != nil {
			return err
		}
		// 保留创建请求的幂等标识，以及全表最大消息 ID，防止 MySQL 5.7 重启后复用已读游标使用过的 ID。
		// 这些不可见标识不保留正文、时间或工单关联；即使工单 ID 被复用，也不能连到新工单。
		if err := tx.Model(&SupportTicketMessage{}).
			Where("ticket_id IN ? AND ((request_kind = ? AND request_id IS NOT NULL) OR id = ?)", existingIDs, "create", latestMessageID).
			Updates(map[string]any{"ticket_id": 0, "is_admin": false, "content": "", "created_at": 0, "request_hash": "", "request_kind": "deleted"}).Error; err != nil {
			return err
		}
		if err := tx.Where("ticket_id IN ?", existingIDs).Delete(&SupportTicketMessage{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", existingIDs).Delete(&SupportTicket{}).Error
	})
	if err != nil {
		return nil, nil, err
	}
	// 已删除的 ID 也视为完成，使响应丢失后的同一批重试保持幂等。
	return ids, attachments, nil
}
