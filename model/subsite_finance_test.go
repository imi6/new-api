package model

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	commonRelay "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestSubsiteFinanceDatabaseMatrix(t *testing.T) {
	for _, database := range []common.DatabaseType{common.DatabaseTypeSQLite, common.DatabaseTypeMySQL, common.DatabaseTypePostgreSQL} {
		t.Run(string(database), func(t *testing.T) {
			var driver gorm.Dialector
			switch database {
			case common.DatabaseTypeSQLite:
				driver = sqlite.Open(":memory:")
			case common.DatabaseTypeMySQL:
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case common.DatabaseTypePostgreSQL:
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("sf%x_", time.Now().UnixNano())}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			oldDB, oldLogDB, oldType, oldLogType := DB, LOG_DB, common.MainDatabaseType(), common.LogDatabaseType()
			oldQuotaPerUnit, oldRedis, oldBatch := common.QuotaPerUnit, common.RedisEnabled, common.BatchUpdateEnabled
			DB, LOG_DB = db, db
			common.SetMainDatabaseType(database)
			common.SetLogDatabaseType(database)
			common.QuotaPerUnit, common.RedisEnabled, common.BatchUpdateEnabled = 1, false, false
			initCol()
			models := []any{&User{}, &Option{}, &TopUp{}, &Redemption{}, &Log{}, &Subsite{}, &SubsiteApplication{}, &SubsiteOpeningFee{}, &SubsiteAudit{}, &SubsiteNotice{}, &SubsiteDomain{}, &SubsiteDomainCooldown{}, &GroupCacheStat{}, &PerfMetric{},
				&SubsiteOwnerTransfer{}, &SubsiteGroup{}, &SubsiteUserGroup{}, &SubsiteOAuthIdentity{}, &Announcement{}, &AnnouncementRead{},
				&GroupWatch{}, &GroupWatchEvent{}, &SupportTicket{}, &Task{}, &SubsiteTaskBillingLogDelivery{}, &QuotaData{}, &Channel{},
				&SubsiteSupplyGroup{}, &SubsiteSupplyAccount{}, &SubsiteSupplyMembership{},
				&SubsiteWallet{}, &SubsiteRechargeBatch{}, &SubsiteWalletHold{}, &SubsiteWalletAllocation{}, &SubsiteTaskSubmission{}, &SubsiteTaskResultChunk{},
				&SubsiteTeam{}, &SubsiteTeamMember{}, &SubsiteTeamFunding{}, &Token{},
				&SubsiteCommissionEntry{}, &SubsiteCommissionTransfer{}, &SubsiteCommissionTransferAllocation{}, &SubsiteRefund{}, &SubsiteRefundAllocation{},
				&SubsiteOperatingCredit{}, &SubsiteRedeemCode{}, &AffiliateWithdrawal{}, &AffiliateWithdrawalEvent{}, &AffiliateWithdrawalProof{},
				&SubsiteWithdrawal{}, &SubsiteWithdrawalEvent{}, &SubsiteTakeover{}, &SubsiteRewardPolicy{}, &SubsiteRewardGrant{},
				&SubsiteSubscriptionOffer{}, &SubsiteSubscriptionRefund{}, &SubsiteSubscriptionSettlementResolution{}, &SubscriptionPlan{}, &SubscriptionOrder{}, &UserSubscription{}, &SubscriptionPreConsumeRecord{},
				&SubsiteInvitationRebate{}, &SubsiteReferralUserRate{}, &SubsitePaymentDispute{}, &SubsiteDisputeCorrection{}, &SubsiteUsageCorrection{},
				&AffiliateCashWallet{}, &AffiliateSettlementSource{}, &UserAccessToken{}, &UserSession{}, &AuthFlow{}, &TwoFA{},
				&TwoFABackupCode{}, &ExternalIdentityClaim{}, &PasskeyCredential{}, &UserOAuthBinding{},
				&TelegramBotTrialConfig{}, &TelegramBotTrialDay{}, &TelegramBotTrialClaim{}, &TelegramBotConfig{}, &TelegramBotConnection{}, &TelegramBotOutbox{}, &TelegramLowBalanceState{}, &Checkin{}}
			t.Cleanup(func() {
				assert.NoError(t, db.Migrator().DropTable(models...))
				DB, LOG_DB = oldDB, oldLogDB
				common.SetMainDatabaseType(oldType)
				common.SetLogDatabaseType(oldLogType)
				common.QuotaPerUnit, common.RedisEnabled, common.BatchUpdateEnabled = oldQuotaPerUnit, oldRedis, oldBatch
				initCol()
				assert.NoError(t, sqlDB.Close())
			})
			versionQuery := "SELECT version()"
			if database == common.DatabaseTypeSQLite {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database=%s version=%s", database, version)
			// 保留旧账单和付款凭证，再验证两次迁移以及新增分站字段。
			type previousTopUp struct {
				Id              int
				UserId          int `gorm:"index"`
				Amount          int64
				Money           float64
				TradeNo         string `gorm:"unique;type:varchar(255);index"`
				PaymentMethod   string `gorm:"type:varchar(50)"`
				PaymentProvider string `gorm:"type:varchar(50);default:''"`
				Gateway         string `gorm:"type:varchar(64)"`
				CreateTime      int64
				CompleteTime    int64
				Status          string
			}
			type previousProof struct {
				TransactionID string `gorm:"size:64;primaryKey"`
				WithdrawalID  int64  `gorm:"not null;uniqueIndex"`
			}
			legacyTopUps := db.NamingStrategy.TableName("TopUp")
			legacyProofs := db.NamingStrategy.TableName("AffiliateWithdrawalProof")
			require.NoError(t, db.Table(legacyTopUps).AutoMigrate(&previousTopUp{}))
			require.NoError(t, db.Table(legacyProofs).AutoMigrate(&previousProof{}))
			historicHash := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
			require.NoError(t, db.Table(legacyProofs).Create(&previousProof{TransactionID: historicHash, WithdrawalID: 1}).Error)
			require.NoError(t, db.Table(legacyTopUps).Create(&previousTopUp{UserId: 1, TradeNo: "historical", Amount: 100,
				Status: common.TopUpStatusSuccess, PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay}).Error)
			type previousGroupCacheStat struct {
				Id              int
				GroupName       string `gorm:"type:varchar(64);uniqueIndex:idx_group_cache_stat_minute,priority:1"`
				MinuteTs        int64  `gorm:"uniqueIndex:idx_group_cache_stat_minute,priority:2;index:idx_group_cache_stat_ts"`
				InputTokens     int64
				CacheReadTokens int64
			}
			cacheTable := db.NamingStrategy.TableName("GroupCacheStat")
			require.NoError(t, db.Table(cacheTable).AutoMigrate(&previousGroupCacheStat{}))
			require.NoError(t, db.Table(cacheTable).Create(&previousGroupCacheStat{GroupName: "default", MinuteTs: 60, InputTokens: 120, CacheReadTokens: 100}).Error)
			type previousSubsiteGroup struct {
				ID              int    `gorm:"primaryKey"`
				SiteID          int    `gorm:"not null;uniqueIndex:uq_subsite_group,priority:1"`
				GroupName       string `gorm:"size:191;not null;uniqueIndex:uq_subsite_group,priority:2"`
				DisplayName     string `gorm:"size:128"`
				Description     string `gorm:"size:512"`
				Enabled         bool
				Authorized      bool
				BaseRatio       float64
				RetailRatio     float64
				ProcurementRate *float64
				Revision        int64
				SortOrder       int
			}
			const previousGroupSiteID = 900000
			groupTable := db.NamingStrategy.TableName("SubsiteGroup")
			require.NoError(t, db.Table(groupTable).AutoMigrate(&previousSubsiteGroup{}))
			require.NoError(t, db.Table(groupTable).Create(&[]previousSubsiteGroup{
				{SiteID: previousGroupSiteID, GroupName: "default", DisplayName: "Old listing", Authorized: true, Enabled: true, BaseRatio: 1, RetailRatio: 2, Revision: 7},
				{SiteID: previousGroupSiteID, GroupName: "vip", Authorized: true, BaseRatio: 1, RetailRatio: 1.5, Revision: 3},
			}).Error)
			type previousWallet struct {
				SiteID    int `gorm:"primaryKey;autoIncrement:false"`
				UserID    int `gorm:"primaryKey;autoIncrement:false"`
				Available int `gorm:"type:bigint;not null"`
				Held      int `gorm:"type:bigint;not null"`
			}
			legacyWallets := db.NamingStrategy.TableName("SubsiteWallet")
			require.NoError(t, db.Table(legacyWallets).AutoMigrate(&previousWallet{}))
			require.NoError(t, db.Table(legacyWallets).Create(&previousWallet{SiteID: previousGroupSiteID, UserID: 1, Available: 42, Held: 9}).Error)
			type previousInvitationRebate struct {
				HoldID                    int64  `gorm:"primaryKey;autoIncrement:false"`
				SiteID                    int    `gorm:"not null;index"`
				InviteeID                 int    `gorm:"not null"`
				InviterID                 int    `gorm:"not null;index"`
				ProposedQuota             int    `gorm:"type:bigint;not null"`
				DailyLimit                int    `gorm:"type:bigint;not null"`
				TotalLimit                int    `gorm:"type:bigint;not null"`
				BusinessDate              string `gorm:"size:10;not null"`
				GrantQuota                int    `gorm:"type:bigint;not null"`
				GrantUnits                int64  `gorm:"type:bigint;not null"`
				ReversedQuota             int    `gorm:"type:bigint;not null;default:0"`
				RecoveredQuota            int    `gorm:"type:bigint;not null;default:0"`
				FinishedAt                int64  `gorm:"type:bigint;not null"`
				RequestedBPS              int    `gorm:"not null;default:0"`
				PlatformBPS               int    `gorm:"not null;default:0"`
				GrantPaidQuota            int    `gorm:"type:bigint;not null;default:0"`
				OwnerCommissionTransferID int64  `gorm:"type:bigint;not null;default:0"`
				OwnerCommissionUnits      int64  `gorm:"type:bigint;not null;default:0"`
				OwnerPlatformQuota        int    `gorm:"type:bigint;not null;default:0"`
			}
			legacyRebates := db.NamingStrategy.TableName("SubsiteInvitationRebate")
			require.NoError(t, db.Table(legacyRebates).AutoMigrate(&previousInvitationRebate{}))
			require.NoError(t, db.Table(legacyRebates).Create(&previousInvitationRebate{
				HoldID: previousGroupSiteID, SiteID: previousGroupSiteID, InviterID: 1, InviteeID: 2,
				BusinessDate: "2026-01-01", ProposedQuota: 5, DailyLimit: 20, TotalLimit: 100,
				GrantQuota: 5, GrantUnits: 5 * SubsiteMoneyScale, ReversedQuota: 2, RecoveredQuota: 1, FinishedAt: 123,
				RequestedBPS: 1100, PlatformBPS: 1000, GrantPaidQuota: 50, OwnerPlatformQuota: 1,
			}).Error)
			for range 2 {
				require.NoError(t, migrateSubsiteWithdrawalProof(db))
				require.NoError(t, db.AutoMigrate(models...))
				require.NoError(t, dropLegacyGroupCacheIndex(db))
			}
			var migratedWallet SubsiteWallet
			require.NoError(t, db.Where("site_id = ? AND user_id = ?", previousGroupSiteID, 1).First(&migratedWallet).Error)
			assert.Equal(t, 42, migratedWallet.Available)
			assert.Equal(t, 9, migratedWallet.Held)
			assert.Zero(t, migratedWallet.BonusAvailable)
			var migratedRebate SubsiteInvitationRebate
			require.NoError(t, db.First(&migratedRebate, "hold_id = ?", previousGroupSiteID).Error)
			assert.Equal(t, 5, migratedRebate.GrantQuota)
			assert.EqualValues(t, 5*SubsiteMoneyScale, migratedRebate.GrantUnits)
			assert.Equal(t, 2, migratedRebate.ReversedQuota)
			assert.Equal(t, 1, migratedRebate.RecoveredQuota)
			assert.Equal(t, 1100, migratedRebate.RequestedBPS)
			assert.Equal(t, 1000, migratedRebate.PlatformBPS)
			assert.Equal(t, 50, migratedRebate.GrantPaidQuota)
			assert.Zero(t, migratedRebate.OwnerCommissionTransferID)
			assert.Equal(t, 1, migratedRebate.OwnerPlatformQuota)
			assert.Nil(t, migratedRebate.DownstreamMinimum)
			assert.Zero(t, migratedRebate.EligibilityCheckAt)
			verifySubsiteGroupMetrics(t, db)
			verifySubsiteGroupVisibility(t, db, previousGroupSiteID)
			verifySubsiteSupplyIsolation(t, db)
			verifyGroupWatches(t, db)
			historicTask := Task{TaskID: "shared-task", UserId: 41, Platform: "history"}
			subsiteTask := Task{TaskID: "shared-task", UserId: 41, Platform: "history", SiteID: 42, Status: TaskStatusInProgress}
			require.NoError(t, db.Create(&historicTask).Error)
			require.NoError(t, db.Create(&subsiteTask).Error)
			subsiteTask.Status = TaskStatusSuccess
			subsiteTask.SubsiteSettlementPending = true
			subsiteTask.Quota = 9
			won, err := subsiteTask.UpdateWithStatus(TaskStatusInProgress)
			require.NoError(t, err)
			require.True(t, won)
			pending, err := ListPendingSubsiteTaskSettlements(t.Context(), 0)
			require.NoError(t, err)
			require.Len(t, pending, 1)
			assert.Equal(t, subsiteTask.ID, pending[0].ID)
			assert.Equal(t, 9, pending[0].Quota)
			listed := TaskGetAllUserTask(41, 0, 10, SyncTaskQueryParams{SiteID: 42})
			require.Len(t, listed, 1)
			assert.Equal(t, subsiteTask.ID, listed[0].ID)
			mainTask, exists, err := GetByTaskId(41, "shared-task")
			require.NoError(t, err)
			require.True(t, exists)
			assert.Equal(t, historicTask.ID, mainTask.ID)
			for _, row := range []QuotaDataLogParams{{UserID: 41, CreatedAt: 3600, UseGroup: "default", Quota: 10}, {UserID: 41, SiteID: 42, CreatedAt: 3600, UseGroup: "default", Quota: 3}} {
				LogQuotaData(row)
			}
			SaveQuotaDataCache()
			quotaRows, err := GetQuotaDataByUserId(41, 42, 0, 7200)
			require.NoError(t, err)
			require.Len(t, quotaRows, 1)
			assert.Equal(t, 3, quotaRows[0].Quota)
			flowRows, err := GetSelfFlowQuotaData(0, 7200, 41, 42)
			require.NoError(t, err)
			require.Len(t, flowRows, 1)
			assert.Equal(t, 3, flowRows[0].Quota)
			var legacyProof AffiliateWithdrawalProof
			require.NoError(t, db.First(&legacyProof, "transaction_id = ?", historicHash).Error)
			require.NotNil(t, legacyProof.WithdrawalID)
			assert.EqualValues(t, 1, *legacyProof.WithdrawalID)
			assert.Nil(t, legacyProof.SubsiteWithdrawalID)
			historical := GetTopUpByTradeNo("historical")
			require.NotNil(t, historical)
			assert.Zero(t, historical.SiteID)
			assert.Zero(t, historical.VerifiedPaidQuota)
			owner := createRebateTestUser(t, "site-owner", User{Quota: 30})
			site := Subsite{OwnerID: owner.Id, Name: "Site", Slug: "site", Status: SubsiteActive,
				CommissionBPS: 10_000, SettlementDays: 7, WithdrawalsEnabled: true, MaxRedeemQuota: 4}
			require.NoError(t, db.Create(&site).Error)
			t.Run("domain-lifecycle", func(t *testing.T) {
				now := time.Now()
				first := SubsiteDomain{SiteID: site.ID, Host: "initial.example.com", Status: SubsiteActive, Platform: true}
				previous := SubsiteDomain{SiteID: site.ID, Host: "old.example.com", Status: SubsiteActive, TXTValue: "old-proof"}
				require.NoError(t, db.Create(&first).Error)
				require.NoError(t, db.Create(&previous).Error)
				preferred, err := PreferredSubsiteDomain(db, &site)
				require.NoError(t, err)
				assert.Equal(t, first.ID, preferred.ID)
				override := site
				override.PrimaryDomainID = previous.ID
				preferred, err = PreferredSubsiteDomain(db, &override)
				require.NoError(t, err)
				assert.Equal(t, previous.ID, preferred.ID)
				assert.ErrorIs(t, RetireSubsiteDomainTx(db, &override, &previous, true, now), ErrSubsiteConflict)
				assert.ErrorIs(t, RetireSubsiteDomainTx(db, &site, &previous, false, now), ErrSubsiteConflict)
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					return RetireSubsiteDomainTx(tx, &site, &previous, true, now)
				}))
				require.ErrorIs(t, db.First(&SubsiteDomain{}, previous.ID).Error, gorm.ErrRecordNotFound)
				_, _, err = ResolveSubsiteHost(context.Background(), previous.Host)
				require.ErrorIs(t, err, gorm.ErrRecordNotFound)
				preferred, err = PreferredSubsiteDomain(db, &override)
				require.NoError(t, err)
				assert.Equal(t, first.ID, preferred.ID)
				replacement := SubsiteDomain{SiteID: site.ID, Host: previous.Host, Status: SubsitePending, TXTValue: "new-proof"}
				require.ErrorIs(t, db.Transaction(func(tx *gorm.DB) error {
					return AddSubsiteDomainTx(tx, &replacement, now.Add(24*time.Hour))
				}), ErrSubsiteConflict)
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					return AddSubsiteDomainTx(tx, &replacement, now.Add(subsiteDomainReuseDelay))
				}))
				assert.NotEqual(t, replacement.ID, previous.ID)
				// 升级两次后保留旧记录剩余的隔离时间，不重新起算。
				legacy := SubsiteDomain{SiteID: site.ID, Host: "legacy.example.com", Status: SubsiteDomainRetired, RetiredAt: now.Add(-24 * time.Hour).Unix()}
				require.NoError(t, db.Create(&legacy).Error)
				for range 2 {
					require.NoError(t, migrateRetiredSubsiteDomains(db, now.Unix()))
				}
				require.ErrorIs(t, db.First(&SubsiteDomain{}, legacy.ID).Error, gorm.ErrRecordNotFound)
				candidate := SubsiteDomain{SiteID: site.ID, Host: legacy.Host, Status: SubsitePending}
				until := time.Unix(legacy.RetiredAt, 0).Add(subsiteDomainReuseDelay)
				require.ErrorIs(t, db.Transaction(func(tx *gorm.DB) error {
					return AddSubsiteDomainTx(tx, &candidate, until.Add(-time.Second))
				}), ErrSubsiteConflict)
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					return AddSubsiteDomainTx(tx, &candidate, until)
				}))
			})
			member := createRebateTestUser(t, "site-member", User{HomeSiteID: site.ID})
			verifySubsiteSubscriptionIsolation(t, db, site, member)
			t.Run("referral_legacy_ledger", func(t *testing.T) {
				verifySubsiteMixRebates(t, db, member)
			})
			t.Run("referral_platform_base", func(t *testing.T) {
				verifySubsitePlatformRebates(t, db)
			})
			t.Run("referral_paid_consumption_eligibility", func(t *testing.T) {
				verifySubsiteRebateEligibility(t, db)
			})
			t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
			policy := SubsiteRewardPolicy{
				Checkin:       SubsiteRewardRule{Enabled: true, Quota: 2, DailyLimit: 2, TotalLimit: 2},
				TelegramTrial: SubsiteRewardRule{Enabled: true, Quota: 3, DailyLimit: 3, TotalLimit: 3},
			}
			require.NoError(t, SaveSubsiteRewardPolicy(site.ID, owner.Id, policy))
			firstCheckin, err := UserCheckin(member.Id)
			require.NoError(t, err)
			assert.Equal(t, 2, firstCheckin.QuotaAwarded)
			_, err = UserCheckin(member.Id)
			require.Error(t, err)
			rewardMember := createRebateTestUser(t, "reward-member", User{HomeSiteID: site.ID})
			_, err = UserCheckin(rewardMember.Id)
			assert.ErrorIs(t, err, ErrTelegramTrialBudgetExceeded)
			rewardWallet, err := GetSubsiteWallet(site.ID, member.Id)
			require.NoError(t, err)
			assert.Equal(t, 2, rewardWallet.Available)
			require.NoError(t, db.Create(&TelegramBotConfig{ID: 1, Enabled: true, BotID: 123, BotUsername: "trial_test_bot", Version: 1}).Error)
			t.Run("Telegram connection follows site policy", func(t *testing.T) {
				t.Setenv("SUBSITE_COMMERCE_ENABLED", "false")
				_, err := BeginTelegramBotOAuth(member.Id, TelegramBotPreferences{})
				require.ErrorIs(t, err, ErrTelegramBotUnavailable)
				t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
				intent, err := BeginTelegramBotOAuth(member.Id, TelegramBotPreferences{})
				require.NoError(t, err)
				assert.Equal(t, int64(123), intent.BotID)
				require.NoError(t, db.Model(member).Update("telegram_id", "123456789").Error)
				t.Setenv("SUBSITE_COMMERCE_ENABLED", "false")
				require.ErrorIs(t, db.Transaction(func(tx *gorm.DB) error {
					return CompleteTelegramBotOAuthTx(tx, member.Id, "123456789", intent, true)
				}), ErrTelegramBotUnavailable)
				connection, err := GetTelegramBotConnection(member.Id)
				require.NoError(t, err)
				assert.Equal(t, TelegramBotUnconnected, connection.Status)
			})
			_, err = SaveTelegramBotTrialConfig(TelegramBotTrialConfig{Enabled: true, MinUserID: 1, Quota: 10, DailyLimit: 10, TotalLimit: 10})
			require.NoError(t, err)
			trialMember, trialIdentity := telegramTrialAccountFixture(t, 120)
			require.NoError(t, db.Model(trialMember).Update("home_site_id", site.ID).Error)
			trial, err := GetTelegramBotTrialConfigForSite(site.ID)
			require.NoError(t, err)
			assert.Equal(t, 3, trial.Quota)
			_, granted, err := GrantTelegramTrial(trialIdentity, 99, trial.Version, TelegramTrialMembershipProof{})
			require.ErrorIs(t, err, ErrTelegramTrialChanged)
			assert.False(t, granted)
			trialProof := TelegramTrialMembershipProof{ConfigVersion: trial.Version, SitePolicyVersion: trial.SitePolicyVersion}
			claim, granted, err := GrantTelegramTrial(trialIdentity, 99, trial.Version, trialProof)
			require.NoError(t, err)
			assert.True(t, granted)
			assert.Equal(t, 3, claim.Quota)
			_, granted, err = GrantTelegramTrial(trialIdentity, 99, trial.Version, trialProof)
			require.NoError(t, err)
			assert.False(t, granted)
			var mainAccount User
			require.NoError(t, db.First(&mainAccount, trialMember.Id).Error)
			assert.Equal(t, trialMember.Quota, mainAccount.Quota)
			rewardWallet, err = GetSubsiteWallet(site.ID, trialMember.Id)
			require.NoError(t, err)
			assert.Equal(t, 3, rewardWallet.Available)
			mainTrial, err := GetTelegramBotTrialConfig()
			require.NoError(t, err)
			assert.Zero(t, mainTrial.TotalGranted)
			otherTrial, otherIdentity := telegramTrialAccountFixture(t, 121)
			require.NoError(t, db.Model(otherTrial).Update("home_site_id", site.ID).Error)
			_, _, err = GrantTelegramTrial(otherIdentity, 100, trial.Version, trialProof)
			assert.ErrorIs(t, err, ErrTelegramTrialBudgetExceeded)
			oldBotEnabled := system_setting.TelegramBotEnabled()
			t.Cleanup(func() { system_setting.SetTelegramBotEnabled(oldBotEnabled) })
			system_setting.SetTelegramBotEnabled(true)
			require.NoError(t, db.Model(&TelegramBotConnection{}).Where("user_id = ?", trialMember.Id).
				Updates(map[string]any{"notify_enabled": true, "notify_top_up": true, "enabled_version": 1, "top_up_version": 1}).Error)
			announcement := TelegramBusinessEvent{Key: "site-test-topup", Kind: "topup", SiteID: site.ID, UserID: trialMember.Id, AmountQuota: 3}
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return EnqueueTelegramBusinessEventTx(tx, &announcement) }))
			var queued int64
			require.NoError(t, db.Model(&TelegramBotOutbox{}).Count(&queued).Error)
			assert.Zero(t, queued)
			policy.Version, policy.TelegramNotifications = trial.SitePolicyVersion, true
			require.NoError(t, SaveSubsiteRewardPolicy(site.ID, owner.Id, policy))
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return EnqueueTelegramBusinessEventTx(tx, &announcement) }))
			require.NoError(t, db.Model(&TelegramBotOutbox{}).Count(&queued).Error)
			assert.EqualValues(t, 1, queued)
			policy.Version, policy.TelegramNotifications = policy.Version+1, false
			require.NoError(t, SaveSubsiteRewardPolicy(site.ID, owner.Id, policy))
			dispatch, err := TelegramBusinessEventStillValid(&announcement)
			require.NoError(t, err)
			assert.False(t, dispatch)
			system_setting.SetTelegramBotEnabled(false)
			// 后续回归使用独立成员，确保签到赠额不会计入实付佣金测试。
			member = createRebateTestUser(t, "finance-member", User{HomeSiteID: site.ID})
			orderNo := "checkout"
			recharge := &TopUp{UserId: member.Id, SiteID: site.ID, Amount: 100, Money: 100,
				TradeNo: orderNo, PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Gateway: "epay",
				Status: common.TopUpStatusPending, QuotaSnapshot: 100, PaidMinor: 10_000, PaidCurrency: "CNY", EpayMerchantID: "merchant"}
			require.NoError(t, recharge.Insert())
			for _, invalid := range []struct{ amount, gateway, merchant string }{
				{"99.999", "epay", "merchant"}, {"100", "other", "merchant"}, {"100.00", "epay", "other"},
			} {
				_, err := RechargeEpay(orderNo, "alipay", invalid.amount, invalid.gateway, invalid.merchant, "127.0.0.1")
				assert.ErrorIs(t, err, ErrEpayCallbackMismatch)
			}
			require.Error(t, ManualCompleteTopUp(orderNo, "127.0.0.1"))
			for replay := range 2 {
				alreadyDone, err := RechargeEpay(orderNo, "alipay", "100.000", "epay", "merchant", "127.0.0.1")
				require.NoError(t, err)
				assert.Equal(t, replay == 1, alreadyDone)
			}
			var rechargeLogs []Log
			require.NoError(t, LOG_DB.Where("user_id = ? AND type = ?", member.Id, LogTypeTopup).Find(&rechargeLogs).Error)
			require.Len(t, rechargeLogs, 1)
			assert.Equal(t, site.ID, rechargeLogs[0].SiteID)
			require.NoError(t, db.First(&member, member.Id).Error)
			assert.Zero(t, member.Quota)
			assert.ErrorIs(t, ReserveSubsiteQuota(site.ID, owner.Id, "unexpected", 1, 0, 0), ErrSubsiteInvalidFinance)
			require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "usage", 35, 0, 0))
			require.NoError(t, ResizeSubsiteQuota(site.ID, member.Id, "usage", 45))
			require.NoError(t, ResizeSubsiteQuota(site.ID, member.Id, "usage", 25))
			assert.ErrorIs(t, ResizeSubsiteQuota(site.ID, member.Id, "usage", 200), ErrSubsiteInsufficientQuota)
			settlement := SubsiteUsageSettlement{SiteID: site.ID, UserID: member.Id, Reference: "usage", Quota: 20,
				FloorUnits: 14 * SubsiteMoneyScale, ProcurementUnits: 17 * SubsiteMoneyScale, CommissionEligible: true}
			t.Run("普通余额提醒只接收首次提交的实际扣款", func(t *testing.T) {
				previous := SubsiteBalanceCharged
				t.Cleanup(func() { SubsiteBalanceCharged = previous })
				var changes [][2]int64
				SubsiteBalanceCharged = func(siteID, userID int, before, after int64) {
					assert.Equal(t, site.ID, siteID)
					assert.Equal(t, member.Id, userID)
					changes = append(changes, [2]int64{before, after})
				}
				for range 2 {
					require.NoError(t, SettleSubsiteQuota(settlement))
				}
				assert.Equal(t, [][2]int64{{100, 80}}, changes)
			})
			assert.ErrorIs(t, ReleaseSubsiteQuota(site.ID, member.Id, "usage"), ErrSubsiteFinanceConflict)
			refund, err := ReserveSubsiteRefund(site.ID, member.Id, orderNo, "refund", 80)
			require.NoError(t, err)
			assert.EqualValues(t, 8000, refund.PaidMinor)
			assert.Equal(t, "CNY", refund.Currency)
			assert.Equal(t, "queued", refund.Status)
			assert.ErrorIs(t, ReserveSubsiteQuota(site.ID, member.Id, "excess", 1, 0, 0), ErrSubsiteInsufficientQuota)
			assert.ErrorIs(t, ResolveSubsiteRefund(site.ID, member.Id, owner.Id, refund.Reference, "receipt", true), ErrSubsiteFinanceConflict)
			firstOperator := createRebateTestUser(t, "refund-operator-one", User{})
			secondOperator := createRebateTestUser(t, "refund-operator-two", User{})
			operatorIDs := []int{firstOperator.Id, secondOperator.Id}
			require.NoError(t, db.Model(&User{}).Where("id IN ?", operatorIDs).Update("role", common.RoleRootUser).Error)
			if database != common.DatabaseTypeSQLite {
				sqlDB.SetMaxOpenConns(len(operatorIDs))
			}
			startRefunds := make(chan struct{})
			results := make(chan error, len(operatorIDs))
			for _, operatorID := range operatorIDs {
				go func() {
					<-startRefunds
					results <- StartSubsiteRefund(site.ID, member.Id, operatorID, refund.Reference)
				}()
			}
			close(startRefunds)
			started := 0
			for range operatorIDs {
				if err := <-results; err == nil {
					started++
				} else {
					assert.ErrorIs(t, err, ErrSubsiteFinanceConflict)
				}
			}
			sqlDB.SetMaxOpenConns(1)
			require.Equal(t, 1, started)
			var startAudits []SubsiteAudit
			require.NoError(t, db.Where("site_id = ? AND action = ? AND subject_id = ?", site.ID, "refund_start", refund.ID).Find(&startAudits).Error)
			require.Len(t, startAudits, 1)
			assert.Contains(t, operatorIDs, startAudits[0].ActorID)
			assert.ErrorIs(t, StartSubsiteRefund(site.ID, member.Id, owner.Id, refund.Reference), ErrSubsiteFinanceConflict)
			for range 2 {
				require.NoError(t, ResolveSubsiteRefund(site.ID, member.Id, owner.Id, "refund", "receipt", true))
			}
			wallet, err := GetSubsiteWallet(site.ID, member.Id)
			require.NoError(t, err)
			assert.Zero(t, wallet.Available)
			assert.Zero(t, wallet.Held)
			cleared := common.GetTimestamp()
			summary, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.Zero(t, summary.AvailableUnits)
			assert.EqualValues(t, 6*SubsiteMoneyScale, summary.PendingUnits)
			// 到达分站设置的结算时间后，即使支付渠道尚未录入实际清算额，
			// 佣金也按分站已消费的付费额度自动确认。
			require.NoError(t, db.Model(&SubsiteCommissionEntry{}).Where("reference = ?", "usage").Update("available_at", cleared-1).Error)
			summary, err = GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.EqualValues(t, 3*SubsiteMoneyScale, summary.AvailableUnits)
			assert.Zero(t, summary.PendingUnits)
			for range 2 {
				require.NoError(t, MarkSubsiteRechargeCleared(site.ID, owner.Id, orderNo, 98*SubsiteMoneyScale, cleared))
			}
			assert.ErrorIs(t, MarkSubsiteRechargeCleared(site.ID, owner.Id, orderNo, 99*SubsiteMoneyScale, cleared), ErrSubsiteFinanceConflict)
			var clearanceAudits int64
			require.NoError(t, db.Model(&SubsiteAudit{}).Where("site_id = ? AND actor_id = ? AND action = ?", site.ID, owner.Id, "recharge_clear").Count(&clearanceAudits).Error)
			assert.EqualValues(t, 1, clearanceAudits)
			summary, err = GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.EqualValues(t, 3*SubsiteMoneyScale, summary.AvailableUnits)
			for range 2 {
				require.NoError(t, TransferSubsiteCommissionToPlatform(site.ID, owner.Id, "payout-credit", SubsiteMoneyScale))
			}
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, 31, owner.Quota)
			assert.Equal(t, 1, owner.UnpaidQuotaBalance)
			codes, err := CreateSubsiteRedeemCodes(site.ID, owner.Id, 1, 2, 0, "platform", "operating", "customer reward")
			require.NoError(t, err)
			require.Len(t, codes, 2)
			assert.NotEmpty(t, codes[0].Code)
			replayed, err := CreateSubsiteRedeemCodes(site.ID, owner.Id, 1, 2, 0, "platform", "operating", "customer reward")
			require.NoError(t, err)
			assert.Equal(t, codes, replayed)
			_, err = CreateSubsiteRedeemCodes(site.ID, owner.Id, 1, 2, 0, "platform", "operating", "other reward")
			require.ErrorIs(t, err, ErrSubsiteFinanceConflict)
			for range 2 {
				quota, err := RedeemSubsiteCode(site.ID, member.Id, codes[0].Code)
				require.NoError(t, err)
				assert.Equal(t, 1, quota)
			}
			require.NoError(t, RevokeSubsiteRedeemCode(site.ID, owner.Id, codes[1].ID))
			t.Run("owner-code-list", func(t *testing.T) {
				page := &common.PageInfo{Page: 1, PageSize: 1}
				for i, status := range []string{"revoked", "used"} {
					page.Page = i + 1
					rows, total, err := ListOwnedSubsiteRedeemCodes(t.Context(), site.ID, owner.Id, "standard", page)
					require.NoError(t, err)
					require.EqualValues(t, 2, total)
					require.Len(t, rows, 1)
					assert.Equal(t, codes[1-i].Code, rows[0].Code)
					assert.Equal(t, status, rows[0].Status)
					assert.Equal(t, owner.Id, rows[0].OwnerID)
					assert.Equal(t, "platform", rows[0].Source)
					assert.Positive(t, rows[0].CreatedAt)
				}
				page.Page = 1
				rows, total, err := ListOwnedSubsiteRedeemCodes(t.Context(), site.ID, member.Id, "standard", page)
				require.NoError(t, err)
				assert.Zero(t, total)
				assert.Empty(t, rows)

				// 历史随机码无法由批次重建时仍返回详情，避免给站长显示错误原码。
				record := db.Model(&SubsiteRedeemCode{}).Where("id = ?", codes[1].ID)
				require.NoError(t, record.Update("code_hash", strings.Repeat("0", 64)).Error)
				rows, _, err = ListOwnedSubsiteRedeemCodes(t.Context(), site.ID, owner.Id, "standard", page)
				require.NoError(t, err)
				require.Len(t, rows, 1)
				assert.Empty(t, rows[0].Code)
				assert.Equal(t, "customer reward", rows[0].Remark)
				require.NoError(t, record.Update("code_hash", codes[1].CodeHash).Error)
			})
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, 30, owner.Quota)
			expiresAt := common.GetTimestamp() + 3600
			firstExpiry, err := CreateSubsiteRedeemCodes(site.ID, owner.Id, 1, 1, expiresAt, "platform", "expiry-first", "")
			require.NoError(t, err)
			secondExpiry, err := CreateSubsiteRedeemCodes(site.ID, owner.Id, 1, 1, expiresAt, "platform", "expiry-second", "")
			require.NoError(t, err)
			require.NoError(t, db.Model(&SubsiteRedeemCode{}).Where("id IN ?", []int64{firstExpiry[0].ID, secondExpiry[0].ID}).Update("expires_at", common.GetTimestamp()-1).Error)
			// 模拟首个批次入账失败，验证后续独立批次仍会归还资金。
			require.NoError(t, db.Model(&SubsiteRedeemCode{}).Where("id = ?", firstExpiry[0].ID).Update("operation_id", 0).Error)
			require.ErrorIs(t, ExpireSubsiteRedeemCodes(), gorm.ErrRecordNotFound)
			var expired SubsiteRedeemCode
			require.NoError(t, db.First(&expired, secondExpiry[0].ID).Error)
			assert.Equal(t, "expired", expired.Status)
			require.NoError(t, db.Model(&SubsiteRedeemCode{}).Where("id = ?", firstExpiry[0].ID).Update("operation_id", firstExpiry[0].OperationID).Error)
			require.NoError(t, ExpireSubsiteRedeemCodes())
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, 30, owner.Quota)
			t.Run("bonus-codes", func(t *testing.T) {
				member := createRebateTestUser(t, "bonus-recipient", User{HomeSiteID: site.ID})
				other := createRebateTestUser(t, "bonus-other", User{HomeSiteID: site.ID})
				codes, err := CreateSubsiteBonusCodes(site.ID, owner.Id, 3, 3, 0, "bonus-batch", "welcome")
				require.NoError(t, err)
				require.Len(t, codes, 3)
				replay, err := CreateSubsiteBonusCodes(site.ID, owner.Id, 3, 3, 0, "bonus-batch", "welcome")
				require.NoError(t, err)
				require.Equal(t, codes, replay)
				_, err = CreateSubsiteRedeemCodes(site.ID, owner.Id, 3, 3, 0, "platform", "bonus-batch", "welcome")
				require.ErrorIs(t, err, ErrSubsiteFinanceConflict)
				assert.ErrorIs(t, TransferSubsiteOperatingQuota(site.ID, owner.Id, member.Id, 3, SubsiteRedeemKindBonus, "bonus-transfer"), ErrSubsiteInvalidFinance)
				_, _, err = RedeemSubsiteCodeWithKind(site.ID, owner.Id, codes[0].Code)
				require.ErrorIs(t, err, ErrSubsiteInvalidFinance)
				for range 2 {
					quota, kind, err := RedeemSubsiteCodeWithKind(site.ID, member.Id, codes[0].Code)
					require.NoError(t, err)
					assert.Equal(t, 3, quota)
					assert.Equal(t, SubsiteRedeemKindBonus, kind)
				}
				_, err = RedeemSubsiteCode(site.ID, other.Id, codes[0].Code)
				require.ErrorIs(t, err, ErrSubsiteFinanceConflict)
				require.ErrorIs(t, RevokeSubsiteRedeemCode(site.ID, owner.Id, codes[0].ID), ErrSubsiteFinanceConflict)
				require.NoError(t, RevokeSubsiteRedeemCode(site.ID, owner.Id, codes[1].ID))
				require.NoError(t, db.Model(&SubsiteRedeemCode{}).Where("id = ?", codes[2].ID).Update("expires_at", common.GetTimestamp()-1).Error)
				require.NoError(t, ExpireSubsiteRedeemCodes())
				for _, code := range codes[1:] {
					_, err = RedeemSubsiteCode(site.ID, member.Id, code.Code)
					require.ErrorIs(t, err, ErrSubsiteFinanceConflict)
				}
				wallet, err := GetSubsiteWallet(site.ID, member.Id)
				require.NoError(t, err)
				assert.Equal(t, 3, wallet.BonusAvailable)
				assert.Zero(t, wallet.Spendable())
				quote := commonRelay.SubsiteRequestQuote{GroupID: 1, GroupName: "subsite-supply:1", RetailRatio: 1, SelfOperated: true, BonusOnly: true}
				require.ErrorIs(t, ReserveSubsiteQuota(site.ID, member.Id, "bonus-hold-ordinary", 1, 0, 0), ErrSubsiteInsufficientQuota)
				require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "bonus-hold-release", 3, 0, 0, quote))
				wallet, err = GetSubsiteWallet(site.ID, member.Id)
				require.NoError(t, err)
				assert.Zero(t, wallet.BonusAvailable)
				assert.Equal(t, 3, wallet.BonusHeld)
				assert.Zero(t, wallet.Held)
				require.NoError(t, ReleaseSubsiteQuota(site.ID, member.Id, "bonus-hold-release"))
				require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "bonus-hold-settle", 1, 0, 0, quote))
				require.NoError(t, ResizeSubsiteQuota(site.ID, member.Id, "bonus-hold-settle", 3, quote))
				input, err := SubsiteUsageForQuote(site.ID, member.Id, 0, "bonus-hold-settle", 2, quote)
				require.NoError(t, err)
				assert.False(t, input.CommissionEligible)
				require.NoError(t, SettleSubsiteQuota(input))
				require.NoError(t, SettleSubsiteQuota(input))
				wallet, err = GetSubsiteWallet(site.ID, member.Id)
				require.NoError(t, err)
				assert.Equal(t, 1, wallet.BonusAvailable)
				assert.Zero(t, wallet.BonusHeld)
				assert.Zero(t, wallet.Spendable())
				correction := SubsiteUsageCorrection{Reference: "bonus-hold-settle", Evidence: "confirmed-bonus-use", RemainingQuota: 1}
				for range 2 {
					require.NoError(t, CorrectSubsiteUsage(context.Background(), site.ID, owner.Id, correction))
				}
				wallet, err = GetSubsiteWallet(site.ID, member.Id)
				require.NoError(t, err)
				assert.Equal(t, 2, wallet.BonusAvailable)
				assert.Zero(t, wallet.Available)
				assert.Zero(t, wallet.BonusHeld)
				require.NoError(t, db.First(&owner, owner.Id).Error)
				assert.Equal(t, 30, owner.Quota)
			})
			currentSettings, err := GetAffiliateCashSettings()
			require.NoError(t, err)
			invalidWithdrawalSettings := AffiliateCashSettings{WithdrawalEnabled: true, MinimumWithdrawal: "1",
				MinimumBasis: "requested", FeeMode: "fixed", FeeFixed: "0.1", CancelFeePolicy: "refund", FailedFeePolicy: "refund",
				Currency: "USDT", Precision: 6, Version: currentSettings.Version,
				Networks: []AffiliateCashNetwork{{ID: "ethereum", Name: "Ethereum", Enabled: true}}}
			assert.False(t, invalidWithdrawalSettings.SubsiteWithdrawalAvailable())
			_, err = SaveAffiliateCashSettings(invalidWithdrawalSettings)
			require.Error(t, err)
			settings, err := SaveAffiliateCashSettings(AffiliateCashSettings{WithdrawalEnabled: true, ExchangeRate: "1.5", MinimumWithdrawal: "1",
				MinimumBasis: "requested", FeeMode: "fixed", FeeFixed: "0.1", CancelFeePolicy: "refund", FailedFeePolicy: "refund",
				Currency: "USDT", Precision: 6, Version: currentSettings.Version, Networks: []AffiliateCashNetwork{
					{ID: "ethereum", Name: "Ethereum", Enabled: true},
					{ID: "subsite-only", Name: "Subsite network", Enabled: true},
				}})
			require.NoError(t, err)
			assert.True(t, settings.SubsiteWithdrawalAvailable())
			invalidFeeSettings := settings
			invalidFeeSettings.FeeMode = ""
			assert.False(t, invalidFeeSettings.SubsiteWithdrawalAvailable())
			request := AffiliateWithdrawalRequest{Amount: "1.5", Network: "subsite-only", Address: "account", RequestID: "payout", ConfigVersion: settings.Version}
			require.NoError(t, db.Model(&site).Update("status", SubsitePending).Error)
			_, err = PreviewSubsiteWithdrawal(site.ID, owner.Id, request)
			require.ErrorIs(t, err, ErrSubsiteInvalidFinance)
			_, err = CreateSubsiteWithdrawal(site.ID, owner.Id, request)
			require.ErrorIs(t, err, ErrSubsiteInvalidFinance)
			require.NoError(t, db.Model(&site).Update("status", SubsiteSuspended).Error)
			preview, err := PreviewSubsiteWithdrawal(site.ID, owner.Id, request)
			require.NoError(t, err)
			require.True(t, preview.CanSubmit)
			order, err := CreateSubsiteWithdrawal(site.ID, owner.Id, request)
			require.NoError(t, err)
			assert.EqualValues(t, SubsiteMoneyScale, order.CommissionDebitUnits)
			assert.Equal(t, "1.4", order.NetAmount)
			replay, err := CreateSubsiteWithdrawal(site.ID, owner.Id, request)
			require.NoError(t, err)
			assert.Equal(t, order.ID, replay.ID)
			renamedNetworkSettings := settings
			renamedNetworkSettings.Networks = append([]AffiliateCashNetwork(nil), settings.Networks...)
			renamedNetworkSettings.Networks[1].AddressKind = "TRC20"
			_, err = SaveAffiliateCashSettings(renamedNetworkSettings)
			require.Error(t, err)
			renamedNetworkSettings.Networks[1].AddressKind = ""
			renamedNetworkSettings.Networks[1].Name = "A different chain"
			_, err = SaveAffiliateCashSettings(renamedNetworkSettings)
			require.Error(t, err)
			approve := AffiliateWithdrawalAction{Action: "approve", RequestID: "approve", ExpectedVersion: order.Version}
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, approve)
			require.NoError(t, err)
			start := AffiliateWithdrawalAction{Action: "start", RequestID: "start", ExpectedVersion: order.Version}
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, start)
			require.NoError(t, err)
			detail, err := GetSubsiteWithdrawalDetail(context.Background(), site.ID, order.ID, owner.Id, false)
			require.NoError(t, err)
			assert.Len(t, detail.Attempts, 2)
			_, err = GetSubsiteWithdrawalDetail(context.Background(), site.ID, order.ID, 0, true)
			require.NoError(t, err)
			_, err = GetSubsiteWithdrawalDetail(context.Background(), site.ID, order.ID, owner.Id+1, false)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = GetSubsiteWithdrawalDetail(context.Background(), site.ID, order.ID, 0, false)
			assert.ErrorIs(t, err, ErrSubsiteInvalidFinance)
			summary, err = GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.EqualValues(t, 1_000_000, summary.TransferredUnits)
			assert.EqualValues(t, 1_000_000, summary.WithdrawalFrozenUnits)
			assert.Zero(t, summary.WithdrawalPaidUnits)
			_, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, false, AffiliateWithdrawalAction{Action: "cancel", RequestID: "cancel", ExpectedVersion: order.Version})
			assert.ErrorIs(t, err, ErrSubsiteFinanceConflict)
			retry := AffiliateWithdrawalAction{Action: "fail_retry", RequestID: "retry", Reason: "verified unpaid", UnpaidConfirmed: true, ExpectedVersion: order.Version}
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, retry)
			require.NoError(t, err)
			assert.Equal(t, "approved", order.Status)
			_, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, start)
			assert.ErrorIs(t, err, ErrSubsiteFinanceConflict)
			startAgain := AffiliateWithdrawalAction{Action: "start", RequestID: "start-again", ExpectedVersion: order.Version}
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, startAgain)
			require.NoError(t, err)
			failure := AffiliateWithdrawalAction{Action: "fail_release", RequestID: "failed", Reason: "verified", UnpaidConfirmed: true, ExpectedVersion: order.Version}
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, failure)
			require.NoError(t, err)
			assert.Equal(t, "failed", order.Status)
			assert.Equal(t, "verified", order.Reason)
			summary, err = GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.EqualValues(t, 1_600_000, summary.AvailableUnits)
			request.RequestID = "payable"
			require.NoError(t, db.Model(&site).Update("status", SubsiteClosed).Error)
			preview, err = PreviewSubsiteWithdrawal(site.ID, owner.Id, request)
			require.NoError(t, err)
			require.True(t, preview.CanSubmit)
			order, err = CreateSubsiteWithdrawal(site.ID, owner.Id, request)
			require.NoError(t, err)
			approve.ExpectedVersion = order.Version
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, approve)
			require.NoError(t, err)
			start.ExpectedVersion = order.Version
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, start)
			require.NoError(t, err)
			complete := AffiliateWithdrawalAction{Action: "complete", RequestID: "complete", ExpectedVersion: order.Version,
				TransactionID: historicHash, Network: order.Network, Address: order.Address, ActualAmount: "1.4"}
			_, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, complete)
			require.Error(t, err)
			complete.TransactionID = "aaaaaa0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
			order, err = ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, complete)
			require.NoError(t, err)
			assert.Equal(t, "completed", order.Status)
			withdrawalReplay, err := ActOnSubsiteWithdrawal(site.ID, order.ID, owner.Id, true, complete)
			require.NoError(t, err)
			assert.Equal(t, order.Version, withdrawalReplay.Version)
			var proof AffiliateWithdrawalProof
			require.NoError(t, db.First(&proof, "transaction_id = ?", complete.TransactionID).Error)
			assert.Nil(t, proof.WithdrawalID)
			require.NotNil(t, proof.SubsiteWithdrawalID)
			assert.Equal(t, order.ID, *proof.SubsiteWithdrawalID)
			summary, err = GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.Zero(t, summary.WithdrawalFrozenUnits)
			assert.EqualValues(t, SubsiteMoneyScale, summary.WithdrawalPaidUnits)
			require.NoError(t, db.Model(&site).Update("status", SubsiteActive).Error)
			verifySubsitePaymentDisputes(t, db, settings.Version)
			verifySubsiteOwnershipAndQuoteImpact(t, db)
			verifySubsiteUsageCorrection(t, db)
			verifySubsiteWalletHoldRecovery(t, db)

			ctx := context.Background()
			defaultOffer, err := GetSubsiteApplicationFeeOffer(ctx, owner.Id)
			require.NoError(t, err)
			require.NotNil(t, defaultOffer.ApplicationEnabled)
			assert.True(t, *defaultOffer.ApplicationEnabled)
			require.NotNil(t, defaultOffer.AutomaticApproval)
			assert.True(t, *defaultOffer.AutomaticApproval)
			assert.True(t, defaultOffer.CanApply)
			require.NoError(t, db.Create(&Option{Key: SubsiteApplicationFeeOptionKey, Value: `{"enabled":false,"minimum_paid_quota":0,"fee_quota":0}`}).Error)
			defaultOffer, err = GetSubsiteApplicationFeeOffer(ctx, owner.Id)
			require.NoError(t, err)
			assert.True(t, *defaultOffer.ApplicationEnabled)
			assert.True(t, *defaultOffer.AutomaticApproval)
			defaultSettings, err := GetSubsiteApplicationFeeSettings(ctx)
			require.NoError(t, err)
			require.NotNil(t, defaultSettings.DefaultMixedRebates)
			assert.True(t, *defaultSettings.DefaultMixedRebates)
			applicant := createRebateTestUser(t, "applicant", User{Quota: 15, UnpaidQuotaBalance: 2})
			// 历史支付本金和兑换码到账同时计入门槛，赠送额度不计入。
			require.NoError(t, db.Model(historical).Update("user_id", applicant.Id).Error)
			require.NoError(t, db.Create(&[]TopUp{
				{UserId: applicant.Id, TradeNo: "applicant-legacy-stripe", Status: common.TopUpStatusSuccess,
					PaymentMethod: PaymentMethodStripe, Money: 3.25},
				{UserId: applicant.Id, TradeNo: "applicant-legacy-creem", Status: common.TopUpStatusSuccess,
					PaymentProvider: PaymentProviderCreem, Amount: 5, Money: 2},
				{UserId: applicant.Id, TradeNo: "applicant-legacy-epay", Status: common.TopUpStatusSuccess,
					PaymentMethod: "wxpay", Amount: 8, Money: 56},
				{UserId: applicant.Id, TradeNo: "applicant-subscription", Status: common.TopUpStatusSuccess,
					PaymentMethod: PaymentMethodStripe, Money: 40},
				{UserId: applicant.Id, TradeNo: "applicant-failed", Status: common.TopUpStatusFailed, Amount: 1000},
				{UserId: applicant.Id, TradeNo: "applicant-pending", Status: common.TopUpStatusPending, Amount: 1000},
				{UserId: applicant.Id, SiteID: site.ID, TradeNo: "applicant-subsite-payment",
					Status: common.TopUpStatusSuccess, Amount: 1000},
				{UserId: member.Id, TradeNo: "another-user-payment", Status: common.TopUpStatusSuccess, Amount: 1000},
			}).Error)
			require.NoError(t, db.Create(&SubscriptionOrder{UserId: applicant.Id, TradeNo: "applicant-subscription",
				PaymentMethod: PaymentMethodStripe, Money: 40, Status: common.TopUpStatusSuccess}).Error)
			redemptions := []Redemption{
				{Key: "applicant-redeemed", UsedUserId: applicant.Id, Quota: 10, RedeemedTime: 1, Status: common.RedemptionCodeStatusUsed},
				{Key: "applicant-redeemed-archived", UsedUserId: applicant.Id, Quota: 30, RedeemedTime: 2, Status: common.RedemptionCodeStatusUsed},
				{Key: "another-user-redeemed", UsedUserId: member.Id, Quota: 100, RedeemedTime: 2, Status: common.RedemptionCodeStatusUsed},
				{Key: "applicant-not-redeemed", UserId: applicant.Id, Quota: 100, Status: common.RedemptionCodeStatusEnabled},
			}
			require.NoError(t, db.Create(&redemptions).Error)
			require.NoError(t, db.Delete(&redemptions[1]).Error)
			const historicalRechargeQuota = 116
			const historicalRedeemedQuota = 40
			const historicalEligibleQuota = historicalRechargeQuota + historicalRedeemedQuota
			const applicationThreshold = historicalEligibleQuota + 2
			historicalOffer, err := GetSubsiteApplicationFeeOffer(ctx, applicant.Id)
			require.NoError(t, err)
			assert.Equal(t, historicalRechargeQuota, historicalOffer.TotalPaidQuota)
			assert.Equal(t, historicalRedeemedQuota, historicalOffer.RedeemedQuota)
			assert.Equal(t, historicalEligibleQuota, historicalOffer.EligibleRechargeQuota)
			input := SubsiteApplication{UserID: applicant.Id, Name: "Applicant", Slug: "applicant",
				Contact: "applicant@example.com", Reason: "  " + strings.Repeat("申请🚀", 333) + "站\n",
				RequestID: new("6a73dc90-31b7-4d02-8d6b-a19f1c241505")}
			for _, invalidReason := range []string{strings.Repeat("申", 1001), "原因\x00说明"} {
				invalid := input
				invalid.Reason = invalidReason
				assert.ErrorIs(t, SubmitSubsiteApplication(ctx, &invalid, false, 0, ""), ErrSubsiteInvalid)
			}
			application := input
			t.Run("application-fee-without-sql-wallet", func(t *testing.T) {
				previousBatch, previousSQLWallet := common.BatchUpdateEnabled, common.SubsiteSQLWalletEnabled
				common.BatchUpdateEnabled, common.SubsiteSQLWalletEnabled = true, false
				t.Cleanup(func() {
					common.BatchUpdateEnabled, common.SubsiteSQLWalletEnabled = previousBatch, previousSQLWallet
				})
				require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, owner.Id, SubsiteApplicationFeeSettings{
					ApplicationEnabled: new(true), AutomaticApproval: new(false), Enabled: true, FeeQuota: 5, MinimumPaidQuota: applicationThreshold,
				}))
				saved, err := GetSubsiteApplicationFeeSettings(ctx)
				require.NoError(t, err)
				assert.True(t, *saved.ApplicationEnabled)
				assert.Equal(t, 5, saved.FeeQuota)
				paidOffer, err := GetSubsiteApplicationFeeOffer(ctx, applicant.Id)
				require.NoError(t, err)
				assert.Equal(t, historicalRechargeQuota, paidOffer.TotalPaidQuota)
				assert.Equal(t, historicalRedeemedQuota, paidOffer.RedeemedQuota)
				assert.Equal(t, historicalEligibleQuota, paidOffer.EligibleRechargeQuota)
				assert.Equal(t, historicalEligibleQuota, paidOffer.VerifiedPaidQuota)
				assert.Equal(t, 5, paidOffer.ChargeQuota)
				assert.False(t, paidOffer.CanApply)
				blocked := input
				assert.Error(t, SubmitSubsiteApplication(ctx, &blocked, true, 5, ""))
				var applications, openingFees int64
				require.NoError(t, db.Model(&SubsiteApplication{}).Where("user_id = ?", applicant.Id).Count(&applications).Error)
				require.NoError(t, db.Model(&SubsiteOpeningFee{}).Where("user_id = ?", applicant.Id).Count(&openingFees).Error)
				assert.Zero(t, applications)
				assert.Zero(t, openingFees)
				var balance User
				require.NoError(t, db.First(&balance, applicant.Id).Error)
				assert.Equal(t, 15, balance.Quota)
				assert.Equal(t, 2, balance.UnpaidQuotaBalance)

				exempt := createRebateTestUser(t, "exempt-applicant", User{})
				require.NoError(t, db.Create(&TopUp{
					UserId: exempt.Id, TradeNo: "exempt-payment", Status: common.TopUpStatusSuccess, VerifiedPaidQuota: 20,
					PaymentProvider: PaymentProviderEpay, Amount: 25,
				}).Error)
				require.NoError(t, db.Create(&Redemption{Key: "exempt-redeemed", UsedUserId: exempt.Id,
					Quota: applicationThreshold - 20, RedeemedTime: 1, Status: common.RedemptionCodeStatusUsed}).Error)
				freeOffer, err := GetSubsiteApplicationFeeOffer(ctx, exempt.Id)
				require.NoError(t, err)
				assert.Equal(t, 20, freeOffer.TotalPaidQuota)
				assert.Equal(t, applicationThreshold, freeOffer.EligibleRechargeQuota)
				assert.True(t, freeOffer.CanApply)
				assert.Zero(t, freeOffer.ChargeQuota)
				freeApplication := SubsiteApplication{UserID: exempt.Id, Name: "Exempt", Slug: "exempt"}
				require.NoError(t, SubmitSubsiteApplication(ctx, &freeApplication, false, 0, ""))
				require.NotNil(t, freeApplication.Fee)
				assert.Equal(t, SubsitePending, freeApplication.Status)
				assert.Equal(t, "waived", freeApplication.Fee.Status)
				assert.Equal(t, applicationThreshold, freeApplication.Fee.VerifiedPaidQuota)

				common.SubsiteSQLWalletEnabled = true
				paidOffer, err = GetSubsiteApplicationFeeOffer(ctx, applicant.Id)
				require.NoError(t, err)
				assert.True(t, paidOffer.CanApply)
				assert.ErrorIs(t, SubmitSubsiteApplication(ctx, &application, true, 4, ""), ErrSubsiteConflict)
				require.NoError(t, SubmitSubsiteApplication(ctx, &application, true, 5, ""))
			})
			require.NotNil(t, application.Fee)
			assert.Equal(t, "held", application.Fee.Status)
			storedApplication, err := FindSubsiteApplication(ctx, applicant.Id)
			require.NoError(t, err)
			require.NotNil(t, storedApplication)
			assert.Equal(t, strings.TrimSpace(input.Reason), storedApplication.Reason)
			assert.Equal(t, input.Contact, storedApplication.Contact)
			applicationReplay := input
			require.NoError(t, SubmitSubsiteApplication(ctx, &applicationReplay, true, 5, ""))
			assert.Equal(t, application.ID, applicationReplay.ID)
			applicationReplay = input
			applicationReplay.Name = "Changed"
			assert.ErrorIs(t, SubmitSubsiteApplication(ctx, &applicationReplay, true, 5, ""), ErrSubsiteConflict)
			applicationReplay = input
			applicationReplay.Reason = "变更申请原因"
			assert.ErrorIs(t, SubmitSubsiteApplication(ctx, &applicationReplay, true, 5, ""), ErrSubsiteConflict)
			applicationReplay = input
			applicationReplay.RequestID = new("b385126c-e862-4ad3-8ba8-928ede1b2a21")
			assert.ErrorIs(t, SubmitSubsiteApplication(ctx, &applicationReplay, true, 5, ""), ErrSubsiteConflict)
			require.NoError(t, db.First(&applicant, applicant.Id).Error)
			assert.Equal(t, 10, applicant.Quota)
			assert.Zero(t, applicant.UnpaidQuotaBalance)
			applicationPolicy, err := GetSubsiteApplicationFeeSettings(ctx)
			require.NoError(t, err)
			applicationPolicy.ApplicationEnabled = new(false)
			applicationPolicy.DefaultMixedRebates = new(false)
			applicationPolicy.FeeQuota = 6
			require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, owner.Id, applicationPolicy))
			stalePolicy := applicationPolicy
			stalePolicy.ApplicationEnabled = new(true)
			assert.ErrorIs(t, SaveSubsiteApplicationFeeSettings(ctx, owner.Id, stalePolicy), ErrSubsiteConflict)
			closedOffer, err := GetSubsiteApplicationFeeOffer(ctx, applicant.Id)
			require.NoError(t, err)
			assert.False(t, *closedOffer.ApplicationEnabled)
			assert.False(t, closedOffer.CanApply)
			applicationReplay = input
			require.NoError(t, SubmitSubsiteApplication(ctx, &applicationReplay, true, 5, ""))
			assert.Equal(t, application.ID, applicationReplay.ID)
			require.NotNil(t, applicationReplay.Fee)
			assert.Equal(t, 5, applicationReplay.Fee.ChargedQuota)
			otherApplicant := createRebateTestUser(t, "other-applicant", User{Quota: 15})
			other := input
			other.UserID = otherApplicant.Id
			assert.ErrorIs(t, SubmitSubsiteApplication(ctx, &other, true, 6, ""), ErrSubsiteApplicationsClosed)
			directOwner := createRebateTestUser(t, "direct-owner", User{})
			directSite := Subsite{OwnerID: directOwner.Id, Name: "Direct", Slug: "direct"}
			require.NoError(t, CreateSubsite(ctx, &directSite, owner.Id, ""))
			assert.False(t, directSite.MixedRebates)
			for range 2 {
				withdrawn, err := WithdrawSubsiteApplication(ctx, application.ID, applicant.Id)
				require.NoError(t, err)
				assert.Equal(t, "refunded", withdrawn.Fee.Status)
			}
			require.NoError(t, db.First(&applicant, applicant.Id).Error)
			assert.Equal(t, 15, applicant.Quota)
			assert.Equal(t, 2, applicant.UnpaidQuotaBalance)
			applicationReplay = input
			require.NoError(t, SubmitSubsiteApplication(ctx, &applicationReplay, true, 5, ""))
			assert.Equal(t, application.ID, applicationReplay.ID)
			assert.Equal(t, "withdrawn", applicationReplay.Status)
			assert.Equal(t, "refunded", applicationReplay.Fee.Status)
			applicationPolicy, err = GetSubsiteApplicationFeeSettings(ctx)
			require.NoError(t, err)
			applicationPolicy.ApplicationEnabled = new(true)
			applicationPolicy.DefaultMixedRebates = new(true)
			require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, owner.Id, applicationPolicy))
			applicationPolicy, err = GetSubsiteApplicationFeeSettings(ctx)
			require.NoError(t, err)
			require.NotNil(t, applicationPolicy.DefaultMixedRebates)
			assert.True(t, *applicationPolicy.DefaultMixedRebates)
			applicationPolicy.DefaultMixedRebates = nil
			applicationPolicy.AutomaticApproval = nil
			require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, owner.Id, applicationPolicy))
			publicOffer, err := GetSubsiteApplicationFeeOffer(ctx, applicant.Id)
			require.NoError(t, err)
			assert.Nil(t, publicOffer.DefaultMixedRebates)
			assert.False(t, *publicOffer.AutomaticApproval)
			require.NoError(t, SubmitSubsiteApplication(ctx, &other, true, 6, ""))
			assert.Equal(t, SubsitePending, other.Status)
			assert.NotEqual(t, application.ID, other.ID)
			_, err = ReviewSubsiteApplication(ctx, other.ID, owner.Id, "approved", "", "")
			require.NoError(t, err)
			var approvedSite Subsite
			require.NoError(t, db.Where("owner_id = ?", otherApplicant.Id).Take(&approvedSite).Error)
			assert.True(t, approvedSite.MixedRebates)
			assert.True(t, approvedSite.WithdrawalsEnabled)
			assert.Equal(t, 3, approvedSite.SettlementDays)
			assert.Equal(t, 9600, approvedSite.CommissionBPS)
			mixedOwner := createRebateTestUser(t, "mixed-direct-owner", User{})
			mixedSite := Subsite{OwnerID: mixedOwner.Id, Name: "Direct mixed", Slug: "direct-mixed"}
			require.NoError(t, CreateSubsite(ctx, &mixedSite, owner.Id, ""))
			assert.True(t, mixedSite.MixedRebates)
			require.NoError(t, db.First(&directSite, directSite.ID).Error)
			assert.False(t, directSite.MixedRebates)
			mainPayment := TopUp{UserId: applicant.Id, Amount: 20, Money: 20, TradeNo: "verified", PaymentMethod: "alipay",
				PaymentProvider: PaymentProviderEpay, Gateway: "epay", Status: common.TopUpStatusPending}
			require.NoError(t, mainPayment.Insert())
			_, err = RechargeEpay(mainPayment.TradeNo, "alipay", "20", "epay", "", "127.0.0.1")
			require.NoError(t, err)
			rechargedOffer, err := GetSubsiteApplicationFeeOffer(ctx, applicant.Id)
			require.NoError(t, err)
			assert.Equal(t, historicalRechargeQuota+20, rechargedOffer.TotalPaidQuota)
			assert.Equal(t, historicalEligibleQuota+20, rechargedOffer.EligibleRechargeQuota)
			assert.Zero(t, rechargedOffer.ChargeQuota)
			var mainLog Log
			require.NoError(t, LOG_DB.Where("user_id = ? AND type = ?", applicant.Id, LogTypeTopup).First(&mainLog).Error)
			assert.Zero(t, mainLog.SiteID)
			application = SubsiteApplication{UserID: applicant.Id, Name: "Applicant", Slug: "applicant"}
			require.NoError(t, SubmitSubsiteApplication(ctx, &application, false, 0, ""))
			assert.Equal(t, "waived", application.Fee.Status)
			assert.Equal(t, historicalEligibleQuota+20, application.Fee.VerifiedPaidQuota)
			verifyAutomaticSubsiteApproval(t, db, owner.Id, application)

			unusedCodes, err := CreateSubsiteRedeemCodes(site.ID, owner.Id, 1, 1, 0, "platform", "closure-code", "")
			require.NoError(t, err)
			require.Len(t, unusedCodes, 1)
			latePayment := &TopUp{UserId: member.Id, SiteID: site.ID, Amount: 3, Money: 3, TradeNo: "closure-order",
				PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Gateway: "epay", Status: common.TopUpStatusPending,
				QuotaSnapshot: 3, PaidMinor: 300, PaidCurrency: "CNY", EpayMerchantID: "merchant"}
			require.NoError(t, latePayment.Insert())
			verifySubsiteTeamSettlement(t, db, site.ID)
			verifySubsiteOverview(t, db)
			beforeClosure, err := GetSubsiteClosureFinance(site.ID)
			require.NoError(t, err)
			assert.EqualValues(t, 1, beforeClosure.UnusedCodes)
			assert.EqualValues(t, 1, beforeClosure.PendingTopUps)
			require.NoError(t, db.Model(&site).Update("status", SubsiteClosed).Error)
			require.NoError(t, ReconcileClosedSubsite(site.ID))
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, 30, owner.Quota)
			_, err = RechargeEpay(latePayment.TradeNo, "alipay", "3", "epay", "merchant", "127.0.0.1")
			require.NoError(t, err)
			for range 2 {
				require.NoError(t, ReconcileClosedSubsites())
			}
			var lateBatch SubsiteRechargeBatch
			require.NoError(t, db.Where("order_no = ?", latePayment.TradeNo).First(&lateBatch).Error)
			var closureRefund SubsiteRefund
			require.NoError(t, db.Where("site_id = ? AND status = ? AND batch_id = ?", site.ID, "queued", lateBatch.ID).First(&closureRefund).Error)
			assert.EqualValues(t, 300, closureRefund.PaidMinor)
			assert.Equal(t, 3, closureRefund.Quota)
			afterClosure, err := GetSubsiteClosureFinance(site.ID)
			require.NoError(t, err)
			assert.Zero(t, afterClosure.UnusedCodes)
			assert.Zero(t, afterClosure.PendingTopUps)
			assert.Positive(t, afterClosure.PendingRefunds)
			// 模拟旧版已冻结、是否实际发起付款未知的退款单。
			require.NoError(t, db.Model(&closureRefund).Update("status", "pending").Error)
			assert.ErrorIs(t, StartSubsiteRefund(site.ID, closureRefund.UserID, owner.Id, closureRefund.Reference), ErrSubsiteFinanceConflict)
			require.NoError(t, ResolveSubsiteRefund(site.ID, closureRefund.UserID, owner.Id, closureRefund.Reference, "closure-refund", true))
			wallet, err = GetSubsiteWallet(site.ID, member.Id)
			require.NoError(t, err)
			assert.Zero(t, wallet.Held)

			takeoverOwner := createRebateTestUser(t, "takeover-owner", User{})
			takeoverSite := Subsite{OwnerID: takeoverOwner.Id, Name: "Takeover", Slug: "takeover", Status: SubsiteActive, TakeoverEnabled: true}
			require.NoError(t, db.Create(&takeoverSite).Error)
			takeoverUser := createRebateTestUser(t, "takeover-user", User{HomeSiteID: takeoverSite.ID})
			takeoverOrder := TopUp{UserId: takeoverUser.Id, SiteID: takeoverSite.ID, Amount: 6, Money: 6, TradeNo: "takeover-order",
				PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Gateway: "epay", Status: common.TopUpStatusPending,
				QuotaSnapshot: 6, PaidMinor: 600, PaidCurrency: "CNY", EpayMerchantID: "merchant"}
			require.NoError(t, takeoverOrder.Insert())
			lateTakeoverOrder := takeoverOrder
			lateTakeoverOrder.Id, lateTakeoverOrder.TradeNo = 0, "late-takeover-order"
			require.NoError(t, lateTakeoverOrder.Insert())
			_, err = RechargeEpay(takeoverOrder.TradeNo, "alipay", "6", "epay", "merchant", "127.0.0.1")
			require.NoError(t, err)
			require.NoError(t, db.Model(&takeoverSite).Update("status", SubsiteClosed).Error)
			for range 2 {
				require.NoError(t, AcceptSubsiteTakeover(ctx, takeoverUser.Id))
			}
			require.NoError(t, db.First(&takeoverUser, takeoverUser.Id).Error)
			assert.Equal(t, 6, takeoverUser.Quota)
			var transferred SubsiteRechargeBatch
			require.NoError(t, db.First(&transferred, "order_no = ?", takeoverOrder.TradeNo).Error)
			assert.Equal(t, 6, transferred.Transferred)
			assert.Zero(t, transferred.Available)
			_, err = RechargeEpay(lateTakeoverOrder.TradeNo, "alipay", "6", "epay", "merchant", "127.0.0.1")
			require.NoError(t, err)
			require.NoError(t, ReconcileClosedSubsite(takeoverSite.ID))
			var lateTakeoverRefund SubsiteRefund
			require.NoError(t, db.First(&lateTakeoverRefund, "site_id = ? AND status = ?", takeoverSite.ID, "queued").Error)
			assert.EqualValues(t, 600, lateTakeoverRefund.PaidMinor)
			verifySubsiteOpeningRemoval(t, db, owner.Id)
			verifySubsiteGroupBaseRatioSync(t, db)
		})
	}
}

