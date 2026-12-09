package controller

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/semaphore"
)

func TestStatus(c *gin.Context) {
	err := model.PingDB()
	if err != nil {
		writeAccountStatusError(c, http.StatusServiceUnavailable, "Database connection failed")
		return
	}
	// 获取HTTP统计信息
	httpStats := middleware.GetStats()
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"message":    "Server is running",
		"http_stats": httpStats,
	})
	return
}

func GetStatus(c *gin.Context) {

	cs := console_setting.GetConsoleSetting()
	passkeySetting := system_setting.PasskeySettingsSnapshot()
	site := middleware.CurrentSubsite(c)
	registration := getPasswordRegistrationSettings(site)
	var subsiteRewards *model.SubsiteRewardPolicy
	subsiteBotAvailable := false
	if site != nil && middleware.SubsiteCommerceAvailable(c) {
		if policy, err := model.GetSubsiteRewardPolicy(site.ID); err == nil {
			subsiteRewards = policy
			if policy.TelegramNotifications || policy.TelegramTrial.Enabled {
				bot, err := model.GetTelegramBotConfig()
				subsiteBotAvailable = err == nil && bot.Enabled && bot.BotID > 0
			}
		}
	}
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()

	legalSetting := system_setting.GetLegalSettings()

	data := gin.H{
		"version":                     common.Version,
		"start_time":                  common.StartTime,
		"email_verification":          registration.requireEmail,
		"github_oauth":                common.GitHubOAuthEnabled,
		"github_client_id":            common.GitHubClientId,
		"discord_oauth":               system_setting.GetDiscordSettings().Enabled,
		"discord_client_id":           system_setting.GetDiscordSettings().ClientId,
		"linuxdo_oauth":               common.LinuxDOOAuthEnabled,
		"linuxdo_client_id":           common.LinuxDOClientId,
		"linuxdo_minimum_trust_level": common.LinuxDOMinimumTrustLevel,
		"telegram_oauth":              common.TelegramOAuthEnabled,
		"telegram_oauth_configured":   oauth.TelegramConfigurationError() == nil,
		"telegram_bot_name":           common.TelegramBotName,
		"theme":                       "default",
		"system_name":                 common.SystemName,
		"logo":                        common.Logo,
		"footer_html":                 common.Footer,
		"wechat_qrcode":               common.WeChatAccountQRCodeImageURL,
		"wechat_login":                common.WeChatAuthEnabled,
		"server_address":              system_setting.ServerAddress,
		"turnstile_check":             common.TurnstileCheckEnabled,
		"turnstile_site_key":          common.TurnstileSiteKey,
		"quota_per_unit":              common.QuotaPerUnit,
		// 兼容旧前端：保留 display_in_currency，同时提供新的 quota_display_type
		"display_in_currency":           operation_setting.IsCurrencyDisplay(),
		"quota_display_type":            operation_setting.GetQuotaDisplayType(),
		"custom_currency_symbol":        operation_setting.GetGeneralSetting().CustomCurrencySymbol,
		"custom_currency_exchange_rate": operation_setting.GetGeneralSetting().CustomCurrencyExchangeRate,
		"enable_batch_update":           common.BatchUpdateEnabled,
		"enable_drawing":                common.DrawingEnabled,
		"enable_task":                   common.TaskEnabled,
		"enable_data_export":            common.DataExportEnabled,
		"data_export_default_time":      common.DataExportDefaultTime,
		"default_collapse_sidebar":      common.DefaultCollapseSidebar,
		"mj_notify_enabled":             setting.MjNotifyEnabled,
		"chats":                         setting.Chats,
		"demo_site_enabled":             operation_setting.DemoSiteEnabled,
		"self_use_mode_enabled":         operation_setting.SelfUseModeEnabled,
		"register_enabled":              registration.registerEnabled,
		"password_login_enabled":        common.PasswordLoginEnabled,
		"password_register_enabled":     registration.passwordEnabled,
		"default_use_auto_group":        setting.DefaultUseAutoGroup,

		"password_login_encryption_enabled": common.PasswordLoginEncryptionEnabled,

		"usd_exchange_rate": operation_setting.USDExchangeRate,
		"price":             operation_setting.Price,
		"stripe_unit_price": setting.StripeUnitPrice,

		// 面板启用开关
		"api_info_enabled":      cs.ApiInfoEnabled,
		"uptime_kuma_enabled":   cs.UptimeKumaEnabled,
		"announcements_enabled": cs.AnnouncementsEnabled,
		"faq_enabled":           cs.FAQEnabled,

		// 模块管理配置
		"HeaderNavModules":    common.OptionMap["HeaderNavModules"],
		"SidebarModulesAdmin": common.OptionMap["SidebarModulesAdmin"],

		"oidc_enabled":                system_setting.GetOIDCSettings().Enabled,
		"oidc_client_id":              system_setting.GetOIDCSettings().ClientId,
		"oidc_authorization_endpoint": system_setting.GetOIDCSettings().AuthorizationEndpoint,
		"oidc_display_name":           system_setting.GetOIDCSettings().GetEffectiveDisplayName(),
		"passkey_login":               passkeySetting.Enabled,
		"passkey_display_name":        passkeySetting.RPDisplayName,
		"passkey_rp_id":               passkeySetting.EffectiveRPID(),
		"passkey_rp_ids":              passkeySetting.RelyingPartyIDs(),
		"passkey_allow_insecure":      passkeySetting.AllowInsecureOrigin,
		"passkey_user_verification":   passkeySetting.UserVerification,
		"passkey_attachment":          passkeySetting.AttachmentPreference,
		"setup":                       site != nil || constant.Setup,
		"user_agreement_enabled":      legalSetting.UserAgreement != "",
		"privacy_policy_enabled":      legalSetting.PrivacyPolicy != "",
		"checkin_enabled":             operation_setting.GetCheckinSetting().Enabled,
		"invoice_enabled":             invoiceApplicationsEnabled(c),
		// The API keys page shows the intelligence test entry when this is on.
		"intelligence_user_test_enabled": operation_setting.GetIntelligenceCheckSetting().UserTestEnabled,
		"log_export_enabled":             operation_setting.GetLogSetting().UserExportEnabled,
		"public_key_usage_enabled":       operation_setting.GetLogSetting().PublicKeyUsageEnabled,
		"log_cache_hit_rate_enabled":     operation_setting.GetLogSetting().CacheHitRateEnabled,
		"log_max_range_days":             operation_setting.GetLogSetting().MaxRangeDays,
		"quota_remind_enabled":           common.QuotaRemindEnabled,
		"quota_remind_threshold":         common.QuotaRemindThreshold,
	}

	// 根据启用状态注入可选内容
	if cs.ApiInfoEnabled {
		data["api_info"] = console_setting.GetApiInfo()
	}
	if cs.AnnouncementsEnabled {
		data["announcements"] = console_setting.GetAnnouncements()
	}
	if cs.FAQEnabled {
		data["faq"] = console_setting.GetFAQ()
	}

	// Add enabled custom OAuth providers
	customProviders := oauth.GetEnabledCustomProviders()
	if len(customProviders) > 0 {
		type CustomOAuthInfo struct {
			Id                    int    `json:"id"`
			Name                  string `json:"name"`
			Slug                  string `json:"slug"`
			Icon                  string `json:"icon"`
			ClientId              string `json:"client_id"`
			AuthorizationEndpoint string `json:"authorization_endpoint"`
			Scopes                string `json:"scopes"`
		}
		providersInfo := make([]CustomOAuthInfo, 0, len(customProviders))
		for _, p := range customProviders {
			config := p.GetConfig()
			providersInfo = append(providersInfo, CustomOAuthInfo{
				Id:                    config.Id,
				Name:                  config.Name,
				Slug:                  config.Slug,
				Icon:                  config.Icon,
				ClientId:              config.ClientId,
				AuthorizationEndpoint: config.AuthorizationEndpoint,
				Scopes:                config.Scopes,
			})
		}
		data["custom_oauth_providers"] = providersInfo
	}

	if site != nil {
		request, _ := model.GetSubsiteRequest(c.Request.Context())
		c.Header("Cache-Control", "no-store")
		data["subsite_id"] = site.ID
		data["subsite_status"] = site.Status
		data["subsite_commerce_enabled"] = middleware.SubsiteCommerceAvailable(c)
		data["intelligence_user_test_enabled"] = false
		data["subsite_referrals_enabled"] = subsiteRewards != nil && subsiteRewards.ReferralsEnabled(site)
		data["system_name"] = site.Name
		data["subsite_tagline"] = site.Tagline
		data["logo"] = site.LogoURL
		data["footer_html"] = html.EscapeString(site.Footer)
		data["server_address"] = "https://" + request.Host
		if site.PrimaryDomainID > 0 {
			if domain, err := model.PreferredSubsiteDomain(model.DB.WithContext(c.Request.Context()), site); err == nil {
				data["server_address"] = "https://" + domain.Host
			}
		}
		data["turnstile_check"], data["turnstile_site_key"] = service.SubsiteTurnstileSettings(site)
		data["captcha_provider"] = service.SubsiteCaptchaProvider(site)
		data["captcha_prefix"] = site.CaptchaPrefix
		for _, key := range []string{"github_oauth", "discord_oauth", "linuxdo_oauth", "telegram_oauth", "wechat_login", "oidc_enabled", "passkey_login", "checkin_enabled"} {
			data[key] = false
		}
		data["github_oauth"] = subsiteOAuthAvailable(site, "github")
		data["google_oauth"] = subsiteOAuthAvailable(site, "google")
		data["oidc_enabled"] = subsiteOAuthAvailable(site, "oidc")
		data["linuxdo_oauth"] = subsiteOAuthAvailable(site, "linuxdo")
		data["wechat_oauth"] = subsiteOAuthAvailable(site, "wechat")
		data["dingtalk_oauth"] = subsiteOAuthAvailable(site, "dingtalk")
		data["oauth_register_enabled"] = registration.registerEnabled && (data["github_oauth"] == true || data["google_oauth"] == true ||
			data["oidc_enabled"] == true || data["linuxdo_oauth"] == true || data["wechat_oauth"] == true || data["dingtalk_oauth"] == true)
		if subsiteRewards != nil {
			data["checkin_enabled"] = middleware.SubsiteCommerceAvailable(c) && subsiteRewards.Checkin.Enabled
			if subsiteBotAvailable {
				if server, err := url.Parse(system_setting.ServerAddress); err == nil && server.Scheme == "https" &&
					server.User == nil && (server.Path == "" || server.Path == "/") && server.RawQuery == "" && server.Fragment == "" &&
					(server.Port() == "" || server.Port() == "443") && middleware.IsSubsiteMainHost(server.Hostname()) {
					data["subsite_telegram_security_url"] = "https://" + server.Host + "/security"
					data["subsite_telegram_trial_enabled"] = subsiteRewards.TelegramTrial.Enabled
				}
			}
		}
		data["public_key_usage_enabled"] = middleware.SubsiteCommerceAvailable(c) && operation_setting.GetLogSetting().PublicKeyUsageEnabled
		data["github_client_id"] = site.GitHubClientID
		for _, key := range []string{"discord_client_id", "linuxdo_client_id", "telegram_oauth_configured", "telegram_bot_name", "wechat_qrcode", "oidc_client_id", "oidc_authorization_endpoint", "oidc_display_name", "passkey_rp_id", "passkey_rp_ids", "chats", "faq"} {
			delete(data, key)
		}
		delete(data, "custom_oauth_providers")
		delete(data, "api_info")
		delete(data, "announcements")
		data["HeaderNavModules"] = subsiteHeaderNavModules(common.OptionMap["HeaderNavModules"])
		data["register_enabled"] = registration.passwordEnabled
	} else {
		data["docs_link"] = operation_setting.GetGeneralSetting().DocsLink
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
	return
}

// 分站隐藏文档和供货商申请入口，并保留其余导航模块的配置。
func subsiteHeaderNavModules(raw string) string {
	const fallback = `{"docs":false,"partner":{"enabled":false,"requireAuth":true}}`
	var modules map[string]common.RawMessage
	if err := common.UnmarshalJsonStr(raw, &modules); err != nil || modules == nil {
		return fallback
	}
	modules["docs"] = common.RawMessage("false")
	modules["partner"] = common.RawMessage(`{"enabled":false,"requireAuth":true}`)
	result, err := common.Marshal(modules)
	if err != nil {
		return fallback
	}
	return string(result)
}

func GetNotice(c *gin.Context) {
	serveMainSiteContent(c, "Notice")
}

// 旧版通知和自定义首页都属于主站，分站公告由 /api/announcements 按站点分发。
func serveMainSiteContent(c *gin.Context, option string) {
	if middleware.CurrentSubsite(c) != nil {
		c.Header("Cache-Control", "no-store")
		common.ApiSuccess(c, "")
		return
	}
	common.OptionMapRWMutex.RLock()
	content := common.OptionMap[option]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, content)
}

