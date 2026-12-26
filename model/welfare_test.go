package model

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestWelfareFreeDrawLimitAfterUpgrade(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				if os.Getenv("TEST_MYSQL_DSN") == "" {
					t.Skip("TEST_MYSQL_DSN not configured")
				}
				driver = mysql.Open(os.Getenv("TEST_MYSQL_DSN"))
			case "postgres":
				if os.Getenv("TEST_POSTGRES_DSN") == "" {
					t.Skip("TEST_POSTGRES_DSN not configured")
				}
				driver = postgres.Open(os.Getenv("TEST_POSTGRES_DSN"))
			}
			prefix := fmt.Sprintf("wheel_%x_", time.Now().UnixNano())
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
			require.NoError(t, err)
			connection, err := db.DB()
			require.NoError(t, err)
			connection.SetMaxOpenConns(1)
			oldType := common.MainDatabaseType()
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			t.Cleanup(func() {
				common.SetMainDatabaseType(oldType)
				assert.NoError(t, db.Migrator().DropTable(&WelfareWheelDailyIdentity{}))
				assert.NoError(t, connection.Close())
			})

			const date = "2026-12-14"
			const email = "shared@example.org"
			// 同一账号和邮箱在升级前已经抽过一次。
			type legacyIdentity struct {
				BusinessDate string `gorm:"size:10;primaryKey"`
				IdentityHash string `gorm:"size:64;primaryKey"`
				Used         bool   `gorm:"not null"`
			}
			table := db.NamingStrategy.TableName("WelfareWheelDailyIdentity")
			require.NoError(t, db.Table(table).AutoMigrate(&legacyIdentity{}))
			for _, hash := range welfareDailyIdentityHashes(10, email) {
				require.NoError(t, db.Table(table).Create(&legacyIdentity{date, hash, true}).Error)
			}
			for range 2 {
				require.NoError(t, db.AutoMigrate(&WelfareWheelDailyIdentity{}))
			}

			reserve := func(user int, address, day string, limit int) (string, error) {
				var key string
				err := db.Transaction(func(tx *gorm.DB) error {
					var err error
					key, err = reserveWelfareDailyDraw(tx, day, user, address, limit)
					return err
				})
				return key, err
			}
			_, err = reserve(10, email, date, 1)
			require.Error(t, err)
			_, err = reserve(10, email, date, 2)
			require.NoError(t, err)
			_, err = reserve(10, "different@example.org", date, 2)
			require.Error(t, err)
			_, err = reserve(11, email, date, 2)
			require.Error(t, err)

			// 抽奖事务下游失败，账号及邮箱都不能丢失最后一次机会。
			failedDraw := errors.New("prize reservation failed")
			require.ErrorIs(t, db.Transaction(func(tx *gorm.DB) error {
				if _, err := reserveWelfareDailyDraw(tx, date, 10, email, 3); err != nil {
					return err
				}
				return failedDraw
			}), failedDraw)
			third, err := reserve(10, email, date, 3)
			require.NoError(t, err)
			require.NotEmpty(t, third)
			_, err = reserve(10, email, date, 3)
			require.Error(t, err)
			nextDay, err := reserve(10, email, "2026-12-15", 1)
			require.NoError(t, err)
			assert.NotEqual(t, third, nextDay)

			t.Run("recover draw after upgrade", func(t *testing.T) {
				verifyWelfareDrawRequestRecovery(t, db)
			})
		})
	}
}

