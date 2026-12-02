package model

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SystemTaskTypeSubsiteNoticeMail = "subsite_notice_mail"
	subsiteNoticeMailMaxAttempts    = 3
)

// SubsiteNotice 由产生业务变更的事务写入，站长可以在自己的分站入口查看。
type SubsiteNotice struct {
	ID           int64  `json:"id" gorm:"primaryKey"`
	SiteID       int    `json:"site_id" gorm:"not null;index:idx_subsite_notice_site_action,priority:1"`
	RecipientID  int    `json:"-" gorm:"not null;index:idx_subsite_notice_recipient,priority:1"`
	Action       string `json:"action" gorm:"size:48;not null;index:idx_subsite_notice_site_action,priority:2"`
	SubjectID    int    `json:"subject_id" gorm:"not null"`
	EventKey     string `json:"-" gorm:"size:96;not null;uniqueIndex"`
	CreatedAt    int64  `json:"created_at" gorm:"index:idx_subsite_notice_recipient,priority:2"`
	MailNextAt   int64  `json:"-" gorm:"not null;default:0;index"`
	MailAttempts int    `json:"-" gorm:"not null;default:0"`
	MailSentAt   int64  `json:"-" gorm:"not null;default:0"`
}

func RecordSubsiteNoticeTx(tx *gorm.DB, siteID, recipientID, subjectID int, action string, revision int64) error {
	notice := SubsiteNotice{SiteID: siteID, RecipientID: recipientID, SubjectID: subjectID, Action: action,
		EventKey: fmt.Sprintf("%s:%d:%d", action, subjectID, revision)}
	switch action {
	case "application_approved", "domain_recheck_failed", "domain_recheck_disabled", "quote_disabled", "site_closed":
		notice.MailNextAt = time.Now().Unix()
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_key"}}, DoNothing: true}).Create(&notice).Error
}

func ListDueSubsiteNoticeMail(ctx context.Context, now int64) ([]SubsiteNotice, error) {
	var notices []SubsiteNotice
	err := DB.WithContext(ctx).Where("mail_next_at > 0 AND mail_next_at <= ? AND mail_sent_at = 0 AND mail_attempts < ?", now, subsiteNoticeMailMaxAttempts).
		Order("mail_next_at, id").Limit(8).Find(&notices).Error
	return notices, err
}

func ClaimSubsiteNoticeMail(ctx context.Context, notice SubsiteNotice, now int64) (bool, error) {
	if notice.MailNextAt <= 0 || now < notice.MailNextAt || notice.MailSentAt != 0 || notice.MailAttempts >= subsiteNoticeMailMaxAttempts {
		return false, nil
	}
	next := now + int64((10*time.Minute).Seconds())*int64(notice.MailAttempts+1)
	result := DB.WithContext(ctx).Model(&SubsiteNotice{}).
		Where("id = ? AND mail_next_at = ? AND mail_attempts = ? AND mail_sent_at = 0", notice.ID, notice.MailNextAt, notice.MailAttempts).
		Updates(map[string]any{"mail_next_at": next, "mail_attempts": notice.MailAttempts + 1})
	return result.RowsAffected == 1, result.Error
}

func FinishSubsiteNoticeMail(ctx context.Context, notice SubsiteNotice, sentAt int64) error {
	return DB.WithContext(ctx).Model(&SubsiteNotice{}).
		Where("id = ? AND mail_attempts = ? AND mail_sent_at = 0", notice.ID, notice.MailAttempts+1).
		Updates(map[string]any{"mail_next_at": 0, "mail_sent_at": sentAt}).Error
}
