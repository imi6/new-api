package oauth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

var errSubsiteExternalOAuth = errors.New("invalid external OAuth identity for subsite")

func ExchangeSubsiteWeChatIdentity(ctx context.Context, code, clientID, secret string) (*OAuthUser, error) {
	query := url.Values{"appid": {clientID}, "secret": {secret}, "code": {code}, "grant_type": {"authorization_code"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.weixin.qq.com/sns/oauth2/access_token?"+query.Encode(), nil)
	if err != nil {
		return nil, errSubsiteExternalOAuth
	}
	var token struct {
		AccessToken string `json:"access_token"`
		OpenID      string `json:"openid"`
		ErrorCode   int    `json:"errcode"`
	}
	if !readSubsiteOAuthResponse(req, &token) || token.ErrorCode != 0 || token.AccessToken == "" || strings.TrimSpace(token.OpenID) == "" {
		return nil, errSubsiteExternalOAuth
	}
	// 网站应用的 OpenID 按应用分配，邮箱由本站独立验证。
	return &OAuthUser{ProviderUserID: token.OpenID}, nil
}

func ExchangeSubsiteDingTalkIdentity(ctx context.Context, code, clientID, secret string) (*OAuthUser, error) {
	payload, err := common.Marshal(map[string]string{
		"clientId": clientID, "clientSecret": secret, "code": code, "grantType": "authorization_code",
	})
	if err != nil {
		return nil, errSubsiteExternalOAuth
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.dingtalk.com/v1.0/oauth2/userAccessToken", bytes.NewReader(payload))
	if err != nil {
		return nil, errSubsiteExternalOAuth
	}
	req.Header.Set("Content-Type", "application/json")
	var token struct {
		AccessToken string `json:"accessToken"`
	}
	if !readSubsiteOAuthResponse(req, &token) || token.AccessToken == "" {
		return nil, errSubsiteExternalOAuth
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, "https://api.dingtalk.com/v1.0/contact/users/me", nil)
	if err != nil {
		return nil, errSubsiteExternalOAuth
	}
	req.Header.Set("x-acs-dingtalk-access-token", token.AccessToken)
	var identity struct {
		UnionID string `json:"unionId"`
		Nick    string `json:"nick"`
	}
	if !readSubsiteOAuthResponse(req, &identity) || strings.TrimSpace(identity.UnionID) == "" {
		return nil, errSubsiteExternalOAuth
	}
	return &OAuthUser{ProviderUserID: identity.UnionID, Username: identity.Nick}, nil
}

func readSubsiteOAuthResponse(req *http.Request, value any) bool {
	response, err := subsiteOIDCHTTP.Do(req)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false
	}
	const maxBody = 64 << 10
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	return err == nil && len(body) <= maxBody && common.Unmarshal(body, value) == nil
}
