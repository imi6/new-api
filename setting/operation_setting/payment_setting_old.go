/**
此文件为旧版支付设置文件，如需增加新的参数、变量等，请在 payment_setting.go 中添加
This file is the old version of the payment settings file. If you need to add new parameters, variables, etc., please add them in payment_setting.go
*/

package operation_setting

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
)

var PayAddress = ""
var CustomCallbackAddress = ""
var EpayId = ""
var EpayKey = ""
var Price = 7.3
var MinTopUp = 1
var USDExchangeRate = 7.3

const EpayGatewayPrimary = "epay"

const maxEpayGateways = 20

var epayGatewayIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// EpayGateway is an extra Epay merchant. The original site stays in PayAddress.
type EpayGateway struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Address string  `json:"address"`
	EpayID  string  `json:"epay_id"`
	EpayKey string  `json:"epay_key"`
	Price   float64 `json:"price"`
	// SignType is MD5 (the default, using EpayKey) or RSA: the merchant private key
	// signs orders and the platform public key verifies callbacks.
	SignType           string `json:"sign_type"`
	MerchantPrivateKey string `json:"merchant_private_key"`
	PlatformPublicKey  string `json:"platform_public_key"`
}

// label names the site in messages shown to administrators.
func (site EpayGateway) label() string {
	if site.Name != "" {
		return site.Name
	}
	return site.ID
}

// EpayGateways holds every added Epay site. An empty list keeps the original site only.
var EpayGateways []EpayGateway

var PayMethods = []map[string]string{
	{
		"name": "支付宝",
		"icon": "SiAlipay",
		"type": "alipay",
	},
	{
		"name": "微信",
		"icon": "SiWechat",
		"type": "wxpay",
	},
	{
		"name":      "自定义1",
		"icon":      "LuCreditCard",
		"type":      "custom1",
		"min_topup": "50",
	},
}

func UpdatePayMethodsByJsonString(jsonString string) error {
	var methods []map[string]string
	if err := common.UnmarshalJsonStr(jsonString, &methods); err != nil {
		return err
	}
	payMethodsMu.Lock()
	PayMethods = methods
	payMethodsMu.Unlock()
	return nil
}

