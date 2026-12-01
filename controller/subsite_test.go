package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubsiteDetailsIncludeCNAMETarget(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteDomain{}, &model.SubsiteGroup{}))
	site := model.Subsite{OwnerID: 12, Name: "Example site", Slug: "example", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	domain := model.SubsiteDomain{SiteID: site.ID, Host: "shop.example.org", Status: model.SubsitePending}
	require.NoError(t, db.Create(&domain).Error)

	for _, tc := range []struct {
		name, configured, expected string
		handler                    gin.HandlerFunc
	}{
		{"owner gets normalized target", " EDGE.Example.COM. ", "edge.example.com", GetOwnedSubsite},
		{"admin gets normalized target", " EDGE.Example.COM. ", "edge.example.com", AdminGetSubsite},
		{"missing target is empty", "", "", GetOwnedSubsite},
		{"invalid target is empty", "https://edge.example.com", "", GetOwnedSubsite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUBSITE_CNAME_TARGET", tc.configured)
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			c.Set("id", site.OwnerID)
			c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
			tc.handler(c)

			require.Equal(t, http.StatusOK, response.Code)
			var payload struct {
				Success bool `json:"success"`
				Data    struct {
					model.SubsiteDetail
					CNAMETarget *string `json:"cname_target"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
			require.True(t, payload.Success, response.Body.String())
			require.NotNil(t, payload.Data.CNAMETarget)
			assert.Equal(t, tc.expected, *payload.Data.CNAMETarget)
			require.NotNil(t, payload.Data.Site)
			assert.Equal(t, site.ID, payload.Data.Site.ID)
			require.Len(t, payload.Data.Domains, 1)
			assert.Equal(t, domain.Host, payload.Data.Domains[0].Host)
		})
	}
}

func TestVerifySubsiteDomainAutoActivation(t *testing.T) {
	ready := service.SubsiteDomainReadiness{TXTVerified: true, CNAMEReady: true, HTTPSReady: true, RoutingReady: true}
	dialects := []struct {
		name, env string
		typ       common.DatabaseType
	}{
		{"sqlite", "", common.DatabaseTypeSQLite},
		{"mysql", "TEST_MYSQL_DSN", common.DatabaseTypeMySQL},
		{"postgres", "TEST_POSTGRES_DSN", common.DatabaseTypePostgreSQL},
	}
	for _, dialect := range dialects {
		t.Run(dialect.name, func(t *testing.T) {
			dsn := os.Getenv(dialect.env)
			if dialect.env != "" && dsn == "" {
				t.Skip(dialect.env + " is not configured")
			}
			db, _ := newAuditTestDatabase(t, dialect.name, dsn)
			previousDB := model.DB
			previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
			model.DB = db
			common.SetDatabaseTypes(dialect.typ, previousLog)
			t.Cleanup(func() {
				model.DB = previousDB
				common.SetDatabaseTypes(previousMain, previousLog)
			})
			require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteDomain{}, &model.SubsiteGroup{}, &model.SubsiteAudit{}))
			versionQuery := "SELECT version()"
			if dialect.typ == common.DatabaseTypeSQLite {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("数据库版本：%s", version)

			for i, tc := range []struct {
				name, siteStatus, domainStatus string
				authRevision                   int64
				probeNotReady                  bool
				newDomainStatus                string
				wantHTTP                       int
				wantDomainStatus               string
				autoActivated                  bool
			}{
				{name: "active site activates verified domain", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsiteActive, autoActivated: true},
				{name: "failed routing leaves domain pending", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, probeNotReady: true, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending},
				{name: "pending site remains in approval", siteStatus: model.SubsitePending, domainStatus: model.SubsitePending, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending},
				{name: "disabled domain stays disabled", siteStatus: model.SubsiteActive, domainStatus: model.SubsiteDomainDisabled, authRevision: 2, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsiteDomainDisabled},
				{name: "administrator recovery remains manual", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, authRevision: 3, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending},
				{name: "stale probe cannot overwrite activation", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, probeNotReady: true, newDomainStatus: model.SubsiteActive, wantHTTP: http.StatusConflict, wantDomainStatus: model.SubsiteActive},
			} {
				t.Run(tc.name, func(t *testing.T) {
					slug := fmt.Sprintf("shop-%d", i)
					site := model.Subsite{OwnerID: 20 + i, Name: slug, Slug: slug, Status: tc.siteStatus}
					require.NoError(t, db.Create(&site).Error)
					domain := model.SubsiteDomain{
						SiteID: site.ID, Host: slug + ".example.org", Status: tc.domainStatus,
						TXTName: "_newapi-subsite." + slug + ".example.org", TXTValue: "newapi-domain-proof",
						AuthRevision: tc.authRevision,
					}
					require.NoError(t, db.Create(&domain).Error)
					response := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(response)
					c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
					c.Set("id", site.OwnerID)
					c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}, {Key: "domainId", Value: strconv.Itoa(domain.ID)}}
					verifySubsiteDomain(c, func(_ context.Context, snapshot model.SubsiteDomain) service.SubsiteDomainReadiness {
						assert.Equal(t, domain.ID, snapshot.ID)
						if tc.newDomainStatus != "" {
							require.NoError(t, db.Model(&domain).Update("status", tc.newDomainStatus).Error)
						}
						result := ready
						result.RoutingReady = !tc.probeNotReady
						return result
					})

					require.Equal(t, tc.wantHTTP, response.Code, response.Body.String())
					require.NoError(t, db.First(&domain, domain.ID).Error)
					assert.Equal(t, tc.wantDomainStatus, domain.Status)
					assert.Equal(t, tc.wantHTTP == http.StatusOK, domain.VerifiedAt > 0)
					require.NoError(t, db.First(&site, site.ID).Error)
					assert.Equal(t, tc.siteStatus, site.Status)
					var activationAudits []model.SubsiteAudit
					require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "domain_active").Find(&activationAudits).Error)
					if !tc.autoActivated {
						assert.Zero(t, domain.RecheckAt)
						assert.Empty(t, activationAudits)
						return
					}
					assert.Equal(t, domain.VerifiedAt+int64(model.SubsiteDomainRecheckInterval/time.Second), domain.RecheckAt)
					require.Len(t, activationAudits, 1)
					assert.Equal(t, site.OwnerID, activationAudits[0].ActorID)
					assert.Equal(t, domain.ID, activationAudits[0].SubjectID)
				})
			}
		})
	}
}
