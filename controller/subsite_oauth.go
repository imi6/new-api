package controller

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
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

const subsiteOAuthFlowPurpose = "subsite_oauth_login"
const subsiteOAuthCookie = "__Host-new_api_subsite_oauth"

type subsiteOAuthFlow struct {
	SiteID       int    `json:"site_id"`
	Host         string `json:"host"`
	DomainScope  string `json:"domain_scope"`
	BrowserProof string `json:"browser_proof"`
	Version      string `json:"version"`
	BridgeHost   string `json:"bridge_host,omitempty"`
	BridgeProof  string `json:"bridge_proof,omitempty"`
	ClientConfig string `json:"client_config,omitempty"`
	IssuerConfig string `json:"issuer_config,omitempty"`
	Verifier     string `json:"verifier"`
	Nonce        string `json:"nonce"`
	Affiliate    string `json:"affiliate,omitempty"`
}

func subsiteOAuthAvailable(site *model.Subsite, provider string) bool {
	if site == nil || site.Status != model.SubsiteActive || site.OAuthConfigVersion(provider) == "" {
		return false
	}
	if site.OAuthMode(provider) == service.SubsiteSecurityInherit {
		if _, _, _, ok := inheritedSubsiteOAuthClient(provider); !ok {
			return false
		}
	}
	if provider == "oidc" {
		_, available := oauth.TrustedSubsiteOIDC()
		return available
	}
	return true
}

