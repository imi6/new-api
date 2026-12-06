package controller

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type subsiteSecurityRequest struct {
	TurnstileMode    string `json:"turnstile_mode" binding:"required,oneof=inherit off custom"`
	TurnstileSiteKey string `json:"turnstile_site_key" binding:"max=128"`
	TurnstileSecret  string `json:"turnstile_secret" binding:"max=1024"`
	CaptchaProvider  string `json:"captcha_provider" binding:"omitempty,oneof=turnstile tencent aliyun"`
	CaptchaPrefix    string `json:"captcha_prefix" binding:"max=128"`
	CaptchaCloudID   string `json:"captcha_cloud_id" binding:"max=128"`
	CaptchaCloudKey  string `json:"captcha_cloud_key" binding:"max=1024"`
	GitHubMode       string `json:"github_mode" binding:"omitempty,oneof=inherit off custom"`
	GitHubClientID   string `json:"github_client_id" binding:"max=128"`
	GitHubSecret     string `json:"github_client_secret" binding:"max=1024"`
	GoogleMode       string `json:"google_mode" binding:"omitempty,oneof=inherit off custom"`
	GoogleClientID   string `json:"google_client_id" binding:"max=128"`
	GoogleSecret     string `json:"google_client_secret" binding:"max=1024"`
	OIDCMode         string `json:"oidc_mode" binding:"omitempty,oneof=inherit off custom"`
	OIDCClientID     string `json:"oidc_client_id" binding:"max=128"`
	OIDCSecret       string `json:"oidc_client_secret" binding:"max=1024"`
	LinuxDOMode      string `json:"linuxdo_mode" binding:"omitempty,oneof=inherit off custom"`
	LinuxDOClientID  string `json:"linuxdo_client_id" binding:"max=128"`
	LinuxDOSecret    string `json:"linuxdo_client_secret" binding:"max=1024"`
	WeChatMode       string `json:"wechat_mode" binding:"omitempty,oneof=inherit off custom"`
	WeChatClientID   string `json:"wechat_client_id" binding:"max=128"`
	WeChatSecret     string `json:"wechat_client_secret" binding:"max=1024"`
	DingTalkMode     string `json:"dingtalk_mode" binding:"omitempty,oneof=inherit off custom"`
	DingTalkClientID string `json:"dingtalk_client_id" binding:"max=128"`
	DingTalkSecret   string `json:"dingtalk_client_secret" binding:"max=1024"`
	MailMode         string `json:"mail_mode" binding:"required,oneof=inherit off custom"`
	MailHost         string `json:"mail_host" binding:"max=253"`
	MailPort         int    `json:"mail_port"`
	MailAddress      string `json:"mail_address" binding:"max=254"`
	MailAccount      string `json:"mail_account" binding:"max=254"`
	MailPassword     string `json:"mail_password" binding:"max=1024"`
}

func subsiteSecurityView(site *model.Subsite) gin.H {
	_, oidcAvailable := oauth.TrustedSubsiteOIDC()
	inherited := map[string]bool{}
	for _, provider := range []string{"github", "google", "oidc", "linuxdo", "wechat", "dingtalk"} {
		inherited[provider] = inheritedSubsiteOAuthVersion(provider) != ""
	}
	return gin.H{
		"oauth_inherit_available": inherited,
		"turnstile_mode":          service.SubsiteSecurityMode(site.TurnstileMode), "turnstile_site_key": site.TurnstileSiteKey,
		"captcha_provider": service.SubsiteCaptchaProvider(site), "captcha_prefix": site.CaptchaPrefix,
		"captcha_cloud_id": site.CaptchaCloudID, "captcha_cloud_key_configured": site.CaptchaCloudSecret != "",
		"turnstile_secret_configured": site.TurnstileSecret != "", "mail_mode": service.SubsiteSecurityMode(site.MailMode),
		"github_mode": service.SubsiteOAuthMode(site.GitHubMode), "github_client_id": site.GitHubClientID,
		"github_client_secret_configured": site.GitHubClientSecret != "",
		"google_mode":                     service.SubsiteOAuthMode(site.GoogleMode), "google_client_id": site.GoogleClientID,
		"google_client_secret_configured": site.GoogleClientSecret != "",
		"oidc_available":                  oidcAvailable, "oidc_mode": service.SubsiteOAuthMode(site.OIDCMode), "oidc_client_id": site.OIDCClientID,
		"oidc_client_secret_configured": site.OIDCClientSecret != "",
		"linuxdo_mode":                  service.SubsiteOAuthMode(site.LinuxDOMode), "linuxdo_client_id": site.LinuxDOClientID,
		"linuxdo_client_secret_configured": site.LinuxDOClientSecret != "",
		"wechat_mode":                      service.SubsiteOAuthMode(site.WeChatMode), "wechat_client_id": site.WeChatClientID,
		"wechat_client_secret_configured": site.WeChatClientSecret != "",
		"dingtalk_mode":                   service.SubsiteOAuthMode(site.DingTalkMode), "dingtalk_client_id": site.DingTalkClientID,
		"dingtalk_client_secret_configured": site.DingTalkClientSecret != "",
		"mail_host":                         site.MailHost, "mail_port": site.MailPort, "mail_address": site.MailAddress, "mail_account": site.MailAccount,
		"mail_password_configured": site.MailPassword != "",
	}
}

