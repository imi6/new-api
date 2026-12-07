package model

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const SubsiteAccountRecoveryTTL = 10 * time.Minute

func IssueOwnedSubsitePasswordReset(ctx context.Context, siteID, userID, actorID int) (*Subsite, *SubsiteDomain, *User, string, error) {
	var site Subsite
	var domain SubsiteDomain
	var user User
	var token string
	err := MutateSubsite(ctx, siteID, actorID, true, "user_reset_email", userID, func(tx *gorm.DB, current *Subsite) error {
		if current.Status != SubsiteActive || current.MailMode == "off" {
			return ErrSubsiteConflict
		}
		site = *current
		if err := lockForUpdate(tx).Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", userID, siteID, common.UserStatusEnabled, common.RoleCommonUser).First(&user).Error; err != nil {
			return err
		}
		if NormalizeEmail(user.Email) == "" {
			return ErrSubsiteInvalid
		}
		// 分站注册和邮箱变更流程均验证邮箱所有权，主站管理员编辑不会写入邮箱。
		if err := ensureEmailAvailableWithTx(tx, user.Email, user.Id); err != nil {
			return err
		}
		preferred, err := PreferredSubsiteDomain(tx, current)
		if err != nil {
			return err
		}
		domain = *preferred
		var count int64
		if err := tx.Model(&AuthFlow{}).Where("user_id = ? AND purpose IN ? AND created_at > ?", userID,
			[]string{subsitePasswordResetPurpose, subsitePasswordReset2FAPurpose}, time.Now().Add(-time.Minute)).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrSubsiteConflict
		}
		target := WithSubsiteRequest(ctx, SubsiteRequest{Site: &site, Domain: &domain, Host: domain.Host})
		token, err = createSubsitePasswordReset(tx, target, &user)
		return err
	})
	if err != nil {
		return nil, nil, nil, "", err
	}
	return &site, &domain, &user, token, nil
}

func IssueSubsiteAccountRecovery(ctx context.Context, siteID, userID, actorID int, reference string) (*User, string, time.Time, error) {
	request, ok := GetSubsiteRequest(ctx)
	reference = strings.TrimSpace(reference)
	if !ok || request.Site != nil || request.Host == "" || siteID <= 0 || userID <= 0 || actorID <= 0 ||
		reference == "" || utf8.RuneCountInString(reference) > 128 || strings.ContainsFunc(reference, unicode.IsControl) {
		return nil, "", time.Time{}, ErrSubsiteInvalid
	}
	var user User
	var token string
	var expiresAt time.Time
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockForUpdate(tx).Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", userID, siteID, common.UserStatusEnabled, common.RoleCommonUser).First(&user).Error; err != nil {
			return err
		}
		email := strings.TrimSpace(user.Email)
		recipient, err := mail.ParseAddress(email)
		if err != nil || recipient.Address != email {
			return ErrSubsiteInvalid
		}
		if err := ensureEmailAvailableWithTx(tx, email, user.Id); err != nil {
			if errors.Is(err, ErrEmailAlreadyTaken) {
				return ErrSubsiteInvalid
			}
			return err
		}
		var pendingCount int64
		now := time.Now()
		if err := tx.Model(&AuthFlow{}).Where("user_id = ? AND purpose = ? AND payload = ? AND consumed_at IS NULL AND expires_at > ?",
			userID, subsiteAccountRecoveryPurpose, subsiteRecoveryPayload(&user), now).Count(&pendingCount).Error; err != nil {
			return err
		}
		if pendingCount != 0 {
			return ErrSubsiteConflict
		}
		expiresAt = now.Add(SubsiteAccountRecoveryTTL)
		token, _, err = createAuthFlowWithTx(tx, AuthFlowCreate{
			Purpose: subsiteAccountRecoveryPurpose, Provider: subsitePasswordResetHostDigest(request.Host), UserId: userID,
			Payload: subsiteRecoveryPayload(&user), ExpiresAt: expiresAt,
		})
		if err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: siteID, ActorID: actorID, Action: SubsiteRecoveryIssueAudit, SubjectID: userID, VerificationReference: reference}).Error
	})
	if err != nil {
		return nil, "", time.Time{}, err
	}
	return &user, token, expiresAt, nil
}

func CancelSubsiteAccountRecovery(ctx context.Context, token string) error {
	request, ok := GetSubsiteRequest(ctx)
	if !ok || request.Site != nil || request.Host == "" {
		return ErrAuthFlowInvalid
	}
	_, err := ConsumeAuthFlow(token, AuthFlowMatch{Purpose: subsiteAccountRecoveryPurpose, Provider: subsitePasswordResetHostDigest(request.Host)})
	return err
}

func ResetSubsitePasswordByRecovery(ctx context.Context, token, password string) error {
	request, ok := GetSubsiteRequest(ctx)
	if !ok || request.Site != nil || request.Host == "" {
		return ErrAuthFlowInvalid
	}
	match := AuthFlowMatch{Purpose: subsiteAccountRecoveryPurpose, Provider: subsitePasswordResetHostDigest(request.Host)}
	if _, err := GetAuthFlow(token, match); err != nil {
		return err
	}
	hashedPassword, err := common.HashAccountPassword(password)
	if err != nil {
		return err
	}
	flow, err := ConsumeAuthFlowWithAction(token, match, func(tx *gorm.DB, flow *AuthFlow) error {
		var user User
		if err := lockForUpdate(tx).First(&user, flow.UserId).Error; err != nil {
			return err
		}
		if user.HomeSiteID <= 0 || user.Status != common.UserStatusEnabled || user.Role != common.RoleCommonUser || flow.Payload != subsiteRecoveryPayload(&user) {
			return ErrAuthFlowInvalid
		}
		if err := resetSubsiteUserPassword(tx, &user, hashedPassword); err != nil {
			return err
		}
		return tx.Create(&SubsiteAudit{SiteID: user.HomeSiteID, ActorID: user.Id, Action: SubsiteRecoveryCompleteAudit, SubjectID: user.Id}).Error
	})
	if err != nil {
		return err
	}
	publishSubsitePasswordReset(flow.UserId)
	return nil
}

func subsiteRecoveryPayload(user *User) string {
	return strconv.Itoa(user.HomeSiteID) + "/" + strconv.FormatInt(user.AuthVersion, 10) + "/" + subsitePasswordResetHostDigest(NormalizeEmail(user.Email))
}
