package openai

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestSubsiteRealtimeSettlesAndRejectsRevokedKey(t *testing.T) {
	for _, database := range []common.DatabaseType{common.DatabaseTypeSQLite, common.DatabaseTypeMySQL, common.DatabaseTypePostgreSQL} {
		t.Run(string(database), func(t *testing.T) {
			testSubsiteRealtimeRevocationCases(t, database)
		})
	}
}

func testSubsiteRealtimeRevocationCases(t *testing.T, database common.DatabaseType) {
	t.Helper()
	var dialector gorm.Dialector
	switch database {
	case common.DatabaseTypeSQLite:
		dialector = sqlite.Open(":memory:")
	case common.DatabaseTypeMySQL:
		dsn := os.Getenv("TEST_MYSQL_DSN")
		if dsn == "" {
			t.Skip("未配置 MySQL 测试数据库")
		}
		dialector = mysql.Open(dsn)
	case common.DatabaseTypePostgreSQL:
		dsn := os.Getenv("TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("未配置 PostgreSQL 测试数据库")
		}
		dialector = postgres.Open(dsn)
	}
	for _, scenario := range []struct {
		name       string
		keyChanges map[string]any
		automatic  bool
	}{
		{name: "disabled key", keyChanges: map[string]any{"status": common.TokenStatusDisabled}},
		{name: "changed model permission", keyChanges: map[string]any{"model_limits_enabled": true, "model_limits": "other-model"}},
		{name: "changed IP restriction", keyChanges: map[string]any{"allow_ips": "192.0.2.10"}, automatic: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			testSubsiteRealtimeRevocation(t, database, dialector, scenario.keyChanges, scenario.automatic)
		})
	}
}

