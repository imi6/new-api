package oauth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const googleSubsiteIssuer = "https://accounts.google.com"

var subsiteOIDCHTTP = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var googleSubsiteKeys = oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), subsiteOIDCHTTP), "https://www.googleapis.com/oauth2/v3/certs")

// ExchangeSubsiteGoogleIdentity 交换授权码并验证签发方、客户端、有效期和浏览器流程随机数。
func ExchangeSubsiteGoogleIdentity(ctx context.Context, code, clientID, secret, redirectURI, pkceVerifier, nonce string) (*OAuthUser, error) {
	invalid := errors.New("invalid Google identity for subsite")
	if code == "" || clientID == "" || secret == "" || redirectURI == "" || pkceVerifier == "" || nonce == "" {
		return nil, invalid
	}
	config := oauth2.Config{ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURI,
		Endpoint: oauth2.Endpoint{TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams}}
	ctx = oidc.ClientContext(ctx, subsiteOIDCHTTP)
	idToken, claims, err := exchangeSubsiteOIDCClaims(ctx, config, code, pkceVerifier, nonce, googleSubsiteIssuer, googleSubsiteKeys)
	if err != nil {
		return nil, invalid
	}
	// Google 仅对 Gmail 和 Google Workspace 域的邮箱持续验证控制权。
	if !claims.EmailVerified || (!strings.HasSuffix(strings.ToLower(claims.Email), "@gmail.com") && claims.HostedDomain == "") {
		claims.Email = ""
	}
	return &OAuthUser{ProviderUserID: idToken.Subject, Username: claims.Name, Email: claims.Email}, nil
}

type subsiteOIDCClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Authorized    string `json:"azp"`
	Name          string `json:"name"`
	HostedDomain  string `json:"hd"`
	Active        bool   `json:"active"`
	Silenced      bool   `json:"silenced"`
	TrustLevel    int    `json:"trust_level"`
}

func exchangeSubsiteOIDCClaims(ctx context.Context, config oauth2.Config, code, pkceVerifier, nonce, issuer string, keys oidc.KeySet) (*oidc.IDToken, subsiteOIDCClaims, error) {
	var claims subsiteOIDCClaims
	invalid := errors.New("invalid OIDC identity for subsite")
	token, err := config.Exchange(ctx, code, oauth2.VerifierOption(pkceVerifier))
	if err != nil {
		return nil, claims, invalid
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, claims, invalid
	}
	verifier := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: config.ClientID, SupportedSigningAlgs: []string{oidc.RS256}})
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil || idToken.Subject == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return nil, claims, invalid
	}
	var rawClaims json.RawMessage
	if err := idToken.Claims(&rawClaims); err != nil {
		return nil, claims, invalid
	}
	if err := common.Unmarshal(rawClaims, &claims); err != nil || (claims.Authorized != "" && claims.Authorized != config.ClientID) || (len(idToken.Audience) > 1 && claims.Authorized != config.ClientID) {
		return nil, claims, invalid
	}
	return idToken, claims, nil
}
