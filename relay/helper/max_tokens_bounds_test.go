package helper

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeSystemMessageCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		system string
		roles  []string
	}{
		{
			name:   "现有缓存断点保持在前面",
			body:   `{"model":"claude-sonnet-4","system":[{"type":"text","text":"first","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":"hi"},{"role":"system","content":"second"},{"role":"system","content":[{"type":"input_text","text":"third","cache_control":{"type":"ephemeral","ttl":"1h"}},{"type":"text","text":""}]},{"role":"assistant","content":"hello"}]}`,
			system: `[{"type":"text","text":"first","cache_control":{"type":"ephemeral"}},{"type":"text","text":"second"},{"type":"text","text":"third","cache_control":{"type":"ephemeral","ttl":"1h"}}]`,
			roles:  []string{"user", "assistant"},
		},
		{
			name:   "保留带输出配置的系统消息",
			body:   `{"model":"claude-sonnet-4","system":"first","messages":[{"role":"system","content":"","output_config":{"effort":"low"}},{"role":"system","content":"second"},{"role":"user","content":"hi"}]}`,
			system: `[{"type":"text","text":"first"},{"type":"text","text":"second"}]`,
			roles:  []string{"system", "user"},
		},
		{
			name:   "含非文本块时保留消息",
			body:   `{"model":"claude-sonnet-4","system":"first","messages":[{"role":"system","content":[{"type":"document","source":{"type":"text","data":"instructions"}}]},{"role":"user","content":"hi"}]}`,
			system: `"first"`,
			roles:  []string{"system", "user"},
		},
		{
			name:   "清理兼容客户端插入的空系统消息",
			body:   `{"model":"claude-sonnet-4","messages":[{"role":"system","content":null},{"role":"user","content":"hi"}]}`,
			system: `null`,
			roles:  []string{"user"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewBufferString(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			request, err := GetAndValidateClaudeRequest(c)
			require.NoError(t, err)
			system, err := common.Marshal(request.System)
			require.NoError(t, err)
			assert.JSONEq(t, tc.system, string(system))
			roles := make([]string, 0, len(request.Messages))
			for _, message := range request.Messages {
				roles = append(roles, message.Role)
			}
			assert.Equal(t, tc.roles, roles)
			if tc.name == "保留带输出配置的系统消息" {
				assert.JSONEq(t, `{"effort":"low"}`, string(request.Messages[0].OutputConfig))
			}
		})
	}
}

// TestMaxTokensBounds guards the billing invariant that user-supplied max
// token fields are bounded on every relay format. These values feed
// pre-consume quota math (preConsumedTokens * ratio); a huge or
// wrapped-negative value (e.g. 18446744073686646784 parsed into *uint) must
// be rejected at validation instead of corrupting the pre-charge.
func TestMaxTokensBounds(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newJSONContext := func(t *testing.T, body string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/relay", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
		return c
	}

	const hugeN = "18446744073686646784"

	t.Run("openai max_tokens overflow rejected", func(t *testing.T) {
		c := newJSONContext(t, `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}],"max_tokens":`+hugeN+`}`)
		_, err := GetAndValidateTextRequest(c, relayconstant.RelayModeChatCompletions)
		require.Error(t, err)
		require.Contains(t, err.Error(), "max_tokens is invalid")
	})

	t.Run("openai max_completion_tokens overflow rejected", func(t *testing.T) {
		c := newJSONContext(t, `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}],"max_completion_tokens":`+hugeN+`}`)
		_, err := GetAndValidateTextRequest(c, relayconstant.RelayModeChatCompletions)
		require.Error(t, err)
		require.Contains(t, err.Error(), "max_tokens is invalid")
	})

	t.Run("claude max_tokens overflow rejected", func(t *testing.T) {
		c := newJSONContext(t, `{"model":"claude-sonnet-4","messages":[{"role":"user","content":"hi"}],"max_tokens":`+hugeN+`}`)
		_, err := GetAndValidateClaudeRequest(c)
		require.Error(t, err)
		require.Contains(t, err.Error(), "max_tokens is invalid")
	})

	t.Run("claude normal max_tokens accepted", func(t *testing.T) {
		c := newJSONContext(t, `{"model":"claude-sonnet-4","messages":[{"role":"user","content":"hi"}],"max_tokens":8192}`)
		req, err := GetAndValidateClaudeRequest(c)
		require.NoError(t, err)
		require.EqualValues(t, 8192, *req.MaxTokens)
	})

	t.Run("gemini maxOutputTokens overflow rejected", func(t *testing.T) {
		c := newJSONContext(t, `{"contents":[{"parts":[{"text":"hi"}]}],"generationConfig":{"maxOutputTokens":`+hugeN+`}}`)
		_, err := GetAndValidateGeminiRequest(c)
		require.Error(t, err)
		require.Contains(t, err.Error(), "maxOutputTokens is invalid")
	})

	t.Run("responses max_output_tokens overflow rejected", func(t *testing.T) {
		c := newJSONContext(t, `{"model":"gpt-4o","input":"hi","max_output_tokens":`+hugeN+`}`)
		_, err := GetAndValidateResponsesRequest(c)
		require.Error(t, err)
		require.Contains(t, err.Error(), "max_output_tokens is invalid")
	})
}

func TestSGLangMinTokensBounds(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"0", true}, {"8192", true}, {"-1", false}, {"18446744073686646784", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"served-model","messages":[{"role":"user","content":"hi"}],"min_tokens":`+tc.value+`}`))
			c.Request.Header.Set("Content-Type", "application/json")
			request, err := GetAndValidateTextRequest(c, relayconstant.RelayModeChatCompletions)
			if !tc.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, request.MinTokens)
		})
	}
}
