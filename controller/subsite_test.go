package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubsiteBusinessMessageReturnsBadRequest(t *testing.T) {
	router := gin.New()
	router.GET("/withdrawal", func(c *gin.Context) {
		subsiteError(c, common.NewMessage("The withdrawal amount is below the configured minimum"))
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/withdrawal", nil))

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestSubsiteTransferInsufficientQuotaMessageUsesSelectedSource(t *testing.T) {
	for _, tc := range []struct {
		source  string
		message string
	}{
		{"commission", "Available commission is insufficient for this transfer. Select platform balance or reduce the amount."},
		{"platform", "Platform balance is insufficient for this transfer."},
	} {
		router := gin.New()
		router.POST("/transfer", func(c *gin.Context) {
			subsiteTransferMutationResult(c, tc.source, model.ErrSubsiteInsufficientQuota)
		})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/transfer", nil))

		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), tc.message)
	}
}

func TestSubsiteAuthorizationMessageReturnsForbidden(t *testing.T) {
	router := gin.New()
	router.GET("/withdrawal", func(c *gin.Context) {
		subsiteError(c, common.NewMessage("Unauthorized, insufficient privileges"))
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/withdrawal", nil))

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestSubsiteWithdrawalDetailRejectsMissingOwnerIdentity(t *testing.T) {
	router := gin.New()
	router.GET("/api/subsites/:id/owner/withdrawals/:orderId", GetSubsiteWithdrawalDetail(false))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/subsites/7/owner/withdrawals/32", nil))

	assert.Equal(t, http.StatusForbidden, response.Code)
}

func TestAdminSubsiteCodeReportsIncludeHistoricalCodesAndExcludeOtherSites(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previous := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previous })
	require.NoError(t, db.AutoMigrate(&model.SubsiteOperatingCredit{}, &model.SubsiteRedeemCode{}))
	operation := model.SubsiteOperatingCredit{SiteID: 8, OwnerID: 17, Source: "platform", Reference: "batch"}
	require.NoError(t, db.Create(&operation).Error)
	codes := []model.SubsiteRedeemCode{
		{SiteID: 8, OperationID: operation.ID, Status: "used", UsedBy: 22, CodeHash: "hidden1"},
		{SiteID: 8, OperationID: operation.ID, Status: "unused", ExpiresAt: 1, Kind: "bonus", CodeHash: "hidden2"},
		{SiteID: 9, OperationID: operation.ID, Status: "unused", CodeHash: "hidden3"},
	}
	require.NoError(t, db.Create(&codes).Error)
	require.NoError(t, db.Model(&codes[0]).Update("kind", nil).Error)
	router := gin.New()
	router.GET("/:id/codes", AdminListSubsiteRedeemCodes)
	router.GET("/:id/counts", AdminSubsiteRedeemCodeSummary)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/8/counts", nil))
	var counts struct {
		Success bool
		Data    []struct {
			Kind, Status string
			Total        int
		}
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &counts))
	require.True(t, counts.Success)
	summary := map[string]int{}
	for _, row := range counts.Data {
		summary[row.Kind+"/"+row.Status] = row.Total
	}
	assert.Equal(t, map[string]int{"/used": 1, "bonus/expired": 1}, summary)
	for _, tc := range []struct {
		kind string
		id   int64
	}{{"standard", codes[0].ID}, {"bonus", codes[1].ID}} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/8/codes?kind="+tc.kind, nil))
		var result struct {
			Success bool
			Data    struct {
				Total int
				Items []map[string]any
			}
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		require.True(t, result.Success, response.Body.String())
		assert.Equal(t, 1, result.Data.Total)
		require.Len(t, result.Data.Items, 1)
		row := result.Data.Items[0]
		assert.Equal(t, float64(tc.id), row["id"])
		assert.Equal(t, "platform", row["source"])
		assert.Equal(t, float64(17), row["owner_id"])
		if tc.kind == "bonus" {
			assert.Equal(t, "expired", row["status"])
		}
		assert.NotContains(t, row, "code")
		assert.NotContains(t, row, "code_hash")
	}
}

func TestSubsiteDetailsIncludeCNAMETarget(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteDomain{}, &model.SubsiteGroup{}, &model.SubsiteAudit{}, &model.SubsiteNotice{}))
	site := model.Subsite{OwnerID: 12, Name: "Example site", Slug: "example", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	domain := model.SubsiteDomain{SiteID: site.ID, Host: "shop.example.org", Status: model.SubsitePending}
	require.NoError(t, db.Create(&domain).Error)
	// 兼容升级前已删除的绑定，站长和平台管理员的详情都只返回当前绑定。
	require.NoError(t, db.Create(&model.SubsiteDomain{SiteID: site.ID, Host: "old.example.org", Status: model.SubsiteDomainRetired}).Error)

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
			c.Request = httptest.NewRequest(http.MethodGet, "/?dns_entry=1", nil)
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
			assert.NotContains(t, response.Body.String(), `"entry_addresses"`)
			require.NotNil(t, payload.Data.CNAMETarget)
			assert.Equal(t, tc.expected, *payload.Data.CNAMETarget)
			require.NotNil(t, payload.Data.Site)
			assert.Equal(t, site.ID, payload.Data.Site.ID)
			require.Len(t, payload.Data.Domains, 1)
			assert.Equal(t, domain.Host, payload.Data.Domains[0].Host)
		})
	}
}

