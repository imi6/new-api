package relay

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/tidwall/gjson"
)

const (
	codexPagePartPrefix    = "codex_apps_selected_page_part_"
	codexWritingPartPrefix = "codex_apps_writing_block_edits_part_"
)

// Codex Desktop 将外部上下文放在 agent 命名空间内，且没有对应的工具调用。
// 转成普通用户消息后，原生 Responses 与其他协议均可按原有顺序读取这些内容。
func normalizeCodexContextInput(input common.RawMessage) common.RawMessage {
	data := bytes.TrimSpace(input)
	if len(data) == 0 || data[0] != '[' {
		return input
	}
	if !(bytes.Contains(data, []byte(`"function_call_output"`)) && bytes.Contains(data, []byte(`"agent"`))) && !bytes.Contains(data, []byte(`\u`)) {
		return input
	}
	var items []common.RawMessage
	if common.Unmarshal(data, &items) != nil {
		return input
	}
	changed := false
	for i, raw := range items {
		item := gjson.ParseBytes(raw)
		if item.Get("type").Str != "function_call_output" || item.Get("namespace").Str != "agent" {
			continue
		}
		callID := item.Get("call_id")
		if callID.Exists() && (callID.Type != gjson.String || strings.TrimSpace(callID.Str) != "") {
			continue
		}
		name, output := item.Get("name").Str, item.Get("output")
		if output.Type != gjson.String || !validCodexContext(name, output.Str) || !uniqueCodexObjectFields(item) {
			continue
		}
		content := output.Str
		if name == "codex_apps_open_page" || strings.HasPrefix(name, codexPagePartPrefix) {
			content = "\n" + content + "\n"
		}
		message, err := common.Marshal(map[string]any{
			"type": "message",
			"role": "user",
			"content": []map[string]string{{
				"type": "input_text",
				"text": "<external_" + name + ">" + content + "</external_" + name + ">",
			}},
		})
		if err != nil {
			return input
		}
		items[i] = message
		changed = true
	}
	if !changed {
		return input
	}
	normalized, err := common.Marshal(items)
	if err != nil {
		return input
	}
	return normalized
}

func validCodexContext(name, output string) bool {
	switch name {
	case "browser_info", "browser_tabs", "codex_git_state", "latex_document", "selected_capabilities",
		"codex_code_review_current_pull_request", "codex_code_review_merge_conflict", "codex_apps_page_task_chat_reference",
		"codex_apps_artifact_outline", "codex_apps_artifact_platform", "codex_apps_writing_block_edits",
		"goal_objective", "untrusted_context", "ide_context":
		return strings.TrimSpace(output) != ""
	case "untrusted_content":
		return true
	case "proposed_plan":
		return output != ""
	case "codex_apps_open_page":
		return validCodexPageSnapshot(output)
	}
	if strings.HasPrefix(name, codexWritingPartPrefix) {
		_, _, ok := codexContextPartRange(name, codexWritingPartPrefix)
		return ok && strings.TrimSpace(output) != ""
	}
	part, total, ok := codexContextPartRange(name, codexPagePartPrefix)
	if !ok {
		return false
	}
	header, snapshot, ok := strings.Cut(output, "\n")
	if !ok || strings.TrimSuffix(header, "\r") != fmt.Sprintf("Companion Page snapshot part %d of %d:", part, total) || strings.TrimSpace(snapshot) == "" {
		return false
	}
	// 多段快照可能在 JSON 字符串中断开，完整快照才单独验证 JSON。
	return total > 1 || validCodexPageSnapshot(snapshot)
}

func codexContextPartRange(name, prefix string) (int, int, bool) {
	value, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return 0, 0, false
	}
	partText, totalText, ok := strings.Cut(value, "_of_")
	if !ok || partText == "" || totalText == "" || partText[0] < '1' || partText[0] > '9' || totalText[0] < '1' || totalText[0] > '9' {
		return 0, 0, false
	}
	part, partErr := strconv.Atoi(partText)
	total, totalErr := strconv.Atoi(totalText)
	return part, total, partErr == nil && totalErr == nil && part <= total
}

func validCodexPageSnapshot(text string) bool {
	if !gjson.Valid(text) {
		return false
	}
	snapshot := gjson.Parse(text)
	id := snapshot.Get("page_id")
	return uniqueCodexObjectFields(snapshot) && (id.Raw == "null" || (id.Type == gjson.String && strings.TrimSpace(id.Str) != ""))
}

// 只在用于识别上下文的对象层检查重复键，保留其余输入原样交给上游。
func uniqueCodexObjectFields(object gjson.Result) bool {
	if !object.IsObject() {
		return false
	}
	seen := make(map[string]struct{})
	unique := true
	object.ForEach(func(key, _ gjson.Result) bool {
		if _, exists := seen[key.Str]; exists {
			unique = false
			return false
		}
		seen[key.Str] = struct{}{}
		return true
	})
	return unique
}