func GetSubsiteSecurity(c *gin.Context) {
	getSubsiteSecurity(c, false)
}

func AdminGetSubsiteSecurity(c *gin.Context) {
	getSubsiteSecurity(c, true)
}

func getSubsiteSecurity(c *gin.Context, admin bool) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var site model.Subsite
	query := model.DB.WithContext(c.Request.Context()).Where("id = ?", id)
	if !admin {
		query = query.Where("owner_id = ?", c.GetInt("id"))
	}
	if err := query.Take(&site).Error; err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, subsiteSecurityView(&site))
}

func UpdateSubsiteSecurity(c *gin.Context) {
	updateSubsiteSecurity(c, true)
}

func ResetSubsiteSecurity(c *gin.Context) {
	updateSubsiteSecurity(c, false)
}

func updateSubsiteSecurity(c *gin.Context, owner bool) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	req := subsiteSecurityRequest{
		TurnstileMode: service.SubsiteSecurityInherit, MailMode: service.SubsiteSecurityInherit,
		GitHubMode: service.SubsiteSecurityOff, GoogleMode: service.SubsiteSecurityOff, OIDCMode: service.SubsiteSecurityOff,
		LinuxDOMode: service.SubsiteSecurityOff, WeChatMode: service.SubsiteSecurityOff, DingTalkMode: service.SubsiteSecurityOff,
	}
	action := "security_reset"
	if owner {
		// 从空结构读取，以便拒绝省略模式的写入。
		req = subsiteSecurityRequest{}
		if c.ShouldBindJSON(&req) != nil {
			subsiteError(c, model.ErrSubsiteInvalid)
			return
		}
		action = "security_update"
	}
	err := model.MutateSubsite(c.Request.Context(), id, c.GetInt("id"), owner, action, id, func(tx *gorm.DB, site *model.Subsite) error {
		updates := map[string]any{"turnstile_mode": req.TurnstileMode, "turnstile_site_key": "", "turnstile_secret": "",
			"captcha_provider": "", "captcha_prefix": "", "captcha_cloud_id": "", "captcha_cloud_secret": "",
			"mail_mode": req.MailMode, "mail_host": "", "mail_port": 0, "mail_address": "", "mail_account": "", "mail_password": ""}
		if req.TurnstileMode == service.SubsiteSecurityCustom {
			if err := applySubsiteCaptchaUpdate(updates, site, req); err != nil {
				return err
			}
		}
		oauthChanged := false
		for _, config := range []struct{ provider, mode, clientID, secret string }{
			{"github", req.GitHubMode, req.GitHubClientID, req.GitHubSecret},
			{"google", req.GoogleMode, req.GoogleClientID, req.GoogleSecret},
			{"oidc", req.OIDCMode, req.OIDCClientID, req.OIDCSecret},
			{"linuxdo", req.LinuxDOMode, req.LinuxDOClientID, req.LinuxDOSecret},
			{"wechat", req.WeChatMode, req.WeChatClientID, req.WeChatSecret},
			{"dingtalk", req.DingTalkMode, req.DingTalkClientID, req.DingTalkSecret},
		} {
			switch config.mode {
			case service.SubsiteSecurityOff, service.SubsiteSecurityInherit:
				if config.mode == service.SubsiteSecurityInherit && inheritedSubsiteOAuthVersion(config.provider) == "" &&
					site.OAuthMode(config.provider) != service.SubsiteSecurityInherit {
					return model.ErrSubsiteConflict
				}
				oauthChanged = oauthChanged || config.mode != service.SubsiteOAuthMode(site.OAuthMode(config.provider))
				updates[config.provider+"_mode"], updates[config.provider+"_client_id"], updates[config.provider+"_client_secret"] = config.mode, "", ""
			case service.SubsiteSecurityCustom:
				if config.provider == "oidc" {
					if _, enabled := oauth.TrustedSubsiteOIDC(); !enabled {
						return model.ErrSubsiteConflict
					}
				}
				clientID, newSecret := strings.TrimSpace(config.clientID), strings.TrimSpace(config.secret)
				oldID, secret := site.OAuthClient(config.provider)
				if clientID == "" || (newSecret == "" && (secret == "" || clientID != oldID)) {
					return model.ErrSubsiteInvalid
				}
				if newSecret != "" {
					var err error
					secret, err = service.SealSubsiteSecret(id, config.provider, newSecret)
					if err != nil {
						return err
					}
				}
				oauthChanged = oauthChanged || config.mode != site.OAuthMode(config.provider) || clientID != oldID || newSecret != ""
				updates[config.provider+"_mode"], updates[config.provider+"_client_id"], updates[config.provider+"_client_secret"] = config.mode, clientID, secret
			}
		}
		if oauthChanged {
			updates["oauth_revision"] = site.OAuthRevision + 1
		}
		if req.MailMode == service.SubsiteSecurityCustom {
			host, ok := model.NormalizeSubsiteHost(req.MailHost)
			address, addressErr := mail.ParseAddress(req.MailAddress)
			account := strings.TrimSpace(req.MailAccount)
			password := site.MailPassword
			if !ok || (req.MailPort != 465 && req.MailPort != 587) ||
				addressErr != nil || address.Address != req.MailAddress || account == "" || strings.ContainsAny(account, "\r\n\x00") ||
				(req.MailPassword == "" && (password == "" || host != site.MailHost || req.MailPort != site.MailPort || account != site.MailAccount)) {
				return model.ErrSubsiteInvalid
			}
			if req.MailPassword != "" {
				var err error
				password, err = service.SealSubsiteSecret(id, "smtp", req.MailPassword)
				if err != nil {
					return err
				}
			}
			updates["mail_host"], updates["mail_port"], updates["mail_address"], updates["mail_account"], updates["mail_password"] = host, req.MailPort, address.Address, account, password
		}
		return tx.Model(site).Updates(updates).Error
	})
	subsiteMutationResult(c, err)
}

