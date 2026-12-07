package controller

import (
	"context"
	"encoding/base64"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"gorm.io/gorm"
)

func TestSubsiteAuthenticationBoundary(t *testing.T) {
	for _, database := range []struct {
		name, env string
		typ       common.DatabaseType
	}{
		{"sqlite", "", common.DatabaseTypeSQLite},
		{"mysql", "AUDIT_MYSQL_DSN", common.DatabaseTypeMySQL},
		{"postgres", "AUDIT_POSTGRES_DSN", common.DatabaseTypePostgreSQL},
	} {
		t.Run(database.name, func(t *testing.T) {
			dsn := os.Getenv(database.env)
			if database.env != "" && dsn == "" {
				t.Skip(database.env + " is not configured")
			}
			verifySubsiteAuthenticationBoundary(t, database.name, dsn, database.typ)
		})
	}
}

func verifySubsiteAuthenticationBoundary(t *testing.T, database, dsn string, databaseType common.DatabaseType) {
	t.Helper()
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMainType, previousLogType := common.MainDatabaseType(), common.LogDatabaseType()
	previousRedis, previousSecure := common.RedisEnabled, common.SessionCookieSecure
	previousRegister, previousPasswordRegister := common.RegisterEnabled, common.PasswordRegisterEnabled
	previousVerification, previousPasswordLogin := common.EmailVerificationEnabled, common.PasswordLoginEnabled
	previousTurnstile := common.TurnstileCheckEnabled
	previousEncrypted, previousSecret := common.PasswordLoginEncryptionEnabled, common.SessionSecret
	previousSMTPServer, previousSMTPFrom := common.SMTPServer, common.SMTPFrom
	previousBonus := common.QuotaForNewUser
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMainType, previousLogType)
		common.RedisEnabled, common.SessionCookieSecure = previousRedis, previousSecure
		common.RegisterEnabled, common.PasswordRegisterEnabled = previousRegister, previousPasswordRegister
		common.EmailVerificationEnabled, common.PasswordLoginEnabled = previousVerification, previousPasswordLogin
		common.TurnstileCheckEnabled = previousTurnstile
		common.PasswordLoginEncryptionEnabled, common.SessionSecret = previousEncrypted, previousSecret
		common.SMTPServer, common.SMTPFrom = previousSMTPServer, previousSMTPFrom
		common.QuotaForNewUser = previousBonus
	})
	t.Setenv("SUBSITE_MAIN_HOSTS", "main.example.com,api.example.com")
	t.Setenv("SUBSITE_COMMERCE_ENABLED", "false")
	var db *gorm.DB
	if databaseType == common.DatabaseTypeSQLite {
		var err error
		db, err = gorm.Open(sqlite.Open(t.TempDir()+"/auth.db?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)"), &gorm.Config{})
		require.NoError(t, err)
		connection, err := db.DB()
		require.NoError(t, err)
		t.Cleanup(func() { _ = connection.Close() })
	} else {
		db, _ = newAuditTestDatabase(t, database, dsn)
	}
	common.SetDatabaseTypes(databaseType, databaseType)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserIDReservation{}, &model.UserSession{}, &model.AuthFlow{}, &model.Subsite{}, &model.SubsiteDomain{}, &model.SubsiteAudit{}, &model.SubsiteNotice{}, &model.SubsiteOAuthIdentity{}, &model.SubsiteTakeover{}, &model.SubsiteWallet{}, &model.TwoFA{}, &model.PasskeyCredential{}, &model.Log{}, &model.AuditLog{}, &model.Token{}, &model.SubsiteRewardPolicy{}, &model.SubsiteInvitationRebate{}, &model.SubsiteCommissionEntry{}))
	model.DB, model.LOG_DB = db, db
	common.RedisEnabled, common.SessionCookieSecure = false, true
	common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled, common.PasswordLoginEnabled = true, true, true, true
	common.PasswordLoginEncryptionEnabled = false
	common.TurnstileCheckEnabled = false
	common.SessionSecret = "subsite-authentication-test-secret"
	common.SMTPServer, common.SMTPFrom, common.QuotaForNewUser = "smtp.example.com", "sender@example.com", 9000

	site := &model.Subsite{OwnerID: 12, Slug: "site", Name: "Site", Status: model.SubsiteActive, GitHubMode: "custom", GitHubClientID: "test-github-id", GitHubClientSecret: "site-specific-settings-version", GoogleMode: "custom", GoogleClientID: "test-google-id", GoogleClientSecret: "site-specific-google-version"}
	site.LinuxDOMode, site.LinuxDOClientID, site.LinuxDOClientSecret = "custom", "test-linuxdo-id", "site-specific-linuxdo-version"
	require.NoError(t, db.Create(site).Error)
	domain := &model.SubsiteDomain{SiteID: site.ID, Host: "site.example.com", Status: model.SubsiteActive, TXTValue: "newapi-domain-proof"}
	require.NoError(t, db.Create(domain).Error)
	require.NoError(t, db.Create(&model.SubsiteDomain{SiteID: site.ID, Host: "alias.example.com", Status: model.SubsiteActive}).Error)
	require.NoError(t, db.Create(&model.SubsiteDomain{SiteID: site.ID, Host: "disabled.example.com", Status: model.SubsiteSuspended}).Error)
	boundary, err := middleware.SubsiteBoundaryFromEnvironment()
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(boundary)
	router.GET("/api/status", GetStatus)
	router.GET("/api/setup", GetSetup)
	router.POST("/api/setup", PostSetup)
	router.GET("/api/notice", GetNotice)
	router.GET("/api/home_page_content", GetHomePageContent)
	router.GET("/api/verification", middleware.TurnstileCheck(), SendEmailVerification)
	router.GET("/api/reset_password", SendPasswordResetEmail)
	router.POST("/api/user/register", Register)
	router.POST("/api/user/login", Login)
	router.POST("/api/user/auth/refresh", RefreshAuth)
	router.POST("/api/user/reset", ResetPassword)
	router.POST("/api/oauth/state", GenerateOAuthCode)
	router.POST("/api/oauth/subsite/enrollment/complete", CompleteSubsiteOAuthEnrollment)
	router.GET("/api/oauth/subsite/start/:provider", StartInheritedSubsiteOAuth)
	router.GET("/api/oauth/subsite/callback/:provider", FinishInheritedSubsiteOAuth)
	router.GET("/api/oauth/wechat", WeChatAuth)
	router.GET("/api/oauth/:provider", HandleOAuth)
	router.GET("/api/user/self", middleware.UserAuth(), GetSelf)
	router.PUT("/api/user/setting", middleware.UserAuth(), UpdateUserSetting)
	router.GET("/api/audit/self", middleware.UserAuth(), GetAuditLogs)
	router.GET("/api/audit", middleware.AdminAuth(), GetAuditLogs)
	router.GET("/api/user/access_tokens/scopes", middleware.UserAuth(), GetAccessTokenScopes)
	router.GET("/api/user/self/subsite-referrals", middleware.UserAuth(), GetMySubsiteReferral)
	router.GET("/api/user/self/subsite-referrals/records", middleware.UserAuth(), ListMySubsiteReferralRecords)
	router.GET("/api/log/self", middleware.UserAuth(), GetUserLogs)
	router.GET("/api/log/self/export", middleware.UserAuth(), ExportUserLogs)
	router.GET("/api/log/self/stat", middleware.UserAuth(), GetLogsSelfStat)
	router.GET("/api/subscription/self", middleware.UserAuth(), GetSubscriptionSelf)
	router.GET("/api/user/topup/self", middleware.UserAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.POST("/api/user/pay", middleware.UserAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/api/group-health", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/api/rankings", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.NoRoute(func(c *gin.Context) {
		switch c.Request.URL.Path {
		case "/security/", "/referral/", "/wallet/", "/invoice/", "/usage-logs/audit/", "/usage-logs/common/", "/usage-logs/task/",
			"/dashboard/overview/", "/keys/", "/health/", "/channel-status/", "/rankings/", "/console/token", "/register/":
			c.Status(http.StatusOK)
		default:
			c.Status(http.StatusNotFound)
		}
	})
	request := func(method, host, path, body, bearer string, options func(*http.Request)) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://"+host+path, strings.NewReader(body))
		req.Header.Set("Origin", "https://"+host)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if options != nil {
			options(req)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	assert.Equal(t, http.StatusNotFound, request(http.MethodGet, "unknown.example.com", "/api/status", "", "", func(req *http.Request) {
		req.Header.Set("X-Forwarded-Host", "main.example.com")
	}).Code)
	assert.Equal(t, http.StatusNotFound, request(http.MethodGet, "disabled.example.com", "/api/status", "", "", nil).Code)
	assert.Equal(t, http.StatusOK, request(http.MethodGet, "api.example.com", "/api/status", "", "", nil).Code)
	proof := request(http.MethodGet, "site.example.com", "/.well-known/newapi-subsite", "", "", nil)
	assert.Equal(t, http.StatusNoContent, proof.Code)
	assert.Equal(t, "newapi-domain-proof", proof.Header().Get("X-NewAPI-Subsite-Verification"))
	assert.Equal(t, "no-store", proof.Header().Get("Cache-Control"))
	assert.Equal(t, http.StatusNotFound, request(http.MethodGet, "unknown.example.com", "/.well-known/newapi-subsite", "", "", nil).Code)
	t.Run("public page can start without exposing platform content or setup", func(t *testing.T) {
		previousSetup := constant.Setup
		constant.Setup = false
		t.Cleanup(func() { constant.Setup = previousSetup })
		common.OptionMapRWMutex.Lock()
		previousOptions := common.OptionMap
		common.OptionMap = map[string]string{"Notice": "main notice", "HomePageContent": "main homepage"}
		common.OptionMapRWMutex.Unlock()
		t.Cleanup(func() {
			common.OptionMapRWMutex.Lock()
			common.OptionMap = previousOptions
			common.OptionMapRWMutex.Unlock()
		})

		setup := request(http.MethodGet, "site.example.com", "/api/setup?t=1", "", "", nil)
		require.Equal(t, http.StatusOK, setup.Code)
		assert.JSONEq(t, `{"success":true,"data":{"status":true,"root_init":false,"database_type":""}}`, setup.Body.String())
		assert.Equal(t, http.StatusServiceUnavailable, request(http.MethodPost, "site.example.com", "/api/setup", "{}", "", nil).Code)
		for path, value := range map[string]string{"/api/notice": "main notice", "/api/home_page_content": "main homepage"} {
			tenant := request(http.MethodGet, "site.example.com", path, "", "", nil)
			require.Equal(t, http.StatusOK, tenant.Code)
			assert.JSONEq(t, `{"success":true,"message":"","data":""}`, tenant.Body.String())
			assert.Equal(t, "no-store", tenant.Header().Get("Cache-Control"))
			main := request(http.MethodGet, "main.example.com", path, "", "", nil)
			require.Equal(t, http.StatusOK, main.Code)
			var payload publicContentResponse
			require.NoError(t, common.Unmarshal(main.Body.Bytes(), &payload))
			assert.Equal(t, value, payload.Data)
		}
	})
	t.Run("GitHub flow binds browser and exact domain", func(t *testing.T) {
		response := request(http.MethodPost, "site.example.com", "/api/oauth/state", `{"provider":"github","intent":"login"}`, "", nil)
		var result struct {
			Success bool `json:"success"`
			Data    struct {
				State string `json:"flow_token"`
				URL   string `json:"authorization_url"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		require.True(t, result.Success, response.Body.String())
		address, err := url.Parse(result.Data.URL)
		require.NoError(t, err)
		query := address.Query()
		assert.Equal(t, "github.com", address.Host)
		assert.Equal(t, "https://site.example.com/oauth/github", query.Get("redirect_uri"))
		assert.Equal(t, "S256", query.Get("code_challenge_method"))
		challenge, err := base64.RawURLEncoding.DecodeString(query.Get("code_challenge"))
		require.NoError(t, err)
		assert.Len(t, challenge, 32)
		cookies := response.Result().Cookies()
		require.Len(t, cookies, 1)
		assert.True(t, cookies[0].Secure && cookies[0].HttpOnly)
		path := "/api/oauth/github?error=access_denied&state=" + url.QueryEscape(result.Data.State)
		withCookie := func(req *http.Request) { req.AddCookie(cookies[0]) }
		match := model.AuthFlowMatch{Purpose: subsiteOAuthFlowPurpose, Provider: "github", Intent: model.AuthFlowIntentLogin}
		request(http.MethodGet, "alias.example.com", path, "", "", withCookie)
		request(http.MethodGet, "site.example.com", path, "", "", nil)
		_, err = model.GetAuthFlow(result.Data.State, match)
		require.NoError(t, err)
		request(http.MethodGet, "site.example.com", path, "", "", withCookie)
		_, err = model.GetAuthFlow(result.Data.State, match)
		require.ErrorIs(t, err, model.ErrAuthFlowConsumed)
	})
	t.Run("Google includes a nonce and exact callback", func(t *testing.T) {
		response := request(http.MethodPost, "site.example.com", "/api/oauth/state", `{"provider":"google","intent":"login"}`, "", nil)
		var result struct {
			Success bool `json:"success"`
			Data    struct {
				URL string `json:"authorization_url"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		require.True(t, result.Success, response.Body.String())
		address, err := url.Parse(result.Data.URL)
		require.NoError(t, err)
		assert.Equal(t, "accounts.google.com", address.Host)
		assert.Equal(t, "https://site.example.com/oauth/google", address.Query().Get("redirect_uri"))
		assert.NotEmpty(t, address.Query().Get("nonce"))
		assert.Equal(t, "S256", address.Query().Get("code_challenge_method"))
	})

	t.Run("Inherited OAuth uses separate states, verifies both domains and redeems a ticket once", func(t *testing.T) {
		t.Setenv("SUBSITE_OAUTH_CALLBACK_HOST", "main.example.com")
		t.Setenv("SUBSITE_OAUTH_DINGTALK_CLIENT_ID", "platform-app")
		t.Setenv("SUBSITE_OAUTH_DINGTALK_CLIENT_SECRET", "platform-secret")
		require.NoError(t, db.Model(site).Update("dingtalk_mode", "inherit").Error)
		response := request(http.MethodPost, "site.example.com", "/api/oauth/state", `{"provider":"dingtalk","intent":"login"}`, "", nil)
		var started struct {
			Success bool `json:"success"`
			Data    struct {
				State string `json:"flow_token"`
				URL   string `json:"authorization_url"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &started))
		require.True(t, started.Success, response.Body.String())
		subsiteCookies := response.Result().Cookies()
		require.Len(t, subsiteCookies, 1)
		startURL, err := url.Parse(started.Data.URL)
		require.NoError(t, err)
		assert.Equal(t, "main.example.com", startURL.Host)
		assert.Equal(t, http.StatusBadRequest, request(http.MethodGet, "api.example.com", startURL.RequestURI(), "", "", nil).Code)
		bridge := request(http.MethodGet, "main.example.com", startURL.RequestURI(), "", "", nil)
		require.Equal(t, http.StatusFound, bridge.Code)
		require.Len(t, bridge.Result().Cookies(), 1)
		assert.Equal(t, subsiteOAuthBridgeCookie, bridge.Result().Cookies()[0].Name)
		providerURL, err := url.Parse(bridge.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "login.dingtalk.com", providerURL.Host)
		assert.Equal(t, "https://main.example.com/api/oauth/subsite/callback/dingtalk", providerURL.Query().Get("redirect_uri"))
		assert.NotEqual(t, started.Data.State, providerURL.Query().Get("state"))
		assert.Equal(t, http.StatusBadRequest, request(http.MethodGet, "main.example.com", startURL.RequestURI(), "", "", nil).Code)
		var bridgeFlow inheritedSubsiteOAuthFlow
		bridgeMatch := model.AuthFlowMatch{Purpose: model.SubsiteOAuthBridgePurpose, Provider: "dingtalk", Intent: model.AuthFlowIntentLogin}
		record, err := model.GetAuthFlow(providerURL.Query().Get("state"), bridgeMatch)
		require.NoError(t, err)
		require.NoError(t, common.UnmarshalJsonStr(record.Payload, &bridgeFlow))
		path := "/api/oauth/subsite/callback/dingtalk?error=access_denied&state=" + url.QueryEscape(providerURL.Query().Get("state"))
		assert.Equal(t, http.StatusBadRequest, request(http.MethodGet, "main.example.com", path, "", "", nil).Code)
		denied := request(http.MethodGet, "main.example.com", path, "", "", func(req *http.Request) { req.AddCookie(bridge.Result().Cookies()[0]) })
		require.Equal(t, http.StatusFound, denied.Code)
		assert.Contains(t, denied.Header().Get("Location"), "state="+url.QueryEscape(started.Data.State))

		payload, err := common.Marshal(subsiteOAuthHandoff{Flow: bridgeFlow.subsiteOAuthFlow, Identity: oauth.OAuthUser{ProviderUserID: "dingtalk-subject"}, Emails: []string{"dingtalk@example.com"}})
		require.NoError(t, err)
		ticket, err := model.CreateSubsiteOAuthContinuation(db, model.SubsiteOAuthHandoffPurpose, "dingtalk", string(payload), time.Now().Add(time.Minute))
		require.NoError(t, err)
		handoffPath := "/api/oauth/dingtalk?subsite_handoff=" + url.QueryEscape(ticket)
		withCookie := func(req *http.Request) { req.AddCookie(subsiteCookies[0]) }
		assert.NotContains(t, request(http.MethodGet, "alias.example.com", handoffPath, "", "", withCookie).Body.String(), `"success":true`)
		assert.NotContains(t, request(http.MethodGet, "site.example.com", handoffPath, "", "", nil).Body.String(), `"success":true`)
		t.Setenv("SUBSITE_OAUTH_DINGTALK_CLIENT_SECRET", "rotated-platform-secret")
		assert.NotContains(t, request(http.MethodGet, "site.example.com", handoffPath, "", "", withCookie).Body.String(), `"success":true`)
		t.Setenv("SUBSITE_OAUTH_DINGTALK_CLIENT_SECRET", "platform-secret")
		require.Contains(t, request(http.MethodGet, "site.example.com", handoffPath, "", "", withCookie).Body.String(), `"success":true`)
		assert.NotContains(t, request(http.MethodGet, "site.example.com", handoffPath, "", "", withCookie).Body.String(), `"success":true`)
		var enrolled model.User
		require.NoError(t, db.First(&enrolled, "email = ?", "dingtalk@example.com").Error)
		assert.Equal(t, site.ID, enrolled.HomeSiteID)
		staleTicket, err := model.CreateSubsiteOAuthContinuation(db, model.SubsiteOAuthHandoffPurpose, "dingtalk", string(payload), time.Now().Add(time.Minute))
		require.NoError(t, err)
		require.NoError(t, db.Model(site).Updates(map[string]any{"dingtalk_mode": "off", "oauth_revision": 1}).Error)
		require.NoError(t, db.Model(site).Updates(map[string]any{"dingtalk_mode": "inherit", "oauth_revision": 2}).Error)
		stalePath := "/api/oauth/dingtalk?subsite_handoff=" + url.QueryEscape(staleTicket)
		assert.NotContains(t, request(http.MethodGet, "site.example.com", stalePath, "", "", withCookie).Body.String(), `"success":true`)
	})

	t.Run("password signup follows the platform email verification setting", func(t *testing.T) {
		oldEmail, oldCaptcha := common.EmailVerificationEnabled, common.TurnstileCheckEnabled
		t.Cleanup(func() {
			common.EmailVerificationEnabled, common.TurnstileCheckEnabled = oldEmail, oldCaptcha
			require.NoError(t, db.Model(site).Update("mail_mode", "").Error)
		})
		require.NoError(t, db.Model(site).Update("mail_mode", "off").Error)
		const host = "site.example.com"
		const payload = `{"username":"site_no_mail","password":"Passphrase-for-test","email":"unverified@example.com","home_site_id":999}`
		assert.Contains(t, request(http.MethodPost, host, "/api/user/register", payload, "", nil).Body.String(), `"success":false`)
		common.EmailVerificationEnabled = false
		status := request(http.MethodGet, host, "/api/status", "", "", nil)
		require.Equal(t, http.StatusOK, status.Code)
		assert.Contains(t, status.Body.String(), `"register_enabled":true`)
		assert.Contains(t, status.Body.String(), `"password_register_enabled":true`)
		assert.Contains(t, status.Body.String(), `"email_verification":false`)
		// 邮箱验证关闭时，发码请求可直接结束。传入无效地址也不应进入邮件处理。
		assert.Contains(t, request(http.MethodGet, host, "/api/verification?email=invalid", "", "", nil).Body.String(), `"success":true`)
		common.TurnstileCheckEnabled = true
		assert.Contains(t, request(http.MethodPost, host, "/api/user/register", payload, "", nil).Body.String(), "Turnstile token is empty")
		common.TurnstileCheckEnabled = false
		require.Contains(t, request(http.MethodPost, host, "/api/user/register", payload, "", nil).Body.String(), `"success":true`)
		var account model.User
		require.NoError(t, db.First(&account, "username = ?", "site_no_mail").Error)
		assert.Equal(t, site.ID, account.HomeSiteID)
		assert.Empty(t, account.Email)
	})
	const email = "subsite-user@example.com"
	ctx := model.WithSubsiteRequest(context.Background(), model.SubsiteRequest{Host: "site.example.com", Site: site, Domain: domain})
	mailKey := model.SubsiteVerificationKey(ctx, email)
	common.RegisterVerificationCodeWithKey(mailKey, "abc123", common.EmailVerificationPurpose)
	registration := `{"username":"site_user","password":"Passphrase-for-test","email":"subsite-user@example.com","verification_code":"abc123","home_site_id":999,"aff_code":"bad"}`
	assert.Contains(t, request(http.MethodPost, "alias.example.com", "/api/user/register", registration, "", nil).Body.String(), "incorrect or has expired")
	assert.Equal(t, http.StatusForbidden, request(http.MethodPost, "site.example.com", "/api/user/register", registration, "", func(req *http.Request) {
		req.Header.Set("Origin", "https://alias.example.com")
	}).Code)
	response := request(http.MethodPost, "site.example.com", "/api/user/register", registration, "", nil)
	require.Contains(t, response.Body.String(), `"success":true`)
	var user model.User
	require.NoError(t, db.First(&user, "username = ?", "site_user").Error)
	assert.Equal(t, site.ID, user.HomeSiteID)
	assert.Zero(t, user.Quota)
	assert.Zero(t, user.InviterId)
	var tokenCount int64
	require.NoError(t, db.Model(&model.Token{}).Where("user_id = ?", user.Id).Count(&tokenCount).Error)
	assert.Zero(t, tokenCount)
	assert.False(t, common.VerifyCodeWithKey(mailKey, "abc123", common.EmailVerificationPurpose))
	t.Run("Owner can issue a reset for a verified member on the platform domain once per minute", func(t *testing.T) {
		main := model.WithSubsiteRequest(context.Background(), model.SubsiteRequest{Host: "main.example.com"})
		_, _, _, _, err := model.IssueOwnedSubsitePasswordReset(main, site.ID, user.Id, site.OwnerID+1)
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
		_, _, _, _, err = model.IssueOwnedSubsitePasswordReset(main, site.ID, user.Id+1000, site.OwnerID)
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
		platformDomain := model.SubsiteDomain{SiteID: site.ID, Host: "platform-site.example.com", Platform: true, Status: model.SubsiteActive}
		require.NoError(t, db.Create(&platformDomain).Error)
		actualSite, actualDomain, actualUser, token, err := model.IssueOwnedSubsitePasswordReset(main, site.ID, user.Id, site.OwnerID)
		require.NoError(t, err)
		assert.Equal(t, site.ID, actualSite.ID)
		assert.Equal(t, platformDomain.Host, actualDomain.Host)
		assert.Equal(t, email, actualUser.Email)
		_, _, _, _, err = model.IssueOwnedSubsitePasswordReset(main, site.ID, user.Id, site.OwnerID)
		require.ErrorIs(t, err, model.ErrSubsiteConflict)
		var audit model.SubsiteAudit
		require.NoError(t, db.Where("site_id = ? AND subject_id = ? AND action = ?", site.ID, user.Id, "user_reset_email").Take(&audit).Error)
		assert.Equal(t, site.OwnerID, audit.ActorID)
		target := model.WithSubsiteRequest(main, model.SubsiteRequest{Site: actualSite, Domain: actualDomain, Host: actualDomain.Host})
		model.CancelSubsitePasswordReset(target, token)
		payload, err := common.Marshal(PasswordResetRequest{Email: email, Token: token})
		require.NoError(t, err)
		assert.Contains(t, request(http.MethodPost, platformDomain.Host, "/api/user/reset", string(payload), "", nil).Body.String(), "invalid or has expired")
	})
	t.Run("OAuth registration keeps only the inviter from its own site", func(t *testing.T) {
		t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
		require.NoError(t, db.Model(site).Update("mixed_rebates", true).Error)
		require.NoError(t, model.SaveSubsiteRewardPolicy(site.ID, site.OwnerID, model.SubsiteRewardPolicy{ConsumeRebateBPS: 500, ConsumeRebateDailyLimit: 5000, ConsumeRebateTotalLimit: 5000}))
		inviter := model.User{Username: "platform-inviter", AffCode: "MAIN", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
		require.NoError(t, db.Transaction(inviter.CreateWithReservedID))
		require.NoError(t, db.Model(&model.User{}).Where("id = ?", user.Id).Update("aff_code", "SITE").Error)
		for _, trial := range []struct {
			code, provider string
			want           int
		}{
			{code: "MAIN", provider: "github", want: 0},
			{code: "SITE", provider: "github", want: user.Id},
			{code: "SITE", provider: "linuxdo", want: user.Id},
		} {
			candidate := &model.User{Username: "oauth-" + trial.code + "-" + trial.provider, Email: trial.code + "-" + trial.provider + "@example.com"}
			err := db.Transaction(func(tx *gorm.DB) error {
				_, err := model.ResolveSubsiteOAuthUser(tx, site.ID, trial.provider, site.OAuthConfigVersion(trial.provider), "subject-"+trial.code, trial.code, candidate)
				return err
			})
			require.NoError(t, err)
			assert.Equal(t, trial.want, candidate.InviterId)
			assert.Zero(t, candidate.Quota)
		}
		settings, err := model.GetOwnedSubsiteReferralSettings(context.Background(), site.ID, site.OwnerID)
		require.NoError(t, err)
		require.NoError(t, model.UpdateOwnedSubsiteReferral(context.Background(), site.ID, site.OwnerID, 0, model.SubsiteReferralUpdate{Enabled: new(false), Version: settings.Version}))
		candidate := &model.User{Username: "oauth-site-paused", Email: "site-paused@example.com"}
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			_, err := model.ResolveSubsiteOAuthUser(tx, site.ID, "github", site.OAuthConfigVersion("github"), "subject-site-paused", "SITE", candidate)
			return err
		}))
		assert.Zero(t, candidate.InviterId)
		passwordUser := &model.User{Username: "password-paused", HomeSiteID: site.ID, Password: "Passphrase-for-test"}
		require.NoError(t, passwordUser.InsertSubsiteRegistrant(context.Background(), "SITE"))
		assert.Zero(t, passwordUser.InviterId)
	})
	t.Run("Linux DO registration requires a one-time platform email code on the originating domain", func(t *testing.T) {
		const browser = "enrollment-browser"
		const enrollmentEmail = "enrollment@example.com"
		enrollment := subsiteOAuthEnrollment{
			SiteID: site.ID, DomainScope: model.SubsiteAuthScope(ctx), BrowserProof: common.GenerateHMAC(browser), Version: site.OAuthConfigVersion("linuxdo"),
			Provider: "linuxdo", Subject: "linuxdo-enrollment-subject", DisplayName: "Linux DO", Email: enrollmentEmail, EmailSentAt: time.Now().Unix(),
		}
		data, err := common.Marshal(enrollment)
		require.NoError(t, err)
		flowToken, err := model.CreateSubsiteOAuthEnrollment(db, string(data), time.Now().Add(time.Minute))
		require.NoError(t, err)
		enrollment.EmailCodeMAC = subsiteOAuthEmailCodeMAC(flowToken, enrollmentEmail, "abc123")
		confirmed, err := common.Marshal(enrollment)
		require.NoError(t, err)
		match := model.AuthFlowMatch{Purpose: model.SubsiteOAuthEnrollmentPurpose, Intent: model.AuthFlowIntentLogin}
		updated, err := model.UpdateAuthFlowPayload(flowToken, match, string(data), string(confirmed))
		require.NoError(t, err)
		require.True(t, updated)
		path := "/api/oauth/subsite/enrollment/complete"
		validBody, err := common.Marshal(subsiteOAuthEnrollmentRequest{Token: flowToken, Email: enrollmentEmail, Code: "abc123"})
		require.NoError(t, err)
		withCookie := func(req *http.Request) { req.AddCookie(&http.Cookie{Name: subsiteOAuthCookie, Value: browser}) }
		assert.NotContains(t, request(http.MethodPost, "alias.example.com", path, string(validBody), "", withCookie).Body.String(), `"success":true`)
		assert.NotContains(t, request(http.MethodPost, "site.example.com", path, string(validBody), "", nil).Body.String(), `"success":true`)
		wrongBody, err := common.Marshal(subsiteOAuthEnrollmentRequest{Token: flowToken, Email: enrollmentEmail, Code: "wrong1"})
		require.NoError(t, err)
		assert.Contains(t, request(http.MethodPost, "site.example.com", path, string(wrongBody), "", withCookie).Body.String(), "incorrect or has expired")
		assert.Contains(t, request(http.MethodPost, "site.example.com", path, string(validBody), "", withCookie).Body.String(), `"success":true`)
		assert.NotContains(t, request(http.MethodPost, "site.example.com", path, string(validBody), "", withCookie).Body.String(), `"success":true`)
		var enrolledUser model.User
		require.NoError(t, db.First(&enrolledUser, "email = ?", enrollmentEmail).Error)
		assert.Equal(t, site.ID, enrolledUser.HomeSiteID)
		_, err = model.GetAuthFlow(flowToken, match)
		assert.ErrorIs(t, err, model.ErrAuthFlowConsumed)
	})

	login := `{"username":"site_user","password":"Passphrase-for-test"}`
	logIn := func(host string, wantAfterSalesOnly bool) (string, *http.Cookie) {
		t.Helper()
		response := request(http.MethodPost, host, "/api/user/login", login, "", nil)
		var result struct {
			Success bool `json:"success"`
			Data    struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		require.True(t, result.Success, response.Body.String())
		require.NotEmpty(t, result.Data.AccessToken)
		assert.Equal(t, strconv.FormatBool(wantAfterSalesOnly), gjson.GetBytes(response.Body.Bytes(), "data.user.subsite_after_sales_only").Raw)
		for _, cookie := range response.Result().Cookies() {
			if cookie.Name == "__Host-new_api_refresh" {
				assert.True(t, cookie.Secure)
				assert.True(t, cookie.HttpOnly)
				assert.Empty(t, cookie.Domain)
				assert.Equal(t, "/", cookie.Path)
				return result.Data.AccessToken, cookie
			}
		}
		t.Fatal("未签发刷新 Cookie")
		return "", nil
	}
	access, cookie := logIn("site.example.com", false)
	t.Run("分站设置仅由本站会话从同源请求修改", func(t *testing.T) {
		const path = "/api/user/setting"
		const body = `{"notify_type":"email","quota_warning_threshold":5000,"record_ip_log":true}`
		assert.Equal(t, http.StatusUnauthorized, request(http.MethodPut, "site.example.com", path, body, "", nil).Code)
		assert.Equal(t, http.StatusUnauthorized, request(http.MethodPut, "alias.example.com", path, body, access, nil).Code)
		assert.Equal(t, http.StatusForbidden, request(http.MethodPut, "site.example.com", path, body, access, func(req *http.Request) {
			req.Header.Set("Origin", "https://main.example.com")
		}).Code)
		saved := request(http.MethodPut, "site.example.com", path, body, access, nil)
		require.Equal(t, http.StatusOK, saved.Code)
		require.True(t, gjson.GetBytes(saved.Body.Bytes(), "success").Bool(), saved.Body.String())
		stored := request(http.MethodGet, "site.example.com", "/api/user/self", "", access, nil)
		setting := gjson.GetBytes(stored.Body.Bytes(), "data.setting").String()
		assert.True(t, gjson.Get(setting, "record_ip_log").Bool())
		assert.EqualValues(t, 5000, gjson.Get(setting, "quota_warning_threshold").Int())
	})
	t.Run("subsite page reloads reach the web router without enabling blocked APIs", func(t *testing.T) {
		for _, path := range []string{"/invoice/", "/usage-logs/common/", "/usage-logs/task/", "/dashboard/overview/", "/keys/", "/health/", "/channel-status/", "/rankings/", "/console/token", "/register/"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				assert.Equal(t, http.StatusOK, request(method, "site.example.com", path, "", "", nil).Code, path)
			}
		}
		for _, path := range []string{"/api/group-health", "/api/rankings"} {
			assert.Equal(t, http.StatusServiceUnavailable, request(http.MethodGet, "site.example.com", path, "", access, nil).Code, path)
		}
	})
	t.Run("subsite browser can open after-sales pages and read only its own audit data", func(t *testing.T) {
		for _, path := range []string{"/security/", "/referral/", "/wallet/", "/usage-logs/audit/"} {
			assert.Equal(t, http.StatusOK, request(http.MethodGet, "site.example.com", path, "", "", nil).Code, path)
		}
		audit := request(http.MethodGet, "site.example.com", "/api/audit/self", "", access, nil)
		require.Equal(t, http.StatusOK, audit.Code)
		assert.True(t, gjson.GetBytes(audit.Body.Bytes(), "success").Bool(), audit.Body.String())
		assert.Equal(t, http.StatusOK, request(http.MethodGet, "site.example.com", "/api/user/access_tokens/scopes", "", access, nil).Code)
		assert.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "site.example.com", "/api/audit/self", "", "", nil).Code)
		assert.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "alias.example.com", "/api/audit/self", "", access, nil).Code)
		assert.Equal(t, http.StatusServiceUnavailable, request(http.MethodGet, "site.example.com", "/api/audit", "", access, nil).Code)
		for _, path := range []string{"/api/user/self/subsite-referrals", "/api/user/self/subsite-referrals/records"} {
			response := request(http.MethodGet, "site.example.com", path, "", access, nil)
			require.Equal(t, http.StatusOK, response.Code, path)
			assert.True(t, gjson.GetBytes(response.Body.Bytes(), "success").Bool(), response.Body.String())
		}
	})
	t.Run("subsite supplier applications require a local session when public on the platform", func(t *testing.T) {
		t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
		common.OptionMapRWMutex.Lock()
		previousOptions := common.OptionMap
		common.OptionMap = map[string]string{"HeaderNavModules": `{"partner":{"enabled":true,"requireAuth":false}}`}
		common.OptionMapRWMutex.Unlock()
		t.Cleanup(func() {
			common.OptionMapRWMutex.Lock()
			common.OptionMap = previousOptions
			common.OptionMapRWMutex.Unlock()
		})
		commercialBoundary, err := middleware.SubsiteBoundaryFromEnvironment()
		require.NoError(t, err)
		commercialRouter := gin.New()
		commercialRouter.Use(commercialBoundary)
		commercialRouter.GET("/api/partner/config", middleware.HeaderNavModuleAuth(middleware.HeaderNavModulePartner), RequireSubsitePartnerSession, GetPartnerConfig)
		for _, tc := range []struct {
			host, token string
			status      int
		}{
			{"main.example.com", "", http.StatusOK},
			{"site.example.com", "", http.StatusUnauthorized},
			{"site.example.com", access, http.StatusOK},
			{"alias.example.com", access, http.StatusUnauthorized},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://"+tc.host+"/api/partner/config", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			commercialRouter.ServeHTTP(response, req)
			assert.Equal(t, tc.status, response.Code, tc.host)
		}
	})
	t.Run("commercial subsite routing admits scoped health data and rejects platform data", func(t *testing.T) {
		t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
		commercialBoundary, err := middleware.SubsiteBoundaryFromEnvironment()
		require.NoError(t, err)
		commercialRouter := gin.New()
		commercialRouter.Use(commercialBoundary)
		for path, wantStatus := range map[string]int{
			"/api/group-health":  http.StatusNoContent,
			"/api/rankings":      http.StatusServiceUnavailable,
			"/api/uptime/status": http.StatusServiceUnavailable,
		} {
			commercialRouter.GET(path, func(c *gin.Context) { c.Status(http.StatusNoContent) })
			response := httptest.NewRecorder()
			commercialRouter.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "https://site.example.com"+path, nil))
			assert.Equal(t, wantStatus, response.Code, path)
		}
	})
	t.Run("分站开票仅开放用户接口，停止商业服务后仍可取消已有申请", func(t *testing.T) {
		for _, commercial := range []string{"true", "false"} {
			t.Setenv("SUBSITE_COMMERCE_ENABLED", commercial)
			boundary, err := middleware.SubsiteBoundaryFromEnvironment()
			require.NoError(t, err)
			engine := gin.New()
			engine.Use(boundary)
			for _, tc := range []struct {
				method, route string
				allowed       bool
			}{
				{http.MethodGet, "/api/invoice/config", commercial == "true"},
				{http.MethodGet, "/api/invoice/orders", commercial == "true"},
				{http.MethodPost, "/api/invoice", commercial == "true"},
				{http.MethodPost, "/api/invoice/:id/pay", commercial == "true"},
				{http.MethodPost, "/api/invoice/:id/cancel", true},
				{http.MethodGet, "/api/invoice/admin", false},
				{http.MethodPost, "/api/invoice/epay/notify", false},
			} {
				engine.Handle(tc.method, tc.route, middleware.UserAuth(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
				path := strings.Replace(tc.route, ":id", "1", 1)
				req := httptest.NewRequest(tc.method, "https://site.example.com"+path, nil)
				req.Header.Set("Authorization", "Bearer "+access)
				req.Header.Set("Origin", "https://site.example.com")
				response := httptest.NewRecorder()
				engine.ServeHTTP(response, req)
				if tc.allowed {
					assert.Equal(t, http.StatusNoContent, response.Code, tc.route)
				} else {
					assert.Equal(t, http.StatusServiceUnavailable, response.Code, tc.route)
				}
			}
		}
	})
	profile := request(http.MethodGet, "site.example.com", "/api/user/self", "", access, nil)
	require.Equal(t, http.StatusOK, profile.Code)
	assert.Equal(t, gjson.False, gjson.GetBytes(profile.Body.Bytes(), "data.subsite_after_sales_only").Type)
	assert.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "alias.example.com", "/api/user/self", "", access, nil).Code)
	assert.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "main.example.com", "/api/user/self", "", access, nil).Code)
	assert.Equal(t, http.StatusUnauthorized, request(http.MethodPost, "alias.example.com", "/api/user/auth/refresh", "", "", func(req *http.Request) { req.AddCookie(cookie) }).Code)
	assert.Equal(t, http.StatusOK, request(http.MethodPost, "site.example.com", "/api/user/auth/refresh", "", "", func(req *http.Request) { req.AddCookie(cookie) }).Code)
	assert.Equal(t, http.StatusServiceUnavailable, request(http.MethodPost, "site.example.com", "/api/user/pay", "", access, nil).Code)
	mainAccess, mainCookie := logIn("main.example.com", true)
	profile = request(http.MethodGet, "main.example.com", "/api/user/self", "", mainAccess, nil)
	require.Equal(t, http.StatusOK, profile.Code)
	assert.Equal(t, gjson.True, gjson.GetBytes(profile.Body.Bytes(), "data.subsite_after_sales_only").Type)
	refresh := request(http.MethodPost, "main.example.com", "/api/user/auth/refresh", "", "", func(req *http.Request) { req.AddCookie(mainCookie) })
	assert.Equal(t, gjson.True, gjson.GetBytes(refresh.Body.Bytes(), "data.user.subsite_after_sales_only").Type)
	assert.Equal(t, http.StatusForbidden, request(http.MethodPost, "main.example.com", "/api/user/pay", "", mainAccess, nil).Code)

	resetToken, err := model.CreateSubsitePasswordReset(ctx, &user)
	require.NoError(t, err)
	reset, err := common.Marshal(PasswordResetRequest{Email: email, Token: resetToken})
	require.NoError(t, err)
	assert.Contains(t, request(http.MethodPost, "alias.example.com", "/api/user/reset", string(reset), "", nil).Body.String(), "invalid or has expired")
	assert.Contains(t, request(http.MethodPost, "site.example.com", "/api/user/reset", string(reset), "", nil).Body.String(), `"success":true`)
	assert.Contains(t, request(http.MethodPost, "site.example.com", "/api/user/reset", string(reset), "", nil).Body.String(), "invalid or has expired")
	assert.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "main.example.com", "/api/user/self", "", mainAccess, nil).Code)
	var activeSessions int64
	require.NoError(t, db.Model(&model.UserSession{}).Where("user_id = ? AND status = ?", user.Id, model.UserSessionStatusActive).Count(&activeSessions).Error)
	assert.Zero(t, activeSessions)

	t.Run("custom SMTP reset requires the member's second factor", func(t *testing.T) {
		customSite := *site
		customSite.MailMode = "custom"
		customCtx := model.WithSubsiteRequest(ctx, model.SubsiteRequest{Site: &customSite, Domain: domain, Host: domain.Host})
		require.NoError(t, db.Model(site).Update("mail_mode", "custom").Error)
		t.Cleanup(func() {
			require.NoError(t, db.Model(site).Update("mail_mode", "").Error)
		})
		var member model.User
		require.NoError(t, db.First(&member, user.Id).Error)
		_, err := model.CreateSubsitePasswordReset(customCtx, &member)
		require.ErrorIs(t, err, model.ErrSubsitePasswordResetRequiresTwoFA)
		existing := request(http.MethodGet, domain.Host, "/api/reset_password?email="+url.QueryEscape(email), "", "", nil)
		unknown := request(http.MethodGet, domain.Host, "/api/reset_password?email=unknown@example.com", "", "", nil)
		assert.Equal(t, unknown.Body.String(), existing.Body.String())
		assert.Contains(t, existing.Body.String(), "Otherwise, contact support to recover your account.")

		factor := model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
		require.NoError(t, db.Create(&factor).Error)
		t.Cleanup(func() { require.NoError(t, db.Unscoped().Delete(&factor).Error) })
		token, err := model.CreateSubsitePasswordReset(customCtx, &member)
		require.NoError(t, err)
		require.NoError(t, db.Model(site).Update("mail_mode", "inherit").Error)

		reset := func(host, code string) string {
			payload, err := common.Marshal(PasswordResetRequest{Email: email, Token: token, TwoFactorCode: code})
			require.NoError(t, err)
			return request(http.MethodPost, host, "/api/user/reset", string(payload), "", nil).Body.String()
		}
		assert.Contains(t, reset("alias.example.com", ""), "invalid or has expired")
		assert.Contains(t, reset(domain.Host, ""), "Verification failed")
		assert.Contains(t, reset(domain.Host, "invalid"), "Verification failed")
		var afterFailure model.User
		require.NoError(t, db.First(&afterFailure, user.Id).Error)
		assert.Equal(t, member.AuthVersion, afterFailure.AuthVersion)

		code, err := totp.GenerateCode(factor.Secret, time.Now())
		require.NoError(t, err)
		assert.Contains(t, reset(domain.Host, code), `"success":true`)
		assert.Contains(t, reset(domain.Host, code), "invalid or has expired")
	})

	t.Run("platform recovery is host bound, expires, preserves MFA and is single use", func(t *testing.T) {
		platformCtx := model.WithSubsiteRequest(context.Background(), model.SubsiteRequest{Host: "main.example.com"})
		_, _, _, err := model.IssueSubsiteAccountRecovery(ctx, site.ID, user.Id, 99, "ticket-82")
		require.ErrorIs(t, err, model.ErrSubsiteInvalid)
		_, _, _, err = model.IssueSubsiteAccountRecovery(platformCtx, site.ID+1, user.Id, 99, "ticket-82")
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
		require.NoError(t, db.Create(&model.TwoFA{UserId: user.Id, Secret: "test-mfa-secret", IsEnabled: true}).Error)

		recipient, code, expiresAt, err := model.IssueSubsiteAccountRecovery(platformCtx, site.ID, user.Id, 99, "ticket-82")
		require.NoError(t, err)
		assert.Equal(t, email, recipient.Email)
		assert.WithinDuration(t, time.Now().Add(10*time.Minute), expiresAt, time.Second)
		_, _, _, err = model.IssueSubsiteAccountRecovery(platformCtx, site.ID, user.Id, 99, "ticket-82")
		require.ErrorIs(t, err, model.ErrSubsiteConflict)
		payload, err := common.Marshal(PasswordResetRequest{RecoveryCode: code})
		require.NoError(t, err)
		assert.Contains(t, request(http.MethodPost, "api.example.com", "/api/user/reset", string(payload), "", nil).Body.String(), "invalid or has expired")
		assert.Contains(t, request(http.MethodPost, "site.example.com", "/api/user/reset", string(payload), "", nil).Body.String(), "invalid or has expired")
		require.NoError(t, db.Model(&model.AuthFlow{}).Where("user_id = ? AND purpose = ?", user.Id, "subsite_account_recovery").Update("expires_at", time.Now().Add(-time.Second)).Error)
		assert.Contains(t, request(http.MethodPost, "main.example.com", "/api/user/reset", string(payload), "", nil).Body.String(), "invalid or has expired")

		_, code, _, err = model.IssueSubsiteAccountRecovery(platformCtx, site.ID, user.Id, 99, "ticket-82")
		require.NoError(t, err)
		payload, err = common.Marshal(PasswordResetRequest{RecoveryCode: code})
		require.NoError(t, err)
		result := request(http.MethodPost, "main.example.com", "/api/user/reset", string(payload), "", nil)
		assert.Contains(t, result.Body.String(), `"success":true`)
		assert.Equal(t, "no-store", result.Header().Get("Cache-Control"))
		assert.Contains(t, request(http.MethodPost, "main.example.com", "/api/user/reset", string(payload), "", nil).Body.String(), "invalid or has expired")
		mfa, err := model.GetTwoFAByUserId(user.Id)
		require.NoError(t, err)
		require.NotNil(t, mfa)
		assert.True(t, mfa.IsEnabled)
		var audit model.SubsiteAudit
		require.NoError(t, db.Where("action = ? AND subject_id = ?", model.SubsiteRecoveryIssueAudit, user.Id).First(&audit).Error)
		assert.Equal(t, 99, audit.ActorID)
		assert.Equal(t, "ticket-82", audit.VerificationReference)
	})

	t.Run("platform recovery sends the credential only to the bound mailbox", func(t *testing.T) {
		require.NoError(t, i18n.Init())
		configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
		var sentCodes []string
		http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
			if len(sentCodes) == 2 {
				t.Fatal("unexpected third delivery attempt")
			}
			var body struct {
				To   []string `json:"to"`
				HTML string   `json:"html"`
			}
			require.NoError(t, common.DecodeJson(request.Body, &body))
			assert.Equal(t, []string{email}, body.To)
			link := regexp.MustCompile(`href=['"]([^'"]+)['"]`).FindStringSubmatch(body.HTML)
			require.Len(t, link, 2)
			target, err := url.Parse(html.UnescapeString(link[1]))
			require.NoError(t, err)
			assert.Equal(t, "https", target.Scheme)
			assert.Equal(t, "main.example.com", target.Host)
			assert.Equal(t, "/reset", target.Path)
			assert.Empty(t, target.RawQuery)
			code, found := strings.CutPrefix(target.Fragment, "recovery=")
			require.True(t, found)
			require.NotEmpty(t, code)
			sentCodes = append(sentCodes, code)
			status := http.StatusOK
			if len(sentCodes) == 1 {
				status = http.StatusBadGateway
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"delivery-test-id"}`))}, nil
		})
		issue := func() (*httptest.ResponseRecorder, tokenAPIResponse) {
			t.Helper()
			c, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/admin/subsites/1/users/1/recovery", gin.H{"verification_reference": "ticket-83"}, 99)
			c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}, {Key: "userId", Value: strconv.Itoa(user.Id)}}
			c.Request = c.Request.WithContext(model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{Host: "main.example.com"}))
			AdminIssueSubsiteAccountRecovery(c)
			return recorder, decodeAPIResponse(t, recorder)
		}
		failed, result := issue()
		require.False(t, result.Success)
		require.Len(t, sentCodes, 1)
		assert.NotContains(t, failed.Body.String(), sentCodes[0])
		payload, err := common.Marshal(PasswordResetRequest{RecoveryCode: sentCodes[0]})
		require.NoError(t, err)
		assert.Contains(t, request(http.MethodPost, "main.example.com", "/api/user/reset", string(payload), "", nil).Body.String(), "invalid or has expired")
		sent, result := issue()
		require.True(t, result.Success, result.Message)
		require.Len(t, sentCodes, 2)
		assert.Equal(t, "no-store", sent.Header().Get("Cache-Control"))
		assert.NotContains(t, sent.Body.String(), sentCodes[1])
		var data map[string]int64
		require.NoError(t, common.Unmarshal(result.Data, &data))
		require.Len(t, data, 1)
		assert.InDelta(t, time.Now().Add(model.SubsiteAccountRecoveryTTL).Unix(), data["expires_at"], 1)
		payload, err = common.Marshal(PasswordResetRequest{RecoveryCode: sentCodes[1]})
		require.NoError(t, err)
		assert.Contains(t, request(http.MethodPost, "main.example.com", "/api/user/reset", string(payload), "", nil).Body.String(), `"success":true`)
	})

	t.Run("sustained DNS failure disables the route and invalidates old credentials", func(t *testing.T) {
		// 重置后的凭证属于当前域名版本，停用后即使重新开通也不应使用。
		bundle, err := service.CreateRequestLoginSession(ctx, user.Id, 0, "password", "", "")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, request(http.MethodGet, "site.example.com", "/api/user/self", "", bundle.AccessToken, nil).Code)
		staleTime := time.Now().Unix()
		disabled, err := model.RecordSubsiteDomainRecheck(ctx, *domain, false, staleTime)
		require.NoError(t, err)
		assert.False(t, disabled)
		var current model.SubsiteDomain
		require.NoError(t, db.First(&current, domain.ID).Error)
		assert.Equal(t, model.SubsiteActive, current.Status)

		// 旧任务探测结果不能跨检查轮次并停用当前域名。
		disabled, err = model.RecordSubsiteDomainRecheck(ctx, *domain, false, staleTime+3600)
		require.NoError(t, err)
		assert.False(t, disabled)
		disabled, err = model.RecordSubsiteDomainRecheck(ctx, current, false, staleTime+1800)
		require.NoError(t, err)
		assert.True(t, disabled)
		assert.Equal(t, http.StatusNotFound, request(http.MethodGet, "site.example.com", "/api/status", "", "", nil).Code)
		require.NoError(t, db.Model(domain).Update("status", model.SubsiteActive).Error)
		assert.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "site.example.com", "/api/user/self", "", bundle.AccessToken, nil).Code)
		assert.Equal(t, http.StatusUnauthorized, request(http.MethodPost, "site.example.com", "/api/user/auth/refresh", "", "", func(req *http.Request) {
			req.AddCookie(&http.Cookie{Name: "__Host-new_api_refresh", Value: bundle.RefreshToken})
		}).Code)
	})

	t.Run("platform takeover grants commerce on the platform and retains after-sales access on the original site", func(t *testing.T) {
		require.NoError(t, db.AutoMigrate(&model.UserSubscription{}))
		const modelName = "after-sales-scope"
		now := time.Now().Unix()
		for _, row := range []struct {
			userID, siteID, quota int
			requestID             string
		}{
			{user.Id, site.ID, 13, "own-subsite"},
			{user.Id, 0, 37, "own-platform"},
			{user.Id + 1, site.ID, 94, "other-user"},
		} {
			require.NoError(t, db.Create(&model.Log{UserId: row.userID, SiteID: row.siteID, CreatedAt: now, Type: model.LogTypeConsume, ModelName: modelName, RequestId: row.requestID, Quota: row.quota}).Error)
			require.NoError(t, db.Create(&model.UserSubscription{UserId: row.userID, SiteID: row.siteID, Status: "active", EndTime: now + 3600}).Error)
		}
		checkRecords := func(host, access, wantRequestID string, wantSiteID, wantQuota int) {
			t.Helper()
			const query = "?model_name=" + modelName
			list := request(http.MethodGet, host, "/api/log/self"+query, "", access, nil).Body.Bytes()
			assert.EqualValues(t, 1, gjson.GetBytes(list, "data.total").Int())
			assert.Equal(t, wantRequestID, gjson.GetBytes(list, "data.items.0.request_id").String())
			stat := request(http.MethodGet, host, "/api/log/self/stat"+query, "", access, nil).Body.Bytes()
			assert.EqualValues(t, wantQuota, gjson.GetBytes(stat, "data.quota").Int())
			export := request(http.MethodGet, host, "/api/log/self/export"+query, "", access, nil).Body.String()
			lines := strings.Split(strings.TrimSpace(export), "\n")
			require.Len(t, lines, 2)
			assert.Equal(t, wantRequestID, gjson.Get(lines[0], "request_id").String())
			assert.EqualValues(t, 1, gjson.Get(lines[1], "data.count").Int())
			subscriptions := request(http.MethodGet, host, "/api/subscription/self", "", access, nil).Body.Bytes()
			assert.EqualValues(t, 1, gjson.GetBytes(subscriptions, "data.all_subscriptions.#").Int())
			assert.EqualValues(t, wantSiteID, gjson.GetBytes(subscriptions, "data.all_subscriptions.0.subscription.site_id").Int())
		}
		mainCtx := model.WithSubsiteRequest(context.Background(), model.SubsiteRequest{Host: "main.example.com"})
		mainSession, err := service.CreateRequestLoginSession(mainCtx, user.Id, 0, "password", "", "")
		require.NoError(t, err)
		checkRecords("main.example.com", mainSession.AccessToken, "own-subsite", site.ID, 13)
		assert.Equal(t, http.StatusForbidden, request(http.MethodPost, "main.example.com", "/api/user/pay", "", mainSession.AccessToken, nil).Code)
		require.NoError(t, db.Model(site).Update("status", model.SubsiteClosed).Error)
		require.NoError(t, db.Create(&model.SubsiteTakeover{SiteID: site.ID, UserID: user.Id, AcceptedAt: time.Now().Unix()}).Error)
		checkRecords("main.example.com", mainSession.AccessToken, "own-platform", 0, 37)
		profile := request(http.MethodGet, "main.example.com", "/api/user/self", "", mainSession.AccessToken, nil)
		assert.Equal(t, gjson.False, gjson.GetBytes(profile.Body.Bytes(), "data.subsite_after_sales_only").Type)
		refresh := request(http.MethodPost, "main.example.com", "/api/user/auth/refresh", "", "", func(req *http.Request) {
			req.AddCookie(&http.Cookie{Name: "__Host-new_api_refresh", Value: mainSession.RefreshToken})
		})
		assert.Equal(t, gjson.False, gjson.GetBytes(refresh.Body.Bytes(), "data.user.subsite_after_sales_only").Type)
		assert.Equal(t, http.StatusNoContent, request(http.MethodPost, "main.example.com", "/api/user/pay", "", mainSession.AccessToken, nil).Code)
		require.NoError(t, db.First(domain, domain.ID).Error)
		localCtx := model.WithSubsiteRequest(context.Background(), model.SubsiteRequest{Host: "site.example.com", Site: site, Domain: domain})
		localSession, err := service.CreateRequestLoginSession(localCtx, user.Id, 0, "password", "", "")
		require.NoError(t, err)
		checkRecords("site.example.com", localSession.AccessToken, "own-subsite", site.ID, 13)
		assert.Equal(t, http.StatusNoContent, request(http.MethodGet, "site.example.com", "/api/user/topup/self", "", localSession.AccessToken, nil).Code)
		assert.Equal(t, http.StatusServiceUnavailable, request(http.MethodPost, "site.example.com", "/api/user/pay", "", localSession.AccessToken, nil).Code)
	})

	t.Run("concurrent session issuance keeps both account-wide limits", func(t *testing.T) {
		previousActiveLimit, previousIssuanceLimit := common.UserSessionActiveLimit, common.UserSessionIssuanceLimit
		t.Cleanup(func() {
			common.UserSessionActiveLimit, common.UserSessionIssuanceLimit = previousActiveLimit, previousIssuanceLimit
		})
		for _, tc := range []struct {
			name                 string
			active, issued       int
			withVerificationFlow bool
			limitError           error
		}{
			{"active", 1, 5, false, model.ErrUserSessionLimit},
			{"issuance", 5, 1, true, model.ErrUserSessionIssuanceLimit},
		} {
			t.Run(tc.name, func(t *testing.T) {
				common.UserSessionActiveLimit, common.UserSessionIssuanceLimit = tc.active, tc.issued
				member := &model.User{Username: "login-limit-" + tc.name, AffCode: "limit-" + tc.name, HomeSiteID: site.ID, Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
				require.NoError(t, db.Transaction(member.CreateWithReservedID))
				regularLogin := func() error {
					_, err := service.CreateRequestLoginSession(ctx, member.Id, member.AuthVersion, "password", "", "")
					return err
				}
				secondLogin := regularLogin
				if tc.withVerificationFlow {
					token, _, err := model.CreateAuthFlow(model.AuthFlowCreate{Purpose: model.AuthFlowPurposeLoginVerification, UserId: member.Id, ExpiresAt: time.Now().Add(time.Minute)})
					require.NoError(t, err)
					session := &model.UserSession{SID: "verified-limit-session", UserID: member.Id, UserAuthVersion: member.AuthVersion,
						Status: model.UserSessionStatusActive, RefreshHash: "verification-test-digest", LoginMethod: "password", ExpiresAt: time.Now().Add(time.Hour).Unix()}
					secondLogin = func() error {
						return model.CreateUserSessionFromLoginFlow(token, session, model.SubsiteOAuthLogin{}, func(*gorm.DB, *model.AuthFlow, *model.UserVerificationState) error { return nil })
					}
				}
				start, results := make(chan struct{}), make(chan error, 2)
				for _, login := range []func() error{regularLogin, secondLogin} {
					go func() {
						<-start
						results <- login()
					}()
				}
				close(start)
				first, second := <-results, <-results
				if first != nil {
					first, second = second, first
				}
				assert.NoError(t, first)
				assert.ErrorIs(t, second, tc.limitError)
				var count int64
				require.NoError(t, db.Model(&model.UserSession{}).Where("user_id = ?", member.Id).Count(&count).Error)
				assert.EqualValues(t, 1, count)
			})
		}
	})
}

