package middleware

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/authz"
)

type accessTokenRuleKind int

const (
	// accessTokenRuleScope requires the token to carry scope.
	accessTokenRuleScope accessTokenRuleKind = iota + 1
	// accessTokenRuleAny accepts every valid scoped token; the handler applies
	// its own checks.
	accessTokenRuleAny
	// accessTokenRuleSession rejects every access token, legacy ones included.
	accessTokenRuleSession
)

type accessTokenRouteRule struct {
	kind  accessTokenRuleKind
	scope string
}

var (
	accessTokenAnyRule     = accessTokenRouteRule{kind: accessTokenRuleAny}
	accessTokenSessionRule = accessTokenRouteRule{kind: accessTokenRuleSession}
)

func accessTokenScopeRule(scope string) accessTokenRouteRule {
	return accessTokenRouteRule{kind: accessTokenRuleScope, scope: scope}
}

// accessTokenRouteRules declares the token rule of every dashboard route that
// is not guarded by RequirePermission, keyed by method and gin full path.
// Casbin-guarded routes declare themselves through
// DeclareAccessTokenPermissionRoute when they are registered.
var accessTokenRouteRules = map[string]accessTokenRouteRule{
	// 分站经营、资金及站点管理使用浏览器会话。
	"GET /api/subsite-teams":                                                   accessTokenSessionRule,
	"GET /api/subsite-teams/:id":                                               accessTokenSessionRule,
	"GET /api/subsite-teams/:id/usage":                                         accessTokenSessionRule,
	"POST /api/subsite-teams":                                                  accessTokenSessionRule,
	"POST /api/subsite-teams/:id/members":                                      accessTokenSessionRule,
	"POST /api/subsite-teams/:id/join":                                         accessTokenSessionRule,
	"POST /api/subsite-teams/:id/fund":                                         accessTokenSessionRule,
	"POST /api/subsite-teams/:id/close":                                        accessTokenSessionRule,
	"POST /api/subsite-teams/:id/transfer-owner":                               accessTokenSessionRule,
	"GET /api/subsites/:id/owner/overview":                                     accessTokenSessionRule,
	"GET /api/admin/subsites/:id/supply":                                       accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/supply/groups/:resourceId/status":             accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/supply/accounts/:resourceId/status":           accessTokenSessionRule,
	"GET /api/subsites/:id/owner/commission/entries":                           accessTokenSessionRule,
	"GET /api/subsites/:id/owner/supply":                                       accessTokenSessionRule,
	"POST /api/subsites/:id/owner/supply/groups":                               accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/supply/groups/:resourceId":                    accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/supply/groups/:resourceId/accounts":           accessTokenSessionRule,
	"DELETE /api/subsites/:id/owner/supply/groups/:resourceId":                 accessTokenSessionRule,
	"POST /api/subsites/:id/owner/supply/accounts":                             accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/supply/accounts/:resourceId":                  accessTokenSessionRule,
	"DELETE /api/subsites/:id/owner/supply/accounts/:resourceId":               accessTokenSessionRule,
	"GET /api/subsites/:id/owner/tickets":                                      accessTokenSessionRule,
	"GET /api/subsites/:id/owner/tickets/reminders":                            accessTokenSessionRule,
	"GET /api/subsites/:id/owner/tickets/:ticketId":                            accessTokenSessionRule,
	"GET /api/subsites/:id/owner/tickets/:ticketId/attachments/:attachment_id": accessTokenSessionRule,
	"POST /api/subsites/:id/owner/tickets/:ticketId/read":                      accessTokenSessionRule,
	"POST /api/subsites/:id/owner/tickets/:ticketId/messages":                  accessTokenSessionRule,
	"POST /api/subsites/:id/owner/tickets/:ticketId/status":                    accessTokenSessionRule,
	"POST /api/subsites/:id/owner/tickets/:ticketId/escalate":                  accessTokenSessionRule,
	"POST /api/subsites/:id/owner/platform-tickets":                            accessTokenSessionRule,
	"GET /api/user/self/subsite-takeover":                                      accessTokenSessionRule,
	"POST /api/user/self/subsite-takeover":                                     accessTokenSessionRule,
	"GET /api/admin/subsites/:id/recharges":                                    accessTokenSessionRule,
	"GET /api/admin/subsites/:id/refunds":                                      accessTokenSessionRule,
	"GET /api/admin/subsites/:id/rewards":                                      accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/rewards":                                      accessTokenSessionRule,
	"GET /api/admin/subsites/:id/subscription-offers":                          accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/subscription-offers":                          accessTokenSessionRule,
	"GET /api/admin/subsites/:id/subscription-orders":                          accessTokenSessionRule,
	"GET /api/admin/subsites/:id/subscription-settlements":                     accessTokenSessionRule,
	"POST /api/admin/subsites/:id/subscription-settlements/:orderId":           accessTokenSessionRule,
	"GET /api/admin/subsites/:id/payment-disputes":                             accessTokenSessionRule,
	"POST /api/admin/subsites/:id/payment-disputes":                            accessTokenSessionRule,
	"POST /api/admin/subsites/:id/payment-disputes/:orderId":                   accessTokenSessionRule,
	"POST /api/admin/subsites/:id/payment-disputes/:orderId/apply":             accessTokenSessionRule,
	"GET /api/admin/subsites/:id/usage-corrections":                            accessTokenSessionRule,
	"POST /api/admin/subsites/:id/usage-corrections":                           accessTokenSessionRule,
	"GET /api/admin/subsites/:id/wallet-holds":                                 accessTokenSessionRule,
	"POST /api/admin/subsites/:id/wallet-holds/:orderId/resolve":               accessTokenSessionRule,
	"POST /api/admin/subsites/:id/groups/preview":                              accessTokenSessionRule,
	"GET /api/admin/subsites/:id/owner-transfer":                               accessTokenSessionRule,
	"POST /api/admin/subsites/:id/owner-transfer":                              accessTokenSessionRule,
	"POST /api/admin/subsites/:id/subscription-orders/:orderId/refund/start":   accessTokenSessionRule,
	"POST /api/admin/subsites/:id/subscription-orders/:orderId/refund":         accessTokenSessionRule,
	"POST /api/admin/subsites/:id/users/:userId/recovery":                      accessTokenSessionRule,
	"GET /api/user/self/subsite-application":                                   accessTokenSessionRule,
	"GET /api/user/self/subsite-application/fee":                               accessTokenSessionRule,
	"GET /api/user/self/subsite-notices":                                       accessTokenSessionRule,
	"GET /api/user/self/subsite-referrals":                                     accessTokenSessionRule,
	"GET /api/user/self/subsite-referrals/records":                             accessTokenSessionRule,
	"GET /api/user/self/group-health":                                          accessTokenScopeRule("profile:read"),
	"POST /api/user/self/subsite-application":                                  accessTokenSessionRule,
	"POST /api/user/self/subsite-application/:id/withdraw":                     accessTokenSessionRule,
	"GET /api/admin/subsites":                                                  accessTokenSessionRule,
	"GET /api/admin/subsites/applications":                                     accessTokenSessionRule,
	"GET /api/admin/subsites/application-fee":                                  accessTokenSessionRule,
	"GET /api/admin/subsites/withdrawals":                                      accessTokenSessionRule,
	"GET /api/admin/subsites/withdrawals/summary":                              accessTokenSessionRule,
	"GET /api/admin/subsites/:id":                                              accessTokenSessionRule,
	"GET /api/admin/subsites/:id/users":                                        accessTokenSessionRule,
	"GET /api/admin/subsites/:id/overview":                                     accessTokenSessionRule,
	"GET /api/admin/subsites/:id/commission":                                   accessTokenSessionRule,
	"GET /api/admin/subsites/:id/commission/entries":                           accessTokenSessionRule,
	"GET /api/admin/subsites/:id/redeem-codes":                                 accessTokenSessionRule,
	"GET /api/admin/subsites/:id/redeem-codes/summary":                         accessTokenSessionRule,
	"GET /api/admin/subsites/:id/transfers":                                    accessTokenSessionRule,
	"GET /api/admin/subsites/:id/orders":                                       accessTokenSessionRule,
	"GET /api/admin/subsites/:id/users/:userId/groups":                         accessTokenSessionRule,
	"GET /api/admin/subsites/:id/users/:userId/tokens":                         accessTokenSessionRule,
	"GET /api/admin/subsites/:id/referrals":                                    accessTokenSessionRule,
	"GET /api/admin/subsites/:id/referrals/users":                              accessTokenSessionRule,
	"GET /api/admin/subsites/:id/announcements":                                accessTokenSessionRule,
	"GET /api/admin/subsites/:id/notices":                                      accessTokenSessionRule,
	"GET /api/admin/subsites/:id/security":                                     accessTokenSessionRule,
	"GET /api/admin/subsites/:id/audit":                                        accessTokenSessionRule,
	"GET /api/admin/subsites/:id/withdrawals":                                  accessTokenSessionRule,
	"GET /api/admin/subsites/:id/withdrawals/config":                           accessTokenSessionRule,
	"GET /api/admin/subsites/:id/closure":                                      accessTokenSessionRule,
	"POST /api/admin/subsites/:id/closure/reconcile":                           accessTokenSessionRule,
	"POST /api/admin/subsites":                                                 accessTokenSessionRule,
	"POST /api/admin/subsites/applications/:id":                                accessTokenSessionRule,
	"PUT /api/admin/subsites/application-fee":                                  accessTokenSessionRule,
	"PATCH /api/admin/subsites/:id":                                            accessTokenSessionRule,
	"DELETE /api/admin/subsites/:id":                                           accessTokenSessionRule,
	"POST /api/admin/subsites/:id/revoke-opening":                              accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/groups":                                       accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/domains/:domainId":                            accessTokenSessionRule,
	"PUT /api/admin/subsites/:id/domains/:domainId/primary":                    accessTokenSessionRule,
	"DELETE /api/admin/subsites/:id/domains/:domainId":                         accessTokenSessionRule,
	"POST /api/admin/subsites/:id/security/reset":                              accessTokenSessionRule,
	"POST /api/admin/subsites/:id/withdrawals/:orderId":                        accessTokenSessionRule,
	"POST /api/admin/subsites/:id/recharges/clear":                             accessTokenSessionRule,
	"POST /api/admin/subsites/:id/refunds":                                     accessTokenSessionRule,
	"POST /api/admin/subsites/:id/refunds/start":                               accessTokenSessionRule,
	"POST /api/admin/subsites/:id/refunds/resolve":                             accessTokenSessionRule,
	"GET /api/subsites/owner":                                                  accessTokenSessionRule,
	"GET /api/subsites/:id/owner/audit":                                        accessTokenSessionRule,
	"GET /api/subsites/:id/owner/users":                                        accessTokenSessionRule,
	"GET /api/subsites/:id/owner/referrals":                                    accessTokenSessionRule,
	"GET /api/subsites/:id/owner/referrals/users":                              accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/referrals":                                    accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/referrals/users/:userId":                      accessTokenSessionRule,
	"GET /api/subsites/:id/owner/users/:userId/groups":                         accessTokenSessionRule,
	"GET /api/subsites/:id/owner/users/:userId/tokens":                         accessTokenSessionRule,
	"GET /api/subsites/:id/owner/orders":                                       accessTokenSessionRule,
	"GET /api/subsites/:id/owner/announcements":                                accessTokenSessionRule,
	"GET /api/subsites/:id/owner/commission":                                   accessTokenSessionRule,
	"GET /api/subsites/:id/owner/security":                                     accessTokenSessionRule,
	"GET /api/subsites/:id/owner/redeem-codes":                                 accessTokenSessionRule,
	"GET /api/subsites/:id/owner/withdrawals":                                  accessTokenSessionRule,
	"GET /api/subsites/:id/owner/withdrawals/config":                           accessTokenSessionRule,
	"PUT /api/subsites/:id/owner":                                              accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/groups":                                       accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/users/group":                                  accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/users/status":                                 accessTokenSessionRule,
	"POST /api/subsites/:id/owner/users/:userId/reset-email":                   accessTokenSessionRule,
	"POST /api/subsites/:id/owner/users/:userId/tokens/:tokenId/disable":       accessTokenSessionRule,
	"POST /api/subsites/:id/owner/announcements":                               accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/announcements/:announcementId":                accessTokenSessionRule,
	"DELETE /api/subsites/:id/owner/announcements/:announcementId":             accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/security":                                     accessTokenSessionRule,
	"POST /api/subsites/:id/owner/security/test-mail":                          accessTokenSessionRule,
	"POST /api/subsites/:id/owner/domains":                                     accessTokenSessionRule,
	"POST /api/subsites/:id/owner/domains/:domainId/verify-dns":                accessTokenSessionRule,
	"DELETE /api/subsites/:id/owner/domains/:domainId":                         accessTokenSessionRule,
	"PUT /api/subsites/:id/owner/domains/:domainId/primary":                    accessTokenSessionRule,
	"POST /api/subsites/:id/owner/commission/transfer":                         accessTokenSessionRule,
	"POST /api/subsites/:id/owner/transfers":                                   accessTokenSessionRule,
	"POST /api/subsites/:id/owner/redeem-codes":                                accessTokenSessionRule,
	"POST /api/subsites/:id/owner/redeem-codes/:orderId/revoke":                accessTokenSessionRule,
	"POST /api/subsites/:id/owner/withdrawals/preview":                         accessTokenSessionRule,
	"POST /api/subsites/:id/owner/withdrawals":                                 accessTokenSessionRule,
	"POST /api/subsites/:id/owner/withdrawals/:orderId":                        accessTokenSessionRule,
	// router/api-router.go: top level
	"GET /api/models":                    accessTokenScopeRule("profile:read"),
	"GET /api/status/test":               accessTokenScopeRule("log:read"),
	"GET /api/pricing":                   accessTokenAnyRule,
	"GET /api/perf-metrics/summary":      accessTokenAnyRule,
	"GET /api/perf-metrics":              accessTokenAnyRule,
	"GET /api/rankings":                  accessTokenAnyRule,
	"GET /api/group-health":              accessTokenAnyRule,
	"GET /api/group-health/intelligence": accessTokenAnyRule,
	"GET /api/group-health/models":       accessTokenAnyRule,
	"GET /api/telegram-bot/config":       accessTokenSessionRule,
	"PUT /api/telegram-bot/config":       accessTokenSessionRule,
	"GET /api/telegram-bot/trial/config": accessTokenSessionRule,
	"PUT /api/telegram-bot/trial/config": accessTokenSessionRule,
	"GET /api/telegram-bot/trial/claims": accessTokenSessionRule,
	"POST /api/telegram-bot/test":        accessTokenSessionRule,
	// Supplier applications. A submission is a browser form, so an access
	// token cannot make one.
	"GET /api/partner/config":              accessTokenAnyRule,
	"POST /api/partner/sites":              accessTokenSessionRule,
	"GET /api/partner/sites":               accessTokenScopeRule("profile:read"),
	"GET /api/partner/admin/offers":        accessTokenScopeRule("user:read"),
	"DELETE /api/partner/admin/offers/:id": accessTokenScopeRule("user:write"),
	"PATCH /api/partner/admin/sites/:id":   accessTokenScopeRule("user:write"),
	"DELETE /api/partner/admin/sites/:id":  accessTokenScopeRule("user:write"),
	// Announcements that pop up. Reading them is public; a read is the
	// caller's own.
	"GET /api/announcements":               accessTokenAnyRule,
	"POST /api/announcements/read":         accessTokenScopeRule("profile:write"),
	"GET /api/announcements/admin":         accessTokenScopeRule("option:read"),
	"POST /api/announcements/admin":        accessTokenScopeRule("option:write"),
	"PUT /api/announcements/admin/setting": accessTokenScopeRule("option:write"),
	"PUT /api/announcements/admin/:id/pin": accessTokenScopeRule("option:write"),
	"PUT /api/announcements/admin/:id":     accessTokenScopeRule("option:write"),
	"DELETE /api/announcements/admin/:id":  accessTokenScopeRule("option:write"),
	"POST /api/oauth/state":                accessTokenSessionRule,
	"POST /api/oauth/email/bind/start":     accessTokenScopeRule("account_security:write"),
	"POST /api/oauth/email/bind/resend":    accessTokenScopeRule("account_security:write"),
	"POST /api/oauth/email/bind":           accessTokenScopeRule("account_security:write"),
	"POST /api/oauth/wechat/bind":          accessTokenScopeRule("account_security:write"),
	"POST /api/oauth/telegram/bind/start":  accessTokenSessionRule,
	"GET /api/oauth/:provider":             accessTokenSessionRule,
	"GET /api/verify/methods":              accessTokenAnyRule,
	"POST /api/verify":                     accessTokenAnyRule,

	// router/api-router.go: /api/user (self)
	"GET /api/user/sessions":                            accessTokenSessionRule,
	"DELETE /api/user/sessions/:sid":                    accessTokenSessionRule,
	"POST /api/user/sessions/revoke-others":             accessTokenSessionRule,
	"GET /api/user/self/groups":                         accessTokenScopeRule("profile:read"),
	"GET /api/user/self/group-watches":                  accessTokenSessionRule,
	"POST /api/user/self/group-watches":                 accessTokenSessionRule,
	"POST /api/user/self/group-watches/read":            accessTokenSessionRule,
	"GET /api/user/self":                                accessTokenScopeRule("profile:read"),
	"GET /api/user/self/telegram-bot":                   accessTokenSessionRule,
	"GET /api/user/self/telegram-bot/trial":             accessTokenSessionRule,
	"PUT /api/user/self/telegram-bot/preferences":       accessTokenSessionRule,
	"POST /api/user/self/telegram-bot/disconnect":       accessTokenSessionRule,
	"POST /api/user/self/telegram-bot/test":             accessTokenSessionRule,
	"POST /api/user/self/telegram-bot/recovery":         accessTokenSessionRule,
	"POST /api/user/self/telegram-bot/recovery/confirm": accessTokenSessionRule,
	"GET /api/user/models":                              accessTokenScopeRule("profile:read"),
	"GET /api/user/intelligence-check":                  accessTokenSessionRule,
	"POST /api/user/intelligence-check/grade":           accessTokenSessionRule,
	"PUT /api/user/self":                                accessTokenScopeRule("profile:write"),
	"DELETE /api/user/self":                             accessTokenScopeRule("account_security:write"),
	"GET /api/user/access_tokens":                       accessTokenSessionRule,
	"GET /api/user/access_tokens/catalog":               accessTokenSessionRule,
	"GET /api/user/access_tokens/scopes":                accessTokenSessionRule,
	"POST /api/user/access_tokens":                      accessTokenSessionRule,
	"PATCH /api/user/access_tokens/:id":                 accessTokenSessionRule,
	"DELETE /api/user/access_tokens/:id":                accessTokenSessionRule,
	"DELETE /api/user/access_tokens/legacy":             accessTokenSessionRule,
	"GET /api/user/passkey":                             accessTokenScopeRule("account_security:read"),
	"POST /api/user/passkey/register/begin":             accessTokenScopeRule("account_security:write"),
	"POST /api/user/passkey/register/finish":            accessTokenScopeRule("account_security:write"),
	"POST /api/user/passkey/verify/begin":               accessTokenAnyRule,
	"POST /api/user/passkey/verify/finish":              accessTokenAnyRule,
	"DELETE /api/user/passkey":                          accessTokenScopeRule("account_security:write"),
	"GET /api/user/aff":                                 accessTokenScopeRule("wallet:read"),
	"GET /api/user/topup/info":                          accessTokenScopeRule("wallet:read"),
	"GET /api/user/topup/self":                          accessTokenScopeRule("wallet:read"),
	"POST /api/user/topup":                              accessTokenScopeRule("wallet:write"),
	"POST /api/user/pay":                                accessTokenScopeRule("wallet:write"),
	"POST /api/user/amount":                             accessTokenScopeRule("wallet:read"),
	"POST /api/user/stripe/pay":                         accessTokenScopeRule("wallet:write"),
	"POST /api/user/stripe/amount":                      accessTokenScopeRule("wallet:read"),
	"POST /api/user/creem/pay":                          accessTokenScopeRule("wallet:write"),
	"POST /api/user/waffo/amount":                       accessTokenScopeRule("wallet:read"),
	"POST /api/user/waffo/pay":                          accessTokenScopeRule("wallet:write"),
	"POST /api/user/waffo-pancake/amount":               accessTokenScopeRule("wallet:read"),
	"POST /api/user/waffo-pancake/pay":                  accessTokenScopeRule("wallet:write"),
	"POST /api/user/aff_transfer":                       accessTokenScopeRule("wallet:write"),
	"GET /api/user/affiliate_rebate":                    accessTokenScopeRule("wallet:read"),
	"POST /api/user/affiliate_rebate/claim":             accessTokenScopeRule("wallet:write"),
	"PUT /api/user/setting":                             accessTokenScopeRule("profile:write"),
	"GET /api/user/2fa/status":                          accessTokenScopeRule("account_security:read"),
	"POST /api/user/2fa/setup":                          accessTokenScopeRule("account_security:write"),
	"POST /api/user/2fa/enable":                         accessTokenScopeRule("account_security:write"),
	"POST /api/user/2fa/disable":                        accessTokenScopeRule("account_security:write"),
	"POST /api/user/2fa/backup_codes":                   accessTokenScopeRule("account_security:write"),
	"GET /api/user/checkin":                             accessTokenScopeRule("wallet:read"),
	"POST /api/user/checkin":                            accessTokenScopeRule("wallet:write"),
	"GET /api/user/checkin/admin":                       accessTokenScopeRule("user:read"),
	"GET /api/user/oauth/bindings":                      accessTokenScopeRule("account_security:read"),
	"DELETE /api/user/oauth/bindings/:provider_id":      accessTokenScopeRule("account_security:write"),

	// router/api-router.go: /api/user (admin)
	"GET /api/user/":                                   accessTokenScopeRule("user:read"),
	"GET /api/user/topup":                              accessTokenScopeRule("billing:read"),
	"POST /api/user/topup/complete":                    accessTokenScopeRule("billing:write"),
	"GET /api/user/search":                             accessTokenScopeRule("user:read"),
	"GET /api/user/affiliate/summary":                  accessTokenScopeRule("user:read"),
	"GET /api/user/affiliate/inviters":                 accessTokenScopeRule("user:read"),
	"GET /api/user/affiliate/inviters/:id":             accessTokenScopeRule("user:read"),
	"GET /api/user/affiliate/claims":                   accessTokenScopeRule("user:read"),
	"GET /api/user/:id/oauth/bindings":                 accessTokenScopeRule("user:read"),
	"DELETE /api/user/:id/oauth/bindings/:provider_id": accessTokenScopeRule("user:write"),
	"DELETE /api/user/:id/bindings/:binding_type":      accessTokenScopeRule("user:write"),
	"GET /api/user/:id":                                accessTokenScopeRule("user:read"),
	"POST /api/user/":                                  accessTokenScopeRule("user:write"),
	"POST /api/user/manage":                            accessTokenScopeRule("user:write"),
	"PUT /api/user/":                                   accessTokenScopeRule("user:write"),
	"DELETE /api/user/:id":                             accessTokenScopeRule("user:write"),
	"DELETE /api/user/:id/reset_passkey":               accessTokenScopeRule("user:write"),
	"GET /api/user/2fa/stats":                          accessTokenScopeRule("user:read"),
	"DELETE /api/user/:id/2fa":                         accessTokenScopeRule("user:write"),

	// 首版 U 兑换和人工提现仅允许仪表盘会话访问。
	"GET /api/user/affiliate_cash":                         accessTokenSessionRule,
	"GET /api/user/affiliate_cash/ledger":                  accessTokenSessionRule,
	"POST /api/user/affiliate_cash/exchange/preview":       accessTokenSessionRule,
	"POST /api/user/affiliate_cash/exchange":               accessTokenSessionRule,
	"GET /api/user/affiliate_cash/withdrawals":             accessTokenSessionRule,
	"POST /api/user/affiliate_cash/withdrawals/preview":    accessTokenSessionRule,
	"POST /api/user/affiliate_cash/withdrawals":            accessTokenSessionRule,
	"POST /api/user/affiliate_cash/withdrawals/:id/cancel": accessTokenSessionRule,
	"GET /api/user/affiliate/cash/settings":                accessTokenSessionRule,
	"PUT /api/user/affiliate/cash/settings":                accessTokenSessionRule,
	"GET /api/user/affiliate/cash/summary":                 accessTokenSessionRule,
	"GET /api/user/affiliate/cash/withdrawals":             accessTokenSessionRule,
	"GET /api/user/affiliate/cash/withdrawals/:id":         accessTokenSessionRule,
	"POST /api/user/affiliate/cash/withdrawals/:id/action": accessTokenSessionRule,

	// router/api-router.go: /api/subscription
	"GET /api/subscription/plans":                                    accessTokenScopeRule("wallet:read"),
	"GET /api/subscription/self":                                     accessTokenScopeRule("wallet:read"),
	"PUT /api/subscription/self/preference":                          accessTokenScopeRule("wallet:write"),
	"POST /api/subscription/balance/pay":                             accessTokenScopeRule("wallet:write"),
	"POST /api/subscription/epay/pay":                                accessTokenScopeRule("wallet:write"),
	"POST /api/subscription/stripe/pay":                              accessTokenScopeRule("wallet:write"),
	"POST /api/subscription/creem/pay":                               accessTokenScopeRule("wallet:write"),
	"POST /api/subscription/waffo-pancake/pay":                       accessTokenScopeRule("wallet:write"),
	"GET /api/subscription/admin/plans":                              accessTokenScopeRule("billing:read"),
	"POST /api/subscription/admin/plans":                             accessTokenScopeRule("billing:write"),
	"PUT /api/subscription/admin/plans/:id":                          accessTokenScopeRule("billing:write"),
	"PATCH /api/subscription/admin/plans/:id":                        accessTokenScopeRule("billing:write"),
	"POST /api/subscription/admin/bind":                              accessTokenScopeRule("billing:write"),
	"POST /api/subscription/admin/plans/:id/subscriptions/reset":     accessTokenScopeRule("billing:write"),
	"GET /api/subscription/admin/users/:id/subscriptions":            accessTokenScopeRule("billing:read"),
	"POST /api/subscription/admin/users/:id/subscriptions":           accessTokenScopeRule("billing:write"),
	"POST /api/subscription/admin/users/:id/subscriptions/reset":     accessTokenScopeRule("billing:write"),
	"POST /api/subscription/admin/user_subscriptions/:id/invalidate": accessTokenScopeRule("billing:write"),
	"DELETE /api/subscription/admin/user_subscriptions/:id":          accessTokenScopeRule("billing:write"),

	// 工单和截图不接受个人访问令牌，避免私密客服内容被通用 API 客户端读取。
	"GET /api/support/tickets":                                      accessTokenSessionRule,
	"GET /api/support/tickets/reminders":                            accessTokenSessionRule,
	"POST /api/support/tickets":                                     accessTokenSessionRule,
	"GET /api/support/tickets/:id":                                  accessTokenSessionRule,
	"POST /api/support/tickets/:id/read":                            accessTokenSessionRule,
	"POST /api/support/tickets/:id/messages":                        accessTokenSessionRule,
	"POST /api/support/tickets/:id/close":                           accessTokenSessionRule,
	"GET /api/support/tickets/:id/attachments/:attachment_id":       accessTokenSessionRule,
	"GET /api/support/admin/tickets":                                accessTokenSessionRule,
	"GET /api/support/admin/tickets/reminders":                      accessTokenSessionRule,
	"POST /api/support/admin/tickets/batch-delete":                  accessTokenSessionRule,
	"POST /api/support/admin/tickets/batch-status":                  accessTokenSessionRule,
	"GET /api/support/admin/tickets/:id":                            accessTokenSessionRule,
	"POST /api/support/admin/tickets/:id/read":                      accessTokenSessionRule,
	"POST /api/support/admin/tickets/:id/messages":                  accessTokenSessionRule,
	"POST /api/support/admin/tickets/:id/status":                    accessTokenSessionRule,
	"GET /api/support/admin/tickets/:id/attachments/:attachment_id": accessTokenSessionRule,

	// router/api-router.go: /api/invoice
	"GET /api/invoice/config":              accessTokenScopeRule("wallet:read"),
	"GET /api/invoice/summary":             accessTokenScopeRule("wallet:read"),
	"GET /api/invoice/orders":              accessTokenScopeRule("wallet:read"),
	"GET /api/invoice/self":                accessTokenScopeRule("wallet:read"),
	"GET /api/invoice/self/:id":            accessTokenScopeRule("wallet:read"),
	"POST /api/invoice":                    accessTokenScopeRule("wallet:write"),
	"POST /api/invoice/:id/pay":            accessTokenScopeRule("wallet:write"),
	"POST /api/invoice/:id/cancel":         accessTokenScopeRule("wallet:write"),
	"GET /api/invoice/:id/file":            accessTokenScopeRule("wallet:read"),
	"GET /api/invoice/admin":               accessTokenScopeRule("billing:read"),
	"GET /api/invoice/admin/:id":           accessTokenScopeRule("billing:read"),
	"POST /api/invoice/admin/:id/file":     accessTokenScopeRule("billing:write"),
	"POST /api/invoice/admin/:id/issue":    accessTokenScopeRule("billing:write"),
	"POST /api/invoice/admin/:id/reject":   accessTokenScopeRule("billing:write"),
	"POST /api/invoice/admin/:id/delete":   accessTokenScopeRule("billing:write"),
	"POST /api/invoice/admin/batch/delete": accessTokenScopeRule("billing:write"),

	// router/api-router.go: /api/option
	"GET /api/option/":                                           accessTokenScopeRule("option:read"),
	"GET /api/option/request_policy":                             accessTokenScopeRule("option:read"),
	"GET /api/option/intelligence_check/models":                  accessTokenScopeRule("option:read"),
	"POST /api/option/intelligence_check/run":                    accessTokenScopeRule("option:write"),
	"POST /api/option/intelligence_check/clear":                  accessTokenScopeRule("option:write"),
	"POST /api/option/channel_status/cache/clear":                accessTokenScopeRule("option:write"),
	"PATCH /api/option/request_policy":                           accessTokenScopeRule("option:write"),
	"PUT /api/option/":                                           accessTokenScopeRule("option:write"),
	"PUT /api/option/passkey/domains":                            accessTokenScopeRule("option:write"),
	"GET /api/option/group/rename":                               accessTokenScopeRule("option:read"),
	"POST /api/option/group/rename":                              accessTokenSessionRule,
	"DELETE /api/option/group/rename":                            accessTokenSessionRule,
	"GET /api/option/model_pricing":                              accessTokenScopeRule("option:read"),
	"GET /api/option/model_pricing/issues":                       accessTokenScopeRule("option:read"),
	"PATCH /api/option/model_pricing":                            accessTokenScopeRule("option:write"),
	"POST /api/option/model_pricing/convert":                     accessTokenScopeRule("option:read"),
	"POST /api/option/model_pricing/preview":                     accessTokenScopeRule("option:read"),
	"POST /api/option/payment_compliance":                        accessTokenSessionRule,
	"POST /api/option/epay/probe":                                accessTokenScopeRule("option:write"),
	"GET /api/option/channel_affinity_cache":                     accessTokenScopeRule("option:read"),
	"DELETE /api/option/channel_affinity_cache":                  accessTokenScopeRule("option:write"),
	"POST /api/option/rest_model_ratio":                          accessTokenScopeRule("option:write"),
	"GET /api/option/waffo-pancake/catalog":                      accessTokenScopeRule("option:read"),
	"POST /api/option/waffo-pancake/pair":                        accessTokenScopeRule("option:write"),
	"POST /api/option/waffo-pancake/save":                        accessTokenScopeRule("option:write"),
	"POST /api/option/waffo-pancake/subscription-product":        accessTokenScopeRule("option:write"),
	"GET /api/option/waffo-pancake/subscription-product-options": accessTokenScopeRule("option:read"),

	// router/api-router.go: /api/custom-oauth-provider, /api/ratio_sync
	"POST /api/custom-oauth-provider/discovery": accessTokenScopeRule("option:write"),
	"GET /api/custom-oauth-provider/":           accessTokenScopeRule("option:read"),
	"GET /api/custom-oauth-provider/:id":        accessTokenScopeRule("option:read"),
	"POST /api/custom-oauth-provider/":          accessTokenScopeRule("option:write"),
	"PUT /api/custom-oauth-provider/:id":        accessTokenScopeRule("option:write"),
	"DELETE /api/custom-oauth-provider/:id":     accessTokenScopeRule("option:write"),
	"GET /api/ratio_sync/channels":              accessTokenScopeRule("option:read"),
	"POST /api/ratio_sync/fetch":                accessTokenScopeRule("option:write"),

	// router/api-router.go: /api/performance, /api/system-task, /api/system-info
	"GET /api/performance/stats":                   accessTokenScopeRule("ops:read"),
	"DELETE /api/performance/disk_cache":           accessTokenScopeRule("ops:write"),
	"POST /api/performance/reset_stats":            accessTokenScopeRule("ops:write"),
	"POST /api/performance/gc":                     accessTokenScopeRule("ops:write"),
	"GET /api/performance/logs":                    accessTokenScopeRule("ops:read"),
	"DELETE /api/performance/logs":                 accessTokenScopeRule("ops:write"),
	"POST /api/system-task/log-cleanup":            accessTokenScopeRule("ops:write"),
	"GET /api/system-task/list":                    accessTokenScopeRule("ops:read"),
	"DELETE /api/system-task/history":              accessTokenScopeRule("ops:write"),
	"GET /api/system-task/current":                 accessTokenScopeRule("ops:read"),
	"GET /api/system-task/:task_id":                accessTokenScopeRule("ops:read"),
	"GET /api/system-info/instances":               accessTokenScopeRule("ops:read"),
	"GET /api/system-info/sync":                    accessTokenScopeRule("ops:read"),
	"DELETE /api/system-info/stale-instances":      accessTokenScopeRule("ops:write"),
	"DELETE /api/system-info/instances/:node_name": accessTokenScopeRule("ops:write"),

	// router/api-router.go: /api/plugin/task
	"GET /api/plugin/task":                           accessTokenScopeRule("plugin:read"),
	"POST /api/plugin/task":                          accessTokenScopeRule("plugin:write"),
	"PUT /api/plugin/task":                           accessTokenScopeRule("plugin:write"),
	"GET /api/plugin/task/runtime/status":            accessTokenScopeRule("plugin:read"),
	"GET /api/plugin/task/marketplace/sources":       accessTokenScopeRule("plugin:read"),
	"PUT /api/plugin/task/marketplace/sources":       accessTokenScopeRule("plugin:write"),
	"GET /api/plugin/task/:key":                      accessTokenScopeRule("plugin:read"),
	"GET /api/plugin/task/:key/icon":                 accessTokenScopeRule("plugin:read"),
	"GET /api/plugin/task/:key/versions":             accessTokenScopeRule("plugin:read"),
	"POST /api/plugin/task/:key/activate":            accessTokenScopeRule("plugin:write"),
	"POST /api/plugin/task/:key/status":              accessTokenScopeRule("plugin:write"),
	"POST /api/plugin/task/:key/dryrun":              accessTokenScopeRule("plugin:write"),
	"DELETE /api/plugin/task/:key/versions/:version": accessTokenScopeRule("plugin:write"),
	// router/api-router.go: /api/request_plugin
	"PUT /api/request_plugin/instances":      accessTokenScopeRule("plugin:write"),
	"POST /api/request_plugin/dry_run":       accessTokenScopeRule("plugin:write"),
	"GET /api/request_plugin/claude_refusal": accessTokenSessionRule,
	"PUT /api/request_plugin/claude_refusal": accessTokenSessionRule,

	// router/channel-router.go: the key route is RootAuth, not Casbin-guarded.
	"POST /api/channel/:id/key": accessTokenScopeRule(service.AccessTokenScopeOf(authz.ChannelSecretView)),

	// router/authz-router.go
	"GET /api/authz/catalog": accessTokenScopeRule("user:read"),

	// router/api-router.go: /api/token
	"GET /api/token/":                 accessTokenScopeRule("api_key:read"),
	"GET /api/token/search":           accessTokenScopeRule("api_key:read"),
	"GET /api/token/auto-groups":      accessTokenScopeRule("api_key:read"),
	"GET /api/token/:id":              accessTokenScopeRule("api_key:read"),
	"GET /api/token/:id/usage":        accessTokenScopeRule("usage:read"),
	"GET /api/token/:id/usage/export": accessTokenScopeRule("usage:read"),
	"POST /api/token/:id/key":         accessTokenScopeRule("api_key:reveal"),
	"POST /api/token/":                accessTokenScopeRule("api_key:write"),
	"PUT /api/token/":                 accessTokenScopeRule("api_key:write"),
	"DELETE /api/token/:id":           accessTokenScopeRule("api_key:write"),
	"POST /api/token/batch":           accessTokenScopeRule("api_key:write"),
	"POST /api/token/batch/keys":      accessTokenScopeRule("api_key:reveal"),

	// router/api-router.go: /api/redemption
	"GET /api/redemption/":           accessTokenScopeRule("redemption:read"),
	"GET /api/redemption/search":     accessTokenScopeRule("redemption:read"),
	"GET /api/redemption/:id":        accessTokenScopeRule("redemption:read"),
	"POST /api/redemption/search":    accessTokenScopeRule("redemption:read"),
	"POST /api/redemption/":          accessTokenScopeRule("redemption:write"),
	"POST /api/redemption/batch":     accessTokenScopeRule("redemption:write"),
	"PUT /api/redemption/":           accessTokenScopeRule("redemption:write"),
	"DELETE /api/redemption/invalid": accessTokenScopeRule("redemption:write"),
	"DELETE /api/redemption/:id":     accessTokenScopeRule("redemption:write"),

	// router/api-router.go: /api/audit, /api/log, /api/data
	"GET /api/audit/self":                       accessTokenScopeRule("usage:read"),
	"GET /api/log/":                             accessTokenScopeRule("log:read"),
	"GET /api/log/stat":                         accessTokenScopeRule("log:read"),
	"GET /api/log/self/stat":                    accessTokenScopeRule("usage:read"),
	"GET /api/log/channel_affinity_usage_cache": accessTokenScopeRule("log:read"),
	"GET /api/log/search":                       accessTokenScopeRule("log:read"),
	"GET /api/log/self":                         accessTokenScopeRule("usage:read"),
	"GET /api/log/self/search":                  accessTokenScopeRule("usage:read"),
	"GET /api/log/export":                       accessTokenScopeRule("log:read"),
	"GET /api/log/self/export":                  accessTokenScopeRule("usage:read"),
	"GET /api/data/":                            accessTokenScopeRule("log:read"),
	"GET /api/data/perf-metrics/summary":        accessTokenScopeRule("log:read"),
	"GET /api/data/users":                       accessTokenScopeRule("log:read"),
	"GET /api/data/self":                        accessTokenScopeRule("usage:read"),
	"GET /api/data/flow":                        accessTokenScopeRule("log:read"),
	"GET /api/data/flow/self":                   accessTokenScopeRule("usage:read"),

	// router/api-router.go: /api/group, /api/prefill_group
	"GET /api/group/":               accessTokenScopeRule("group:read"),
	"GET /api/prefill_group/":       accessTokenScopeRule("group:read"),
	"POST /api/prefill_group/":      accessTokenScopeRule("group:write"),
	"PUT /api/prefill_group/":       accessTokenScopeRule("group:write"),
	"DELETE /api/prefill_group/:id": accessTokenScopeRule("group:write"),

	// router/api-router.go: /api/mj, /api/task
	"GET /api/mj/self":                 accessTokenScopeRule("usage:read"),
	"GET /api/mj/":                     accessTokenScopeRule("log:read"),
	"GET /api/task/self":               accessTokenScopeRule("usage:read"),
	"GET /api/task":                    accessTokenScopeRule("log:read"),
	"GET /api/task/:task_id/artifacts": accessTokenScopeRule("usage:read"),

	// router/api-router.go: /api/vendors, /api/models (admin)
	"POST /api/vendors/operations/preview":  accessTokenScopeRule("model:read"),
	"POST /api/vendors/operations":          accessTokenScopeRule("model:write"),
	"GET /api/vendors/":                     accessTokenScopeRule("model:read"),
	"GET /api/vendors/search":               accessTokenScopeRule("model:read"),
	"GET /api/vendors/:id":                  accessTokenScopeRule("model:read"),
	"POST /api/vendors/":                    accessTokenScopeRule("model:write"),
	"PUT /api/vendors/":                     accessTokenScopeRule("model:write"),
	"DELETE /api/vendors/:id":               accessTokenScopeRule("model:write"),
	"GET /api/models/sync_upstream/preview": accessTokenScopeRule("model:read"),
	"POST /api/models/sync_upstream":        accessTokenScopeRule("model:write"),
	"POST /api/models/delete":               accessTokenScopeRule("model:write"),
	"GET /api/models/missing":               accessTokenScopeRule("model:read"),
	"GET /api/models/square_usage":          accessTokenScopeRule("log:read"),
	"GET /api/models/":                      accessTokenScopeRule("model:read"),
	"GET /api/models/search":                accessTokenScopeRule("model:read"),
	"GET /api/models/:id":                   accessTokenScopeRule("model:read"),
	"POST /api/models/":                     accessTokenScopeRule("model:write"),
	"PUT /api/models/":                      accessTokenScopeRule("model:write"),
	"DELETE /api/models/:id":                accessTokenScopeRule("model:write"),

	// router/api-router.go: /api/deployments
	"GET /api/deployments/settings":                     accessTokenScopeRule("deployment:read"),
	"POST /api/deployments/settings/test-connection":    accessTokenScopeRule("deployment:write"),
	"GET /api/deployments/":                             accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/search":                       accessTokenScopeRule("deployment:read"),
	"POST /api/deployments/test-connection":             accessTokenScopeRule("deployment:write"),
	"GET /api/deployments/hardware-types":               accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/locations":                    accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/available-replicas":           accessTokenScopeRule("deployment:read"),
	"POST /api/deployments/price-estimation":            accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/check-name":                   accessTokenScopeRule("deployment:read"),
	"POST /api/deployments/":                            accessTokenScopeRule("deployment:write"),
	"GET /api/deployments/:id":                          accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/:id/logs":                     accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/:id/containers":               accessTokenScopeRule("deployment:read"),
	"GET /api/deployments/:id/containers/:container_id": accessTokenScopeRule("deployment:read"),
	"PUT /api/deployments/:id":                          accessTokenScopeRule("deployment:write"),
	"PUT /api/deployments/:id/name":                     accessTokenScopeRule("deployment:write"),
	"POST /api/deployments/:id/extend":                  accessTokenScopeRule("deployment:write"),
	"DELETE /api/deployments/:id":                       accessTokenScopeRule("deployment:write"),

	// router/relay-router.go
	"POST /pg/chat/completions": accessTokenSessionRule,
}

