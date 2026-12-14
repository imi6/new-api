package model

import (
	"crypto/rand"
	"errors"
	"maps"
	"math"
	"math/big"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	welfareWheelPrizePrefix              = "转盘奖品:"
	welfareWheelDefaultRegistrationDays  = 7
	welfareWheelDefaultRechargeUSD       = "300"
	welfareWheelInviteeRequiredDays      = 7
	welfareWheelIPDailyLimit             = 2
	welfareWheelDefaultNoPrizePercentage = 50
	welfareWheelDrawDaily                = "daily"
	welfareWheelDrawInvite               = "invite"
	welfareWheelPrizeOptionKey           = "welfare_wheel.prizes"
	welfareWheelNoPrizeOptionKey         = "welfare_wheel.no_prize_percentage"
	welfareWheelEligibilityOptionKey     = "welfare_wheel.eligibility"
)

type WelfareWheelDraw struct {
	ID           int64  `json:"id" gorm:"primaryKey"`
	UserID       int    `json:"user_id" gorm:"not null;index"`
	DrawType     string `json:"draw_type" gorm:"size:16;not null;index:idx_welfare_invitee,priority:1"`
	BusinessDate string `json:"business_date" gorm:"size:10;not null;index"`
	SourceKey    string `json:"-" gorm:"size:64;not null;uniqueIndex"`
	InviteeID    int    `json:"invitee_id" gorm:"not null;default:0;index:idx_welfare_invitee,priority:2"`
	IPHash       string `json:"-" gorm:"size:64;not null;index:idx_welfare_draw_ip,priority:1"`
	PrizeName    string `json:"prize_name" gorm:"size:191;not null;default:''"`
	PrizeQuota   int    `json:"prize_quota" gorm:"type:bigint;not null;default:0"`
	RedemptionID int    `json:"redemption_id" gorm:"not null;default:0;index"`
	Won          bool   `json:"won" gorm:"not null"`
	CreatedAt    int64  `json:"created_at" gorm:"not null;index"`
}

type WelfareWheelDailyIdentity struct {
	BusinessDate string `gorm:"size:10;primaryKey"`
	IdentityHash string `gorm:"size:64;primaryKey"`
	Used         bool   `gorm:"not null"`
}

type WelfareWheelIPUsage struct {
	BusinessDate string `gorm:"size:10;primaryKey"`
	IPHash       string `gorm:"size:64;primaryKey"`
	DrawCount    int    `gorm:"not null;default:0"`
}

type WelfareWheelStatus struct {
	Enabled                  bool                  `json:"enabled"`
	Eligible                 bool                  `json:"eligible"`
	Reason                   string                `json:"reason"`
	RegistrationDays         int                   `json:"registration_days"`
	RequiredRegistrationDays int                   `json:"required_registration_days"`
	PaidRechargeQuota        int                   `json:"paid_recharge_quota"`
	RequiredRechargeQuota    int                   `json:"required_recharge_quota"`
	FreeDrawAvailable        bool                  `json:"free_draw_available"`
	InviteDrawCount          int                   `json:"invite_draw_count"`
	IPDrawsRemaining         int                   `json:"ip_draws_remaining"`
	IsAdmin                  bool                  `json:"is_admin"`
	NoPrizePercentage        int                   `json:"no_prize_percentage"`
	PrizeLabels              []string              `json:"prize_labels"`
	WheelSegments            []string              `json:"wheel_segments"`
	SegmentWeights           []int                 `json:"segment_weights"`
	History                  []WelfareWheelHistory `json:"history"`
}

type WelfareWheelHistory struct {
	DrawType       string `json:"draw_type"`
	PrizeName      string `json:"prize_name"`
	PrizeQuota     int    `json:"prize_quota"`
	RedemptionCode string `json:"redemption_code"`
	Won            bool   `json:"won"`
	CreatedAt      int64  `json:"created_at"`
}

type WelfareWheelResult struct {
	DrawType       string   `json:"draw_type"`
	Won            bool     `json:"won"`
	PrizeName      string   `json:"prize_name"`
	PrizeQuota     int      `json:"prize_quota"`
	RedemptionCode string   `json:"redemption_code"`
	SegmentIndex   int      `json:"segment_index"`
	Segments       []string `json:"segments"`
	SegmentWeights []int    `json:"segment_weights"`
}

type WelfareWheelPrizeSetting struct {
	Name          string `json:"name"`
	Weight        int    `json:"weight"`
	Enabled       bool   `json:"enabled"`
	RedemptionIDs []int  `json:"redemption_ids,omitempty"`
}

