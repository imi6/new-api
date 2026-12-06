package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type supportTicketReminderFixture struct {
	db          *gorm.DB
	user        User
	firstAdmin  User
	secondAdmin User
}

func setupSupportTicketReminderTest(t *testing.T, dialect string) supportTicketReminderFixture {
	t.Helper()
	var driver gorm.Dialector
	switch dialect {
	case "sqlite":
		driver = sqlite.Open(filepath.Join(t.TempDir(), "support-reminders.db"))
	case "mysql":
		if os.Getenv("TEST_MYSQL_DSN") == "" {
			t.Skip("TEST_MYSQL_DSN is not configured")
		}
		driver = mysql.Open(os.Getenv("TEST_MYSQL_DSN"))
	case "postgres":
		if os.Getenv("TEST_POSTGRES_DSN") == "" {
			t.Skip("TEST_POSTGRES_DSN is not configured")
		}
		driver = postgres.Open(os.Getenv("TEST_POSTGRES_DSN"))
	}
	prefix := "sr_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8] + "_"
	db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	previousDB, previousType := DB, common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(common.DatabaseType(dialect))
	initCol()
	t.Cleanup(func() {
		assert.NoError(t, db.Migrator().DropTable(&SupportTicketUserRead{}, &SupportTicketRead{}, &SupportTicketReminderBaseline{}, &SupportTicketAttachment{}, &SupportTicketMessage{}, &SupportTicket{}, &SupportTicketStorageLock{}, &SubsiteAudit{}, &Subsite{}, &User{}))
		DB = previousDB
		common.SetMainDatabaseType(previousType)
		initCol()
		assert.NoError(t, sqlDB.Close())
	})
	// 先创建既有版本工单表，历史场景再从这份数据升级提醒表。
	require.NoError(t, db.AutoMigrate(&User{}, &Subsite{}, &SubsiteAudit{}, &SupportTicket{}, &SupportTicketMessage{}, &SupportTicketAttachment{}, &SupportTicketStorageLock{}))
	var version string
	versionQuery := "SELECT version()"
	if dialect == "sqlite" {
		versionQuery = "SELECT sqlite_version()"
	}
	require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
	t.Logf("database version: %s", version)
	users := []User{
		{Username: "reminder-user", Password: "unused-password", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "reminder-user"},
		{Username: "reminder-admin-a", Password: "unused-password", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AffCode: "reminder-admin-a"},
		{Username: "reminder-admin-b", Password: "unused-password", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AffCode: "reminder-admin-b"},
	}
	require.NoError(t, db.Create(&users).Error)
	return supportTicketReminderFixture{db: db, user: users[0], firstAdmin: users[1], secondAdmin: users[2]}
}

func createSupportTicketReminderTestTicket(t *testing.T, userID int) (*SupportTicket, *SupportTicketMessage) {
	t.Helper()
	ticket, _, err := CreateSupportTicket(userID, "api_error", "调用报错，请帮助处理", nil, uuid.NewString(), strings.Repeat("a", 64))
	require.NoError(t, err)
	var message SupportTicketMessage
	require.NoError(t, DB.Where("ticket_id = ? AND request_kind = ?", ticket.ID, "create").First(&message).Error)
	return ticket, &message
}

func replySupportTicketReminderTestTicket(t *testing.T, ticketID, userID int, admin bool) *SupportTicketMessage {
	t.Helper()
	message, _, err := ReplySupportTicket(ticketID, userID, admin, "补充工单消息", nil, uuid.NewString(), strings.Repeat("b", 64))
	require.NoError(t, err)
	return message
}

