package controller

import (
	"context"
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
		disabled, err := model.RecordSubsiteDomainRecheck(ctx, domain, readiness.RoutingReady, common.GetTimestamp())
		if err != nil {
			finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
			return
		}
		result["checked"]++
		if !readiness.RoutingReady {
			result["failed"]++
		}
		if disabled {
			result["disabled"]++
		}
	}
	// 先完成在用域名的常规复查，再使用单独的名额处理首次签发。
	pending, err := model.NextSubsiteDomainActivationRetry(ctx, time.Now())
	if err == nil && pending != nil {
		readiness := service.CheckSubsiteDomain(ctx, *pending)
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
		if err != nil {
			return err
		}
		if site.Status != model.SubsiteActive || snapshot.VerifiedAt <= now.Add(-model.SubsiteDomainActivationWindow).Unix() ||
			snapshot.RecheckAt <= 0 || snapshot.RecheckAt > now.Unix() {
			return nil
		}
		activate := readiness.DNSVerified && readiness.CNAMEReady && readiness.HTTPSReady && readiness.RoutingReady
		updates := subsiteDomainCheckFields(readiness, activate, now)
		if !activate {
			updates["recheck_at"] = int64(0)
			if readiness.DNSVerified && readiness.CNAMEReady {
				// 保留原验证时间，保证重启或多次失败不会延长重试窗口。
				updates["verified_at"] = snapshot.VerifiedAt
				next := now.Add(model.SubsiteDomainRecheckInterval)
				if next.Unix() < snapshot.VerifiedAt+int64(model.SubsiteDomainActivationWindow/time.Second) {
					updates["recheck_at"] = next.Unix()
				}
			}
		}
		result := tx.Model(&model.SubsiteDomain{}).
			Where("id = ? AND site_id = ? AND status = ? AND platform = ? AND auth_revision = ?", snapshot.ID, snapshot.SiteID, model.SubsitePending, false, model.SubsiteDomainInitialAuthRevision).
			Where("host = ? AND txt_value = ? AND verified_at = ? AND cname_ready_at > 0 AND recheck_at = ?", snapshot.Host, snapshot.TXTValue, snapshot.VerifiedAt, snapshot.RecheckAt).Updates(updates)
		if result.Error != nil || result.RowsAffected == 0 || !activate {
			return result.Error
		}
		return tx.Create(&model.SubsiteAudit{SiteID: site.ID, Action: "domain_active", SubjectID: snapshot.ID}).Error
	})
}