func TestSubsiteTaskBillingLogDeliveryRetries(t *testing.T) {
	mainDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	logDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	for _, db := range []*gorm.DB{mainDB, logDB} {
		pool, err := db.DB()
		require.NoError(t, err)
		pool.SetMaxOpenConns(1)
		t.Cleanup(func() { assert.NoError(t, pool.Close()) })
	}
	previousDB, previousLogDB := DB, LOG_DB
	DB, LOG_DB = mainDB, logDB
	t.Cleanup(func() { DB, LOG_DB = previousDB, previousLogDB })
	require.NoError(t, DB.AutoMigrate(&SubsiteTaskBillingLogDelivery{}))
	entry := Log{SiteID: 2, UserId: 3, Type: LogTypeConsume, Quota: 8, RequestId: "subsite-task-log-request"}
	payload, err := common.Marshal(&entry)
	require.NoError(t, err)
	delivery := SubsiteTaskBillingLogDelivery{TaskID: 5, Payload: string(payload)}
	require.NoError(t, DB.Create(&delivery).Error)

	ctx := context.Background()
	require.Error(t, RetrySubsiteTaskBillingLogs(ctx))
	require.NoError(t, DB.First(&delivery, delivery.TaskID).Error)
	require.NoError(t, LOG_DB.AutoMigrate(&Log{}))
	// 模拟日志库已经写入，但主库的投递确认尚未提交。
	require.NoError(t, LOG_DB.Create(&entry).Error)
	require.NoError(t, DB.Model(&delivery).UpdateColumn("lease_until", 0).Error)
	require.NoError(t, RetrySubsiteTaskBillingLogs(ctx))
	require.ErrorIs(t, DB.First(&SubsiteTaskBillingLogDelivery{}, delivery.TaskID).Error, gorm.ErrRecordNotFound)
	var count int64
	require.NoError(t, LOG_DB.Model(&Log{}).Where("request_id = ?", entry.RequestId).Count(&count).Error)
	assert.EqualValues(t, 1, count)
}