type WelfareWheelPrizeInput struct {
	WelfareWheelPrizeSetting
	ManualCodes []string `json:"manual_codes"`
}

type WelfareWheelPrizeAdminItem struct {
	WelfareWheelPrizeInput
	StockCount       int `json:"stock_count"`
	LegacyStockCount int `json:"legacy_stock_count"`
}

type WelfareWheelPrizeAdminConfig struct {
	WelfareWheelEligibilitySettings
	NoPrizePercentage int                          `json:"no_prize_percentage"`
	Prizes            []WelfareWheelPrizeAdminItem `json:"prizes"`
}

type WelfareWheelEligibilitySettings struct {
	RequiredRegistrationDays int    `json:"required_registration_days"`
	RequiredRechargeUSD      string `json:"required_recharge_usd"`
}

type welfareWheelConfiguration struct {
	eligibility       WelfareWheelEligibilitySettings
	prizes            []WelfareWheelPrizeSetting
	prizesConfigured  bool
	noPrizePercentage int
}

func validateWelfareWheelPrizeSettings(settings []WelfareWheelPrizeSetting) ([]WelfareWheelPrizeSetting, error) {
	if len(settings) > 100 {
		return nil, common.NewMessage("You can configure up to 100 wheel prizes")
	}

	normalized := make([]WelfareWheelPrizeSetting, 0, len(settings))
	seenNames := make(map[string]struct{}, len(settings))
	seenRedemptions := make(map[int]struct{})
	for _, item := range settings {
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" || utf8.RuneCountInString(item.Name) > 80 {
			return nil, common.NewMessage("Prize names must contain between 1 and 80 characters")
		}
		if item.Name == "No prize" || item.Name == "Prize pool is being prepared" {
			return nil, common.NewMessage("This prize name is reserved")
		}
		if item.Weight < 1 || item.Weight > 10000 {
			return nil, common.NewMessage("Prize weight must be between 1 and 10000")
		}
		if _, exists := seenNames[item.Name]; exists {
			return nil, common.NewMessage("Prize names must be unique")
		}
		seenNames[item.Name] = struct{}{}
		for _, id := range item.RedemptionIDs {
			_, exists := seenRedemptions[id]
			if id <= 0 || exists || len(seenRedemptions) >= welfareWheelMaxConfiguredCodes {
				return nil, common.NewMessage("Invalid or duplicate wheel prize codes")
			}
			seenRedemptions[id] = struct{}{}
		}
		normalized = append(normalized, item)
	}
	return normalized, nil
}

func getWelfareWheelConfiguration(tx *gorm.DB) (welfareWheelConfiguration, error) {
	config := welfareWheelConfiguration{
		eligibility: WelfareWheelEligibilitySettings{
			RequiredRegistrationDays: welfareWheelDefaultRegistrationDays,
			RequiredRechargeUSD:      welfareWheelDefaultRechargeUSD,
		},
		noPrizePercentage: welfareWheelDefaultNoPrizePercentage,
	}
	var options []Option
	if err := tx.Where(commonKeyCol+" IN ?", []string{
		welfareWheelEligibilityOptionKey,
		welfareWheelNoPrizeOptionKey,
		welfareWheelPrizeOptionKey,
	}).Order(commonKeyCol + " ASC").Find(&options).Error; err != nil {
		return config, err
	}

	for _, option := range options {
		switch option.Key {
		case welfareWheelPrizeOptionKey:
			if err := common.UnmarshalJsonStr(option.Value, &config.prizes); err != nil {
				return config, err
			}
			config.prizesConfigured = true
		case welfareWheelNoPrizeOptionKey:
			if err := common.UnmarshalJsonStr(option.Value, &config.noPrizePercentage); err != nil {
				return config, err
			}
		case welfareWheelEligibilityOptionKey:
			if err := common.UnmarshalJsonStr(option.Value, &config.eligibility); err != nil {
				return config, err
			}
		}
	}
	if config.noPrizePercentage < 0 || config.noPrizePercentage > 100 {
		return config, common.NewMessage("No-prize probability must be between 0 and 100")
	}
	if config.prizesConfigured {
		var err error
		config.prizes, err = validateWelfareWheelPrizeSettings(config.prizes)
		if err != nil {
			return config, err
		}
	}
	return config, nil
}

