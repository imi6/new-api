package relay

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

// PrepareRequestBilling estimates and reserves one request's charge. Transports
// provide the current request body through BodyStorage or BillingRequestInput;
// channel retries retain the resulting billing session and pricing snapshot.
func PrepareRequestBilling(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if service.RequestUsesSubsiteSupplyGroup(c, info.UsingGroup) {
		groupRatio := helper.HandleGroupRatio(c, info)
		if err := helper.ApplySubsiteQuote(c, info, &groupRatio); err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
	}
	localSubsiteUsage := info.SubsiteQuote.UsesLocalTextUsage()
	unsupportedLocalRequest := func() *types.NewAPIError {
		return types.NewErrorWithStatusCode(
			errors.New("Self-managed balance groups support self-contained text requests and text embeddings."),
			types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry(),
		)
	}
	if localSubsiteUsage && !subsiteSupplyTextRequest(info.Request) {
		return unsupportedLocalRequest()
	}
	meta := &types.TokenCountMeta{TokenType: types.TokenTypeTokenizer}
	if info.Request != nil && (constant.CountToken || localSubsiteUsage) {
		meta = info.Request.GetTokenCountMeta()
	} else {
		// Avoid building CombineText when only the pricing quantities are needed.
		switch request := info.Request.(type) {
		case *dto.GeneralOpenAIRequest:
			meta.MaxTokens = int(max(lo.FromPtr(request.MaxTokens), lo.FromPtr(request.MaxCompletionTokens)))
		case *dto.OpenAIResponsesRequest:
			meta.MaxTokens = int(lo.FromPtr(request.MaxOutputTokens))
		case *dto.ClaudeRequest:
			meta.MaxTokens = int(lo.FromPtr(request.MaxTokens))
		case *dto.ImageRequest:
			meta = request.GetTokenCountMeta()
		}
	}

	var tokens int
	var err error
	if localSubsiteUsage {
		if len(meta.Files) != 0 {
			return unsupportedLocalRequest()
		}
		tokens, err = service.CountRequestToken(c, meta, info)
	} else {
		tokens, err = service.EstimateRequestToken(c, meta, info)
	}
	if err != nil {
		if service.IsMediaInputError(err) {
			return types.NewError(err, types.ErrorCodeCountTokenFailed, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
		}
		return types.NewError(err, types.ErrorCodeCountTokenFailed)
	}
	info.SetEstimatePromptTokens(tokens)

	priceData, err := helper.ModelPriceHelper(c, info, tokens, meta)
	if err != nil {
		return types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest))
	}
	if priceData.FreeModel && info.SubsiteID == 0 {
		logger.LogInfo(c, common.LogText("model %s is free, skipping pre-consume", info.OriginModelName))
		return nil
	}
	return service.PreConsumeBilling(c, priceData.QuotaToPreConsume, info)
}

// RefreshRequestGroupBilling 对实际选中的分组更新报价和预扣额度。
func RefreshRequestGroupBilling(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	previousQuote := info.SubsiteQuote
	groupRatio := helper.HandleGroupRatio(c, info)
	if err := helper.ApplySubsiteQuote(c, info, &groupRatio); err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}
	info.PriceData.GroupRatioInfo = groupRatio
	if info.SubsiteID != 0 && info.TaskRelayInfo == nil && previousQuote.GroupID != info.SubsiteQuote.GroupID {
		var target int
		var err error
		if snapshot := info.TieredBillingSnapshot; snapshot != nil {
			target, err = billingexpr.QuotaRoundStrict(snapshot.EstimatedQuotaBeforeGroup * groupRatio.GroupRatio)
		} else {
			target, err = common.QuotaFromFloatStrict(info.SubsiteEstimateBeforeGroup * groupRatio.GroupRatio)
		}
		if err != nil {
			return types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithSkipRetry())
		}
		if err := service.RepriceSubsiteReservation(info, target); err != nil {
			var apiErr *types.NewAPIError
			if errors.As(err, &apiErr) {
				return apiErr
			}
			return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
		}
		info.PriceData.QuotaToPreConsume = target
	}
	return nil
}

// RefundFailedRequestBilling applies the common final-failure policy after all
// eligible attempts have ended. A settled BillingSession never refunds again.
func RefundFailedRequestBilling(c *gin.Context, info *relaycommon.RelayInfo, apiErr *types.NewAPIError) *types.NewAPIError {
	if apiErr == nil {
		return nil
	}
	if info.Billing != nil {
		info.Billing.Refund(c)
	}
	if info.ClaudeRefusal.Refused && info.ClaudeRefusalBillingEnabled() {
		return apiErr
	}
	apiErr = service.NormalizeViolationFeeError(apiErr)
	service.ChargeViolationFeeIfNeeded(c, info, apiErr)
	return apiErr
}

// WaiveEmptyStreamFailure turns a stream the upstream ended without a single
// event into a failed attempt when the channel does not charge such failures,
// so the reserved quota is refunded and the attempt is logged as an error.
// The error carries what the upstream sent instead, if anything. With the
// switch off the stream settles on the estimate as before. When the handler
// already ended the client's stream with its own final chunk, another
// channel's answer would arrive after that end, so the attempt is not
// retried.
func WaiveEmptyStreamFailure(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if !info.ChannelSetting.NoChargeEmptyFailure || !info.StreamStatus.EndedWithoutEvent() {
		return nil
	}
	message := i18n.T(c, i18n.MsgRelayUpstreamNoOutput)
	if text := info.StreamStatus.NonEventText(); text != "" {
		detail := text
		var errResponse dto.GeneralErrorResponse
		if common.UnmarshalJsonStr(text, &errResponse) == nil {
			if msg := errResponse.ToMessage(); msg != "" {
				detail = msg
			}
		}
		message += ": " + detail
	}
	var options []types.NewAPIErrorOptions
	if info.StreamStatus.WroteAfterNoEvent(c.Writer.Size()) {
		options = append(options, types.ErrOptionWithSkipRetry())
	}
	return types.NewErrorWithStatusCode(errors.New(message), types.ErrorCodeEmptyResponse, http.StatusBadGateway, options...)
}
