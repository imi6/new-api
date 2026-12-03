package service

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func selectSubsiteSupplyChannel(param *RetryParam) (*model.Channel, error) {
	c := param.Ctx
	quote, err := RequestSubsiteQuote(c, param.TokenGroup)
	if err != nil {
		return nil, err
	}
	channelType := model.SubsiteSupplyRelayChannelType(quote.SupplyPlatform)
	if channelType == 0 || !subsiteSupplySupportsRequest(c.Request, param.ModelName, quote.SupplyPlatform) {
		return nil, nil
	}
	if _, pinned, _ := GetChannelConstraints(c).ResolvedPin(); pinned || c.GetString("expected_task_plugin_key") != "" ||
		(quote.BonusOnly && common.GetContextKeyInt(c, constant.ContextKeyTokenTeamID) > 0) {
		return nil, nil
	}
	request, _ := model.GetSubsiteRequest(c.Request.Context())
	accounts, err := model.GetSubsiteSupplyRelayAccounts(c.Request.Context(), request.Site.ID, quote)
	if err != nil || len(accounts) == 0 {
		return nil, err
	}
	// 无状态性要求时，从随机账号开始，并按顺序尝试其余账号。
	const offsetKey = "subsite_supply_account_offset"
	if _, exists := c.Get(offsetKey); !exists {
		c.Set(offsetKey, rand.IntN(len(accounts)))
	}
	attempted := c.GetStringSlice("use_channel")
	for i := range accounts {
		account := &accounts[(c.GetInt(offsetKey)+i)%len(accounts)]
		if slices.Contains(attempted, strconv.Itoa(-account.ID)) {
			continue
		}
		// 自营账号以负编号标记，和平台渠道的编号、状态及统计隔离。
		channel := &model.Channel{
			Id: -account.ID, Name: account.Name, Type: channelType, Status: common.ChannelStatusEnabled,
			BaseURL: &account.BaseURL, Group: param.TokenGroup,
		}
		if ok, _ := model.ChannelSatisfiesFilters(channel, param.ModelName, GetChannelConstraints(c).Filters); !ok {
			return nil, nil
		}
		kind := "supply/" + strconv.Itoa(account.ID) + "/" + account.Platform + "/" + account.BaseURL
		key, err := OpenSubsiteSecret(request.Site.ID, kind, account.EncryptedKey)
		if err == nil && key != "" {
			channel.Key = key
			return channel, nil
		}
	}
	return nil, nil
}

func subsiteSupplySupportsRequest(req *http.Request, modelName, platform string) bool {
	if req == nil || req.URL == nil || req.Method != http.MethodPost || modelName == "" ||
		strings.ContainsFunc(modelName, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._:-", r))
		}) {
		return false
	}
	path := common.NormalizeRelayPath(req.URL.Path)
	switch path {
	case "/v1/chat/completions", "/v1/messages":
		return true
	case "/v1/embeddings":
		return platform != "anthropic"
	case "/v1/responses":
		return platform == "openai"
	}
	return platform == "gemini" && (strings.HasPrefix(path, "/v1beta/models/") || strings.HasPrefix(path, "/v1/models/")) &&
		(strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent") ||
			strings.HasSuffix(path, ":embedContent") || strings.HasSuffix(path, ":batchEmbedContents"))
}

var subsiteSupplyClient = sync.OnceValue(func() *http.Client {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	protected := &protectedFetchDialer{
		resolver: net.DefaultResolver, dialContext: dialer.DialContext,
		getProtection: func() (*common.SSRFProtection, bool, error) {
			return &common.SSRFProtection{ApplyIPFilterForDomain: true}, true, nil
		},
	}
	transport := newRelayHTTPTransport()
	transport.Proxy = nil
	transport.TLSClientConfig = nil
	transport.DialTLSContext = nil
	transport.DialTLS = nil
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if net.ParseIP(host) == nil {
			// 使用绝对 DNS 名称，避免解析器追加本地搜索域。
			host = strings.TrimSuffix(host, ".") + "."
		}
		return protected.DialContext(ctx, network, net.JoinHostPort(host, port))
	}
	client := newRelayHTTPClient(transport)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
})

func SubsiteSupplyHTTPClient(req *http.Request, configuredURL string) (*http.Client, error) {
	base, err := url.Parse(configuredURL)
	if err != nil || base.Scheme != "https" || base.User != nil || base.Hostname() == "" ||
		req == nil || req.URL == nil || req.URL.Scheme != "https" || req.URL.Host != base.Host || req.URL.User != nil || req.Host != base.Host {
		return nil, errors.New("invalid subsite upstream request")
	}
	return subsiteSupplyClient(), nil
}
