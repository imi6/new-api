package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

var ErrSubsiteOAuthEmailRequired = errors.New("verified email required for subsite OAuth enrollment")

const SubsiteOAuthEnrollmentPurpose = "subsite_oauth_enrollment"
const SubsiteOAuthHandoffPurpose = "subsite_oauth_handoff"
const SubsiteOAuthBridgePurpose = "subsite_oauth_bridge"

// SubsiteOAuthLogin 记录登录时已验证的分站 OAuth 配置。
type SubsiteOAuthLogin struct {
	SiteID   int    `json:"site_id"`
	Provider string `json:"provider"`
	Version  string `json:"version"`
}

func (login SubsiteOAuthLogin) Matches(site *Subsite) bool {
	return site != nil && site.ID == login.SiteID && site.Status == SubsiteActive &&
		login.Version != "" && site.OAuthConfigVersion(login.Provider) == login.Version
}

func (site *Subsite) OAuthMode(provider string) string {
	switch provider {
	case "github":
		return site.GitHubMode
	case "google":
		return site.GoogleMode
	case "oidc":
		return site.OIDCMode
	case "linuxdo":
		return site.LinuxDOMode
	case "wechat":
		return site.WeChatMode
	case "dingtalk":
		return site.DingTalkMode
	default:
		return ""
	}
}

func (site *Subsite) OAuthClient(provider string) (id, secret string) {
	switch provider {
	case "github":
		if site.GitHubMode == "custom" {
			return site.GitHubClientID, site.GitHubClientSecret
		}
	case "google":
		if site.GoogleMode == "custom" {
			return site.GoogleClientID, site.GoogleClientSecret
		}
	case "oidc":
		if site.OIDCMode == "custom" {
			return site.OIDCClientID, site.OIDCClientSecret
		}
	case "linuxdo":
		if site.LinuxDOMode == "custom" {
			return site.LinuxDOClientID, site.LinuxDOClientSecret
		}
	case "wechat":
		if site.WeChatMode == "custom" {
			return site.WeChatClientID, site.WeChatClientSecret
		}
	case "dingtalk":
		if site.DingTalkMode == "custom" {
			return site.DingTalkClientID, site.DingTalkClientSecret
		}
	}
	return "", ""
}

func (site *Subsite) OAuthConfigVersion(provider string) string {
	if site.OAuthMode(provider) == "inherit" {
		return "inherit/" + strconv.FormatInt(site.OAuthRevision, 10)
	}
	id, secret := site.OAuthClient(provider)
	if id == "" || secret == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(provider + "\x00" + id + "\x00" + secret + "\x00" + strconv.FormatInt(site.OAuthRevision, 10)))
	return hex.EncodeToString(digest[:])
}

// SubsiteOAuthIdentity 关联经服务端验证的 OAuth 标识与分站账号。
type SubsiteOAuthIdentity struct {
	ID       int    `gorm:"primaryKey"`
	SiteID   int    `gorm:"not null;uniqueIndex:uq_subsite_oauth_identity,priority:1"`
	Provider string `gorm:"size:16;not null;uniqueIndex:uq_subsite_oauth_identity,priority:2;uniqueIndex:uq_subsite_oauth_user,priority:2"`
	Subject  string `gorm:"size:64;not null;uniqueIndex:uq_subsite_oauth_identity,priority:3"`
	UserID   int    `gorm:"not null;uniqueIndex:uq_subsite_oauth_user,priority:1"`
}

func ResolveSubsiteOAuthUser(tx *gorm.DB, siteID int, provider, settingsVersion, subject, affiliate string, newUser *User) (*User, error) {
	if subject == "" || len(subject) > 64 || settingsVersion == "" {
		return nil, ErrSubsiteInvalid
	}
	var site Subsite
	if err := lockForUpdate(tx).First(&site, siteID).Error; err != nil {
		return nil, err
	}
	if site.OAuthConfigVersion(provider) != settingsVersion || site.Status != SubsiteActive {
		return nil, ErrSubsiteConflict
	}
	var identity SubsiteOAuthIdentity
	if err := tx.Where("site_id = ? AND provider = ? AND subject = ?", siteID, provider, subject).Take(&identity).Error; err == nil {
		var user User
		if err := tx.Where("id = ? AND home_site_id = ? AND status = ? AND role = ?", identity.UserID, siteID, common.UserStatusEnabled, common.RoleCommonUser).Take(&user).Error; err != nil {
			return nil, err
		}
		return &user, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if !common.RegisterEnabled {
		return nil, ErrSubsiteInvalid
	}
	if newUser == nil || NormalizeEmail(newUser.Email) == "" {
		return nil, ErrSubsiteOAuthEmailRequired
	}
	newUser.HomeSiteID = siteID
	newUser.Role = common.RoleCommonUser
	newUser.Status = common.UserStatusEnabled
	if affiliate != "" {
		inviterID, err := getUserIdByAffCodeForSite(tx, affiliate, siteID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		newUser.InviterId = inviterID
	}
	if err := newUser.InsertWithTx(tx, 0); err != nil {
		return nil, err
	}
	return newUser, tx.Create(&SubsiteOAuthIdentity{SiteID: siteID, Provider: provider, Subject: subject, UserID: newUser.Id}).Error
}

func CreateSubsiteOAuthEnrollment(tx *gorm.DB, payload string, expiresAt time.Time) (string, error) {
	token, _, err := createAuthFlowWithTx(tx, AuthFlowCreate{Purpose: SubsiteOAuthEnrollmentPurpose, Intent: AuthFlowIntentLogin, Payload: payload, ExpiresAt: expiresAt})
	return token, err
}

func CreateSubsiteOAuthContinuation(tx *gorm.DB, purpose, provider, payload string, expiresAt time.Time) (string, error) {
	token, _, err := createAuthFlowWithTx(tx, AuthFlowCreate{Purpose: purpose, Provider: provider, Intent: AuthFlowIntentLogin, Payload: payload, ExpiresAt: expiresAt})
	return token, err
}
