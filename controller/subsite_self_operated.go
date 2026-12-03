package controller

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/publicsuffix"
)

func ListOwnedSubsiteSupply(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	supply, err := model.ListOwnedSubsiteSupply(c.Request.Context(), siteID, c.GetInt("id"))
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, supply)
}

func AdminListSubsiteSupply(c *gin.Context) {
	siteID := subsiteParam(c, "id")
	if siteID == 0 {
		return
	}
	supply, err := model.ListAdminSubsiteSupply(c.Request.Context(), siteID)
	if err != nil {
		subsiteError(c, err)
		return
	}
	common.ApiSuccess(c, supply)
}

func subsiteSupplyIDs(c *gin.Context) (siteID, resourceID int, valid bool) {
	siteID = subsiteParam(c, "id")
	if siteID == 0 {
		return 0, 0, false
	}
	if c.Request.Method == http.MethodPost {
		return siteID, 0, true
	}
	resourceID = subsiteParam(c, "resourceId")
	return siteID, resourceID, resourceID > 0
}

func SaveOwnedSubsiteSupplyGroup(c *gin.Context) {
	siteID, id, valid := subsiteSupplyIDs(c)
	if !valid {
		return
	}
	var body struct {
		Name        string  `json:"name" binding:"required,max=100"`
		Description *string `json:"description"`
		Platform    string  `json:"platform" binding:"required"`
		BillingMode string  `json:"billing_mode" binding:"required"`
		Ratio       float64 `json:"ratio" binding:"required"`
		Enabled     *bool   `json:"enabled" binding:"required"`
		Version     int64   `json:"version"`
	}
	if c.ShouldBindJSON(&body) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	group := model.SubsiteSupplyGroup{Name: body.Name, Description: body.Description, Platform: body.Platform, BillingMode: body.BillingMode, Ratio: body.Ratio, Enabled: *body.Enabled, Version: body.Version}
	err := model.SaveOwnedSubsiteSupplyGroup(c.Request.Context(), siteID, c.GetInt("id"), id, group)
	subsiteSupplyResult(c, err)
}

func SetOwnedSubsiteSupplyGroupAccounts(c *gin.Context) {
	siteID, groupID, valid := subsiteSupplyIDs(c)
	if !valid {
		return
	}
	var body struct {
		Version            int64 `json:"version" binding:"required,gt=0"`
		PreviousAccountIDs []int `json:"previous_account_ids" binding:"required"`
		AccountIDs         []int `json:"account_ids" binding:"required"`
	}
	if c.ShouldBindJSON(&body) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.SetOwnedSubsiteSupplyGroupAccounts(c.Request.Context(), siteID, c.GetInt("id"), groupID, body.Version, body.PreviousAccountIDs, body.AccountIDs)
	if errors.Is(err, model.ErrSubsiteSupplyMembership) {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Choose upstream accounts from this subsite and the same platform."))
		return
	}
	subsiteSupplyResult(c, err)
}

// 这里只规范化配置，不访问上游。启用调度后，实际连接时还须在拨号层校验解析到的公网地址。
func normalizeSubsiteSupplyURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" ||
		u.ForceQuery || u.RawQuery != "" || strings.ContainsAny(raw, "#\\") || strings.ContainsAny(u.Path, "\\") || strings.ContainsFunc(u.Path, unicode.IsControl) {
		return "", false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		protection := common.SSRFProtection{}
		if !ip.IsGlobalUnicast() || ip.Zone() != "" || !protection.IsIPAccessAllowed(ip.AsSlice()) {
			return "", false
		}
		host = ip.Unmap().String()
	} else {
		if _, ok := model.NormalizeSubsiteHost(host); !ok {
			return "", false
		}
		// 只接受具有公共顶级域的 DNS 名称，避免把本地搜索域、特殊用途域当作上游。
		lastDot := strings.LastIndexByte(host, '.')
		tld := host[lastDot+1:]
		if _, icann := publicsuffix.PublicSuffix(tld); !icann || tld == "arpa" {
			return "", false
		}
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", false
		}
		port = strconv.FormatUint(n, 10)
	} else if strings.HasSuffix(u.Host, ":") {
		return "", false
	}
	if port != "" && port != "443" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
	return strings.TrimSuffix(u.String(), "/"), true
}

var errSubsiteSupplySecretUnavailable = errors.New("subsite supply encryption unavailable")