func verifySubsiteOpeningRemoval(t *testing.T, db *gorm.DB, adminID int) {
	t.Helper()
	ctx := t.Context()
	require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, adminID, SubsiteApplicationFeeSettings{
		Enabled: true, FeeQuota: 6, MinimumPaidQuota: 20, AutomaticApproval: new(true),
	}))
	payer := createRebateTestUser(t, "removal-payer", User{Quota: 20, UnpaidQuotaBalance: 2})
	newOwner := createRebateTestUser(t, "removal-owner", User{Quota: 8})
	input := SubsiteApplication{UserID: payer.Id, Name: "Removal", Slug: "removal", RequestID: new("ff6ddbf9-d62c-4def-80bb-64498c8cd686")}
	const platformHost = "sites.example"
	application := input
	require.NoError(t, SubmitSubsiteApplication(ctx, &application, true, 6, platformHost))
	require.Equal(t, "approved", application.Status)
	var site Subsite
	require.NoError(t, db.Where("owner_id = ?", payer.Id).Take(&site).Error)
	require.NoError(t, db.Model(&SubsiteDomain{}).Where("site_id = ? AND platform = ?", site.ID, true).Update("status", SubsiteActive).Error)
	require.NoError(t, TransferSubsiteOwnership(ctx, site.ID, adminID, payer.Id, newOwner.Id, "transfer before revocation"))
	// 仅保留审批审计的历史分站也应按原申请退款。
	require.NoError(t, db.Where("site_id = ? AND action = ?", site.ID, "application_approved").Delete(&SubsiteNotice{}).Error)
	require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, adminID, SubsiteApplicationFeeSettings{
		Enabled: true, FeeQuota: 9, MinimumPaidQuota: 20, AutomaticApproval: new(true),
	}))

	// 原付款账号暂时无法入账时，站点、原申请和收款记录须一起回滚。
	require.NoError(t, db.Delete(&User{}, payer.Id).Error)
	refund, err := RemoveSubsite(ctx, site.ID, adminID, true)
	require.Error(t, err)
	assert.Zero(t, refund)
	require.NoError(t, db.First(&site, site.ID).Error)
	stored, err := FindSubsiteApplication(ctx, payer.Id)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.NotNil(t, stored.Fee)
	assert.Equal(t, "approved", stored.Status)
	assert.Equal(t, "paid", stored.Fee.Status)
	assert.Zero(t, stored.Fee.RefundedAt)
	require.NoError(t, db.Unscoped().Model(&User{}).Where("id = ?", payer.Id).Update("deleted_at", nil).Error)

	minimumReuseAfter := time.Now().Add(subsiteDomainReuseDelay).Unix()
	refund, err = RemoveSubsite(ctx, site.ID, adminID, true)
	require.NoError(t, err)
	assert.Equal(t, 6, refund)
	refund, err = RemoveSubsite(ctx, site.ID, adminID, false)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	assert.Zero(t, refund)
	replay := input
	require.NoError(t, SubmitSubsiteApplication(ctx, &replay, true, 6, platformHost))
	assert.Equal(t, application.ID, replay.ID)
	assert.Equal(t, "revoked", replay.Status)
	require.NotNil(t, replay.Fee)
	assert.Equal(t, "refunded", replay.Fee.Status)
	assert.Positive(t, replay.Fee.RefundedAt)
	require.NoError(t, db.First(&payer, payer.Id).Error)
	assert.Equal(t, 20, payer.Quota)
	assert.Equal(t, 2, payer.UnpaidQuotaBalance)
	require.NoError(t, db.First(&newOwner, newOwner.Id).Error)
	assert.Equal(t, 8, newOwner.Quota)

	next := input
	next.RequestID = new("799878f6-996d-4da9-a58d-75dab4344be2")
	// 原平台域名在冷却期内，拒绝同名新申请，避免再次扣费或遗留待审核申请。
	require.ErrorIs(t, SubmitSubsiteApplication(ctx, &next, true, 9, platformHost), ErrSubsiteAddressReserved)
	var attempts int64
	require.NoError(t, db.Model(&SubsiteApplication{}).Where("user_id = ?", payer.Id).Count(&attempts).Error)
	assert.EqualValues(t, 1, attempts)
	require.NoError(t, db.First(&payer, payer.Id).Error)
	assert.Equal(t, 20, payer.Quota)
	assert.Equal(t, 2, payer.UnpaidQuotaBalance)

	// 冷却结束后，同一账号用相同标识重申，按新申请独立核算资格和费用。
	hostHash := subsiteDomainHostHash(input.Slug + "." + platformHost)
	var cooldown SubsiteDomainCooldown
	require.NoError(t, db.Take(&cooldown, "host_hash = ?", hostHash).Error)
	assert.GreaterOrEqual(t, cooldown.ReuseAfter, minimumReuseAfter)
	require.NoError(t, db.Model(&cooldown).Update("reuse_after", time.Now().Unix()-1).Error)
	require.NoError(t, db.Create(&TopUp{UserId: payer.Id, TradeNo: "removal-exempt-payment", Status: common.TopUpStatusSuccess, VerifiedPaidQuota: 20}).Error)
	require.NoError(t, SubmitSubsiteApplication(ctx, &next, false, 0, platformHost))
	require.Equal(t, "approved", next.Status)
	assert.NotEqual(t, application.ID, next.ID)
	require.NotNil(t, next.Fee)
	assert.Equal(t, "waived", next.Fee.Status)
	var nextSite Subsite
	require.NoError(t, db.Where("owner_id = ?", payer.Id).Take(&nextSite).Error)
	assert.NotEqual(t, site.ID, nextSite.ID)
	refund, err = RemoveSubsite(ctx, nextSite.ID, adminID, false)
	require.NoError(t, err)
	assert.Zero(t, refund)
	require.NoError(t, db.First(&payer, payer.Id).Error)
	assert.Equal(t, 20, payer.Quota)

	direct := Subsite{OwnerID: newOwner.Id, Name: "Direct removal", Slug: "direct-removal"}
	require.NoError(t, CreateSubsite(ctx, &direct, adminID, ""))
	_, err = RemoveSubsite(ctx, direct.ID, adminID, true)
	require.ErrorIs(t, err, ErrSubsiteOpeningNotFound)
	member := createRebateTestUser(t, "removal-member", User{HomeSiteID: direct.ID})
	_, err = RemoveSubsite(ctx, direct.ID, adminID, false)
	require.ErrorIs(t, err, ErrSubsiteRemovalMembers)
	require.NoError(t, db.Model(&member).Update("home_site_id", 0).Error)
	wallet := SubsiteWallet{SiteID: direct.ID, UserID: member.Id, Available: 1}
	require.NoError(t, db.Create(&wallet).Error)
	_, err = RemoveSubsite(ctx, direct.ID, adminID, false)
	require.ErrorIs(t, err, ErrSubsiteRemovalObligations)
	require.NoError(t, db.Model(&wallet).Update("available", 0).Error)
	refund, err = RemoveSubsite(ctx, direct.ID, adminID, false)
	require.NoError(t, err)
	assert.Zero(t, refund)
}