func TestAdminReadsOnlyMaskedKeysForRequestedSubsiteMember(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.User{}, &model.Token{}))
	site := model.Subsite{OwnerID: 22, Slug: "keys", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	member := model.User{Username: "test-member", HomeSiteID: site.ID}
	require.NoError(t, db.Create(&member).Error)
	token := model.Token{UserId: member.Id, SiteID: site.ID, Key: "example-private-member-key", Name: "subsite key"}
	require.NoError(t, db.Create(&token).Error)
	require.NoError(t, db.Create(&model.Token{UserId: member.Id, Key: "example-private-main-key", Name: "main key"}).Error)
	router := gin.New()
	router.GET("/sites/:id/users/:userId/tokens", AdminListSubsiteUserTokens)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/sites/%d/users/%d/tokens", site.ID, member.Id), nil))
	var result struct {
		Success bool `json:"success"`
		Data    struct {
			Total int           `json:"total"`
			Items []model.Token `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	require.True(t, result.Success)
	assert.Equal(t, 1, result.Data.Total)
	require.Len(t, result.Data.Items, 1)
	assert.Equal(t, token.Id, result.Data.Items[0].Id)
	assert.Equal(t, model.MaskTokenKey(token.Key), result.Data.Items[0].Key)
	assert.NotContains(t, response.Body.String(), token.Key)
}

func TestAdminListSubsiteUsersScopesSearchAndPaginationToRegistrationSite(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.User{}))
	users := []model.User{
		{Id: 10, HomeSiteID: 1, Username: "31", Status: common.UserStatusEnabled},
		{Id: 20, HomeSiteID: 1, Username: "member", Status: common.UserStatusDisabled},
		{Id: 30, HomeSiteID: 1, Username: "deleted"},
		{Id: 31, HomeSiteID: 2, Username: "other-site"},
		{Id: 32, HomeSiteID: 0, Username: "main-site"},
	}
	for i := range users {
		users[i].AffCode = fmt.Sprintf("aff-%d", users[i].Id)
		users[i].DisplayName = fmt.Sprintf("用户 %d", users[i].Id)
		users[i].CreatedAt = 1700000000 + int64(users[i].Id)
	}
	require.NoError(t, db.Create(&users).Error)
	require.NoError(t, db.Delete(&users[2]).Error)
	router := gin.New()
	router.GET("/api/admin/subsites/:id/users", AdminListSubsiteUsers)
	for _, tc := range []struct {
		query string
		total int
		want  *model.User
	}{
		{"p=1&page_size=1", 2, &users[1]},
		{"p=2&page_size=1", 2, &users[0]},
		{"keyword=member", 1, &users[1]},
		{"keyword=20", 1, &users[1]},
		{"keyword=31", 1, &users[0]},
		{"keyword=main-site", 0, nil},
		{"keyword=deleted", 0, nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/admin/subsites/1/users?"+tc.query, nil))
			require.Equal(t, http.StatusOK, response.Code)
			var result struct {
				Success bool `json:"success"`
				Data    struct {
					Total int              `json:"total"`
					Items []map[string]any `json:"items"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
			require.True(t, result.Success, response.Body.String())
			assert.Equal(t, tc.total, result.Data.Total)
			if tc.want == nil {
				assert.Equal(t, []map[string]any{}, result.Data.Items)
				return
			}
			require.Len(t, result.Data.Items, 1)
			assert.Equal(t, map[string]any{
				"id": float64(tc.want.Id), "username": tc.want.Username, "display_name": tc.want.DisplayName,
				"status": float64(tc.want.Status), "created_at": float64(tc.want.CreatedAt),
			}, result.Data.Items[0])
		})
	}
}

