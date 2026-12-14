package model

import (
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
		})
	}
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