func verifyWelfareDrawRequestRecovery(t *testing.T, db *gorm.DB) {
	t.Helper()
	oldDB, oldLogDB, redisEnabled := DB, LOG_DB, common.RedisEnabled
	oldKeyCol := commonKeyCol
	DB, LOG_DB, common.RedisEnabled = db, db, false
	commonKeyCol = "`key`"
	if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
		commonKeyCol = `"key"`
	}
	models := []any{&WelfareWheelDraw{}, &WelfareWheelIPUsage{}, &WelfareWheelManualCode{}, &Redemption{}, &Option{}, &User{}, &Log{}}
	t.Cleanup(func() {
		DB, LOG_DB, common.RedisEnabled = oldDB, oldLogDB, redisEnabled
		commonKeyCol = oldKeyCol
		assert.NoError(t, db.Migrator().DropTable(models...))
	})

	type legacyDraw struct {
		ID           int64  `gorm:"primaryKey"`
		UserID       int    `gorm:"not null;index"`
		DrawType     string `gorm:"size:16;not null;index:idx_welfare_invitee,priority:1"`
		BusinessDate string `gorm:"size:10;not null;index"`
		SourceKey    string `gorm:"size:64;not null;uniqueIndex"`
		InviteeID    int    `gorm:"not null;default:0;index:idx_welfare_invitee,priority:2"`
		IPHash       string `gorm:"size:64;not null;index:idx_welfare_draw_ip,priority:1"`
		PrizeName    string `gorm:"size:191;not null;default:''"`
		PrizeQuota   int    `gorm:"type:bigint;not null;default:0"`
		RedemptionID int    `gorm:"not null;default:0;index"`
		Won          bool   `gorm:"not null"`
		CreatedAt    int64  `gorm:"not null;index"`
	}
	table := db.NamingStrategy.TableName("WelfareWheelDraw")
	require.NoError(t, db.Table(table).AutoMigrate(&legacyDraw{}))
	const legacyDate = "2026-12-13"
	require.NoError(t, db.Table(table).Create(&[]legacyDraw{
		{UserID: 41, DrawType: welfareWheelDrawDaily, BusinessDate: legacyDate, SourceKey: "legacy-first"},
		{UserID: 41, DrawType: welfareWheelDrawDaily, BusinessDate: legacyDate, SourceKey: "legacy-second"},
	}).Error)
	for range 2 {
		require.NoError(t, db.AutoMigrate(models...))
	}
	var legacyCount int64
	require.NoError(t, db.Model(&WelfareWheelDraw{}).Where("request_id IS NULL AND user_id = ?", 41).Count(&legacyCount).Error)
	assert.EqualValues(t, 2, legacyCount)

	owner := User{Id: 41, Username: "wheel-winner", AffCode: "wheel-winner"}
	other := User{Id: 42, Username: "wheel-viewer", AffCode: "wheel-viewer"}
	require.NoError(t, db.Create(&owner).Error)
	require.NoError(t, db.Create(&other).Error)
	days, dailyLimit, recharge := 0, 2, "0"
	const voucher = "external-reward"
	require.NoError(t, SaveWelfareWheelPrizeConfiguration(0, []WelfareWheelPrizeInput{{
		WelfareWheelPrizeSetting: WelfareWheelPrizeSetting{Name: "Test prize", Weight: 1, Enabled: true},
		ManualCodes:              []string{voucher},
	}}, WelfareWheelEligibilityUpdate{RequiredRegistrationDays: &days, RequiredRechargeUSD: &recharge, DailyFreeLimit: &dailyLimit}))

	const requestID = "17c87578-ac43-4fce-aaa1-247a53654a91"
	const otherRequestID = "17c87578-ac43-4fce-aaa1-247a53654a92"
	const ip = "192.0.2.10"
	first, err := DoWelfareWheelDrawWithRequest(owner.Id, 0, welfareWheelDrawDaily, ip, requestID)
	require.NoError(t, err)
	require.True(t, first.Won)
	assert.Equal(t, voucher, first.RedemptionCode)
	// 业务日期变化、库存耗尽或活动暂停后仍应恢复同一条记录。
	require.NoError(t, db.Model(&WelfareWheelDraw{}).Where("id = ?", first.DrawID).Update("business_date", legacyDate).Error)
	require.NoError(t, SetWelfareWheelPaused(true))
	config, err := GetWelfareWheelPrizeAdminConfig()
	require.NoError(t, err)
	assert.True(t, config.Paused)
	assert.Zero(t, config.Prizes[0].StockCount)
	recovered, err := GetWelfareWheelDrawResult(owner.Id, 0, requestID)
	require.NoError(t, err)
	require.NotNil(t, recovered)
	assert.Equal(t, first.DrawID, recovered.DrawID)
	assert.Equal(t, voucher, recovered.RedemptionCode)
	replay, err := DoWelfareWheelDrawWithRequest(owner.Id, 0, welfareWheelDrawDaily, "", requestID)
	require.NoError(t, err)
	assert.Equal(t, recovered, replay)
	_, err = DoWelfareWheelDrawWithRequest(owner.Id, 0, welfareWheelDrawTask, ip, requestID)
	assert.Error(t, err)
	_, err = DoWelfareWheelDrawWithRequest(owner.Id, 0, welfareWheelDrawDaily, ip, otherRequestID)
	assert.EqualError(t, err, "The welfare wheel is paused")
	_, err = GetWelfareWheelDrawResult(owner.Id, 3, requestID)
	assert.Error(t, err)
	unowned, err := GetWelfareWheelDrawResult(other.Id, 0, requestID)
	require.NoError(t, err)
	assert.Nil(t, unowned)

	duplicateID := requestID
	require.Error(t, db.Create(&WelfareWheelDraw{
		UserID: owner.Id, RequestID: &duplicateID, DrawType: welfareWheelDrawTask, BusinessDate: legacyDate, SourceKey: "duplicate-request",
	}).Error)
	var drawCount, logCount int64
	require.NoError(t, db.Model(&WelfareWheelDraw{}).Where("request_id = ?", requestID).Count(&drawCount).Error)
	assert.EqualValues(t, 1, drawCount)
	require.NoError(t, db.Model(&Log{}).Where("user_id = ?", owner.Id).Count(&logCount).Error)
	assert.EqualValues(t, 1, logCount)

	ctx := context.Background()
	platformCode := Redemption{Key: "abcd0000abcd0000abcd0000abcd0000", Name: "Platform prize", Quota: 5000,
		Status: common.RedemptionCodeStatusEnabled, ReservedUserID: owner.Id, IsGift: true}
	require.NoError(t, db.Create(&platformCode).Error)
	platformDraw := WelfareWheelDraw{UserID: owner.Id, DrawType: welfareWheelDrawDaily, BusinessDate: legacyDate,
		SourceKey: "wallet-prize", Won: true, RedemptionID: platformCode.Id, PrizeName: platformCode.Name, PrizeQuota: platformCode.Quota}
	require.NoError(t, db.Create(&platformDraw).Error)
	page := &common.PageInfo{Page: 1, PageSize: 1}
	require.NoError(t, ListWelfareWheelPrizes(ctx, owner.Id, 0, page))
	assert.Equal(t, 2, page.Total)
	items := page.Items.([]WelfareWheelPrizeRecord)
	require.Len(t, items, 1)
	assert.Equal(t, "available", items[0].RedemptionStatus)
	assert.Equal(t, platformCode.Key, items[0].RedemptionCode)
	page.Page = 2
	require.NoError(t, ListWelfareWheelPrizes(ctx, owner.Id, 0, page))
	items = page.Items.([]WelfareWheelPrizeRecord)
	require.Len(t, items, 1)
	assert.Equal(t, "external", items[0].RedemptionStatus)
	assert.Equal(t, voucher, items[0].RedemptionCode)

	_, err = RedeemWelfareWheelPrize(ctx, other.Id, 0, platformDraw.ID)
	require.Error(t, err)
	_, err = RedeemWelfareWheelPrize(ctx, owner.Id, 0, first.DrawID)
	require.Error(t, err)
	for range 2 {
		quota, err := RedeemWelfareWheelPrize(ctx, owner.Id, 0, platformDraw.ID)
		require.NoError(t, err)
		assert.Equal(t, platformCode.Quota, quota)
	}
	var updated User
	require.NoError(t, db.First(&updated, owner.Id).Error)
	assert.Equal(t, owner.Quota+platformCode.Quota, updated.Quota)
	assert.Equal(t, owner.UnpaidQuotaBalance+platformCode.Quota, updated.UnpaidQuotaBalance)
	ledger, err := ListWelfareWheelDraws(ctx, WelfareWheelLedgerFilter{StartDate: legacyDate, EndDate: legacyDate,
		UserID: owner.Id, DrawType: welfareWheelDrawDaily, PrizeName: platformCode.Name}, &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, ledger.Participants)
	assert.Equal(t, 1, ledger.Draws)
	assert.Equal(t, 1, ledger.Awarded)
	assert.Equal(t, 1, ledger.Redeemed)
	ledgerRows := ledger.Records.Items.([]WelfareWheelLedgerRow)
	require.Len(t, ledgerRows, 1)
	assert.Equal(t, "redeemed", ledgerRows[0].RedemptionStatus)
}