func TestAdminSubsiteActivationRequirements(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	previousUsable := setting.UserUsableGroups2JSONString()
	previousRatios := ratio_setting.GroupRatio2JSONString()
	model.DB = db
	t.Cleanup(func() {
		model.DB = previousDB
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
	})
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"inactive":1}`))
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteDomain{}, &model.SubsiteGroup{}, &model.SubsiteAudit{}))
	for i, tc := range []struct {
		domainActive, groupAuthorized bool
		groupName, messageKey         string
	}{
		{false, false, "default", "Enable at least one domain and authorize and enable at least one group before activating this subsite."},
		{true, false, "default", "Authorize and enable at least one group before activating this subsite."},
		{false, true, "default", "Enable at least one domain before activating this subsite."},
		{true, true, "default", ""},
		{true, true, "inactive", "Authorize and enable at least one group before activating this subsite."},
	} {
		slug := fmt.Sprintf("activate-%d", i)
		site := model.Subsite{Slug: slug, OwnerID: i + 1, Status: model.SubsitePending}
		require.NoError(t, db.Create(&site).Error)
		domain := model.SubsiteDomain{Host: slug + ".example.org", SiteID: site.ID, Status: model.SubsitePending}
		if tc.domainActive {
			domain.Status = model.SubsiteActive
		}
		require.NoError(t, db.Create(&domain).Error)
		require.NoError(t, db.Create(&model.SubsiteGroup{SiteID: site.ID, GroupName: tc.groupName, Authorized: tc.groupAuthorized, Enabled: true, BaseRatio: 1, RetailRatio: 1}).Error)
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		c.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"status":"active"}`))
		c.Set("id", 1)
		c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
		AdminUpdateSubsite(c)
		var result struct {
			Success    bool   `json:"success"`
			MessageKey string `json:"message_key"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		require.NoError(t, db.First(&site, site.ID).Error)
		if tc.messageKey == "" {
			assert.Equal(t, http.StatusOK, response.Code)
			assert.True(t, result.Success)
			assert.Equal(t, model.SubsiteActive, site.Status)
		} else {
			assert.Equal(t, http.StatusConflict, response.Code)
			assert.False(t, result.Success)
			assert.Equal(t, tc.messageKey, result.MessageKey)
			assert.Equal(t, model.SubsitePending, site.Status)
		}
	}
}

func TestClosedSubsiteWithdrawalSwitchCanChangeIndependently(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteAudit{}))
	site := model.Subsite{Slug: "closed-withdrawals", OwnerID: 12, Status: model.SubsiteClosed}
	require.NoError(t, db.Create(&site).Error)
	require.NoError(t, db.Model(&site).Update("withdrawals_enabled", false).Error)

	for _, tc := range []struct {
		body    string
		status  int
		enabled bool
	}{
		{`{"withdrawals_enabled":true,"commission_bps":1000}`, http.StatusConflict, false},
		{`{"withdrawals_enabled":true,"invoice_enabled":true}`, http.StatusConflict, false},
		{`{"withdrawals_enabled":true}`, http.StatusOK, true},
		{`{"withdrawals_enabled":false}`, http.StatusOK, false},
	} {
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		c.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(tc.body))
		c.Set("id", 1)
		c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
		AdminUpdateSubsite(c)
		require.Equal(t, tc.status, response.Code, response.Body.String())
		require.NoError(t, db.First(&site, site.ID).Error)
		assert.Equal(t, tc.enabled, site.WithdrawalsEnabled)
		assert.False(t, site.InvoiceEnabled)
		assert.Equal(t, model.SubsiteClosed, site.Status)
		assert.Zero(t, site.CommissionBPS)
	}
}

func TestStatusHidesPlatformDocumentationOnSubsites(t *testing.T) {
	const docsLink = "https://docs.platform.example/guide"
	const navConfig = `{"docs":true,"pricing":{"enabled":false,"requireAuth":true}}`
	settings := operation_setting.GetGeneralSetting()
	previousDocs, previousOptions := settings.DocsLink, common.OptionMap
	t.Cleanup(func() {
		settings.DocsLink = previousDocs
		common.OptionMap = previousOptions
	})
	settings.DocsLink = docsLink
	common.OptionMap = map[string]string{"HeaderNavModules": navConfig}

	for _, tt := range []struct {
		name string
		site *model.Subsite
	}{
		{name: "主站使用已配置文档", site: nil},
		{name: "分站隐藏文档", site: &model.Subsite{ID: 1, Status: model.SubsiteActive}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
			if tt.site != nil {
				c.Request = c.Request.WithContext(model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{
					Site: tt.site, Host: "subsite.example",
				}))
			}
			GetStatus(c)
			require.Equal(t, http.StatusOK, response.Code)
			var payload struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
			if tt.site == nil {
				assert.Equal(t, docsLink, payload.Data["docs_link"])
				assert.Equal(t, navConfig, payload.Data["HeaderNavModules"])
				return
			}
			assert.NotContains(t, payload.Data, "docs_link")
			assert.NotContains(t, response.Body.String(), docsLink)
			assert.Equal(t, "no-store", response.Header().Get("Cache-Control"))
			nav, ok := payload.Data["HeaderNavModules"].(string)
			require.True(t, ok)
			assert.JSONEq(t, `{"docs":false,"pricing":{"enabled":false,"requireAuth":true}}`, nav)
		})
	}
}

func TestAdminSubsiteInvoicePolicyControlsPublicAvailability(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	settings := operation_setting.GetInvoiceSetting()
	previousEnabled := settings.Enabled
	t.Cleanup(func() { model.DB, settings.Enabled = previousDB, previousEnabled })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteAudit{}, &model.SubsiteRewardPolicy{}))
	for i, tc := range []struct {
		name, patch        string
		initial            bool
		platform, commerce bool
		wantSite, wantOpen bool
	}{
		{"默认关闭", "", false, true, true, false, false},
		{"总管理员开启", `{"invoice_enabled":true}`, false, true, true, true, true},
		{"旧客户端更新其他设置", `{"withdrawals_enabled":true}`, true, true, true, true, true},
		{"平台关闭", "", true, false, true, true, false},
		{"分站商业功能关闭", "", true, true, false, true, false},
		{"总管理员关闭", `{"invoice_enabled":false}`, true, true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings.Enabled = tc.platform
			site := model.Subsite{Slug: fmt.Sprintf("invoice-%d", i), OwnerID: i + 1, Status: model.SubsiteActive, InvoiceEnabled: tc.initial}
			require.NoError(t, db.Create(&site).Error)
			if tc.patch != "" {
				response := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(response)
				c.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(tc.patch))
				c.Set("id", 1)
				c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
				AdminUpdateSubsite(c)
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			}
			var current model.Subsite
			require.NoError(t, db.First(&current, site.ID).Error)
			assert.Equal(t, tc.wantSite, current.InvoiceEnabled)
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)
			c.Request = c.Request.WithContext(model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{
				Site: &current, CommerceEnabled: tc.commerce, Host: "invoice.example.org",
			}))
			GetStatus(c)
			var payload struct {
				Data map[string]any `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
			assert.Equal(t, tc.wantOpen, payload.Data["invoice_enabled"])
		})
	}
}

