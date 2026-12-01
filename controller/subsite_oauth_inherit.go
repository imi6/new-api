package controller

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

const subsiteOAuthBridgeCookie = "__Host-new_api_subsite_oauth_bridge"

type subsiteOAuthHandoff struct {
	Flow     subsiteOAuthFlow `json:"flow"`
	Identity oauth.OAuthUser  `json:"identity"`
	Emails   []string         `json:"emails,omitempty"`
}

type inheritedSubsiteOAuthFlow struct {
	subsiteOAuthFlow
	SourceState string `json:"source_state"`
}

func inheritedSubsiteOAuthClient(provider string) (host, clientID, secret string, available bool) {
	host, validHost := model.NormalizeSubsiteHost(os.Getenv("SUBSITE_OAUTH_CALLBACK_HOST"))
	if !validHost {
		return "", "", "", false
	}
	mainHost := false
	for entry := range strings.SplitSeq(os.Getenv("SUBSITE_MAIN_HOSTS"), ",") {
		if candidate, ok := model.NormalizeSubsiteHost(entry); ok && candidate == host {
			mainHost = true
			break
		}
	}
	if !mainHost {
		return "", "", "", false
	}
	switch provider {
	case "github", "google", "oidc", "linuxdo", "wechat", "dingtalk":
		prefix := "SUBSITE_OAUTH_" + strings.ToUpper(provider)
		clientID, secret := strings.TrimSpace(os.Getenv(prefix+"_CLIENT_ID")), strings.TrimSpace(os.Getenv(prefix+"_CLIENT_SECRET"))
		if clientID != "" || secret != "" {
			return host, clientID, secret, clientID != "" && secret != ""
		}
	default:
		return "", "", "", false
	}
	switch provider {
	case "github":
		return host, common.GitHubClientId, common.GitHubClientSecret, common.GitHubOAuthEnabled && common.GitHubClientId != "" && common.GitHubClientSecret != ""
	case "linuxdo":
		return host, common.LinuxDOClientId, common.LinuxDOClientSecret, common.LinuxDOOAuthEnabled && common.LinuxDOClientId != "" && common.LinuxDOClientSecret != ""
	default:
		return "", "", "", false
	}
}

func inheritedSubsiteOAuthVersion(provider string) string {
	host, clientID, secret, ok := inheritedSubsiteOAuthClient(provider)
	if !ok {
		return ""
	}
	version := host + "\x00" + provider + "\x00" + clientID + "\x00" + secret
	if provider == "oidc" {
		issuer, ok := oauth.TrustedSubsiteOIDC()
		if !ok {
			return ""
		}
		version += "\x00" + issuer.Version()
	}
	return common.GenerateHMAC(version)
}

func subsiteOAuthBridge(c *gin.Context, purpose string) (inheritedSubsiteOAuthFlow, *model.AuthFlow, model.AuthFlowMatch, string, string, bool) {
	provider := c.Param("provider")
	match := model.AuthFlowMatch{Purpose: purpose, Provider: provider, Intent: model.AuthFlowIntentLogin}
	host, clientID, secret, configured := inheritedSubsiteOAuthClient(provider)
	var flow inheritedSubsiteOAuthFlow
	if !configured || middleware.CurrentSubsite(c) != nil || host != middleware.SubsiteRequestHost(c) {
		return flow, nil, match, "", "", false
	}
	pending, err := model.GetAuthFlow(c.Query("state"), match)
	if err != nil || common.UnmarshalJsonStr(pending.Payload, &flow) != nil || flow.BridgeHost != host ||
		flow.ClientConfig != inheritedSubsiteOAuthVersion(provider) {
		return flow, nil, match, "", "", false
	}
	site, domain, err := model.ResolveSubsiteHost(c.Request.Context(), flow.Host)
	if err != nil || site.ID != flow.SiteID || site.OAuthMode(provider) != service.SubsiteSecurityInherit ||
		site.OAuthConfigVersion(provider) != flow.Version || !subsiteOAuthAvailable(site, provider) {
		return flow, nil, match, "", "", false
	}
	target := model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{Site: site, Host: flow.Host, Domain: domain})
	if model.SubsiteAuthScope(target) != flow.DomainScope {
		return flow, nil, match, "", "", false
	}
	return flow, pending, match, clientID, secret, true
}

