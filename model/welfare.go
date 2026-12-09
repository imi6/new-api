package model

import (
	"crypto/rand"
	"errors"
	"math"
	"math/big"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	welfareWheelPrizePrefix       = "转盘奖品:"
	welfareWheelRequiredDays      = 7
	welfareWheelRequiredRecharge  = 300
	welfareWheelIPDailyLimit      = 2
	welfareWheelNoPrizeBasisPoint = 5000
	welfareWheelDrawDaily         = "daily"
	welfareWheelDrawInvite        = "invite"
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
	PrizeLabels              []string              `json:"prize_labels"`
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
}

func welfareRequiredRechargeQuota() (int, error) {
	if common.QuotaPerUnit <= 0 || math.IsInf(common.QuotaPerUnit, 0) || math.IsNaN(common.QuotaPerUnit) {
		return 0, errors.New("invalid quota conversion setting")
	}
	return common.WalletQuotaFromDecimalStrict(
		decimal.NewFromInt(welfareWheelRequiredRecharge).Mul(decimal.NewFromFloat(common.QuotaPerUnit)),
	)
}

func welfarePrizeLabel(name string) string {
	label, found := strings.CutPrefix(strings.TrimSpace(name), welfareWheelPrizePrefix)
	if !found {
		return ""
	}
	return strings.TrimSpace(label)
}

func welfarePrizeStock(tx *gorm.DB, now int64) ([]Redemption, error) {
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
		Where("created_at > 0 AND created_at < ? AND paid_quota_consumed > 0", now.Add(-time.Duration(welfareWheelRequiredDays)*24*time.Hour).Unix()).
		Where("id NOT IN (?)", usedInvites)
}

func welfareInviteDrawCount(tx *gorm.DB, userID int, now time.Time) (int, error) {
	var count int64
	err := welfareEligibleInvitees(tx, userID, now).Count(&count).Error
	return int(count), err
}

func welfareAccountAgeDays(createdAt int64, now time.Time) int {
	if createdAt <= 0 {
		return welfareWheelRequiredDays
	}
	days := int(now.Sub(time.Unix(createdAt, 0)).Hours() / 24)
	return max(days, 0)
}

func welfarePaidRechargeTotal(tx *gorm.DB, userID int) (int, error) {
	return subsiteApplicationRechargeTotal(tx, userID)
}

func welfareEligibility(user *User, requestSiteID, paidRechargeQuota, requiredRechargeQuota int, hasPrizes bool, now time.Time) (bool, string, int) {
	if requestSiteID != 0 || user.HomeSiteID != 0 {
		return false, "This activity is available to main-site accounts only", welfareAccountAgeDays(user.CreatedAt, now)
	}
	if !hasPrizes {
		return false, "The welfare wheel is waiting for prize codes", welfareAccountAgeDays(user.CreatedAt, now)
	}
	registrationDays := welfareAccountAgeDays(user.CreatedAt, now)
	if user.CreatedAt <= 0 || now.Sub(time.Unix(user.CreatedAt, 0)) <= time.Duration(welfareWheelRequiredDays)*24*time.Hour {
		return false, "Your account must be registered for more than 7 days to participate", registrationDays
	}
	if paidRechargeQuota <= requiredRechargeQuota {
		return false, "Make successful payments totaling more than $300 to participate", registrationDays
	}
	return true, "", registrationDays
}