func TestAuthLogoutRejectsRefreshCookieSessionMismatch(t *testing.T) {
	previousDB := model.DB
	previousRedis := common.RedisEnabled
	previousSecret := common.SessionSecret
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}))
	model.DB = db
	common.RedisEnabled = false
	common.SessionSecret = "auth-logout-mismatch-test-secret"
	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
		common.SessionSecret = previousSecret
	})

	user := &model.User{
		Username: "logout-mismatch-user", Password: "unused", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1,
	}
	require.NoError(t, db.Create(user).Error)
	sessionA, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "agent-a")
	require.NoError(t, err)
	sessionB, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "agent-b")
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/user/auth/logout", nil)
	c.Request.Header.Set("Authorization", "Bearer "+sessionA.AccessToken)
	c.Request.Header.Set("X-Auth-Session", sessionA.Session.SID)
	c.Request.AddCookie(&http.Cookie{Name: service.RefreshCookieName, Value: sessionB.RefreshToken})

	AuthLogout(c)

	assert.Equal(t, http.StatusConflict, recorder.Code)
	var response struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.False(t, response.Success)
	assert.Equal(t, "AUTH_SESSION_MISMATCH", response.Code)
	for _, sid := range []string{sessionA.Session.SID, sessionB.Session.SID} {
		stored, err := model.GetUserSessionBySID(sid)
		require.NoError(t, err)
		assert.Equal(t, model.UserSessionStatusActive, stored.Status)
	}
}