func GetAbout(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	about := common.OptionMap["About"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, about)
}

func GetContact(c *gin.Context) {
	if site := middleware.CurrentSubsite(c); site != nil {
		c.Header("Cache-Control", "no-store")
		common.ApiSuccess(c, html.EscapeString(site.Contact))
		return
	}
	common.OptionMapRWMutex.RLock()
	contact := common.OptionMap["Contact"]
	common.OptionMapRWMutex.RUnlock()
	serveRevalidatedJSON(c, contact)
}

func GetUserAgreement(c *gin.Context) {
	serveRevalidatedJSON(c, system_setting.GetLegalSettings().UserAgreement)
}

func GetPrivacyPolicy(c *gin.Context) {
	serveRevalidatedJSON(c, system_setting.GetLegalSettings().PrivacyPolicy)
}

func GetMidjourney(c *gin.Context) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    common.OptionMap["Midjourney"],
	})
	return
}

func GetHomePageContent(c *gin.Context) {
	serveMainSiteContent(c, "HomePageContent")
}

// Limit anonymous email work independently of the per-IP request limits.
const maxAccountEmails = 32

var accountEmailSlots = semaphore.NewWeighted(maxAccountEmails)

// WaitForAccountEmails drains accepted work after HTTP shutdown, before the DB closes.
func WaitForAccountEmails(ctx context.Context) error {
	if err := accountEmailSlots.Acquire(ctx, maxAccountEmails); err != nil {
		return err
	}
	accountEmailSlots.Release(maxAccountEmails)
	return nil
}