func SaveWelfareWheelPrizeConfiguration(noPrizePercentage int, prizes []WelfareWheelPrizeInput, requiredDays *int, requiredRechargeUSD *string) error {
	if noPrizePercentage < 0 || noPrizePercentage > 100 {
		return common.NewMessage("No-prize probability must be between 0 and 100")
	}
	settings := make([]WelfareWheelPrizeSetting, len(prizes))
	for index, prize := range prizes {
		settings[index] = prize.WelfareWheelPrizeSetting
	}
	settings, err := validateWelfareWheelPrizeSettings(settings)
	if err != nil {
		return err
	}
	encodedPrizes, err := common.Marshal(settings)
	if err != nil {
		return err
	}
	encodedPercentage, err := common.Marshal(noPrizePercentage)
	if err != nil {
		return err
	}
	manualCodes, err := normalizeWelfareWheelManualCodes(prizes)
	if err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		options := []Option{
			{Key: welfareWheelEligibilityOptionKey, Value: "{}"},
			{Key: welfareWheelNoPrizeOptionKey, Value: "50"},
			{Key: welfareWheelPrizeOptionKey, Value: "[]"},
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&options).Error; err != nil {
			return err
		}
		config, err := getWelfareWheelConfiguration(lockForUpdate(tx))
		if err != nil {
			return err
		}
		if requiredDays != nil {
			config.eligibility.RequiredRegistrationDays = *requiredDays
		}
		if requiredRechargeUSD != nil {
			config.eligibility.RequiredRechargeUSD = strings.TrimSpace(*requiredRechargeUSD)
		}
		if _, err := config.eligibility.requiredRechargeQuota(); err != nil {
			return err
		}
		encodedEligibility, err := common.Marshal(config.eligibility)
		if err != nil {
			return err
		}
		now := common.GetTimestamp()
		codes, err := welfareLegacyPrizeStock(tx, now)
		if err != nil {
			return err
		}
		configuredNames := make(map[string]struct{}, len(settings))
		for _, item := range settings {
			configuredNames[item.Name] = struct{}{}
		}
		for _, label := range welfarePrizeLabels(codes) {
			if _, exists := configuredNames[label]; !exists {
				return common.NewMessage("Remove or rename prize codes before removing this prize")
			}
		}
		if err := validateWelfareWheelRedemptions(tx, settings, now); err != nil {
			return err
		}
		if err := replaceWelfareWheelManualStock(tx, manualCodes); err != nil {
			return err
		}
		if err := tx.Model(&Option{Key: welfareWheelEligibilityOptionKey}).Update("value", string(encodedEligibility)).Error; err != nil {
			return err
		}
		if err := tx.Model(&Option{Key: welfareWheelNoPrizeOptionKey}).Update("value", string(encodedPercentage)).Error; err != nil {
			return err
		}
		return tx.Model(&Option{Key: welfareWheelPrizeOptionKey}).Update("value", string(encodedPrizes)).Error
	})
}

func welfarePrizeSelection(stock welfareWheelStock, settings []WelfareWheelPrizeSetting, configured bool) ([]string, map[string]int) {
	availableLabels := make([]string, 0, len(stock))
	for label := range stock {
		availableLabels = append(availableLabels, label)
	}
	slices.Sort(availableLabels)
	weights := make(map[string]int, len(availableLabels))
	if !configured {
		for _, label := range availableLabels {
			weights[label] = 1
		}
		return availableLabels, weights
	}

	configuredWeights := make(map[string]int, len(settings))
	for _, item := range settings {
		if item.Enabled {
			configuredWeights[item.Name] = item.Weight
		}
	}
	labels := make([]string, 0, len(availableLabels))
	for _, label := range availableLabels {
		if weight, exists := configuredWeights[label]; exists {
			labels = append(labels, label)
			weights[label] = weight
		}
	}
	return labels, weights
}

func GetWelfareWheelPrizeAdminConfig() (*WelfareWheelPrizeAdminConfig, error) {
	config, err := getWelfareWheelConfiguration(DB)
	if err != nil {
		return nil, err
	}
	stock, err := loadWelfareWheelStock(DB, common.GetTimestamp(), config.prizes, true)
	if err != nil {
		return nil, err
	}
	items := make([]WelfareWheelPrizeAdminItem, 0, len(config.prizes)+len(stock))
	configuredNames := make(map[string]struct{}, len(config.prizes))
	for _, item := range config.prizes {
		configuredNames[item.Name] = struct{}{}
		items = append(items, stock[item.Name].adminItem(item))
	}
	for label, codes := range stock {
		if _, exists := configuredNames[label]; exists {
			continue
		}
		items = append(items, codes.adminItem(WelfareWheelPrizeSetting{
			Name: label, Weight: 1, Enabled: !config.prizesConfigured,
		}))
	}
	slices.SortFunc(items, func(left, right WelfareWheelPrizeAdminItem) int {
		return strings.Compare(left.Name, right.Name)
	})
	return &WelfareWheelPrizeAdminConfig{
		WelfareWheelEligibilitySettings: config.eligibility,
		NoPrizePercentage:               config.noPrizePercentage,
		Prizes:                          items,
	}, nil
}

