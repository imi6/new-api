package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const SubsiteLinuxDOAuthorizationURL = "https://connect.linux.do/oauth2/authorize"

type SubsiteOIDCProvider struct {
	Issuer           string
	AuthorizationURL string
	TokenURL         string
	JWKSURL          string
}

var subsiteOIDCKeySets sync.Map

// TrustedSubsiteOIDC 使用平台部署固定的 HTTPS 发行者，同一域名上的端点由平台维护。
func TrustedSubsiteOIDC() (SubsiteOIDCProvider, bool) {
	provider := SubsiteOIDCProvider{
		Issuer:           strings.TrimSpace(os.Getenv("SUBSITE_OIDC_ISSUER")),
		AuthorizationURL: strings.TrimSpace(os.Getenv("SUBSITE_OIDC_AUTHORIZATION_URL")),
		TokenURL:         strings.TrimSpace(os.Getenv("SUBSITE_OIDC_TOKEN_URL")),
		JWKSURL:          strings.TrimSpace(os.Getenv("SUBSITE_OIDC_JWKS_URL")),
	}
	issuerHost := ""
	for _, endpoint := range []string{provider.Issuer, provider.AuthorizationURL, provider.TokenURL, provider.JWKSURL} {
		address, err := url.Parse(endpoint)
		if err != nil || address.Scheme != "https" || address.User != nil || address.Fragment != "" || address.RawQuery != "" || address.ForceQuery {
			return SubsiteOIDCProvider{}, false
		}
		host, ok := model.NormalizeSubsiteHost(address.Hostname())
		if !ok || host != address.Host || (issuerHost != "" && host != issuerHost) {
			return SubsiteOIDCProvider{}, false
		}
		issuerHost = host
	}
	return provider, true
}

func (provider SubsiteOIDCProvider) Version() string {
	digest := sha256.Sum256([]byte(provider.Issuer + "\x00" + provider.AuthorizationURL + "\x00" + provider.TokenURL + "\x00" + provider.JWKSURL))
	return hex.EncodeToString(digest[:])
}

func (provider SubsiteOIDCProvider) ExchangeIdentity(ctx context.Context, code, clientID, secret, redirectURI, pkceVerifier, nonce string) (*OAuthUser, error) {
	if code == "" || clientID == "" || secret == "" || redirectURI == "" || pkceVerifier == "" || nonce == "" {
		return nil, errors.New("invalid OIDC identity for subsite")
	}
	config := oauth2.Config{ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURI,
		Endpoint: oauth2.Endpoint{TokenURL: provider.TokenURL, AuthStyle: oauth2.AuthStyleInHeader}}
	ctx = oidc.ClientContext(ctx, subsiteOIDCHTTP)
	keySet, ok := subsiteOIDCKeySets.Load(provider.JWKSURL)
	if !ok {
		keySet, _ = subsiteOIDCKeySets.LoadOrStore(provider.JWKSURL, oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), subsiteOIDCHTTP), provider.JWKSURL))
	}
	idToken, claims, err := exchangeSubsiteOIDCClaims(ctx, config, code, pkceVerifier, nonce, provider.Issuer, keySet.(oidc.KeySet))
	if err != nil {
		return nil, err
	}
	if !claims.EmailVerified {
		claims.Email = ""
	}
	// sub 的命名空间由签发者确定，使用哈希适配现有身份索引。
	subject := sha256.Sum256([]byte(provider.Issuer + "\x00" + idToken.Subject))
	return &OAuthUser{ProviderUserID: hex.EncodeToString(subject[:]), Username: claims.Name, Email: claims.Email}, nil
}

var subsiteLinuxDOKeys = oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), subsiteOIDCHTTP), "https://connect.linux.do/.well-known/jwks.json")

func ExchangeSubsiteLinuxDOIdentity(ctx context.Context, code, clientID, secret, redirectURI, verifier, nonce string) (*OAuthUser, error) {
	config := oauth2.Config{ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURI,
		Endpoint: oauth2.Endpoint{TokenURL: "https://connect.linux.do/oauth2/token", AuthStyle: oauth2.AuthStyleInHeader}}
	ctx = oidc.ClientContext(ctx, subsiteOIDCHTTP)
	idToken, claims, err := exchangeSubsiteOIDCClaims(ctx, config, code, verifier, nonce, "https://connect.linux.do/", subsiteLinuxDOKeys)
	if err != nil || !claims.Active || claims.Silenced || claims.TrustLevel < common.LinuxDOMinimumTrustLevel {
		return nil, errors.New("invalid Linux DO identity for subsite")
	}
	subject := sha256.Sum256([]byte(idToken.Subject))
	return &OAuthUser{ProviderUserID: hex.EncodeToString(subject[:]), Username: claims.Name}, nil
}
