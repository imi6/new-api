package service

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

const SubsiteTLSAskPath = "/internal/subsites/tls-ask"

// SubsiteCNAMETarget 返回平台用于分站验证的入口域名。
func SubsiteCNAMETarget() string {
	target, _ := model.NormalizeSubsiteHost(common.GetEnvOrDefaultString("SUBSITE_CNAME_TARGET", ""))
	return target
}

type SubsiteDomainReadiness struct {
	TXTVerified  bool   `json:"txt_verified"`
	CNAMEReady   bool   `json:"cname_ready"`
	HTTPSReady   bool   `json:"https_ready"`
	RoutingReady bool   `json:"routing_ready"`
	CNAMETarget  string `json:"cname_target"`
}

type subsiteDomainResolver interface {
	LookupTXT(context.Context, string) ([]string, error)
	LookupCNAME(context.Context, string) (string, error)
}

// SubsiteTLSAskHandler 授权 Caddy 为已登记且已核验 DNS 的自定义域名签发证书。
func SubsiteTLSAskHandler(target string) http.Handler {
	return subsiteTLSAskHandler(target, net.DefaultResolver)
}

func subsiteTLSAskHandler(target string, resolver subsiteDomainResolver) http.Handler {
	parallelChecks := make(chan struct{}, 16)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !peer.Addr().Unmap().IsLoopback() || r.URL.Path != SubsiteTLSAskPath {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		names := query["domain"]
		if err != nil || len(query) != 1 || len(names) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		host, ok := model.NormalizeSubsiteHost(names[0])
		if !ok || host == target || strings.HasSuffix(host, ".invalid") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		select {
		case parallelChecks <- struct{}{}:
			defer func() { <-parallelChecks }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		domain, err := model.FindSubsiteTLSDomain(ctx, host)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if !checkSubsiteDomainDNS(ctx, domain, target, resolver).CNAMEReady {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// 查询 DNS 期间，平台仍可停用域名、关闭待开通站点或撤销原记录。
		current, err := model.FindSubsiteTLSDomain(ctx, host)
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && (current.ID != domain.ID || current.AuthRevision != domain.AuthRevision || current.TXTValue != domain.TXTValue) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func checkSubsiteDomainDNS(ctx context.Context, domain model.SubsiteDomain, target string, resolver subsiteDomainResolver) SubsiteDomainReadiness {
	readiness := SubsiteDomainReadiness{CNAMETarget: target}
	if domain.Platform || domain.TXTName == "" || domain.TXTValue == "" {
		return readiness
	}
	records, err := resolver.LookupTXT(ctx, domain.TXTName+".")
	if err != nil || !slices.Contains(records, domain.TXTValue) {
		return readiness
	}
	readiness.TXTVerified = true
	if target == "" || domain.Host == target {
		return readiness
	}
	canonical, err := resolver.LookupCNAME(ctx, domain.Host+".")
	host, ok := model.NormalizeSubsiteHost(canonical)
	readiness.CNAMEReady = err == nil && ok && host == target
	return readiness
}

// CheckSubsiteDomain 查验控制权、平台入口指向和平台边缘提供的证书。
func CheckSubsiteDomain(ctx context.Context, domain model.SubsiteDomain) SubsiteDomainReadiness {
	return checkSubsiteDomain(ctx, domain, 6*time.Second)
}

// CheckSubsiteDomainForActivation 允许首次按需签发在验证请求中完成握手。
func CheckSubsiteDomainForActivation(ctx context.Context, domain model.SubsiteDomain) SubsiteDomainReadiness {
	return checkSubsiteDomain(ctx, domain, 40*time.Second)
}

func checkSubsiteDomain(ctx context.Context, domain model.SubsiteDomain, timeout time.Duration) SubsiteDomainReadiness {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	target := SubsiteCNAMETarget()
	dnsCtx, cancelDNS := context.WithTimeout(ctx, 6*time.Second)
	readiness := checkSubsiteDomainDNS(dnsCtx, domain, target, net.DefaultResolver)
	cancelDNS()
	if !readiness.CNAMEReady {
		return readiness
	}

	// 只连接平台指定的边缘地址，以待验证域名校验证书和 SNI。
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	protected := &protectedFetchDialer{
		resolver: net.DefaultResolver, dialContext: dialer.DialContext,
		getProtection: func() (*common.SSRFProtection, bool, error) {
			return &common.SSRFProtection{AllowedPorts: []int{443}, ApplyIPFilterForDomain: true}, true, nil
		},
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{ServerName: domain.Host, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return protected.DialContext(ctx, network, net.JoinHostPort(target+".", "443"))
		},
		DisableKeepAlives: true,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain.Host+"/.well-known/newapi-subsite", nil)
	if err != nil {
		return readiness
	}
	request.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(request)
	if err != nil {
		return readiness
	}
	defer response.Body.Close()
	readiness.HTTPSReady = true
	readiness.RoutingReady = response.StatusCode == http.StatusNoContent && response.Header.Get("X-NewAPI-Subsite-Verification") == domain.TXTValue
	return readiness
}