func TestWriteAuthSessionErrorMapsSessionGrowthLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name           string
		err            error
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "active session limit",
			err:            model.ErrUserSessionLimit,
			expectedStatus: http.StatusConflict,
			expectedCode:   "AUTH_SESSION_LIMIT",
		},
		{
			name:           "issuance limit",
			err:            model.ErrUserSessionIssuanceLimit,
			expectedStatus: http.StatusTooManyRequests,
			expectedCode:   "AUTH_SESSION_ISSUANCE_LIMIT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			writeAuthSessionError(c, test.err)

			assert.Equal(t, test.expectedStatus, recorder.Code)
			var response struct {
				Success bool   `json:"success"`
				Code    string `json:"code"`
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			assert.False(t, response.Success)
			assert.Equal(t, test.expectedCode, response.Code)
		})
	}
}

func TestSessionLimitDoesNotRecordRejectedLoginAsSuccessful(t *testing.T) {
	previousDB := model.DB
	previousRedis := common.RedisEnabled
	previousActiveLimit := common.UserSessionActiveLimit
	previousIssuanceLimit := common.UserSessionIssuanceLimit
	previousIssuanceWindow := common.UserSessionIssuanceWindowSeconds
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}, &model.TwoFA{}, &model.PasskeyCredential{}))
	model.DB = db
	common.RedisEnabled = false
	common.UserSessionActiveLimit = 1
	common.UserSessionIssuanceLimit = 100
	common.UserSessionIssuanceWindowSeconds = int64(common.DefaultUserSessionIssuanceWindowSeconds)
	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
		common.UserSessionActiveLimit = previousActiveLimit
		common.UserSessionIssuanceLimit = previousIssuanceLimit
		common.UserSessionIssuanceWindowSeconds = previousIssuanceWindow
	})

	const previousLastLoginAt = int64(123)
	user := &model.User{
		Username: "rejected-login-audit-user", Password: "unused", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, LastLoginAt: previousLastLoginAt,
	}
	require.NoError(t, db.Create(user).Error)
	now := time.Now().Unix()
	require.NoError(t, db.Create(&model.UserSession{
		SID: "existing-active-session", UserID: user.Id, Version: 1, UserAuthVersion: user.AuthVersion,
		Status: model.UserSessionStatusActive, RefreshHash: "hash", LoginMethod: "password",
		CreatedAt: now, LastActiveAt: now, ExpiresAt: now + 3600,
	}).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/user/login", nil)
	setupLogin(user, nil, c)

	assert.Equal(t, http.StatusConflict, recorder.Code)
	var stored model.User
	require.NoError(t, db.First(&stored, user.Id).Error)
	assert.Equal(t, previousLastLoginAt, stored.LastLoginAt)
}