func StartInheritedSubsiteOAuth(c *gin.Context) {
	setAuthNoStore(c)
	c.Header("Referrer-Policy", "no-referrer")
	flow, pending, match, clientID, _, valid := subsiteOAuthBridge(c, subsiteOAuthFlowPurpose)
	if !valid {
		c.Status(http.StatusBadRequest)
		return
	}
	browser := oauth2.GenerateVerifier()
	flow.BridgeProof = common.GenerateHMAC(browser)
	flow.SourceState = c.Query("state")
	next, err := common.Marshal(flow)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	var state string
	_, err = model.ConsumeAuthFlowWithAction(flow.SourceState, match, func(tx *gorm.DB, current *model.AuthFlow) error {
		if current.Payload != pending.Payload {
			return model.ErrAuthFlowInvalid
		}
		var createErr error
		state, createErr = model.CreateSubsiteOAuthContinuation(tx, model.SubsiteOAuthBridgePurpose, match.Provider, string(next), time.Now().Add(oauthAuthFlowTTL))
		return createErr
	})
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: subsiteOAuthBridgeCookie, Value: browser, Path: "/", MaxAge: int(oauthAuthFlowTTL.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	redirectURI := "https://" + flow.BridgeHost + "/api/oauth/subsite/callback/" + match.Provider
	c.Redirect(http.StatusFound, subsiteOAuthAuthorizationURL(match.Provider, clientID, redirectURI, state, flow.subsiteOAuthFlow))
}

func FinishInheritedSubsiteOAuth(c *gin.Context) {
	setAuthNoStore(c)
	c.Header("Referrer-Policy", "no-referrer")
	flow, pending, match, clientID, secret, valid := subsiteOAuthBridge(c, model.SubsiteOAuthBridgePurpose)
	browser, err := c.Cookie(subsiteOAuthBridgeCookie)
	if !valid || err != nil || subtle.ConstantTimeCompare([]byte(flow.BridgeProof), []byte(common.GenerateHMAC(browser))) != 1 {
		c.Status(http.StatusBadRequest)
		return
	}
	state := c.Query("state")
	target := "https://" + flow.Host + "/oauth/" + match.Provider
	code := c.Query("code")
	if code == "" && match.Provider == "dingtalk" {
		code = c.Query("authCode")
	}
	if c.Query("error") != "" || code == "" {
		_, _ = model.ConsumeAuthFlow(state, match)
		c.Redirect(http.StatusFound, target+"?error=access_denied&state="+url.QueryEscape(flow.SourceState))
		return
	}
	redirectURI := "https://" + flow.BridgeHost + "/api/oauth/subsite/callback/" + match.Provider
	identity, emails, err := exchangeSubsiteOAuthIdentity(c.Request.Context(), match.Provider, code, clientID, secret, redirectURI, flow.subsiteOAuthFlow)
	if err != nil {
		c.Redirect(http.StatusFound, target+"?error=access_denied&state="+url.QueryEscape(flow.SourceState))
		return
	}
	flow.BridgeProof, flow.Verifier, flow.Nonce = "", "", ""
	payload, err := common.Marshal(subsiteOAuthHandoff{Flow: flow.subsiteOAuthFlow, Identity: *identity, Emails: emails})
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	var ticket string
	_, err = model.ConsumeAuthFlowWithAction(state, match, func(tx *gorm.DB, current *model.AuthFlow) error {
		if current.Payload != pending.Payload {
			return model.ErrAuthFlowInvalid
		}
		var createErr error
		ticket, createErr = model.CreateSubsiteOAuthContinuation(tx, model.SubsiteOAuthHandoffPurpose, match.Provider, string(payload), time.Now().Add(time.Minute))
		return createErr
	})
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	c.Redirect(http.StatusFound, target+"?subsite_handoff="+url.QueryEscape(ticket)+"&state="+url.QueryEscape(flow.SourceState))
}

func finishInheritedSubsiteOAuth(c *gin.Context, site *model.Subsite, provider string) {
	ticket := c.Query("subsite_handoff")
	match := model.AuthFlowMatch{Purpose: model.SubsiteOAuthHandoffPurpose, Provider: provider, Intent: model.AuthFlowIntentLogin}
	pending, err := model.GetAuthFlow(ticket, match)
	browser, cookieErr := c.Cookie(subsiteOAuthCookie)
	var handoff subsiteOAuthHandoff
	origin, originOK := model.GetSubsiteRequest(c.Request.Context())
	if err != nil || cookieErr != nil || !originOK || common.UnmarshalJsonStr(pending.Payload, &handoff) != nil ||
		handoff.Flow.Host != origin.Host || handoff.Flow.SiteID != site.ID || handoff.Flow.DomainScope != model.SubsiteAuthScope(c.Request.Context()) ||
		site.OAuthMode(provider) != service.SubsiteSecurityInherit || site.OAuthConfigVersion(provider) != handoff.Flow.Version || !subsiteOAuthAvailable(site, provider) ||
		handoff.Flow.ClientConfig != inheritedSubsiteOAuthVersion(provider) ||
		subtle.ConstantTimeCompare([]byte(handoff.Flow.BrowserProof), []byte(common.GenerateHMAC(browser))) != 1 {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	completeSubsiteOAuth(c, site, provider, ticket, match, handoff.Flow, &handoff.Identity, handoff.Emails, browser)
}