func TestSubsiteWithdrawalHistoryReturnsFormattedAmountsForAuthorizedRows(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteWithdrawal{}))
	site := model.Subsite{Slug: "withdrawal-history", OwnerID: 12, Status: model.SubsiteClosed}
	require.NoError(t, db.Create(&site).Error)
	for i, userID := range []int{site.OwnerID, 17} {
		require.NoError(t, db.Create(&model.SubsiteWithdrawal{SiteID: site.ID, TransferID: int64(i + 1), AffiliateWithdrawal: model.AffiliateWithdrawal{
			UserID: userID, RequestID: "history", AmountUnits: 1_500_000, FeeUnits: 100_000, NetUnits: 1_400_000, Status: "completed",
		}}).Error)
	}
	const ownerRoute = "/api/subsites/:id/owner/withdrawals"
	const adminRoute = "/api/admin/subsites/:id/withdrawals"
	router := gin.New()
	for _, route := range []string{ownerRoute, adminRoute} {
		router.GET(route, func(c *gin.Context) {
			actorID, err := strconv.Atoi(c.Query("actor"))
			require.NoError(t, err)
			c.Set("id", actorID)
			ListSubsiteWithdrawals(c)
		})
	}
	for _, tc := range []struct {
		path  string
		actor int
		want  []int
	}{
		{ownerRoute, site.OwnerID, []int{site.OwnerID}},
		{ownerRoute, 17, nil},
		{adminRoute, 1, []int{17, site.OwnerID}},
	} {
		response := httptest.NewRecorder()
		path := strings.Replace(tc.path, ":id", strconv.Itoa(site.ID), 1) + "?actor=" + strconv.Itoa(tc.actor)
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var result struct {
			Data struct {
				Items []model.SubsiteWithdrawal `json:"items"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		require.Len(t, result.Data.Items, len(tc.want))
		for i, row := range result.Data.Items {
			assert.Equal(t, tc.want[i], row.UserID)
			assert.Equal(t, "1.5", row.Amount)
			assert.Equal(t, "0.1", row.Fee)
			assert.Equal(t, "1.4", row.ActualAmount)
		}
	}
}

func TestAdminSubsiteWithdrawalQueueAcrossSites(t *testing.T) {
	for _, dialect := range []struct{ name, env string }{{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"}} {
		t.Run(dialect.name, func(t *testing.T) {
			dsn := os.Getenv(dialect.env)
			if dialect.env != "" && dsn == "" {
				t.Skip(dialect.env + " is not configured")
			}
			db, _ := newAuditTestDatabase(t, dialect.name, dsn)
			previous := model.DB
			model.DB = db
			t.Cleanup(func() { model.DB = previous })
			require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteWithdrawal{}))
			empty, err := model.GetSubsiteWithdrawalSummary(t.Context())
			require.NoError(t, err)
			assert.Equal(t, &model.SubsiteWithdrawalSummary{CompletedNetAmount: "0", CompletedFee: "0"}, empty)
			site := model.Subsite{Name: "旧站", Slug: "closed", OwnerID: 21, Status: model.SubsiteClosed}
			require.NoError(t, db.Create(&site).Error)
			orders := []model.SubsiteWithdrawal{
				{SiteID: site.ID, TransferID: 1, AffiliateWithdrawal: model.AffiliateWithdrawal{UserID: 17, RequestID: "first", Status: "pending", AmountUnits: 2_500_000, NetUnits: 2_400_000, FeeUnits: 100_000}},
				{SiteID: site.ID, TransferID: 2, AffiliateWithdrawal: model.AffiliateWithdrawal{UserID: 21, RequestID: "second", Status: "completed", AmountUnits: 2_000_000, NetUnits: 1_999_999, FeeUnits: 1}},
				{SiteID: site.ID + 1, TransferID: 3, AffiliateWithdrawal: model.AffiliateWithdrawal{UserID: 42, RequestID: "third", Status: "pending", AmountUnits: 3_500_000}},
			}
			require.NoError(t, db.Create(&orders).Error)
			totals, err := model.GetSubsiteWithdrawalSummary(t.Context())
			require.NoError(t, err)
			assert.Equal(t, &model.SubsiteWithdrawalSummary{CompletedNetAmount: "1.999999", CompletedFee: "0.000001", PendingCount: 2}, totals)
			const path = "/api/admin/subsites/withdrawals"
			router := gin.New()
			router.GET(path, AdminListSubsiteWithdrawals)
			for _, tc := range []struct {
				query, siteName, amount string
				total, index            int
			}{
				{"?page_size=1", "", "3.5", 3, 2},
				{"?status=pending&p=2&page_size=1", "旧站", "2.5", 2, 0},
			} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path+tc.query, nil))
				require.Equal(t, http.StatusOK, response.Code, response.Body.String())
				var result struct {
					Data struct {
						Total int
						Items []model.AdminSubsiteWithdrawal
					}
				}
				require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
				require.Len(t, result.Data.Items, 1)
				row := result.Data.Items[0]
				assert.Equal(t, tc.total, result.Data.Total)
				assert.Equal(t, orders[tc.index].ID, row.ID)
				assert.Equal(t, orders[tc.index].UserID, row.UserID)
				assert.Equal(t, orders[tc.index].SiteID, row.SiteID)
				assert.Equal(t, tc.siteName, row.SiteName)
				assert.Equal(t, tc.amount, row.Amount)
			}
		})
	}
}

func TestOwnerCommissionEntriesKeepOriginalBeneficiaryAndSubsite(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteCommissionEntry{}))
	site := model.Subsite{OwnerID: 31, Name: "Commission", Slug: "commission", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	entries := []model.SubsiteCommissionEntry{
		{SiteID: site.ID, OwnerID: site.OwnerID, HoldID: 1, Reference: "current", ConfirmedUnits: 1200, ReversedUnits: 200},
		{SiteID: site.ID, OwnerID: 39, HoldID: 2, Reference: "before-transfer"},
		{SiteID: site.ID + 1, OwnerID: site.OwnerID, HoldID: 3, Reference: "other-site"},
	}
	require.NoError(t, db.Create(&entries).Error)
	for _, owner := range []int{site.OwnerID, 39} {
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		c.Request = httptest.NewRequest(http.MethodGet, "/?p=1&page_size=1", nil)
		c.Set("id", owner)
		c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
		ListOwnedSubsiteCommissionEntries(c)
		require.Equal(t, http.StatusOK, response.Code)
		var payload struct {
			Success bool `json:"success"`
			Data    struct {
				Total int                            `json:"total"`
				Items []model.SubsiteCommissionEntry `json:"items"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
		require.True(t, payload.Success)
		if owner == site.OwnerID {
			assert.Equal(t, 1, payload.Data.Total)
			require.Len(t, payload.Data.Items, 1)
			assert.Equal(t, "current", payload.Data.Items[0].Reference)
			assert.EqualValues(t, 200, payload.Data.Items[0].ReversedUnits)
			assert.NotContains(t, response.Body.String(), "procurement_units")
		} else {
			assert.Zero(t, payload.Data.Total)
			assert.Empty(t, payload.Data.Items)
		}
	}
}

func TestSubsiteBrandModelPlazaDescription(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteAudit{}))
	site := model.Subsite{OwnerID: 12, Name: "Example", Slug: "example", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&site).Error)

	for _, test := range []struct {
		name        string
		description *string
		actor       int
		status      int
		want        string
	}{
		{"owner creates description", new("  ## 本站说明\n内容  "), site.OwnerID, http.StatusOK, "## 本站说明\n内容"},
		{"old client preserves description", nil, site.OwnerID, http.StatusOK, "## 本站说明\n内容"},
		{"another user cannot change description", new("changed"), 13, http.StatusNotFound, "## 本站说明\n内容"},
		{"over-limit description is rejected", new(strings.Repeat("测", 10001)), site.OwnerID, http.StatusBadRequest, "## 本站说明\n内容"},
		{"zero byte is rejected on all databases", new("text\x00"), site.OwnerID, http.StatusBadRequest, "## 本站说明\n内容"},
		{"owner clears description", new(""), site.OwnerID, http.StatusOK, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)
			body := gin.H{"name": site.Name}
			if test.description != nil {
				body["model_plaza_description"] = *test.description
			}
			data, err := common.Marshal(body)
			require.NoError(t, err)
			c.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(string(data)))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("id", test.actor)
			c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
			UpdateSubsiteBrand(c)
			require.Equal(t, test.status, response.Code, response.Body.String())
			require.NoError(t, db.First(&site, site.ID).Error)
			assert.Equal(t, test.want, site.ModelPlazaDescription)
		})
	}
}