func TestWelfareInvitedUserNeedsPaidRecharge(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { assert.NoError(t, conn.Close()) })
	require.NoError(t, db.AutoMigrate(&User{}, &TopUp{}, &SubscriptionOrder{}, &Redemption{}, &WelfareWheelDraw{}))

	const inviterID = 11
	now := time.Unix(1_800_000_000, 0)
	users := []User{{Username: "paid-code", AffCode: "code"}, {Username: "online", AffCode: "online"}}
	for i := range users {
		users[i].InviterId = inviterID
		users[i].Status = common.UserStatusEnabled
		users[i].CreatedAt = now.Add(-8 * 24 * time.Hour).Unix()
		users[i].Quota = 100
		users[i].PaidQuotaConsumed = 1
	}
	require.NoError(t, db.Create(&users).Error)
	codeUser, onlineUser := users[0], users[1]
	require.NoError(t, db.Create(&Redemption{Key: "gift", UsedUserId: codeUser.Id, Status: common.RedemptionCodeStatusUsed, RedeemedTime: now.Unix(), IsGift: true, Quota: 10}).Error)
	require.NoError(t, db.Create(&TopUp{TradeNo: "balance", UserId: onlineUser.Id, Status: common.TopUpStatusSuccess, PaymentProvider: PaymentProviderBalance, VerifiedPaidQuota: 20}).Error)
	require.NoError(t, db.Create(&SubscriptionOrder{TradeNo: "plan", UserId: onlineUser.Id}).Error)
	require.NoError(t, db.Create(&TopUp{TradeNo: "plan", UserId: onlineUser.Id, Status: common.TopUpStatusSuccess, PaymentProvider: PaymentProviderEpay, VerifiedPaidQuota: 30}).Error)

	checkEligibility := func(user *User, minimum int, want bool) {
		t.Helper()
		total, err := subsiteApplicationRechargeTotal(db, user.Id)
		require.NoError(t, err)
		ok, reason, err := welfareEligibility(db, user, 0, total, minimum, 0, true, now)
		require.NoError(t, err)
		assert.Equal(t, want, ok, reason)
	}
	checkEligibility(&codeUser, 0, false)
	checkEligibility(&onlineUser, 0, false)
	ids, err := welfareEligibleInviteeIDs(db, inviterID, now, 2)
	require.NoError(t, err)
	assert.Empty(t, ids)

	code := Redemption{Key: "paid", UsedUserId: codeUser.Id, Status: common.RedemptionCodeStatusUsed, RedeemedTime: now.Unix(), Quota: 10}
	require.NoError(t, db.Create(&code).Error)
	require.NoError(t, db.Delete(&code).Error)
	require.NoError(t, db.Create(&TopUp{TradeNo: "online", UserId: onlineUser.Id, Status: common.TopUpStatusSuccess, PaymentProvider: PaymentProviderEpay, VerifiedPaidQuota: 20}).Error)
	checkEligibility(&codeUser, 0, true)
	checkEligibility(&codeUser, 10, false)
	checkEligibility(&onlineUser, 10, true)

	// 同一受邀人两种方式都实付，仍只给邀请人一次机会。
	require.NoError(t, db.Create(&TopUp{TradeNo: "also-online", UserId: codeUser.Id, Status: common.TopUpStatusSuccess, PaymentProvider: PaymentProviderEpay, VerifiedPaidQuota: 20}).Error)
	ids, err = welfareEligibleInviteeIDs(db, inviterID, now, 2)
	require.NoError(t, err)
	assert.Equal(t, []int{codeUser.Id, onlineUser.Id}, ids)

	date := CheckinBusinessDate(now)
	require.NoError(t, db.Create(&WelfareWheelDraw{
		UserID: inviterID, DrawType: welfareWheelDrawInvite, BusinessDate: date,
		SourceKey: welfareInviteSourceKey(codeUser.Id), InviteeID: codeUser.Id,
	}).Error)
	remaining, err := welfareRemainingDailyDraws(db, inviterID, date, welfareWheelDrawInvite, 1)
	require.NoError(t, err)
	assert.Zero(t, remaining)
	tomorrow := now.Add(24 * time.Hour)
	remaining, err = welfareRemainingDailyDraws(db, inviterID, CheckinBusinessDate(tomorrow), welfareWheelDrawInvite, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, remaining)
	ids, err = welfareEligibleInviteeIDs(db, inviterID, tomorrow, remaining)
	require.NoError(t, err)
	assert.Equal(t, []int{onlineUser.Id}, ids)
}