func verifyAutomaticSubsiteApproval(t *testing.T, db *gorm.DB, adminID int, previous SubsiteApplication) {
	t.Helper()
	ctx := context.Background()
	settings, err := GetSubsiteApplicationFeeSettings(ctx)
	require.NoError(t, err)
	settings.AutomaticApproval = new(true)
	require.NoError(t, SaveSubsiteApplicationFeeSettings(ctx, adminID, settings))
	stored, err := FindSubsiteApplication(ctx, previous.UserID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, previous.ID, stored.ID)
	assert.Equal(t, SubsitePending, stored.Status)

	applicant := createRebateTestUser(t, "auto-approve", User{Quota: 20, UnpaidQuotaBalance: 3})
	input := SubsiteApplication{UserID: applicant.Id, Name: "Auto approved", Slug: "auto-approved",
		RequestID: new("59127a3f-be90-4b6e-a8ed-08746e5077d3")}
	application := input
	require.NoError(t, SubmitSubsiteApplication(ctx, &application, true, settings.FeeQuota, "sites.example"))
	assert.Equal(t, "approved", application.Status)
	assert.Zero(t, application.ReviewerID)
	require.NotNil(t, application.Fee)
	assert.Equal(t, "paid", application.Fee.Status)
	replayed := input
	require.NoError(t, SubmitSubsiteApplication(ctx, &replayed, true, settings.FeeQuota, "sites.example"))
	assert.Equal(t, application.ID, replayed.ID)
	assert.Equal(t, "approved", replayed.Status)
	require.NotNil(t, replayed.Fee)
	assert.Equal(t, "paid", replayed.Fee.Status)
	_, err = WithdrawSubsiteApplication(ctx, application.ID, applicant.Id)
	assert.ErrorIs(t, err, ErrSubsiteConflict)
	require.NoError(t, db.First(&applicant, applicant.Id).Error)
	assert.Equal(t, 20-settings.FeeQuota, applicant.Quota)
	assert.Zero(t, applicant.UnpaidQuotaBalance)

	detail, err := GetSubsiteDetail(ctx, 0, applicant.Id)
	require.NoError(t, err)
	require.NotNil(t, detail.Site)
	assert.Equal(t, SubsitePending, detail.Site.Status)
	assert.True(t, detail.Site.MixedRebates)
	require.Len(t, detail.Domains, 1)
	assert.Equal(t, "auto-approved.sites.example", detail.Domains[0].Host)
	assert.Equal(t, SubsitePending, detail.Domains[0].Status)
	assert.Empty(t, detail.Groups)
	var notices []SubsiteNotice
	require.NoError(t, db.Where("recipient_id = ?", applicant.Id).Find(&notices).Error)
	require.Len(t, notices, 1)
	assert.Equal(t, "application_approved", notices[0].Action)
	assert.Equal(t, detail.Site.ID, notices[0].SiteID)
	var approvalAudit SubsiteAudit
	require.NoError(t, db.Where("site_id = ? AND action = ?", detail.Site.ID, "application_approved").Take(&approvalAudit).Error)
	assert.Zero(t, approvalAudit.ActorID)

	blocked := createRebateTestUser(t, "auto-conflict", User{Quota: 20, UnpaidQuotaBalance: 3})
	fallback := SubsiteApplication{UserID: blocked.Id, Name: "Conflicting slug", Slug: application.Slug}
	require.NoError(t, SubmitSubsiteApplication(ctx, &fallback, true, settings.FeeQuota, "sites.example"))
	assert.Equal(t, SubsitePending, fallback.Status)
	require.NotNil(t, fallback.Fee)
	assert.Equal(t, "held", fallback.Fee.Status)
	_, err = ReviewSubsiteApplication(ctx, fallback.ID, adminID, "approved", "", "")
	require.ErrorIs(t, err, ErrSubsiteSlugInUse)
	stored, err = FindSubsiteApplication(ctx, blocked.Id)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, SubsitePending, stored.Status)
	require.NotNil(t, stored.Fee)
	assert.Equal(t, "held", stored.Fee.Status)
	detail, err = GetSubsiteDetail(ctx, 0, blocked.Id)
	require.NoError(t, err)
	assert.Nil(t, detail.Site)
	require.NoError(t, db.First(&blocked, blocked.Id).Error)
	assert.Equal(t, 20-settings.FeeQuota, blocked.Quota)
	assert.Zero(t, blocked.UnpaidQuotaBalance)
	manual, err := ReviewSubsiteApplication(ctx, fallback.ID, adminID, "rejected", "Slug unavailable", "")
	require.NoError(t, err)
	assert.Equal(t, "rejected", manual.Status)
	require.NotNil(t, manual.Fee)
	assert.Equal(t, "refunded", manual.Fee.Status)
	require.NoError(t, db.First(&blocked, blocked.Id).Error)
	assert.Equal(t, 20, blocked.Quota)
	assert.Equal(t, 3, blocked.UnpaidQuotaBalance)
}

func verifySubsiteSupplyIsolation(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := t.Context()
	site := Subsite{OwnerID: 850001, Slug: "supply-a", Name: "A", Status: SubsiteActive}
	other := Subsite{OwnerID: 850002, Slug: "supply-b", Name: "B", Status: SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	require.NoError(t, db.Create(&other).Error)
	group := SubsiteSupplyGroup{Name: "Claude", Description: new("  低延迟文本  "), Platform: "anthropic", BillingMode: "balance_only", Ratio: 2, Enabled: true}
	require.NoError(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, 0, group))
	require.NoError(t, SaveOwnedSubsiteSupplyGroup(ctx, other.ID, other.OwnerID, 0, group))
	_, err := ListOwnedSubsiteSupply(ctx, site.ID, other.OwnerID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	supply, err := ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	require.Len(t, supply.Groups, 1)
	require.Empty(t, supply.Accounts)
	group = supply.Groups[0]
	require.Equal(t, new("低延迟文本"), group.Description)
	differentFunding := group
	differentFunding.BillingMode = "bonus_only"
	require.ErrorIs(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, group.ID, differentFunding), ErrSubsiteSupplyBillingMode)
	member := createRebateTestUser(t, "supply-cap-member", User{HomeSiteID: site.ID})
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: member.Id, OrderNo: "supply-cap-payment",
			Quota: 20, Currency: "CNY", PaidMinor: 2000})
	}))
	billingQuote := commonRelay.SubsiteRequestQuote{GroupID: group.ID, GroupName: "subsite-supply:cap", RetailRatio: group.Ratio, SelfOperated: true}
	require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "supply-cap", 3, 0, 0, billingQuote))
	usage, err := SubsiteUsageForQuote(site.ID, member.Id, 0, "supply-cap", 10, billingQuote)
	require.NoError(t, err)
	require.NoError(t, StageSubsiteSettlement(usage))
	require.NoError(t, SettleSubsiteQuota(usage))
	require.NoError(t, SettleSubsiteQuota(usage))
	wallet, err := GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 17, wallet.Spendable())
	assert.Zero(t, wallet.Held)
	group.Description = nil
	require.NoError(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, group.ID, group))
	group.Version++
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	require.Equal(t, new("低延迟文本"), supply.Groups[0].Description)
	for _, invalid := range []string{"a\tb", strings.Repeat("云", 513)} {
		group.Description = new(invalid)
		require.ErrorIs(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, group.ID, group), ErrSubsiteInvalid)
	}
	group.Description = new("")
	require.NoError(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, group.ID, group))
	group.Version++
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	assert.Equal(t, new(""), supply.Groups[0].Description)
	remote, err := ListOwnedSubsiteSupply(ctx, other.ID, other.OwnerID)
	require.NoError(t, err)
	require.Len(t, remote.Groups, 1)
	account := SubsiteSupplyAccount{Name: "Account", Platform: group.Platform, BaseURL: "https://api.example.com", Enabled: true, GroupIDs: []int{remote.Groups[0].ID}}
	seal := func(int) (string, error) { return "sealed-test-value", nil }
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, 0, account, seal), ErrSubsiteSupplyMembership)
	account.GroupIDs = []int{group.ID}
	failedSeal := func(int) (string, error) { return "", ErrSubsiteConflict }
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, 0, account, failedSeal), ErrSubsiteConflict)
	require.NoError(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, 0, account, seal))
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, 0, account, seal), ErrSubsiteSupplyName)
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	require.Len(t, supply.Accounts, 1)
	account = supply.Accounts[0]
	assert.True(t, account.HasAPIKey)
	assert.Empty(t, account.EncryptedKey)
	assert.Equal(t, []int{group.ID}, account.GroupIDs)
	require.ErrorIs(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, group.ID, group.Version, false), ErrSubsiteSupplyAttached)
	account.BaseURL = "https://other.example.com"
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, account.ID, account, nil), ErrSubsiteSupplyRekey)
	require.NoError(t, SetAdminSubsiteSupplyStatus(ctx, site.ID, 850003, account.ID, account.Version, true, false))
	supply, err = ListAdminSubsiteSupply(ctx, site.ID)
	require.NoError(t, err)
	require.Len(t, supply.Accounts, 1)
	assert.True(t, supply.Accounts[0].AdminDisabled)
	assert.True(t, supply.Accounts[0].Enabled)
	assert.Empty(t, supply.Accounts[0].EncryptedKey)
	account.Version = supply.Accounts[0].Version
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, account.ID, account, seal), ErrSubsiteSupplyDisabled)
	require.Error(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, account.ID, account.Version, true))
	// 从分组端保留受监管账号时，可以新增同站同平台的账号；混入跨站或不同平台的账号则整单回滚。
	createAccount := func(siteID int, name, platform string) SubsiteSupplyAccount {
		row := SubsiteSupplyAccount{SiteID: siteID, Name: name, NameKey: name, Platform: platform, BaseURL: "https://api.example.com",
			Enabled: true, EncryptedKey: "sealed-test-value", HasAPIKey: true, Version: 1}
		require.NoError(t, db.Create(&row).Error)
		return row
	}
	local := createAccount(site.ID, "local", group.Platform)
	foreign := createAccount(other.ID, "foreign", group.Platform)
	differentPlatform := createAccount(site.ID, "different-platform", "openai")
	current := []int{account.ID}
	target := []int{local.ID, account.ID}
	setAccounts := func(previous, next []int) error {
		return SetOwnedSubsiteSupplyGroupAccounts(ctx, site.ID, site.OwnerID, group.ID, group.Version, previous, next)
	}
	require.ErrorIs(t, SetOwnedSubsiteSupplyGroupAccounts(ctx, site.ID, other.OwnerID, group.ID, group.Version, current, target), gorm.ErrRecordNotFound)
	for _, invalidID := range []int{foreign.ID, differentPlatform.ID, local.ID} {
		require.ErrorIs(t, setAccounts(current, []int{account.ID, local.ID, invalidID}), ErrSubsiteSupplyMembership)
	}
	require.ErrorIs(t, setAccounts([]int{}, target), ErrSubsiteConflict)
	require.ErrorIs(t, setAccounts(current, []int{local.ID}), ErrSubsiteSupplyDisabled)
	require.NoError(t, setAccounts(current, target))
	require.ErrorIs(t, setAccounts(target, current), ErrSubsiteConflict)
	group.Version++
	quotes, err := GetSubsiteQuotes(ctx, site.ID, 0)
	require.NoError(t, err)
	groupKey := fmt.Sprintf("subsite-supply:%d", group.ID)
	quote, exists := quotes[groupKey]
	require.True(t, exists)
	assert.Equal(t, group.Name, quote.DisplayName)
	assert.Equal(t, group.Ratio, quote.UserRatio)
	assert.Equal(t, group.Version, quote.Revision)
	assert.False(t, quote.BonusOnly)
	relayAccounts, err := GetSubsiteSupplyRelayAccounts(ctx, site.ID, quote)
	require.NoError(t, err)
	require.Len(t, relayAccounts, 1)
	assert.Equal(t, local.ID, relayAccounts[0].ID)
	relayAccounts, err = GetSubsiteSupplyRelayAccounts(ctx, other.ID, quote)
	require.NoError(t, err)
	assert.Empty(t, relayAccounts)
	require.ErrorIs(t, setAccounts(target, []int{}), ErrSubsiteSupplyDisabled)
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, local.ID, local, nil), ErrSubsiteConflict)
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	require.Len(t, supply.Accounts, 3)
	assert.Equal(t, account.Version, supply.Accounts[0].Version)
	assert.Equal(t, account.ID, supply.Accounts[0].ID)
	assert.Equal(t, []int{group.ID}, supply.Accounts[0].GroupIDs)
	assert.Equal(t, []int{group.ID}, supply.Accounts[1].GroupIDs)
	assert.Equal(t, local.Version+1, supply.Accounts[1].Version)
	assert.Equal(t, group.Version, supply.Groups[0].Version)
	// 账号编辑页先解除了挂载，分组页持有的账号快照随即失效。
	local.Version++
	require.NoError(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, local.ID, local, nil))
	require.ErrorIs(t, setAccounts(target, current), ErrSubsiteConflict)
	require.NoError(t, setAccounts(current, target))
	group.Version++
	require.NoError(t, setAccounts(target, current))
	group.Version++
	require.NoError(t, setAccounts(current, target))
	group.Version++
	require.NoError(t, SetAdminSubsiteSupplyStatus(ctx, site.ID, 850003, group.ID, group.Version, false, false))
	group.Version++
	require.ErrorIs(t, setAccounts(target, current), ErrSubsiteSupplyDisabled)
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	local = supply.Accounts[1]
	assert.Equal(t, []int{group.ID}, local.GroupIDs)
	require.NoError(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, local.ID, local, nil))
	local.Version++
	local.GroupIDs = nil
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, local.ID, local, nil), ErrSubsiteSupplyDisabled)
	require.ErrorIs(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, local.ID, local.Version, true), ErrSubsiteSupplyDisabled)
	require.NoError(t, SetAdminSubsiteSupplyStatus(ctx, site.ID, 850003, group.ID, group.Version, false, true))
	group.Version++
	require.NoError(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, local.ID, local.Version, true))
	require.NoError(t, SetAdminSubsiteSupplyStatus(ctx, site.ID, 850003, account.ID, account.Version, true, true))
	account.Version++
	require.NoError(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, account.ID, account, seal))
	require.ErrorIs(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, account.ID, account.Version, true), ErrSubsiteConflict)
	require.NoError(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, account.ID, account.Version+1, true))
	require.NoError(t, DeleteOwnedSubsiteSupply(ctx, site.ID, site.OwnerID, group.ID, group.Version, false))

	group = SubsiteSupplyGroup{Name: "DeepSeek", Platform: "43", BillingMode: "balance_only", Ratio: 1, Enabled: true}
	for _, invalid := range []string{"1", "14", "24", "043", "+43", "6", "21", "61", "999"} {
		invalidGroup := group
		invalidGroup.Platform = invalid
		require.ErrorIs(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, 0, invalidGroup), ErrSubsiteInvalid, invalid)
	}
	require.NoError(t, SaveOwnedSubsiteSupplyGroup(ctx, site.ID, site.OwnerID, 0, group))
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	require.Len(t, supply.Groups, 1)
	group = supply.Groups[0]
	assert.Equal(t, "43", group.Platform)
	account = SubsiteSupplyAccount{Name: "DeepSeek", Platform: "openai", BaseURL: "https://api.example.com", Enabled: true, GroupIDs: []int{group.ID}}
	require.ErrorIs(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, 0, account, seal), ErrSubsiteSupplyMembership)
	account.Platform = group.Platform
	require.NoError(t, SaveOwnedSubsiteSupplyAccount(ctx, site.ID, site.OwnerID, 0, account, seal))
	supply, err = ListOwnedSubsiteSupply(ctx, site.ID, site.OwnerID)
	require.NoError(t, err)
	require.NotEmpty(t, supply.Accounts)
	account = supply.Accounts[len(supply.Accounts)-1]
	assert.Equal(t, "43", account.Platform)
	assert.Equal(t, []int{group.ID}, account.GroupIDs)
}

func verifySubsiteGroupMetrics(t *testing.T, db *gorm.DB) {
	t.Helper()
	group := []string{"default"}
	for range 2 {
		require.NoError(t, AddGroupCacheStat(&GroupCacheStat{SiteID: 42, GroupName: group[0], MinuteTs: 60, InputTokens: 20, CacheReadTokens: 5}))
	}
	mainCache, err := GetGroupCacheTotals(0, group, 60)
	require.NoError(t, err)
	require.Equal(t, []GroupCacheTotal{{GroupName: group[0], InputTokens: 120, CacheReadTokens: 100}}, mainCache)
	subsiteCache, err := GetGroupCacheTotals(42, group, 60)
	require.NoError(t, err)
	require.Equal(t, []GroupCacheTotal{{GroupName: group[0], InputTokens: 40, CacheReadTokens: 10}}, subsiteCache)
	for _, metric := range []PerfMetric{
		{Group: group[0], BucketTs: 3600, ModelName: "main", RequestCount: 15},
		{SiteID: 42, Group: group[0], BucketTs: 3600, ModelName: "subsite", RequestCount: 2},
	} {
		require.NoError(t, db.Create(&metric).Error)
	}
	buckets, err := GetPerfMetricGroupBuckets(42, group, 3600, 3600)
	require.NoError(t, err)
	require.Len(t, buckets, 1)
	assert.EqualValues(t, 2, buckets[0].RequestCount)
	models, err := GetPerfMetricGroupModels(42, group, 3600, 3600)
	require.NoError(t, err)
	require.Equal(t, []PerfMetricGroupModel{{GroupName: group[0], ModelName: "subsite", RequestCount: 2}}, models)
}