func applySubsiteCaptchaUpdate(updates map[string]any, site *model.Subsite, req subsiteSecurityRequest) error {
	provider := req.CaptchaProvider
	if provider == "" {
		provider = "turnstile"
	}
	publicID := strings.TrimSpace(req.TurnstileSiteKey)
	appSecret := strings.TrimSpace(req.TurnstileSecret)
	cloudID, cloudKey := strings.TrimSpace(req.CaptchaCloudID), strings.TrimSpace(req.CaptchaCloudKey)
	prefix := strings.TrimSpace(req.CaptchaPrefix)
	if publicID == "" {
		return model.ErrSubsiteInvalid
	}
	sameApp := provider == service.SubsiteCaptchaProvider(site) && publicID == site.TurnstileSiteKey
	switch provider {
	case "tencent":
		appID, err := strconv.ParseUint(publicID, 10, 64)
		if err != nil || appID == 0 {
			return model.ErrSubsiteInvalid
		}
	case "aliyun":
		if !validSubsiteCaptchaName(publicID) || !validSubsiteCaptchaName(prefix) {
			return model.ErrSubsiteInvalid
		}
		updates["captcha_prefix"] = prefix
	}
	if provider != "aliyun" {
		secret := site.TurnstileSecret
		if appSecret == "" && (!sameApp || secret == "") {
			return model.ErrSubsiteInvalid
		}
		if appSecret != "" {
			var err error
			secret, err = service.SealSubsiteSecret(site.ID, provider, appSecret)
			if err != nil {
				return err
			}
		}
		updates["turnstile_secret"] = secret
	}
	if provider != "turnstile" {
		secret := site.CaptchaCloudSecret
		if cloudID == "" || (cloudKey == "" && (!sameApp || cloudID != site.CaptchaCloudID || secret == "")) {
			return model.ErrSubsiteInvalid
		}
		if cloudKey != "" {
			var err error
			secret, err = service.SealSubsiteSecret(site.ID, provider+"_cloud", cloudKey)
			if err != nil {
				return err
			}
		}
		updates["captcha_cloud_id"], updates["captcha_cloud_secret"] = cloudID, secret
	}
	updates["captcha_provider"], updates["turnstile_site_key"] = provider, publicID
	return nil
}

func validSubsiteCaptchaName(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_') {
			return false
		}
	}
	return true
}

func TestSubsiteMail(c *gin.Context) {
	id := subsiteParam(c, "id")
	if id == 0 {
		return
	}
	var site model.Subsite
	actor := c.GetInt("id")
	err := model.MutateSubsite(c.Request.Context(), id, actor, true, "mail_test", id, func(_ *gorm.DB, current *model.Subsite) error {
		site = *current
		return nil
	})
	if err != nil {
		subsiteError(c, err)
		return
	}
	user, err := model.GetUserById(actor, false)
	if err != nil {
		subsiteError(c, err)
		return
	}
	email, err := service.ValidateAccountEmail(user.Email)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Bind a valid email address to your account before sending a test email."))
		return
	}
	if err := service.SendSubsiteEmail(c.Request.Context(), &site, "分站邮件测试", email, "<p>分站邮件发送配置已通过本次测试。</p>"); err != nil {
		var message *common.Message
		if !errors.As(err, &message) {
			message = common.NewMessage("Could not send the test email using the platform email settings.")
		}
		common.ApiErrorStatus(c, http.StatusUnprocessableEntity, message)
		return
	}
	subsiteMutationResult(c, nil)
}
