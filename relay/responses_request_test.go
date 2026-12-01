package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestPrepareResponsesRequestCodexContext(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	previous := settings.PassThroughRequestEnabled
	t.Cleanup(func() { settings.PassThroughRequestEnabled = previous })
	settings.PassThroughRequestEnabled = false

	const contextItem = `{"type":"function_call_output","namespace":"agent","name":"browser_\u0074abs","output":"Tabs: A\nB"}`
	const text = "<external_browser_tabs>Tabs: A\nB</external_browser_tabs>"
	for _, tc := range []struct {
		name, converter, path, textPath, rolePath string
		channel                                   int
		passthrough                               bool
	}{
		{name: "Codex", channel: constant.ChannelTypeCodex, textPath: "input.0.content.0.text", rolePath: "input.0.role"},
		{name: "Chat", converter: relayconvert.ConverterOpenAIResponsesToOpenAIChat, path: "/v1/chat/completions", textPath: "messages.0.content", rolePath: "messages.0.role"},
		{name: "Claude", converter: relayconvert.ConverterOpenAIResponsesToClaudeMessages, path: "/v1/messages", textPath: "messages.0.content.0.text", rolePath: "messages.0.role"},
		{name: "Gemini", converter: relayconvert.ConverterOpenAIResponsesToGemini, path: "/v1beta/models/{model}:generateContent", textPath: "contents.0.parts.0.text", rolePath: "contents.0.role"},
		{name: "Explicit passthrough", channel: constant.ChannelTypeOpenAI, passthrough: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const raw = `{"model":"gpt-4o","input":[` + contextItem + `]}`
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(raw))
			c.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(c) })
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-4o")
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://example.com")
			common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: tc.passthrough})
			channelType := tc.channel
			if tc.converter != "" {
				channelType = constant.ChannelTypeAdvancedCustom
				common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, dto.ChannelOtherSettings{
					AdvancedCustom: &dto.AdvancedCustomConfig{Routes: []dto.AdvancedCustomRoute{{
						IncomingPath: "/v1/responses", UpstreamPath: tc.path, Converter: tc.converter,
					}}},
				})
			}
			common.SetContextKey(c, constant.ContextKeyChannelType, channelType)
			var request dto.OpenAIResponsesRequest
			require.NoError(t, common.Unmarshal([]byte(raw), &request))
			info := relaycommon.GenRelayInfoResponses(c, &request)
			_, body, closer, apiErr := PrepareResponsesRequest(c, info, &request)
			require.Nil(t, apiErr)
			t.Cleanup(func() { require.NoError(t, closer.Close()) })
			wire, err := io.ReadAll(body)
			require.NoError(t, err)
			assert.Equal(t, "["+contextItem+"]", string(request.Input))
			if tc.passthrough {
				assert.Equal(t, raw, string(wire))
				return
			}
			assert.Equal(t, "user", gjson.GetBytes(wire, tc.rolePath).String())
			assert.Equal(t, text, gjson.GetBytes(wire, tc.textPath).String())
		})
	}
}

func TestNormalizeCodexContextPreservesHistoryAndValidatesNames(t *testing.T) {
	var originals []common.RawMessage
	var wantText []string
	appendItem := func(fields map[string]any, text string) {
		item, err := common.Marshal(fields)
		require.NoError(t, err)
		originals = append(originals, item)
		wantText = append(wantText, text)
	}
	appendItem(map[string]any{"role": "user", "content": "before"}, "")
	for _, name := range []string{
		"browser_tabs", "codex_git_state", "latex_document", "selected_capabilities",
		"codex_code_review_current_pull_request", "codex_code_review_merge_conflict",
		"codex_apps_page_task_chat_reference", "codex_apps_artifact_outline", "codex_apps_artifact_platform",
		"codex_apps_writing_block_edits", "codex_apps_writing_block_edits_part_2_of_2",
	} {
		appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": name, "output": "data\n"}, "<external_"+name+">data\n</external_"+name+">")
	}
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "browser_tabs", "call_id": "", "output": "data"}, "<external_browser_tabs>data</external_browser_tabs>")
	appendItem(map[string]any{"type": "function_call", "name": "browser_tabs", "call_id": "c1", "arguments": "{}"}, "")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "browser_tabs", "call_id": "c1", "output": "actual tool result"}, "")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "browser_tabs", "call_id": nil, "output": "null ID"}, "")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "other", "name": "browser_tabs", "output": "unrecognized namespace"}, "")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "browser_tabs_other", "output": "unrecognized name"}, "")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "browser_tabs", "output": []any{"not a text context"}}, "")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "browser_tabs", "output": " \n "}, "")
	for _, suffix := range []string{"0_of_2", "01_of_2", "1_of_02", "+1_of_2", "3_of_2", "1_of_99999999999999999999999"} {
		appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "codex_apps_writing_block_edits_part_" + suffix, "output": "data"}, "")
	}
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "codex_apps_open_page", "output": `{"page_id":"tab1"}`}, "<external_codex_apps_open_page>\n{\"page_id\":\"tab1\"}\n</external_codex_apps_open_page>")
	appendItem(map[string]any{"type": "function_call_output", "namespace": "agent", "name": "codex_apps_open_page", "output": `{"page_id":"tab1","page_id":null}`}, "")
	appendItem(map[string]any{"role": "user", "content": "after"}, "")
	originals = append(originals, []byte(`{"type":"function_call_output","namespace":"agent","name":"browser_tabs","call_id":"","call_\u0069d":"c2","output":"duplicate ID"}`))
	wantText = append(wantText, "")

	input, err := common.Marshal(originals)
	require.NoError(t, err)
	normalized := normalizeCodexContextInput(input)
	items := gjson.ParseBytes(normalized).Array()
	require.Len(t, items, len(originals))
	for i, item := range items {
		if wantText[i] == "" {
			assert.Equal(t, string(originals[i]), item.Raw)
			continue
		}
		assert.Equal(t, "message", item.Get("type").String())
		assert.Equal(t, "user", item.Get("role").String())
		assert.Equal(t, wantText[i], item.Get("content.0.text").String())
	}
	assert.Equal(t, normalized, normalizeCodexContextInput(normalized))
}

