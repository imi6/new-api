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
	"sync"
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

// SubsiteCNAMEClaimEnabled 表示入口已配置专属 CNAME 记录的泛解析。
func SubsiteCNAMEClaimEnabled() bool {
	return common.GetEnvOrDefaultBool("SUBSITE_CNAME_CLAIM_ENABLED", false)
}

// SubsiteDNSEntryAddresses 给站长展示当前平台入口可用于 A/AAAA 记录的公网地址。
func SubsiteDNSEntryAddresses(ctx context.Context, target string) []string {
	addresses := []string{}
	if target == "" {
		return addresses
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, ip := range lookupSubsitePublicIPs(ctx, subsiteResolver, target) {
		addresses = append(addresses, ip.String())
	}
	return addresses
}

// IsSubsiteEdgeHost 保护平台入口和分配给域名验证的专属 CNAME 目标。
func IsSubsiteEdgeHost(host, target string) bool {
	if target == "" {
		return false
	}
	label, underTarget := strings.CutSuffix(host, "."+target)
	return host == target || underTarget && !strings.Contains(label, ".") && strings.HasPrefix(label, "newapi-")
}

type SubsiteDomainReadiness struct {
	TXTVerified          bool   `json:"txt_verified"`
	DNSVerified          bool   `json:"dns_verified"`
	DNSMethod            string `json:"dns_method"`
	CNAMEReady           bool   `json:"cname_ready"`
	RoutingDNSMethod     string `json:"routing_dns_method"`
	HTTPSReady           bool   `json:"https_ready"`
	RoutingReady         bool   `json:"routing_ready"`
	CNAMETarget          string `json:"cname_target"`
	ActivationRetryUntil int64  `json:"activation_retry_until,omitempty"`
	probeIPs             []netip.Addr
}

func (r SubsiteDomainReadiness) FullyVerified() bool {
	return r.DNSVerified && r.CNAMEReady && r.HTTPSReady && r.RoutingReady
}

type subsiteDomainResolver interface {
	LookupTXT(context.Context, string) ([]string, error)
	LookupCNAME(context.Context, string) (string, error)
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

// 任一地址族暂时查询失败时，拒绝用另一地址族的部分结果验证整条记录。
var subsiteResolver = &net.Resolver{PreferGo: true, StrictErrors: true}

// SubsiteTLSAskHandler 授权 Caddy 为已登记且已核验 DNS 的自定义域名签发证书。
func SubsiteTLSAskHandler(target string) http.Handler {
	return subsiteTLSAskHandler(target, subsiteResolver, SubsiteCNAMEClaimEnabled())
}

func subsiteTLSAskHandler(target string, resolver subsiteDomainResolver, claimEnabled bool) http.Handler {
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
		if !ok || IsSubsiteEdgeHost(host, target) || strings.HasSuffix(host, ".invalid") {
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
		readiness := checkSubsiteDomainDNS(ctx, domain, target, resolver, claimEnabled)
		if !readiness.DNSVerified || !readiness.CNAMEReady {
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

func checkSubsiteDomainDNS(ctx context.Context, domain model.SubsiteDomain, target string, resolver subsiteDomainResolver, claimEnabled bool) SubsiteDomainReadiness {
	readiness := SubsiteDomainReadiness{CNAMETarget: target}
	if domain.Platform || domain.TXTName == "" || domain.TXTValue == "" || IsSubsiteEdgeHost(domain.Host, target) {
		return readiness
	}
	var (
		canonical          string
		edgeIPs, domainIPs []netip.Addr
		checks             sync.WaitGroup
	)
	claimTarget, validClaim := model.NormalizeSubsiteHost(domain.TXTValue + "." + target)
	checks.Go(func() {
		if target != "" {
			if name, err := resolver.LookupCNAME(ctx, domain.Host+"."); err == nil {
				canonical, _ = model.NormalizeSubsiteHost(name)
			}
		}
		// 多个分站共用同一个入口，只有此次分配的专属 CNAME 才能证明认领者控制 DNS。
		if claimEnabled && target != "" && validClaim && IsSubsiteEdgeHost(claimTarget, target) && canonical == claimTarget {
			readiness.DNSMethod = "cname"
			return
		}
		records, err := resolver.LookupTXT(ctx, domain.TXTName+".")
		readiness.TXTVerified = err == nil && slices.Contains(records, domain.TXTValue)
		if readiness.TXTVerified {
			readiness.DNSMethod = "txt"
		}
	})
	if target != "" {
		checks.Go(func() { edgeIPs = lookupSubsitePublicIPs(ctx, resolver, target) })
		checks.Go(func() { domainIPs = lookupSubsitePublicIPs(ctx, resolver, domain.Host) })
	}
	checks.Wait()
	readiness.DNSVerified = readiness.DNSMethod != ""
	if len(edgeIPs) == 0 || len(domainIPs) == 0 || slices.ContainsFunc(domainIPs, func(ip netip.Addr) bool { return !slices.Contains(edgeIPs, ip) }) {
		return readiness
	}
	readiness.CNAMEReady = true
	readiness.RoutingDNSMethod = "address"
	if canonical != "" && canonical != domain.Host {
		readiness.RoutingDNSMethod = "cname"
	}
	readiness.probeIPs = domainIPs
	return readiness
}

// lookupSubsitePublicIPs 校验完整地址集合，遇到任一私有或保留地址即拒绝。
func lookupSubsitePublicIPs(ctx context.Context, resolver subsiteDomainResolver, host string) []netip.Addr {
	addresses, err := resolver.LookupNetIP(ctx, "ip", host+".")
	if err != nil {
		return nil
	}
	protection := common.SSRFProtection{}
	publicIPs := make([]netip.Addr, 0, len(addresses))
	for _, ip := range addresses {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.Zone() != "" || !protection.IsIPAccessAllowed(ip.AsSlice()) {
			return nil
		}
		if !slices.Contains(publicIPs, ip) {
			publicIPs = append(publicIPs, ip)
		}
	}
	return publicIPs
}

// CheckSubsiteDomain 查验控制权、平台入口指向和平台边缘提供的证书。
func CheckSubsiteDomain(ctx context.Context, domain model.SubsiteDomain) SubsiteDomainReadiness {
	return checkSubsiteDomain(ctx, domain, 6*time.Second)
}

// CheckSubsiteDNSRecords 在解析配置步骤只读取 DNS，不触发边缘证书签发。
func CheckSubsiteDNSRecords(ctx context.Context, domain model.SubsiteDomain) SubsiteDomainReadiness {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	return checkSubsiteDomainDNS(ctx, domain, SubsiteCNAMETarget(), subsiteResolver, SubsiteCNAMEClaimEnabled())
}

// CheckSubsiteDomainForActivation 允许首次按需签发在验证请求中完成握手。
func CheckSubsiteDomainForActivation(ctx context.Context, domain model.SubsiteDomain) SubsiteDomainReadiness {
	return checkSubsiteDomain(ctx, domain, 40*time.Second)
}

func checkSubsiteDomain(ctx context.Context, domain model.SubsiteDomain, timeout time.Duration) SubsiteDomainReadiness {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	readiness := CheckSubsiteDNSRecords(ctx, domain)
	if !readiness.DNSVerified || !readiness.CNAMEReady {
		return readiness
	}
	deadline, _ := ctx.Deadline()
	for i, ip := range readiness.probeIPs {
		// 为后续地址保留时间，首个地址的连接、证书或转发故障不会中断检查。
		attemptTimeout := time.Until(deadline) / time.Duration(len(readiness.probeIPs)-i)
		if attemptTimeout <= 0 {
			break
		}
		attempt, cancelAttempt := context.WithTimeout(ctx, attemptTimeout)
		httpsReady, routingReady := probeSubsiteDomain(attempt, domain, ip)
		cancelAttempt()
		readiness.HTTPSReady = readiness.HTTPSReady || httpsReady
		if routingReady {
			readiness.RoutingReady = true
			break
		}
	}
	return readiness
}

func probeSubsiteDomain(ctx context.Context, domain model.SubsiteDomain, address netip.Addr) (httpsReady, routingReady bool) {
	// 仅连接已验证的入口 IP，避免在 DNS 校验和 HTTP 请求之间再次解析域名。
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{ServerName: domain.Host, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, netip.AddrPortFrom(address, 443).String())
		},
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 64 << 10,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain.Host+"/.well-known/newapi-subsite", nil)
	if err != nil {
		return false, false
	}
	request.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(request)
	if err != nil {
		return false, false
	}
	defer response.Body.Close()
	return true, response.StatusCode == http.StatusNoContent && response.Header.Get("X-NewAPI-Subsite-Verification") == domain.TXTValue
}