func testSubsiteRealtimeRevocation(t *testing.T, database common.DatabaseType, dialector gorm.Dialector, keyChanges map[string]any, automatic bool) {
	t.Helper()
	db, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	previousDB, redis := model.DB, common.RedisEnabled
	previousDatabase := common.MainDatabaseType()
	model.DB, common.RedisEnabled = db, false
	common.SetMainDatabaseType(database)
	t.Cleanup(func() {
		model.DB, common.RedisEnabled = previousDB, redis
		common.SetMainDatabaseType(previousDatabase)
		assert.NoError(t, sqlDB.Close())
	})
	tables := []any{
		&model.Subsite{}, &model.SubsiteDomain{}, &model.User{}, &model.Token{},
		&model.SubsiteGroup{}, &model.SubsiteUserGroup{}, &model.UserSubscription{},
		&model.SubsiteSupplyGroup{}, &model.SubsiteSupplyAccount{}, &model.SubsiteSupplyMembership{},
		&model.SubsiteWallet{}, &model.SubsiteRechargeBatch{}, &model.SubsiteWalletHold{}, &model.SubsiteWalletAllocation{},
	}
	for _, table := range tables {
		require.False(t, db.Migrator().HasTable(table), "Realtime 测试需要独立数据库")
	}
	t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(tables...)) })
	require.NoError(t, db.AutoMigrate(tables...))
	site := model.Subsite{OwnerID: 42, Status: model.SubsiteActive, Slug: "ws", Name: "Realtime", MaxMarkup: 3}
	require.NoError(t, db.Create(&site).Error)
	domain := model.SubsiteDomain{SiteID: site.ID, Host: "realtime.example.com", Status: model.SubsiteActive}
	require.NoError(t, db.Create(&domain).Error)
	user := model.User{HomeSiteID: site.ID, Username: "realtime-user", Status: common.UserStatusEnabled, Group: "default"}
	require.NoError(t, db.Create(&user).Error)
	key := model.Token{UserId: user.Id, SiteID: site.ID, Key: "realtime-test-api-key", Group: "default", RemainQuota: 100}
	require.NoError(t, db.Create(&key).Error)
	group := model.SubsiteGroup{SiteID: site.ID, GroupName: "default", BaseRatio: 1, RetailRatio: 2, Authorized: true, Enabled: true}
	require.NoError(t, db.Create(&group).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return model.CreditSubsiteTopUpTx(tx, model.SubsiteTopUpCredit{SiteID: site.ID, UserID: user.Id, OrderNo: "realtime-test-funding", Quota: 100, Currency: "CNY", PaidMinor: 100})
	}))

	upgrader := websocket.Upgrader{}
	upstreamRequests := make(chan string, 2)
	upstreamSocket := make(chan *websocket.Conn, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			_, message, err := ws.ReadMessage()
			if err != nil {
				return
			}
			upstreamRequests <- string(message)
			response := []byte(`{"type":"response.done","response":{"usage":{"total_tokens":5,"input_tokens":5,"input_token_details":{"text_tokens":5}}}}`)
			if ws.WriteMessage(websocket.TextMessage, response) != nil {
				return
			}
			if automatic {
				upstreamSocket <- ws
			}
		}
	}))
	defer upstream.Close()
	settled := make(chan error, 1)
	engine := gin.New()
	engine.GET("/v1/realtime", func(c *gin.Context) {
		ctx := model.WithSubsiteRequest(c.Request.Context(), model.SubsiteRequest{Site: &site, Domain: &domain, Host: domain.Host, CommerceEnabled: true})
		c.Request = c.Request.WithContext(ctx)
		client, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			settled <- err
			return
		}
		defer client.Close()
		target, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(upstream.URL, "http"), nil)
		if err != nil {
			settled <- err
			return
		}
		defer target.Close()
		info := &relaycommon.RelayInfo{
			ClientWs: client, TargetWs: target, SubsiteID: site.ID, UserId: user.Id, TokenId: key.Id, TokenKey: key.Key,
			UsingGroup: "default", TokenGroup: "default", RequestId: "realtime-subsite-call", OriginModelName: "gpt-realtime",
			ChannelMeta:  &relaycommon.ChannelMeta{UpstreamModelName: "gpt-realtime"},
			UserSetting:  dto.UserSetting{BillingPreference: "wallet_only"},
			SubsiteQuote: relaycommon.SubsiteRequestQuote{GroupID: group.ID, GroupName: "default", RetailRatio: 2, FloorRatio: 1},
			PriceData:    types.PriceData{ModelRatio: 1, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 2}},
		}
		if billingErr := service.PreConsumeBilling(c, 4, info); billingErr != nil {
			settled <- billingErr
			return
		}
		if apiErr, _ := OpenaiRealtimeHandler(c, info); apiErr != nil {
			settled <- apiErr
			return
		}
		settled <- service.SettleBilling(c, info, info.RealtimeSubsiteQuota)
	})
	gateway := httptest.NewServer(engine)
	defer gateway.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gateway.URL, "http")+"/v1/realtime", nil)
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.SetReadDeadline(time.Now().Add(10*time.Second)))
	event := []byte(`{"type":"response.create"}`)
	require.NoError(t, client.WriteMessage(websocket.TextMessage, event))
	_, message, err := client.ReadMessage()
	require.NoError(t, err)
	require.Contains(t, string(message), "response.done")
	require.NoError(t, db.Model(&key).Updates(keyChanges).Error)
	if automatic {
		select {
		case ws := <-upstreamSocket:
			require.NoError(t, ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.created"}`)))
		case <-time.After(10 * time.Second):
			t.Fatal("Realtime upstream did not finish the first response")
		}
	} else {
		require.NoError(t, client.WriteMessage(websocket.TextMessage, event))
	}
	_, _, err = client.ReadMessage()
	require.Error(t, err)
	select {
	case err := <-settled:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("Realtime session did not settle")
	}
	require.Len(t, upstreamRequests, 1)
	wallet, err := model.GetSubsiteWallet(site.ID, user.Id)
	require.NoError(t, err)
	assert.Equal(t, 90, wallet.Available)
	assert.Zero(t, wallet.Held)
	require.NoError(t, db.First(&key, key.Id).Error)
	assert.Equal(t, 90, key.RemainQuota)
	assert.Equal(t, 10, key.UsedQuota)
}