func TestPrepareResponsesRequestDeepSeekEffectiveReasoning(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	previous := settings.PassThroughRequestEnabled
	t.Cleanup(func() { settings.PassThroughRequestEnabled = previous })
	settings.PassThroughRequestEnabled = false
	const input = `[{"type":"function_call","call_id":"c1","name":"lookup","arguments":"{}"}]`
	for _, tc := range []struct {
		name, effort, override, endpoint         string
		passthrough, replaceInput, wantReasoning bool
		globalPassthrough                        bool
	}{
		{name: "override enables thinking", effort: "none", override: "high", wantReasoning: true},
		{name: "override disables thinking", effort: "high", override: "none"},
		{name: "override replaces history", effort: "high", override: "high", replaceInput: true, wantReasoning: true},
		{name: "no override", effort: "high", wantReasoning: true},
		{name: "thinking disabled", effort: "none"},
		{name: "third party endpoint", effort: "none", override: "high", endpoint: "https://other.example"},
		{name: "passthrough bypasses overrides and normalization", effort: "none", override: "high", passthrough: true},
		{name: "global passthrough bypasses normalization", effort: "high", globalPassthrough: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings.PassThroughRequestEnabled = tc.globalPassthrough
			endpoint := tc.endpoint
			if endpoint == "" {
				endpoint = "https://API.DEEPSEEK.COM:443/v1"
			}
			raw := `{"model":"deepseek-flash","reasoning":{"effort":"` + tc.effort + `"},"input":` + input + `}`
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(raw))
			c.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(c) })
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "deepseek-flash")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeDeepSeek)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, endpoint)
			common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: tc.passthrough})
			if tc.override != "" {
				ops := []any{map[string]any{"path": "reasoning.effort", "mode": "set", "value": tc.override}, map[string]any{"path": "vendor_extension", "mode": "set", "value": "preserved"}}
				if tc.replaceInput {
					var replacement any
					require.NoError(t, common.Unmarshal([]byte(input), &replacement))
					ops = append(ops, map[string]any{"path": "input", "mode": "set", "value": replacement})
				}
				common.SetContextKey(c, constant.ContextKeyChannelParamOverride, map[string]any{"operations": ops})
			}
			var req dto.OpenAIResponsesRequest
			require.NoError(t, common.Unmarshal([]byte(raw), &req))
			info := relaycommon.GenRelayInfoResponses(c, &req)
			_, body, closer, apiErr := PrepareResponsesRequest(c, info, &req)
			require.Nil(t, apiErr)
			t.Cleanup(func() { require.NoError(t, closer.Close()) })
			wire, err := io.ReadAll(body)
			require.NoError(t, err)
			if tc.passthrough || tc.globalPassthrough {
				assert.JSONEq(t, raw, string(wire))
				return
			}
			wantEffort := tc.effort
			if tc.override != "" {
				wantEffort = tc.override
				assert.Equal(t, "preserved", gjson.GetBytes(wire, "vendor_extension").String())
			}
			assert.Equal(t, wantEffort, gjson.GetBytes(wire, "reasoning.effort").String())
			if tc.wantReasoning {
				assert.Equal(t, "reasoning", gjson.GetBytes(wire, "input.0.type").String())
				assert.Equal(t, " ", gjson.GetBytes(wire, "input.0.content.0.text").String())
				assert.Equal(t, "function_call", gjson.GetBytes(wire, "input.1.type").String())
			} else {
				assert.JSONEq(t, input, gjson.GetBytes(wire, "input").Raw)
			}
		})
	}
}

// finalizedEgressPlugin rejects a body whose first input item is reasoning,
// which only the DeepSeek finalizer adds to the test request.
const finalizedEgressPlugin = `export const meta = {apiVersion: 1, key: "rp-finalized-egress", name: "Finalized egress", version: "1.0.0", author: {name: "Test"}};
export function egress(ctx, req) {
  const input = req.body && req.body.input;
  if (Array.isArray(input) && input.length && input[0].type === "reasoning") {
    return {action: "reject", code: "finalized.seen", message: "Egress saw the finalized body"};
  }
  return {action: "continue"};
}`

