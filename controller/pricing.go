package controller

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string, quotes map[string]model.SubsiteQuote) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		// The pricing cache is shared by all viewers. Rebuild group lists
		// without changing the cached variants or revealing other groups.
		item.EnableGroup = usablePricingGroups(item.EnableGroup, usableGroup)
		if len(item.EnableGroup) == 0 {
			continue
		}
		if quotes != nil {
			slices.SortStableFunc(item.EnableGroup, func(left, right string) int {
				return cmp.Compare(quotes[left].SortOrder, quotes[right].SortOrder)
			})
		}
		if !item.OrdinaryPricing {
			item.OrdinaryPricingGroups = nil
		} else if item.OrdinaryPricingGroups != nil {
			item.OrdinaryPricingGroups = usablePricingGroups(item.OrdinaryPricingGroups, usableGroup)
			item.OrdinaryPricing = len(item.OrdinaryPricingGroups) > 0
		}
		variants := item.BillingPluginVariants
		if len(variants) == 0 {
			filtered = append(filtered, item)
			continue
		}
		item.BillingPluginVariants = nil
		for _, variant := range variants {
			if variant.EnableGroups != nil {
				variant.EnableGroups = usablePricingGroups(variant.EnableGroups, usableGroup)
				if len(variant.EnableGroups) == 0 {
					// Preserve field units for historical logs without offering
					// this provider's price or disclosing its channel groups.
					if item.BillingPluginUsageSchemas == nil {
						item.BillingPluginUsageSchemas = make(map[string]map[string]jsplugin.UsageFieldSchema)
					}
					item.BillingPluginUsageSchemas[variant.PluginKey] = variant.BillingUsageSchema
					continue
				}
			}
			item.BillingPluginVariants = append(item.BillingPluginVariants, variant)
		}
		// Clearing a task expression must not expose a saved per-request
		// price when no remaining channel offers an ordinary quote.
		if len(item.BillingPluginVariants) == 0 && !item.OrdinaryPricing {
			item.BillingMode = ""
			item.BillingExpr = ""
			item.QuotaType = 0
			item.ModelPrice = 0
			item.PriceUnavailable = true
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func usablePricingGroups(groups []string, usable map[string]string) []string {
	visible := make([]string, 0, len(groups))
	for _, group := range groups {
		if _, ok := usable[group]; ok || group == "all" {
			visible = append(visible, group)
		}
	}
	return visible
}

func GetPricing(c *gin.Context) {
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	usableGroup, quotes, err := service.GetRequestUsableGroups(c, userGroup)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pricing := filterPricingByUsableGroups(model.GetPricing(), usableGroup, quotes)
	groupRatio := ratio_setting.GetGroupRatioCopy()
	for group := range groupRatio {
		if _, ok := usableGroup[group]; !ok {
			delete(groupRatio, group)
			continue
		}
		if quote, quoted := quotes[group]; quoted {
			groupRatio[group] = quote.UserRatio
			continue
		}
		if userGroup != "" {
			if ratio, ok := ratio_setting.GetGroupGroupRatio(userGroup, group); ok {
				groupRatio[group] = ratio
			}
		}
	}
	// 只展示可用分组的近期变化；用户专属倍率会隐藏被替代的基础倍率变化。
	groupRatioChanges := map[string]model.GroupRatioChangeInfo{}
	for name, change := range model.RecentGroupRatioChanges() {
		if quotes != nil {
			break
		}
		if _, ok := groupRatio[name]; !ok {
			continue
		}
		if _, special := ratio_setting.GetGroupGroupRatio(userGroup, name); special {
			continue
		}
		groupRatioChanges[name] = change
	}
	// The platform an administrator assigned to each shown group. A group
	// without one is matched by name on the page, as in the key dialog.
	groupPlatforms := map[string]string{}
	if common.GroupPlatformMap != "" {
		assigned := map[string]string{}
		_ = common.UnmarshalJsonStr(common.GroupPlatformMap, &assigned)
		for name, platform := range assigned {
			if _, ok := usableGroup[name]; ok && platform != "" {
				groupPlatforms[name] = platform
			}
		}
	}

	groupBadges := make(map[string][]common.GroupLabel)
	for name := range usableGroup {
		if _, exists := groupRatio[name]; !exists && name != "auto" {
			continue
		}
		if badges := common.GetGroupBadges(name); len(badges) > 0 {
			groupBadges[name] = badges
		}
	}

	autoGroups := service.GetUserAutoGroup(userGroup)
	if quotes != nil {
		autoGroups = service.GetRequestAutoGroups(c, userGroup)
	}
	data := gin.H{
		"success":             true,
		"data":                pricing,
		"vendors":             model.GetVendors(),
		"group_ratio":         groupRatio,
		"group_ratio_changes": groupRatioChanges,
		"group_platforms":     groupPlatforms,
		"group_badges":        groupBadges,
		"usable_group":        usableGroup,
		"supported_endpoint":  model.GetSupportedEndpointMap(),
		"auto_groups":         autoGroups,
		"model_order":         service.BuildModelSquareOrder(pricing),
		"pricing_version":     "a42d372ccf0b5dd13ecf71203521f9d2",
	}
	if quotes != nil {
		type groupPresentation struct {
			DisplayName string `json:"display_name,omitempty"`
			SortOrder   int    `json:"sort_order"`
		}
		presentation := make(map[string]groupPresentation, len(groupRatio))
		for group := range groupRatio {
			if quote, quoted := quotes[group]; quoted {
				presentation[group] = groupPresentation{DisplayName: quote.DisplayName, SortOrder: quote.SortOrder}
			}
		}
		data["group_presentation"] = presentation
	}
	if site := middleware.CurrentSubsite(c); site != nil && site.Status == model.SubsiteActive && site.ModelPlazaDescription != "" {
		data["model_plaza_description"] = site.ModelPlazaDescription
	}
	c.JSON(http.StatusOK, data)
}

type modelSquareUsage struct {
	ModelName  string `json:"model_name"`
	Icon       string `json:"icon,omitempty"`
	VendorName string `json:"vendor_name,omitempty"`
	VendorIcon string `json:"vendor_icon,omitempty"`
	Requests   int64  `json:"requests"`
	Tokens     int64  `json:"tokens"`
}

// GetModelSquareUsage lists every model of the model square, whichever group
// can see it, with its usage for the order preview.
func GetModelSquareUsage(c *gin.Context) {
	days := c.DefaultQuery("days", "7")
	if err := operation_setting.ValidateModelSquareOption("model_square_setting.sort_days", days); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	dayCount, _ := strconv.Atoi(days)
	totals, err := service.GetModelUsageTotals(dayCount)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	usage := make(map[string]model.ModelUsageTotal, len(totals))
	for _, total := range totals {
		usage[total.ModelName] = total
	}
	pricing := model.GetPricing()
	vendors := make(map[int]model.PricingVendor)
	for _, vendor := range model.GetVendors() {
		vendors[vendor.ID] = vendor
	}
	rows := make([]modelSquareUsage, 0, len(pricing))
	for _, item := range pricing {
		vendor := vendors[item.VendorID]
		total := usage[item.ModelName]
		rows = append(rows, modelSquareUsage{
			ModelName:  item.ModelName,
			Icon:       item.Icon,
			VendorName: vendor.Name,
			VendorIcon: vendor.Icon,
			Requests:   total.Requests,
			Tokens:     total.Tokens,
		})
	}
	common.ApiSuccess(c, rows)
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccessT(c, "Model ratios reset", nil)
}