func PayMethods2JsonString() string {
	jsonBytes, err := common.Marshal(GetPayMethods())
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

// NormalizeEpayGateway maps an empty gateway to the original Epay site.
func NormalizeEpayGateway(gateway string) string {
	gateway = strings.TrimSpace(gateway)
	if gateway == "" || gateway == EpayGatewayPrimary {
		return EpayGatewayPrimary
	}
	return gateway
}

func payMethodSite(method map[string]string) string {
	return NormalizeEpayGateway(method["gateway"])
}

// FindPayMethod returns the configured method for this Epay type and site.
// An empty gateway keeps the first method of that type.
func FindPayMethod(typ, gateway string) (map[string]string, bool) {
	typ = strings.TrimSpace(typ)
	if typ == "" {
		return nil, false
	}
	var first map[string]string
	for _, method := range GetPayMethods() {
		if strings.TrimSpace(method["type"]) != typ {
			continue
		}
		if first == nil {
			first = method
		}
		if strings.TrimSpace(gateway) != "" && payMethodSite(method) == NormalizeEpayGateway(gateway) {
			return method, true
		}
	}
	if strings.TrimSpace(gateway) == "" && first != nil {
		return first, true
	}
	return nil, false
}

// PayMethodHidden reports whether this method stays in settings but is not offered at checkout.
func PayMethodHidden(method map[string]string) bool {
	switch strings.ToLower(strings.TrimSpace(method["hidden"])) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func ContainsPayMethod(method string) bool {
	_, ok := FindPayMethod(method, "")
	return ok
}

func payMethodBonusPercent(method map[string]string) float64 {
	raw := strings.TrimSpace(method["bonus_percent"])
	if raw == "" {
		return 0
	}
	percent, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(percent) || math.IsInf(percent, 0) || percent <= 0 || percent > 100 {
		return 0
	}
	return percent
}

// PayMethodBonusPercent is the extra quota percent for one payment method.
// 1 means a successful top-up grants 1% more balance. Missing and invalid values grant nothing.
// An empty gateway uses the first method of that type.
func PayMethodBonusPercent(method, gateway string) float64 {
	payMethod, ok := FindPayMethod(method, gateway)
	if !ok {
		return 0
	}
	return payMethodBonusPercent(payMethod)
}

// PayMethodGateway reports which Epay site handles the first method of this type.
// A missing value stays on the original site.
func PayMethodGateway(method string) string {
	payMethod, ok := FindPayMethod(method, "")
	if !ok {
		return EpayGatewayPrimary
	}
	return payMethodSite(payMethod)
}

// EpayUnitPrice is the currency charged per USD of balance for one Epay site.
func EpayUnitPrice(gateway string) float64 {
	if gateway != "" && gateway != EpayGatewayPrimary {
		for _, site := range EpayGateways {
			if site.ID == gateway && site.Price > 0 {
				return site.Price
			}
		}
	}
	return Price
}

// EpayCredentials returns the address, merchant ID, and key for one Epay site.
func EpayCredentials(gateway string) (address string, id string, key string) {
	if gateway != "" && gateway != EpayGatewayPrimary {
		for _, site := range EpayGateways {
			if site.ID != gateway {
				continue
			}
			return strings.TrimSpace(site.Address), strings.TrimSpace(site.EpayID), strings.TrimSpace(site.EpayKey)
		}
		return "", "", ""
	}
	return strings.TrimSpace(PayAddress), strings.TrimSpace(EpayId), strings.TrimSpace(EpayKey)
}

// EpaySigning returns how one Epay site signs: MD5 or RSA, with the RSA keys.
// The original site uses the payment settings; an added site uses its own fields.
func EpaySigning(gateway string) (signType string, privateKey string, publicKey string) {
	if gateway != "" && gateway != EpayGatewayPrimary {
		for _, site := range EpayGateways {
			if site.ID != gateway {
				continue
			}
			if strings.EqualFold(site.SignType, EpaySignTypeRSA) {
				return EpaySignTypeRSA, strings.TrimSpace(site.MerchantPrivateKey), strings.TrimSpace(site.PlatformPublicKey)
			}
			return EpaySignTypeMD5, "", ""
		}
		return EpaySignTypeMD5, "", ""
	}
	if paymentSetting.EpaySignType == EpaySignTypeRSA {
		return EpaySignTypeRSA, strings.TrimSpace(paymentSetting.EpayMerchantPrivateKey), strings.TrimSpace(paymentSetting.EpayPlatformPublicKey)
	}
	return EpaySignTypeMD5, "", ""
}

// EpayConfigured reports whether one Epay site has its address, merchant ID and
// signing keys: the MD5 key, or both RSA keys in RSA mode.
func EpayConfigured(gateway string) bool {
	address, id, key := EpayCredentials(gateway)
	if address == "" || id == "" {
		return false
	}
	if signType, privateKey, publicKey := EpaySigning(gateway); signType == EpaySignTypeRSA {
		return privateKey != "" && publicKey != ""
	}
	return key != ""
}

// AnyEpayConfigured reports whether the original site or any added site is complete.
func AnyEpayConfigured() bool {
	if EpayConfigured(EpayGatewayPrimary) {
		return true
	}
	for _, site := range EpayGateways {
		if EpayConfigured(site.ID) {
			return true
		}
	}
	return false
}

func EpayTopUpNotifyPath(gateway string) string {
	if gateway == "" || gateway == EpayGatewayPrimary {
		return "/api/user/epay/notify"
	}
	return "/api/user/epay/gateway/" + gateway + "/notify"
}

func EpaySubscriptionNotifyPath(gateway string) string {
	if gateway == "" || gateway == EpayGatewayPrimary {
		return "/api/subscription/epay/notify"
	}
	return "/api/subscription/epay/gateway/" + gateway + "/notify"
}

func EpaySubscriptionReturnPath(gateway string) string {
	if gateway == "" || gateway == EpayGatewayPrimary {
		return "/api/subscription/epay/return"
	}
	return "/api/subscription/epay/gateway/" + gateway + "/return"
}

func EpayGateways2JsonString() string {
	if EpayGateways == nil {
		return "[]"
	}
	jsonBytes, err := common.Marshal(EpayGateways)
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

// EpayGatewaysForDisplay returns the added sites without their secrets for the
// settings page. Saving a site with a blank secret keeps the stored one.
func EpayGatewaysForDisplay() string {
	sites := make([]EpayGateway, len(EpayGateways))
	copy(sites, EpayGateways)
	for i := range sites {
		sites[i].EpayKey = ""
		sites[i].MerchantPrivateKey = ""
	}
	jsonBytes, err := common.Marshal(sites)
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

// keepEpayGatewaySecrets fills blank secrets of the submitted sites with the
// stored ones, because the settings page never receives them.
func keepEpayGatewaySecrets(next []EpayGateway) {
	previous := make(map[string]EpayGateway, len(EpayGateways))
	for _, site := range EpayGateways {
		previous[site.ID] = site
	}
	for i := range next {
		stored, ok := previous[next[i].ID]
		if !ok {
			continue
		}
		if next[i].EpayKey == "" {
			next[i].EpayKey = stored.EpayKey
		}
		if next[i].MerchantPrivateKey == "" {
			next[i].MerchantPrivateKey = stored.MerchantPrivateKey
		}
	}
}

func PrepareEpayGatewaysJSON(value string) (string, error) {
	next, err := parseEpayGateways(value)
	if err != nil {
		return "", err
	}
	keepEpayGatewaySecrets(next)
	// RSA sites need both keys to parse. Under MD5 a newly entered key is still checked,
	// so a later switch to RSA does not fail on a key saved earlier.
	for _, site := range next {
		rsaActive := site.SignType == EpaySignTypeRSA
		if rsaActive || site.MerchantPrivateKey != "" {
			if _, err := epay.ParseRSAPrivateKey(site.MerchantPrivateKey); err != nil {
				return "", common.NewMessage("Epay site {{site}}: the merchant private key is missing or invalid", map[string]any{"site": site.label()})
			}
		}
		if rsaActive || site.PlatformPublicKey != "" {
			if _, err := epay.ParseRSAPublicKey(site.PlatformPublicKey); err != nil {
				return "", common.NewMessage("Epay site {{site}}: the platform public key is missing or invalid", map[string]any{"site": site.label()})
			}
		}
	}
	encoded, err := common.Marshal(next)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func ValidateEpayGatewaysJSON(value string) error {
	_, err := parseEpayGateways(value)
	return err
}

func UpdateEpayGatewaysByJsonString(value string) error {
	next, err := parseEpayGateways(value)
	if err != nil {
		return err
	}
	keepEpayGatewaySecrets(next)
	EpayGateways = next
	return nil
}

func parseEpayGateways(value string) ([]EpayGateway, error) {
	if strings.TrimSpace(value) == "" {
		return []EpayGateway{}, nil
	}
	var sites []EpayGateway
	if err := common.Unmarshal([]byte(value), &sites); err != nil {
		return nil, errors.New("Epay sites must be a JSON array")
	}
	if sites == nil {
		sites = []EpayGateway{}
	}
	if len(sites) > maxEpayGateways {
		return nil, errors.New("at most 20 Epay sites can be added")
	}
	seen := make(map[string]struct{}, len(sites))
	for i := range sites {
		sites[i].ID = strings.TrimSpace(sites[i].ID)
		sites[i].Name = strings.TrimSpace(sites[i].Name)
		sites[i].Address = strings.TrimRight(strings.TrimSpace(sites[i].Address), "/")
		sites[i].EpayID = strings.TrimSpace(sites[i].EpayID)
		sites[i].EpayKey = strings.TrimSpace(sites[i].EpayKey)
		sites[i].MerchantPrivateKey = strings.TrimSpace(sites[i].MerchantPrivateKey)
		sites[i].PlatformPublicKey = strings.TrimSpace(sites[i].PlatformPublicKey)
		switch strings.ToUpper(strings.TrimSpace(sites[i].SignType)) {
		case "", EpaySignTypeMD5:
			sites[i].SignType = EpaySignTypeMD5
		case EpaySignTypeRSA:
			sites[i].SignType = EpaySignTypeRSA
		default:
			return nil, common.NewMessage("Epay signature type must be MD5 or RSA")
		}
		if len(sites[i].MerchantPrivateKey) > 8192 || len(sites[i].PlatformPublicKey) > 8192 {
			return nil, errors.New("Epay site RSA key is too long")
		}
		id := sites[i].ID
		if id == EpayGatewayPrimary || !epayGatewayIDPattern.MatchString(id) {
			return nil, errors.New("Epay site id must be letters, numbers, _ or -, and cannot be epay")
		}
		if _, ok := seen[id]; ok {
			return nil, errors.New("Epay site ids must be unique")
		}
		seen[id] = struct{}{}
		if sites[i].Address != "" && !strings.HasPrefix(sites[i].Address, "http://") && !strings.HasPrefix(sites[i].Address, "https://") {
			return nil, errors.New("Epay site endpoint must start with http:// or https://")
		}
		if sites[i].Price < 0 {
			return nil, errors.New("Epay site price cannot be negative")
		}
		if len(sites[i].Name) > 100 || len(sites[i].EpayID) > 128 || len(sites[i].EpayKey) > 512 {
			return nil, errors.New("Epay site name, merchant ID, or key is too long")
		}
	}
	return sites, nil
}
