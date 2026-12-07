package claude

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// observeClaudeRefusal 在转换、响应改写与用量补算前收集上游事实。
func observeClaudeRefusal(c *gin.Context, info *relaycommon.RelayInfo, response *dto.ClaudeResponse, raw []byte, stream bool) string {
	stopReason, detailsPath := response.StopReason, "stop_details"
	if stream {
		stopReason = ""
		if response.Type == "message_delta" && response.Delta != nil && response.Delta.StopReason != nil {
			stopReason, detailsPath = *response.Delta.StopReason, "delta.stop_details"
		}
	}
	maybeMarkClaudeRefusal(c, info, stopReason)
	switch info.RelayFormat {
	case types.RelayFormatClaude, types.RelayFormatOpenAI, types.RelayFormatOpenAIResponses:
	default:
		return ""
	}

	facts := &info.ClaudeRefusal
	usage := response.Usage
	if response.Type == "message_start" && response.Message != nil {
		usage = response.Message.Usage
	}
	if usage != nil {
		// message_start 的初始 output_tokens 可以在内容开始前出现。
		outputFinal := response.Type != "message_start"
		observeClaudeRefusalUsage(facts, usage, outputFinal)
		if billingUsage := usage.BillingUsage; billingUsage != nil && !billingUsage.Estimated && billingUsage.ClaudeUsage != nil {
			observeClaudeRefusalUsage(facts, billingUsage.ClaudeUsage, outputFinal)
		}
	}
	facts.HasOutput = facts.HasOutput || response.Completion != "" || claudeBlockHasOutput(response.ContentBlock)
	for i := range response.Content {
		facts.HasOutput = facts.HasOutput || claudeBlockHasOutput(&response.Content[i])
	}
	if response.Type == "content_block_delta" && response.Delta != nil {
		delta := response.Delta
		facts.HasOutput = facts.HasOutput || delta.GetText() != "" || (delta.Thinking != nil && *delta.Thinking != "") ||
			(delta.PartialJson != nil && *delta.PartialJson != "") || len(delta.Citation) > 0 || delta.Signature != ""
	}

	if !strings.EqualFold(stopReason, "refusal") {
		return ""
	}
	facts.Refused = true
	category := gjson.GetBytes(raw, detailsPath+".category")
	if category.Type == gjson.Null && category.Exists() {
		facts.CategoryState = relaycommon.ClaudeRefusalCategoryEmpty
		facts.Category = ""
	} else if category.Type == gjson.String && model_setting.ValidClaudeRefusalCategory(category.String()) {
		facts.CategoryState = relaycommon.ClaudeRefusalCategoryNamed
		facts.Category = category.String()
	} else if facts.CategoryState == "" {
		facts.CategoryState = relaycommon.ClaudeRefusalCategoryMissing
	}
	return detailsPath
}

func observeClaudeRefusalUsage(facts *relaycommon.ClaudeRefusalFacts, usage *dto.ClaudeUsage, outputFinal bool) {
	hasOutputTokens := outputFinal && usage.OutputTokens > 0
	facts.HasOutput = facts.HasOutput || hasOutputTokens
	if tools := usage.ServerToolUse; tools != nil && (tools.WebSearchRequests > 0 || tools.WebFetchRequests > 0 || tools.CodeExecutionRequests > 0 || tools.ToolSearchRequests > 0) {
		facts.HasOutput = true
	}
	facts.HasUsage = facts.HasUsage || hasOutputTokens || usage.InputTokens > 0 || usage.CacheReadInputTokens > 0 ||
		usage.CacheCreationInputTokens > 0 || usage.GetCacheCreation5mTokens() > 0 || usage.GetCacheCreation1hTokens() > 0 ||
		usage.ClaudeCacheCreation5mTokens > 0 || usage.ClaudeCacheCreation1hTokens > 0
}

func claudeBlockHasOutput(block *dto.ClaudeMediaMessage) bool {
	if block == nil {
		return false
	}
	switch block.Type {
	case "", "text", "thinking":
		return block.GetText() != "" || (block.Thinking != nil && *block.Thinking != "") || block.Signature != ""
	case "fallback":
		return false
	default:
		// 工具调用、托管工具执行结果和非文本产物也是一次模型输出。
		return true
	}
}

func claudeRefusalDetails(data []byte, path string, message string) []byte {
	if path == "" || message == "" {
		return data
	}
	if !gjson.GetBytes(data, path).IsObject() {
		updated, err := sjson.SetBytes(data, path, map[string]string{"type": "refusal", "explanation": message})
		if err == nil {
			return updated
		}
		return data
	}
	updated, err := sjson.SetBytes(data, path+".explanation", message)
	if err != nil {
		return data
	}
	return updated
}

func responsesRefusalPart(message string) map[string]any {
	return map[string]any{"type": "refusal", "refusal": message}
}

func responsesRefusalItem(id, status string, content []any) map[string]any {
	return map[string]any{"id": id, "type": "message", "role": "assistant", "status": status, "content": content}
}

// renderResponsesRefusalStream 只修改客户端事件，保持转换器的用量和输出状态。
func renderResponsesRefusalStream(c *gin.Context, payload dto.ResponsesStreamResponse, data []byte, message string) ([]byte, error) {
	if payload.Type != "response.incomplete" || payload.Response == nil || payload.SequenceNumber == nil || message == "" {
		return data, nil
	}
	index := len(payload.Response.Output)
	id := fmt.Sprintf("%s_refusal_%d", payload.Response.ID, index)
	part := responsesRefusalPart(message)
	item := responsesRefusalItem(id, "incomplete", []any{part})
	updated, err := sjson.SetBytes(data, "response.output.-1", item)
	if err != nil {
		return nil, err
	}
	events := []struct {
		name string
		data map[string]any
	}{
		{"response.output_item.added", map[string]any{"item": responsesRefusalItem(id, "in_progress", []any{})}},
		{"response.content_part.added", map[string]any{"item_id": id, "content_index": 0, "part": responsesRefusalPart("")}},
		{"response.refusal.delta", map[string]any{"item_id": id, "content_index": 0, "delta": message}},
		{"response.refusal.done", map[string]any{"item_id": id, "content_index": 0, "refusal": message}},
		{"response.content_part.done", map[string]any{"item_id": id, "content_index": 0, "part": part}},
		{"response.output_item.done", map[string]any{"item": item}},
	}
	sequence := *payload.SequenceNumber
	for i, event := range events {
		event.data["type"] = event.name
		event.data["output_index"] = index
		event.data["sequence_number"] = sequence + i
		encoded, err := common.Marshal(event.data)
		if err != nil {
			return nil, err
		}
		if err := helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: event.name}, string(encoded)); err != nil {
			return nil, err
		}
	}
	return sjson.SetBytes(updated, "sequence_number", sequence+len(events))
}
