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

type turnstileCheckResponse struct {
	Success  bool   `json:"success"`
	Hostname string `json:"hostname"`
}

var turnstileHTTPClient = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func TurnstileCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 分站注册必须提交邮箱验证码，发放该验证码之前已验证 Turnstile。
		if (CurrentSubsite(c) != nil && c.FullPath() == "/api/user/register") || VerifyTurnstileRequest(c, c.Query("turnstile")) {
			c.Next()
		}
	}
}

func VerifyTurnstileRequest(c *gin.Context, response string) bool {
	site := CurrentSubsite(c)
	enabled, _ := service.SubsiteTurnstileSettings(site)
	if enabled {
		if service.SubsiteCaptchaProvider(site) != "turnstile" {
			if service.VerifySubsiteCloudCaptcha(c.Request.Context(), site, response, c.ClientIP()) {
				return true
			}
			common.ApiErrorT(c, "Human verification failed. Please try again.")
			c.Abort()
			return false
		}
		if response == "" {
			common.ApiErrorT(c, "Turnstile token is empty")
			c.Abort()
			return false
		}
		secret := common.TurnstileSecretKey
		if site != nil && site.TurnstileMode == service.SubsiteSecurityCustom {
			var err error
			secret, err = service.OpenSubsiteSecret(site.ID, "turnstile", site.TurnstileSecret)
			if err != nil || secret == "" {
				common.ApiErrorT(c, "Turnstile verification failed, please refresh and try again!")
				c.Abort()
				return false
			}
		}
		if len(response) > 2048 {
			common.ApiErrorT(c, "Turnstile verification failed, please refresh and try again!")
			c.Abort()
			return false
		}
		form := url.Values{
			"secret":   {secret},
			"response": {response},
			"remoteip": {c.ClientIP()},
		}
		request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, "https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(form.Encode()))
		if err != nil {
			common.ApiErrorT(c, "Turnstile verification failed, please refresh and try again!")
			c.Abort()
			return false
		}
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rawRes, err := turnstileHTTPClient.Do(request)
		if err != nil {
			common.ApiErrorT(c, "Turnstile verification failed, please refresh and try again!")
			c.Abort()
			return false
		}
		defer rawRes.Body.Close()
		var res turnstileCheckResponse
		err = common.DecodeJson(io.LimitReader(rawRes.Body, 16<<10), &res)
		host, _ := model.NormalizeSubsiteHost(res.Hostname)
		requestHost := SubsiteRequestHost(c)
		if err != nil || rawRes.StatusCode != http.StatusOK || !res.Success || (SubsiteBoundaryEnabled(c) && (requestHost == "" || host != requestHost)) {
			common.ApiErrorT(c, "Turnstile verification failed, please refresh and try again!")
			c.Abort()
			return false
		}
	}
	return true
}
