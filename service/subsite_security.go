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

// SendSubsiteEmail 按站点配置投递邮件。自定义通道的恢复链接必须绑定独立的账号验证。
func SendSubsiteEmail(ctx context.Context, site *model.Subsite, subject, receiver, content string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if site == nil || SubsiteSecurityMode(site.MailMode) == SubsiteSecurityInherit {
		return common.SendEmailContext(ctx, subject, receiver, content)
	}
	host, validHost := model.NormalizeSubsiteHost(site.MailHost)
	if !validHost || site.MailMode != SubsiteSecurityCustom || (site.MailPort != 465 && site.MailPort != 587) ||
		site.MailAddress == "" || site.MailAccount == "" || site.MailPassword == "" {
		return common.NewMessage("Save a complete SMTP configuration before sending email.")
	}
	address, err := mail.ParseAddress(receiver)
	if err != nil || address.Address != receiver {
		return common.NewMessage("Invalid email address")
	}
	password, err := OpenSubsiteSecret(site.ID, "smtp", site.MailPassword)
	if err != nil {
		return common.NewMessage("Could not read the saved SMTP password. Enter it again and save changes.")
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	protected := &protectedFetchDialer{
		resolver: net.DefaultResolver, dialContext: dialer.DialContext,
		getProtection: func() (*common.SSRFProtection, bool, error) {
			return &common.SSRFProtection{
				AllowedPorts:           []int{465, 587},
				ApplyIPFilterForDomain: true,
				// 拦截可将流量转发到 IPv4 地址的本地转换与隧道网段。
				IpList: []string{"64:ff9b:1::/48", "2002::/16"},
			}, true, nil
		},
	}
	conn, err := protected.DialContext(ctx, "tcp", net.JoinHostPort(host+".", strconv.Itoa(site.MailPort)))
	if err != nil {
		return common.NewMessage("Could not connect to the SMTP server. Check the hostname, port, and server network access.")
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return common.NewMessage("Could not connect to the SMTP server. Check the hostname, port, and server network access.")
		}
	}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if site.MailPort == 465 {
		secure := tls.Client(conn, tlsConfig)
		if err := secure.HandshakeContext(ctx); err != nil {
			return common.NewMessage("Could not establish a secure SMTP connection. Check the port and TLS certificate.")
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return common.NewMessage("Could not connect to the SMTP server. Check the hostname, port, and server network access.")
	}
	defer client.Close()
	if site.MailPort == 587 {
		if err := client.StartTLS(tlsConfig); err != nil {
			return common.NewMessage("Could not establish a secure SMTP connection. Check the port and TLS certificate.")
		}
	}
	if err := client.Auth(smtp.PlainAuth("", site.MailAccount, password, host)); err != nil {
		return common.NewMessage("SMTP authentication failed. Check the account and password or API token.")
	}
	if err := client.Mail(site.MailAddress); err != nil {
		return common.NewMessage("SMTP sender check failed. Check the sender address and verified domain.")
	}
	if err := client.Rcpt(receiver); err != nil {
		return common.NewMessage("SMTP recipient check failed. Check that your account email is allowed by the provider.")
	}
	writer, err := client.Data()
	if err != nil {
		return common.NewMessage("The SMTP server did not accept the email. Check the provider's sending restrictions.")
	}
	encodedSubject := base64.StdEncoding.EncodeToString([]byte(subject))
	if _, err := fmt.Fprintf(writer, "From: <%s>\r\nTo: <%s>\r\nSubject: =?UTF-8?B?%s?=\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n", site.MailAddress, receiver, encodedSubject, time.Now().Format(time.RFC1123Z), content); err != nil {
		return common.NewMessage("The SMTP server did not accept the email. Check the provider's sending restrictions.")
	}
	if err := writer.Close(); err != nil {
		return common.NewMessage("The SMTP server did not accept the email. Check the provider's sending restrictions.")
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
