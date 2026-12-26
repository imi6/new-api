package router

import (
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/service/authz"

	// Import oauth package to register providers via init()
	_ "github.com/QuantumNous/new-api/oauth"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

// registerDashboardWrite keeps existing clients on the same handler chain as
// consoles behind CDNs that forward POST but reject PATCH or DELETE.
func registerDashboardWrite(group *gin.RouterGroup, method, path, postPath string, handlers ...gin.HandlerFunc) {
	middleware.DeclareDashboardPostAlias(method, joinPaths(group.BasePath(), path), joinPaths(group.BasePath(), postPath))
	group.Handle(method, path, handlers...)
	group.POST(postPath, handlers...)
}

func SetApiRouter(router *gin.Engine) {
	apiRouter := router.Group("/api")
	apiRouter.Use(middleware.RouteTag("api"))
	apiRouter.Use(func(c *gin.Context) {
		path := c.FullPath()
		if c.Request.Method != http.MethodPost || !(strings.HasPrefix(path, "/api/support/") ||
			path == "/api/subsites/:id/owner/platform-tickets" || path == "/api/subsites/:id/owner/tickets/:ticketId/messages") {
			return
		}
		// 在响应包装和鉴权之前限制读取时间，提前拒绝的请求也不能无限拖住请求体排空。
		control := http.NewResponseController(c.Writer)
		if err := control.SetReadDeadline(time.Now().Add(90 * time.Second)); err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		defer func() {
			_ = control.SetReadDeadline(time.Now())
			if c.Request.Body != nil {
				_ = c.Request.Body.Close()
			}
			_ = control.SetReadDeadline(time.Time{})
		}()
		c.Next()
	})
	apiRouter.Use(gzip.Gzip(gzip.DefaultCompression))
	apiRouter.Use(middleware.AccessTokenAudit())
	apiRouter.Use(middleware.BodyStorageCleanup()) // 清理请求体存储
	apiRouter.Use(middleware.GlobalAPIRateLimit())
	anonymousRequestBodyLimit := middleware.AnonymousRequestBodyLimit()
	{
		apiRouter.GET("/setup", controller.GetSetup)
		apiRouter.POST("/setup", anonymousRequestBodyLimit, controller.PostSetup)
		apiRouter.GET("/status", controller.GetStatus)
		registerSubsiteRoutes(apiRouter)
		apiRouter.GET("/uptime/status", controller.GetUptimeKumaStatus)
		apiRouter.GET("/models", middleware.UserAuth(), controller.DashboardListModels)
		apiRouter.GET("/status/test", middleware.AdminAuth(), controller.TestStatus)
		apiRouter.GET("/notice", controller.GetNotice)
		apiRouter.GET("/user-agreement", controller.GetUserAgreement)
		apiRouter.GET("/privacy-policy", controller.GetPrivacyPolicy)
		apiRouter.GET("/about", controller.GetAbout)
		apiRouter.GET("/contact", controller.GetContact)
		//apiRouter.GET("/midjourney", controller.GetMidjourney)
		apiRouter.GET("/home_page_content", controller.GetHomePageContent)
		apiRouter.GET("/pricing", middleware.DisableCache(), middleware.HeaderNavModuleAuth("pricing"), controller.GetPricing)
		perfMetricsRoute := apiRouter.Group("/perf-metrics")
		perfMetricsRoute.Use(middleware.DisableCache(), middleware.HeaderNavModulePublicOrUserAuth("pricing"))
		{
			perfMetricsRoute.GET("/summary", controller.GetPerfMetricsSummary)
			perfMetricsRoute.GET("", controller.GetPerfMetrics)
		}
		apiRouter.GET("/rankings", middleware.HeaderNavModuleAuth("rankings"), controller.GetRankings)
		apiRouter.GET("/group-health", middleware.HeaderNavModuleAuth(middleware.HeaderNavModuleGroupHealth), controller.GetGroupHealth)
		apiRouter.GET("/group-health/models", middleware.DisableCache(), middleware.HeaderNavModuleAuth(middleware.HeaderNavModuleGroupHealth), controller.GetGroupHealthModels)
		// 主站可按导航设置接收访客申请，分站申请必须归属本站的已登录用户。
		partnerRoute := apiRouter.Group("/partner")
		{
			partnerModuleAuth := middleware.HeaderNavModuleAuth(middleware.HeaderNavModulePartner)
			partnerUserAuth := middleware.UserAuth()
			partnerRoute.GET("/config", partnerModuleAuth, controller.RequireSubsitePartnerSession, controller.GetPartnerConfig)
			partnerRoute.POST("/sites", middleware.CriticalRateLimit(), anonymousRequestBodyLimit, partnerModuleAuth, controller.RequireSubsitePartnerSession, controller.SubmitPartnerSite)
			partnerRoute.GET("/sites", middleware.DisableCache(), func(c *gin.Context) {
				if middleware.CurrentSubsiteID(c) != 0 {
					partnerModuleAuth(c)
					return
				}
				partnerUserAuth(c)
			}, controller.RequireSubsitePartnerSession, controller.GetMyPartnerSites)
			partnerAdminRoute := partnerRoute.Group("/admin")
			partnerAdminRoute.Use(middleware.AdminAuth())
			{
				partnerAdminRoute.GET("/offers", controller.AdminGetPartnerOffers)
				partnerAdminRoute.DELETE("/offers/:id", controller.AdminDeletePartnerOffer)
				partnerAdminRoute.PATCH("/sites/:id", controller.AdminUpdatePartnerSite)
				partnerAdminRoute.DELETE("/sites/:id", controller.AdminDeletePartnerSite)
			}
		}
		// Announcements that pop up: public, with the reads of a signed-in user.
		announcementRoute := apiRouter.Group("/announcements")
		{
			announcementRoute.GET("", middleware.TryUserAuth(), controller.GetPublicAnnouncements)
			announcementRoute.POST("/read", middleware.UserAuth(), controller.MarkMyAnnouncementsRead)
			announcementAdminRoute := announcementRoute.Group("/admin")
			announcementAdminRoute.Use(middleware.AdminAuth())
			{
				announcementAdminRoute.GET("", controller.AdminGetAnnouncements)
				announcementAdminRoute.POST("", controller.AdminCreateAnnouncement)
				announcementAdminRoute.PUT("/setting", controller.AdminUpdateAnnouncementSetting)
				announcementAdminRoute.PUT("/:id/pin", controller.AdminPinAnnouncement)
				announcementAdminRoute.PUT("/:id", controller.AdminUpdateAnnouncement)
				announcementAdminRoute.DELETE("/:id", controller.AdminDeleteAnnouncement)
			}
		}
		apiRouter.GET("/group-health/intelligence", middleware.HeaderNavModuleAuth(middleware.HeaderNavModuleGroupHealth), controller.GetIntelligenceChecks)
		apiRouter.GET("/verification", middleware.DisableCache(), middleware.EmailVerificationRateLimit(), middleware.TurnstileCheck(), controller.SendEmailVerification)
		apiRouter.GET("/reset_password", middleware.DisableCache(), middleware.CriticalRateLimit(), middleware.EmailVerificationRateLimit(), middleware.TurnstileCheck(), controller.SendPasswordResetEmail)
		apiRouter.POST("/user/reset", middleware.DisableCache(), middleware.CriticalRateLimit(), anonymousRequestBodyLimit, controller.ResetPassword)
		// OAuth routes - specific routes must come before :provider wildcard
		apiRouter.POST("/oauth/state", middleware.CriticalRateLimit(), middleware.DisableCache(), middleware.TryUserAuth(), anonymousRequestBodyLimit, controller.GenerateOAuthCode)
		apiRouter.POST("/oauth/subsite/enrollment/email", middleware.CriticalRateLimit(), middleware.EmailVerificationRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.SendSubsiteOAuthEnrollmentEmail)
		apiRouter.POST("/oauth/subsite/enrollment/complete", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.CompleteSubsiteOAuthEnrollment)
		apiRouter.GET("/oauth/subsite/start/:provider", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.StartInheritedSubsiteOAuth)
		apiRouter.GET("/oauth/subsite/callback/:provider", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.FinishInheritedSubsiteOAuth)
		apiRouter.POST("/oauth/email/bind/start", middleware.UserAuth(), middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("account-security"), middleware.EmailVerificationRateLimit(), middleware.DisableCache(), controller.EmailBindStart)
		apiRouter.POST("/oauth/email/bind/resend", middleware.UserAuth(), middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("account-security"), middleware.EmailVerificationRateLimit(), middleware.DisableCache(), controller.EmailBindResend)
		apiRouter.POST("/oauth/email/bind", middleware.UserAuth(), middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("account-security"), middleware.DisableCache(), controller.EmailBind)
		// WeChat uses its existing authorization-code service.
		apiRouter.GET("/oauth/wechat", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.WeChatAuth)
		apiRouter.POST("/oauth/wechat/bind", middleware.UserAuth(), middleware.CriticalRateLimit(), controller.WeChatBind)
		apiRouter.GET("/oauth/telegram/login", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.TelegramLegacyAuth)
		apiRouter.POST("/oauth/telegram/bind/start", middleware.UserAuth(), middleware.CriticalRateLimit(), middleware.DisableCache(), controller.TelegramLegacyAuth)
		apiRouter.GET("/oauth/telegram/bind/:flow_token", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.TelegramLegacyAuth)
		// Standard OAuth providers (GitHub, Discord, OIDC, LinuxDO, Telegram) - unified route
		apiRouter.GET("/oauth/:provider", middleware.CriticalRateLimit(), middleware.DisableCache(), middleware.TryUserAuth(), controller.HandleOAuth)
		apiRouter.GET("/ratio_config", middleware.CriticalRateLimit(), controller.GetRatioConfig)

		apiRouter.POST("/stripe/webhook", anonymousRequestBodyLimit, controller.StripeWebhook)
		apiRouter.POST("/creem/webhook", anonymousRequestBodyLimit, controller.CreemWebhook)
		apiRouter.POST("/waffo/webhook", anonymousRequestBodyLimit, controller.WaffoWebhook)
		apiRouter.POST("/telegram-bot/webhook", anonymousRequestBodyLimit, controller.TelegramBotWebhook)
		telegramBotAdmin := apiRouter.Group("/telegram-bot", middleware.AdminAuth(), middleware.DisableCache())
		telegramBotAdmin.GET("/config", controller.GetTelegramBotConfig)
		telegramBotAdmin.PUT("/config", middleware.RootAuth(), middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), controller.SaveTelegramBotConfig)
		telegramBotAdmin.GET("/trial/config", controller.GetTelegramBotTrialConfig)
		telegramBotAdmin.GET("/trial/claims", controller.ListTelegramBotTrialClaims)
		telegramBotAdmin.PUT("/trial/config", middleware.RootAuth(), middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), controller.SaveTelegramBotTrialConfig)
		telegramBotAdmin.POST("/test", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("telegram-bot-test"), controller.TestTelegramBot)
		// :env separates test vs prod URLs so the operator can register each
		// in Pancake's matching webhook slot; handler enforces env match.
		apiRouter.POST("/waffo-pancake/webhook/:env", anonymousRequestBodyLimit, controller.WaffoPancakeWebhook)

		// Universal secure verification routes
		apiRouter.GET("/verify/methods", middleware.UserAuth(), middleware.DisableCache(), controller.GetVerificationMethods)
		apiRouter.POST("/verify", middleware.UserAuth(), middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.UniversalVerify)

		userRoute := apiRouter.Group("/user")
		{
			userRoute.POST("/auth/refresh", middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), middleware.DisableCache(), controller.RefreshAuth)
			userRoute.POST("/auth/logout", middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), middleware.DisableCache(), controller.AuthLogout)
			userRoute.POST("/register", middleware.CriticalRateLimit(), anonymousRequestBodyLimit, controller.Register)
			userRoute.GET("/login/encryption-key", middleware.DisableCache(), controller.GetPasswordEncryptionKey)
			userRoute.POST("/login", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, middleware.TurnstileCheck(), controller.Login)
			userRoute.POST("/login/2fa", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.Verify2FALogin)
			userRoute.POST("/login/verify", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.VerifyLogin)
			userRoute.POST("/login/passkey/begin", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.LoginPasskeyBegin)
			userRoute.POST("/login/passkey/finish", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.LoginPasskeyFinish)
			userRoute.POST("/passkey/login/begin", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.PasskeyLoginBegin)
			userRoute.POST("/passkey/login/finish", middleware.CriticalRateLimit(), middleware.DisableCache(), anonymousRequestBodyLimit, controller.PasskeyLoginFinish)
			//userRoute.POST("/tokenlog", middleware.CriticalRateLimit(), controller.TokenLog)
			userRoute.POST("/epay/notify", anonymousRequestBodyLimit, controller.EpayNotify)
			userRoute.GET("/epay/notify", controller.EpayNotify)
			userRoute.POST("/epay/gateway/:id/notify", anonymousRequestBodyLimit, controller.EpayNotifyByGateway)
			userRoute.GET("/epay/gateway/:id/notify", controller.EpayNotifyByGateway)
			userRoute.GET("/groups", controller.GetUserGroups)

			selfRoute := userRoute.Group("/")
			selfRoute.Use(middleware.DisableCache(), middleware.UserAuth())
			{
				selfRoute.GET("/sessions", middleware.DisableCache(), controller.GetLoginSessions)
				registerDashboardWrite(selfRoute, http.MethodDelete, "/sessions/:sid", "/sessions/:sid/revoke", middleware.DisableCache(), controller.DeleteLoginSession)
				selfRoute.POST("/sessions/revoke-others", middleware.DisableCache(), controller.RevokeOtherLoginSessions)
				selfRoute.GET("/self/groups", controller.GetUserGroups)
				groupWatches := selfRoute.Group("/self/group-watches", controller.GroupWatchBrowserSession)
				groupWatches.GET("", controller.GetGroupWatches)
				groupWatches.POST("", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("group-watches"), anonymousRequestBodyLimit, controller.SetGroupWatch)
				groupWatches.POST("/read", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("group-watches"), anonymousRequestBodyLimit, controller.MarkGroupWatchEventsRead)
				selfRoute.GET("/self/group-health", controller.GetUserGroupHealth)
				selfRoute.GET("/self", controller.GetSelf)
				telegramBotSelf := selfRoute.Group("/self/telegram-bot")
				telegramBotSelf.GET("", controller.GetTelegramBotStatus)
				telegramBotSelf.GET("/trial", controller.GetTelegramBotTrialStatus)
				telegramBotSelf.PUT("/preferences", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("telegram-bot-settings"), controller.UpdateTelegramBotPreferences)
				telegramBotSelf.POST("/disconnect", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("telegram-bot-settings"), controller.DisconnectTelegramBot)
				telegramBotSelf.POST("/test", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("telegram-bot-test"), controller.TestTelegramBot)
				telegramBotSelf.POST("/recovery", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("telegram-bot-connect"), controller.StartTelegramBotRecovery)
				telegramBotSelf.POST("/recovery/confirm", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("telegram-bot-connect"), controller.ConfirmTelegramBotRecovery)
				selfRoute.GET("/models", controller.GetUserModels)
				selfRoute.GET("/intelligence-check", controller.GetIntelligenceUserTest)
				selfRoute.POST("/intelligence-check/grade", middleware.UserCriticalRateLimit("intelligence-test"), controller.GradeIntelligenceUserTest)
				selfRoute.PUT("/self", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.UpdateSelf)
				registerDashboardWrite(selfRoute, http.MethodDelete, "/self", "/self/close", middleware.DisableCache(), controller.DeleteSelf)
				accessTokenRoute := selfRoute.Group("/access_tokens")
				accessTokenRoute.Use(middleware.DisableCache())
				{
					accessTokenRoute.GET("", controller.ListAccessTokens)
					accessTokenRoute.GET("/catalog", controller.GetAccessTokenCatalog)
					accessTokenRoute.GET("/scopes", controller.GetAccessTokenScopes)
					accessTokenRoute.POST("", middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("access-token"), controller.CreateAccessToken)
					registerDashboardWrite(accessTokenRoute, http.MethodPatch, "/:id", "/:id/update", middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("access-token"), controller.UpdateAccessToken)
					registerDashboardWrite(accessTokenRoute, http.MethodDelete, "/:id", "/:id/delete", middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("access-token"), controller.DeleteAccessToken)
					registerDashboardWrite(accessTokenRoute, http.MethodDelete, "/legacy", "/legacy/revoke", middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("access-token"), controller.RevokeLegacyAccessToken)
				}
				selfRoute.GET("/passkey", controller.PasskeyStatus)
				selfRoute.POST("/passkey/register/begin", middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.PasskeyRegisterBegin)
				selfRoute.POST("/passkey/register/finish", middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.PasskeyRegisterFinish)
				selfRoute.POST("/passkey/verify/begin", middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.PasskeyVerifyBegin)
				selfRoute.POST("/passkey/verify/finish", middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.PasskeyVerifyFinish)
				registerDashboardWrite(selfRoute, http.MethodDelete, "/passkey", "/passkey/remove", middleware.DisableCache(), controller.PasskeyDelete)
				selfRoute.GET("/aff", controller.GetAffCode)
				selfRoute.GET("/topup/info", controller.GetTopUpInfo)
				selfRoute.GET("/topup/self", controller.GetUserTopUps)
				selfRoute.POST("/topup", middleware.CriticalRateLimit(), controller.TopUp)
				selfRoute.POST("/pay", middleware.CriticalRateLimit(), controller.RequestEpay)
				selfRoute.POST("/amount", controller.RequestAmount)
				selfRoute.POST("/stripe/pay", middleware.CriticalRateLimit(), controller.RequestStripePay)
				selfRoute.POST("/stripe/amount", controller.RequestStripeAmount)
				selfRoute.POST("/creem/pay", middleware.CriticalRateLimit(), controller.RequestCreemPay)
				selfRoute.POST("/waffo/amount", controller.RequestWaffoAmount)
				selfRoute.POST("/waffo/pay", middleware.CriticalRateLimit(), controller.RequestWaffoPay)
				selfRoute.POST("/waffo-pancake/amount", controller.RequestWaffoPancakeAmount)
				selfRoute.POST("/waffo-pancake/pay", middleware.CriticalRateLimit(), controller.RequestWaffoPancakePay)
				selfRoute.POST("/aff_transfer", middleware.UserCriticalRateLimit("aff-transfer"), controller.TransferAffQuota)
				selfRoute.GET("/affiliate_rebate", controller.GetAffiliateRebate)
				selfRoute.POST("/affiliate_rebate/claim", middleware.UserCriticalRateLimit("aff-transfer"), controller.ClaimAffiliateRebate)
				cashRoute := selfRoute.Group("/affiliate_cash", middleware.DisableCache())
				cashRoute.GET("", controller.GetAffiliateCashSummary)
				cashRoute.GET("/ledger", controller.GetAffiliateCashLedger)
				cashRoute.POST("/exchange/preview", controller.PreviewAffiliateCashExchange)
				cashRoute.POST("/exchange", middleware.UserCriticalRateLimit("aff-transfer"), controller.ExchangeAffiliateCash)
				cashRoute.GET("/withdrawals", controller.GetMyAffiliateWithdrawals)
				cashRoute.POST("/withdrawals/preview", controller.PreviewAffiliateWithdrawal)
				cashRoute.POST("/withdrawals", middleware.UserCriticalRateLimit("aff-withdraw"), controller.CreateAffiliateWithdrawal)
				cashRoute.POST("/withdrawals/:id/cancel", middleware.UserCriticalRateLimit("aff-withdraw"), controller.CancelAffiliateWithdrawal)
				selfRoute.PUT("/setting", controller.UpdateUserSetting)

				// 2FA routes
				selfRoute.GET("/2fa/status", controller.Get2FAStatus)
				selfRoute.POST("/2fa/setup", middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.Setup2FA)
				selfRoute.POST("/2fa/enable", middleware.UserCriticalRateLimit("security-verification"), middleware.DisableCache(), controller.Enable2FA)
				selfRoute.POST("/2fa/disable", middleware.DisableCache(), controller.Disable2FA)
				selfRoute.POST("/2fa/backup_codes", middleware.DisableCache(), controller.RegenerateBackupCodes)

				// Check-in routes
				selfRoute.GET("/checkin", controller.GetCheckinStatus)
				selfRoute.POST("/checkin", middleware.TurnstileCheck(), controller.DoCheckin)

				// 福利中心路由
				selfRoute.GET("/welfare/wheel", middleware.DisableCache(), controller.GetWelfareWheel)
				selfRoute.GET("/welfare/wheel/result", middleware.DisableCache(), controller.GetWelfareWheelDrawResult)
				selfRoute.GET("/welfare/wheel/prizes", middleware.DisableCache(), controller.ListMyWelfareWheelPrizes)
				selfRoute.POST("/welfare/wheel/prizes/:id/redeem", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("welfare-prize-redeem"), middleware.DisableCache(), controller.RedeemMyWelfareWheelPrize)
				selfRoute.POST("/welfare/wheel", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("welfare-wheel"), middleware.DisableCache(), controller.DoWelfareWheelDraw)

				// Custom OAuth bindings
				selfRoute.GET("/oauth/bindings", controller.GetUserOAuthBindings)
				registerDashboardWrite(selfRoute, http.MethodDelete, "/oauth/bindings/:provider_id", "/oauth/bindings/:provider_id/unbind", controller.UnbindCustomOAuth)
			}

			adminRoute := userRoute.Group("/")
			adminRoute.Use(middleware.AdminAuth())
			{
				adminRoute.GET("/", controller.GetAllUsers)
				adminRoute.GET("/topup", controller.GetAllTopUps)
				adminRoute.POST("/topup/complete", controller.AdminCompleteTopUp)
				adminRoute.GET("/search", controller.SearchUsers)
				adminRoute.GET("/checkin/admin", controller.AdminGetCheckinRecords)
				adminRoute.GET("/affiliate/summary", controller.AdminGetAffiliateSummary)
				adminRoute.GET("/affiliate/inviters", controller.AdminGetAffiliateInviters)
				adminRoute.GET("/affiliate/inviters/:id", controller.AdminGetAffiliateInviter)
				adminRoute.GET("/affiliate/claims", controller.AdminGetAffiliateClaims)
				adminCashRoute := adminRoute.Group("/affiliate/cash", middleware.DisableCache())
				adminCashRoute.GET("/settings", controller.AdminGetAffiliateCashSettings)
				adminCashRoute.GET("/summary", controller.AdminGetAffiliateCashTotals)
				adminCashRoute.PUT("/settings", middleware.RootAuth(), controller.AdminSaveAffiliateCashSettings)
				adminCashRoute.GET("/withdrawals", controller.AdminGetAffiliateWithdrawals)
				adminCashRoute.GET("/withdrawals/:id", controller.AdminGetAffiliateWithdrawal)
				adminCashRoute.POST("/withdrawals/:id/action", middleware.UserCriticalRateLimit("aff-withdraw-admin"), controller.AdminActOnAffiliateWithdrawal)
				adminRoute.GET("/:id/oauth/bindings", controller.GetUserOAuthBindingsByAdmin)
				registerDashboardWrite(adminRoute, http.MethodDelete, "/:id/oauth/bindings/:provider_id", "/:id/oauth/bindings/:provider_id/unbind", controller.UnbindCustomOAuthByAdmin)
				registerDashboardWrite(adminRoute, http.MethodDelete, "/:id/bindings/:binding_type", "/:id/bindings/:binding_type/clear", controller.AdminClearUserBinding)
				adminRoute.GET("/:id", controller.GetUser)
				adminRoute.POST("/", controller.CreateUser)
				adminRoute.POST("/manage", controller.ManageUser)
				adminRoute.PUT("/", controller.UpdateUser)
				registerDashboardWrite(adminRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteUser)
				registerDashboardWrite(adminRoute, http.MethodDelete, "/:id/reset_passkey", "/:id/reset_passkey", controller.AdminResetPasskey)

				// Admin 2FA routes
				adminRoute.GET("/2fa/stats", controller.Admin2FAStats)
				registerDashboardWrite(adminRoute, http.MethodDelete, "/:id/2fa", "/:id/2fa/disable", controller.AdminDisable2FA)
			}
		}

		// Subscription billing (plans, purchase, admin management)
		subscriptionRoute := apiRouter.Group("/subscription")
		subscriptionRoute.Use(middleware.UserAuth())
		{
			subscriptionRoute.GET("/plans", controller.GetSubscriptionPlans)
			subscriptionRoute.GET("/self", controller.GetSubscriptionSelf)
			subscriptionRoute.PUT("/self/preference", controller.UpdateSubscriptionPreference)
			subscriptionRoute.POST("/balance/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestBalancePay)
			subscriptionRoute.POST("/epay/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestEpay)
			subscriptionRoute.POST("/stripe/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestStripePay)
			subscriptionRoute.POST("/creem/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestCreemPay)
			subscriptionRoute.POST("/waffo-pancake/pay", middleware.CriticalRateLimit(), controller.SubscriptionRequestWaffoPancakePay)
		}
		subscriptionAdminRoute := apiRouter.Group("/subscription/admin")
		subscriptionAdminRoute.Use(middleware.AdminAuth())
		{
			subscriptionAdminRoute.GET("/plans", controller.AdminListSubscriptionPlans)
			subscriptionAdminRoute.POST("/plans", controller.AdminCreateSubscriptionPlan)
			subscriptionAdminRoute.PUT("/plans/:id", controller.AdminUpdateSubscriptionPlan)
			registerDashboardWrite(subscriptionAdminRoute, http.MethodPatch, "/plans/:id", "/plans/:id/status", controller.AdminUpdateSubscriptionPlanStatus)
			subscriptionAdminRoute.POST("/bind", controller.AdminBindSubscription)
			subscriptionAdminRoute.POST("/plans/:id/subscriptions/reset", controller.AdminResetPlanSubscriptions)

			// User subscription management (admin)
			subscriptionAdminRoute.GET("/users/:id/subscriptions", controller.AdminListUserSubscriptions)
			subscriptionAdminRoute.POST("/users/:id/subscriptions", controller.AdminCreateUserSubscription)
			subscriptionAdminRoute.POST("/users/:id/subscriptions/reset", controller.AdminResetUserSubscriptionsByPlan)
			subscriptionAdminRoute.POST("/user_subscriptions/:id/invalidate", controller.AdminInvalidateUserSubscription)
			registerDashboardWrite(subscriptionAdminRoute, http.MethodDelete, "/user_subscriptions/:id", "/user_subscriptions/:id/delete", controller.AdminDeleteUserSubscription)
		}

		// Subscription payment callbacks (no auth)
		apiRouter.POST("/subscription/epay/notify", anonymousRequestBodyLimit, controller.SubscriptionEpayNotify)
		apiRouter.GET("/subscription/epay/notify", controller.SubscriptionEpayNotify)
		apiRouter.GET("/subscription/epay/return", controller.SubscriptionEpayReturn)
		apiRouter.POST("/subscription/epay/return", anonymousRequestBodyLimit, controller.SubscriptionEpayReturn)
		apiRouter.POST("/subscription/epay/gateway/:id/notify", anonymousRequestBodyLimit, controller.SubscriptionEpayNotifyByGateway)
		apiRouter.GET("/subscription/epay/gateway/:id/notify", controller.SubscriptionEpayNotifyByGateway)
		apiRouter.GET("/subscription/epay/gateway/:id/return", controller.SubscriptionEpayReturnByGateway)
		apiRouter.POST("/subscription/epay/gateway/:id/return", anonymousRequestBodyLimit, controller.SubscriptionEpayReturnByGateway)

		// 工单正文与截图都只允许浏览器会话，读取附件同样校验所属用户。
		supportRoute := apiRouter.Group("/support/tickets", middleware.UserAuth(), middleware.DisableCache())
		{
			supportRoute.GET("", controller.ListSupportTickets)
			supportRoute.GET("/reminders", controller.GetUserSupportTicketReminders)
			supportRoute.GET("/:id", controller.GetSupportTicket)
			supportRoute.POST("/:id/read", middleware.SessionCookieOriginGuard(), middleware.SupportTicketReadRateLimit(), controller.MarkUserSupportTicketRead)
			supportRoute.GET("/:id/attachments/:attachment_id", controller.DownloadSupportTicketAttachment)
			supportRoute.POST("", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.CreateSupportTicket)
			supportRoute.POST("/:id/messages", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.ReplySupportTicket)
			supportRoute.POST("/:id/close", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.CloseSupportTicket)
		}
		supportAdminRoute := apiRouter.Group("/support/admin/tickets", middleware.AdminAuth(), middleware.DisableCache())
		{
			supportAdminRoute.GET("", controller.AdminListSupportTickets)
			supportAdminRoute.GET("/reminders", controller.AdminGetSupportTicketReminders)
			supportAdminRoute.POST("/batch-delete", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.AdminBatchDeleteSupportTickets)
			supportAdminRoute.POST("/batch-status", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.AdminBatchSetSupportTicketStatus)
			supportAdminRoute.GET("/:id", controller.AdminGetSupportTicket)
			supportAdminRoute.POST("/:id/read", middleware.SessionCookieOriginGuard(), middleware.SupportTicketReadRateLimit(), controller.AdminMarkSupportTicketRead)
			supportAdminRoute.GET("/:id/attachments/:attachment_id", controller.AdminDownloadSupportTicketAttachment)
			supportAdminRoute.POST("/:id/messages", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.AdminReplySupportTicket)
			supportAdminRoute.POST("/:id/status", middleware.SessionCookieOriginGuard(), middleware.UserCriticalRateLimit("support-ticket-write"), controller.AdminSetSupportTicketStatus)
		}

		// Invoice center
		invoiceRoute := apiRouter.Group("/invoice")
		invoiceRoute.Use(middleware.UserAuth())
		{
			invoiceRoute.GET("/config", controller.GetInvoiceConfig)
			invoiceRoute.GET("/summary", controller.GetInvoiceSummary)
			invoiceRoute.GET("/orders", controller.GetInvoiceableOrders)
			invoiceRoute.GET("/self", controller.GetUserInvoices)
			invoiceRoute.GET("/self/:id", controller.GetUserInvoice)
			invoiceRoute.POST("", middleware.CriticalRateLimit(), controller.CreateInvoice)
			invoiceRoute.POST("/:id/pay", middleware.CriticalRateLimit(), controller.PayInvoice)
			invoiceRoute.POST("/:id/cancel", controller.CancelInvoice)
			invoiceRoute.GET("/:id/file", controller.DownloadInvoiceFile)
		}
		invoiceAdminRoute := apiRouter.Group("/invoice/admin")
		invoiceAdminRoute.Use(middleware.AdminAuth())
		{
			invoiceAdminRoute.GET("", controller.AdminListInvoices)
			invoiceAdminRoute.GET("/:id", controller.AdminGetInvoice)
			invoiceAdminRoute.POST("/:id/file", controller.AdminUploadInvoiceFile)
			invoiceAdminRoute.POST("/:id/issue", controller.AdminIssueInvoice)
			invoiceAdminRoute.POST("/:id/reject", controller.AdminRejectInvoice)
			invoiceAdminRoute.POST("/:id/delete", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.AdminDeleteInvoice)
			invoiceAdminRoute.POST("/batch/delete", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.AdminBatchDeleteInvoices)
		}
		// Invoice tax payment callbacks (no auth)
		apiRouter.POST("/invoice/epay/notify", anonymousRequestBodyLimit, controller.InvoiceEpayNotify)
		apiRouter.GET("/invoice/epay/notify", controller.InvoiceEpayNotify)
		apiRouter.POST("/invoice/epay/gateway/:id/notify", anonymousRequestBodyLimit, controller.InvoiceEpayNotifyByGateway)
		apiRouter.GET("/invoice/epay/gateway/:id/notify", controller.InvoiceEpayNotifyByGateway)

		optionRoute := apiRouter.Group("/option")
		optionRoute.Use(middleware.RootAuth())
		{
			optionRoute.GET("/", controller.GetOptions)
			optionRoute.GET("/request_policy", controller.GetRequestPolicy)
			optionRoute.GET("/intelligence_check/models", controller.GetIntelligenceCheckModels)
			optionRoute.POST("/intelligence_check/run", controller.RunIntelligenceChecksNow)
			optionRoute.POST("/intelligence_check/clear", controller.ClearIntelligenceChecks)
			optionRoute.POST("/channel_status/cache/clear", controller.ClearChannelStatusCache)
			registerDashboardWrite(optionRoute, http.MethodPatch, "/request_policy", "/request_policy", controller.UpdateRequestPolicy)
			optionRoute.PUT("/", controller.UpdateOption)
			optionRoute.GET("/group/rename", controller.GetGroupRename)
			optionRoute.POST("/group/rename", middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), controller.RenameGroup)
			optionRoute.DELETE("/group/rename", middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), controller.CancelGroupRename)
			optionRoute.PUT("/passkey/domains", controller.UpdatePasskeyDomains)
			optionRoute.GET("/model_pricing", controller.GetModelPricingConfig)
			optionRoute.GET("/model_pricing/issues", controller.GetModelPricingIssues)
			registerDashboardWrite(optionRoute, http.MethodPatch, "/model_pricing", "/model_pricing", controller.UpdateModelPricingConfig)
			optionRoute.POST("/model_pricing/convert", controller.PreviewModelPricingConversion)
			optionRoute.POST("/model_pricing/preview", controller.PreviewModelPricing)
			optionRoute.POST("/payment_compliance", controller.ConfirmPaymentCompliance)
			optionRoute.POST("/epay/probe", controller.ProbeEpaySettings)
			optionRoute.GET("/channel_affinity_cache", controller.GetChannelAffinityCacheStats)
			registerDashboardWrite(optionRoute, http.MethodDelete, "/channel_affinity_cache", "/channel_affinity_cache/clear", controller.ClearChannelAffinityCache)
			optionRoute.POST("/rest_model_ratio", controller.ResetModelRatio)
			optionRoute.GET("/waffo-pancake/catalog", controller.ListWaffoPancakeCatalog)
			optionRoute.POST("/waffo-pancake/pair", controller.CreateWaffoPancakePair)
			optionRoute.POST("/waffo-pancake/save", controller.SaveWaffoPancake)
			optionRoute.POST("/waffo-pancake/subscription-product", controller.CreateWaffoPancakeSubscriptionProduct)
			optionRoute.GET("/waffo-pancake/subscription-product-options", controller.ListWaffoPancakeSubscriptionProductOptions)
		}

		// Custom OAuth provider management (root only)
		customOAuthRoute := apiRouter.Group("/custom-oauth-provider")
		customOAuthRoute.Use(middleware.RootAuth())
		{
			customOAuthRoute.POST("/discovery", controller.FetchCustomOAuthDiscovery)
			customOAuthRoute.GET("/", controller.GetCustomOAuthProviders)
			customOAuthRoute.GET("/:id", controller.GetCustomOAuthProvider)
			customOAuthRoute.POST("/", controller.CreateCustomOAuthProvider)
			customOAuthRoute.PUT("/:id", controller.UpdateCustomOAuthProvider)
			registerDashboardWrite(customOAuthRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteCustomOAuthProvider)
		}
		performanceRoute := apiRouter.Group("/performance")
		performanceRoute.Use(middleware.RootAuth())
		{
			performanceRoute.GET("/stats", controller.GetPerformanceStats)
			registerDashboardWrite(performanceRoute, http.MethodDelete, "/disk_cache", "/disk_cache/clear", controller.ClearDiskCache)
			performanceRoute.POST("/reset_stats", controller.ResetPerformanceStats)
			performanceRoute.POST("/gc", controller.ForceGC)
			performanceRoute.GET("/logs", controller.GetLogFiles)
			registerDashboardWrite(performanceRoute, http.MethodDelete, "/logs", "/logs/clear", controller.CleanupLogFiles)
		}
		ratioSyncRoute := apiRouter.Group("/ratio_sync")
		ratioSyncRoute.Use(middleware.RootAuth())
		{
			ratioSyncRoute.GET("/channels", controller.GetSyncableChannels)
			ratioSyncRoute.POST("/fetch", controller.FetchUpstreamRatios)
		}
		taskPluginRoute := apiRouter.Group("/plugin/task")
		taskPluginRoute.Use(middleware.RootAuth())
		{
			taskPluginRoute.GET("", controller.ListTaskPlugins)
			taskPluginRoute.POST("", controller.UploadTaskPlugin)
			taskPluginRoute.PUT("", controller.UploadTaskPlugin)
			taskPluginRoute.GET("/runtime/status", controller.GetTaskPluginRuntime)
			taskPluginRoute.GET("/marketplace/sources", controller.GetTaskPluginMarketplaceSources)
			taskPluginRoute.PUT("/marketplace/sources", controller.UpdateTaskPluginMarketplaceSources)
			taskPluginRoute.GET("/:key", controller.GetTaskPlugin)
			taskPluginRoute.GET("/:key/icon", controller.GetTaskPluginIcon)
			taskPluginRoute.GET("/:key/versions", controller.GetTaskPluginVersions)
			taskPluginRoute.POST("/:key/activate", controller.ActivateTaskPlugin)
			taskPluginRoute.POST("/:key/status", controller.SetTaskPluginStatus)
			taskPluginRoute.POST("/:key/dryrun", controller.DryRunTaskPlugin)
			registerDashboardWrite(taskPluginRoute, http.MethodDelete, "/:key/versions/:version", "/:key/versions/:version/delete", controller.DeleteTaskPluginVersion)
		}
		handlePermissionRoute(apiRouter.Group("", middleware.AdminAuth()), http.MethodGet, "/task_plugin_options", authz.TaskPluginBind, controller.GetTaskPluginOptions)
		// Channel editors read the instances to bind them; changing them is
		// plugin management, as installing a plugin is.
		handlePermissionRoute(apiRouter.Group("", middleware.AdminAuth()), http.MethodGet, "/request_plugin/instances", authz.TaskPluginBind, controller.GetRequestPluginInstances)
		requestPluginRoute := apiRouter.Group("/request_plugin")
		requestPluginRoute.Use(middleware.RootAuth())
		{
			requestPluginRoute.PUT("/instances", controller.UpdateRequestPluginInstances)
			requestPluginRoute.POST("/dry_run", controller.DryRunRequestPlugins)
			requestPluginRoute.GET("/claude_refusal", middleware.DisableCache(), controller.GetClaudeRefusalConfig)
			requestPluginRoute.PUT("/claude_refusal", middleware.DisableCache(), middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), controller.SaveClaudeRefusalConfig)
		}
		registerChannelRoutes(apiRouter)
		registerAuthzRoutes(apiRouter)
		tokenRoute := apiRouter.Group("/token")
		tokenRoute.Use(middleware.UserAuth())
		tokenRoute.Use(middleware.TokenOperationAudit())
		{
			tokenRoute.GET("/", controller.GetAllTokens)
			tokenRoute.GET("/search", middleware.SearchRateLimit(), controller.SearchTokens)
			tokenRoute.GET("/auto-groups", controller.GetTokenAutoGroups)
			tokenRoute.GET("/:id", controller.GetToken)
			tokenRoute.GET("/:id/usage", middleware.DisableCache(), controller.OwnKeyUsage(false))
			tokenRoute.GET("/:id/usage/export", middleware.DisableCache(), controller.OwnKeyUsage(true))
			tokenRoute.POST("/:id/key", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.GetTokenKey)
			tokenRoute.POST("/", controller.AddToken)
			tokenRoute.PUT("/", controller.UpdateToken)
			registerDashboardWrite(tokenRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteToken)
			tokenRoute.POST("/batch", controller.DeleteTokenBatch)
			tokenRoute.POST("/batch/keys", middleware.CriticalRateLimit(), middleware.DisableCache(), controller.GetTokenKeysBatch)
		}

		keyUsageRoute := apiRouter.Group("/key-usage", middleware.DisableCache())
		{
			keyUsageRoute.GET("/settings", middleware.PublicKeyUsageSettingsRateLimit(), controller.GetPublicKeyUsageSettings)
			keyUsageRoute.GET("/", controller.PublicKeyUsage(false))
			keyUsageRoute.GET("/export", controller.PublicKeyUsage(true))
			// 拒绝跨源预检，避免请求落入中继的通用跨域处理。
			for _, path := range []string{"/settings", "/", "/export"} {
				keyUsageRoute.OPTIONS(path, func(c *gin.Context) {
					c.Header("Allow", http.MethodGet)
					c.Status(http.StatusMethodNotAllowed)
				})
			}
		}

		usageRoute := apiRouter.Group("/usage")
		usageRoute.Use(middleware.CORS(), middleware.CriticalRateLimit())
		{
			tokenUsageRoute := usageRoute.Group("/token")
			tokenUsageRoute.Use(middleware.TokenAuthReadOnly())
			{
				tokenUsageRoute.GET("/", controller.GetTokenUsage)
			}
		}

		redemptionRoute := apiRouter.Group("/redemption")
		redemptionRoute.Use(middleware.AdminAuth())
		{
			redemptionRoute.GET("/", controller.GetAllRedemptions)
			redemptionRoute.GET("/search", controller.SearchRedemptions)
			redemptionRoute.POST("/search", middleware.DisableCache(), controller.SearchRedemptions)
			redemptionRoute.GET("/:id", controller.GetRedemption)
			redemptionRoute.POST("/", controller.AddRedemption)
			redemptionRoute.POST("/batch", controller.DeleteRedemptionBatch)
			redemptionRoute.PUT("/", controller.UpdateRedemption)
			registerDashboardWrite(redemptionRoute, http.MethodDelete, "/invalid", "/invalid/clear", controller.DeleteInvalidRedemption)
			registerDashboardWrite(redemptionRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteRedemption)
		}
		welfarePrizeAdminRoute := apiRouter.Group("/welfare/admin/prizes", middleware.AdminAuth(), middleware.DisableCache())
		{
			welfarePrizeAdminRoute.GET("", controller.AdminGetWelfareWheelPrizes)
			welfarePrizeAdminRoute.GET("/draws", controller.AdminListWelfareWheelDraws)
			welfarePrizeAdminRoute.PUT("", controller.AdminSaveWelfareWheelPrizes)
		}
		handlePermissionRoute(apiRouter.Group("", middleware.DisableCache(), middleware.AdminAuth()), http.MethodGet, "/audit", authz.AuditRead, controller.GetAuditLogs)
		apiRouter.GET("/audit/self", middleware.DisableCache(), middleware.UserAuth(), controller.GetAuditLogs)
		logRoute := apiRouter.Group("/log")
		logRoute.GET("/", middleware.AdminAuth(), controller.GetAllLogs)
		logRoute.GET("/stat", middleware.AdminAuth(), controller.GetLogsStat)
		logRoute.GET("/self/stat", middleware.UserAuth(), controller.GetLogsSelfStat)
		logRoute.GET("/channel_affinity_usage_cache", middleware.AdminAuth(), controller.GetChannelAffinityUsageCacheStats)
		logRoute.GET("/search", middleware.AdminAuth(), controller.SearchAllLogs)
		logRoute.GET("/self", middleware.UserAuth(), controller.GetUserLogs)
		logRoute.GET("/export", middleware.AdminAuth(), controller.ExportAllLogs)
		logRoute.GET("/self/export", middleware.UserAuth(), controller.ExportUserLogs)
		logRoute.GET("/self/search", middleware.UserAuth(), middleware.SearchRateLimit(), controller.SearchUserLogs)

		systemTaskRoute := apiRouter.Group("/system-task")
		systemTaskRoute.Use(middleware.RootAuth())
		{
			systemTaskRoute.POST("/log-cleanup", controller.CreateLogCleanupSystemTask)
			systemTaskRoute.GET("/list", controller.ListSystemTasks)
			registerDashboardWrite(systemTaskRoute, http.MethodDelete, "/history", "/history/clear", controller.DeleteSystemTaskHistory)
			systemTaskRoute.GET("/current", controller.GetCurrentSystemTask)
			systemTaskRoute.GET("/:task_id", controller.GetSystemTask)
		}
		systemInfoRoute := apiRouter.Group("/system-info")
		systemInfoRoute.Use(middleware.RootAuth())
		{
			systemInfoRoute.GET("/instances", controller.ListSystemInstances)
			systemInfoRoute.GET("/sync", controller.GetNodeSync)
			registerDashboardWrite(systemInfoRoute, http.MethodDelete, "/stale-instances", "/stale-instances/clear", controller.DeleteStaleSystemInstances)
			registerDashboardWrite(systemInfoRoute, http.MethodDelete, "/instances/:node_name", "/instances/:node_name/delete", controller.DeleteStaleSystemInstance)
		}

		dataRoute := apiRouter.Group("/data")
		dataRoute.GET("/perf-metrics/summary", middleware.DisableCache(), middleware.AdminAuth(), controller.GetDashboardPerfMetricsSummary)
		dataRoute.GET("/", middleware.AdminAuth(), controller.GetAllQuotaDates)
		dataRoute.GET("/users", middleware.AdminAuth(), controller.GetQuotaDatesByUser)
		dataRoute.GET("/self", middleware.UserAuth(), controller.GetUserQuotaDates)
		dataRoute.GET("/flow", middleware.AdminAuth(), controller.GetAllFlowQuotaDates)
		dataRoute.GET("/flow/self", middleware.UserAuth(), controller.GetUserFlowQuotaDates)

		logRoute.Use(middleware.CORS(), middleware.CriticalRateLimit())
		{
			logRoute.GET("/token", middleware.TokenAuthReadOnly(), controller.GetLogByKey)
		}
		groupRoute := apiRouter.Group("/group")
		groupRoute.Use(middleware.AdminAuth())
		{
			groupRoute.GET("/", controller.GetGroups)
		}

		prefillGroupRoute := apiRouter.Group("/prefill_group")
		prefillGroupRoute.Use(middleware.AdminAuth())
		{
			prefillGroupRoute.GET("/", controller.GetPrefillGroups)
			prefillGroupRoute.POST("/", controller.CreatePrefillGroup)
			prefillGroupRoute.PUT("/", controller.UpdatePrefillGroup)
			registerDashboardWrite(prefillGroupRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeletePrefillGroup)
		}

		mjRoute := apiRouter.Group("/mj")
		mjRoute.GET("/self", middleware.UserAuth(), controller.GetUserMidjourney)
		mjRoute.GET("/", middleware.AdminAuth(), controller.GetAllMidjourney)

		taskRoute := apiRouter.Group("/task")
		{
			taskRoute.GET("/self", middleware.UserAuth(), controller.GetUserTask)
			taskRoute.GET("", middleware.AdminAuth(), controller.GetAllTask)
			taskRoute.GET("/:task_id/artifacts", middleware.UserAuth(), controller.GetDashboardTaskArtifacts)
		}

		vendorRoute := apiRouter.Group("/vendors")
		vendorRoute.Use(middleware.AdminAuth())
		{
			vendorRoute.POST("/operations/preview", controller.PreviewVendorOperation)
			vendorRoute.POST("/operations", controller.ApplyVendorOperation)
			vendorRoute.GET("/", controller.GetAllVendors)
			vendorRoute.GET("/search", controller.SearchVendors)
			vendorRoute.GET("/:id", controller.GetVendorMeta)
			vendorRoute.POST("/", controller.CreateVendorMeta)
			vendorRoute.PUT("/", controller.UpdateVendorMeta)
			registerDashboardWrite(vendorRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteVendorMeta)
		}

		modelsRoute := apiRouter.Group("/models")
		modelsRoute.Use(middleware.AdminAuth())
		{
			modelsRoute.GET("/sync_upstream/preview", controller.SyncUpstreamPreview)
			modelsRoute.POST("/sync_upstream", controller.SyncUpstreamModels)
			modelsRoute.POST("/delete", controller.BatchDeleteModelMeta)
			modelsRoute.GET("/missing", controller.GetMissingModels)
			modelsRoute.GET("/square_usage", controller.GetModelSquareUsage)
			modelsRoute.GET("/", controller.GetAllModelsMeta)
			modelsRoute.GET("/search", controller.SearchModelsMeta)
			modelsRoute.GET("/:id", controller.GetModelMeta)
			modelsRoute.POST("/", controller.CreateModelMeta)
			modelsRoute.PUT("/", controller.UpdateModelMeta)
			registerDashboardWrite(modelsRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteModelMeta)
		}

		// Deployments (model deployment management)
		deploymentsRoute := apiRouter.Group("/deployments")
		deploymentsRoute.Use(middleware.AdminAuth())
		{
			deploymentsRoute.GET("/settings", controller.GetModelDeploymentSettings)
			deploymentsRoute.POST("/settings/test-connection", controller.TestIoNetConnection)
			deploymentsRoute.GET("/", controller.GetAllDeployments)
			deploymentsRoute.GET("/search", controller.SearchDeployments)
			deploymentsRoute.POST("/test-connection", controller.TestIoNetConnection)
			deploymentsRoute.GET("/hardware-types", controller.GetHardwareTypes)
			deploymentsRoute.GET("/locations", controller.GetLocations)
			deploymentsRoute.GET("/available-replicas", controller.GetAvailableReplicas)
			deploymentsRoute.POST("/price-estimation", controller.GetPriceEstimation)
			deploymentsRoute.GET("/check-name", controller.CheckClusterNameAvailability)
			deploymentsRoute.POST("/", controller.CreateDeployment)

			deploymentsRoute.GET("/:id", controller.GetDeployment)
			deploymentsRoute.GET("/:id/logs", controller.GetDeploymentLogs)
			deploymentsRoute.GET("/:id/containers", controller.ListDeploymentContainers)
			deploymentsRoute.GET("/:id/containers/:container_id", controller.GetContainerDetails)
			deploymentsRoute.PUT("/:id", controller.UpdateDeployment)
			deploymentsRoute.PUT("/:id/name", controller.UpdateDeploymentName)
			deploymentsRoute.POST("/:id/extend", controller.ExtendDeployment)
			registerDashboardWrite(deploymentsRoute, http.MethodDelete, "/:id", "/:id/delete", controller.DeleteDeployment)
		}
	}
}
