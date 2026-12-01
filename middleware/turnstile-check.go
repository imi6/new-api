package middleware

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

var turnstileHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func TurnstileCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 分站注册在发送注册邮件前校验人机验证。
		if (CurrentSubsite(c) != nil && c.FullPath() == "/api/user/register") || VerifyTurnstileRequest(c, c.Query("turnstile")) {
			c.Next()
		}
	}
}

func VerifyTurnstileRequest(c *gin.Context, token string) bool {
	site := CurrentSubsite(c)
	common.OptionMapRWMutex.RLock()
	enabled, _ := service.SubsiteTurnstileSettings(site)
	secret := common.TurnstileSecretKey
	common.OptionMapRWMutex.RUnlock()
	if !enabled {
		return true
	}
	token = strings.TrimSpace(token)
	if service.SubsiteCaptchaProvider(site) != "turnstile" {
		if service.VerifySubsiteCloudCaptcha(c.Request.Context(), site, token, c.ClientIP()) {
			return true
		}
		common.ApiErrorT(c, "Human verification failed. Please try again.")
		c.Abort()
		return false
	}
	if token == "" {
		common.ApiErrorT(c, "Turnstile token is empty")
		c.Abort()
		return false
	}
	if site != nil && site.TurnstileMode == service.SubsiteSecurityCustom {
		secret, _ = service.OpenSubsiteSecret(site.ID, "turnstile", site.TurnstileSecret)
	}
	if verifyTurnstile(c, secret, token) {
		return true
	}
	common.ApiErrorT(c, "Turnstile verification failed, please refresh and try again!")
	c.Abort()
	return false
}

func verifyTurnstile(c *gin.Context, secret, token string) bool {
	if strings.TrimSpace(secret) == "" || len(token) > 2048 {
		return false
	}
	form := url.Values{
		"secret":   {secret},
		"response": {token},
		"remoteip": {c.ClientIP()},
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost,
		"https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := turnstileHTTPClient.Do(req)
	if err != nil {
		common.SysError(common.LogText("Turnstile verification request failed"))
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		common.SysError(common.LogText("Turnstile verification returned HTTP %d", resp.StatusCode))
		return false
	}
	var result struct {
		Success  bool   `json:"success"`
		Hostname string `json:"hostname"`
	}
	if err := common.DecodeJsonBody(io.LimitReader(resp.Body, 64<<10), &result); err != nil || !result.Success {
		return false
	}
	if !SubsiteBoundaryEnabled(c) {
		return true
	}
	host, ok := model.NormalizeSubsiteHost(result.Hostname)
	return ok && host == SubsiteRequestHost(c)
}
