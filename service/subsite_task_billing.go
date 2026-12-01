package service

import (
	"context"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// prepareSubsiteTaskSettlement 将最终定价与终态保存在同一条任务记录中。
func prepareSubsiteTaskSettlement(ctx context.Context, adaptor TaskPollingAdaptor, task *model.Task, usage *relaycommon.TaskInfo) {
	if task.SiteID == 0 {
		return
	}
	task.SubsiteSettlementPending = true
	if task.Status == model.TaskStatusFailure {
		task.Quota = 0
		return
	}
	bc := task.PrivateData.BillingContext
	if bc == nil || usage == nil {
		return
	}
	if snap := bc.TieredSnapshot; snap != nil {
		result, facts, err := EvaluateTaskCompletionUsage(snap, usage.UsageFacts)
		if err != nil {
			logger.LogWarn(ctx, common.LogText("task %s expression settlement failed, keeping the pre-consumed quota: %v", task.TaskID, err))
			return
		}
		snap.UsageFacts = facts
		snap.EstimatedTier = result.MatchedTier
		task.Quota = result.ActualQuotaAfterGroup
		bc.SubsiteClamp = result.Clamp
		return
	}
	if bc.PerCallBilling {
		return
	}
	if adaptor != nil {
		if quota := adaptor.AdjustBillingOnComplete(task, usage); quota > 0 {
			task.Quota = quota
			return
		}
	}
	tokens := usage.TotalTokens
	if tokens == 0 {
		tokens = usage.CompletionTokens
	}
	if tokens > 0 && bc.ModelRatio > 0 {
		estimate := float64(tokens) * bc.ModelRatio * bc.GroupRatio
		if price := taskBillingContextPriceData(bc); price != nil {
			estimate = price.ApplyOtherRatiosToFloat(estimate)
		}
		task.Quota, bc.SubsiteClamp = common.QuotaFromFloatChecked(estimate)
	}
}

func FinishSubsiteTaskSettlement(ctx context.Context, task *model.Task) error {
	if !task.SubsiteSettlementPending || task.SiteID <= 0 {
		return nil
	}
	bc := task.PrivateData.BillingContext
	if bc == nil || bc.SubsiteQuote == nil || bc.SubsiteReference == "" {
		return model.ErrSubsiteInvalidFinance
	}
	var tokenDelta int
	var err error
	switch task.PrivateData.BillingSource {
	case BillingSourceSubscription:
		err = model.SettleSubsiteSubscriptionPreConsume(bc.SubsiteReference, task.PrivateData.SubscriptionId, task.SiteID, task.UserId, int64(task.Quota))
		tokenDelta = task.Quota - bc.SubsiteReservedQuota
	case BillingSourceSubsiteWallet:
		if task.Status == model.TaskStatusFailure {
			err = model.ReleaseSubsiteTaskQuota(task.SiteID, task.UserId, bc.SubsiteReference, task.ID)
		} else {
			input, quoteErr := model.SubsiteUsageForQuote(task.SiteID, task.UserId, task.PrivateData.TokenId, bc.SubsiteReference, task.Quota, *bc.SubsiteQuote)
			if quoteErr != nil {
				return quoteErr
			}
			input.TaskID = task.ID
			err = model.SettleSubsiteQuota(input)
			if errors.Is(err, model.ErrSubsiteInsufficientQuota) {
				err = errors.Join(err, model.StageSubsiteSettlement(input))
			}
		}
	default:
		return model.ErrSubsiteInvalidFinance
	}
	if err != nil {
		return err
	}
	completed, err := task.CompleteSubsiteTaskSettlement(ctx, tokenDelta)
	if err != nil || !completed {
		return err
	}
	task.SubsiteSettlementPending = false
	if task.Status == model.TaskStatusSuccess {
		other := taskBillingOther(task)
		other.SetPublic("task_id", task.TaskID)
		attachQuotaSaturationToOther(other, bc.SubsiteClamp)
		model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{
			UserId: task.UserId, SiteID: task.SiteID, LogType: model.LogTypeConsume,
			ChannelId: task.ChannelId, ModelName: taskModelName(task), Quota: task.Quota,
			TokenId: task.PrivateData.TokenId, Group: task.Group, Other: other,
			NodeName: task.PrivateData.NodeName,
		})
		model.RecordUserUsedQuotaAndRequestCount(task.UserId, task.Quota, false, false)
		model.UpdateChannelUsedQuota(task.ChannelId, task.Quota)
	}
	reportFinalTask(task)
	return nil
}

func RetrySubsiteTaskSettlements(ctx context.Context) error {
	var afterID int64
	var failures []error
	for {
		tasks, err := model.ListPendingSubsiteTaskSettlements(ctx, afterID)
		if err != nil || len(tasks) == 0 {
			return errors.Join(append(failures, err)...)
		}
		for _, task := range tasks {
			afterID = task.ID
			if err := FinishSubsiteTaskSettlement(ctx, task); err != nil && !errors.Is(err, model.ErrSubsiteInsufficientQuota) {
				failures = append(failures, err)
			}
		}
	}
}