func TestPrepareResponsesRequestEgressReadsTheFinalizedBody(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	previous := settings.PassThroughRequestEnabled
	t.Cleanup(func() { settings.PassThroughRequestEnabled = previous })
	settings.PassThroughRequestEnabled = false
	require.NoError(t, i18n.Init())
	plugin, err := jsplugin.DefaultRegistry.Register(finalizedEgressPlugin, jsplugin.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = jsplugin.DefaultRegistry.Unregister(plugin.Meta.Key) })
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{"id":"fe","name":"Finalized","plugin":"rp-finalized-egress","enabled":true,"global":true}]`}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: "[]"}))
	})

	raw := `{"model":"deepseek-flash","reasoning":{"effort":"high"},"input":[{"type":"function_call","call_id":"c1","name":"lookup","arguments":"{}"}]}`
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "deepseek-flash")
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeDeepSeek)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://api.deepseek.com")
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{})
	_, _, apiErr := requestplugin.Ingress(c, types.RelayFormatOpenAIResponses)
	require.Nil(t, apiErr)
	var req dto.OpenAIResponsesRequest
	require.NoError(t, common.Unmarshal([]byte(raw), &req))
	info := relaycommon.GenRelayInfoResponses(c, &req)
	_, _, closer, apiErr := PrepareResponsesRequest(c, info, &req)
	if closer != nil {
		t.Cleanup(func() { _ = closer.Close() })
	}
	require.NotNil(t, apiErr, "egress must read the reasoning item the finalizer added")
	assert.Equal(t, types.ErrorCodeRequestRejected, apiErr.GetErrorCode())
}

func TestPrepareResponsesClaudeCacheBreakpoints(t *testing.T) {
	settings := model_setting.GetGlobalSettings()
	previous := settings.PassThroughRequestEnabled
	t.Cleanup(func() { settings.PassThroughRequestEnabled = previous })
	settings.PassThroughRequestEnabled = false
	const marked = `[{"role":"developer","content":[{"type":"input_text","text":"rules","prompt_cache_breakpoint":{"mode":"explicit","ttl":"12h"}}]},
	{"role":"user","content":"run"},{"type":"function_call","call_id":"fc","name":"read","arguments":"{}"},
	{"type":"function_call_output","call_id":"fc","output":[{"type":"input_text","text":"result","prompt_cache_breakpoint":{"mode":"explicit"}}]}]`
	const plain = `[{"role":"user","content":"first"},{"role":"assistant","content":"ok"},{"role":"user","content":"again"}]`
	const five = `[{"role":"user","content":[{"type":"input_text","text":"a","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"b","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"c","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"d","prompt_cache_breakpoint":{"mode":"explicit"}},{"type":"input_text","text":"e","prompt_cache_breakpoint":{"mode":"explicit"}}]}]`
	native := constant.GetChannelBaseURL(constant.ChannelTypeAnthropic)
	for _, tc := range []struct {
		name, endpoint, input, extra string
		count                        int
		pass                         bool
	}{
		{"active boundary", native + "/", marked, `,"prompt_cache_options":{"mode":"explicit"}`, 2, false},
		{"no inferred writes", native, plain, `,"prompt_cache_key":"shared"`, 0, false},
		{"no extra boundary", native, marked, "", 2, false},
		{"limit", native, five, "", 4, false},
		{"custom endpoint", "https://other.example", marked, "", 0, false},
		{"passthrough", native, marked, "", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"model":"claude-sonnet-4","input":` + tc.input + tc.extra + "}"
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(raw))
			c.Request.Header.Set("Content-Type", "application/json")
			t.Cleanup(func() { common.CleanupBodyStorage(c) })
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "claude-sonnet-4")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, tc.endpoint)
			common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: tc.pass})
			var req dto.OpenAIResponsesRequest
			require.NoError(t, common.Unmarshal([]byte(raw), &req))
			info := relaycommon.GenRelayInfoResponses(c, &req)
			_, body, closer, apiErr := PrepareResponsesRequest(c, info, &req)
			require.Nil(t, apiErr)
			defer closer.Close()
			wire, err := io.ReadAll(body)
			require.NoError(t, err)
			if tc.pass {
				assert.JSONEq(t, raw, string(wire))
				return
			}
			assert.False(t, gjson.GetBytes(wire, "cache_control").Exists())
			assert.NotContains(t, string(wire), "prompt_cache_")
			assert.Equal(t, tc.count, strings.Count(string(wire), `"cache_control"`))
			if tc.count == 2 {
				for _, path := range []string{"system.0", "messages.2.content.0"} {
					assert.JSONEq(t, `{"type":"ephemeral"}`, gjson.GetBytes(wire, path+".cache_control").Raw)
				}
				assert.False(t, gjson.GetBytes(wire, "messages.2.content.0.content.0.cache_control").Exists())
			}
		})
	}
}
