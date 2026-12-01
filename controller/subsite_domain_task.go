package controller

import (
	"context"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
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
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, result, nil)
}