func (settings WelfareWheelEligibilitySettings) requiredRechargeQuota() (int, error) {
	if settings.RequiredRegistrationDays < 0 || settings.RequiredRegistrationDays > 36500 {
		return 0, common.NewMessage("Registration days must be between 0 and 36500")
	}
	input := settings.RequiredRechargeUSD
	if len(input) > 32 || strings.ContainsFunc(input, func(r rune) bool {
		return (r < '0' || r > '9') && r != '.'
	}) {
		return 0, common.NewMessage("Enter a non-negative USD amount with up to two decimal places")
	}
	amount, err := decimal.NewFromString(input)
	if err != nil || amount.Exponent() < -2 {
		return 0, common.NewMessage("Enter a non-negative USD amount with up to two decimal places")
	}
	if amount.IsZero() {
		return 0, nil
	}
	if common.QuotaPerUnit <= 0 || math.IsInf(common.QuotaPerUnit, 0) || math.IsNaN(common.QuotaPerUnit) {
		return 0, errors.New("invalid quota conversion setting")
	}
	quota, err := common.WalletQuotaFromDecimalStrict(amount.Mul(decimal.NewFromFloat(common.QuotaPerUnit)))
	if err != nil {
		return 0, common.NewMessage("The paid top-up threshold is too large")
	}
	return max(quota, 1), nil
}

func welfarePrizeLabel(name string) string {
	label, found := strings.CutPrefix(strings.TrimSpace(name), welfareWheelPrizePrefix)
	if !found {
		return ""
	}
	return strings.TrimSpace(label)
}

func welfareLegacyPrizeStock(tx *gorm.DB, now int64) ([]Redemption, error) {
	var codes []Redemption
	err := tx.Select("id", "name", "quota").
		Where("status = ? AND reserved_user_id = 0 AND name LIKE ? AND (expired_time = 0 OR expired_time > ?)",
			common.RedemptionCodeStatusEnabled, welfareWheelPrizePrefix+"%", now).
		Order("id ASC").Find(&codes).Error
	if err != nil {
		return nil, err
	}
	available := codes[:0]
	for _, code := range codes {
		if welfarePrizeLabel(code.Name) != "" {
			available = append(available, code)
		}
	}
	return available, nil
}

func welfarePrizeLabels(codes []Redemption) []string {
	labels := make([]string, 0)
	seen := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		label := welfarePrizeLabel(code.Name)
		if label == "" {
			continue
		}
		if _, exists := seen[label]; exists {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
	}
	slices.Sort(labels)
	return labels
}

func welfareIPHash(clientIP string) string {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return ""
	}
	return common.GenerateHMAC("welfare-wheel-ip:" + ip.String())
}

func welfareAccountIdentityHash(userID int) string {
	return common.GenerateHMAC("welfare-wheel-user:" + strconv.Itoa(userID))
}

func welfareDailyIdentityHashes(userID int, email string) []string {
	hashes := []string{welfareAccountIdentityHash(userID)}
	email = strings.ToLower(strings.TrimSpace(email))
	if email != "" {
		hashes = append(hashes, common.GenerateHMAC("welfare-wheel-email:"+email))
	}
	slices.Sort(hashes)
	return hashes
}

func welfareInviteSourceKey(inviteeID int) string {
	return common.GenerateHMAC("welfare-wheel-invite:" + strconv.Itoa(inviteeID))
}

func welfareDailySourceKey(date, identityHash string) string {
	return common.GenerateHMAC("welfare-wheel-daily:" + date + ":" + identityHash)
}

func welfareEligibleInvitees(tx *gorm.DB, userID int, now time.Time) *gorm.DB {
	usedInvites := tx.Model(&WelfareWheelDraw{}).Select("invitee_id").Where("draw_type = ?", welfareWheelDrawInvite)
	return tx.Model(&User{}).
		Where("inviter_id = ? AND id <> ? AND home_site_id = 0 AND status = ?", userID, userID, common.UserStatusEnabled).
		Where("created_at > 0 AND created_at < ? AND paid_quota_consumed > 0", now.Add(-time.Duration(welfareWheelInviteeRequiredDays)*24*time.Hour).Unix()).
		Where("id NOT IN (?)", usedInvites)
}

func welfareInviteDrawCount(tx *gorm.DB, userID int, now time.Time) (int, error) {
	var count int64
	err := welfareEligibleInvitees(tx, userID, now).Count(&count).Error
	return int(count), err
}