func startSubsiteOAuth(c *gin.Context, site *model.Subsite, provider, turnstile, affiliate string) {
	if !subsiteOAuthAvailable(site, provider) || !middleware.VerifyTurnstileRequest(c, turnstile) {
		if !c.IsAborted() {
			writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		}
		return
	}
	var browserRandom [32]byte
	if _, err := rand.Read(browserRandom[:]); err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	browser := base64.RawURLEncoding.EncodeToString(browserRandom[:])
	flow := subsiteOAuthFlow{
		SiteID: site.ID, Host: middleware.SubsiteRequestHost(c), Version: site.OAuthConfigVersion(provider),
		DomainScope:  model.SubsiteAuthScope(c.Request.Context()),
		BrowserProof: common.GenerateHMAC(browser), Verifier: oauth2.GenerateVerifier(), Nonce: oauth2.GenerateVerifier(),
		Affiliate: affiliate,
	}
	if provider == "oidc" {
		issuer, ok := oauth.TrustedSubsiteOIDC()
		if !ok {
			writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
			return
		}
		flow.IssuerConfig = issuer.Version()
	}
	if site.OAuthMode(provider) == service.SubsiteSecurityInherit {
		var ok bool
		flow.BridgeHost, _, _, ok = inheritedSubsiteOAuthClient(provider)
		if !ok {
			writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
			return
		}
		flow.ClientConfig = inheritedSubsiteOAuthVersion(provider)
	}
	data, err := common.Marshal(flow)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	expires := time.Now().Add(oauthAuthFlowTTL)
	state, _, err := model.CreateAuthFlow(model.AuthFlowCreate{Purpose: subsiteOAuthFlowPurpose, Provider: provider, Intent: model.AuthFlowIntentLogin, Payload: string(data), ExpiresAt: expires})
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: subsiteOAuthCookie, Value: browser, Path: "/", MaxAge: int(oauthAuthFlowTTL.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	if flow.BridgeHost != "" {
		authorizationURL := "https://" + flow.BridgeHost + "/api/oauth/subsite/start/" + provider + "?state=" + url.QueryEscape(state)
		common.ApiSuccess(c, gin.H{"flow_token": state, "expires_at": expires.Unix(), "authorization_url": authorizationURL})
		return
	}
	clientID, _ := site.OAuthClient(provider)
	authorizationURL := subsiteOAuthAuthorizationURL(provider, clientID, "https://"+flow.Host+"/oauth/"+provider, state, flow)
	common.ApiSuccess(c, gin.H{"flow_token": state, "expires_at": expires.Unix(), "authorization_url": authorizationURL})
}

func subsiteOAuthAuthorizationURL(provider, clientID, redirectURI, state string, flow subsiteOAuthFlow) string {
	query := url.Values{"client_id": {clientID}, "redirect_uri": {redirectURI},
		"state": {state}, "code_challenge": {oauth2.S256ChallengeFromVerifier(flow.Verifier)}, "code_challenge_method": {"S256"}}
	endpoint := "https://github.com/login/oauth/authorize"
	query.Set("scope", "read:user user:email")
	if provider == "google" || provider == "oidc" || provider == "linuxdo" {
		endpoint = "https://accounts.google.com/o/oauth2/v2/auth"
		if provider == "oidc" {
			issuer, _ := oauth.TrustedSubsiteOIDC()
			endpoint = issuer.AuthorizationURL
		} else if provider == "linuxdo" {
			endpoint = oauth.SubsiteLinuxDOAuthorizationURL
		}
		query.Set("scope", "openid email profile")
		query.Set("response_type", "code")
		query.Set("nonce", flow.Nonce)
	}
	switch provider {
	case "wechat":
		endpoint = "https://open.weixin.qq.com/connect/qrconnect"
		query = url.Values{"appid": {clientID}, "redirect_uri": {query.Get("redirect_uri")},
			"response_type": {"code"}, "scope": {"snsapi_login"}, "state": {state}}
	case "dingtalk":
		endpoint = "https://login.dingtalk.com/oauth2/auth"
		query.Del("code_challenge")
		query.Del("code_challenge_method")
		query.Set("scope", "openid")
		query.Set("response_type", "code")
		query.Set("prompt", "consent")
	}
	authorizationURL := endpoint + "?" + query.Encode()
	if provider == "wechat" {
		authorizationURL += "#wechat_redirect"
	}
	return authorizationURL
}

func finishSubsiteOAuth(c *gin.Context, site *model.Subsite, providerName string) {
	if c.Query("subsite_handoff") != "" {
		finishInheritedSubsiteOAuth(c, site, providerName)
		return
	}
	match := model.AuthFlowMatch{Purpose: subsiteOAuthFlowPurpose, Provider: providerName, Intent: model.AuthFlowIntentLogin}
	state := c.Query("state")
	pending, err := model.GetAuthFlow(state, match)
	if err != nil || !subsiteOAuthAvailable(site, providerName) {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	var flow subsiteOAuthFlow
	browser, cookieErr := c.Cookie(subsiteOAuthCookie)
	if cookieErr != nil || common.UnmarshalJsonStr(pending.Payload, &flow) != nil || flow.SiteID != site.ID || flow.Host != middleware.SubsiteRequestHost(c) ||
		flow.DomainScope != model.SubsiteAuthScope(c.Request.Context()) || flow.Version != site.OAuthConfigVersion(providerName) || flow.BridgeHost != "" ||
		subtle.ConstantTimeCompare([]byte(flow.BrowserProof), []byte(common.GenerateHMAC(browser))) != 1 {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	code := c.Query("code")
	if code == "" && providerName == "dingtalk" {
		code = c.Query("authCode")
	}
	if c.Query("error") != "" || code == "" {
		_, _ = model.ConsumeAuthFlow(state, match)
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	clientID, sealed := site.OAuthClient(providerName)
	secret, err := service.OpenSubsiteSecret(site.ID, providerName, sealed)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	redirectURI := "https://" + flow.Host + "/oauth/" + providerName
	identity, emails, err := exchangeSubsiteOAuthIdentity(c.Request.Context(), providerName, code, clientID, secret, redirectURI, flow)
	if err != nil {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	completeSubsiteOAuth(c, site, providerName, state, match, flow, identity, emails, browser)
}

func exchangeSubsiteOAuthIdentity(ctx context.Context, providerName, code, clientID, secret, redirectURI string, flow subsiteOAuthFlow) (*oauth.OAuthUser, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var identity *oauth.OAuthUser
	var emails []string
	var err error
	switch providerName {
	case "google":
		identity, err = oauth.ExchangeSubsiteGoogleIdentity(ctx, code, clientID, secret, redirectURI, flow.Verifier, flow.Nonce)
		if err == nil {
			emails = []string{identity.Email}
		}
	case "oidc":
		issuer, available := oauth.TrustedSubsiteOIDC()
		if !available || issuer.Version() != flow.IssuerConfig {
			return nil, nil, model.ErrAuthFlowInvalid
		}
		identity, err = issuer.ExchangeIdentity(ctx, code, clientID, secret, redirectURI, flow.Verifier, flow.Nonce)
		if err == nil {
			emails = []string{identity.Email}
		}
	case "linuxdo":
		identity, err = oauth.ExchangeSubsiteLinuxDOIdentity(ctx, code, clientID, secret, redirectURI, flow.Verifier, flow.Nonce)
	case "wechat":
		identity, err = oauth.ExchangeSubsiteWeChatIdentity(ctx, code, clientID, secret)
	case "dingtalk":
		identity, err = oauth.ExchangeSubsiteDingTalkIdentity(ctx, code, clientID, secret)
	case "github":
		provider := &oauth.GitHubProvider{}
		var token *oauth.OAuthToken
		token, err = provider.ExchangeSubsiteToken(ctx, code, clientID, secret, redirectURI, flow.Verifier)
		if err == nil {
			identity, err = provider.GetUserInfo(ctx, token)
		}
		if err == nil && common.RegisterEnabled {
			emails, _ = provider.GetVerifiedEmails(ctx, token)
		}
	}
	if err != nil || identity == nil || identity.ProviderUserID == "" {
		return nil, nil, model.ErrAuthFlowInvalid
	}
	if providerName == "wechat" || providerName == "dingtalk" {
		// 供应商标识按应用划分，应用密钥轮换仍保留原绑定。
		identity.ProviderUserID = hex.EncodeToString(common.Sha256Raw([]byte(clientID + "\x00" + identity.ProviderUserID)))
	}
	return identity, emails, nil
}

func completeSubsiteOAuth(c *gin.Context, site *model.Subsite, providerName, ticket string, match model.AuthFlowMatch, flow subsiteOAuthFlow, identity *oauth.OAuthUser, emails []string, browser string) {
	var candidate *model.User
	if common.RegisterEnabled {
		// 首次注册只使用身份供应商确认并符合邮件策略的地址。
		for _, email := range emails {
			if validated, validationErr := service.ValidateAccountEmail(email); validationErr == nil {
				name := []rune(strings.TrimSpace(identity.Username))
				candidate = &model.User{Email: validated, Username: "oauth_" + common.GetRandomString(12), DisplayName: string(name[:min(len(name), 20)])}
				break
			}
		}
	}
	var user *model.User
	var enrollmentToken string
	enrollmentDeadline := time.Now().Add(oauthAuthFlowTTL)
	_, err := model.ConsumeAuthFlowWithAction(ticket, match, func(tx *gorm.DB, _ *model.AuthFlow) error {
		var resolveErr error
		user, resolveErr = model.ResolveSubsiteOAuthUser(tx, site.ID, providerName, flow.Version, identity.ProviderUserID, flow.Affiliate, candidate)
		if errors.Is(resolveErr, model.ErrSubsiteOAuthEmailRequired) && service.SubsiteAuthMailAvailable(site) {
			data, marshalErr := common.Marshal(subsiteOAuthEnrollment{
				SiteID: site.ID, DomainScope: flow.DomainScope, BrowserProof: flow.BrowserProof, Version: flow.Version,
				Provider: providerName, ClientConfig: flow.ClientConfig, Subject: identity.ProviderUserID, DisplayName: strings.TrimSpace(identity.Username), Affiliate: flow.Affiliate,
			})
			if marshalErr != nil {
				return marshalErr
			}
			enrollmentToken, resolveErr = model.CreateSubsiteOAuthEnrollment(tx, string(data), enrollmentDeadline)
		}
		return resolveErr
	})
	if err != nil {
		if errors.Is(err, model.ErrEmailAlreadyTaken) {
			common.ApiErrorT(c, "Email address is already in use")
		} else {
			writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		}
		return
	}
	if enrollmentToken != "" {
		http.SetCookie(c.Writer, &http.Cookie{Name: subsiteOAuthCookie, Value: browser, Path: "/", MaxAge: int(oauthAuthFlowTTL.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
		common.ApiSuccess(c, gin.H{"require_verified_email": true, "flow_token": enrollmentToken, "expires_at": enrollmentDeadline.Unix()})
		return
	}
	if candidate != nil && user == candidate {
		user.FinalizeOAuthUserCreation(0)
	}
	c.Set("login_method", "oauth:"+providerName)
	setupLogin(user, nil, c)
}