var (
	dashboardRoutesMu    sync.RWMutex
	permissionRouteRules = map[string]accessTokenRouteRule{}
	dashboardPostAliases = map[string]string{}
)

// DeclareDashboardPostAlias binds a POST route to the original operation for
// authorization and audit actions. The actual request method and path remain
// unchanged in the audit log.
func DeclareDashboardPostAlias(method, path, postPath string) {
	original, alias := method+" "+path, "POST "+postPath
	if _, ok := accessTokenRouteRules[original]; !ok {
		panic("missing access token rule for " + original)
	}
	if _, ok := accessTokenRouteRules[alias]; ok {
		panic("duplicate dashboard route " + alias)
	}
	dashboardRoutesMu.Lock()
	defer dashboardRoutesMu.Unlock()
	if existing, ok := dashboardPostAliases[alias]; ok && existing != original {
		panic("conflicting dashboard alias " + alias)
	}
	dashboardPostAliases[alias] = original
}

func dashboardOperation(key string) string {
	if !strings.HasPrefix(key, "POST ") {
		return key
	}
	dashboardRoutesMu.RLock()
	original, ok := dashboardPostAliases[key]
	dashboardRoutesMu.RUnlock()
	if ok {
		return original
	}
	return key
}

// DeclareAccessTokenPermissionRoute records that the Casbin permission guarding
// a route is also the token scope it requires. It runs while routes are
// registered and panics on conflicting declarations.
func DeclareAccessTokenPermissionRoute(method, fullPath string, permission authz.Permission) {
	key := method + " " + fullPath
	rule := accessTokenScopeRule(service.AccessTokenScopeOf(permission))
	if _, ok := accessTokenRouteRules[key]; ok {
		panic(fmt.Sprintf("access token route %s is declared twice", key))
	}
	dashboardRoutesMu.Lock()
	defer dashboardRoutesMu.Unlock()
	if existing, ok := permissionRouteRules[key]; ok && existing != rule {
		panic(fmt.Sprintf("access token route %s is declared with %s and %s", key, existing.scope, rule.scope))
	}
	permissionRouteRules[key] = rule
}