func welfareAccountAgeDays(createdAt int64, now time.Time) int {
	if createdAt <= 0 {
		return 0
	}
	days := int(now.Sub(time.Unix(createdAt, 0)).Hours() / 24)
	return max(days, 0)
}

func welfarePaidRechargeTotal(tx *gorm.DB, userID int) (int, error) {
	return subsiteApplicationRechargeTotal(tx, userID)
}

func welfareEligibility(user *User, requestSiteID, paidRechargeQuota, requiredRechargeQuota, requiredDays int, hasPrizes bool, now time.Time) (bool, string) {
	if requestSiteID != 0 || user.HomeSiteID != 0 {
		return false, "This activity is available to main-site accounts only"
	}
	if !hasPrizes {
		return false, "The welfare wheel is waiting for prize codes"
	}
	if requiredDays > 0 && (user.CreatedAt <= 0 || now.Sub(time.Unix(user.CreatedAt, 0)) <= time.Duration(requiredDays)*24*time.Hour) {
		return false, "Your account does not meet the minimum registration age"
	}
	if requiredRechargeQuota > 0 && paidRechargeQuota <= requiredRechargeQuota {
		return false, "Your paid top-ups do not meet the minimum amount"
	}
	return true, ""
}

func GetWelfareWheelStatus(userID, requestSiteID int, clientIP string) (*WelfareWheelStatus, error) {
	now := time.Now()
	date := CheckinBusinessDate(now)
	config, err := getWelfareWheelConfiguration(DB)
	if err != nil {
		return nil, err
	}
	requiredRechargeQuota, err := config.eligibility.requiredRechargeQuota()
	if err != nil {
		return nil, err
	}
	var user User
	if err := DB.Select("id", "home_site_id", "role", "email", "created_at").First(&user, userID).Error; err != nil {
		return nil, err
	}
	status := &WelfareWheelStatus{
		RegistrationDays:         welfareAccountAgeDays(user.CreatedAt, now),
		RequiredRegistrationDays: config.eligibility.RequiredRegistrationDays,
		RequiredRechargeQuota:    requiredRechargeQuota,
		FreeDrawAvailable:        false,
		IsAdmin:                  user.Role >= common.RoleAdminUser,
		PrizeLabels:              []string{},
		History:                  []WelfareWheelHistory{},
	}
	paidRechargeQuota, err := welfarePaidRechargeTotal(DB, userID)
	if err != nil {
		return nil, err
	}
	status.PaidRechargeQuota = paidRechargeQuota
	stock, err := loadWelfareWheelStock(DB, now.Unix(), config.prizes, false)
	if err != nil {
		return nil, err
	}
	status.NoPrizePercentage = config.noPrizePercentage
	var prizeWeights map[string]int
	status.PrizeLabels, prizeWeights = welfarePrizeSelection(stock, config.prizes, config.prizesConfigured)
	status.WheelSegments, status.SegmentWeights = welfareWheelSegments(status.PrizeLabels, prizeWeights, status.NoPrizePercentage)
	status.Enabled = len(status.PrizeLabels) > 0 && requestSiteID == 0 && user.HomeSiteID == 0
	status.Eligible, status.Reason = welfareEligibility(&user, requestSiteID, paidRechargeQuota, requiredRechargeQuota, status.RequiredRegistrationDays, status.Enabled, now)

	identityHashes := welfareDailyIdentityHashes(user.Id, user.Email)
	var used int64
	if err := DB.Model(&WelfareWheelDailyIdentity{}).
		Where("business_date = ? AND identity_hash IN ? AND used = ?", date, identityHashes, true).
		Count(&used).Error; err != nil {
		return nil, err
	}
	status.FreeDrawAvailable = used == 0
	status.InviteDrawCount, err = welfareInviteDrawCount(DB, userID, now)
	if err != nil {
		return nil, err
	}
	ipHash := welfareIPHash(clientIP)
	if ipHash != "" {
		var ipUsage WelfareWheelIPUsage
		err = DB.Where("business_date = ? AND ip_hash = ?", date, ipHash).First(&ipUsage).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		status.IPDrawsRemaining = max(welfareWheelIPDailyLimit-ipUsage.DrawCount, 0)
	}
	if status.IPDrawsRemaining == 0 && status.Eligible {
		status.Eligible = false
		status.Reason = "This IP address has reached today's draw limit"
	}

	draws, err := getWelfareWheelHistory(userID)
	if err != nil {
		return nil, err
	}
	status.History = draws
	return status, nil
}

