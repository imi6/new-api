package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

type subsiteTLSResolverFixture struct {
	txt   map[string]string
	cname map[string]string
	ips   map[string][]netip.Addr
}

func (f subsiteTLSResolverFixture) LookupTXT(_ context.Context, name string) ([]string, error) {
	if value := f.txt[name]; value != "" {
		return []string{value}, nil
	}
	return nil, errors.New("TXT record not found")
}

func (f subsiteTLSResolverFixture) LookupCNAME(_ context.Context, name string) (string, error) {
	if value := f.cname[name]; value != "" {
		return value, nil
	}
	return "", errors.New("CNAME record not found")
}

func (f subsiteTLSResolverFixture) LookupNetIP(_ context.Context, _, name string) ([]netip.Addr, error) {
	if addresses := f.ips[name]; len(addresses) != 0 {
		return addresses, nil
	}
	return nil, errors.New("address record not found")
}

func TestSubsiteDomainDNS(t *testing.T) {
	const target = "edge.example.com"
	domain := model.SubsiteDomain{Host: "custom.example.com", TXTName: "_newapi-subsite.custom.example.com", TXTValue: "newapi-example-proof"}
	ipv4 := netip.MustParseAddr("1.1.1.1")
	ipv6 := netip.MustParseAddr("2606:4700:4700::1111")
	privateIP := netip.MustParseAddr("::ffff:127.0.0.1")
	foreignIP := netip.MustParseAddr("8.8.8.8")
	for _, tc := range []struct {
		name          string
		canonical     string
		status        string
		httpsReadyAt  int64
		claimEnabled  bool
		validTXT      bool
		edgeIPs       []netip.Addr
		domainIPs     []netip.Addr
		wantOwnership string
		wantRouting   string
	}{
		{name: "assigned CNAME proves ownership", canonical: domain.TXTValue + "." + target, claimEnabled: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantOwnership: "cname", wantRouting: "cname"},
		{name: "assigned CNAME feature disabled", canonical: domain.TXTValue + "." + target, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantRouting: "cname"},
		{name: "shared CNAME cannot claim a domain", canonical: target, claimEnabled: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantRouting: "cname"},
		{name: "another assignment cannot claim a domain", canonical: "newapi-foreign-proof." + target, claimEnabled: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantRouting: "cname"},
		{name: "legacy TXT with shared CNAME", canonical: target, validTXT: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantOwnership: "txt", wantRouting: "cname"},
		{name: "legacy TXT with canonical edge alias", canonical: "origin.example.net", validTXT: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantOwnership: "txt", wantRouting: "cname"},
		{name: "new binding requires a CNAME even with valid TXT and matching addresses", canonical: domain.Host, status: model.SubsitePending, validTXT: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantOwnership: "txt"},
		{name: "legacy HTTPS-verified binding keeps address routing", status: model.SubsiteActive, httpsReadyAt: 1, validTXT: true, edgeIPs: []netip.Addr{ipv4, ipv6}, domainIPs: []netip.Addr{ipv6}, wantOwnership: "txt", wantRouting: "address"},
		{name: "active status alone does not permit address routing", status: model.SubsiteActive, validTXT: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4}, wantOwnership: "txt"},
		{name: "legacy addresses still require proof of ownership", status: model.SubsiteActive, httpsReadyAt: 1, claimEnabled: true, edgeIPs: []netip.Addr{ipv4, ipv6}, domainIPs: []netip.Addr{ipv4}, wantRouting: "address"},
		{name: "TXT without usable edge routing", canonical: target, validTXT: true, edgeIPs: []netip.Addr{ipv4}, wantOwnership: "txt"},
		{name: "all customer addresses must match", canonical: target, validTXT: true, edgeIPs: []netip.Addr{ipv4, ipv6}, domainIPs: []netip.Addr{ipv4, foreignIP}, wantOwnership: "txt"},
		{name: "mixed public and loopback customer addresses", canonical: domain.TXTValue + "." + target, claimEnabled: true, edgeIPs: []netip.Addr{ipv4}, domainIPs: []netip.Addr{ipv4, privateIP}, wantOwnership: "cname"},
		{name: "mixed public and loopback edge addresses", canonical: target, validTXT: true, edgeIPs: []netip.Addr{ipv4, privateIP}, domainIPs: []netip.Addr{ipv4}, wantOwnership: "txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolver := subsiteTLSResolverFixture{
				txt:   map[string]string{},
				cname: map[string]string{domain.Host + ".": tc.canonical},
				ips:   map[string][]netip.Addr{target + ".": tc.edgeIPs, domain.Host + ".": tc.domainIPs},
			}
			if tc.validTXT {
				resolver.txt[domain.TXTName+"."] = domain.TXTValue
			}
			current := domain
			current.Status, current.HTTPSReadyAt = tc.status, tc.httpsReadyAt
			readiness := checkSubsiteDomainDNS(t.Context(), current, target, resolver, tc.claimEnabled)
			assert.Equal(t, tc.wantOwnership, readiness.DNSMethod)
			assert.Equal(t, tc.wantOwnership != "", readiness.DNSVerified)
			assert.Equal(t, tc.wantOwnership == "txt", readiness.TXTVerified)
			assert.Equal(t, tc.wantRouting, readiness.RoutingDNSMethod)
			assert.Equal(t, tc.wantRouting != "", readiness.CNAMEReady)
			if tc.wantRouting != "" {
				assert.Equal(t, tc.domainIPs, readiness.probeIPs)
			} else {
				assert.Empty(t, readiness.probeIPs)
			}
		})
	}
}

func TestSubsiteTLSAskDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{
				NamingStrategy: schema.NamingStrategy{TablePrefix: "tls_" + uuid.NewString()[:8] + "_"},
				Logger:         logger.Default.LogMode(logger.Silent),
			})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			previousDB := model.DB
			model.DB = db
			t.Cleanup(func() {
				assert.NoError(t, db.Migrator().DropTable(&model.SubsiteDomain{}, &model.Subsite{}))
				model.DB = previousDB
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteDomain{}))
			active := model.Subsite{OwnerID: 1, Name: "Active site", Slug: "active", Status: model.SubsiteActive}
			closed := model.Subsite{OwnerID: 2, Name: "Closed site", Slug: "closed", Status: model.SubsiteClosed}
			require.NoError(t, db.Create(&active).Error)
			require.NoError(t, db.Create(&closed).Error)
			const target = "edge.example.com"
			ip := netip.MustParseAddr("1.1.1.1")
			resolver := subsiteTLSResolverFixture{
				txt: map[string]string{}, cname: map[string]string{}, ips: map[string][]netip.Addr{target + ".": {ip}},
			}
			for _, entry := range []struct {
				host, status, cname   string
				site                  int
				platform, matchingTXT bool
			}{
				{"pending.example.com", model.SubsitePending, target, active.ID, false, true},
				{"cname-claim.example.com", model.SubsitePending, "newapi-issued-proof." + target, active.ID, false, false},
				{"apex.example.com", model.SubsitePending, "apex.example.com", active.ID, false, true},
				{"existing-address.example.com", model.SubsiteActive, "existing-address.example.com", active.ID, false, true},
				{"dns-drift.example.com", model.SubsitePending, "wrong.example.com", active.ID, false, true},
				{"missing-proof.example.com", model.SubsitePending, target, active.ID, false, false},
				{"disabled.example.com", model.SubsiteDomainDisabled, target, active.ID, false, true},
				{"retired.example.com", model.SubsiteDomainRetired, target, active.ID, false, true},
				{"platform.example.com", model.SubsiteActive, target, active.ID, true, true},
				{"closed-pending.example.com", model.SubsitePending, target, closed.ID, false, true},
				{"closed-active.example.com", model.SubsiteActive, target, closed.ID, false, true},
			} {
				domain := model.SubsiteDomain{SiteID: entry.site, Host: entry.host, Status: entry.status, Platform: entry.platform,
					TXTName: "_newapi-subsite." + entry.host, TXTValue: "ownership-" + entry.host, VerifiedAt: 1, CNAMEReadyAt: 1}
				if entry.host == "cname-claim.example.com" {
					domain.TXTValue = "newapi-issued-proof"
				}
				if entry.host == "existing-address.example.com" {
					domain.HTTPSReadyAt = 1
				}
				require.NoError(t, db.Create(&domain).Error)
				resolver.cname[entry.host+"."] = entry.cname + "."
				if entry.host != "dns-drift.example.com" {
					resolver.ips[entry.host+"."] = []netip.Addr{ip}
				}
				if entry.matchingTXT {
					resolver.txt[domain.TXTName+"."] = domain.TXTValue
				}
			}
			handler := subsiteTLSAskHandler(target, resolver, true)
			for _, entry := range []struct {
				request, peer, method string
				status                int
			}{
				{"?domain=PENDING.Example.COM.", "127.0.0.1:10000", http.MethodGet, http.StatusNoContent},
				{"?domain=cname-claim.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusNoContent},
				{"?domain=apex.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=existing-address.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusNoContent},
				{"?domain=closed-active.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusNoContent},
				{"?domain=closed-pending.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=dns-drift.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=missing-proof.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=disabled.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=retired.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=platform.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=unknown.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=*.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusForbidden},
				{"?domain=pending.example.com&domain=unknown.example.com", "127.0.0.1:10000", http.MethodGet, http.StatusBadRequest},
				{"?domain=pending.example.com", "127.0.0.1:10000", http.MethodPost, http.StatusMethodNotAllowed},
				{"?domain=pending.example.com", "192.0.2.10:10000", http.MethodGet, http.StatusNotFound},
			} {
				request := httptest.NewRequest(entry.method, SubsiteTLSAskPath+entry.request, nil)
				request.RemoteAddr = entry.peer
				request.Header.Set("X-Forwarded-For", "127.0.0.1")
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				assert.Equal(t, entry.status, response.Code, "%s %s from %s", entry.method, entry.request, entry.peer)
				assert.Empty(t, response.Body.String())
			}
		})
	}
}