func TestBatchSetSupportTicketStatus(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			fixture := setupSupportTicketReminderTest(t, dialect)
			open, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
			waiting, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
			replySupportTicketReminderTestTicket(t, waiting.ID, fixture.firstAdmin.Id, true)
			closed, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
			_, err := SetSupportTicketStatus(closed.ID, fixture.user.Id, false, SupportTicketClosed)
			require.NoError(t, err)

			_, _, err = BatchSetSupportTicketStatus(t.Context(), []int{closed.ID}, fixture.user.Id, SupportTicketOpen)
			require.Error(t, err)
			_, _, err = BatchSetSupportTicketStatus(t.Context(), []int{open.ID, 0}, fixture.firstAdmin.Id, SupportTicketClosed)
			require.ErrorIs(t, err, ErrSupportSubmission)
			_, _, err = BatchSetSupportTicketStatus(t.Context(), []int{open.ID}, fixture.firstAdmin.Id, SupportTicketWaitingUser)
			require.ErrorIs(t, err, ErrSupportStatus)

			ids := []int{open.ID, waiting.ID, closed.ID, closed.ID}
			requested, updated, err := BatchSetSupportTicketStatus(t.Context(), ids, fixture.firstAdmin.Id, SupportTicketOpen)
			require.NoError(t, err)
			assert.Equal(t, 3, requested)
			assert.EqualValues(t, 1, updated)
			waitingAfterReopen, err := GetSupportTicket(waiting.ID, fixture.user.Id, false)
			require.NoError(t, err)
			assert.Equal(t, SupportTicketWaitingUser, waitingAfterReopen.Status)
			assert.Equal(t, 2, waitingAfterReopen.MessageCount)

			requested, updated, err = BatchSetSupportTicketStatus(t.Context(), ids, fixture.firstAdmin.Id, SupportTicketClosed)
			require.NoError(t, err)
			assert.Equal(t, 3, requested)
			assert.EqualValues(t, 3, updated)
			_, updated, err = BatchSetSupportTicketStatus(t.Context(), ids, fixture.firstAdmin.Id, SupportTicketClosed)
			require.NoError(t, err)
			assert.Zero(t, updated)
			for _, id := range []int{open.ID, waiting.ID, closed.ID} {
				ticket, err := GetSupportTicket(id, fixture.user.Id, false)
				require.NoError(t, err)
				assert.Equal(t, SupportTicketClosed, ticket.Status)
			}
		})
	}
}

func TestSupportTicketRemindersDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			t.Run("分站关闭开票后保留原工单并拒绝新申请", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
				settings := operation_setting.GetInvoiceSetting()
				oldEnabled := settings.Enabled
				t.Cleanup(func() { settings.Enabled = oldEnabled })
				settings.Enabled = true
				site := Subsite{OwnerID: fixture.firstAdmin.Id, Name: "Invoice site", Slug: "invoice-site", Status: SubsiteActive, InvoiceEnabled: true}
				require.NoError(t, fixture.db.Create(&site).Error)
				require.NoError(t, fixture.db.Model(&fixture.user).Update("home_site_id", site.ID).Error)
				id, hash := uuid.NewString(), strings.Repeat("d", 64)
				ticket, _, err := CreateSupportTicket(fixture.user.Id, "invoice", "申请发票", nil, id, hash)
				require.NoError(t, err)
				require.NoError(t, fixture.db.Model(&site).Update("invoice_enabled", false).Error)
				_, _, err = CreateSupportTicket(fixture.user.Id, "invoice", "新发票申请", nil, uuid.NewString(), hash)
				require.ErrorIs(t, err, ErrInvoiceDisabled)
				existing, replay, err := CreateSupportTicket(fixture.user.Id, "invoice", "申请发票", nil, id, hash)
				require.NoError(t, err)
				assert.True(t, replay)
				assert.Equal(t, ticket.ID, existing.ID)
			})
			t.Run("站长报障与用户工单独立送达", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				owner := User{Username: "site-owner", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "owner-001"}
				require.NoError(t, fixture.db.Create(&owner).Error)
				site := Subsite{OwnerID: owner.Id, Name: "Ticket test site", Slug: "ticket-site", Status: SubsiteActive}
				require.NoError(t, fixture.db.Create(&site).Error)
				require.NoError(t, fixture.db.Model(&fixture.user).Update("home_site_id", site.ID).Error)
				customerTicket, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				requestID, hash := uuid.NewString(), strings.Repeat("c", 64)
				_, _, err := CreateSupportTicket(fixture.user.Id, "api_error", "非站长不能提交分站报障", nil, requestID, hash, site.ID)
				require.ErrorIs(t, err, ErrSupportTicketNotFound)
				_, _, err = CreateSupportTicket(owner.Id, "api_error", " ", nil, requestID, hash, site.ID)
				require.ErrorIs(t, err, ErrSupportContent)
				screenshot := SupportTicketAttachment{FileKey: uuid.NewString(), Mime: "image/png", Size: 128, Width: 12, Height: 12}
				ownerTicket, replayed, err := CreateSupportTicket(owner.Id, "api_error", " ", []SupportTicketAttachment{screenshot}, requestID, hash, site.ID)
				require.NoError(t, err)
				assert.False(t, replayed)
				retryTicket, replayed, err := CreateSupportTicket(owner.Id, "api_error", "", []SupportTicketAttachment{screenshot}, requestID, hash, site.ID)
				require.NoError(t, err)
				assert.True(t, replayed)
				assert.Equal(t, ownerTicket.ID, retryTicket.ID)
				assert.Equal(t, site.ID, ownerTicket.SiteID)
				assert.True(t, ownerTicket.PlatformOnly)
				_, err = GetSupportTicket(ownerTicket.ID, fixture.user.Id, false)
				require.ErrorIs(t, err, ErrSupportTicketNotFound)
				_, err = GetSupportTicket(ownerTicket.ID, owner.Id, true, site.ID)
				require.ErrorIs(t, err, ErrSupportTicketNotFound)
				ownerDetail, err := GetSupportTicketDetail(ownerTicket.ID, owner.Id, false)
				require.NoError(t, err)
				require.Len(t, ownerDetail.Messages, 1)
				assert.Empty(t, ownerDetail.Messages[0].Content)
				require.Len(t, ownerDetail.Messages[0].Attachments, 1)
				ownerAttachment := ownerDetail.Messages[0].Attachments[0]
				_, err = GetSupportTicketAttachment(ownerTicket.ID, ownerAttachment.ID, owner.Id, true, site.ID)
				require.ErrorIs(t, err, ErrSupportTicketNotFound)
				attachment, err := GetSupportTicketAttachment(ownerTicket.ID, ownerAttachment.ID, owner.Id, false)
				require.NoError(t, err)
				assert.Equal(t, screenshot.FileKey, attachment.FileKey)
				ownerInbox, err := GetSupportTicketReminders(owner.Id, site.ID)
				require.NoError(t, err)
				require.Len(t, ownerInbox.Items, 1)
				assert.Equal(t, customerTicket.ID, ownerInbox.Items[0].TicketID)
				platformInbox, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, platformInbox.Items, 1)
				assert.Equal(t, ownerTicket.ID, platformInbox.Items[0].TicketID)
				platformReply := replySupportTicketReminderTestTicket(t, ownerTicket.ID, fixture.firstAdmin.Id, true)
				ownerReplies, err := GetUserSupportTicketReminders(owner.Id)
				require.NoError(t, err)
				require.Len(t, ownerReplies.Items, 1)
				assert.Equal(t, platformReply.ID, ownerReplies.Items[0].MessageID)
				require.NoError(t, fixture.db.Model(&owner).Update("status", common.UserStatusDisabled).Error)
				fallbackInbox, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, fallbackInbox.Items, 2)
				assert.Equal(t, customerTicket.ID, fallbackInbox.Items[1].TicketID)
			})

			t.Run("分站站长可以仅发截图回复本站用户", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				owner := User{Username: "site-owner", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "owner-001"}
				require.NoError(t, fixture.db.Create(&owner).Error)
				site := Subsite{OwnerID: owner.Id, Name: "Ticket test site", Slug: "ticket-site", Status: SubsiteActive}
				require.NoError(t, fixture.db.Create(&site).Error)
				homeTicket, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				require.NoError(t, fixture.db.Model(&fixture.user).Update("home_site_id", site.ID).Error)
				ticket, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				requestID, hash := uuid.NewString(), strings.Repeat("d", 64)
				screenshot := []SupportTicketAttachment{{FileKey: uuid.NewString(), Mime: "image/png", Size: 128, Width: 12, Height: 12}}
				_, _, err := ReplySupportTicket(ticket.ID, owner.Id, true, "", nil, requestID, hash, site.ID)
				require.ErrorIs(t, err, ErrSupportContent)
				_, _, err = ReplySupportTicket(homeTicket.ID, owner.Id, true, "", screenshot, requestID, hash, site.ID)
				require.ErrorIs(t, err, ErrSupportTicketNotFound)
				message, replayed, err := ReplySupportTicket(ticket.ID, owner.Id, true, " ", screenshot, requestID, hash, site.ID)
				require.NoError(t, err)
				assert.False(t, replayed)
				assert.Empty(t, message.Content)
				require.Len(t, message.Attachments, 1)
				_, err = GetSupportTicketAttachment(ticket.ID, message.Attachments[0].ID, owner.Id, true, site.ID)
				require.NoError(t, err)
				_, err = GetSupportTicketAttachment(homeTicket.ID, message.Attachments[0].ID, fixture.user.Id, false)
				require.ErrorIs(t, err, ErrSupportTicketNotFound)
			})

			t.Run("已读工单转交后平台收到新提醒", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				site := Subsite{OwnerID: fixture.secondAdmin.Id, Name: "Escalation site", Slug: "ticket-escalation", Status: SubsiteActive}
				require.NoError(t, fixture.db.Create(&site).Error)
				require.NoError(t, fixture.db.Model(&fixture.user).Update("home_site_id", site.ID).Error)
				ticket, message := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, message.ID))
				require.NoError(t, EscalateSubsiteSupportTicket(site.ID, ticket.ID, fixture.secondAdmin.Id))
				require.ErrorIs(t, EscalateSubsiteSupportTicket(site.ID, ticket.ID, fixture.secondAdmin.Id), ErrSupportTicketNotFound)
				platformInbox, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, platformInbox.Items, 1)
				assert.Greater(t, platformInbox.Items[0].MessageID, message.ID)
				assert.Equal(t, ticket.ID, platformInbox.Items[0].TicketID)
				detail, err := GetSupportTicketDetail(ticket.ID, fixture.firstAdmin.Id, true)
				require.NoError(t, err)
				require.Len(t, detail.Messages, 2)
				assert.True(t, detail.Messages[1].Transferred)
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, detail.Messages[1].ID))
				platformInbox, err = GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				assert.Empty(t, platformInbox.Items)
			})

			t.Run("历史升级和重启保留离线新消息", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				legacyTicket, legacyMessage := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				tombstone := SupportTicketMessage{RequestKind: "deleted"}
				require.NoError(t, fixture.db.Create(&tombstone).Error)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				initial, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				assert.Zero(t, initial.UnreadCount)
				assert.Empty(t, initial.Items)

				offlineReply := replySupportTicketReminderTestTicket(t, legacyTicket.ID, fixture.user.Id, false)
				newTicket, newMessage := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				// 另一管理员首次查询也应看到离线来信，不另设个人起算点。
				otherAdmin, err := GetSupportTicketReminders(fixture.secondAdmin.Id)
				require.NoError(t, err)
				assert.EqualValues(t, 2, otherAdmin.UnreadCount)
				require.NoError(t, MarkSupportTicketRead(newTicket.ID, fixture.firstAdmin.Id, newMessage.ID))
				for range 2 {
					require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
					require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				}
				afterRestart, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, afterRestart.Items, 1)
				assert.Equal(t, offlineReply.ID, afterRestart.Items[0].MessageID)
				assert.EqualValues(t, 1, afterRestart.UnreadCount)
				var baseline SupportTicketReminderBaseline
				require.NoError(t, fixture.db.First(&baseline, 1).Error)
				assert.Equal(t, tombstone.ID, baseline.BoundaryMessageID)
				var preserved SupportTicketMessage
				require.NoError(t, fixture.db.First(&preserved, legacyMessage.ID).Error)
				assert.Equal(t, legacyMessage.Content, preserved.Content)
			})

			t.Run("已读独立且旧确认不会清除后到回复", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				ticket, initialMessage := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				shownReply := replySupportTicketReminderTestTicket(t, ticket.ID, fixture.user.Id, false)
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, shownReply.ID))
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, initialMessage.ID))
				first, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				assert.Zero(t, first.UnreadCount)
				assert.Equal(t, shownReply.ID, first.LatestMessageID)
				second, err := GetSupportTicketReminders(fixture.secondAdmin.Id)
				require.NoError(t, err)
				require.Len(t, second.Items, 1)
				assert.EqualValues(t, 2, second.Items[0].UnreadCount)

				laterReply := replySupportTicketReminderTestTicket(t, ticket.ID, fixture.user.Id, false)
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, shownReply.ID))
				remaining, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, remaining.Items, 1)
				assert.EqualValues(t, 1, remaining.Items[0].UnreadCount)
				assert.Equal(t, laterReply.ID, remaining.Items[0].MessageID)
				otherTicket, foreignMessage := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				assert.Error(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, foreignMessage.ID))
				assert.Error(t, MarkSupportTicketRead(otherTicket.ID, fixture.user.Id, foreignMessage.ID))
				_, err = GetSupportTicketReminders(fixture.user.Id)
				assert.Error(t, err)
			})

			t.Run("回复身份关闭和删除遵循各自语义", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				ticket, userMessage := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				ownTicket, _ := createSupportTicketReminderTestTicket(t, fixture.firstAdmin.Id)
				lastReply := replySupportTicketReminderTestTicket(t, ticket.ID, fixture.secondAdmin.Id, true)
				_, err := SetSupportTicketStatus(ticket.ID, fixture.secondAdmin.Id, true, SupportTicketClosed)
				require.NoError(t, err)
				summary, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, summary.Items, 1)
				assert.Equal(t, ticket.ID, summary.Items[0].TicketID)
				assert.EqualValues(t, 1, summary.Items[0].UnreadCount)
				assert.Equal(t, SupportTicketClosed, summary.Items[0].Status)
				assert.Equal(t, "new_ticket", summary.Items[0].Kind)
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, userMessage.ID))
				read, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				assert.Zero(t, read.UnreadCount)
				_, _, err = DeleteSupportTickets([]int{ticket.ID, ownTicket.ID}, fixture.firstAdmin.Id)
				require.NoError(t, err)
				var reads int64
				require.NoError(t, fixture.db.Model(&SupportTicketRead{}).Where("ticket_id = ?", ticket.ID).Count(&reads).Error)
				assert.Zero(t, reads)
				afterDelete, err := GetSupportTicketReminders(fixture.secondAdmin.Id)
				require.NoError(t, err)
				assert.Zero(t, afterDelete.UnreadCount)
				assert.Empty(t, afterDelete.Items)
				assert.ErrorIs(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, userMessage.ID), ErrSupportTicketNotFound)
				var reservedMessage SupportTicketMessage
				require.NoError(t, fixture.db.First(&reservedMessage, lastReply.ID).Error)
				assert.Zero(t, reservedMessage.TicketID)
				assert.Empty(t, reservedMessage.Content)
				assert.Zero(t, reservedMessage.CreatedAt)
				assert.Empty(t, reservedMessage.RequestHash)
				assert.Equal(t, "deleted", reservedMessage.RequestKind)
				_, nextMessage := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				assert.Greater(t, nextMessage.ID, lastReply.ID)
			})

			t.Run("最近五项不截断未读总数且同工单合并", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				var tickets []*SupportTicket
				for range 7 {
					ticket, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
					tickets = append(tickets, ticket)
				}
				latest := replySupportTicketReminderTestTicket(t, tickets[6].ID, fixture.user.Id, false)
				summary, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				assert.EqualValues(t, 7, summary.UnreadCount)
				require.Len(t, summary.Items, 5)
				assert.Equal(t, latest.ID, summary.LatestMessageID)
				assert.Equal(t, "reply", summary.Items[0].Kind)
				assert.EqualValues(t, 2, summary.Items[0].UnreadCount)
				for i, item := range summary.Items {
					assert.Equal(t, tickets[6-i].ID, item.TicketID, fmt.Sprintf("item %d", i))
				}
			})

			t.Run("本人只接收客服回复且已读与管理员身份独立", func(t *testing.T) {
				fixture := setupSupportTicketReminderTest(t, dialect)
				require.NoError(t, fixture.db.AutoMigrate(&SupportTicketReminderBaseline{}, &SupportTicketRead{}, &SupportTicketUserRead{}))
				require.NoError(t, InitializeSupportTicketReminders(fixture.db))
				ticket, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
				ownTicket, _ := createSupportTicketReminderTestTicket(t, fixture.firstAdmin.Id)
				userReply := replySupportTicketReminderTestTicket(t, ticket.ID, fixture.user.Id, false)
				initial, err := GetUserSupportTicketReminders(fixture.user.Id)
				require.NoError(t, err)
				assert.Empty(t, initial.Items)
				shownReply := replySupportTicketReminderTestTicket(t, ticket.ID, fixture.secondAdmin.Id, true)
				adminOwnReply := replySupportTicketReminderTestTicket(t, ownTicket.ID, fixture.secondAdmin.Id, true)
				ownSummary, err := GetUserSupportTicketReminders(fixture.user.Id)
				require.NoError(t, err)
				require.Len(t, ownSummary.Items, 1)
				assert.Equal(t, ticket.ID, ownSummary.Items[0].TicketID)
				assert.Equal(t, shownReply.ID, ownSummary.LatestMessageID)
				assert.Equal(t, "support_reply", ownSummary.Items[0].Kind)
				assert.EqualValues(t, 1, ownSummary.Items[0].UnreadCount)
				assert.ErrorIs(t, MarkUserSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, shownReply.ID), ErrSupportTicketNotFound)
				assert.Error(t, MarkUserSupportTicketRead(ticket.ID, fixture.user.Id, adminOwnReply.ID))
				require.NoError(t, MarkUserSupportTicketRead(ticket.ID, fixture.user.Id, shownReply.ID))
				laterReply := replySupportTicketReminderTestTicket(t, ticket.ID, fixture.secondAdmin.Id, true)
				require.NoError(t, MarkUserSupportTicketRead(ticket.ID, fixture.user.Id, userReply.ID))
				_, err = SetSupportTicketStatus(ticket.ID, fixture.secondAdmin.Id, true, SupportTicketClosed)
				require.NoError(t, err)
				remaining, err := GetUserSupportTicketReminders(fixture.user.Id)
				require.NoError(t, err)
				require.Len(t, remaining.Items, 1)
				assert.Equal(t, laterReply.ID, remaining.Items[0].MessageID)
				assert.EqualValues(t, 1, remaining.Items[0].UnreadCount)
				assert.Equal(t, SupportTicketClosed, remaining.Items[0].Status)

				// 管理员作为本人阅读客服回复，不得清除其管理其他用户工单的未读进度。
				require.NoError(t, MarkUserSupportTicketRead(ownTicket.ID, fixture.firstAdmin.Id, adminOwnReply.ID))
				adminInbox, err := GetSupportTicketReminders(fixture.firstAdmin.Id)
				require.NoError(t, err)
				require.Len(t, adminInbox.Items, 1)
				assert.Equal(t, ticket.ID, adminInbox.Items[0].TicketID)
				assert.EqualValues(t, 2, adminInbox.Items[0].UnreadCount)
				require.NoError(t, MarkSupportTicketRead(ticket.ID, fixture.firstAdmin.Id, userReply.ID))
				stillPersonal, err := GetUserSupportTicketReminders(fixture.user.Id)
				require.NoError(t, err)
				assert.EqualValues(t, 1, stillPersonal.UnreadCount)

				_, _, err = DeleteSupportTickets([]int{ticket.ID, ownTicket.ID}, fixture.secondAdmin.Id)
				require.NoError(t, err)
				var readCount int64
				require.NoError(t, fixture.db.Model(&SupportTicketUserRead{}).Count(&readCount).Error)
				assert.Zero(t, readCount)
				deleted, err := GetUserSupportTicketReminders(fixture.user.Id)
				require.NoError(t, err)
				assert.Zero(t, deleted.UnreadCount)
				assert.Empty(t, deleted.Items)
			})
		})
	}
}

func TestAutoCloseSupportTicketsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			fixture := setupSupportTicketReminderTest(t, dialect)
			now := time.Unix(1_800_000_000, 0)
			deadline := now.Add(-48 * time.Hour).Unix()

			expired, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
			replySupportTicketReminderTestTicket(t, expired.ID, fixture.firstAdmin.Id, true)
			require.NoError(t, fixture.db.Model(expired).UpdateColumn("updated_at", deadline).Error)

			recent, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
			replySupportTicketReminderTestTicket(t, recent.ID, fixture.firstAdmin.Id, true)
			require.NoError(t, fixture.db.Model(recent).UpdateColumn("updated_at", deadline+1).Error)

			replied, _ := createSupportTicketReminderTestTicket(t, fixture.user.Id)
			replySupportTicketReminderTestTicket(t, replied.ID, fixture.firstAdmin.Id, true)
			replySupportTicketReminderTestTicket(t, replied.ID, fixture.user.Id, false)
			require.NoError(t, fixture.db.Model(replied).UpdateColumn("updated_at", deadline-1).Error)

			closed, err := AutoCloseSupportTickets(t.Context(), now)
			require.NoError(t, err)
			assert.EqualValues(t, 1, closed)
			for _, check := range []struct {
				id        int
				status    string
				updatedAt int64
			}{
				{expired.ID, SupportTicketClosed, now.Unix()},
				{recent.ID, SupportTicketWaitingUser, deadline + 1},
				{replied.ID, SupportTicketOpen, deadline - 1},
			} {
				ticket, err := GetSupportTicket(check.id, fixture.user.Id, false)
				require.NoError(t, err)
				assert.Equal(t, check.status, ticket.Status)
				assert.Equal(t, check.updatedAt, ticket.UpdatedAt)
			}

			closed, err = AutoCloseSupportTickets(t.Context(), now)
			require.NoError(t, err)
			assert.Zero(t, closed)
		})
	}
}
