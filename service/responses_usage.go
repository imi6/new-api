package service

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/tokenkit"

	"github.com/MoeForge/moego/ojson"
)

// MaskResponsesUpstreamError 只处理发给客户端的错误字段，保留原始帧供内部状态识别和计费使用。
func MaskResponsesUpstreamError(payload []byte, upstreamURLs []string, upstreamKey string) []byte {
	switch ojson.GetBytes(payload, "type").String() {
	case "error", "response.error", "response.failed":
	default:
		if ojson.GetBytes(payload, "response.status").String() != "failed" {
			return payload
		}
	}
	for _, path := range []string{"message", "code", "param", "error", "response.error"} {
		field := ojson.GetBytes(payload, path)
		if !field.Exists() || field.Raw == "null" {
			continue
		}
		var value any
		if common.Unmarshal([]byte(field.Raw), &value) != nil {
			continue
		}
		masked, changed := maskResponsesErrorField(value, upstreamURLs, upstreamKey)
		if changed {
			if patched, err := ojson.SetBytes(payload, path, masked); err == nil {
				payload = patched
			}
		}
	}
	return payload
}

func maskResponsesErrorField(value any, upstreamURLs []string, upstreamKey string) (any, bool) {
	changed := false
	switch field := value.(type) {
	case string:
		masked := field
		if upstreamKey != "" {
			masked = strings.ReplaceAll(masked, upstreamKey, "***")
		}
		masked = common.MaskSensitiveInfo(masked, upstreamURLs...)
		return masked, masked != field
	case map[string]any:
		for key, item := range field {
			if masked, itemChanged := maskResponsesErrorField(item, upstreamURLs, upstreamKey); itemChanged {
				field[key], changed = masked, true
			}
		}
	case []any:
		for i, item := range field {
			if masked, itemChanged := maskResponsesErrorField(item, upstreamURLs, upstreamKey); itemChanged {
				field[i], changed = masked, true
			}
		}
	}
	return value, changed
}

// responsesFailureWithoutUsage 只免除明确失败且既没有用量也没有完成工具的 Responses 固定请求费。
func responsesFailureWithoutUsage(info *relaycommon.RelayInfo, usage *dto.Usage) bool {
	if info.RelayMode != relayconstant.RelayModeResponses || !info.StreamStatus.ResponseFailed() || usage == nil ||
		usage.TotalTokens > 0 || usage.PromptTokens > 0 || usage.CompletionTokens > 0 {
		return false
	}
	if info.BillingImageCount != nil && *info.BillingImageCount > 0 {
		return false
	}
	if info.ResponsesUsageInfo != nil {
		for _, tool := range info.ResponsesUsageInfo.BuiltInTools {
			if tool != nil && tool.CallCount > 0 {
				return false
			}
		}
	}
	return true
}

// ResponsesUsageAccumulator owns the accounting facts for one Responses stream.
// HTTP SSE and WebSocket transports feed the same events into it, then settle
// Finish's usage through the normal text billing path, including interrupted
// streams. Observe and Finish must be called by the same stream owner.
type ResponsesUsageAccumulator struct {
	info           *relaycommon.RelayInfo
	usage          *dto.Usage
	outputText     strings.Builder
	imageCounter   relaycommon.ImageGenerationCallCounter
	imageCommitted bool
	started        bool
	finished       bool
}

func NewResponsesUsageAccumulator(info *relaycommon.RelayInfo) *ResponsesUsageAccumulator {
	return &ResponsesUsageAccumulator{info: info, usage: &dto.Usage{}}
}

// Observe feeds one decoded stream event. raw is the same event's wire bytes;
// the vendor tool-usage reader runs on it once, at the terminal event.
func (a *ResponsesUsageAccumulator) Observe(event *dto.ResponsesStreamResponse, raw []byte) {
	if a == nil || event == nil || a.finished {
		return
	}
	if event.Response != nil {
		a.info.ObserveResponseModel(event.Response.Model)
	}
	a.started = true
	ObserveResponsesOutcome(a.info, event)
	switch event.Type {
	case "response.completed", "response.done", "response.failed", "response.error", "error", "response.incomplete", "response.cancelled", "response.canceled":
		if event.Response != nil {
			ApplyResponsesUsage(a.usage, event.Response.Usage)
			if a.outputText.Len() == 0 {
				// Some upstreams carry the output only on the terminal event.
				if a.info.SubsiteQuote.UsesLocalTextUsage() {
					a.outputText.WriteString(SubsiteResponsesOutputText(event.Response))
				} else {
					a.outputText.WriteString(relayconvert.ExtractOutputTextFromResponses(event.Response))
				}
			}
		}
		// Vendor counts are cumulative on the terminal event and replace the
		// web_search_call items counted from output_item.done.
		a.info.ApplyVendorToolUsage(raw)
		if a.imageCommitted {
			return
		}
		// Images that completed before any terminal, failed ones included,
		// were delivered and stay billable; Observe still skips unfinished
		// image items.
		if event.Response != nil {
			for i := range event.Response.Output {
				a.imageCounter.Observe(&event.Response.Output[i], &i)
			}
		}
		a.imageCounter.Commit(a.info)
		a.imageCommitted = true
	case "response.output_text.delta", "response.function_call_arguments.delta",
		"response.reasoning_summary_text.delta", "response.reasoning_text.delta", "response.refusal.delta":
		// Every delta kind here is generated output that upstream bills as
		// output tokens, so all of them feed the missing-usage estimate.
		a.outputText.WriteString(event.Delta)
	case "response.custom_tool_call_input.delta":
		if a.info.SubsiteQuote.UsesLocalTextUsage() {
			a.outputText.WriteString(event.Delta)
		}
	case dto.ResponsesOutputTypeItemDone:
		if event.Item == nil {
			return
		}
		switch event.Item.Type {
		case dto.BuildInCallWebSearchCall, dto.BuildInCallFileSearchCall, dto.BuildInCallFunctionCall:
			a.info.CountBillableToolCall(event.Item.Type, event.Item.Name)
		case dto.ResponsesOutputTypeImageGenerationCall:
			if !a.imageCommitted {
				a.imageCounter.Observe(event.Item, event.OutputIndex)
			}
		}
	}
}