func TestWelfareDailySpendUsesAccountAndLocalDay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	connection, err := db.DB()
	require.NoError(t, err)
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { assert.NoError(t, connection.Close()) })
	require.NoError(t, db.AutoMigrate(&UserPaidConsumptionDay{}, &WelfareWheelDraw{}))

	date := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local)
	yesterday := date.AddDate(0, 0, -1)
	rows := []UserPaidConsumptionDay{
		{UserID: 1, DayStart: yesterday.Unix(), Delta: 90},
		{UserID: 1, DayStart: date.Unix(), Delta: 15},
		{UserID: 2, DayStart: date.Unix(), Delta: -5},
	}
	require.NoError(t, db.Create(&rows).Error)
	for _, tc := range []struct {
		id   int
		at   time.Time
		want int
	}{
		{1, date.Add(-time.Second), 90},
		{1, date.UTC(), 15},
		{2, date, 0},
		{3, date, 0},
	} {
		got, err := welfareDailySpend(db, tc.id, tc.at)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}

	tiers := []WelfareSpendTierProgress{
		{WelfareSpendTier: WelfareSpendTier{Draws: 1}, ThresholdQuota: 5},
		{WelfareSpendTier: WelfareSpendTier{Draws: 2}, ThresholdQuota: 15},
		{WelfareSpendTier: WelfareSpendTier{Draws: 4}, ThresholdQuota: 16},
	}
	_, earned, err := welfareTaskProgress(db, 1, date, tiers)
	require.NoError(t, err)
	require.Equal(t, 3, earned)
	businessDate := CheckinBusinessDate(date)
	for range earned {
		err := db.Transaction(func(tx *gorm.DB) error {
			key, err := reserveWelfareActivityDraw(tx, 1, businessDate, welfareWheelDrawTask, earned)
			if err != nil {
				return err
			}
			return tx.Create(&WelfareWheelDraw{UserID: 1, BusinessDate: businessDate, DrawType: welfareWheelDrawTask, SourceKey: key}).Error
		})
		require.NoError(t, err)
	}
	_, err = reserveWelfareActivityDraw(db, 1, businessDate, welfareWheelDrawTask, earned)
	require.Error(t, err)
	_, err = reserveWelfareActivityDraw(db, 1, businessDate, welfareWheelDrawSeasonal, 1)
	require.NoError(t, err)
	// 调低档位或退款不会重新发奖，次日也不会结转昨日的消费或抽奖机会。
	_, err = reserveWelfareActivityDraw(db, 1, businessDate, welfareWheelDrawTask, 1)
	require.Error(t, err)
	_, earned, err = welfareTaskProgress(db, 1, date.AddDate(0, 0, 1), tiers)
	require.NoError(t, err)
	assert.Zero(t, earned)
}