func GetWelfareWheelStatus(userID, requestSiteID int, clientIP string) (*WelfareWheelStatus, error) {
	now := time.Now()
	date := CheckinBusinessDate(now)
	requiredRechargeQuota, err := welfareRequiredRechargeQuota()
	if err != nil {
		return nil, err
	}
	var user User
	if err := DB.Select("id", "home_site_id", "role", "email", "created_at").First(&user, userID).Error; err != nil {
		return nil, err
	}
	status := &WelfareWheelStatus{
		RequiredRegistrationDays: welfareWheelRequiredDays,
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
	codes, err := welfarePrizeStock(DB, now.Unix())
	if err != nil {
		return nil, err
	}
	status.PrizeLabels = welfarePrizeLabels(codes)
	status.Enabled = len(status.PrizeLabels) > 0 && requestSiteID == 0 && user.HomeSiteID == 0
	status.Eligible, status.Reason, status.RegistrationDays = welfareEligibility(&user, requestSiteID, paidRechargeQuota, requiredRechargeQuota, status.Enabled, now)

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
	for index, draw := range draws {
		history[index] = WelfareWheelHistory{DrawType: draw.DrawType, PrizeName: draw.PrizeName, PrizeQuota: draw.PrizeQuota, Won: draw.Won, CreatedAt: draw.CreatedAt}
		if draw.RedemptionID > 0 {
			redemptionIDs = append(redemptionIDs, draw.RedemptionID)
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
		history[index].RedemptionCode = codeByID[draw.RedemptionID]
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

func reserveWelfarePrizeCode(tx *gorm.DB, userID int, codes []Redemption, labels []string, now int64) (*Redemption, string, error) {
	remainingLabels := slices.Clone(labels)
	for len(remainingLabels) > 0 {
		labelIndex, err := secureWelfareRandomIndex(len(remainingLabels))
		if err != nil {
			return nil, "", err
		}
		label := remainingLabels[labelIndex]
		remainingLabels = slices.Delete(remainingLabels, labelIndex, labelIndex+1)
		eligibleCodes := make([]Redemption, 0, len(codes))
		for _, code := range codes {
			if welfarePrizeLabel(code.Name) == label {
				eligibleCodes = append(eligibleCodes, code)
			}
		}
		for len(eligibleCodes) > 0 {
			index, err := secureWelfareRandomIndex(len(eligibleCodes))
			if err != nil {
				return nil, "", err
			}
			candidate := eligibleCodes[index]
			eligibleCodes[index] = eligibleCodes[len(eligibleCodes)-1]
			eligibleCodes = eligibleCodes[:len(eligibleCodes)-1]
			reservation := tx.Model(&Redemption{}).
				Where("id = ? AND status = ? AND reserved_user_id = 0 AND name = ? AND quota = ? AND (expired_time = 0 OR expired_time > ?)",
					candidate.Id, common.RedemptionCodeStatusEnabled, candidate.Name, candidate.Quota, now).
				Updates(map[string]any{"reserved_user_id": userID, "is_gift": true, "expired_time": 0})
			if reservation.Error != nil {
				return nil, "", reservation.Error
			}
			if reservation.RowsAffected == 1 {
				var reserved Redemption
				if err := tx.Select("id", "key", "name", "quota", "reserved_user_id", "is_gift").First(&reserved, candidate.Id).Error; err != nil {
					return nil, "", err
				}
				return &reserved, label, nil
			}
		}
	}
	return nil, "", nil
}

func DoWelfareWheelDraw(userID, requestSiteID int, drawType, clientIP string) (*WelfareWheelResult, error) {
	if drawType != welfareWheelDrawDaily && drawType != welfareWheelDrawInvite {
		return nil, common.NewMessage("Invalid draw type")
	}
	ipHash := welfareIPHash(clientIP)
	if ipHash == "" {
		return nil, common.NewMessage("The welfare wheel is currently unavailable")
	}
	requiredRechargeQuota, err := welfareRequiredRechargeQuota()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	date := CheckinBusinessDate(now)
	result := &WelfareWheelResult{DrawType: drawType}
	err := DB.Transaction(func(tx *gorm.DB) error {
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
		paidRechargeQuota, err := welfarePaidRechargeTotal(tx, userID)
		if err != nil {
			return err
		}
		codes, err := welfarePrizeStock(tx, now.Unix())
		if err != nil {
			return err
		}
		labels := welfarePrizeLabels(codes)
		eligible, reason, _ := welfareEligibility(&user, requestSiteID, paidRechargeQuota, requiredRechargeQuota, len(labels) > 0, now)
		if !eligible {
			return common.NewMessage(reason)
		}
		if drawType == welfareWheelDrawDaily {
			identityHashes := welfareDailyIdentityHashes(user.Id, user.Email)
			if err := lockWelfareDailyIdentities(tx, date, identityHashes); err != nil {
				return err
			}
			resultSourceKey := welfareDailySourceKey(date, welfareAccountIdentityHash(user.Id))
			result.Segments = welfareWheelSegments(labels)
			if err := reserveWelfareWheelIP(tx, date, ipHash); err != nil {
				return err
			}
			return executeWelfareDraw(tx, result, resultSourceKey, userID, 0, drawType, date, ipHash, codes, labels, now.Unix())
		}

		var invitee User
		if err := lockForUpdate(welfareEligibleInvitees(tx, userID, now)).Select("id").Order("id ASC").First(&invitee).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return common.NewMessage("No invitation draw opportunities are available")
			}
			return err
		}
		resultSourceKey := welfareInviteSourceKey(invitee.Id)
		result.Segments = welfareWheelSegments(labels)
		if err := reserveWelfareWheelIP(tx, date, ipHash); err != nil {
			return err
		}
		return executeWelfareDraw(tx, result, resultSourceKey, userID, invitee.Id, drawType, date, ipHash, codes, labels, now.Unix())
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

func welfareWheelSegments(labels []string) []string {
	segments := make([]string, 0, len(labels)*2)
	for range len(labels) {
		segments = append(segments, "No prize")
	}
	segments = append(segments, labels...)
	return segments
}

func executeWelfareDraw(tx *gorm.DB, result *WelfareWheelResult, sourceKey string, userID, inviteeID int, drawType, date, ipHash string, codes []Redemption, labels []string, now int64) error {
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
	if roll >= welfareWheelNoPrizeBasisPoint {
		prize, label, err := reserveWelfarePrizeCode(tx, userID, codes, labels, now)
		if err != nil {
			return err
		}
		if prize == nil {
			segmentIndex, err := secureWelfareRandomIndex(len(labels))
			if err != nil {
				return err
			}
			draw.PrizeName = "No prize"
			result.PrizeName, result.SegmentIndex = "No prize", segmentIndex
		} else {
			prizeIndex := slices.Index(labels, label)
			draw.Won, draw.PrizeName, draw.PrizeQuota, draw.RedemptionID = true, label, prize.Quota, prize.Id
			result.Won, result.PrizeName, result.PrizeQuota, result.RedemptionCode = true, label, prize.Quota, prize.Key
			result.SegmentIndex = len(labels) + prizeIndex
		}
	} else {
		segmentIndex, err := secureWelfareRandomIndex(len(labels))
		if err != nil {
			return err
		}
		draw.PrizeName = "No prize"
		result.PrizeName, result.SegmentIndex = "No prize", segmentIndex
	}
	if err := tx.Create(&draw).Error; err != nil {
		return err
	}
	return nil
}