func TestSubsiteBrandLogoURL(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB, previousDomains := model.DB, constant.TrustedRedirectDomains
	model.DB, constant.TrustedRedirectDomains = db, []string{"checkout.example.com"}
	t.Cleanup(func() {
		model.DB, constant.TrustedRedirectDomains = previousDB, previousDomains
	})
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteAudit{}))
	site := model.Subsite{OwnerID: 12, Name: "Example", Slug: "example", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	router := gin.New()
	router.PUT("/:id", func(c *gin.Context) { c.Set("id", site.OwnerID) }, UpdateSubsiteBrand)
	path := fmt.Sprintf("/%d", site.ID)

	const ossLogo = "https://fixture-bucket.oss-cn-beijing.aliyuncs.com/logo.jpg?signature=fixture%2Fvalue"
	for _, test := range []struct {
		name   string
		input  string
		status int
		want   string
	}{
		{"OSS logo outside the payment allowlist", " " + ossLogo + " ", http.StatusOK, ossLogo},
		{"reject HTTP", "http://cdn.example.com/logo.jpg", http.StatusBadRequest, ossLogo},
		{"reject credentials", "https://user:secret@cdn.example.com/logo.jpg", http.StatusBadRequest, ossLogo},
		{"reject local address", "https://127.0.0.1/logo.jpg", http.StatusBadRequest, ossLogo},
		{"reject internal domain", "https://assets.local/logo.jpg", http.StatusBadRequest, ossLogo},
		{"reject invalid port", "https://cdn.example.com:65536/logo.jpg", http.StatusBadRequest, ossLogo},
		{"clear the logo", "", http.StatusOK, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, err := common.Marshal(gin.H{"name": site.Name, "logo_url": test.input})
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, test.status, rec.Code, rec.Body.String())
			if test.status == http.StatusBadRequest {
				assert.Contains(t, rec.Body.String(), "Enter a valid HTTPS URL.")
			}
			var saved model.Subsite
			require.NoError(t, db.First(&saved, site.ID).Error)
			assert.Equal(t, test.want, saved.LogoURL)
		})
	}
}

func TestSubsiteCustomSMTPAcceptsOwnerHostWithoutAllowlist(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	t.Setenv("CRYPTO_SECRET", "subsite-smtp-test-secret")
	t.Setenv("SUBSITE_SMTP_HOSTS", "")
	require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteAudit{}))
	for i, tc := range []struct {
		name   string
		host   string
		port   int
		status int
	}{
		{"SMTP hostname on port 465", "smtp.example.com", 465, http.StatusOK},
		{"SMTP hostname on port 587", "mail.example.net", 587, http.StatusOK},
		{"reject IP literal", "127.0.0.1", 465, http.StatusBadRequest},
		{"reject unsupported port", "smtp.example.com", 25, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := model.Subsite{OwnerID: i + 12, Name: "Example", Slug: fmt.Sprintf("example-%d", i), Status: model.SubsiteActive}
			require.NoError(t, db.Create(&site).Error)
			body, err := common.Marshal(subsiteSecurityRequest{
				TurnstileMode: service.SubsiteSecurityOff, MailMode: service.SubsiteSecurityCustom,
				MailHost: tc.host, MailPort: tc.port, MailAddress: "sender@example.com", MailAccount: "api_token", MailPassword: "fixture",
			})
			require.NoError(t, err)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(string(body)))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("id", site.OwnerID)
			c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
			UpdateSubsiteSecurity(c)
			require.Equal(t, tc.status, rec.Code, rec.Body.String())

			var saved model.Subsite
			require.NoError(t, db.First(&saved, site.ID).Error)
			if tc.status == http.StatusBadRequest {
				assert.Empty(t, saved.MailHost)
				return
			}
			assert.Equal(t, tc.host, saved.MailHost)
			assert.Equal(t, tc.port, saved.MailPort)
		})
	}
}

