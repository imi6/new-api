package service

import (
	"context"
	"net"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	aliyun "github.com/alibabacloud-go/captcha-20230305/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/alibabacloud-go/tea/dara"
	tencent "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/captcha/v20190722"
	tencentcommon "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
)

func SubsiteCaptchaProvider(site *model.Subsite) string {
	if site != nil && site.TurnstileMode == SubsiteSecurityCustom && site.CaptchaProvider != "" {
		return site.CaptchaProvider
	}
	return "turnstile"
}

// VerifySubsiteCloudCaptcha 使用当前分站的凭据校验一次性验证码结果。
func VerifySubsiteCloudCaptcha(ctx context.Context, site *model.Subsite, response, remoteIP string) bool {
	if site == nil || site.TurnstileMode != SubsiteSecurityCustom || len(response) == 0 || len(response) > 2048 || site.CaptchaCloudID == "" {
		return false
	}
	provider := SubsiteCaptchaProvider(site)
	secret, err := OpenSubsiteSecret(site.ID, provider+"_cloud", site.CaptchaCloudSecret)
	if err != nil || secret == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	switch provider {
	case "tencent":
		var proof struct {
			Ticket  string `json:"ticket"`
			Randstr string `json:"randstr"`
		}
		if common.UnmarshalJsonStr(response, &proof) != nil || proof.Ticket == "" || proof.Randstr == "" || net.ParseIP(remoteIP) == nil {
			return false
		}
		appID, err := strconv.ParseUint(site.TurnstileSiteKey, 10, 64)
		if err != nil || appID == 0 {
			return false
		}
		appSecret, err := OpenSubsiteSecret(site.ID, provider, site.TurnstileSecret)
		if err != nil || appSecret == "" {
			return false
		}
		conf := profile.NewClientProfile()
		conf.HttpProfile.Endpoint = "captcha.tencentcloudapi.com"
		conf.HttpProfile.ReqTimeout = 5
		client, err := tencent.NewClient(tencentcommon.NewCredential(site.CaptchaCloudID, secret), "", conf)
		if err != nil {
			return false
		}
		request := tencent.NewDescribeCaptchaResultRequest()
		request.CaptchaType = tencentcommon.Uint64Ptr(9)
		request.Ticket = tencentcommon.StringPtr(proof.Ticket)
		request.Randstr = tencentcommon.StringPtr(proof.Randstr)
		request.UserIp = tencentcommon.StringPtr(remoteIP)
		request.CaptchaAppId = tencentcommon.Uint64Ptr(appID)
		request.AppSecretKey = tencentcommon.StringPtr(appSecret)
		result, err := client.DescribeCaptchaResultWithContext(ctx, request)
		return err == nil && result != nil && result.Response != nil && result.Response.CaptchaCode != nil && *result.Response.CaptchaCode == 1
	case "aliyun":
		client, err := aliyun.NewClient(&openapi.Config{
			AccessKeyId: dara.String(site.CaptchaCloudID), AccessKeySecret: dara.String(secret), Protocol: dara.String("HTTPS"),
			Endpoint: dara.String("captcha.cn-shanghai.aliyuncs.com"), ConnectTimeout: dara.Int(4000), ReadTimeout: dara.Int(4000),
		})
		if err != nil {
			return false
		}
		request := &aliyun.VerifyIntelligentCaptchaRequest{CaptchaVerifyParam: dara.String(response), SceneId: dara.String(site.TurnstileSiteKey)}
		result, err := client.VerifyIntelligentCaptchaWithContext(ctx, request, &dara.RuntimeOptions{})
		return err == nil && result != nil && result.Body != nil && result.Body.Result != nil && dara.BoolValue(result.Body.Result.VerifyResult)
	default:
		return false
	}
}