// AccessTokenRouteRule returns the rule for "METHOD /full/path".
func AccessTokenRouteRule(key string) (accessTokenRouteRule, bool) {
	if rule, ok := accessTokenRouteRules[dashboardOperation(key)]; ok {
		return rule, true
	}
	dashboardRoutesMu.RLock()
	defer dashboardRoutesMu.RUnlock()
	rule, ok := permissionRouteRules[key]
	return rule, ok
}

// AccessTokenRouteRuleKeys lists every declared route key, sorted.
func AccessTokenRouteRuleKeys() []string {
	dashboardRoutesMu.RLock()
	keys := slices.Collect(maps.Keys(permissionRouteRules))
	keys = slices.AppendSeq(keys, maps.Keys(dashboardPostAliases))
	dashboardRoutesMu.RUnlock()
	keys = slices.AppendSeq(keys, maps.Keys(accessTokenRouteRules))
	slices.Sort(keys)
	return keys
}

// Scope returns the token scope the rule requires, or "" for any/session rules.
func (rule accessTokenRouteRule) Scope() string {
	return rule.scope
}

// Kind names the rule category: "scope", "any" or "session".
func (rule accessTokenRouteRule) Kind() string {
	switch rule.kind {
	case accessTokenRuleScope:
		return "scope"
	case accessTokenRuleAny:
		return "any"
	case accessTokenRuleSession:
		return "session"
	}
	return ""
}
