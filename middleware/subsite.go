package middleware

import (
	"errors"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SubsiteBoundaryFromEnvironment 配置主站显式域名白名单。
func SubsiteBoundaryFromEnvironment() (gin.HandlerFunc, error) {
	config := strings.TrimSpace(os.Getenv("SUBSITE_MAIN_HOSTS"))
	if config == "" {
		return nil, nil
	}
	if !common.SessionCookieSecure {
		return nil, errors.New("SUBSITE_MAIN_HOSTS requires SESSION_COOKIE_SECURE=true")
	}
	commerceEnabled := common.GetEnvOrDefaultBool("SUBSITE_COMMERCE_ENABLED", false)
	mainHosts := map[string]struct{}{}
	for entry := range strings.SplitSeq(config, ",") {
		host, ok := model.NormalizeSubsiteHost(entry)
		if !ok {
			return nil, errors.New("SUBSITE_MAIN_HOSTS must contain only DNS hostnames")
		}
		mainHosts[host] = struct{}{}
	}
	return func(c *gin.Context) {
		// 边缘代理必须保留经验证的 Host，应用不使用外部转发标头定站。
		rawHost := c.Request.Host
		if server, port, err := net.SplitHostPort(rawHost); err == nil && port == "443" {
			rawHost = server
		}
		host, ok := model.NormalizeSubsiteHost(rawHost)
		if !ok {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		request := model.SubsiteRequest{Host: host, CommerceEnabled: commerceEnabled}
		if _, isMain := mainHosts[host]; !isMain {
			if c.Request.Method == http.MethodGet && c.Request.URL.Path == "/.well-known/newapi-subsite" {
				c.Header("Cache-Control", "no-store")
				var domain model.SubsiteDomain
				if err := model.DB.WithContext(c.Request.Context()).Select("txt_value").Where("host = ? AND platform = ? AND status IN ?", host, false, []string{model.SubsitePending, model.SubsiteActive, model.SubsiteDomainDisabled}).Take(&domain).Error; err != nil || domain.TXTValue == "" {
					c.AbortWithStatus(http.StatusNotFound)
					return
				}
				c.Header("X-NewAPI-Subsite-Verification", domain.TXTValue)
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			site, domain, err := model.ResolveSubsiteHost(c.Request.Context(), host)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.Header("Cache-Control", "no-store")
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
			if err != nil || site == nil || site.ID <= 0 {
				c.Header("Cache-Control", "no-store")
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
			request.Site = site
			request.Domain = domain
		}
		c.Request = c.Request.WithContext(model.WithSubsiteRequest(c.Request.Context(), request))
		if request.Site != nil {
			method, route, path := c.Request.Method, c.FullPath(), c.Request.URL.Path
			commercial := SubsiteCommerceAvailable(c)
			relay := commercial && subsiteRelayRoute(method, route, path)
			allowed := subsitePublicOrSecurityRoute(method, route, path, request.Site.Status) ||
				(commercial && subsiteCommerceAPIRoute(method, route))
			if !allowed && !relay && commercial && route == "" {
				// 只交给内部任务插件路由。未命中的请求在前端回退前终止。
				c.Set(SubsitePluginRouteOnlyKey, true)
				relay = true
			}
			if !allowed && !relay {
				c.Header("Cache-Control", "no-store")
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
			if !relay && (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete) &&
				!subsiteBrowserOriginAllowed(c.Request) {
				abortWithWebMessage(c, http.StatusForbidden, "AUTH_ORIGIN_FORBIDDEN", common.NewMessage("Access Forbidden"))
				return
			}
		}
		c.Next()
	}, nil
}

func subsiteBrowserOriginAllowed(request *http.Request) bool {
	origin, ok := requestBrowserOrigin(request)
	return ok && isAllowedSessionOrigin(request, origin)
}

func CurrentSubsite(c *gin.Context) *model.Subsite {
	if c.Request == nil {
		return nil
	}
	request, _ := model.GetSubsiteRequest(c.Request.Context())
	return request.Site
}

func CurrentSubsiteID(c *gin.Context) int {
	if site := CurrentSubsite(c); site != nil {
		return site.ID
	}
	return 0
}

func SubsiteBoundaryEnabled(c *gin.Context) bool {
	_, ok := model.GetSubsiteRequest(c.Request.Context())
	return ok
}

func SubsiteRequestHost(c *gin.Context) string {
	request, _ := model.GetSubsiteRequest(c.Request.Context())
	return request.Host
}

func IsSubsiteMainHost(rawHost string) bool {
	host, ok := model.NormalizeSubsiteHost(rawHost)
	if !ok {
		return false
	}
	for entry := range strings.SplitSeq(os.Getenv("SUBSITE_MAIN_HOSTS"), ",") {
		if mainHost, valid := model.NormalizeSubsiteHost(entry); valid && mainHost == host {
			return true
		}
	}
	return false
}

// SubsiteCommerceAvailable 主站兼容原入口，分站商业操作由平台部署启用且仅限运营中站点。
func SubsiteCommerceAvailable(c *gin.Context) bool {
	request, _ := model.GetSubsiteRequest(c.Request.Context())
	return request.Site == nil || (request.CommerceEnabled && request.Site.Status == model.SubsiteActive)
}

func subsiteRelayRoute(method, route, path string) bool {
	switch method {
	case http.MethodGet:
		switch route {
		case "/v1/models", "/v1/models/:model", "/v1beta/models", "/v1beta/openai/models", "/v1/sub2api/billing", "/v1/responses",
			"/api/usage/token/", "/dashboard/billing/subscription", "/v1/dashboard/billing/subscription", "/dashboard/billing/usage", "/v1/dashboard/billing/usage",
			"/v1/realtime", "/v1/responses/:response_id", "/v1/videos/:task_id", "/v1/videos/:task_id/content",
			"/v1/video/generations/:task_id",
			"/v1/tasks/:key", "/v1/tasks/:key/artifacts", "/v1/tasks/:key/artifacts/:artifact_key/content":
			return true
		}
	case http.MethodHead:
		return route == "/v1/tasks/:key/artifacts/:artifact_key/content"
	case http.MethodPost:
		switch route {
		case "/v1/chat/completions", "/v1/completions", "/v1/messages", "/v1/embeddings",
			"/v1/responses", "/v1/responses/compact", "/v1/images/generations", "/v1/images/edits",
			"/v1/audio/transcriptions", "/v1/audio/translations", "/v1/audio/speech", "/v1/rerank", "/v1/moderations",
			"/v1/tasks/:key", "/v1/videos", "/v1/videos/:video_id/remix", "/v1/video/generations":
			return true
		case "/v1beta/models/*path":
			model, _, ok := strings.Cut(strings.TrimPrefix(path, "/v1beta/models/"), ":")
			return ok && model != "" && !strings.Contains(model, "/") &&
				(path == "/v1beta/models/"+model+":generateContent" || path == "/v1beta/models/"+model+":streamGenerateContent" ||
					path == "/v1beta/models/"+model+":predictLongRunning")
		}
	}
	return false
}

const SubsitePluginRouteOnlyKey = "subsite_plugin_route_only"

func subsiteCommerceAPIRoute(method, route string) bool {
	if method == http.MethodGet {
		switch route {
		case "/api/pricing", "/api/perf-metrics", "/api/perf-metrics/summary", "/api/key-usage/settings", "/api/key-usage/", "/api/key-usage/export", "/api/group-health", "/api/group-health/models":
			return true
		}
	}
	return subsiteCommerceDashboardRoute(method, route) || subsiteAccessTokenManagementRoute(method, route)
}

func subsiteCommerceDashboardRoute(method, route string) bool {
	switch method {
	case http.MethodGet:
		switch route {
		case "/api/subsite-teams", "/api/subsite-teams/:id", "/api/subsite-teams/:id/usage":
			return true
		case "/api/partner/config", "/api/partner/sites":
			return true
		case "/api/invoice/config", "/api/invoice/summary", "/api/invoice/orders":
			return true
		case "/api/perf-metrics", "/api/perf-metrics/summary", "/api/task/self", "/api/task/:task_id/artifacts":
			return true
		case "/api/token/", "/api/token/search", "/api/token/auto-groups", "/api/token/:id", "/api/token/:id/usage", "/api/token/:id/usage/export",
			"/api/user/groups", "/api/user/self/groups", "/api/user/self/group-health", "/api/user/self/group-watches", "/api/user/models", "/api/user/topup/info", "/api/log/self", "/api/log/self/stat", "/api/log/self/search", "/api/data/self", "/api/data/flow/self", "/api/pricing", "/api/group-health", "/api/group-health/models", "/api/user/checkin", "/api/subscription/plans":
			return true
		}
	case http.MethodPost:
		switch route {
		case "/api/subsite-teams", "/api/subsite-teams/:id/members", "/api/subsite-teams/:id/join", "/api/subsite-teams/:id/fund",
			"/api/subsite-teams/:id/close", "/api/subsite-teams/:id/transfer-owner":
			return true
		case "/api/partner/sites":
			return true
		case "/api/invoice", "/api/invoice/:id/pay":
			return true
		case "/api/token/", "/api/token/:id/key", "/api/token/batch", "/api/token/batch/keys", "/api/user/pay", "/api/user/amount", "/api/user/topup", "/api/user/checkin", "/api/subscription/epay/pay", "/api/user/self/group-watches", "/api/user/self/group-watches/read":
			return true
		}
	case http.MethodPut:
		return route == "/api/token/"
	case http.MethodDelete:
		return route == "/api/token/:id"
	}
	return false
}

func subsitePublicOrSecurityRoute(method, route, path, status string) bool {
	if status != model.SubsiteActive && status != model.SubsiteSuspended && status != model.SubsiteClosed {
		return false
	}
	if route == "" && (method == http.MethodGet || method == http.MethodHead) {
		if strings.HasPrefix(path, "/assets/") || strings.HasPrefix(path, "/static/") {
			return true
		}
		path = strings.TrimSuffix(path, "/")
		// 即使商业功能停用，也交给前端处理这些已知页面的跳转。数据接口仍由商业开关控制。
		switch path {
		case "", "/favicon.ico", "/logo.png", "/pay-apple.png", "/pay-card.png", "/pay-google.png", "/waffo-logo-dark.svg", "/waffo-logo-light.svg",
			"/sign-in", "/login", "/otp", "/forgot-password", "/reset", "/user/reset", "/about", "/contact", "/privacy-policy", "/user-agreement",
			"/401", "/403", "/404", "/500", "/503", "/forbidden",
			"/security", "/profile", "/support-tickets", "/system-announcements", "/usage-logs", "/wallet", "/invoice", "/referral", "/partner", "/partner-apply",
			"/dashboard", "/keys", "/pricing", "/key-usage", "/teams", "/health", "/channel-status", "/rankings", "/playground",
			"/console", "/console/personal", "/console/topup", "/console/token", "/console/log", "/console/task", "/console/midjourney", "/console/playground":
			return true
		case "/sign-up", "/register", "/oauth":
			return status == model.SubsiteActive
		}
		if strings.HasPrefix(path, "/pricing/") || strings.HasPrefix(path, "/keys/") || strings.HasPrefix(path, "/dashboard/") || strings.HasPrefix(path, "/usage-logs/") {
			return true
		}
		if status == model.SubsiteActive && subsiteOAuthCallbackPath(path) {
			return true
		}
	}
	if status == model.SubsiteActive {
		if method == http.MethodGet && (route == "/api/verification" || route == "/api/oauth/:provider" || route == "/api/oauth/wechat") {
			return true
		}
		if method == http.MethodPost && (route == "/api/user/register" || route == "/api/oauth/state" || route == "/api/oauth/subsite/enrollment/email" || route == "/api/oauth/subsite/enrollment/complete") {
			return true
		}
	}
	if method == http.MethodGet {
		switch route {
		case "/api/status", "/api/setup", "/api/notice", "/api/home_page_content", "/api/announcements",
			"/api/user-agreement", "/api/privacy-policy", "/api/about", "/api/contact", "/api/user/login/encryption-key", "/api/reset_password":
			return true
		}
	}
	if method == http.MethodPost {
		switch route {
		case "/api/user/login", "/api/user/login/2fa", "/api/user/login/verify", "/api/user/auth/refresh", "/api/user/auth/logout", "/api/user/reset", "/api/announcements/read":
			return true
		}
	}
	return subsiteSecurityRoute(method, route) || subsiteAccountPreferenceRoute(method, route) || subsiteAfterSalesRoute(method, route)
}

func subsiteAccountPreferenceRoute(method, route string) bool {
	return method == http.MethodPut && route == "/api/user/setting"
}

func subsiteOAuthCallbackPath(path string) bool {
	return path == "/oauth/github" || path == "/oauth/google" || path == "/oauth/oidc" || path == "/oauth/linuxdo" || path == "/oauth/wechat" || path == "/oauth/dingtalk"
}

func subsiteSecurityRoute(method, route string) bool {
	switch method {
	case http.MethodGet:
		switch route {
		case "/api/audit/self", "/api/user/access_tokens/scopes":
			return true
		case "/api/user/self", "/api/user/sessions", "/api/user/2fa/status", "/api/verify/methods", "/api/user/self/telegram-bot/trial":
			return true
		}
	case http.MethodPut:
		return route == "/api/user/self"
	case http.MethodDelete:
		return route == "/api/user/sessions/:sid"
	case http.MethodPost:
		switch route {
		case "/api/user/sessions/revoke-others", "/api/user/2fa/setup", "/api/user/2fa/enable", "/api/user/2fa/disable", "/api/user/2fa/backup_codes",
			"/api/verify", "/api/oauth/email/bind/start", "/api/oauth/email/bind/resend", "/api/oauth/email/bind":
			return true
		}
	}
	return false
}

func subsiteAccessTokenManagementRoute(method, route string) bool {
	switch method {
	case http.MethodGet:
		return route == "/api/user/access_tokens" || route == "/api/user/access_tokens/catalog"
	case http.MethodPost:
		return route == "/api/user/access_tokens"
	case http.MethodPatch:
		return route == "/api/user/access_tokens/:id"
	case http.MethodDelete:
		return route == "/api/user/access_tokens/:id"
	}
	return false
}

func subsiteDashboardAllowed(c *gin.Context, user *model.UserBase, credential dashboardCredentialKind) bool {
	siteID := CurrentSubsiteID(c)
	if credential == dashboardCredentialPAT {
		lookup := requestAccessTokenLookup(c)
		if lookup == nil || (lookup.legacy && siteID != 0) || (!lookup.legacy && !lookup.token.IssuedForSite(siteID)) {
			return false
		}
	}
	if user.HomeSiteID == 0 {
		return siteID == 0
	}
	if user.Role != common.RoleCommonUser {
		return false
	}
	method, route := c.Request.Method, c.FullPath()
	if credential == dashboardCredentialPAT {
		if siteID != user.HomeSiteID || method != http.MethodGet || !SubsiteCommerceAvailable(c) {
			return false
		}
		// 分站令牌仅访问本站本人可用的分组、模型与消费记录。具体权限继续由令牌路由校验。
		switch route {
		case "/api/user/self/groups", "/api/user/models", "/api/log/self", "/api/log/self/stat":
			return true
		}
		return false
	}
	if credential != dashboardCredentialInternal {
		return false
	}
	if method == http.MethodDelete && route == "/api/user/access_tokens/legacy" {
		return false
	}
	if subsiteAccessTokenManagementRoute(method, route) {
		return siteID == user.HomeSiteID && SubsiteCommerceAvailable(c)
	}
	if siteID == user.HomeSiteID {
		return subsiteSecurityRoute(method, route) || subsiteAccountPreferenceRoute(method, route) || subsiteAfterSalesRoute(method, route) ||
			(SubsiteCommerceAvailable(c) && subsiteCommerceDashboardRoute(method, route))
	}
	if siteID != 0 {
		return false
	}
	if subsiteSecurityRoute(method, route) || subsiteAfterSalesRoute(method, route) || route == "/api/user/self/subsite-takeover" {
		return true
	}
	// 机器人连接与解绑使用主站会话。OAuth 状态接口中的分站请求另行校验用途。
	switch method {
	case http.MethodGet:
		if route == "/api/user/self/telegram-bot" || (route == "/api/oauth/:provider" && c.Param("provider") == "telegram") {
			return true
		}
	case http.MethodPut:
		if route == "/api/user/self/telegram-bot/preferences" {
			return true
		}
	case http.MethodPost:
		switch route {
		case "/api/user/self/telegram-bot/disconnect", "/api/user/self/telegram-bot/test", "/api/user/self/telegram-bot/recovery", "/api/user/self/telegram-bot/recovery/confirm", "/api/oauth/state":
			return true
		}
	}
	accepted, err := model.HasAcceptedSubsiteTakeover(c.Request.Context(), user.HomeSiteID, user.Id)
	return err == nil && accepted
}

func subsiteTokenAllowed(c *gin.Context, user *model.UserBase, token *model.Token) bool {
	siteID := CurrentSubsiteID(c)
	if token.SiteID != siteID || !SubsiteCommerceAvailable(c) {
		return false
	}
	if token.TeamID > 0 && model.ActiveSubsiteTeamMember(c.Request.Context(), siteID, user.Id, token.TeamID) != nil {
		return false
	}
	if user.HomeSiteID == siteID {
		return true
	}
	if siteID != 0 {
		return false
	}
	accepted, err := model.HasAcceptedSubsiteTakeover(c.Request.Context(), user.HomeSiteID, user.Id)
	return err == nil && accepted
}

func subsiteAfterSalesRoute(method, route string) bool {
	switch method {
	case http.MethodGet:
		switch route {
		case "/api/user/topup/self", "/api/invoice/self", "/api/invoice/self/:id", "/api/invoice/:id/file", "/api/user/self/subsite-referrals",
			"/api/user/self/subsite-referrals/records", "/api/subscription/self",
			"/api/announcements",
			"/api/log/self", "/api/log/self/stat", "/api/log/self/export",
			"/api/support/tickets", "/api/support/tickets/reminders", "/api/support/tickets/:id", "/api/support/tickets/:id/attachments/:attachment_id":
			return true
		}
	case http.MethodPost:
		switch route {
		case "/api/invoice/:id/cancel", "/api/announcements/read", "/api/support/tickets", "/api/support/tickets/:id/messages", "/api/support/tickets/:id/read", "/api/support/tickets/:id/close":
			return true
		}
	}
	return false
}

func SubsiteCanLogin(c *gin.Context, user *model.User) bool {
	siteID := CurrentSubsiteID(c)
	return siteID == 0 || (user.HomeSiteID == siteID && user.Role == common.RoleCommonUser)
}
