package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	subsitePasswordResetPurpose   = "subsite_password_reset"
	subsiteAccountRecoveryPurpose = "subsite_account_recovery"
	SubsiteRecoveryIssueAudit     = "user_recovery_issue"
	SubsiteRecoveryCompleteAudit  = "user_recovery_complete"
)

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

func createSubsitePasswordReset(tx *gorm.DB, ctx context.Context, user *User) (string, error) {
	request, ok := GetSubsiteRequest(ctx)
	if !ok || user == nil || user.Status != common.UserStatusEnabled || (request.Site != nil && user.HomeSiteID != request.Site.ID) {
		return "", ErrAuthFlowInvalid
	}
	token, _, err := createAuthFlowWithTx(tx, AuthFlowCreate{
		Purpose: subsitePasswordResetPurpose, Provider: subsitePasswordResetHostDigest(SubsiteAuthScope(ctx)), UserId: user.Id,
		Payload: strconv.FormatInt(user.AuthVersion, 10), ExpiresAt: time.Now().Add(time.Duration(common.VerificationValidMinutes) * time.Minute),
	})
	return token, err
}

func CancelSubsitePasswordReset(ctx context.Context, token string) {
	if scope := SubsiteAuthScope(ctx); scope != "" {
		_, _ = ConsumeAuthFlow(token, AuthFlowMatch{Purpose: subsitePasswordResetPurpose, Provider: subsitePasswordResetHostDigest(scope)})
	}
}

func ResetSubsitePassword(ctx context.Context, email, token, password string) error {
	request, ok := GetSubsiteRequest(ctx)
	if !ok {
		return ErrAuthFlowInvalid
	}
	match := AuthFlowMatch{Purpose: subsitePasswordResetPurpose, Provider: subsitePasswordResetHostDigest(SubsiteAuthScope(ctx))}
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
		if user.Status != common.UserStatusEnabled || NormalizeEmail(user.Email) != email ||
			strconv.FormatInt(user.AuthVersion, 10) != flow.Payload || (request.Site != nil && user.HomeSiteID != request.Site.ID) {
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