func getWelfareWheelHistory(userID int) ([]WelfareWheelHistory, error) {
	var draws []WelfareWheelDraw
	if err := DB.Where("user_id = ?", userID).Order("created_at DESC").Limit(10).Find(&draws).Error; err != nil {
		return nil, err
	}
	history := make([]WelfareWheelHistory, len(draws))
	redemptionIDs := make([]int, 0, len(draws))
	manualDrawIndices := make(map[int64]int)
	for index, draw := range draws {
		history[index] = WelfareWheelHistory{DrawType: draw.DrawType, PrizeName: draw.PrizeName, PrizeQuota: draw.PrizeQuota, Won: draw.Won, CreatedAt: draw.CreatedAt}
		if draw.RedemptionID > 0 {
			redemptionIDs = append(redemptionIDs, draw.RedemptionID)
		} else if draw.Won {
			manualDrawIndices[draw.ID] = index
		}
	}
	if len(manualDrawIndices) > 0 {
		drawIDs := slices.Collect(maps.Keys(manualDrawIndices))
		var codes []WelfareWheelManualCode
		if err := DB.Select("draw_id", "code").Where("draw_id IN ?", drawIDs).Find(&codes).Error; err != nil {
			return nil, err
		}
		for _, code := range codes {
			history[manualDrawIndices[*code.DrawID]].RedemptionCode = code.Code
		}
	}
	if len(redemptionIDs) == 0 {
		return history, nil
	}
	var codes []Redemption
	if err := DB.Select("id", "key").Where("id IN ? AND reserved_user_id = ?", redemptionIDs, userID).Find(&codes).Error; err != nil {
		return nil, err
	}
	codeByID := make(map[int]string, len(codes))
	for _, code := range codes {
		codeByID[code.Id] = code.Key
	}
	for index, draw := range draws {
		if draw.RedemptionID > 0 {
			history[index].RedemptionCode = codeByID[draw.RedemptionID]
		}
	}
	return history, nil
}

func lockWelfareDailyIdentities(tx *gorm.DB, date string, identityHashes []string) error {
	identities := make([]WelfareWheelDailyIdentity, len(identityHashes))
	for index, identityHash := range identityHashes {
		identities[index] = WelfareWheelDailyIdentity{BusinessDate: date, IdentityHash: identityHash}
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&identities).Error; err != nil {
		return err
	}
	for index := range identities {
		identity := &identities[index]
		if err := lockForUpdate(tx).Where("business_date = ? AND identity_hash = ?", date, identity.IdentityHash).First(identity).Error; err != nil {
			return err
		}
		if identity.Used {
			return common.NewMessage("You have already used today's free draw")
		}
	}
	for index := range identities {
		if err := tx.Model(&identities[index]).Update("used", true).Error; err != nil {
			return err
		}
	}
	return nil
}

func reserveWelfareWheelIP(tx *gorm.DB, date, ipHash string) error {
	usage := WelfareWheelIPUsage{BusinessDate: date, IPHash: ipHash}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&usage).Error; err != nil {
		return err
	}
	if err := lockForUpdate(tx).Where("business_date = ? AND ip_hash = ?", date, ipHash).First(&usage).Error; err != nil {
		return err
	}
	if usage.DrawCount >= welfareWheelIPDailyLimit {
		return common.NewMessage("This IP address has reached today's draw limit")
	}
	result := tx.Model(&usage).Where("draw_count < ?", welfareWheelIPDailyLimit).
		UpdateColumn("draw_count", gorm.Expr("draw_count + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return common.NewMessage("This IP address has reached today's draw limit")
	}
	return nil
}

