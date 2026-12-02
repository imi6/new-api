package controller

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"gorm.io/gorm"
)

type subsiteDomainRecheckHandler struct{}

func (subsiteDomainRecheckHandler) Type() string { return model.SystemTaskTypeSubsiteDomainRecheck }

func (subsiteDomainRecheckHandler) Enabled() bool {
	_, validTarget := model.NormalizeSubsiteHost(common.GetEnvOrDefaultString("SUBSITE_CNAME_TARGET", ""))
	return validTarget && strings.TrimSpace(common.GetEnvOrDefaultString("SUBSITE_MAIN_HOSTS", "")) != ""
}

func (subsiteDomainRecheckHandler) Interval() time.Duration { return time.Minute }

func (subsiteDomainRecheckHandler) NewPayload() any { return nil }

func (handler subsiteDomainRecheckHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	result := map[string]int{"checked": 0, "failed": 0, "disabled": 0}
	if !handler.Enabled() {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, result, nil)
		return
	}
	domains, err := model.ListDueSubsiteDomains(ctx, common.GetTimestamp())
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
		return
	}
	for _, domain := range domains {
		readiness := service.CheckSubsiteDomain(ctx, domain)
		if err := ctx.Err(); err != nil {
			finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
			return
		}
		ready := readiness.FullyVerified()
		disabled, err := model.RecordSubsiteDomainRecheck(ctx, domain, ready, common.GetTimestamp())
		if err != nil {
			finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
			return
		}
		result["checked"]++
		if !ready {
			result["failed"]++
		}
		if disabled {
			result["disabled"]++
		}
	}
	// 先完成在用域名的常规复查，再使用单独的名额处理首次签发。
	pending, err := model.NextSubsiteDomainActivationRetry(ctx, time.Now())
	if err == nil && pending != nil {
		// 首次握手可能触发 Caddy 签发证书，使用与站长主动验证相同的等待时间。
		readiness := service.CheckSubsiteDomainForActivation(ctx, *pending)
		if err = ctx.Err(); err == nil {
			err = applySubsiteDomainActivationRetry(ctx, *pending, readiness, time.Now())
		}
	}
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, result, nil)
}

func applySubsiteDomainActivationRetry(ctx context.Context, snapshot model.SubsiteDomain, readiness service.SubsiteDomainReadiness, now time.Time) error {
	return model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先锁站点再更新域名，与人工启停、删除及站点状态变更保持相同的加锁顺序。
		site, err := model.LockSubsite(tx, snapshot.SiteID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if (site.Status != model.SubsitePending && site.Status != model.SubsiteActive) || snapshot.RecheckAt > now.Unix() {
			return nil
		}
		activate := readiness.FullyVerified()
		updates := subsiteDomainCheckFields(readiness, activate, now)
		if !activate {
			// DNS 未就绪或首次快速复查期结束后，继续低频检查，避免证书延迟导致分站永久待确认。
			next := now.Add(model.SubsiteDomainActivationWindow).Unix()
			if readiness.DNSVerified && readiness.CNAMEReady {
				verifiedAt := snapshot.VerifiedAt
				if verifiedAt <= 0 || snapshot.CNAMEReadyAt <= 0 {
					verifiedAt = now.Unix()
				}
				updates["verified_at"] = verifiedAt
				until := verifiedAt + int64(model.SubsiteDomainActivationWindow/time.Second)
				if now.Unix() < until {
					next = min(now.Add(model.SubsiteDomainRecheckInterval).Unix(), until)
				}
			}
			updates["recheck_at"] = next
		}
		result := tx.Model(&model.SubsiteDomain{}).
			Where("id = ? AND site_id = ? AND status = ? AND platform = ? AND auth_revision = ?", snapshot.ID, snapshot.SiteID, model.SubsitePending, false, model.SubsiteDomainInitialAuthRevision).
			Where("host = ? AND txt_name = ? AND txt_value = ? AND recheck_at = ?", snapshot.Host, snapshot.TXTName, snapshot.TXTValue, snapshot.RecheckAt).Updates(updates)
		if result.Error != nil || result.RowsAffected == 0 || !activate {
			return result.Error
		}
		if err := tx.Create(&model.SubsiteAudit{SiteID: site.ID, Action: "domain_active", SubjectID: snapshot.ID}).Error; err != nil {
			return err
		}
		return model.ActivateSubsiteForVerifiedDomainTx(tx, site, snapshot.ID, 0)
	})
}