func verifySubsiteWalletHoldRecovery(t *testing.T, db *gorm.DB) {
	t.Helper()
	owner := createRebateTestUser(t, "hold-review-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "Hold review", Slug: "hold-review", Status: SubsiteActive, SettlementDays: 7, CommissionBPS: 10000}
	require.NoError(t, db.Create(&site).Error)
	member := createRebateTestUser(t, "hold-review-member", User{HomeSiteID: site.ID})
	ctx := t.Context()
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: member.Id, OrderNo: "hold-review-payment",
			Quota: 60, Currency: "CNY", PaidMinor: 6000})
	}))
	quote := commonRelay.SubsiteRequestQuote{GroupID: 18, GroupName: "default", Revision: 4, RetailRatio: 2, FloorRatio: 1, ProcurementRate: new(0.8)}
	for _, ref := range []string{"review-release", "review-charge", "review-known", "review-task"} {
		require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, ref, 10, 0, 0, quote))
	}
	var release, charge SubsiteWalletHold
	require.NoError(t, db.Where("reference = ?", "review-release").Take(&release).Error)
	require.NoError(t, db.Where("reference = ?", "review-charge").Take(&charge).Error)
	assert.ErrorIs(t, ResolveSubsiteWalletHold(ctx, site.ID, release.ID, owner.Id, "release", nil, "未扣费凭证"), ErrSubsiteFinanceConflict)
	task := Task{SiteID: site.ID, UserId: member.Id, TaskID: "review-task-id", Status: TaskStatusQueued,
		PrivateData: TaskPrivateData{BillingSource: SubsiteWalletBillingSource, BillingContext: &TaskBillingContext{SubsiteReference: "review-task"}}}
	require.NoError(t, task.InsertWithContext(ctx))
	taskCharge, err := SubsiteUsageForQuote(site.ID, member.Id, 0, "review-task", 3, quote)
	require.NoError(t, err)
	assert.ErrorIs(t, ReleaseSubsiteQuota(site.ID, member.Id, "review-task"), ErrSubsiteFinanceConflict)
	assert.ErrorIs(t, ResizeSubsiteQuota(site.ID, member.Id, "review-task", 0), ErrSubsiteFinanceConflict)
	assert.ErrorIs(t, SettleSubsiteQuota(taskCharge), ErrSubsiteFinanceConflict)
	assert.ErrorIs(t, StageSubsiteSettlement(taskCharge), ErrSubsiteFinanceConflict)
	assert.ErrorIs(t, ReleaseSubsiteTaskQuota(site.ID, member.Id, "review-task", task.ID+1), ErrSubsiteFinanceConflict)
	known, err := SubsiteUsageForQuote(site.ID, member.Id, 0, "review-known", 3, quote)
	require.NoError(t, err)
	require.NoError(t, StageSubsiteSettlement(known))
	known.TaskID = task.ID
	require.NoError(t, StageSubsiteSettlement(known))
	then := common.GetTimestamp() - subsiteHoldLeaseSeconds - 60
	require.NoError(t, db.Model(&SubsiteWalletHold{}).Where("site_id = ?", site.ID).Updates(map[string]any{"lease_until": then, "created_at": then}).Error)

	renewed, err := RenewSubsiteHoldLease(ctx, site.ID, member.Id, "review-task")
	require.NoError(t, err)
	assert.False(t, renewed)
	var candidates []SubsiteWalletHold
	require.NoError(t, SubsiteHoldReviewQuery(db, site.ID, common.GetTimestamp()).Order("id ASC").Find(&candidates).Error)
	items, err := FormatSubsiteHoldReviews(db, candidates, common.GetTimestamp())
	require.NoError(t, err)
	require.Len(t, items, 3)
	assert.True(t, items[0].CanReview)
	assert.True(t, items[1].CanSettle)
	assert.True(t, items[2].KnownResult)
	assert.False(t, items[2].CanReview)
	assert.ErrorIs(t, ResolveSubsiteWalletHold(ctx, site.ID, items[2].ID, owner.Id, "release", nil, "冲突凭证"), ErrSubsiteFinanceConflict)
	require.NoError(t, RetrySubsiteSettlements(ctx))
	assert.ErrorIs(t, ResolveSubsiteWalletHold(ctx, site.ID+10000, release.ID, owner.Id, "release", nil, "未扣费凭证"), gorm.ErrRecordNotFound)
	for range 2 {
		require.NoError(t, ResolveSubsiteWalletHold(ctx, site.ID, release.ID, owner.Id, "release", nil, "未扣费凭证"))
		require.NoError(t, ResolveSubsiteWalletHold(ctx, site.ID, charge.ID, owner.Id, "settle", new(6), "上游结算单"))
	}
	assert.ErrorIs(t, ResolveSubsiteWalletHold(ctx, site.ID, charge.ID, owner.Id, "release", nil, "冲突凭证"), ErrSubsiteFinanceConflict)
	require.NoError(t, db.First(&charge, charge.ID).Error)
	assert.Equal(t, "settled", charge.Status)
	assert.Equal(t, 6, charge.Quota)
	assert.EqualValues(t, 4, charge.QuoteRevision)
	assert.Equal(t, "上游结算单", charge.ReviewEvidence)
	wallet, err := GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 41, wallet.Available)
	assert.Equal(t, 10, wallet.Held)
	for range 2 {
		require.NoError(t, ReleaseSubsiteTaskQuota(site.ID, member.Id, "review-task", task.ID))
	}
	wallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 51, wallet.Available)
	assert.Zero(t, wallet.Held)
	var auditCount int64
	require.NoError(t, db.Model(&SubsiteAudit{}).Where("site_id = ? AND action IN ?", site.ID, []string{"wallet_hold_settle", "wallet_hold_release"}).Count(&auditCount).Error)
	assert.EqualValues(t, 2, auditCount)

	require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "review-shortfall", 20, 0, 0, quote))
	shortfall, err := SubsiteUsageForQuote(site.ID, member.Id, 0, "review-shortfall", 55, quote)
	require.NoError(t, err)
	shortfall.TrackUsage = true
	require.ErrorIs(t, SettleOrStageSubsiteQuota(shortfall), ErrSubsiteInsufficientQuota)
	var held SubsiteWalletHold
	require.NoError(t, db.Where("reference = ?", shortfall.Reference).Take(&held).Error)
	assert.Equal(t, 20, held.Quota)
	assert.NotEmpty(t, held.PendingSettlement)
	for range 2 {
		require.NoError(t, ResolveSubsiteWalletHold(ctx, site.ID, held.ID, owner.Id, "waive", nil, "补差减免凭证"))
	}
	var finalHold SubsiteWalletHold
	require.NoError(t, db.Take(&finalHold, held.ID).Error)
	assert.Equal(t, "settled", finalHold.Status)
	assert.Equal(t, 20, finalHold.Quota)
	assert.Equal(t, shortfall.ProcurementUnits, finalHold.ProcurementUnits)
	assert.Equal(t, shortfall.FloorUnits, finalHold.FloorUnits)
	var billed User
	require.NoError(t, db.Select("used_quota", "request_count", "paid_quota_consumed").Take(&billed, member.Id).Error)
	assert.Equal(t, 20, billed.UsedQuota)
	assert.Equal(t, 1, billed.RequestCount)
	assert.Zero(t, billed.PaidQuotaConsumed)
	wallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 31, wallet.Available)
	assert.Zero(t, wallet.Held)
}

func verifySubsiteTeamSettlement(t *testing.T, db *gorm.DB, siteID int) {
	t.Helper()
	ctx := context.Background()
	first := createRebateTestUser(t, "team-owner", User{HomeSiteID: siteID})
	second := createRebateTestUser(t, "team-admin", User{HomeSiteID: siteID})
	member := createRebateTestUser(t, "team-member", User{HomeSiteID: siteID})
	outsider := createRebateTestUser(t, "team-outsider", User{})
	team, err := CreateSubsiteTeam(ctx, siteID, first.Id, "Team")
	require.NoError(t, err)
	require.Error(t, MutateSubsiteTeamMembership(ctx, siteID, team.ID, first.Id, outsider.Id, 20, "member", "admin"))
	require.NoError(t, MutateSubsiteTeamMembership(ctx, siteID, team.ID, first.Id, second.Id, 20, "member", "admin"))
	require.Error(t, FundSubsiteTeam(ctx, siteID, team.ID, second.Id, 10, "team-before-join"))
	require.NoError(t, MutateSubsiteTeamMembership(ctx, siteID, team.ID, second.Id, second.Id, 0, "join", ""))
	require.NoError(t, MutateSubsiteTeamMembership(ctx, siteID, team.ID, first.Id, member.Id, 20, "member", "member"))
	page := &common.PageInfo{Page: 1, PageSize: 10}
	_, _, err = ListSubsiteTeamUsage(ctx, siteID, member.Id, team.ID, page)
	require.ErrorIs(t, err, ErrSubsiteConflict)
	require.NoError(t, MutateSubsiteTeamMembership(ctx, siteID, team.ID, member.Id, member.Id, 0, "join", ""))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		for _, input := range []SubsiteTopUpCredit{
			{SiteID: siteID, UserID: first.Id, Quota: 10, OrderNo: "team-pay-first", PaidMinor: 1000, Currency: "CNY", NetUnits: 10_000_000, ClearedAt: common.GetTimestamp()},
			{SiteID: siteID, UserID: second.Id, Quota: 10, OrderNo: "team-pay-second", PaidMinor: 1000, Currency: "CNY", NetUnits: 10_000_000, ClearedAt: common.GetTimestamp()},
		} {
			if err := CreditSubsiteTopUpTx(tx, input); err != nil {
				return err
			}
		}
		return nil
	}))
	for range 2 {
		require.NoError(t, FundSubsiteTeam(ctx, siteID, team.ID, first.Id, 8, "team-first"))
	}
	require.NoError(t, FundSubsiteTeam(ctx, siteID, team.ID, second.Id, 5, "team-second"))
	var teamBatch SubsiteRechargeBatch
	require.NoError(t, db.Where("site_id = ? AND user_id = ? AND source = ?", siteID, -team.ID, "payment").Take(&teamBatch).Error)
	assert.ErrorIs(t, MarkSubsiteRechargeCleared(siteID, first.Id, teamBatch.OrderNo, teamBatch.NetUnits, teamBatch.ClearedAt), gorm.ErrRecordNotFound)
	token := &Token{UserId: second.Id, SiteID: siteID, TeamID: team.ID, Key: "team-matrix-test-key", RemainQuota: 20, Status: common.TokenStatusEnabled}
	require.NoError(t, token.Insert())
	for range 2 {
		require.NoError(t, ReserveSubsiteQuota(siteID, second.Id, "team-use", 8, team.ID, token.Id))
	}
	require.ErrorIs(t, CloseSubsiteTeam(ctx, siteID, team.ID, first.Id, false), ErrSubsiteFinanceConflict)
	input := SubsiteUsageSettlement{SiteID: siteID, UserID: second.Id, Reference: "team-use", Quota: 12, TokenID: token.Id}
	require.NoError(t, StageSubsiteSettlement(input))
	require.ErrorIs(t, ReleaseSubsiteQuota(siteID, second.Id, "team-use"), ErrSubsiteFinanceConflict)
	for range 2 {
		require.NoError(t, SettleSubsiteQuota(input))
	}
	require.NoError(t, db.First(token, token.Id).Error)
	assert.Equal(t, 8, token.RemainQuota)
	assert.Equal(t, 12, token.UsedQuota)
	correction := SubsiteUsageCorrection{Reference: "team-use", Evidence: "team-correction-proof", RemainingQuota: 6}
	for range 2 {
		require.NoError(t, CorrectSubsiteUsage(ctx, siteID, outsider.Id, correction))
	}
	detail, err := GetSubsiteTeamDetail(ctx, siteID, second.Id, team.ID)
	require.NoError(t, err)
	assert.Equal(t, 7, detail.Available)
	assert.EqualValues(t, 6, detail.Used)
	rows, total, err := ListSubsiteTeamUsage(ctx, siteID, first.Id, team.ID, page)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, second.Id, rows[0].UserID)
	assert.Equal(t, 6, rows[0].Quota)
	rows, total, err = ListSubsiteTeamUsage(ctx, siteID, member.Id, team.ID, page)
	require.NoError(t, err)
	assert.Empty(t, rows)
	assert.Zero(t, total)
	_, _, err = ListSubsiteTeamUsage(ctx, siteID, outsider.Id, team.ID, page)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, _, err = ListSubsiteTeamUsage(ctx, siteID+1, first.Id, team.ID, page)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, db.First(token, token.Id).Error)
	assert.Equal(t, 14, token.RemainQuota)
	assert.Equal(t, 6, token.UsedQuota)
	require.NoError(t, MutateSubsiteTeamMembership(ctx, siteID, team.ID, first.Id, second.Id, 0, "transfer", ""))
	require.Error(t, CloseSubsiteTeam(ctx, siteID, team.ID, first.Id, false))
	require.NoError(t, CloseSubsiteTeam(ctx, siteID, team.ID, second.Id, false))
	require.Error(t, ActiveSubsiteTeamMember(ctx, siteID, second.Id, team.ID))
	wallet, err := GetSubsiteWallet(siteID, first.Id)
	require.NoError(t, err)
	assert.Equal(t, 4, wallet.Available)
	wallet, err = GetSubsiteWallet(siteID, second.Id)
	require.NoError(t, err)
	assert.Equal(t, 10, wallet.Available)
}

func verifySubsiteOverview(t *testing.T, db *gorm.DB) {
	t.Helper()
	owner := createRebateTestUser(t, "overview-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "Overview", Slug: "overview", Status: SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	user := createRebateTestUser(t, "overview-user", User{HomeSiteID: site.ID})
	now := common.GetTimestamp()
	require.NoError(t, db.Create(&TopUp{
		UserId: user.Id, SiteID: site.ID, TradeNo: "overview-recharge", PaidMinor: 150, CompleteTime: now, Status: common.TopUpStatusSuccess,
	}).Error)
	require.NoError(t, db.Create(&[]SubsiteRechargeBatch{
		{SiteID: site.ID, UserID: user.Id, OrderNo: "overview-recharge", Source: "payment"},
		{SiteID: site.ID, UserID: user.Id, OrderNo: "overview-gift", Source: "gift"},
		{SiteID: site.ID, UserID: user.Id, OrderNo: "overview-cleared", Source: "payment", ClearedAt: now},
	}).Error)
	require.NoError(t, db.Create(&[]SubsitePaymentDispute{
		{SiteID: site.ID, Reference: "overview-disputed", Status: "open"},
		{SiteID: site.ID, Reference: "overview-released", Status: "cleared"},
	}).Error)
	require.NoError(t, db.Create(&[]SubsiteWalletHold{
		{SiteID: site.ID, UserID: user.Id, Reference: "overview-held", Status: "held", Quota: 4, PendingSettlement: "{}"},
		{SiteID: site.ID, UserID: user.Id, Reference: "overview-new", Status: "held", Quota: 8},
	}).Error)
	settled := SubsiteWalletHold{SiteID: site.ID, UserID: user.Id, Reference: "overview-billed", Status: "settled", Quota: 12, FinishedAt: now}
	require.NoError(t, db.Create(&settled).Error)
	require.NoError(t, db.Create(&SubsiteUsageCorrection{SiteID: site.ID, HoldID: settled.ID, RemainingQuota: 9}).Error)
	require.NoError(t, db.Create(&Log{SiteID: site.ID, UserId: user.Id, Type: LogTypeConsume, CreatedAt: now, PromptTokens: 20, CompletionTokens: 30}).Error)

	overview, err := GetOwnedSubsiteOverview(t.Context(), site.ID, owner.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 1, overview.UnsettledRecharges)
	assert.EqualValues(t, 1, overview.OpenPaymentDisputes)
	assert.EqualValues(t, 4, overview.PendingReconciliationQuota)
	assert.EqualValues(t, 150, overview.Last7Days.RechargeMinor)
	assert.EqualValues(t, 1, overview.Last7Days.Requests)
	assert.EqualValues(t, 9, overview.Last7Days.ChargedQuota)
	assert.EqualValues(t, 50, overview.Last7Days.Tokens)
}

func verifySubsiteSubscriptionIsolation(t *testing.T, db *gorm.DB, site Subsite, member User) {
	t.Helper()
	ctx := context.Background()
	plan := SubscriptionPlan{Title: "Subsite test", PriceAmount: 12.5, Currency: "USD", Enabled: true,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1, TotalAmount: 10, MaxPurchasePerUser: 1}
	require.NoError(t, db.Create(&plan).Error)
	offers, err := ListSubsiteSubscriptionPlans(ctx, site.ID)
	require.NoError(t, err)
	assert.Empty(t, offers)
	order := SubscriptionOrder{UserId: member.Id, SiteID: site.ID, PlanId: plan.Id, TradeNo: "subsite-subscription", Status: common.TopUpStatusPending,
		PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Gateway: "default", EpayMerchantID: "site-merchant"}
	require.ErrorIs(t, InsertSubsiteSubscriptionOrder(ctx, &order), gorm.ErrRecordNotFound)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return ReplaceSubsiteSubscriptionOffers(tx, &site, []SubsiteSubscriptionOffer{{PlanID: plan.Id, PriceMinor: 1260}})
	}))
	offers, err = ListSubsiteSubscriptionPlans(ctx, site.ID)
	require.NoError(t, err)
	require.Len(t, offers, 1)
	assert.Equal(t, "CNY", offers[0].Currency)
	assert.Equal(t, 12.6, offers[0].PriceAmount)
	assert.False(t, *offers[0].AllowBalancePay)
	require.NoError(t, InsertSubsiteSubscriptionOrder(ctx, &order))
	duplicate := order
	duplicate.Id, duplicate.TradeNo = 0, "subsite-subscription-second"
	require.Error(t, InsertSubsiteSubscriptionOrder(ctx, &duplicate))
	require.ErrorIs(t, CompleteEpaySubscriptionOrder(order.TradeNo, "", "12.50", order.Gateway, order.PaymentMethod, order.EpayMerchantID), ErrEpayCallbackMismatch)
	require.ErrorIs(t, CompleteEpaySubscriptionOrder(order.TradeNo, "", "12.60", order.Gateway, order.PaymentMethod, "other"), ErrEpayCallbackMismatch)
	require.NoError(t, db.Model(&plan).Update("total_amount", 200).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return ReplaceSubsiteSubscriptionOffers(tx, &site, []SubsiteSubscriptionOffer{})
	}))
	for range 2 {
		require.NoError(t, CompleteEpaySubscriptionOrder(order.TradeNo, "", "12.60", order.Gateway, order.PaymentMethod, order.EpayMerchantID))
	}
	require.Nil(t, GetTopUpByTradeNo(order.TradeNo))
	mainSubscriptions, err := GetUserSubscriptionSummariesForSite(ctx, member.Id, 0)
	require.NoError(t, err)
	assert.Empty(t, mainSubscriptions)
	siteSubscriptions, err := GetUserSubscriptionSummariesForSite(ctx, member.Id, site.ID)
	require.NoError(t, err)
	require.Len(t, siteSubscriptions, 1)
	assert.EqualValues(t, 10, siteSubscriptions[0].Subscription.AmountTotal)
	_, err = PreConsumeUserSubscriptionForSite("subsite-subscription-first-use", member.Id, 0, 6)
	require.Error(t, err)
	reservation, err := PreConsumeUserSubscriptionForSite("subsite-subscription-first-use", member.Id, site.ID, 6)
	require.NoError(t, err)
	_, err = PreConsumeUserSubscriptionForSite("subsite-subscription-first-use", member.Id, 0, 6)
	require.Error(t, err)
	_, err = PreConsumeUserSubscriptionForSite("subsite-subscription-second-use", member.Id, site.ID, 5)
	require.Error(t, err)
	newReservation, err := ResizeSubsiteSubscriptionPreConsume("subsite-subscription-first-use", reservation.UserSubscriptionId, site.ID, member.Id, 8)
	require.NoError(t, err)
	assert.EqualValues(t, 8, newReservation.AmountUsedAfter)
	require.NoError(t, RefundSubscriptionPreConsume("subsite-subscription-first-use"))
	siteSubscriptions, err = GetUserSubscriptionSummariesForSite(ctx, member.Id, site.ID)
	require.NoError(t, err)
	assert.Zero(t, siteSubscriptions[0].Subscription.AmountUsed)
	pending, err := PreConsumeUserSubscriptionForSite("subsite-subscription-pending-use", member.Id, site.ID, 8)
	require.NoError(t, err)
	otherHold, err := PreConsumeUserSubscriptionForSite("subsite-subscription-competing-use", member.Id, site.ID, 2)
	require.NoError(t, err)
	require.Equal(t, pending.UserSubscriptionId, otherHold.UserSubscriptionId)
	require.ErrorIs(t, SettleSubsiteSubscriptionPreConsume("subsite-subscription-pending-use", pending.UserSubscriptionId, site.ID, member.Id, 10), ErrSubsiteInsufficientQuota)
	var pendingRecord SubscriptionPreConsumeRecord
	require.NoError(t, SubsitePendingSubscriptionSettlements(db, site.ID).Take(&pendingRecord).Error)
	assert.EqualValues(t, 10, pendingRecord.FinalQuota)
	assert.ErrorIs(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, pendingRecord.Id, "retry", "reconciled"), ErrSubsiteFinanceConflict)
	require.NoError(t, RefundSubscriptionPreConsume("subsite-subscription-competing-use"))
	for range 2 {
		require.NoError(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, pendingRecord.Id, "retry", "reconciled"))
	}
	assert.ErrorIs(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, pendingRecord.Id, "waive", "changed"), ErrSubsiteFinanceConflict)
	require.NoError(t, SettleSubsiteSubscriptionPreConsume("subsite-subscription-pending-use", pending.UserSubscriptionId, site.ID, member.Id, 10))
	var remaining int64
	require.NoError(t, SubsitePendingSubscriptionSettlements(db, site.ID).Count(&remaining).Error)
	assert.Zero(t, remaining)
	var used int64
	require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", pending.UserSubscriptionId).Pluck("amount_used", &used).Error)
	assert.EqualValues(t, 10, used)

	require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", pending.UserSubscriptionId).Update("amount_used", 0).Error)
	token := Token{UserId: member.Id, SiteID: site.ID, Key: "subscription-matrix-test-key", RemainQuota: 8, Status: common.TokenStatusEnabled}
	require.NoError(t, db.Create(&token).Error)
	channel := Channel{Name: "subscription-usage"}
	require.NoError(t, db.Create(&channel).Error)
	for _, test := range []struct {
		action string
		limit  int
		charge int
	}{
		{action: "direct", limit: 6, charge: 6},
		{action: "retry", limit: 4, charge: 6},
		{action: "waive", limit: 4, charge: 4},
	} {
		ref := "subscription-sync-" + test.action
		require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", pending.UserSubscriptionId).Update("amount_used", 0).Error)
		require.NoError(t, db.Model(&token).Update("remain_quota", test.limit).Error)
		var before User
		require.NoError(t, db.First(&before, member.Id).Error)
		require.NoError(t, db.First(&channel, channel.Id).Error)
		channelBefore := channel.UsedQuota
		hold, err := PreConsumeUserSubscriptionWithToken(ref, member.Id, site.ID, token.Id, 4)
		require.NoError(t, err)
		usage := &SubsiteSubscriptionUsage{ChannelID: channel.Id}
		_, settleErr := SettleSubsiteSubscriptionWithToken(ref, hold.UserSubscriptionId, site.ID, member.Id, token.Id, 6, usage)
		if test.action == "direct" {
			require.NoError(t, settleErr)
		} else {
			require.ErrorIs(t, settleErr, ErrSubsiteInsufficientQuota)
			var waiting User
			require.NoError(t, db.First(&waiting, member.Id).Error)
			assert.Equal(t, before.UsedQuota, waiting.UsedQuota)
			assert.Equal(t, before.RequestCount, waiting.RequestCount)
			var record SubscriptionPreConsumeRecord
			require.NoError(t, db.Where("request_id = ?", ref).Take(&record).Error)
			if test.action == "retry" {
				require.NoError(t, db.Model(&token).Update("remain_quota", 2).Error)
			}
			for range 2 {
				require.NoError(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, record.Id, test.action, "usage-verified"))
			}
			var resolution SubsiteSubscriptionSettlementResolution
			require.NoError(t, db.First(&resolution, record.Id).Error)
			assert.Equal(t, member.Id, resolution.UserID)
			assert.EqualValues(t, 6, resolution.ExpectedQuota)
			assert.EqualValues(t, test.charge, resolution.ActualQuota)
		}
		_, err = SettleSubsiteSubscriptionWithToken(ref, hold.UserSubscriptionId, site.ID, member.Id, token.Id, 6, usage)
		require.NoError(t, err)
		var after User
		require.NoError(t, db.First(&after, member.Id).Error)
		assert.Equal(t, before.UsedQuota+test.charge, after.UsedQuota)
		assert.Equal(t, before.RequestCount+1, after.RequestCount)
		require.NoError(t, db.First(&channel, channel.Id).Error)
		assert.Equal(t, channelBefore+int64(test.charge), channel.UsedQuota)
	}
	require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", pending.UserSubscriptionId).Update("amount_used", 0).Error)
	require.NoError(t, db.Model(&token).Updates(map[string]any{"remain_quota": 8, "used_quota": 0}).Error)
	const taskReference = "subsite-subscription-task"
	_, err = PreConsumeUserSubscriptionWithToken(taskReference, member.Id, site.ID, token.Id, 9)
	require.ErrorIs(t, err, ErrSubsiteTokenQuota)
	reservation, err = PreConsumeUserSubscriptionWithToken(taskReference, member.Id, site.ID, token.Id, 8)
	require.NoError(t, err)
	var taskRecord SubscriptionPreConsumeRecord
	require.NoError(t, db.Where("request_id = ?", taskReference).Take(&taskRecord).Error)
	task := Task{TaskID: "subscription-task", SiteID: site.ID, UserId: member.Id, ChannelId: channel.Id, Status: TaskStatusSuccess, Quota: 10,
		SubsiteSettlementPending: true, PrivateData: TaskPrivateData{TokenId: token.Id, BillingContext: &TaskBillingContext{SubsiteReference: taskReference}}}
	require.NoError(t, task.InsertWithContext(ctx))
	closed, err := task.CompleteSubsiteTaskSettlement(ctx, task.Quota, reservation.UserSubscriptionId, nil)
	require.ErrorIs(t, err, ErrSubsiteInsufficientQuota)
	assert.False(t, closed)
	assert.False(t, task.ResultRetrievable())
	require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", reservation.UserSubscriptionId).Pluck("amount_used", &used).Error)
	assert.EqualValues(t, 8, used)
	assert.ErrorIs(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, taskRecord.Id, "retry", "no-token-quota"), ErrSubsiteFinanceConflict)
	require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", reservation.UserSubscriptionId).
		Updates(map[string]any{"last_reset_time": taskRecord.CycleStartedAt + 1, "amount_used": 3}).Error)
	require.NoError(t, db.Model(&token).Update("remain_quota", 20).Error)
	assert.ErrorIs(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, taskRecord.Id, "retry", "cycle-closed"), ErrSubsiteFinanceConflict)
	require.NoError(t, ResolveSubsiteSubscriptionSettlement(ctx, site.ID, site.OwnerID, taskRecord.Id, "waive", "cycle-closed"))
	require.NoError(t, db.Model(&taskRecord).UpdateColumn("updated_at", GetDBTimestamp()-8*24*3600).Error)
	_, err = CleanupSubscriptionPreConsumeRecords(7 * 24 * 3600)
	require.NoError(t, err)
	require.NoError(t, db.First(&taskRecord, taskRecord.Id).Error)
	var beforeTaskUsage User
	require.NoError(t, db.First(&beforeTaskUsage, member.Id).Error)
	closed, err = task.CompleteSubsiteTaskSettlement(ctx, task.Quota, reservation.UserSubscriptionId, nil)
	require.NoError(t, err)
	assert.True(t, closed)
	assert.True(t, task.ResultRetrievable())
	assert.Equal(t, 8, task.Quota)
	closed, err = task.CompleteSubsiteTaskSettlement(ctx, task.Quota, reservation.UserSubscriptionId, nil)
	require.NoError(t, err)
	assert.False(t, closed)
	var afterTaskUsage User
	require.NoError(t, db.First(&afterTaskUsage, member.Id).Error)
	assert.Equal(t, beforeTaskUsage.UsedQuota+8, afterTaskUsage.UsedQuota)
	assert.Equal(t, beforeTaskUsage.RequestCount+1, afterTaskUsage.RequestCount)
	var taskLog Log
	require.NoError(t, db.Where("site_id = ? AND user_id = ? AND other LIKE ?", site.ID, member.Id, "%subscription-task%").Take(&taskLog).Error)
	assert.Equal(t, 8, taskLog.Quota)
	assert.Contains(t, taskLog.Other, `"subsite_waived_quota":2`)
	require.NoError(t, db.First(&token, token.Id).Error)
	assert.Equal(t, 20, token.RemainQuota)
	assert.Equal(t, 8, token.UsedQuota)
	require.NoError(t, db.Model(&UserSubscription{}).Where("id = ?", reservation.UserSubscriptionId).Pluck("amount_used", &used).Error)
	assert.EqualValues(t, 3, used)
	_, err = CleanupSubscriptionPreConsumeRecords(7 * 24 * 3600)
	require.NoError(t, err)
	assert.ErrorIs(t, db.First(&taskRecord, taskRecord.Id).Error, gorm.ErrRecordNotFound)
	var taskResolution SubsiteSubscriptionSettlementResolution
	require.NoError(t, db.First(&taskResolution, taskRecord.Id).Error)
	assert.EqualValues(t, 10, taskResolution.ExpectedQuota)
	assert.EqualValues(t, 8, taskResolution.ActualQuota)

	closureSite := Subsite{OwnerID: member.Id, Name: "Closing", Slug: "closing-subscription", Status: SubsiteActive}
	require.NoError(t, db.Create(&closureSite).Error)
	closureMember := createRebateTestUser(t, "closure-subscription-member", User{HomeSiteID: closureSite.ID})
	plan.MaxPurchasePerUser = 0
	require.NoError(t, db.Model(&plan).Update("max_purchase_per_user", 0).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return ReplaceSubsiteSubscriptionOffers(tx, &closureSite, []SubsiteSubscriptionOffer{{PlanID: plan.Id, PriceMinor: 1260}})
	}))
	paid := SubscriptionOrder{UserId: closureMember.Id, SiteID: closureSite.ID, PlanId: plan.Id, TradeNo: "closing-subscription", Status: common.TopUpStatusPending,
		PaymentMethod: "alipay", PaymentProvider: PaymentProviderEpay, Gateway: "default", EpayMerchantID: "site-merchant"}
	require.NoError(t, InsertSubsiteSubscriptionOrder(ctx, &paid))
	late := paid
	late.Id, late.TradeNo = 0, "closing-subscription-late"
	require.NoError(t, InsertSubsiteSubscriptionOrder(ctx, &late))
	require.NoError(t, CompleteEpaySubscriptionOrder(paid.TradeNo, "", "12.60", paid.Gateway, paid.PaymentMethod, paid.EpayMerchantID))
	require.NoError(t, db.Model(&SubscriptionOrder{}).Where("id = ?", paid.Id).Pluck("subscription_id", &paid.SubscriptionID).Error)
	_, err = PreConsumeUserSubscriptionForSite("closing-subscription-in-flight", closureMember.Id, closureSite.ID, 2)
	require.NoError(t, err)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		if err := CloseSubsiteSubscriptionSalesTx(tx, closureSite.ID); err != nil {
			return err
		}
		return tx.Model(&closureSite).Update("status", SubsiteClosed).Error
	}))
	require.NoError(t, CompleteEpaySubscriptionOrder(late.TradeNo, "", "12.60", late.Gateway, late.PaymentMethod, late.EpayMerchantID))
	paidOrder, lateOrder := GetSubscriptionOrderByTradeNo(paid.TradeNo), GetSubscriptionOrderByTradeNo(late.TradeNo)
	require.NotNil(t, paidOrder)
	require.NotNil(t, lateOrder)
	assert.Equal(t, "review", paidOrder.ClosureRefund)
	assert.Equal(t, "review", lateOrder.ClosureRefund)
	assert.Zero(t, lateOrder.SubscriptionID)
	_, err = PreConsumeUserSubscriptionForSite("closed-subscription-after-close", closureMember.Id, closureSite.ID, 2)
	require.ErrorIs(t, err, ErrSubsiteConflict)
	require.ErrorIs(t, StartSubsiteSubscriptionRefund(ctx, closureSite.ID, paid.Id, site.OwnerID, 600, 0), ErrSubsiteFinanceConflict)
	require.NoError(t, SettleSubsiteSubscriptionPreConsume("closing-subscription-in-flight", paid.SubscriptionID, closureSite.ID, closureMember.Id, 1))
	require.Error(t, ConfirmSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1260, 0, "external-refund-1"))
	require.NoError(t, StartSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1260, 0))
	require.Error(t, StartSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1260, 0))
	require.Error(t, ConfirmSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1259, 0, "external-refund-1"))
	for range 2 {
		require.NoError(t, FailSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 0, "not-sent-1"))
	}
	lateOrder = GetSubscriptionOrderByTradeNo(late.TradeNo)
	require.NotNil(t, lateOrder)
	assert.Equal(t, "review", lateOrder.ClosureRefund)
	assert.Zero(t, lateOrder.ClosureRefundMinor)
	assert.Equal(t, 1, lateOrder.ClosureRefundVersion)
	var refundFailureAudits []SubsiteAudit
	require.NoError(t, db.Where("site_id = ? AND subject_id = ? AND action = ?", closureSite.ID, late.Id, "subscription_refund_failed").Find(&refundFailureAudits).Error)
	require.Len(t, refundFailureAudits, 1)
	assert.Equal(t, "not-sent-1", refundFailureAudits[0].PaymentEvidence)
	require.ErrorIs(t, StartSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1259, 0), ErrSubsiteFinanceConflict)
	require.NoError(t, StartSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1259, 1))
	require.ErrorIs(t, FailSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 0, "not-sent-1"), ErrSubsiteFinanceConflict)
	require.ErrorIs(t, FailSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1, "not-sent-1"), ErrSubsiteFinanceConflict)
	require.ErrorIs(t, ConfirmSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1259, 0, "external-refund-1"), ErrSubsiteFinanceConflict)
	for range 2 {
		require.NoError(t, ConfirmSubsiteSubscriptionRefund(ctx, closureSite.ID, late.Id, site.OwnerID, 1259, 1, "external-refund-1"))
	}
	require.NoError(t, StartSubsiteSubscriptionRefund(ctx, closureSite.ID, paid.Id, site.OwnerID, 600, 0))
	require.Error(t, ConfirmSubsiteSubscriptionRefund(ctx, closureSite.ID, paid.Id, site.OwnerID, 600, 0, "external-refund-1"))
	require.NoError(t, ConfirmSubsiteSubscriptionRefund(ctx, closureSite.ID, paid.Id, site.OwnerID, 600, 0, "external-refund-2"))
}

