package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
			resolver := subsiteTLSResolverFixture{txt: map[string]string{}, cname: map[string]string{}}
			for _, entry := range []struct {
				host, status, cname   string
				site                  int
				platform, matchingTXT bool
			}{
				{"pending.example.com", model.SubsitePending, target, active.ID, false, true},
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
				require.NoError(t, db.Create(&domain).Error)
				resolver.cname[entry.host+"."] = entry.cname + "."
				if entry.matchingTXT {
					resolver.txt[domain.TXTName+"."] = domain.TXTValue
				}
			}
			handler := subsiteTLSAskHandler(target, resolver)
			for _, entry := range []struct {
				request, peer, method string
				status                int
			}{
				{"?domain=PENDING.Example.COM.", "127.0.0.1:10000", http.MethodGet, http.StatusNoContent},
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