func secureWelfareRandomIndex(length int) (int, error) {
	if length <= 0 {
		return 0, common.NewMessage("The welfare wheel is currently unavailable")
	}
	value, err := rand.Int(rand.Reader, big.NewInt(int64(length)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

func reserveWelfarePrizeCode(tx *gorm.DB, userID int, stock welfareWheelStock, labels []string, weights map[string]int, now int64) (*welfareWheelPrizeCode, string, error) {
	weightedOrder, err := weightedWelfarePrizeOrder(labels, weights)
	if err != nil {
		return nil, "", err
	}
	for _, label := range weightedOrder {
		eligibleCodes := stock[label]
		for len(eligibleCodes) > 0 {
			index, err := secureWelfareRandomIndex(len(eligibleCodes))
			if err != nil {
				return nil, "", err
			}
			candidate := eligibleCodes[index]
			eligibleCodes[index] = eligibleCodes[len(eligibleCodes)-1]
			eligibleCodes = eligibleCodes[:len(eligibleCodes)-1]
			if candidate.manual.ID > 0 {
				err := lockForUpdate(tx).Select("id", "code").Where("id = ? AND draw_id IS NULL", candidate.manual.ID).First(&candidate.manual).Error
				if errors.Is(err, gorm.ErrRecordNotFound) {
					continue
				}
				if err != nil {
					return nil, "", err
				}
				return &candidate, label, nil
			}
			reservation := tx.Model(&Redemption{}).
				Where("id = ? AND status = ? AND reserved_user_id = 0 AND name = ? AND quota = ? AND (expired_time = 0 OR expired_time > ?)",
					candidate.redemption.Id, common.RedemptionCodeStatusEnabled, candidate.redemption.Name, candidate.redemption.Quota, now).
				Updates(map[string]any{"reserved_user_id": userID, "is_gift": true, "expired_time": 0})
			if reservation.Error != nil {
				return nil, "", reservation.Error
			}
			if reservation.RowsAffected == 1 {
				var reserved Redemption
				if err := tx.Select("id", "key", "quota").First(&reserved, candidate.redemption.Id).Error; err != nil {
					return nil, "", err
				}
				candidate.redemption = reserved
				return &candidate, label, nil
			}
		}
	}
	return nil, "", nil
}

func weightedWelfarePrizeOrder(labels []string, weights map[string]int) ([]string, error) {
	remaining := slices.Clone(labels)
	order := make([]string, 0, len(labels))
	for len(remaining) > 0 {
		totalWeight := 0
		for _, label := range remaining {
			weight := weights[label]
			if weight <= 0 {
				weight = 1
			}
			totalWeight += weight
		}
		roll, err := secureWelfareRandomIndex(totalWeight)
		if err != nil {
			return nil, err
		}
		selectedIndex := 0
		for index, label := range remaining {
			weight := weights[label]
			if weight <= 0 {
				weight = 1
			}
			if roll < weight {
				selectedIndex = index
				break
			}
			roll -= weight
		}
		order = append(order, remaining[selectedIndex])
		remaining = slices.Delete(remaining, selectedIndex, selectedIndex+1)
	}
	return order, nil
}

func DoWelfareWheelDraw(userID, requestSiteID int, drawType, clientIP string) (*WelfareWheelResult, error) {
	if drawType != welfareWheelDrawDaily && drawType != welfareWheelDrawInvite {
		return nil, common.NewMessage("Invalid draw type")
	}
	ipHash := welfareIPHash(clientIP)
	if ipHash == "" {
		return nil, common.NewMessage("The welfare wheel is currently unavailable")
	}
	now := time.Now()
	date := CheckinBusinessDate(now)
	result := &WelfareWheelResult{DrawType: drawType}
	err := DB.Transaction(func(tx *gorm.DB) error {
		// 与奖项保存按同一顺序锁定配置，避免使用正在调整的库存。
		config, err := getWelfareWheelConfiguration(lockForUpdate(tx))
		if err != nil {
			return err
		}
		requiredRechargeQuota, err := config.eligibility.requiredRechargeQuota()
		if err != nil {
			return err
		}
		if err := tx.Where("business_date < ?", date).Delete(&WelfareWheelDailyIdentity{}).Error; err != nil {
			return err
		}
		if err := tx.Where("business_date < ?", date).Delete(&WelfareWheelIPUsage{}).Error; err != nil {
			return err
		}
		var user User
		if err := lockForUpdate(tx).Select("id", "home_site_id", "email", "created_at", "status", "quota", "unpaid_quota_balance").
			Where("id = ? AND status = ?", userID, common.UserStatusEnabled).First(&user).Error; err != nil {
			return common.NewMessage("The welfare wheel is currently unavailable")
		}
		var paidRechargeQuota int
		if requiredRechargeQuota > 0 {
			paidRechargeQuota, err = welfarePaidRechargeTotal(tx, userID)
			if err != nil {
				return err
			}
		}
		stock, err := loadWelfareWheelStock(tx, now.Unix(), config.prizes, false)
		if err != nil {
			return err
		}
		labels, prizeWeights := welfarePrizeSelection(stock, config.prizes, config.prizesConfigured)
		eligible, reason := welfareEligibility(&user, requestSiteID, paidRechargeQuota, requiredRechargeQuota, config.eligibility.RequiredRegistrationDays, len(labels) > 0, now)
		if !eligible {
			return common.NewMessage(reason)
		}
		noPrizePercentage := config.noPrizePercentage
		if drawType == welfareWheelDrawDaily {
			identityHashes := welfareDailyIdentityHashes(user.Id, user.Email)
			if err := lockWelfareDailyIdentities(tx, date, identityHashes); err != nil {
				return err
			}
			resultSourceKey := welfareDailySourceKey(date, welfareAccountIdentityHash(user.Id))
			result.Segments, result.SegmentWeights = welfareWheelSegments(labels, prizeWeights, noPrizePercentage)
			if err := reserveWelfareWheelIP(tx, date, ipHash); err != nil {
				return err
			}
			return executeWelfareDraw(tx, result, resultSourceKey, userID, 0, drawType, date, ipHash, stock, labels, prizeWeights, noPrizePercentage, now.Unix())
		}

		var invitee User
		if err := lockForUpdate(welfareEligibleInvitees(tx, userID, now)).Select("id").Order("id ASC").First(&invitee).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return common.NewMessage("No invitation draw opportunities are available")
			}
			return err
		}
		resultSourceKey := welfareInviteSourceKey(invitee.Id)
		result.Segments, result.SegmentWeights = welfareWheelSegments(labels, prizeWeights, noPrizePercentage)
		if err := reserveWelfareWheelIP(tx, date, ipHash); err != nil {
			return err
		}
		return executeWelfareDraw(tx, result, resultSourceKey, userID, invitee.Id, drawType, date, ipHash, stock, labels, prizeWeights, noPrizePercentage, now.Unix())
	})
	if err != nil {
		return nil, err
	}
	if result.Won {
		RecordLog(userID, LogTypeSystem, common.NewMessage("Welfare wheel prize won: {{prize}}", map[string]any{"prize": result.PrizeName}))
	} else {
		RecordLog(userID, LogTypeSystem, common.NewMessage("Welfare wheel draw completed without a prize"))
	}
	return result, nil
}

func welfareWheelSegments(labels []string, weights map[string]int, noPrizePercentage int) ([]string, []int) {
	segments := make([]string, 0, len(labels)+1)
	segmentWeights := make([]int, 0, len(labels)+1)
	totalPrizeWeight := 0
	for _, label := range labels {
		weight := weights[label]
		if weight <= 0 {
			weight = 1
		}
		totalPrizeWeight += weight
	}
	if totalPrizeWeight == 0 {
		return []string{"No prize"}, []int{100}
	}
	segments = append(segments, "No prize")
	segmentWeights = append(segmentWeights, noPrizePercentage*totalPrizeWeight)
	for _, label := range labels {
		segments = append(segments, label)
		weight := weights[label]
		if weight <= 0 {
			weight = 1
		}
		segmentWeights = append(segmentWeights, (100-noPrizePercentage)*weight)
	}
	return segments, segmentWeights
}

func executeWelfareDraw(tx *gorm.DB, result *WelfareWheelResult, sourceKey string, userID, inviteeID int, drawType, date, ipHash string, stock welfareWheelStock, labels []string, weights map[string]int, noPrizePercentage int, now int64) error {
	if len(labels) == 0 {
		return common.NewMessage("The welfare wheel is currently unavailable")
	}
	roll, err := secureWelfareRandomIndex(10000)
	if err != nil {
		return err
	}
	draw := WelfareWheelDraw{
		UserID: userID, DrawType: drawType, BusinessDate: date, SourceKey: sourceKey,
		InviteeID: inviteeID, IPHash: ipHash, CreatedAt: now,
	}
	var manualID int64
	if roll >= noPrizePercentage*100 {
		prize, label, err := reserveWelfarePrizeCode(tx, userID, stock, labels, weights, now)
		if err != nil {
			return err
		}
		if prize == nil {
			draw.PrizeName = "No prize"
			result.PrizeName, result.SegmentIndex = "No prize", 0
			result.Segments = []string{"No prize"}
			result.SegmentWeights = []int{100}
		} else {
			prizeIndex := slices.Index(labels, label)
			draw.Won, draw.PrizeName, draw.PrizeQuota, draw.RedemptionID = true, label, prize.redemption.Quota, prize.redemption.Id
			result.Won, result.PrizeName, result.PrizeQuota, result.RedemptionCode = true, label, prize.redemption.Quota, prize.redemption.Key
			if prize.manual.ID > 0 {
				manualID = prize.manual.ID
				result.RedemptionCode = prize.manual.Code
			}
			result.SegmentIndex = prizeIndex + 1
		}
	} else {
		draw.PrizeName = "No prize"
		result.PrizeName, result.SegmentIndex = "No prize", 0
	}
	if err := tx.Create(&draw).Error; err != nil {
		return err
	}
	if manualID > 0 {
		claim := tx.Model(&WelfareWheelManualCode{}).Where("id = ? AND draw_id IS NULL", manualID).UpdateColumn("draw_id", draw.ID)
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			return common.NewMessage("The welfare wheel is currently unavailable")
		}
	}
	return nil
}