func verifySubsiteMixRebates(t *testing.T, db *gorm.DB, user User) {
	t.Helper()
	t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
	setAffiliateRebateSettings(t, 10, 0, 0)
	oldGroups := common.AffiliateRebateGroups
	t.Cleanup(func() { common.AffiliateRebateGroups = oldGroups })
	common.AffiliateRebateGroups = "default"
	ctx := context.Background()
	owner := createRebateTestUser(t, "mix-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "Mix", Slug: "mix-rebate", Status: SubsiteActive, MixedRebates: true, CommissionBPS: 10000}
	require.NoError(t, db.Create(&site).Error)
	inviter := createRebateTestUser(t, "mix-inviter", User{HomeSiteID: site.ID})
	require.NoError(t, db.Model(&inviter).Update("aff_code", "mix-local-code").Error)
	_, err := GetUserIdByAffCodeForSite("mix-local-code", user.HomeSiteID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	id, err := GetUserIdByAffCodeForSite("mix-local-code", site.ID)
	require.NoError(t, err)
	assert.Equal(t, inviter.Id, id)
	invitee := createRebateTestUser(t, "mix-invitee", User{HomeSiteID: site.ID, InviterId: inviter.Id})
	require.NoError(t, SaveSubsiteRewardPolicy(site.ID, owner.Id, SubsiteRewardPolicy{ConsumeRebateDailyLimit: 3, ConsumeRebateTotalLimit: 3}))
	settings, err := GetOwnedSubsiteReferralSettings(ctx, site.ID, owner.Id)
	require.NoError(t, err)
	assert.True(t, settings.Enabled)
	assert.Nil(t, settings.RateBPS)
	assert.Equal(t, 1000, settings.BaseRateBPS)
	assert.Equal(t, 10000, settings.MaxRateBPS)
	require.ErrorIs(t, UpdateOwnedSubsiteReferral(ctx, site.ID, user.Id, inviter.Id, SubsiteReferralUpdate{RateBPS: new(4000), Version: settings.Version}), gorm.ErrRecordNotFound)
	require.ErrorIs(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, user.Id, SubsiteReferralUpdate{RateBPS: new(4000), Version: settings.Version}), gorm.ErrRecordNotFound)
	require.ErrorIs(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, inviter.Id, SubsiteReferralUpdate{RateBPS: new(10001), Version: settings.Version}), ErrSubsiteInvalidFinance)
	require.NoError(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, 0, SubsiteReferralUpdate{Enabled: new(true), RateBPS: new(1000), Version: settings.Version}))
	require.ErrorIs(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, inviter.Id, SubsiteReferralUpdate{RateBPS: new(4000), Version: settings.Version}), ErrSubsiteConflict)
	settings, err = GetOwnedSubsiteReferralSettings(ctx, site.ID, owner.Id)
	require.NoError(t, err)
	require.NoError(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, inviter.Id, SubsiteReferralUpdate{RateBPS: new(4000), Version: settings.Version}))
	benefits, err := GetSubsiteReferralSummary(ctx, &site, inviter.Id, true)
	require.NoError(t, err)
	assert.Equal(t, 4000, benefits.EffectiveRateBPS)
	assert.Equal(t, "mix-local-code", benefits.InviteCode)
	assert.EqualValues(t, 1, benefits.Invitees)
	_, err = GetSubsiteReferralSummary(ctx, &site, user.Id, true)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: invitee.Id, Quota: 20,
			OrderNo: "mix-paid", Currency: "CNY", PaidMinor: 2000, NetUnits: 20 * SubsiteMoneyScale, ClearedAt: common.GetTimestamp()})
	}))
	for _, reference := range []string{"mix-rebate-first", "mix-rebate-budget-spent"} {
		require.NoError(t, ReserveSubsiteQuota(site.ID, invitee.Id, reference, 10, 0, 0))
		// 模拟升级前已预扣、待结算的请求，验证它仍沿用旧分润账目。
		require.NoError(t, db.Model(&SubsiteWalletHold{}).Where("site_id = ? AND reference = ?", site.ID, reference).
			Update("rebate_platform_funded", false).Error)
		settlement := SubsiteUsageSettlement{SiteID: site.ID, UserID: invitee.Id, Quota: 10, Reference: reference, GroupName: "default",
			FloorUnits: 2 * SubsiteMoneyScale, ProcurementUnits: 3 * SubsiteMoneyScale, CommissionEligible: true}
		require.NoError(t, SettleSubsiteQuota(settlement))
		require.NoError(t, SettleSubsiteQuota(settlement))
	}
	before, err := GetSubsiteWallet(site.ID, inviter.Id)
	require.NoError(t, err)
	assert.Zero(t, before.Available)
	firstPage := &common.PageInfo{Page: 1, PageSize: 1}
	require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, firstPage))
	require.Equal(t, 2, firstPage.Total)
	pending := firstPage.Items.([]SubsiteReferralRecord)
	require.Len(t, pending, 1)
	assert.Equal(t, "pending", pending[0].Status)
	assert.Equal(t, 4, pending[0].ProposedQuota)
	assert.Zero(t, pending[0].FinishedAt)
	require.NoError(t, db.Model(&SubsiteCommissionEntry{}).Where("site_id = ? AND hold_id = ?", site.ID, pending[0].ID).Update("frozen_at", common.GetTimestamp()).Error)
	require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, firstPage))
	assert.Equal(t, "frozen", firstPage.Items.([]SubsiteReferralRecord)[0].Status)
	require.NoError(t, db.Model(&SubsiteCommissionEntry{}).Where("site_id = ? AND hold_id = ?", site.ID, pending[0].ID).Update("frozen_at", 0).Error)
	require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, invitee.Id, firstPage))
	assert.Empty(t, firstPage.Items)
	require.ErrorIs(t, ListMySubsiteReferralRecords(ctx, site.ID, user.Id, firstPage), gorm.ErrRecordNotFound)
	require.ErrorIs(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, &common.PageInfo{Page: 1, PageSize: -1}), ErrSubsiteInvalid)
	for range 2 {
		summary, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
		require.NoError(t, err)
		assert.EqualValues(t, 11*SubsiteMoneyScale, summary.AvailableUnits)
	}
	after, err := GetSubsiteWallet(site.ID, inviter.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 3, after.Available)
	var ledger []SubsiteInvitationRebate
	require.NoError(t, db.Where("site_id = ?", site.ID).Order("hold_id ASC").Find(&ledger).Error)
	require.Len(t, ledger, 2)
	assert.Equal(t, 3, ledger[0].GrantQuota)
	assert.Zero(t, ledger[1].GrantQuota)
	assert.Equal(t, 4, ledger[0].ProposedQuota)
	settings, err = GetOwnedSubsiteReferralSettings(ctx, site.ID, owner.Id)
	require.NoError(t, err)
	require.NoError(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, 0, SubsiteReferralUpdate{Enabled: new(false), Version: settings.Version}))
	benefits, err = GetSubsiteReferralSummary(ctx, &site, inviter.Id, true)
	require.NoError(t, err)
	assert.False(t, benefits.Enabled)
	assert.Empty(t, benefits.InviteCode)
	assert.EqualValues(t, 3, benefits.CreditedQuota)
	require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, firstPage))
	assert.Equal(t, "ungranted", firstPage.Items.([]SubsiteReferralRecord)[0].Status)
	secondPage := &common.PageInfo{Page: 2, PageSize: 1}
	require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, secondPage))
	credited := secondPage.Items.([]SubsiteReferralRecord)
	require.Len(t, credited, 1)
	assert.Equal(t, "credited", credited[0].Status)
	assert.Equal(t, 3, credited[0].CreditedQuota)
	assert.Positive(t, credited[0].FinishedAt)
	team, err := CreateSubsiteTeam(ctx, site.ID, inviter.Id, "Rebate funding")
	require.NoError(t, err)
	require.NoError(t, FundSubsiteTeam(ctx, site.ID, team.ID, inviter.Id, 2, "mix-rebate-team-fund"))
	require.NoError(t, ReserveSubsiteQuota(site.ID, inviter.Id, "mix-rebate-team-used", 1, team.ID, 0))
	require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{SiteID: site.ID, UserID: inviter.Id, Reference: "mix-rebate-team-used", Quota: 1}))
	correct := SubsiteUsageCorrection{Reference: "mix-rebate-first", Evidence: "mix-full-rebate-reversal"}
	for range 2 {
		require.NoError(t, CorrectSubsiteUsage(ctx, site.ID, owner.Id, correct))
	}
	var correction SubsiteUsageCorrection
	require.NoError(t, db.Where("reference = ?", correct.Reference).Take(&correction).Error)
	assert.EqualValues(t, 4*SubsiteMoneyScale, correction.ReversedUnits)
	assert.EqualValues(t, 2*SubsiteMoneyScale, correction.RebateRecoveredUnits)
	assert.EqualValues(t, SubsiteMoneyScale, correction.RebateLossUnits)
	require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, secondPage))
	reversed := secondPage.Items.([]SubsiteReferralRecord)
	require.Len(t, reversed, 1)
	assert.Equal(t, "reversed", reversed[0].Status)
	assert.Equal(t, 3, reversed[0].ReversedQuota)
	assert.Zero(t, reversed[0].CreditedQuota)
	personal, err := GetSubsiteWallet(site.ID, inviter.Id)
	require.NoError(t, err)
	assert.Zero(t, personal.Available)
	teamWallet, err := GetSubsiteTeamWallet(site.ID, inviter.Id, team.ID)
	require.NoError(t, err)
	assert.Zero(t, teamWallet.Available)
	require.NoError(t, CloseSubsiteTeam(ctx, site.ID, team.ID, inviter.Id, false))
	summary, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 7*SubsiteMoneyScale, summary.AvailableUnits)
}

func verifySubsitePlatformRebates(t *testing.T, db *gorm.DB) {
	t.Helper()
	t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
	oldGroups := common.AffiliateRebateGroups
	t.Cleanup(func() { common.AffiliateRebateGroups = oldGroups })
	common.AffiliateRebateGroups = "default"
	for scenarioIndex, scenario := range []struct {
		name            string
		rate            *int
		totalBudget     int
		ownerQuota      int
		unpaidQuota     int
		confirmedUnits  int64
		spentUnits      int64
		grantQuota      int
		platformDebit   int
		commissionDebit int64
		expectFallback  bool
		verifyRefund    bool
	}{
		{name: "inherits the main rate without a budget or procurement multiplier", grantQuota: 100},
		{name: "a lower site rate is fully platform funded", rate: new(800), grantQuota: 80},
		{name: "an optional total budget still limits grants", rate: new(1000), totalBudget: 60, grantQuota: 60},
		{name: "uses commission first and restores both sources on refund", rate: new(1100), ownerQuota: 7, unpaidQuota: 1,
			confirmedUnits: 4 * SubsiteMoneyScale, grantQuota: 110, platformDebit: 6, commissionDebit: 4 * SubsiteMoneyScale, verifyRefund: true},
		{name: "insufficient available funds fall back without a partial debit", rate: new(1100), ownerQuota: 5, unpaidQuota: 1,
			confirmedUnits: 4 * SubsiteMoneyScale, grantQuota: 100, expectFallback: true},
		{name: "existing commission debt prevents spending the platform balance", rate: new(1100), ownerQuota: 100,
			confirmedUnits: 2 * SubsiteMoneyScale, spentUnits: 3 * SubsiteMoneyScale, grantQuota: 100, expectFallback: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctx := t.Context()
			setAffiliateRebateSettings(t, 10, 0, 0)
			const paidQuota = 1000
			owner := createRebateTestUser(t, fmt.Sprintf("rebate-fund-owner-%d", scenarioIndex), User{
				Quota: scenario.ownerQuota, UnpaidQuotaBalance: scenario.unpaidQuota,
			})
			site := Subsite{OwnerID: owner.Id, Name: "Platform rebate", Slug: fmt.Sprintf("rebate-fund-%d", owner.Id),
				Status: SubsiteActive, MixedRebates: true, CommissionBPS: 10000}
			require.NoError(t, db.Create(&site).Error)
			suffix := fmt.Sprint(site.ID)
			inviter := createRebateTestUser(t, "rebate-inviter-"+suffix, User{HomeSiteID: site.ID})
			if scenario.totalBudget > 0 {
				require.NoError(t, SaveSubsiteRewardPolicy(site.ID, owner.Id, SubsiteRewardPolicy{
					ConsumeRebateTotalLimit: scenario.totalBudget,
				}))
			}
			var inviterID int
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
				locked, err := LockSubsite(tx, site.ID)
				if err != nil {
					return err
				}
				inviterID, err = resolveSubsiteInviterTx(tx, locked, inviter.AffCode)
				return err
			}))
			require.Equal(t, inviter.Id, inviterID)
			invitee := createRebateTestUser(t, "rebate-invitee-"+suffix, User{HomeSiteID: site.ID, InviterId: inviterID})
			settings, err := GetOwnedSubsiteReferralSettings(ctx, site.ID, owner.Id)
			require.NoError(t, err)
			assert.True(t, settings.Authorized)
			assert.True(t, settings.Enabled)
			assert.Equal(t, 1000, settings.BaseRateBPS)
			if scenario.totalBudget == 0 {
				assert.Zero(t, settings.Version)
			}
			if scenario.rate != nil {
				update := SubsiteReferralUpdate{
					Enabled: new(true), RateBPS: scenario.rate, Version: settings.Version,
				}
				require.NoError(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, 0, update))
				require.ErrorIs(t, UpdateOwnedSubsiteReferral(ctx, site.ID, owner.Id, 0, update), ErrSubsiteConflict)
			}
			if scenario.confirmedUnits > 0 {
				require.NoError(t, db.Create(&SubsiteCommissionEntry{
					SiteID: site.ID, OwnerID: owner.Id, HoldID: -int64(site.ID), Reference: "previous-margin-" + suffix,
					GrossUnits: scenario.confirmedUnits, ConfirmedUnits: scenario.confirmedUnits,
					SpentUnits: scenario.spentUnits, ConfirmedAt: common.GetTimestamp(),
				}).Error)
			}
			payment := SubsiteTopUpCredit{SiteID: site.ID, UserID: invitee.Id, Quota: paidQuota,
				OrderNo: "rebate-fund-payment-" + suffix, Currency: "CNY", PaidMinor: 10000}
			if scenario.rate != nil {
				payment.NetUnits = paidQuota * SubsiteMoneyScale
				payment.ClearedAt = common.GetTimestamp()
			}
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
				if err := CreditSubsiteTopUpTx(tx, payment); err != nil {
					return err
				}
				return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: inviter.Id, Quota: 2000,
					OrderNo: "rebate-inviter-payment-" + suffix, Currency: "CNY", PaidMinor: 20000,
					NetUnits: 2000 * SubsiteMoneyScale, ClearedAt: common.GetTimestamp()})
			}))
			inviterUsage := "rebate-fund-inviter-use-" + suffix
			require.NoError(t, ReserveSubsiteQuota(site.ID, inviter.Id, inviterUsage, 2000, 0, 0))
			require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{
				SiteID: site.ID, UserID: inviter.Id, Reference: inviterUsage, Quota: 2000, GroupName: "default",
			}))
			reference := "rebate-fund-use-" + suffix
			require.NoError(t, ReserveSubsiteQuota(site.ID, invitee.Id, reference, paidQuota, 0, 0))
			if scenario.rate == nil {
				// 已预扣的请求沿用当时的 10%，后续邀请返利读取主站更新后的 12%。
				common.AffiliateRebatePercent = 12
				benefits, err := GetSubsiteReferralSummary(ctx, &site, inviter.Id, true)
				require.NoError(t, err)
				assert.Equal(t, 1200, benefits.EffectiveRateBPS)
			}
			usage := SubsiteUsageSettlement{
				SiteID: site.ID, UserID: invitee.Id, Reference: reference, Quota: paidQuota, GroupName: "default",
				FloorUnits: paidQuota * SubsiteMoneyScale,
			}
			if scenario.rate != nil {
				usage.ProcurementUnits = paidQuota * SubsiteMoneyScale
				usage.CommissionEligible = true
			}
			require.NoError(t, SettleSubsiteQuota(usage))
			if payment.ClearedAt == 0 {
				_, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
				require.NoError(t, err)
				wallet, err := GetSubsiteWallet(site.ID, inviter.Id)
				require.NoError(t, err)
				assert.Zero(t, wallet.Available)
				require.NoError(t, MarkSubsiteRechargeCleared(site.ID, owner.Id, payment.OrderNo, paidQuota*SubsiteMoneyScale, common.GetTimestamp()))
			}
			for range 2 {
				summary, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
				require.NoError(t, err)
				assert.Equal(t, max(0, scenario.confirmedUnits-scenario.spentUnits-scenario.commissionDebit), summary.AvailableUnits)
				assert.Equal(t, max(0, scenario.spentUnits-scenario.confirmedUnits), summary.DebtUnits)
			}
			wallet, err := GetSubsiteWallet(site.ID, inviter.Id)
			require.NoError(t, err)
			assert.Equal(t, scenario.grantQuota, wallet.Available)
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, scenario.ownerQuota-scenario.platformDebit, owner.Quota)
			assert.Equal(t, scenario.unpaidQuota, owner.UnpaidQuotaBalance)
			var fallbacks int64
			require.NoError(t, db.Model(&SubsiteAudit{}).
				Where("site_id = ? AND action = ?", site.ID, "referral_subsidy_fallback").Count(&fallbacks).Error)
			if scenario.expectFallback {
				assert.EqualValues(t, 1, fallbacks)
			} else {
				assert.Zero(t, fallbacks)
			}
			if scenario.rate == nil {
				require.NoError(t, CorrectSubsiteUsage(ctx, site.ID, owner.Id, SubsiteUsageCorrection{
					Reference: reference, Evidence: "partial-platform-rebate-reversal", RemainingQuota: paidQuota / 2,
				}))
				wallet, err := GetSubsiteWallet(site.ID, inviter.Id)
				require.NoError(t, err)
				assert.Equal(t, scenario.grantQuota/2, wallet.Available)
			}
			if !scenario.verifyRefund {
				return
			}
			correction := SubsiteUsageCorrection{Reference: reference, Evidence: "partial-rebate-reversal", RemainingQuota: paidQuota / 2,
				FloorUnits: paidQuota / 2 * SubsiteMoneyScale, ProcurementUnits: paidQuota / 2 * SubsiteMoneyScale}
			for range 2 {
				require.NoError(t, CorrectSubsiteUsage(ctx, site.ID, owner.Id, correction))
			}
			wallet, err = GetSubsiteWallet(site.ID, inviter.Id)
			require.NoError(t, err)
			assert.Equal(t, 55, wallet.Available)
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, 4, owner.Quota)
			assert.Equal(t, scenario.unpaidQuota, owner.UnpaidQuotaBalance)
			summary, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.EqualValues(t, 2*SubsiteMoneyScale, summary.AvailableUnits)

			require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, owner.Id, payment.OrderNo, "rebate-paid-dispute", "bank notified"))
			var dispute SubsitePaymentDispute
			require.NoError(t, db.Where("site_id = ?", site.ID).Take(&dispute).Error)
			require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, owner.Id, dispute.ID, "loss confirmed", payment.PaidMinor))
			for range 2 {
				require.NoError(t, ApplySubsitePaymentDispute(ctx, site.ID, owner.Id, dispute.ID, "settlement loss", payment.NetUnits))
			}
			wallet, err = GetSubsiteWallet(site.ID, inviter.Id)
			require.NoError(t, err)
			assert.Zero(t, wallet.Available)
			require.NoError(t, db.First(&owner, owner.Id).Error)
			assert.Equal(t, scenario.ownerQuota, owner.Quota)
			summary, err = GetSubsiteCommissionSummary(site.ID, owner.Id)
			require.NoError(t, err)
			assert.EqualValues(t, scenario.confirmedUnits, summary.AvailableUnits)
		})
	}
}

