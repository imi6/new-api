package oauth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

type subsiteProviderTestTransport struct {
	target *url.URL
}

func (transport subsiteProviderTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	forward := req.Clone(req.Context())
	forward.URL.Scheme, forward.URL.Host = transport.target.Scheme, transport.target.Host
	forward.Host = req.URL.Host
	return http.DefaultTransport.RoundTrip(forward)
}

func TestOIDCProvider_GetName(t *testing.T) {
	settings := system_setting.GetOIDCSettings()
	originalDisplayName := settings.DisplayName
	defer func() { settings.DisplayName = originalDisplayName }()

	p := &OIDCProvider{}

	settings.DisplayName = ""
	assert.Equal(t, "OIDC", p.GetName())

	settings.DisplayName = "  Acme SSO  "
	assert.Equal(t, "Acme SSO", p.GetName())
}

func TestSubsiteOIDCRejectsInvalidIDTokens(t *testing.T) {
	issuer := "https://issuer.example.com"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	for _, tt := range []struct {
		name  string
		claim string
		value any
		key   *rsa.PrivateKey
		valid bool
	}{
		{name: "valid", key: key, valid: true},
		{name: "wrong signature", key: otherKey},
		{name: "wrong issuer", claim: "iss", value: "https://other.example.com", key: key},
		{name: "wrong audience", claim: "aud", value: "other-client", key: key},
		{name: "wrong nonce", claim: "nonce", value: "other-nonce", key: key},
		{name: "wrong authorized party", claim: "azp", value: "other-client", key: key},
		{name: "expired", claim: "exp", value: time.Now().Add(-time.Minute).Unix(), key: key},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": issuer, "aud": "subsite-client", "exp": time.Now().Add(time.Minute).Unix(), "sub": "verified-user", "nonce": "browser-proof-nonce"}
			if tt.claim != "" {
				claims[tt.claim] = tt.value
			}
			signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(tt.key)
			require.NoError(t, err)
			data, err := common.Marshal(map[string]string{"access_token": "test-access-token", "token_type": "Bearer", "id_token": signed})
			require.NoError(t, err)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				assert.Equal(t, "pkce-test-verifier", req.FormValue("code_verifier"))
				assert.Equal(t, "https://site.example.com/oauth/oidc", req.FormValue("redirect_uri"))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(data)
			}))
			t.Cleanup(server.Close)
			config := oauth2.Config{ClientID: "subsite-client", ClientSecret: "test-client-secret", RedirectURL: "https://site.example.com/oauth/oidc",
				Endpoint: oauth2.Endpoint{TokenURL: server.URL, AuthStyle: oauth2.AuthStyleInHeader}}
			idToken, _, err := exchangeSubsiteOIDCClaims(t.Context(), config, "test-code", "pkce-test-verifier", "browser-proof-nonce", issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}})
			if !tt.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "verified-user", idToken.Subject)
		})
	}
}

func TestSubsiteOIDCRequiresTrustedIssuerEndpoints(t *testing.T) {
	t.Setenv("SUBSITE_OIDC_ISSUER", "https://issuer.example.com/oidc")
	t.Setenv("SUBSITE_OIDC_AUTHORIZATION_URL", "https://issuer.example.com/oidc/authorize")
	t.Setenv("SUBSITE_OIDC_TOKEN_URL", "https://issuer.example.com/oidc/token")
	t.Setenv("SUBSITE_OIDC_JWKS_URL", "https://issuer.example.com/oidc/jwks")
	first, available := TrustedSubsiteOIDC()
	require.True(t, available)
	t.Setenv("SUBSITE_OIDC_JWKS_URL", "https://other.example.com/jwks")
	_, available = TrustedSubsiteOIDC()
	assert.False(t, available)
	t.Setenv("SUBSITE_OIDC_JWKS_URL", "https://issuer.example.com/oidc/keys")
	second, available := TrustedSubsiteOIDC()
	require.True(t, available)
	assert.NotEqual(t, first.Version(), second.Version())
}

func TestSubsiteWeChatAndDingTalkExchangeAppScopedIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.Host + req.URL.Path {
		case "api.weixin.qq.com/sns/oauth2/access_token":
			assert.Equal(t, http.MethodGet, req.Method)
			assert.Equal(t, "wechat-app", req.URL.Query().Get("appid"))
			assert.Equal(t, "test-secret", req.URL.Query().Get("secret"))
			if req.URL.Query().Get("code") == "invalid" {
				_, _ = w.Write([]byte(`{"errcode":40029,"access_token":"ignore","openid":"ignore"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"wechat-access","openid":"app-open-id","unionid":"shared-union-id"}`))
		case "api.dingtalk.com/v1.0/oauth2/userAccessToken":
			assert.Equal(t, http.MethodPost, req.Method)
			var request map[string]string
			if !assert.NoError(t, common.DecodeJson(req.Body, &request)) {
				return
			}
			assert.Equal(t, map[string]string{"clientId": "dingtalk-app", "clientSecret": "test-secret", "code": "dingtalk-code", "grantType": "authorization_code"}, request)
			_, _ = w.Write([]byte(`{"accessToken":"dingtalk-access"}`))
		case "api.dingtalk.com/v1.0/contact/users/me":
			assert.Equal(t, http.MethodGet, req.Method)
			assert.Equal(t, "dingtalk-access", req.Header.Get("x-acs-dingtalk-access-token"))
			_, _ = w.Write([]byte(`{"unionId":"dingtalk-union-id","nick":"DingTalk User"}`))
		default:
			t.Errorf("unexpected supplier request: %s %s", req.Host, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	previousTransport := subsiteOIDCHTTP.Transport
	subsiteOIDCHTTP.Transport = subsiteProviderTestTransport{target: target}
	t.Cleanup(func() { subsiteOIDCHTTP.Transport = previousTransport })

	wechat, err := ExchangeSubsiteWeChatIdentity(t.Context(), "wechat-code", "wechat-app", "test-secret")
	require.NoError(t, err)
	assert.Equal(t, "app-open-id", wechat.ProviderUserID)
	_, err = ExchangeSubsiteWeChatIdentity(t.Context(), "invalid", "wechat-app", "test-secret")
	assert.ErrorIs(t, err, errSubsiteExternalOAuth)
	dingtalk, err := ExchangeSubsiteDingTalkIdentity(t.Context(), "dingtalk-code", "dingtalk-app", "test-secret")
	require.NoError(t, err)
	assert.Equal(t, "dingtalk-union-id", dingtalk.ProviderUserID)
}