// Keep both the account lookup and provider latency out of the HTTP response.
// Never pass a pooled Gin context or the original request to the worker.
func dispatchAccountEmail(c *gin.Context, email, successMessage string, deliver func(ctx context.Context, email, lang, requestID string)) {
	lang, requestID := i18n.StatedLang(c), c.GetString(common.RequestIdKey)
	ctx := context.Background()
	if request, ok := model.GetSubsiteRequest(c.Request.Context()); ok {
		ctx = model.WithSubsiteRequest(ctx, request)
	}
	if !accountEmailSlots.TryAcquire(1) {
		common.ApiErrorStatus(c, http.StatusServiceUnavailable, common.NewMessage("Please try again later."))
		return
	}
	go func() {
		defer accountEmailSlots.Release(1)
		defer func() {
			if recover() != nil {
				common.SysError(common.LogText("Account email worker panicked (request %s)", requestID))
			}
		}()
		deliver(ctx, email, lang, requestID)
	}()
	if successMessage != "" {
		common.ApiSuccessT(c, successMessage, nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

func SendEmailVerification(c *gin.Context) {
	setAuthNoStore(c)
	c.Header("Referrer-Policy", "no-referrer")
	requireEmail, err := passwordRegistrationPolicy(middleware.CurrentSubsite(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !requireEmail {
		common.ApiErrorT(c, "Email verification for registration is disabled")
		return
	}
	email, err := service.ValidateAccountEmail(c.Query("email"))
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	dispatchAccountEmail(c, email, "", deliverRegistrationEmail)
}

func deliverRegistrationEmail(ctx context.Context, email, lang, requestID string) {
	count, err := model.CountUsersByEmail(email)
	if err != nil {
		common.SysError(common.LogText("Registration email lookup failed (request %s)", requestID))
		return
	}
	if count > 0 {
		return
	}
	request, _ := model.GetSubsiteRequest(ctx)
	if requireEmail, err := passwordRegistrationPolicy(request.Site); err != nil || !requireEmail {
		return
	}
	code := common.GenerateVerificationCode(6)
	mailKey := model.SubsiteVerificationKey(ctx, email)
	common.RegisterVerificationCodeWithKey(mailKey, code, common.EmailVerificationPurpose)
	if err := sendAccountEmailVerification(ctx, request.Site, lang, email, code); err != nil {
		common.ConsumeCodeWithKey(mailKey, code, common.EmailVerificationPurpose)
		common.SysError(common.LogText("Registration email delivery failed (request %s, error %T)", requestID, err))
	}
}

func deliverAccountEmailVerification(c *gin.Context, email, code string) error {
	return sendAccountEmailVerification(c.Request.Context(), middleware.CurrentSubsite(c), i18n.StatedLang(c), email, code)
}

func sendAccountEmailVerification(ctx context.Context, site *model.Subsite, lang, email, code string) error {
	common.OptionMapRWMutex.RLock()
	name := common.SystemName
	common.OptionMapRWMutex.RUnlock()
	senderName := ""
	if site != nil {
		senderName = site.Name
		name = site.Name
	}
	subject := i18n.Translate(lang, i18n.MsgEmailVerificationSubject, map[string]any{"SystemName": name})
	content := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p>",
		i18n.Translate(lang, i18n.MsgEmailVerificationGreeting, map[string]any{"SystemName": html.EscapeString(name)}),
		i18n.Translate(lang, i18n.MsgEmailVerificationCode, map[string]any{"Code": code}),
		i18n.Translate(lang, i18n.MsgEmailVerificationValidity, map[string]any{"Minutes": common.VerificationValidMinutes}))
	return common.SendEmailWithSenderName(ctx, subject, email, content, senderName)
}

func SendPasswordResetEmail(c *gin.Context) {
	setAuthNoStore(c)
	if !requirePasswordLogin(c) {
		return
	}
	email := model.NormalizeEmail(c.Query("email"))
	if err := common.Validate.Var(email, "required,email"); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	successMessage := ""
	if middleware.CurrentSubsite(c).PasswordResetRequiresTwoFA() {
		successMessage = "If your account has two-factor authentication, check your inbox. Otherwise, contact support to recover your account."
	}
	dispatchAccountEmail(c, email, successMessage, deliverPasswordResetRequest)
}

func deliverPasswordResetRequest(ctx context.Context, email, lang, requestID string) {
	user, err := model.GetUniqueUserByEmail(email)
	if err != nil {
		if !errors.Is(err, model.ErrEmailNotFound) {
			common.SysError(common.LogText("Password reset email lookup failed (request %s)", requestID))
		}
		return
	}
	storedEmail := model.NormalizeEmail(user.Email)
	request, _ := model.GetSubsiteRequest(ctx)
	if storedEmail == "" || storedEmail != email ||
		(request.Site != nil && (request.Site.ID != user.HomeSiteID || (!request.Site.PasswordResetRequiresTwoFA() && !service.SubsiteAuthMailAvailable(request.Site)))) {
		return
	}
	common.OptionMapRWMutex.RLock()
	enabled, serverAddress := common.PasswordLoginEnabled, system_setting.ServerAddress
	common.OptionMapRWMutex.RUnlock()
	if !enabled {
		return
	}
	var code string
	if request.Host != "" {
		serverAddress = "https://" + request.Host
		code, err = model.CreateSubsitePasswordReset(ctx, user)
		if err != nil {
			return
		}
	} else {
		code = common.GenerateVerificationCode(0)
		common.RegisterVerificationCodeWithKey(storedEmail, code, common.PasswordResetPurpose)
	}
	link := passwordResetLink(request.Site, serverAddress, storedEmail, code)
	if err := sendAccountRecoveryEmail(ctx, request.Site, lang, user, link, common.VerificationValidMinutes); err != nil {
		if request.Host != "" {
			model.CancelSubsitePasswordReset(ctx, code)
		} else {
			common.ConsumeCodeWithKey(storedEmail, code, common.PasswordResetPurpose)
		}
		common.SysError(common.LogText("Password reset email delivery failed (request %s, error %T)", requestID, err))
	}
}

func passwordResetLink(site *model.Subsite, serverAddress, email, token string) string {
	link := fmt.Sprintf("%s/user/reset?email=%s&token=%s", serverAddress, url.QueryEscape(email), url.QueryEscape(token))
	if site.PasswordResetRequiresTwoFA() {
		link += "&two_factor=1"
	}
	return link
}

func deliverPasswordResetEmail(c *gin.Context, site *model.Subsite, user *model.User, serverAddress, token string) error {
	link := passwordResetLink(site, serverAddress, model.NormalizeEmail(user.Email), token)
	return deliverAccountRecoveryEmail(c, site, user, link, common.VerificationValidMinutes)
}

func deliverAccountRecoveryEmail(c *gin.Context, site *model.Subsite, user *model.User, link string, minutes int) error {
	return sendAccountRecoveryEmail(c.Request.Context(), site, i18n.StatedLang(c), user, link, minutes)
}

func sendAccountRecoveryEmail(ctx context.Context, site *model.Subsite, lang string, user *model.User, link string, minutes int) error {
	common.OptionMapRWMutex.RLock()
	siteName := common.SystemName
	common.OptionMapRWMutex.RUnlock()
	if site != nil {
		siteName = site.Name
	}
	if preferred := user.GetSetting().Language; preferred != "" {
		lang = preferred
	}
	subject := i18n.Translate(lang, i18n.MsgEmailPasswordResetSubject, map[string]any{"SystemName": siteName})
	systemName := map[string]any{"SystemName": html.EscapeString(siteName)}
	linkParams := map[string]any{"Link": html.EscapeString(link)}
	content := fmt.Sprintf("<p>%s</p><p>%s</p><p>%s</p><p>%s</p>",
		i18n.Translate(lang, i18n.MsgEmailPasswordResetGreeting, systemName),
		i18n.Translate(lang, i18n.MsgEmailPasswordResetLink, linkParams),
		i18n.Translate(lang, i18n.MsgEmailPasswordResetLinkFallback, linkParams),
		i18n.Translate(lang, i18n.MsgEmailPasswordResetValidity, map[string]any{"Minutes": minutes}))
	return service.SendSubsiteEmail(ctx, site, subject, strings.TrimSpace(user.Email), content)
}

type PasswordResetRequest struct {
	Email         string `json:"email"`
	Token         string `json:"token"`
	RecoveryCode  string `json:"recovery_code"`
	TwoFactorCode string `json:"two_factor_code"`
}

func ResetPassword(c *gin.Context) {
	setAuthNoStore(c)
	if !requirePasswordLogin(c) {
		return
	}
	var req PasswordResetRequest
	err := common.DecodeJson(c.Request.Body, &req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	req.Email = model.NormalizeEmail(req.Email)
	if req.RecoveryCode != "" {
		if req.Email != "" || req.Token != "" || req.TwoFactorCode != "" {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		password := common.GenerateVerificationCode(24)
		if err := model.ResetSubsitePasswordByRecovery(c.Request.Context(), req.RecoveryCode, password); err != nil {
			common.ApiErrorT(c, "Password reset link is invalid or has expired")
			return
		}
		common.ApiSuccess(c, password)
		return
	}
	if req.Email == "" || req.Token == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if middleware.SubsiteBoundaryEnabled(c) {
		password := common.GenerateVerificationCode(24)
		err := model.ResetSubsitePassword(c.Request.Context(), req.Email, req.Token, password, func(userID int) error {
			if strings.TrimSpace(req.TwoFactorCode) == "" {
				return model.ErrSubsitePasswordResetRequiresTwoFA
			}
			twoFA, err := model.GetTwoFAByUserId(userID)
			if err != nil {
				return err
			}
			return service.VerifyTwoFactorCode(twoFA, req.TwoFactorCode)
		})
		if errors.Is(err, service.ErrVerificationFailed) || errors.Is(err, service.ErrVerificationLocked) ||
			errors.Is(err, model.ErrSubsitePasswordResetRequiresTwoFA) || errors.Is(err, model.ErrTwoFANotEnabled) {
			common.ApiErrorT(c, "Verification failed")
			return
		}
		if err != nil {
			common.ApiErrorT(c, "Password reset link is invalid or has expired")
			return
		}
		common.ApiSuccess(c, password)
		return
	}
	if !common.ConsumeCodeWithKey(model.SubsiteVerificationKey(c.Request.Context(), req.Email), req.Token, common.PasswordResetPurpose) {
		common.ApiErrorT(c, "Password reset link is invalid or has expired")
		return
	}
	password := common.GenerateVerificationCode(12)
	err = model.ResetUserPasswordByEmail(req.Email, password)
	if err != nil {
		if errors.Is(err, model.ErrEmailNotFound) || errors.Is(err, model.ErrEmailAmbiguous) {
			common.ApiErrorT(c, "Password reset link is invalid or has expired")
			return
		}
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    password,
	})
	return
}