func verifySubsiteRebateEligibility(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := t.Context()
	t.Setenv("SUBSITE_COMMERCE_ENABLED", "true")
	setAffiliateRebateSettings(t, 10, 150, 200)
	oldGroups := common.AffiliateRebateGroups
	t.Cleanup(func() { common.AffiliateRebateGroups = oldGroups })
	common.AffiliateRebateGroups = ""

	owner := createRebateTestUser(t, "referral-eligibility-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "Referral eligibility", Slug: "referral-eligibility",
		Status: SubsiteActive, MixedRebates: true, CommissionBPS: 10000}
	require.NoError(t, db.Create(&site).Error)
	inviter := createRebateTestUser(t, "referral-eligibility-inviter", User{HomeSiteID: site.ID})
	invitee := createRebateTestUser(t, "referral-eligibility-invitee", User{HomeSiteID: site.ID, InviterId: inviter.Id})
	require.NoError(t, SaveSubsiteRewardPolicy(site.ID, owner.Id, SubsiteRewardPolicy{
		ConsumeRebateDailyLimit: 100, ConsumeRebateTotalLimit: 200,
	}))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return creditSubsiteNonPaymentWalletTx(tx, site.ID, inviter.Id, 100, "checkin", "eligibility-gift")
	}))
	for _, user := range []User{inviter, invitee} {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: user.Id, Quota: 1000,
				OrderNo: user.Username + "-paid", Currency: "CNY", PaidMinor: 10000,
				NetUnits: 1000 * SubsiteMoneyScale, ClearedAt: common.GetTimestamp()})
		}))
	}
	consume := func(userID int, reference, group string, quota int) {
		t.Helper()
		require.NoError(t, ReserveSubsiteQuota(site.ID, userID, reference, quota, 0, 0))
		require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{
			SiteID: site.ID, UserID: userID, Reference: reference, Quota: quota, GroupName: group,
			CommissionEligible: userID == invitee.Id,
		}))
	}
	reverseTo := func(reference string, quota int) {
		t.Helper()
		require.NoError(t, CorrectSubsiteUsage(ctx, site.ID, owner.Id, SubsiteUsageCorrection{
			Reference: reference, Evidence: "eligibility-correction", RemainingQuota: quota,
		}))
	}
	reconcile := func() {
		t.Helper()
		// 使延后的发放任务到期，覆盖后台重试入口。
		require.NoError(t, db.Model(&SubsiteInvitationRebate{}).
			Where("site_id = ? AND finished_at = 0 AND eligibility_check_at > 0", site.ID).
			Update("eligibility_check_at", common.GetTimestamp()).Error)
		require.NoError(t, ReconcileDueSubsiteCommissions(ctx))
	}
	status := func(credited, pending int64, records int) {
		t.Helper()
		summary, err := GetSubsiteReferralSummary(ctx, &site, inviter.Id, true)
		require.NoError(t, err)
		assert.Equal(t, credited, summary.CreditedQuota)
		assert.Equal(t, pending, summary.PendingQuota)
		page := &common.PageInfo{Page: 1, PageSize: 10}
		require.NoError(t, ListMySubsiteReferralRecords(ctx, site.ID, inviter.Id, page))
		assert.Equal(t, records, page.Total)
	}

	consume(invitee.Id, "eligibility-unconfigured-group", "default", 40)
	status(0, 0, 0)
	common.AffiliateRebateGroups = "default"
	consume(inviter.Id, "eligibility-gift-use", "default", 100)
	consume(inviter.Id, "eligibility-inviter-qualified", "default", 100)
	consume(inviter.Id, "eligibility-inviter-excluded", "excluded", 100)
	consume(invitee.Id, "eligibility-first-qualified", "default", 100)
	summary, err := GetSubsiteCommissionSummary(site.ID, owner.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 140*SubsiteMoneyScale, summary.AvailableUnits)
	status(0, 10, 1)

	// 仅通过排除组补齐被邀请人的累计门槛，邀请人的赠金和已退消费仍不算入累计值。
	reverseTo("eligibility-inviter-excluded", 50)
	consume(invitee.Id, "eligibility-invitee-excluded", "excluded", 10)
	reconcile()
	status(0, 10, 1)

	// 旧消费仍满足累计门槛，近七日实付不足时继续等待。
	require.NoError(t, db.Model(&SubsiteWalletHold{}).Where("site_id = ? AND reference IN ?", site.ID,
		[]string{"eligibility-inviter-qualified", "eligibility-inviter-excluded"}).
		Update("finished_at", time.Now().AddDate(0, 0, -8).Unix()).Error)
	consume(inviter.Id, "eligibility-inviter-topup-excluded", "excluded", 50)
	reconcile()
	status(0, 10, 1)
	// 排除组实付也能补齐近七日额度。
	consume(inviter.Id, "eligibility-inviter-topup-recent", "excluded", 50)
	reconcile()
	status(10, 0, 1)

	// 第二笔必须扣除近七日已发的额度，补足后重试也只入账一次。
	consume(invitee.Id, "eligibility-second-qualified", "default", 100)
	reconcile()
	status(10, 10, 2)
	consume(inviter.Id, "eligibility-inviter-second-qualified", "default", 100)
	reconcile()
	reconcile()
	status(20, 0, 2)
	summaryData, err := GetSubsiteReferralSummary(ctx, &site, inviter.Id, true)
	require.NoError(t, err)
	assert.Equal(t, 350, summaryData.OwnPaidQuota)
	assert.Zero(t, summaryData.WeeklyRebateAvailableQuota)
	wallet, err := GetSubsiteWallet(site.ID, inviter.Id)
	require.NoError(t, err)
	assert.Equal(t, 20, wallet.Available)
}

func verifySubsitePaymentDisputes(t *testing.T, db *gorm.DB, configVersion string) {
	t.Helper()
	ctx := context.Background()
	ownerID := createRebateTestUser(t, "dispute-owner", User{}).Id
	site := Subsite{OwnerID: ownerID, Name: "Dispute", Slug: "dispute", Status: SubsiteActive, CommissionBPS: 10000, WithdrawalsEnabled: true}
	require.NoError(t, db.Create(&site).Error)
	member := createRebateTestUser(t, "dispute-member", User{HomeSiteID: site.ID})
	for _, trade := range []struct {
		order string
		quota int
	}{{"dispute-order-a", 5}, {"dispute-order-b", 10}} {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: member.Id, Quota: trade.quota,
				OrderNo: trade.order, Currency: "CNY", PaidMinor: int64(trade.quota) * 100, NetUnits: int64(trade.quota) * SubsiteMoneyScale,
				ClearedAt: common.GetTimestamp()})
		}))
	}
	require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "dispute-usage", 10, 0, 0))
	require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{SiteID: site.ID, UserID: member.Id, Reference: "dispute-usage",
		Quota: 10, FloorUnits: SubsiteMoneyScale, ProcurementUnits: 2 * SubsiteMoneyScale, CommissionEligible: true}))
	summary, err := GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.EqualValues(t, 8*SubsiteMoneyScale, summary.AvailableUnits)
	require.NoError(t, TransferSubsiteCommissionToPlatform(site.ID, ownerID, "commission-before-dispute", 4*SubsiteMoneyScale))
	withdrawal, err := CreateSubsiteWithdrawal(site.ID, ownerID, AffiliateWithdrawalRequest{Amount: "1.5", Address: "account", Network: "ethereum",
		RequestID: "disputed-withdrawal", ConfigVersion: configVersion})
	require.NoError(t, err)
	withdrawal, err = ActOnSubsiteWithdrawal(site.ID, withdrawal.ID, ownerID, true, AffiliateWithdrawalAction{
		Action: "approve", RequestID: "dispute-approved", ExpectedVersion: withdrawal.Version})
	require.NoError(t, err)
	queuedRefund, err := ReserveSubsiteRefund(site.ID, member.Id, "dispute-order-b", "refund-before-dispute", 2)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "dispute-order-a", "dispute-a", "review"))
	}
	assert.ErrorIs(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "dispute-order-b", "dispute-a", "review"), ErrSubsiteFinanceConflict)
	require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "dispute-order-b", "dispute-b", "review"))
	require.ErrorIs(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "dispute-order-b", "dispute-b-overlap", "review"), ErrSubsiteFinanceConflict)
	frozenWallet, err := GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 3, frozenWallet.Disputed)
	assert.Equal(t, 2, frozenWallet.Held)
	assert.Zero(t, frozenWallet.Spendable())
	assert.ErrorIs(t, ReserveSubsiteQuota(site.ID, member.Id, "dispute-blocked", 1, 0, 0), ErrSubsiteInsufficientQuota)
	_, err = ReserveSubsiteRefund(site.ID, member.Id, "dispute-order-b", "refund-during-dispute", 1)
	assert.ErrorIs(t, err, ErrSubsiteFinanceConflict)
	assert.ErrorIs(t, StartSubsiteRefund(site.ID, member.Id, ownerID, queuedRefund.Reference), ErrSubsiteFinanceConflict)
	var disputes []SubsitePaymentDispute
	require.NoError(t, db.Where("site_id = ?", site.ID).Order("id ASC").Find(&disputes).Error)
	require.Len(t, disputes, 2)
	require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, disputes[0].ID, "cleared", 0))
	assert.ErrorIs(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, disputes[1].ID, "loss-too-large", 1001), ErrSubsiteInvalidFinance)
	for range 2 {
		require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, disputes[1].ID, "partial-loss", 25))
	}
	start := AffiliateWithdrawalAction{Action: "start", RequestID: "dispute-start", ExpectedVersion: withdrawal.Version}
	_, err = ActOnSubsiteWithdrawal(site.ID, withdrawal.ID, ownerID, true, start)
	assert.ErrorIs(t, err, ErrSubsiteFinanceConflict)
	summary, err = GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.Zero(t, summary.AvailableUnits)
	assert.EqualValues(t, 3*SubsiteMoneyScale, summary.FrozenUnits)
	require.NoError(t, db.First(&disputes[1], disputes[1].ID).Error)
	assert.Equal(t, "loss_review", disputes[1].Status)
	assert.EqualValues(t, 25, disputes[1].LossMinor)
	assert.ErrorIs(t, ApplySubsitePaymentDispute(ctx, site.ID, ownerID, disputes[1].ID, "settlement-delta", 10*SubsiteMoneyScale), ErrSubsiteFinanceConflict)
	require.NoError(t, db.First(queuedRefund, queuedRefund.ID).Error)
	assert.Equal(t, "queued", queuedRefund.Status)
	_, err = ActOnSubsiteWithdrawal(site.ID, withdrawal.ID, ownerID, true, AffiliateWithdrawalAction{
		Action: "reject", RequestID: "dispute-reject", Reason: "loss confirmed", ExpectedVersion: withdrawal.Version})
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, ApplySubsitePaymentDispute(ctx, site.ID, ownerID, disputes[1].ID, "settlement-delta", 5*SubsiteMoneyScale))
	}
	var correction SubsiteDisputeCorrection
	require.NoError(t, db.Where("dispute_id = ?", disputes[1].ID).Take(&correction).Error)
	assert.EqualValues(t, 5*SubsiteMoneyScale/2, correction.ReversedUnits)

	require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "dispute-order-b", "dispute-b-cleared", "review"))
	var clearedDispute SubsitePaymentDispute
	require.NoError(t, db.Where("reference = ?", "dispute-b-cleared").Take(&clearedDispute).Error)
	require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, clearedDispute.ID, "no additional loss", 0))
	frozenWallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 5, frozenWallet.Disputed)

	require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "dispute-order-b", "dispute-b-second", "review"))
	var secondDispute SubsitePaymentDispute
	require.NoError(t, db.Where("reference = ?", "dispute-b-second").Take(&secondDispute).Error)
	require.ErrorIs(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, secondDispute.ID, "partial-loss", 25), ErrSubsiteFinanceConflict)
	require.ErrorIs(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, secondDispute.ID, "cumulative gross too high", 976), ErrSubsiteInvalidFinance)
	require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, secondDispute.ID, "equal-sized partial loss", 25))
	require.ErrorIs(t, ApplySubsitePaymentDispute(ctx, site.ID, ownerID, secondDispute.ID, "cumulative net too high", 5*SubsiteMoneyScale+1), ErrSubsiteFinanceConflict)
	for range 2 {
		require.NoError(t, ApplySubsitePaymentDispute(ctx, site.ID, ownerID, secondDispute.ID, "settlement-delta", 5*SubsiteMoneyScale))
	}
	var secondCorrection SubsiteDisputeCorrection
	require.NoError(t, db.Where("dispute_id = ?", secondDispute.ID).Take(&secondCorrection).Error)
	assert.EqualValues(t, 5*SubsiteMoneyScale/2, secondCorrection.ReversedUnits)
	require.NoError(t, db.First(&secondDispute, secondDispute.ID).Error)
	assert.EqualValues(t, 5*SubsiteMoneyScale, secondDispute.NetLossUnits)
	var disputedBatch SubsiteRechargeBatch
	require.NoError(t, db.First(&disputedBatch, secondDispute.BatchID).Error)
	assert.EqualValues(t, 10*SubsiteMoneyScale, disputedBatch.NetLossUnits)

	require.NoError(t, db.First(queuedRefund, queuedRefund.ID).Error)
	assert.Equal(t, "failed", queuedRefund.Status)
	assert.Equal(t, "payment_dispute:dispute-b", queuedRefund.Evidence)
	frozenWallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 5, frozenWallet.Disputed)
	assert.Zero(t, frozenWallet.Held)
	assert.Zero(t, frozenWallet.Spendable())
	summary, err = GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.Zero(t, summary.AvailableUnits)
	assert.EqualValues(t, SubsiteMoneyScale, summary.DebtUnits)
	assert.EqualValues(t, 4*SubsiteMoneyScale, summary.TransferredUnits)
	assert.Zero(t, summary.FrozenUnits)
	assert.ErrorIs(t, ReserveSubsiteQuota(site.ID, member.Id, "dispute-unfunded", 1, 0, 0), ErrSubsiteInsufficientQuota)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: member.Id, Quota: 4,
			OrderNo: "post-dispute-order", Currency: "CNY", PaidMinor: 400, NetUnits: 4 * SubsiteMoneyScale, ClearedAt: common.GetTimestamp()})
	}))
	require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "post-dispute-usage", 4, 0, 0))
	require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{SiteID: site.ID, UserID: member.Id, Reference: "post-dispute-usage", Quota: 4,
		FloorUnits: SubsiteMoneyScale, ProcurementUnits: 2 * SubsiteMoneyScale, CommissionEligible: true}))
	summary, err = GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.EqualValues(t, SubsiteMoneyScale, summary.AvailableUnits)
	assert.Zero(t, summary.DebtUnits)
	assert.ErrorIs(t, TransferSubsiteCommissionToPlatform(site.ID, ownerID, "over-debt-adjusted-balance", 2*SubsiteMoneyScale), ErrSubsiteInsufficientQuota)
	require.NoError(t, TransferSubsiteCommissionToPlatform(site.ID, ownerID, "after-debt-adjustment", SubsiteMoneyScale))

	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: member.Id, Quota: 4,
			OrderNo: "processing-dispute-order", Currency: "CNY", PaidMinor: 400, NetUnits: 4 * SubsiteMoneyScale, ClearedAt: common.GetTimestamp()})
	}))
	processingRefund, err := ReserveSubsiteRefund(site.ID, member.Id, "processing-dispute-order", "processing-dispute-refund", 2)
	require.NoError(t, err)
	require.NoError(t, StartSubsiteRefund(site.ID, member.Id, ownerID, processingRefund.Reference))
	require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "processing-dispute-order", "dispute-processing", "review"))
	var processingDispute SubsitePaymentDispute
	require.NoError(t, db.Where("reference = ?", "dispute-processing").Take(&processingDispute).Error)
	require.ErrorIs(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, processingDispute.ID, "loss exceeds remaining paid amount", 201), ErrSubsiteInvalidFinance)
	require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, processingDispute.ID, "verified-loss", 200))
	require.ErrorIs(t, ResolveSubsiteRefund(site.ID, member.Id, ownerID, processingRefund.Reference, "verified-loss", true), ErrSubsiteFinanceConflict)
	assert.ErrorIs(t, ApplySubsitePaymentDispute(ctx, site.ID, ownerID, processingDispute.ID, "verified-net-loss", 2*SubsiteMoneyScale), ErrSubsiteFinanceConflict)
	require.NoError(t, db.First(processingRefund, processingRefund.ID).Error)
	assert.Equal(t, "processing", processingRefund.Status)
	frozenWallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 2, frozenWallet.Held)
	require.NoError(t, ResolveSubsiteRefund(site.ID, member.Id, ownerID, processingRefund.Reference, "not-paid", false))
	require.NoError(t, ApplySubsitePaymentDispute(ctx, site.ID, ownerID, processingDispute.ID, "verified-net-loss", 2*SubsiteMoneyScale))
	frozenWallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 9, frozenWallet.Disputed)
	assert.Zero(t, frozenWallet.Held)
	assert.Zero(t, frozenWallet.Spendable())
}

func verifyGroupWatches(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := t.Context()
	owner := createRebateTestUser(t, "watch-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "Watched site", Slug: "watched", Status: SubsiteActive, MaxMarkup: 20}
	require.NoError(t, db.Create(&site).Error)
	regular := createRebateTestUser(t, "watch-regular", User{HomeSiteID: site.ID})
	special := createRebateTestUser(t, "watch-special", User{HomeSiteID: site.ID})
	other := createRebateTestUser(t, "watch-other", User{})
	group := SubsiteGroup{SiteID: site.ID, GroupName: "default", DisplayName: "Watched retail",
		Authorized: true, Enabled: true, OwnerConfigured: new(true), BaseRatio: 0.01, RetailRatio: 0.01001, Revision: 1}
	require.NoError(t, db.Create(&group).Error)
	require.NoError(t, db.Create(&SubsiteUserGroup{SiteID: site.ID, UserID: special.Id, SubsiteGroupID: group.ID, Enabled: true, Ratio: 0.15}).Error)
	require.ErrorIs(t, SetGroupWatch(ctx, site.ID, other.Id, group.GroupName, true), ErrGroupWatchUnavailable)
	require.NoError(t, SetGroupWatch(ctx, 0, other.Id, group.GroupName, true))
	require.NoError(t, SetGroupWatch(ctx, site.ID, regular.Id, group.GroupName, true))
	require.NoError(t, SetGroupWatch(ctx, site.ID, regular.Id, group.GroupName, true))
	require.NoError(t, SetGroupWatch(ctx, site.ID, special.Id, group.GroupName, true))
	save := func() {
		t.Helper()
		require.NoError(t, MutateSubsite(ctx, site.ID, site.OwnerID, true, "groups_update", site.ID, func(tx *gorm.DB, stored *Subsite) error {
			return UpdateSubsiteGroups(tx, stored, []SubsiteGroup{group}, false)
		}))
		group.Revision++
	}
	group.RetailRatio = 0.01002
	save()
	overview, err := GetGroupWatches(ctx, site.ID, regular.Id)
	require.NoError(t, err)
	require.Equal(t, []string{"default"}, overview.Groups)
	require.Len(t, overview.Events, 1)
	event := overview.Events[0]
	assert.Equal(t, "Watched retail", event.DisplayName)
	assert.Equal(t, 0.01001, event.OldRatio)
	assert.Equal(t, 0.01002, event.NewRatio)
	assert.EqualValues(t, 1, overview.UnreadCount)
	require.NoError(t, MarkGroupWatchEventsRead(ctx, site.ID, special.Id, event.ID))
	overview, err = GetGroupWatches(ctx, site.ID, regular.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 1, overview.UnreadCount)
	require.NoError(t, MarkGroupWatchEventsRead(ctx, site.ID, regular.Id, event.ID))
	overview, err = GetGroupWatches(ctx, site.ID, regular.Id)
	require.NoError(t, err)
	require.Len(t, overview.Events, 1)
	assert.True(t, overview.Events[0].Read)
	assert.Zero(t, overview.UnreadCount)
	for _, scope := range [][2]int{{site.ID, special.Id}, {0, other.Id}} {
		overview, err = GetGroupWatches(ctx, scope[0], scope[1])
		require.NoError(t, err)
		assert.Empty(t, overview.Events)
	}
	previous := map[string]string{"GroupRatio": `{"default":1,"vip":1,"svip":1}`}
	next := map[string]string{"GroupRatio": `{"default":2,"vip":1,"svip":1}`}
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return recordMainGroupWatchEvents(tx, previous, next)
	}))
	overview, err = GetGroupWatches(ctx, 0, other.Id)
	require.NoError(t, err)
	require.Len(t, overview.Events, 1)
	assert.Equal(t, 2.0, overview.Events[0].NewRatio)
	group.Enabled = false
	group.RetailRatio = 0.011
	save()
	overview, err = GetGroupWatches(ctx, site.ID, regular.Id)
	require.NoError(t, err)
	assert.Empty(t, overview.Events)
	assert.Equal(t, []string{"default"}, overview.Groups)
	assert.Zero(t, overview.UnreadCount)
	require.NoError(t, SetGroupWatch(ctx, site.ID, regular.Id, group.GroupName, false))
	group.Enabled = true
	save()
	group.RetailRatio = 0.012
	save()
	overview, err = GetGroupWatches(ctx, site.ID, regular.Id)
	require.NoError(t, err)
	assert.Empty(t, overview.Groups)
	assert.Len(t, overview.Events, 1)

	// 删除时一并移除关注和改价历史，并核对站点内的其他用户仍可读取。
	require.NoError(t, SetGroupWatch(ctx, site.ID, regular.Id, group.GroupName, true))
	_, err = regular.Delete()
	require.NoError(t, err)
	require.ErrorIs(t, SetGroupWatch(ctx, site.ID, regular.Id, group.GroupName, true), ErrGroupWatchUnavailable)
	_, err = other.HardDelete()
	require.NoError(t, err)
	for _, entry := range []any{&GroupWatch{}, &GroupWatchEvent{}} {
		var count int64
		require.NoError(t, db.Model(entry).Where("user_id IN ?", []int{regular.Id, other.Id}).Count(&count).Error)
		assert.Zero(t, count)
	}
	replacement := User{Id: other.Id, Username: "watch-replacement", AffCode: "watch-replacement", Group: "default", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&replacement).Error)
	overview, err = GetGroupWatches(ctx, 0, replacement.Id)
	require.NoError(t, err)
	assert.Empty(t, overview.Groups)
	assert.Empty(t, overview.Events)
	overview, err = GetGroupWatches(ctx, site.ID, special.Id)
	require.NoError(t, err)
	assert.Equal(t, []string{"default"}, overview.Groups)
}

