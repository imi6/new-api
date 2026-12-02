package controller

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"gorm.io/gorm"
)

type subsiteNoticeMailHandler struct{}

func (subsiteNoticeMailHandler) Type() string { return model.SystemTaskTypeSubsiteNoticeMail }

func (subsiteNoticeMailHandler) Enabled() bool {
	return common.GetEnvOrDefaultString("SUBSITE_MAIN_HOSTS", "") != ""
}

func (subsiteNoticeMailHandler) Interval() time.Duration { return time.Minute }

func (subsiteNoticeMailHandler) NewPayload() any { return nil }

func (handler subsiteNoticeMailHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	if !handler.Enabled() {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, nil, nil)
		return
	}
	result, err := deliverPendingSubsiteNotices(ctx, service.SendSubsiteEmail)
	status := model.SystemTaskStatusSucceeded
	if err != nil {
		status = model.SystemTaskStatusFailed
	}
	finishSystemTaskHandler(task, runnerID, status, result, err)
}

func deliverPendingSubsiteNotices(ctx context.Context, send func(context.Context, *model.Subsite, string, string, string) error) (map[string]int, error) {
	result := map[string]int{"sent": 0, "failed": 0, "skipped": 0}
	notices, err := model.ListDueSubsiteNoticeMail(ctx, common.GetTimestamp())
	if err != nil {
		return result, err
	}
	for _, notice := range notices {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		claimed, err := model.ClaimSubsiteNoticeMail(ctx, notice, common.GetTimestamp())
		if err != nil {
			return result, err
		}
		if !claimed {
			continue
		}
		kind, err := sendSubsiteOperatorNotice(ctx, notice, send)
		if err != nil {
			result["failed"]++
			continue
		}
		result[kind]++
		var sentAt int64
		if kind == "sent" {
			sentAt = common.GetTimestamp()
		}
		// SMTP 已完成时，即使任务租约刚失效，也记录已发送，避免重复领取邮件。
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = model.FinishSubsiteNoticeMail(finishCtx, notice, sentAt)
		cancel()
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func sendSubsiteOperatorNotice(ctx context.Context, notice model.SubsiteNotice, send func(context.Context, *model.Subsite, string, string, string) error) (string, error) {
	var site model.Subsite
	err := model.DB.WithContext(ctx).Where("id = ? AND owner_id = ?", notice.SiteID, notice.RecipientID).Take(&site).Error
	approval := notice.Action == "application_approved"
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && !approval && site.MailMode == service.SubsiteSecurityOff {
		return "skipped", nil
	}
	if err != nil {
		return "", err
	}
	var owner model.User
	err = model.DB.WithContext(ctx).Select("email", "setting").Where("id = ? AND home_site_id = 0 AND status = ?", site.OwnerID, common.UserStatusEnabled).Take(&owner).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "skipped", nil
	}
	if err != nil {
		return "", err
	}
	address, err := mail.ParseAddress(owner.Email)
	if err != nil || address.Address != owner.Email {
		return "skipped", nil
	}
	if approval {
		lang := owner.GetSetting().Language
		subject := i18n.Translate(lang, "subsite.mail.approved_subject")
		message := i18n.Translate(lang, "subsite.mail.approved_body", map[string]any{"Application": notice.SubjectID, "Site": site.Name})
		// 申请人在主站提交开站申请，审核结果通过主站的邮件服务送达。
		if err := send(ctx, nil, subject, address.Address, "<p>"+html.EscapeString(message)+"</p>"); err != nil {
			return "", err
		}
		return "sent", nil
	}
	var message string
	switch notice.Action {
	case "domain_recheck_failed":
		message = "自定义域名复核失败，请在分站后台查看并检查 DNS、HTTPS 证书和入口配置。"
	case "domain_recheck_disabled":
		message = "自定义域名因复核持续失败已停用，请在分站后台查看。"
	case "quote_disabled":
		message = "分组报价已停用，请在分站后台查看。"
	case "site_closed":
		message = "分站已关闭，请在分站后台查看。"
	default:
		return "skipped", nil
	}
	content := fmt.Sprintf("<p>%s</p><p>分站编号 %d · 记录编号 %d</p>", html.EscapeString(message), notice.SiteID, notice.SubjectID)
	if err := send(ctx, &site, "分站运营通知", address.Address, content); err != nil {
		return "", err
	}
	return "sent", nil
}