func SaveOwnedSubsiteSupplyAccount(c *gin.Context) {
	siteID, id, valid := subsiteSupplyIDs(c)
	if !valid {
		return
	}
	var body struct {
		Name     string `json:"name" binding:"required,max=100"`
		Platform string `json:"platform" binding:"required"`
		BaseURL  string `json:"base_url" binding:"required,max=512"`
		APIKey   string `json:"api_key" binding:"max=8192"`
		GroupIDs *[]int `json:"group_ids" binding:"required"`
		Enabled  *bool  `json:"enabled" binding:"required"`
		Version  int64  `json:"version"`
	}
	if c.ShouldBindJSON(&body) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	baseURL, ok := normalizeSubsiteSupplyURL(body.BaseURL)
	if !ok || (id == 0 && body.APIKey == "") || strings.IndexFunc(body.APIKey, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	draft := model.SubsiteSupplyAccount{Name: body.Name, BaseURL: baseURL, Platform: body.Platform, Enabled: *body.Enabled, GroupIDs: *body.GroupIDs, Version: body.Version}
	var seal func(int) (string, error)
	if body.APIKey != "" {
		seal = func(accountID int) (string, error) {
			// 附加认证数据绑定站点、账号、平台及目标，密文不能在其他账号或地址上复用。
			kind := "supply/" + strconv.Itoa(accountID) + "/" + draft.Platform + "/" + baseURL
			encrypted, err := service.SealSubsiteSecret(siteID, kind, body.APIKey)
			if errors.Is(err, model.ErrSubsiteConflict) {
				return "", errSubsiteSupplySecretUnavailable
			}
			return encrypted, err
		}
	}
	err := model.SaveOwnedSubsiteSupplyAccount(c.Request.Context(), siteID, c.GetInt("id"), id, draft, seal)
	subsiteSupplyResult(c, err)
}

func DeleteOwnedSubsiteSupplyGroup(c *gin.Context) { deleteOwnedSubsiteSupply(c, false) }

func DeleteOwnedSubsiteSupplyAccount(c *gin.Context) { deleteOwnedSubsiteSupply(c, true) }

func AdminSetSubsiteSupplyGroupStatus(c *gin.Context) { adminSetSubsiteSupplyStatus(c, false) }

func AdminSetSubsiteSupplyAccountStatus(c *gin.Context) { adminSetSubsiteSupplyStatus(c, true) }

func adminSetSubsiteSupplyStatus(c *gin.Context, account bool) {
	siteID, id, valid := subsiteSupplyIDs(c)
	if !valid {
		return
	}
	var body struct {
		Enabled *bool `json:"enabled" binding:"required"`
		Version int64 `json:"version" binding:"required,gt=0"`
	}
	if c.ShouldBindJSON(&body) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.SetAdminSubsiteSupplyStatus(c.Request.Context(), siteID, c.GetInt("id"), id, body.Version, account, *body.Enabled)
	subsiteSupplyResult(c, err)
}

func deleteOwnedSubsiteSupply(c *gin.Context, account bool) {
	siteID, id, valid := subsiteSupplyIDs(c)
	if !valid {
		return
	}
	var body struct {
		Version int64 `json:"version" binding:"required,gt=0"`
	}
	if c.ShouldBindJSON(&body) != nil {
		subsiteError(c, model.ErrSubsiteInvalid)
		return
	}
	err := model.DeleteOwnedSubsiteSupply(c.Request.Context(), siteID, c.GetInt("id"), id, body.Version, account)
	subsiteSupplyResult(c, err)
}

func subsiteSupplyResult(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrSubsiteSupplyAttached):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("This self-managed group still has upstream accounts attached."))
	case errors.Is(err, model.ErrSubsiteSupplyName):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("A self-managed resource with this name already exists."))
	case errors.Is(err, model.ErrSubsiteSupplyLimit):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("The self-managed resource limit has been reached."))
	case errors.Is(err, model.ErrSubsiteSupplyRekey):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Enter the API key again when changing the upstream URL or platform."))
	case errors.Is(err, model.ErrSubsiteSupplyMembership):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Choose groups from this subsite and the same platform."))
	case errors.Is(err, model.ErrSubsiteSupplyDisabled):
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("You do not have permission to perform this action."))
	case errors.Is(err, model.ErrSubsiteSupplyBillingMode):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Create a new group to use a different funding source."))
	case errors.Is(err, errSubsiteSupplySecretUnavailable):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Configure a stable CRYPTO_SECRET or SESSION_SECRET before saving upstream credentials."))
	default:
		subsiteMutationResult(c, err)
	}
}