func TestSubsiteMailTestReportsUnreadablePassword(t *testing.T) {
	db, _ := newAuditTestDatabase(t, "sqlite", "")
	previousDB := model.DB
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	t.Setenv("CRYPTO_SECRET", "subsite-smtp-test-secret")
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Subsite{}, &model.SubsiteAudit{}))
	owner := model.User{Username: "owner", Email: "owner@example.com"}
	require.NoError(t, db.Create(&owner).Error)
	site := model.Subsite{
		OwnerID: owner.Id, Name: "Example", Slug: "example", Status: model.SubsiteActive,
		MailMode: service.SubsiteSecurityCustom, MailHost: "smtp.example.com", MailPort: 465,
		MailAddress: "sender@example.com", MailAccount: "api_token", MailPassword: "invalid-encrypted-password",
	}
	require.NoError(t, db.Create(&site).Error)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	c.Set("id", owner.Id)
	c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}}
	TestSubsiteMail(c)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var response struct {
		MessageKey string `json:"message_key"`
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, "Could not read the saved SMTP password. Enter it again and save changes.", response.MessageKey)
	assert.NotContains(t, rec.Body.String(), site.MailPassword)
}

func TestVerifySubsiteDomainAutoActivation(t *testing.T) {
	ready := service.SubsiteDomainReadiness{DNSVerified: true, CNAMEReady: true, HTTPSReady: true, RoutingReady: true}
	const groupRatios = `{"default":1,"pro":0.4,"auto":1,"internal":2}`
	const usableGroups = `{"default":"Default","pro":"Pro","auto":"Auto"}`
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousUsable := setting.UserUsableGroups2JSONString()
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(groupRatios))
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios)) })
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(usableGroups))
	t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable)) })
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
			require.NoError(t, db.AutoMigrate(&model.Subsite{}, &model.SubsiteDomain{}, &model.SubsiteGroup{}, &model.SubsiteAudit{}, &model.Option{},
				&model.SubsiteSupplyGroup{}, &model.SubsiteSupplyAccount{}, &model.SubsiteSupplyMembership{}))
			require.NoError(t, db.Save(&model.Option{Key: "GroupRatio", Value: groupRatios}).Error)
			require.NoError(t, db.Save(&model.Option{Key: "UserUsableGroups", Value: usableGroups}).Error)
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
				opensSite                      bool
				retryActivation                bool
				dnsOnly                        bool
			}{
				{name: "active site activates verified domain", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsiteActive, autoActivated: true},
				{name: "DNS setup check leaves activation and retry schedule untouched", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending, dnsOnly: true},
				{name: "failed routing schedules a bounded activation retry", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, probeNotReady: true, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending, retryActivation: true},
				{name: "first verified domain opens pending site and lists selectable priced groups", siteStatus: model.SubsitePending, domainStatus: model.SubsitePending, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsiteActive, autoActivated: true, opensSite: true},
				{name: "verified active domain opens a pending site on manual recheck", siteStatus: model.SubsitePending, domainStatus: model.SubsiteActive, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsiteActive, opensSite: true},
				{name: "pending site retries first certificate before opening", siteStatus: model.SubsitePending, domainStatus: model.SubsitePending, probeNotReady: true, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending, retryActivation: true},
				{name: "DNS check alone cannot open a pending site", siteStatus: model.SubsitePending, domainStatus: model.SubsitePending, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending, dnsOnly: true},
				{name: "suspended site stays suspended after verification", siteStatus: model.SubsiteSuspended, domainStatus: model.SubsitePending, wantHTTP: http.StatusConflict, wantDomainStatus: model.SubsitePending},
				{name: "disabled domain stays disabled", siteStatus: model.SubsiteActive, domainStatus: model.SubsiteDomainDisabled, authRevision: 2, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsiteDomainDisabled},
				{name: "administrator recovery remains manual", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, authRevision: 3, wantHTTP: http.StatusOK, wantDomainStatus: model.SubsitePending},
				{name: "stale probe cannot overwrite activation", siteStatus: model.SubsiteActive, domainStatus: model.SubsitePending, probeNotReady: true, newDomainStatus: model.SubsiteActive, wantHTTP: http.StatusConflict, wantDomainStatus: model.SubsiteActive},
			} {
				t.Run(tc.name, func(t *testing.T) {
					slug := fmt.Sprintf("shop-%d", i)
					site := model.Subsite{OwnerID: 20 + i, Name: slug, Slug: slug, Status: tc.siteStatus, MaxMarkup: 3}
					require.NoError(t, db.Create(&site).Error)
					domain := model.SubsiteDomain{
						SiteID: site.ID, Host: slug + ".example.org", Status: tc.domainStatus,
						TXTName: "_newapi-subsite." + slug + ".example.org", TXTValue: "newapi-domain-proof",
						AuthRevision: tc.authRevision,
					}
					require.NoError(t, db.Create(&domain).Error)
					t.Cleanup(func() { require.NoError(t, db.Delete(&model.SubsiteDomain{}, domain.ID).Error) })
					response := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(response)
					c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
					if tc.dnsOnly {
						c.Request.URL.RawQuery = "stage=dns"
					}
					c.Set("id", site.OwnerID)
					c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(site.ID)}, {Key: "domainId", Value: strconv.Itoa(domain.ID)}}
					verifySubsiteDomain(c, func(_ context.Context, snapshot model.SubsiteDomain) service.SubsiteDomainReadiness {
						assert.Equal(t, domain.ID, snapshot.ID)
						if tc.dnsOnly {
							return service.SubsiteDomainReadiness{DNSVerified: true, CNAMEReady: true}
						}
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
					assert.Equal(t, tc.wantHTTP == http.StatusOK && !tc.dnsOnly, domain.VerifiedAt > 0)
					if tc.dnsOnly {
						var responseData struct {
							Data service.SubsiteDomainReadiness `json:"data"`
						}
						require.NoError(t, common.Unmarshal(response.Body.Bytes(), &responseData))
						assert.True(t, responseData.Data.DNSVerified && responseData.Data.CNAMEReady)
						assert.False(t, responseData.Data.HTTPSReady || responseData.Data.RoutingReady)
						assert.Zero(t, domain.RecheckAt)
						assert.Zero(t, domain.HTTPSReadyAt)
					}
					require.NoError(t, db.First(&site, site.ID).Error)
					wantSiteStatus := tc.siteStatus
					if tc.opensSite {
						wantSiteStatus = model.SubsiteActive
					}
					assert.Equal(t, wantSiteStatus, site.Status)
					var openingAudits []model.SubsiteAudit
					require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "site_auto_active").Find(&openingAudits).Error)
					if tc.opensSite {
						require.Len(t, openingAudits, 1)
						assert.Equal(t, site.OwnerID, openingAudits[0].ActorID)
						assert.Equal(t, domain.ID, openingAudits[0].SubjectID)
					} else {
						assert.Empty(t, openingAudits)
					}
					var activationAudits []model.SubsiteAudit
					require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "domain_active").Find(&activationAudits).Error)
					details, err := model.GetSubsiteDetail(t.Context(), site.ID, site.OwnerID)
					require.NoError(t, err)
					require.Len(t, details.Domains, 1)
					if tc.autoActivated || tc.opensSite {
						require.Len(t, details.Groups, 2)
						quotes, err := model.GetSubsiteQuotes(t.Context(), site.ID, 0)
						require.NoError(t, err)
						require.Len(t, quotes, 2)
						assert.Equal(t, 1.0, quotes["default"].RetailRatio)
						assert.Equal(t, 0.4, quotes["pro"].FloorRatio)
						assert.Equal(t, 0.4, quotes["pro"].RetailRatio)
					} else {
						assert.Empty(t, details.Groups)
					}
					if tc.retryActivation {
						require.Empty(t, activationAudits)
						initial := domain.VerifiedAt
						var verifyResponse struct {
							Data service.SubsiteDomainReadiness `json:"data"`
						}
						require.NoError(t, common.Unmarshal(response.Body.Bytes(), &verifyResponse))
						assert.Equal(t, initial+int64(model.SubsiteDomainActivationWindow/time.Second), verifyResponse.Data.ActivationRetryUntil)
						assert.Equal(t, verifyResponse.Data.ActivationRetryUntil, details.Domains[0].ActivationRetryUntil)
						due := time.Unix(domain.RecheckAt, 0)
						require.Equal(t, initial+60, due.Unix())
						notDue, err := model.NextSubsiteDomainActivationRetry(t.Context(), due.Add(-time.Second))
						require.NoError(t, err)
						assert.Nil(t, notDue)
						current, err := model.NextSubsiteDomainActivationRetry(t.Context(), due)
						require.NoError(t, err)
						require.NotNil(t, current)
						assert.Equal(t, domain.ID, current.ID)
						late, err := model.NextSubsiteDomainActivationRetry(t.Context(), time.Unix(initial, 0).Add(model.SubsiteDomainActivationWindow))
						require.NoError(t, err)
						require.NotNil(t, late)
						assert.Equal(t, domain.ID, late.ID)
						waiting := service.SubsiteDomainReadiness{DNSVerified: true, CNAMEReady: true}
						require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), *current, waiting, due))
						require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), *current, ready, due))
						require.NoError(t, db.First(&domain, domain.ID).Error)
						assert.Equal(t, model.SubsitePending, domain.Status)
						assert.Equal(t, initial, domain.VerifiedAt)
						next := due.Add(model.SubsiteDomainRecheckInterval)
						assert.Equal(t, next.Unix(), domain.RecheckAt)
						require.NoError(t, db.Model(&site).Update("status", model.SubsiteSuspended).Error)
						require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), domain, ready, next))
						require.NoError(t, db.First(&domain, domain.ID).Error)
						assert.Equal(t, model.SubsitePending, domain.Status)
						require.NoError(t, db.Model(&site).Update("status", tc.siteStatus).Error)
						require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), domain, ready, next))
						require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), domain, ready, next))
						require.NoError(t, db.First(&domain, domain.ID).Error)
						assert.Equal(t, model.SubsiteActive, domain.Status)
						require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "domain_active").Find(&activationAudits).Error)
						require.Len(t, activationAudits, 1)
						assert.Zero(t, activationAudits[0].ActorID)
						require.NoError(t, db.First(&site, site.ID).Error)
						assert.Equal(t, model.SubsiteActive, site.Status)
						if tc.siteStatus == model.SubsitePending {
							require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "site_auto_active").Find(&openingAudits).Error)
							require.Len(t, openingAudits, 1)
							assert.Zero(t, openingAudits[0].ActorID)
							assert.Equal(t, domain.ID, openingAudits[0].SubjectID)
						}
						quotes, err := model.GetSubsiteQuotes(t.Context(), site.ID, 0)
						require.NoError(t, err)
						require.Len(t, quotes, 2)
						assert.Equal(t, 0.4, quotes["pro"].RetailRatio)
						return
					}
					assert.Zero(t, details.Domains[0].ActivationRetryUntil)
					assert.NotContains(t, response.Body.String(), "activation_retry_until")
					if !tc.autoActivated {
						if tc.domainStatus != model.SubsiteActive {
							assert.Zero(t, domain.RecheckAt)
						}
						assert.Empty(t, activationAudits)
						return
					}
					assert.Equal(t, domain.VerifiedAt+int64(model.SubsiteDomainRecheckInterval/time.Second), domain.RecheckAt)
					require.Len(t, activationAudits, 1)
					assert.Equal(t, site.OwnerID, activationAudits[0].ActorID)
					assert.Equal(t, domain.ID, activationAudits[0].SubjectID)
				})
			}

			t.Run("background recheck opens a previously verified domain only once", func(t *testing.T) {
				now := time.Now()
				verifiedAt := now.Add(-time.Hour).Unix()
				site := model.Subsite{OwnerID: 100, Name: "Legacy", Slug: "legacy", Status: model.SubsitePending}
				require.NoError(t, db.Create(&site).Error)
				domain := model.SubsiteDomain{
					SiteID: site.ID, Host: "legacy.example.org", Status: model.SubsiteActive,
					TXTName: "_newapi-subsite.legacy.example.org", TXTValue: "proof",
					VerifiedAt: verifiedAt, CNAMEReadyAt: verifiedAt, HTTPSReadyAt: verifiedAt,
					RecheckAt: now.Unix(),
				}
				require.NoError(t, db.Create(&domain).Error)
				due, err := model.ListDueSubsiteDomains(t.Context(), now.Unix())
				require.NoError(t, err)
				require.Contains(t, due, domain)

				_, err = model.RecordSubsiteDomainRecheck(t.Context(), domain, true, now.Unix())
				require.NoError(t, err)
				_, err = model.RecordSubsiteDomainRecheck(t.Context(), domain, true, now.Unix())
				require.NoError(t, err)
				require.NoError(t, db.First(&site, site.ID).Error)
				assert.Equal(t, model.SubsiteActive, site.Status)
				var openings []model.SubsiteAudit
				require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "site_auto_active").Find(&openings).Error)
				require.Len(t, openings, 1)
				assert.Zero(t, openings[0].ActorID)
				assert.Equal(t, domain.ID, openings[0].SubjectID)
			})

			t.Run("background retry discovers a previously verified pending domain without a scheduled retry", func(t *testing.T) {
				now := time.Now()
				verifiedAt := now.Add(-time.Hour).Unix()
				site := model.Subsite{OwnerID: 101, Name: "Legacy pending", Slug: "legacy-pending", Status: model.SubsitePending}
				require.NoError(t, db.Create(&site).Error)
				domain := model.SubsiteDomain{
					SiteID: site.ID, Host: "legacy-pending.example.org", Status: model.SubsitePending,
					TXTName: "_newapi-subsite.legacy-pending.example.org", TXTValue: "proof",
					VerifiedAt: verifiedAt, CNAMEReadyAt: verifiedAt, HTTPSReadyAt: verifiedAt,
				}
				require.NoError(t, db.Create(&domain).Error)
				candidate, err := model.NextSubsiteDomainActivationRetry(t.Context(), now)
				require.NoError(t, err)
				require.NotNil(t, candidate)
				require.Equal(t, domain.ID, candidate.ID)
				require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), *candidate, ready, now))
				require.NoError(t, db.First(&site, site.ID).Error)
				assert.Equal(t, model.SubsiteActive, site.Status)
				require.NoError(t, db.First(&domain, domain.ID).Error)
				assert.Equal(t, model.SubsiteActive, domain.Status)
			})

			t.Run("new binding completes in background after slow DNS and certificate issuance", func(t *testing.T) {
				now := time.Now()
				site := model.Subsite{OwnerID: 102, Name: "Automatic", Slug: "automatic", Status: model.SubsitePending}
				require.NoError(t, db.Create(&site).Error)
				domain := model.SubsiteDomain{
					SiteID: site.ID, Host: "automatic.example.org", Status: model.SubsitePending,
					TXTName: "_newapi-subsite.automatic.example.org", TXTValue: "proof", RecheckAt: now.Unix(),
				}
				require.NoError(t, db.Create(&domain).Error)
				for _, probe := range []struct {
					at    time.Time
					state service.SubsiteDomainReadiness
				}{
					{now, service.SubsiteDomainReadiness{}},
					{now.Add(time.Hour), service.SubsiteDomainReadiness{DNSVerified: true, CNAMEReady: true}},
					{now.Add(2 * time.Hour), service.SubsiteDomainReadiness{DNSVerified: true, CNAMEReady: true, HTTPSReady: true}},
					{now.Add(3 * time.Hour), ready},
				} {
					candidate, err := model.NextSubsiteDomainActivationRetry(t.Context(), probe.at)
					require.NoError(t, err)
					require.NotNil(t, candidate)
					require.Equal(t, domain.ID, candidate.ID)
					require.NoError(t, applySubsiteDomainActivationRetry(t.Context(), *candidate, probe.state, probe.at))
					require.NoError(t, db.First(&domain, domain.ID).Error)
					if !probe.state.FullyVerified() {
						assert.Equal(t, model.SubsitePending, domain.Status)
						assert.Greater(t, domain.RecheckAt, probe.at.Unix())
					}
				}
				assert.Equal(t, model.SubsiteActive, domain.Status)
				require.NoError(t, db.First(&site, site.ID).Error)
				assert.Equal(t, model.SubsiteActive, site.Status)
			})
		})
	}
}
