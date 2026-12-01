package controller

import (
	"crypto/subtle"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const subsiteOAuthEnrollmentMaxAttempts = 5

type subsiteOAuthEnrollment struct {
	SiteID       int    `json:"site_id"`
	DomainScope  string `json:"domain_scope"`
	BrowserProof string `json:"browser_proof"`
	Version      string `json:"version"`
	Provider     string `json:"provider"`
	ClientConfig string `json:"client_config,omitempty"`
	Subject      string `json:"subject"`
	DisplayName  string `json:"display_name"`
	Affiliate    string `json:"affiliate,omitempty"`
	Email        string `json:"email,omitempty"`
	EmailSentAt  int64  `json:"email_sent_at,omitempty"`
	EmailCodeMAC string `json:"email_code_mac,omitempty"`
	Attempts     int    `json:"attempts,omitempty"`
}

type subsiteOAuthEnrollmentRequest struct {
	Token     string `json:"flow_token" binding:"required,len=43"`
	Email     string `json:"email" binding:"omitempty,max=254"`
	Code      string `json:"verification_code" binding:"omitempty,len=6"`
	Turnstile string `json:"turnstile" binding:"omitempty,max=2048"`
}

func verifySubsiteOAuthEnrollment(c *gin.Context, site *model.Subsite, token string) (subsiteOAuthEnrollment, *model.AuthFlow, model.AuthFlowMatch, bool) {
	var enrollment subsiteOAuthEnrollment
	match := model.AuthFlowMatch{Purpose: model.SubsiteOAuthEnrollmentPurpose, Intent: model.AuthFlowIntentLogin}
	if site == nil || !common.RegisterEnabled || !service.SubsiteAuthMailAvailable(site) {
		return enrollment, nil, match, false
	}
	flow, err := model.GetAuthFlow(token, match)
	browser, cookieErr := c.Cookie(subsiteOAuthCookie)
	if err != nil || cookieErr != nil || common.UnmarshalJsonStr(flow.Payload, &enrollment) != nil ||
		enrollment.SiteID != site.ID || !subsiteOAuthAvailable(site, enrollment.Provider) || enrollment.Version != site.OAuthConfigVersion(enrollment.Provider) ||
		(site.OAuthMode(enrollment.Provider) == service.SubsiteSecurityInherit && enrollment.ClientConfig != inheritedSubsiteOAuthVersion(enrollment.Provider)) ||
		enrollment.DomainScope != model.SubsiteAuthScope(c.Request.Context()) || enrollment.Attempts >= subsiteOAuthEnrollmentMaxAttempts ||
		subtle.ConstantTimeCompare([]byte(enrollment.BrowserProof), []byte(common.GenerateHMAC(browser))) != 1 {
		return enrollment, nil, match, false
	}
	return enrollment, flow, match, true
}

func SendSubsiteOAuthEnrollmentEmail(c *gin.Context) {
	setAuthNoStore(c)
	site := middleware.CurrentSubsite(c)
	var req subsiteOAuthEnrollmentRequest
	if c.ShouldBindJSON(&req) != nil {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	enrollment, flow, match, ok := verifySubsiteOAuthEnrollment(c, site, req.Token)
	if !ok || time.Now().Unix()-enrollment.EmailSentAt < 30 {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	if !middleware.VerifyTurnstileRequest(c, req.Turnstile) {
		return
	}
	email, err := service.ValidateAccountEmail(req.Email)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	enrollment.Email, enrollment.EmailSentAt, enrollment.EmailCodeMAC = email, time.Now().Unix(), ""
	payload, err := common.Marshal(enrollment)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	updated, err := model.UpdateAuthFlowPayload(req.Token, match, flow.Payload, string(payload))
	if err != nil || !updated {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	if model.IsEmailAlreadyTaken(email) {
		common.ApiSuccess(c, nil)
		return
	}
	code := common.GenerateVerificationCode(6)
	if err := deliverAccountEmailVerification(c, email, code); err != nil {
		common.ApiSuccess(c, nil)
		return
	}
	enrollment.EmailCodeMAC = subsiteOAuthEmailCodeMAC(req.Token, email, code)
	confirmed, err := common.Marshal(enrollment)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	if _, err := model.UpdateAuthFlowPayload(req.Token, match, string(payload), string(confirmed)); err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func CompleteSubsiteOAuthEnrollment(c *gin.Context) {
	setAuthNoStore(c)
	site := middleware.CurrentSubsite(c)
	var req subsiteOAuthEnrollmentRequest
	if c.ShouldBindJSON(&req) != nil || req.Code == "" {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	enrollment, flow, match, ok := verifySubsiteOAuthEnrollment(c, site, req.Token)
	if !ok || enrollment.Email == "" || enrollment.EmailCodeMAC == "" || model.NormalizeEmail(req.Email) != enrollment.Email ||
		time.Now().Unix()-enrollment.EmailSentAt >= int64(common.VerificationValidMinutes)*60 {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	enrollment.Attempts++
	payload, err := common.Marshal(enrollment)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	updated, err := model.UpdateAuthFlowPayload(req.Token, match, flow.Payload, string(payload))
	if err != nil || !updated {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return
	}
	if subtle.ConstantTimeCompare([]byte(enrollment.EmailCodeMAC), []byte(subsiteOAuthEmailCodeMAC(req.Token, enrollment.Email, req.Code))) != 1 {
		common.ApiErrorT(c, "Verification code is incorrect or has expired")
		return
	}
	var user *model.User
	name := []rune(enrollment.DisplayName)
	candidate := &model.User{Username: "oauth_" + common.GetRandomString(12), DisplayName: string(name[:min(len(name), 20)]), Email: enrollment.Email}
	_, err = model.ConsumeAuthFlowWithAction(req.Token, match, func(tx *gorm.DB, current *model.AuthFlow) error {
		if current.Payload != string(payload) {
			return model.ErrAuthFlowInvalid
		}
		var resolveErr error
		user, resolveErr = model.ResolveSubsiteOAuthUser(tx, site.ID, enrollment.Provider, enrollment.Version, enrollment.Subject, enrollment.Affiliate, candidate)
		return resolveErr
	})
	if err != nil {
		common.ApiErrorT(c, "Verification code is incorrect or has expired")
		return
	}
	if user == candidate {
		candidate.FinalizeOAuthUserCreation(0)
	}
	c.Set("login_method", "oauth:"+enrollment.Provider)
	setupLogin(user, nil, c)
}

func subsiteOAuthEmailCodeMAC(token, email, code string) string {
	return common.GenerateHMAC("subsite-oauth-email\x00" + token + "\x00" + email + "\x00" + code)
}