func verifySubsiteGroupVisibility(t *testing.T, db *gorm.DB, previousGroupSiteID int) {
	t.Helper()
	ctx := t.Context()
	platforms := common.GroupPlatformMap
	common.GroupPlatformMap = `{"default":"openai"}`
	t.Cleanup(func() { common.GroupPlatformMap = platforms })
	previousUsable := setting.UserUsableGroups2JSONString()
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP"}`))
	t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable)) })

	legacyOwner := createRebateTestUser(t, "listing-legacy-owner", User{})
	legacy := Subsite{ID: previousGroupSiteID, OwnerID: legacyOwner.Id, Name: "Legacy listing", Slug: "listing-legacy", Status: SubsiteActive, MaxMarkup: 3}
	require.NoError(t, db.Create(&legacy).Error)
	detail, err := GetSubsiteDetail(ctx, legacy.ID, legacyOwner.Id)
	require.NoError(t, err)
	require.Len(t, detail.Groups, 2)
	for _, group := range detail.Groups {
		require.NotNil(t, group.OwnerConfigured)
		assert.True(t, *group.OwnerConfigured)
	}
	assert.Equal(t, "openai", detail.Groups[0].Platform)
	assert.Empty(t, detail.Groups[1].Platform)
	quotes, err := GetSubsiteQuotes(ctx, legacy.ID, 0)
	require.NoError(t, err)
	require.Len(t, quotes, 1)
	assert.Equal(t, "Old listing", quotes["default"].DisplayName)
	assert.Equal(t, 2.0, quotes["default"].RetailRatio)
	duplicate := SubsiteGroup{SiteID: legacy.ID, GroupName: "default", Authorized: true}
	require.Error(t, db.Create(&duplicate).Error)

	owner := createRebateTestUser(t, "listing-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "New listing", Slug: "listing-new", Status: SubsiteActive, MaxMarkup: 3}
	require.NoError(t, db.Create(&site).Error)
	assertQuotes := func(t *testing.T, expected map[string]float64) {
		t.Helper()
		quotes, err := GetSubsiteQuotes(t.Context(), site.ID, 0)
		require.NoError(t, err)
		rates := make(map[string]float64, len(quotes))
		for group, quote := range quotes {
			rates[group] = quote.UserRatio
		}
		assert.Equal(t, expected, rates)
		overview, err := GetOwnedSubsiteOverview(t.Context(), site.ID, owner.Id)
		require.NoError(t, err)
		assert.EqualValues(t, len(expected), overview.EnabledGroups)
	}
	save := func(platform bool, groups ...SubsiteGroup) {
		t.Helper()
		require.NoError(t, MutateSubsite(ctx, site.ID, owner.Id, !platform, "groups_update", site.ID, func(tx *gorm.DB, lockedSite *Subsite) error {
			return UpdateSubsiteGroups(tx, lockedSite, groups, platform)
		}))
	}
	assertQuotes(t, map[string]float64{})
	group := SubsiteGroup{GroupName: "default", Authorized: true, BaseRatio: 2.2}
	other := SubsiteGroup{GroupName: "vip", Authorized: true, BaseRatio: 1, RetailRatio: 1}
	create := group
	create.CreateOnly = true
	save(true, create, other)
	assertQuotes(t, map[string]float64{"default": 2.2, "vip": 1})
	_, err = PreviewSubsiteQuoteImpact(ctx, site.ID, []SubsiteGroup{create})
	require.ErrorIs(t, err, ErrSubsiteConflict)
	err = MutateSubsite(ctx, site.ID, owner.Id, false, "groups_update", site.ID, func(tx *gorm.DB, lockedSite *Subsite) error {
		return UpdateSubsiteGroups(tx, lockedSite, []SubsiteGroup{create}, true)
	})
	require.ErrorIs(t, err, ErrSubsiteConflict)
	// 旧版已授权但尚未手调的组，在首次读取时即可按授权倍率出售。
	require.NoError(t, db.Model(&SubsiteGroup{}).Where("site_id = ? AND group_name = ?", site.ID, "default").
		Updates(map[string]any{"enabled": false, "retail_ratio": 1}).Error)
	assertQuotes(t, map[string]float64{"default": 2.2, "vip": 1})
	detail, err = GetSubsiteDetail(ctx, site.ID, owner.Id)
	require.NoError(t, err)
	require.Len(t, detail.Groups, 2)
	require.NotNil(t, detail.Groups[0].OwnerConfigured)
	assert.False(t, *detail.Groups[0].OwnerConfigured)
	assert.True(t, detail.Groups[0].Enabled)
	assert.Equal(t, 2.2, detail.Groups[0].RetailRatio)

	t.Run("platform disables a previously authorized group across the subsite", func(t *testing.T) {
		member := createRebateTestUser(t, "listing-vip-member", User{HomeSiteID: site.ID})
		vip := detail.Groups[1]
		require.Equal(t, "vip", vip.GroupName)
		require.NoError(t, db.Create(&SubsiteUserGroup{
			SiteID: site.ID, UserID: member.Id, SubsiteGroupID: vip.ID, Enabled: true, Ratio: 1.5,
		}).Error)

		previousUsable := setting.UserUsableGroups2JSONString()
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
		t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable)) })

		ownerDetail, err := GetSubsiteDetail(t.Context(), site.ID, owner.Id)
		require.NoError(t, err)
		require.Len(t, ownerDetail.Groups, 1)
		assert.Equal(t, "default", ownerDetail.Groups[0].GroupName)
		assert.Empty(t, ownerDetail.PlatformGroupRatios)

		adminDetail, err := GetSubsiteDetail(t.Context(), site.ID, 0)
		require.NoError(t, err)
		require.Len(t, adminDetail.Groups, 1)
		assert.Equal(t, "default", adminDetail.Groups[0].GroupName)
		assert.Contains(t, adminDetail.PlatformGroupRatios, "default")
		assert.NotContains(t, adminDetail.PlatformGroupRatios, "vip")
		assertQuotes(t, map[string]float64{"default": 2.2})
		memberQuotes, err := GetSubsiteQuotes(t.Context(), site.ID, member.Id)
		require.NoError(t, err)
		assert.NotContains(t, memberQuotes, "vip")

		_, err = PreviewSubsiteQuoteImpact(t.Context(), site.ID, []SubsiteGroup{other})
		require.ErrorIs(t, err, ErrSubsiteInvalid)
		for _, platform := range []bool{false, true} {
			err := MutateSubsite(t.Context(), site.ID, owner.Id, !platform, "groups_update", site.ID, func(tx *gorm.DB, locked *Subsite) error {
				return UpdateSubsiteGroups(tx, locked, []SubsiteGroup{other}, platform)
			})
			require.ErrorIs(t, err, ErrSubsiteInvalid)
		}
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable))
		assertQuotes(t, map[string]float64{"default": 2.2, "vip": 1})
		memberQuotes, err = GetSubsiteQuotes(t.Context(), site.ID, member.Id)
		require.NoError(t, err)
		assert.Equal(t, 1.5, memberQuotes["vip"].UserRatio)
	})

	// 授权方调价和撤权使用相同的预览与保存语义，旧客户端的零售价不会覆盖默认值。
	group.BaseRatio = 1.5
	impact, err := PreviewSubsiteQuoteImpact(ctx, site.ID, []SubsiteGroup{group})
	require.NoError(t, err)
	assert.Empty(t, impact)
	save(true, group)
	assertQuotes(t, map[string]float64{"default": 1.5, "vip": 1})
	other.Authorized = false
	impact, err = PreviewSubsiteQuoteImpact(ctx, site.ID, []SubsiteGroup{other})
	require.NoError(t, err)
	require.Len(t, impact, 1)
	assert.True(t, impact[0].WillDisable)
	save(true, other)
	assertQuotes(t, map[string]float64{"default": 1.5})
	other.Authorized = true
	save(true, other)
	assertQuotes(t, map[string]float64{"default": 1.5, "vip": 1})

	const retailRatio = 6.0
	group.RetailRatio, group.DisplayName, group.Enabled = retailRatio, "Retail listing", false
	other.Enabled, other.DisplayName = true, "Renamed listing"
	save(false, group, other)
	detail, err = GetSubsiteDetail(ctx, site.ID, owner.Id)
	require.NoError(t, err)
	require.Len(t, detail.Groups, 2)
	require.NotNil(t, detail.Groups[0].OwnerConfigured)
	require.NotNil(t, detail.Groups[1].OwnerConfigured)
	assert.True(t, *detail.Groups[0].OwnerConfigured)
	assert.False(t, *detail.Groups[1].OwnerConfigured)
	assertQuotes(t, map[string]float64{"vip": 1})
	group.Enabled = true
	save(false, group)
	assertQuotes(t, map[string]float64{"default": retailRatio, "vip": 1})
	group.RetailRatio, group.Enabled, group.BaseRatio = 1.8, false, 1.8
	save(true, group)
	assertQuotes(t, map[string]float64{"default": retailRatio, "vip": 1})
	stale := group
	stale.Revision = 1
	stale.RetailRatio = 1
	_, err = PreviewSubsiteQuoteImpact(ctx, site.ID, []SubsiteGroup{stale})
	require.ErrorIs(t, err, ErrSubsiteConflict)
	err = MutateSubsite(ctx, site.ID, owner.Id, false, "groups_update", site.ID, func(tx *gorm.DB, lockedSite *Subsite) error {
		return UpdateSubsiteGroups(tx, lockedSite, []SubsiteGroup{stale}, true)
	})
	require.ErrorIs(t, err, ErrSubsiteConflict)
	assertQuotes(t, map[string]float64{"default": retailRatio, "vip": 1})
	group.RetailRatio = retailRatio
	save(false, group)
	group.Enabled, group.Authorized = true, false
	save(true, group)
	group.Authorized = true
	save(true, group)
	assertQuotes(t, map[string]float64{"vip": 1})

	t.Run("verified domain preserves owner delisting and platform revocation", func(t *testing.T) {
		const raw = `{"default":3,"vip":2,"svip":0.4,"auto":1,"free":0,"internal":2}`
		const usable = `{"default":"Default","vip":"VIP","svip":"SVIP","auto":"Auto","free":"Free"}`
		previous := ratio_setting.GroupRatio2JSONString()
		previousUsable := setting.UserUsableGroups2JSONString()
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(raw))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(usable))
		t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previous)) })
		t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable)) })

		tx := db.Begin()
		require.NoError(t, tx.Error)
		defer tx.Rollback()
		locked, err := LockSubsite(tx, site.ID)
		require.NoError(t, err)
		require.NoError(t, tx.Save(&Option{Key: "GroupRatio", Value: raw}).Error)
		require.NoError(t, tx.Save(&Option{Key: "UserUsableGroups", Value: usable}).Error)
		other.Authorized = false
		require.NoError(t, UpdateSubsiteGroups(tx, locked, []SubsiteGroup{other}, true))
		for range 2 {
			require.NoError(t, EnsureSubsitePlatformGroupsTx(tx, locked))
		}
		quotes, err := getSubsiteQuotes(tx, site.ID, 0)
		require.NoError(t, err)
		require.Len(t, quotes, 1)
		assert.Equal(t, 0.4, quotes["svip"].UserRatio)
		assert.Equal(t, 0.4, quotes["svip"].FloorRatio)
		var listings []SubsiteGroup
		require.NoError(t, tx.Where("site_id = ?", site.ID).Order("group_name").Find(&listings).Error)
		require.Len(t, listings, 3)
		assert.Equal(t, "default", listings[0].GroupName)
		assert.False(t, listings[0].Enabled)
		assert.Equal(t, retailRatio, listings[0].RetailRatio)
		assert.Equal(t, "vip", listings[2].GroupName)
		assert.False(t, listings[2].Authorized)
	})
}

func verifySubsiteGroupBaseRatioSync(t *testing.T, db *gorm.DB) {
	t.Helper()
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousUsableGroups := setting.UserUsableGroups2JSONString()
	groupRatios := ratio_setting.GetGroupRatioCopy()
	var customGroupName string
	for name, ratio := range groupRatios {
		if name != "default" && validSubsitePlatformGroup(name, ratio) {
			customGroupName = name
			break
		}
	}
	require.NotEmpty(t, customGroupName)
	usableGroups, err := common.Marshal(map[string]string{"default": "Default", customGroupName: "Custom"})
	require.NoError(t, err)
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(string(usableGroups)))
	t.Cleanup(func() {
		require.NoError(t, UpdateGroupOption("GroupRatio", previousRatios, ""))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsableGroups))
	})

	owner := createRebateTestUser(t, "ratio-sync-owner", User{})
	site := Subsite{OwnerID: owner.Id, Name: "Ratio sync", Slug: "ratio-sync", Status: SubsiteActive}
	require.NoError(t, db.Create(&site).Error)
	unconfigured := SubsiteGroup{SiteID: site.ID, GroupName: "default", Authorized: true, Enabled: true,
		OwnerConfigured: new(false), BaseRatio: 1, RetailRatio: 1, Revision: 1}
	configured := SubsiteGroup{SiteID: site.ID, GroupName: customGroupName, Authorized: true, Enabled: true,
		OwnerConfigured: new(true), BaseRatio: 1, RetailRatio: 1.5, Revision: 1}
	require.NoError(t, db.Create(&[]SubsiteGroup{unconfigured, configured}).Error)

	groupRatios["default"] = 3
	groupRatios[customGroupName] = 2
	rawRatios, err := common.Marshal(groupRatios)
	require.NoError(t, err)
	require.NoError(t, UpdateGroupOption("GroupRatio", string(rawRatios), ""))

	var syncedUnconfigured, syncedConfigured SubsiteGroup
	require.NoError(t, db.Where("site_id = ? AND group_name = ?", site.ID, "default").Take(&syncedUnconfigured).Error)
	require.NoError(t, db.Where("site_id = ? AND group_name = ?", site.ID, customGroupName).Take(&syncedConfigured).Error)
	assert.Equal(t, 3.0, syncedUnconfigured.BaseRatio)
	assert.Equal(t, 3.0, syncedUnconfigured.RetailRatio)
	assert.True(t, syncedUnconfigured.Enabled)
	require.NotNil(t, syncedUnconfigured.OwnerConfigured)
	assert.False(t, *syncedUnconfigured.OwnerConfigured)
	assert.Equal(t, 2.0, syncedConfigured.BaseRatio)
	assert.Equal(t, 1.5, syncedConfigured.RetailRatio)
	assert.False(t, syncedConfigured.Enabled)
	require.NotNil(t, syncedConfigured.OwnerConfigured)
	assert.True(t, *syncedConfigured.OwnerConfigured)
	detail, err := GetSubsiteDetail(t.Context(), site.ID, owner.Id)
	require.NoError(t, err)
	var pendingGroup *SubsiteGroup
	for i := range detail.Groups {
		if detail.Groups[i].GroupName == customGroupName {
			pendingGroup = &detail.Groups[i]
			break
		}
	}
	require.NotNil(t, pendingGroup)
	assert.True(t, pendingGroup.NeedsReconfigure)
}

func verifySubsiteOwnershipAndQuoteImpact(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := context.Background()
	ownerID := createRebateTestUser(t, "transfer-old", User{}).Id
	nextOwnerID := createRebateTestUser(t, "transfer-new", User{}).Id
	site := Subsite{OwnerID: ownerID, Name: "Handover", Slug: "handover", Status: SubsiteActive, MaxMarkup: 3}
	require.NoError(t, db.Create(&site).Error)
	user := createRebateTestUser(t, "transfer-member", User{HomeSiteID: site.ID})
	group := SubsiteGroup{SiteID: site.ID, GroupName: "default", Authorized: true, Enabled: true, BaseRatio: 1, RetailRatio: 2, Revision: 7}
	require.NoError(t, db.Create(&group).Error)
	override := SubsiteUserGroup{SiteID: site.ID, SubsiteGroupID: group.ID, UserID: user.Id, Enabled: true, Ratio: 1.1}
	require.NoError(t, db.Create(&override).Error)
	proposal := group
	proposal.BaseRatio = 1.5
	impact, err := PreviewSubsiteQuoteImpact(ctx, site.ID, []SubsiteGroup{proposal})
	require.NoError(t, err)
	require.Len(t, impact, 1)
	assert.False(t, impact[0].WillDisable)
	assert.EqualValues(t, 1, impact[0].AffectedUserCount)
	assert.Equal(t, []int{user.Id}, impact[0].AffectedUserIDs)
	// 恢复站点售价后仍须尊重原有禁用状态；只有明确恢复访问才按分站当前价格报价。
	updateRate := func(enabled bool, ratio float64, previous SubsiteUserGroupRate) error {
		return MutateSubsite(ctx, site.ID, ownerID, true, "user_group", user.Id, func(tx *gorm.DB, site *Subsite) error {
			return SetSubsiteUserGroup(tx, site, SubsiteUserGroup{UserID: user.Id, SubsiteGroupID: group.ID, Enabled: enabled, Ratio: ratio}, &previous)
		})
	}
	require.NoError(t, updateRate(false, 1.1, SubsiteUserGroupRate{Enabled: true, Ratio: 1.1}))
	require.ErrorIs(t, updateRate(true, 0, SubsiteUserGroupRate{Enabled: true, Ratio: 1.1}), ErrSubsiteConflict)
	require.NoError(t, updateRate(false, 0, SubsiteUserGroupRate{Enabled: false, Ratio: 1.1}))
	quotes, err := GetSubsiteQuotes(ctx, site.ID, user.Id)
	require.NoError(t, err)
	assert.NotContains(t, quotes, group.GroupName)
	require.NoError(t, updateRate(true, 0, SubsiteUserGroupRate{Enabled: false}))
	quotes, err = GetSubsiteQuotes(ctx, site.ID, user.Id)
	require.NoError(t, err)
	assert.Equal(t, group.RetailRatio, quotes[group.GroupName].UserRatio)
	require.NoError(t, updateRate(true, 4, SubsiteUserGroupRate{Enabled: true}))
	quotes, err = GetSubsiteQuotes(ctx, site.ID, user.Id)
	require.NoError(t, err)
	assert.Equal(t, 4.0, quotes[group.GroupName].UserRatio)
	proposal.BaseRatio = 2.5
	impact, err = PreviewSubsiteQuoteImpact(ctx, site.ID, []SubsiteGroup{proposal})
	require.NoError(t, err)
	require.Len(t, impact, 1)
	assert.True(t, impact[0].WillDisable)
	assert.Equal(t, []int{user.Id}, impact[0].AffectedUserIDs)
	require.NoError(t, db.First(&group, group.ID).Error)
	assert.Equal(t, 1.0, group.BaseRatio)
	assert.True(t, group.Enabled)
	assert.ErrorIs(t, TransferSubsiteOwnership(ctx, site.ID, ownerID, ownerID, nextOwnerID, "handover"), ErrSubsiteConflict)
	require.NoError(t, db.Model(&site).Update("status", SubsiteSuspended).Error)
	code := SubsiteRedeemCode{SiteID: site.ID, Status: "unused", CodeHash: "handover-test-code"}
	require.NoError(t, db.Create(&code).Error)
	commission := SubsiteCommissionEntry{SiteID: site.ID, OwnerID: ownerID, HoldID: 999999, Reference: "handover-past-payment",
		ConfirmedAt: common.GetTimestamp(), ConfirmedUnits: 1, SpentUnits: 1}
	require.NoError(t, db.Create(&commission).Error)
	status, err := GetSubsiteOwnerTransferStatus(ctx, site.ID)
	require.NoError(t, err)
	assert.False(t, status.CanTransfer)
	assert.EqualValues(t, 1, status.ActiveCodes)
	assert.ErrorIs(t, TransferSubsiteOwnership(ctx, site.ID, ownerID, ownerID, nextOwnerID, "handover"), ErrSubsiteConflict)
	require.NoError(t, db.Model(&code).Update("status", "revoked").Error)
	account := SubsiteSupplyAccount{SiteID: site.ID, Name: "old-owner", NameKey: "old-owner", Platform: "openai", BaseURL: "https://api.example.com", EncryptedKey: "previous-owner-ciphertext", HasAPIKey: true, Enabled: true, Version: 1}
	require.NoError(t, db.Create(&account).Error)
	status, err = GetSubsiteOwnerTransferStatus(ctx, site.ID)
	require.NoError(t, err)
	assert.True(t, status.CanTransfer)
	assert.EqualValues(t, 1, status.SupplyCredentials)
	require.NoError(t, TransferSubsiteOwnership(ctx, site.ID, ownerID, ownerID, nextOwnerID, "handover"))
	require.NoError(t, db.First(&account, account.ID).Error)
	assert.Empty(t, account.EncryptedKey)
	assert.False(t, account.HasAPIKey)
	assert.False(t, account.Enabled)
	assert.EqualValues(t, 2, account.Version)
	assert.ErrorIs(t, TransferSubsiteOwnership(ctx, site.ID, ownerID, ownerID, nextOwnerID, "stale"), ErrSubsiteConflict)
	require.NoError(t, db.First(&site, site.ID).Error)
	assert.Equal(t, nextOwnerID, site.OwnerID)
	require.NoError(t, db.First(&commission, commission.ID).Error)
	assert.Equal(t, ownerID, commission.OwnerID)
	var transfer SubsiteOwnerTransfer
	require.NoError(t, db.Where("site_id = ?", site.ID).Take(&transfer).Error)
	assert.Equal(t, ownerID, transfer.FromOwner)
	assert.Equal(t, nextOwnerID, transfer.ToOwner)
}

func verifySubsiteUsageCorrection(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := context.Background()
	ownerID := createRebateTestUser(t, "reversal-owner", User{}).Id
	site := Subsite{OwnerID: ownerID, Name: "Corrected usage", Slug: "reversal", Status: SubsiteActive, CommissionBPS: 10000}
	require.NoError(t, db.Create(&site).Error)
	member := createRebateTestUser(t, "reversal-member", User{HomeSiteID: site.ID})
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return CreditSubsiteTopUpTx(tx, SubsiteTopUpCredit{SiteID: site.ID, UserID: member.Id, Quota: 10,
			OrderNo: "reversal-order", Currency: "CNY", PaidMinor: 1009, NetUnits: 10 * SubsiteMoneyScale, ClearedAt: common.GetTimestamp()})
	}))
	require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "reversal-usage", 10, 0, 0))
	require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{SiteID: site.ID, UserID: member.Id, Quota: 10,
		Reference: "reversal-usage", FloorUnits: 3 * SubsiteMoneyScale, ProcurementUnits: 3 * SubsiteMoneyScale, CommissionEligible: true}))
	summary, err := GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.EqualValues(t, 7*SubsiteMoneyScale, summary.AvailableUnits)
	input := SubsiteUsageCorrection{Reference: "reversal-usage", Evidence: "verified-usage", RemainingQuota: 4,
		FloorUnits: SubsiteMoneyScale, ProcurementUnits: SubsiteMoneyScale}
	for range 2 {
		require.NoError(t, CorrectSubsiteUsage(ctx, site.ID, ownerID, input))
	}
	input.Evidence = "changed"
	assert.ErrorIs(t, CorrectSubsiteUsage(ctx, site.ID, ownerID, input), ErrSubsiteFinanceConflict)
	summary, err = GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.EqualValues(t, 3*SubsiteMoneyScale, summary.AvailableUnits)
	wallet, err := GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 6, wallet.Available)
	require.NoError(t, ReserveSubsiteQuota(site.ID, member.Id, "reversal-credit-use", 6, 0, 0))
	require.NoError(t, SettleSubsiteQuota(SubsiteUsageSettlement{SiteID: site.ID, UserID: member.Id, Quota: 6,
		Reference: "reversal-credit-use", FloorUnits: SubsiteMoneyScale, ProcurementUnits: SubsiteMoneyScale, CommissionEligible: true}))
	summary, err = GetSubsiteCommissionSummary(site.ID, ownerID)
	require.NoError(t, err)
	assert.EqualValues(t, 3*SubsiteMoneyScale, summary.AvailableUnits)
	var correction SubsiteUsageCorrection
	require.NoError(t, db.Where("site_id = ?", site.ID).Take(&correction).Error)
	assert.EqualValues(t, 4*SubsiteMoneyScale, correction.ReversedUnits)
	require.NoError(t, CorrectSubsiteUsage(ctx, site.ID, ownerID, SubsiteUsageCorrection{Reference: "reversal-credit-use", Evidence: "full-return"}))
	wallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 6, wallet.Available)
	first, err := ReserveSubsiteRefund(site.ID, member.Id, "reversal-order", "reversal-partial-refund", 3)
	require.NoError(t, err)
	assert.EqualValues(t, 302, first.PaidMinor)
	require.NoError(t, StartSubsiteRefund(site.ID, member.Id, ownerID, first.Reference))
	for range 2 {
		require.NoError(t, ResolveSubsiteRefund(site.ID, member.Id, ownerID, first.Reference, "source-receipt", true))
	}
	require.NoError(t, OpenSubsitePaymentDispute(ctx, site.ID, ownerID, "reversal-order", "reversal-duplicate-dispute", "verify refund receipt"))
	var repeatedDispute SubsitePaymentDispute
	require.NoError(t, db.Where("reference = ?", "reversal-duplicate-dispute").Take(&repeatedDispute).Error)
	require.ErrorIs(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, repeatedDispute.ID, "source-receipt", first.PaidMinor), ErrSubsiteFinanceConflict)
	require.NoError(t, ResolveSubsitePaymentDispute(ctx, site.ID, ownerID, repeatedDispute.ID, "no extra loss", 0))
	second, err := ReserveSubsiteRefund(site.ID, member.Id, "reversal-order", "reversal-failed-refund", 3)
	require.NoError(t, err)
	assert.EqualValues(t, 303, second.PaidMinor)
	require.NoError(t, StartSubsiteRefund(site.ID, member.Id, ownerID, second.Reference))
	require.NoError(t, ResolveSubsiteRefund(site.ID, member.Id, ownerID, second.Reference, "not-paid", false))
	wallet, err = GetSubsiteWallet(site.ID, member.Id)
	require.NoError(t, err)
	assert.Equal(t, 3, wallet.Available)
	require.NoError(t, db.Model(&site).Update("status", SubsiteClosed).Error)
	require.NoError(t, ReconcileClosedSubsite(site.ID))
	var finalRefund SubsiteRefund
	require.NoError(t, db.Where("site_id = ? AND status = ?", site.ID, "queued").Take(&finalRefund).Error)
	assert.EqualValues(t, 303, finalRefund.PaidMinor)
	require.NoError(t, StartSubsiteRefund(site.ID, member.Id, ownerID, finalRefund.Reference))
	require.ErrorIs(t, ResolveSubsiteRefund(site.ID, member.Id, ownerID, finalRefund.Reference, "source-receipt", true), ErrSubsiteFinanceConflict)
	require.NoError(t, ResolveSubsiteRefund(site.ID, member.Id, ownerID, finalRefund.Reference, "closure-source-receipt", true))
	_, err = ReserveSubsiteRefund(site.ID, member.Id, "reversal-order", "reversal-excess-refund", 1)
	require.ErrorIs(t, err, ErrSubsiteInsufficientQuota)
}
