package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	subsitePasswordResetPurpose    = "subsite_password_reset"
	subsitePasswordReset2FAPurpose = "subsite_password_reset_2fa"
	subsiteAccountRecoveryPurpose  = "subsite_account_recovery"
	SubsiteRecoveryIssueAudit      = "user_recovery_issue"
	SubsiteRecoveryCompleteAudit   = "user_recovery_complete"
)

var ErrSubsitePasswordResetRequiresTwoFA = errors.New("subsite password reset requires two-factor authentication")

type subsiteRequestKey struct{}

// SubsiteRequest 是入口解析后的请求信息。站点为空时表示主站。
type SubsiteRequest struct {
	Host            string
	Site            *Subsite
	Domain          *SubsiteDomain
	CommerceEnabled bool
}

func WithSubsiteRequest(ctx context.Context, request SubsiteRequest) context.Context {
	return context.WithValue(ctx, subsiteRequestKey{}, request)
}

func GetSubsiteRequest(ctx context.Context) (SubsiteRequest, bool) {
	request, ok := ctx.Value(subsiteRequestKey{}).(SubsiteRequest)
	return request, ok
}

// SubsiteAuthScope 将自定义域名的凭证限定在本次域名授权期间。
func SubsiteAuthScope(ctx context.Context) string {
	request, _ := GetSubsiteRequest(ctx)
	if request.Domain == nil || request.Domain.Platform {
		return request.Host
	}
	return request.Domain.authScope()
}

// SubsiteVerificationKey 把验证码限定在签发时的受信域名。
func SubsiteVerificationKey(ctx context.Context, key string) string {
	if scope := SubsiteAuthScope(ctx); scope != "" {
		return scope + "\x00" + key
	}
	return key
}

func CreateSubsitePasswordReset(ctx context.Context, user *User) (string, error) {
	return createSubsitePasswordReset(DB.WithContext(ctx), ctx, user)
}

func (site *Subsite) PasswordResetRequiresTwoFA() bool {
	return site != nil && site.MailMode == "custom"
}

func subsitePasswordResetFlowPurpose(site *Subsite) string {
	if site.PasswordResetRequiresTwoFA() {
		return subsitePasswordReset2FAPurpose
	}
	return subsitePasswordResetPurpose
}

func createSubsitePasswordReset(tx *gorm.DB, ctx context.Context, user *User) (string, error) {
	request, ok := GetSubsiteRequest(ctx)
	if !ok || user == nil || user.Status != common.UserStatusEnabled || (request.Site != nil && user.HomeSiteID != request.Site.ID) {
		return "", ErrAuthFlowInvalid
	}
	purpose := subsitePasswordResetFlowPurpose(request.Site)
	if purpose == subsitePasswordReset2FAPurpose {
		factor, err := getTwoFAByUserIDWithTx(tx, user.Id)
		if err != nil {
			return "", err
		}
		if factor == nil || !factor.IsEnabled {
			return "", ErrSubsitePasswordResetRequiresTwoFA
		}
	}
	token, _, err := createAuthFlowWithTx(tx, AuthFlowCreate{
		Purpose: purpose, Provider: subsitePasswordResetHostDigest(SubsiteAuthScope(ctx)), UserId: user.Id,
		Payload: strconv.FormatInt(user.AuthVersion, 10), ExpiresAt: time.Now().Add(time.Duration(common.VerificationValidMinutes) * time.Minute),
	})
	return token, err
}

func CancelSubsitePasswordReset(ctx context.Context, token string) {
	if scope := SubsiteAuthScope(ctx); scope != "" {
		request, _ := GetSubsiteRequest(ctx)
		_, _ = ConsumeAuthFlow(token, AuthFlowMatch{Purpose: subsitePasswordResetFlowPurpose(request.Site), Provider: subsitePasswordResetHostDigest(scope)})
	}
}

func ResetSubsitePassword(ctx context.Context, email, token, password string, verifyTwoFA func(userID int) error) error {
	request, ok := GetSubsiteRequest(ctx)
	if !ok {
		return ErrAuthFlowInvalid
	}
	match := AuthFlowMatch{Purpose: subsitePasswordResetPurpose, Provider: subsitePasswordResetHostDigest(SubsiteAuthScope(ctx))}
	grant, err := GetAuthFlow(token, match)
	// 邮件发送方式可变更，因此兑换时以令牌签发时的用途为准。
	if request.Site != nil && errors.Is(err, ErrAuthFlowInvalid) {
		match.Purpose = subsitePasswordReset2FAPurpose
		grant, err = GetAuthFlow(token, match)
	}
	if err != nil {
		return err
	}
	matchesUser := func(user *User) bool {
		return user.Status == common.UserStatusEnabled && NormalizeEmail(user.Email) == email &&
			strconv.FormatInt(user.AuthVersion, 10) == grant.Payload && (request.Site == nil || user.HomeSiteID == request.Site.ID)
	}
	if match.Purpose == subsitePasswordReset2FAPurpose {
		var user User
		if err := DB.WithContext(ctx).First(&user, grant.UserId).Error; err != nil {
			return err
		}
		if !matchesUser(&user) {
			return ErrAuthFlowInvalid
		}
		if verifyTwoFA == nil {
			return ErrSubsitePasswordResetRequiresTwoFA
		}
		// 使用现有 2FA 校验计数器。失败计数不随重置事务回滚。
		if err := verifyTwoFA(user.Id); err != nil {
			return err
		}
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
		if !matchesUser(&user) {
			return ErrAuthFlowInvalid
		}
		return resetSubsiteUserPassword(tx, &user, hashedPassword)
	})
	if err != nil {
		return err
	}
	publishSubsitePasswordReset(flow.UserId)
	return nil
}

func resetSubsiteUserPassword(tx *gorm.DB, user *User, hashedPassword string) error {
	nextAuthVersion, err := IncrementUserAuthVersionWithTx(tx, user.Id)
	if err != nil {
		return err
	}
	if err := tx.Model(user).Update("password", hashedPassword).Error; err != nil {
		return err
	}
	return revokeStaleUserSessionsWithTx(tx, user.Id, nextAuthVersion, "password_reset")
}

func SetSubsiteMemberStatus(tx *gorm.DB, siteID, userID, status int) error {
	var user User
	if err := lockForUpdate(tx).Where("id = ? AND home_site_id = ? AND role = ?", userID, siteID, common.RoleCommonUser).
		Select("id", "status").First(&user).Error; err != nil {
		return err
	}
	if user.Status == status {
		return nil
	}
	nextAuthVersion, err := IncrementUserAuthVersionWithTx(tx, user.Id)
	if err != nil {
		return err
	}
	if err := tx.Model(&user).Update("status", status).Error; err != nil {
		return err
	}
	return revokeStaleUserSessionsWithTx(tx, user.Id, nextAuthVersion, "user_status_changed")
}

func publishSubsitePasswordReset(userID int) {
	if err := PublishUserAuthCache(userID); err != nil {
		// 认证版本围栏已在提交前写入。缓存刷新失败时仍返回本次生成的密码。
		common.SysLog(common.LogText("failed to publish user authentication cache after password reset: %d", userID))
	}
}

func subsitePasswordResetHostDigest(host string) string {
	digest := sha256.Sum256([]byte(host))
	return hex.EncodeToString(digest[:])
}
