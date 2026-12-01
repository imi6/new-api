package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	SubsiteSecurityInherit = "inherit"
	SubsiteSecurityOff     = "off"
	SubsiteSecurityCustom  = "custom"
)

func SubsiteSecurityMode(value string) string {
	if value == "" {
		return SubsiteSecurityInherit
	}
	return value
}

func SubsiteOAuthMode(value string) string {
	if value == SubsiteSecurityCustom || value == SubsiteSecurityInherit {
		return value
	}
	return SubsiteSecurityOff
}

func subsiteSecretCipher() (cipher.AEAD, error) {
	if os.Getenv("CRYPTO_SECRET") == "" && os.Getenv("SESSION_SECRET") == "" {
		return nil, model.ErrSubsiteConflict
	}
	key := sha256.Sum256([]byte("new-api/subsite/settings/v1\x00" + common.CryptoSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func SealSubsiteSecret(siteID int, kind, secret string) (string, error) {
	enc, err := subsiteSecretCipher()
	if err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(enc.Seal(nil, nil, []byte(secret), []byte(strconv.Itoa(siteID)+"/"+kind))), nil
}

func OpenSubsiteSecret(siteID int, kind, secret string) (string, error) {
	enc, err := subsiteSecretCipher()
	if err != nil {
		return "", err
	}
	data, err := base64.RawStdEncoding.DecodeString(secret)
	if err != nil {
		return "", model.ErrSubsiteConflict
	}
	plaintext, err := enc.Open(nil, nil, data, []byte(strconv.Itoa(siteID)+"/"+kind))
	if err != nil {
		return "", model.ErrSubsiteConflict
	}
	return string(plaintext), nil
}

func SubsiteSMTPHostAllowed(host string) bool {
	for value := range strings.SplitSeq(os.Getenv("SUBSITE_SMTP_HOSTS"), ",") {
		if allowed, ok := model.NormalizeSubsiteHost(value); ok && host == allowed {
			return true
		}
	}
	return false
}

func SubsiteAuthMailAvailable(site *model.Subsite) bool {
	if site != nil && site.MailMode == SubsiteSecurityOff {
		return false
	}
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	if common.OptionMap["EmailProvider"] == "resend" {
		return common.OptionMap["ResendApiKey"] != "" && common.OptionMap["ResendFrom"] != ""
	}
	return strings.TrimSpace(common.SMTPServer) != "" && (strings.TrimSpace(common.SMTPFrom) != "" || strings.TrimSpace(common.SMTPAccount) != "")
}

// SendSubsiteEmail 发送不携带账号认证凭证的站点邮件。
func SendSubsiteEmail(ctx context.Context, site *model.Subsite, subject, receiver, content string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if site == nil || SubsiteSecurityMode(site.MailMode) == SubsiteSecurityInherit {
		return common.SendEmailContext(ctx, subject, receiver, content)
	}
	if site.MailMode != SubsiteSecurityCustom || site.MailAddress == "" || site.MailAccount == "" || site.MailPassword == "" || !SubsiteSMTPHostAllowed(site.MailHost) {
		return model.ErrSubsiteConflict
	}
	address, err := mail.ParseAddress(receiver)
	if err != nil || address.Address != receiver {
		return model.ErrSubsiteInvalid
	}
	password, err := OpenSubsiteSecret(site.ID, "smtp", site.MailPassword)
	if err != nil {
		return err
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	protected := &protectedFetchDialer{
		resolver: net.DefaultResolver, dialContext: dialer.DialContext,
		getProtection: func() (*common.SSRFProtection, bool, error) {
			return &common.SSRFProtection{AllowedPorts: []int{465, 587}, ApplyIPFilterForDomain: true}, true, nil
		},
	}
	conn, err := protected.DialContext(ctx, "tcp", net.JoinHostPort(site.MailHost+".", strconv.Itoa(site.MailPort)))
	if err != nil {
		return model.ErrSubsiteConflict
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return model.ErrSubsiteConflict
		}
	}
	tlsConfig := &tls.Config{ServerName: site.MailHost, MinVersion: tls.VersionTLS12}
	if site.MailPort == 465 {
		secure := tls.Client(conn, tlsConfig)
		if err := secure.HandshakeContext(ctx); err != nil {
			return model.ErrSubsiteConflict
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, site.MailHost)
	if err != nil {
		return model.ErrSubsiteConflict
	}
	defer client.Close()
	if site.MailPort == 587 {
		if err := client.StartTLS(tlsConfig); err != nil {
			return model.ErrSubsiteConflict
		}
	}
	if err := client.Auth(smtp.PlainAuth("", site.MailAccount, password, site.MailHost)); err != nil {
		return model.ErrSubsiteConflict
	}
	if err := client.Mail(site.MailAddress); err != nil {
		return model.ErrSubsiteConflict
	}
	if err := client.Rcpt(receiver); err != nil {
		return model.ErrSubsiteConflict
	}
	writer, err := client.Data()
	if err != nil {
		return model.ErrSubsiteConflict
	}
	encodedSubject := base64.StdEncoding.EncodeToString([]byte(subject))
	if _, err := fmt.Fprintf(writer, "From: <%s>\r\nTo: <%s>\r\nSubject: =?UTF-8?B?%s?=\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n", site.MailAddress, receiver, encodedSubject, time.Now().Format(time.RFC1123Z), content); err != nil {
		return model.ErrSubsiteConflict
	}
	if err := writer.Close(); err != nil {
		return model.ErrSubsiteConflict
	}
	_ = client.Quit()
	return nil
}

func SubsiteTurnstileSettings(site *model.Subsite) (enabled bool, siteKey string) {
	if site != nil {
		switch site.TurnstileMode {
		case SubsiteSecurityOff:
			return false, ""
		case SubsiteSecurityCustom:
			return true, site.TurnstileSiteKey
		}
	}
	return common.TurnstileCheckEnabled, common.TurnstileSiteKey
}
