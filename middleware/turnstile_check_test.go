package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type turnstileTestTransport func(*http.Request) (*http.Response, error)

func (transport turnstileTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestTurnstileVerificationUsesConfiguredRequestHost(t *testing.T) {
	previousEnabled, previousSecret, previousClient := common.TurnstileCheckEnabled, common.TurnstileSecretKey, turnstileHTTPClient
	common.TurnstileCheckEnabled = true
	common.TurnstileSecretKey = "test-secret"
	t.Cleanup(func() {
		common.TurnstileCheckEnabled = previousEnabled
		common.TurnstileSecretKey = previousSecret
		turnstileHTTPClient = previousClient
	})

	for _, test := range []struct {
		name          string
		requestHost   string
		challengeHost string
		isSubsite     bool
		valid         bool
	}{
		{name: "主站的验证码", requestHost: "main.example.com", challengeHost: "main.example.com", valid: true},
		{name: "主站拒绝分站验证码", requestHost: "main.example.com", challengeHost: "sub.example.com"},
		{name: "主站拒绝缺少域名的验证结果", requestHost: "main.example.com"},
		{name: "分站的验证码", requestHost: "sub.example.com", challengeHost: "sub.example.com", isSubsite: true, valid: true},
		{name: "未启用分站时保持原有验证", challengeHost: "main.example.com", valid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "https://main.example.com/api/user/login", nil)
			if test.requestHost != "" {
				request := model.SubsiteRequest{Host: test.requestHost}
				if test.isSubsite {
					request.Site = &model.Subsite{}
				}
				c.Request = c.Request.WithContext(model.WithSubsiteRequest(c.Request.Context(), request))
			}
			var checked bool
			turnstileHTTPClient = &http.Client{Transport: turnstileTestTransport(func(request *http.Request) (*http.Response, error) {
				checked = true
				assert.Equal(t, http.MethodPost, request.Method)
				assert.Equal(t, "challenges.cloudflare.com", request.URL.Host)
				require.NoError(t, request.ParseForm())
				assert.Equal(t, "test-challenge", request.PostForm.Get("response"))
				body := `{"success":true,"hostname":"` + test.challengeHost + `"}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			assert.Equal(t, test.valid, VerifyTurnstileRequest(c, "test-challenge"))
			assert.True(t, checked)
			assert.Equal(t, !test.valid, c.IsAborted())
		})
	}

	t.Run("超长验证码不发送给上游", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "https://main.example.com/api/user/login", nil)
		turnstileHTTPClient = &http.Client{Transport: turnstileTestTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("超长验证码触发了出站请求")
			return nil, nil
		})}
		assert.False(t, VerifyTurnstileRequest(c, strings.Repeat("a", 2049)))
		assert.True(t, c.IsAborted())
	})
}