func (a *ResponsesUsageAccumulator) Finish() *dto.Usage {
	if a.finished {
		return a.usage
	}
	a.finished = true
	// A final image item can already have reached the client before the stream
	// disconnects, so completed tool usage is retained even without a terminal.
	if !a.imageCommitted {
		a.imageCounter.Commit(a.info)
		a.imageCommitted = true
	}
	if a.usage.CompletionTokens == 0 {
		if output := a.outputText.String(); output != "" {
			a.usage.CompletionTokens = tokenkit.Count(a.info.GetUpstreamModelName(), output)
		}
	}
	// Upstream bills the prompt as soon as it starts generating, so a stream
	// that produced any event but no usage still owes its input tokens unless
	// upstream reported an explicit failure.
	billsPrompt := a.usage.CompletionTokens != 0 || (a.started && !a.info.StreamStatus.ResponseFailed())
	if a.usage.PromptTokens == 0 && billsPrompt {
		a.usage.PromptTokens = a.info.GetEstimatePromptTokens()
	}
	a.usage.TotalTokens = a.usage.PromptTokens + a.usage.CompletionTokens
	if a.usage.BillingUsage != nil {
		a.usage.BillingUsage = dto.CloneBillingUsageWithEstimatedCompletion(a.usage.BillingUsage, a.usage.CompletionTokens)
	}
	if a.outputText.Len() > 0 || a.started && !a.info.StreamStatus.ResponseFailed() {
		SetSubsiteLocalTextUsage(a.info, a.outputText.String())
	}
	return a.usage
}

func SubsiteResponsesOutputText(response *dto.OpenAIResponsesResponse) string {
	var text strings.Builder
	for _, item := range response.Output {
		for _, part := range item.Content {
			text.WriteString(part.Text)
		}
		for _, summary := range item.Summary {
			text.WriteString(summary.Text)
		}
		if item.Type == "function_call" || item.Type == "custom_tool_call" {
			text.WriteString(item.Name)
			for _, value := range [][]byte{item.Arguments, item.Input} {
				var input string
				if common.Unmarshal(value, &input) == nil {
					text.WriteString(input)
				} else {
					text.Write(value)
				}
			}
		}
	}
	return text.String()
}

// ObserveResponsesOutcome records the protocol outcome of one Responses event
// on the stream status for health classification. Only codes and types are
// kept; messages never leave the event.
func ObserveResponsesOutcome(info *relaycommon.RelayInfo, event *dto.ResponsesStreamResponse) {
	if info == nil || info.StreamStatus == nil || event == nil {
		return
	}
	var responseStatus string
	if event.Response != nil {
		_ = common.Unmarshal(event.Response.Status, &responseStatus)
	}
	switch {
	case event.Type == "error" || event.Type == "response.failed" || event.Type == "response.error" || responseStatus == "failed":
		code, errorType := event.Code, ""
		if event.Response != nil {
			if oaiErr := event.Response.GetOpenAIError(); oaiErr != nil {
				if oaiErr.Code != nil {
					code = fmt.Sprint(oaiErr.Code)
				}
				errorType = oaiErr.Type
			}
		}
		info.StreamStatus.MarkFailed(code, errorType, 0)
	case event.Type == "response.incomplete" || responseStatus == "incomplete":
		reason := ""
		if event.Response != nil && event.Response.IncompleteDetails != nil {
			reason = event.Response.IncompleteDetails.Reason
		}
		info.StreamStatus.MarkIncomplete(reason)
	case event.Type == "response.cancelled" || event.Type == "response.canceled" || responseStatus == "cancelled":
		info.StreamStatus.MarkCancelled()
	case event.Type == "response.completed" || event.Type == "response.done" || responseStatus == "completed":
		info.StreamStatus.MarkCompleted()
	}
}

func ApplyResponsesUsage(dst *dto.Usage, src *dto.Usage) {
	if dst == nil || src == nil {
		return
	}
	incoming := relayconvert.NormalizeResponsesUsage(src)
	if src.InputTokensDetails != nil {
		inputDetails := src.InputTokensDetails.Clone()
		incoming.InputTokensDetails = &inputDetails
	}
	if src.OutputTokensDetails != nil {
		incoming.CompletionTokenDetails = *src.OutputTokensDetails
	}
	incoming.PromptCacheHitTokens = src.PromptCacheHitTokens
	dto.MergeUsageNonZero(dst, incoming)
	outputDetails := dst.CompletionTokenDetails
	if outputDetails != (dto.OutputTokenDetails{}) {
		dst.OutputTokensDetails = &outputDetails
	}
}
