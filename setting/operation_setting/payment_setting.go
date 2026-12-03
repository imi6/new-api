package operation_setting

import (
	"strings"
	"sync"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

type PaymentSetting struct {
	AmountOptions  []int           `json:"amount_options"`
	AmountDiscount map[int]float64 `json:"amount_discount"` // 充值金额对应的折扣，例如 100 元 0.9 表示 100 元充值享受 9 折优惠

	ComplianceConfirmed    bool   `json:"compliance_confirmed"`
	ComplianceTermsVersion string `json:"compliance_terms_version"`
	ComplianceConfirmedAt  int64  `json:"compliance_confirmed_at"`
	ComplianceConfirmedBy  int    `json:"compliance_confirmed_by"`
	ComplianceConfirmedIP  string `json:"compliance_confirmed_ip"`

	// 易支付签名方式：MD5 使用 EpayKey；RSA 使用商户私钥签名请求、平台公钥验证回调。
	EpaySignType                 string `json:"epay_sign_type"`
	EpayMerchantPrivateKey       string `json:"epay_merchant_private_key"`
	EpayPlatformPublicKey        string `json:"epay_platform_public_key"`
	EpaySkipCreateResponseVerify bool   `json:"epay_skip_create_response_verify"`
}

const CurrentComplianceTermsVersion = "v1"

const (
	PaymentMethodStripe       = "stripe"
	PaymentMethodCreem        = "creem"
	PaymentMethodWaffo        = "waffo"
	PaymentMethodWaffoPancake = "waffo_pancake"
)

var payMethodsMu sync.RWMutex

// 每次更新都会替换整份配置，读取方只读这个快照。
func GetPayMethods() []map[string]string {
	payMethodsMu.RLock()
	defer payMethodsMu.RUnlock()
	return PayMethods
}

func IsEpayMethodType(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "", PaymentMethodStripe, PaymentMethodCreem, PaymentMethodWaffo, PaymentMethodWaffoPancake:
		return false
	default:
		return true
	}
}

func payMethodSiteScope(method map[string]string) string {
	if scope, set := method["site_scope"]; set {
		return scope
	}
	if IsEpayMethodType(method["type"]) {
		return "all"
	}
	return "main"
}

func PayMethodAvailableOnSite(method map[string]string, siteID int) bool {
	if strings.TrimSpace(method["type"]) == "" {
		return false
	}
	switch payMethodSiteScope(method) {
	case "main":
		return siteID == 0
	case "subsite":
		return siteID > 0 && IsEpayMethodType(method["type"])
	case "all":
		return IsEpayMethodType(method["type"])
	default:
		return false
	}
}

func ValidatePayMethodsJSON(raw string) error {
	var methods []map[string]string
	if err := common.UnmarshalJsonStr(raw, &methods); err != nil || methods == nil {
		return common.NewMessage("Invalid parameters")
	}
	scopes := make(map[[2]string]string, len(methods))
	for _, method := range methods {
		if !PayMethodAvailableOnSite(method, 0) && !PayMethodAvailableOnSite(method, 1) {
			return common.NewMessage("Invalid payment method site scope")
		}
		key := [2]string{strings.TrimSpace(method["type"]), payMethodSite(method)}
		scope := payMethodSiteScope(method)
		if previous, ok := scopes[key]; ok && previous != scope {
			return common.NewMessage("Payment methods with the same type and gateway must use the same site scope")
		}
		scopes[key] = scope
	}
	return nil
}

const (
	EpaySignTypeMD5 = "MD5"
	EpaySignTypeRSA = "RSA"

	EpaySignTypeOptionKey           = "payment_setting.epay_sign_type"
	EpayMerchantPrivateKeyOptionKey = "payment_setting.epay_merchant_private_key"
	EpayPlatformPublicKeyOptionKey  = "payment_setting.epay_platform_public_key"
)

// 默认配置
var paymentSetting = PaymentSetting{
	AmountOptions:  []int{10, 20, 50, 100, 200, 500},
	AmountDiscount: map[int]float64{},
	// 没有保存过签名方式的站点按 MD5 运行，升级后行为不变。
	EpaySignType: EpaySignTypeMD5,
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("payment_setting", &paymentSetting)
}

func GetPaymentSetting() *PaymentSetting {
	return &paymentSetting
}

func IsPaymentComplianceConfirmed() bool {
	return paymentSetting.ComplianceConfirmed &&
		paymentSetting.ComplianceTermsVersion == CurrentComplianceTermsVersion
}

// ValidateEpaySignOption checks a change to the Epay signing settings against
// the saved ones. While RSA is active, both keys must parse; under MD5 only a
// newly entered key is checked.
func ValidateEpaySignOption(key, value string) error {
	if key != EpaySignTypeOptionKey && key != EpayMerchantPrivateKeyOptionKey && key != EpayPlatformPublicKeyOptionKey {
		return nil
	}
	// Saved values are written under OptionMapRWMutex by the option update path.
	common.OptionMapRWMutex.RLock()
	signType := paymentSetting.EpaySignType
	privateKey := paymentSetting.EpayMerchantPrivateKey
	publicKey := paymentSetting.EpayPlatformPublicKey
	common.OptionMapRWMutex.RUnlock()
	switch key {
	case EpaySignTypeOptionKey:
		if value != EpaySignTypeMD5 && value != EpaySignTypeRSA {
			return common.NewMessage("Epay signature type must be MD5 or RSA")
		}
		signType = value
	case EpayMerchantPrivateKeyOptionKey:
		privateKey = value
	case EpayPlatformPublicKeyOptionKey:
		publicKey = value
	}
	rsaActive := signType == EpaySignTypeRSA
	if rsaActive || (key == EpayMerchantPrivateKeyOptionKey && strings.TrimSpace(value) != "") {
		if _, err := epay.ParseRSAPrivateKey(privateKey); err != nil {
			return common.NewMessage("The Epay merchant private key is missing or invalid")
		}
	}
	if rsaActive || (key == EpayPlatformPublicKeyOptionKey && strings.TrimSpace(value) != "") {
		if _, err := epay.ParseRSAPublicKey(publicKey); err != nil {
			return common.NewMessage("The Epay platform public key is missing or invalid")
		}
	}
	return nil
}