func TestWelfareSpendingAndEventRules(t *testing.T) {
	rule := WelfareWheelEligibilitySettings{
		SpendTiers: []WelfareSpendTier{{ThresholdUSD: "1.00", Draws: 1}, {ThresholdUSD: "5", Draws: 2}},
		Events: []WelfareEvent{
			{ID: "winter", Title: "Winter", StartDate: "2026-12-14", EndDate: "2026-12-15", DailyDraws: 2},
			{ID: "special", Title: "Special", StartDate: "2026-12-15", EndDate: "2026-12-15", DailyDraws: 1},
		},
	}
	tiers, err := rule.activityRules()
	require.NoError(t, err)
	assert.Less(t, tiers[0].ThresholdQuota, tiers[1].ThresholdQuota)
	assert.Equal(t, 2, rule.seasonalDraws("2026-12-14"))
	assert.Equal(t, 3, rule.seasonalDraws("2026-12-15"))
	assert.Zero(t, rule.seasonalDraws("2026-12-16"))
	for _, invalid := range [][]WelfareSpendTier{
		{{ThresholdUSD: "1", Draws: 1}, {ThresholdUSD: "1.00", Draws: 2}},
		{{ThresholdUSD: "0.001", Draws: 1}},
		{{ThresholdUSD: "2", Draws: 10001}},
	} {
		_, err := (WelfareWheelEligibilitySettings{SpendTiers: invalid}).activityRules()
		require.Error(t, err)
	}
	rule.Events[1].EndDate = "2026-12-14"
	_, err = rule.activityRules()
	require.Error(t, err)
}
