/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { AxiosRequestConfig, AxiosResponse } from 'axios'

import type {
  AffiliateCashConfig,
  AffiliateWithdrawal,
  AffiliateWithdrawalInput,
  AffiliateWithdrawalPreview,
} from '@/features/affiliate-cash/types'
import type { BulletinInput, ManagedBulletin } from '@/features/bulletins/types'
import type { ApiKey } from '@/features/keys/types'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export type SubsiteApplication = {
  id: number
  user_id?: number
  name: string
  slug: string
  contact: string
  reason?: string
  status: string
  review_note: string
  created_at?: number
  fee?: { charged_quota: number; status: string }
}

export type SubsiteApplicationFee = {
  enabled: boolean
  minimum_paid_quota: number
  fee_quota: number
  application_enabled: boolean
  automatic_approval?: boolean
  version: number
}

export type SubsiteReferralRequirements = {
  downstream_minimum: number
  upstream_minimum: number
  rebate_groups: string[] | null
}

export type SubsiteReferralSettings = {
  authorized: boolean
  enabled: boolean
  rate_bps: number | null
  base_rate_bps: number
  max_rate_bps: number
  owner_available_quota?: number
  available_commission_units?: number
  version: number
  requirements?: SubsiteReferralRequirements
}

export type SubsiteReferralMember = {
  id: number
  username: string
  rate_bps: number | null
}

export type SubsiteReferralSummary = {
  enabled: boolean
  effective_rate_bps: number
  invite_code: string
  invitees: number
  credited_quota: number
  pending_quota: number
  frozen_quota: number
  unrecovered_quota: number
  requirements?: SubsiteReferralRequirements
  own_paid_quota?: number
  weekly_rebate_available_quota?: number
}

export type SubsiteReferralRecord = {
  id: number
  business_date: string
  finished_at: number
  status:
    | 'pending'
    | 'frozen'
    | 'credited'
    | 'ungranted'
    | 'partially_reversed'
    | 'reversed'
  proposed_quota: number
  credited_quota: number
  reversed_quota: number
}

export type SubsiteApplicationFeePolicy = SubsiteApplicationFee & {
  default_mixed_rebates?: boolean
  platform_funding_enabled?: boolean
}
export type SubsiteApplicationOffer = SubsiteApplicationFee & {
  verified_paid_quota: number
  total_paid_quota?: number
  redeemed_quota?: number
  eligible_recharge_quota?: number
  charge_quota: number
  can_apply: boolean
}

export type SubsiteBrand = {
  name: string
  tagline: string
  contact: string
  logo_url: string
  footer: string
  show_main_announcements: boolean
  model_plaza_description?: string
}

export type Subsite = SubsiteBrand & {
  id: number
  owner_id: number
  slug: string
  status: string
  primary_domain_id?: number
  settlement_days: number
  commission_bps: number
  withdrawals_enabled: boolean
  invoice_enabled?: boolean
  mixed_rebates: boolean
  takeover_enabled: boolean
  daily_operating_limit_units: number
  max_redeem_quota: number
}

export type SubsiteDomain = {
  id: number
  host: string
  status: string
  txt_name?: string
  txt_value?: string
  dns_zone_hint?: string
  verified_at: number
  cname_ready_at: number
  https_ready_at: number
  platform: boolean
  retired_host?: string
  failed_since?: number
  activation_retry_until?: number
  activation_recheck_pending?: boolean
}
export type SubsiteDomainReadiness = {
  activation_retry_until?: number
  dns_verified?: boolean
  txt_verified: boolean
  cname_ready: boolean
  https_ready: boolean
  routing_ready: boolean
  cname_target: string
  routing_dns_method?: 'cname' | 'address'
}

export type SubsiteGroup = {
  id?: number
  group_name: string
  display_name: string
  description: string
  enabled: boolean
  authorized: boolean
  platform_disabled?: boolean
  configured?: boolean
  needs_reconfigure?: boolean
  platform?: string
  revision?: number
  create_only?: boolean
  base_ratio: number
  retail_ratio: number
  procurement_rate?: number | null
  commission_eligible?: boolean
  rebate_eligible?: boolean
  sort_order?: number
}
export type SubsiteGroupImpact = {
  group_id: number
  group_name: string
  site_id: number
  current_base_ratio: number
  next_base_ratio: number
  retail_ratio: number
  will_disable: boolean
  affected_user_count: number
  affected_user_ids: number[] | null
}

export type SubsiteDetail = {
  site: Subsite | null
  opening_application_id?: number
  domains: SubsiteDomain[]
  groups: SubsiteGroup[]
  platform_group_ratios?: Record<string, number>
  platform_funding_enabled: boolean
  cname_target?: string
  cname_claim_enabled?: boolean
}

type SubsiteResponse<T> = { success: boolean; data: T; message?: string }

export function domainActivationPollInterval(detail?: SubsiteDetail) {
  if (
    detail?.domains?.some(
      (domain) =>
        domain.status === 'pending' &&
        (domain.activation_retry_until ?? 0) * 1000 > Date.now()
    )
  ) {
    return 15_000
  }
  return detail?.domains?.some((domain) => domain.activation_recheck_pending)
    ? 60_000
    : false
}

export type SubsitePage<T> = {
  items: T[]
  total: number
  page: number
  page_size: number
}
export type PageParams = { p: number; page_size: number }
type AdminWithdrawalParams = PageParams & {
  status?: AffiliateWithdrawal['status']
}
export type SubsiteWithdrawal = AffiliateWithdrawal & {
  site_id: number
  site_name?: string
  commission_debit_units?: number
}
export type AdminSubsiteWithdrawal = SubsiteWithdrawal & {
  site_name: string
}
export type SubsiteWithdrawalEvent = {
  id: number
  operator_id: number
  action: string
  status: AffiliateWithdrawal['status']
  reason: string
  transaction_id: string
  actual_amount: string
  network: string
  address: string
  created_at: number
}
export type SubsiteWithdrawalDetail = {
  withdrawal: SubsiteWithdrawal
  attempts: SubsiteWithdrawalEvent[]
  corrections: SubsiteWithdrawalEvent[]
}
type AdminWithdrawalSummary = {
  pending_count: number
  completed_net_amount: string
  completed_fee: string
}
type AdminSubsiteUserParams = PageParams & { keyword: string }
type SubsiteOrderParams = PageParams & {
  order_no?: string
  user_id?: string
  status?: string
}
export type SubsiteProof = { body: string; token: string }
type CommissionEntry = {
  id: number
  reference: string
  gross_units: number
  confirmed_units: number
  reversed_units: number
  spent_units: number
  available_at: number
  confirmed_at: number
  frozen_at: number
}
export type SubsiteCommission = {
  available_units: number
  pending_units: number
  frozen_units: number
  transferred_units: number
  debt_units: number
}
export type SubsiteAudit = {
  id: number
  actor_id: number
  action: string
  payment_evidence?: string
  subject_id: number
  created_at: number
}
export type SubsiteNotice = Pick<
  SubsiteAudit,
  'id' | 'action' | 'subject_id' | 'created_at'
> & {
  site_id: number
}
export type SubsiteCodeKind = 'standard' | 'bonus'
type RedeemCodeParams = PageParams & { kind: SubsiteCodeKind }
export type SubsiteRedeemCode = {
  id: number
  operation_id: number
  owner_id?: number
  source?: string
  created_at?: number
  code?: string
  quota: number
  expires_at: number
  status: string
  used_by: number
  used_at?: number
  remark?: string
}
export type SubsiteSecurityMode = 'inherit' | 'off' | 'custom'
type SubsiteRegisteredUser = {
  id: number
  username: string
  display_name: string
  status: number
  created_at?: number
}
export type SubsiteUser = SubsiteRegisteredUser & {
  key_count?: number
  paid_top_up_quota?: number
  wallet?: {
    available_quota: number
    spent_quota: number
    settled_requests: number
    last_settled_at: number
  }
}
export type SubsiteUserGroup = {
  subsite_group_id: number
  enabled: boolean
  ratio: number
}
export type SubsiteOrder = {
  id: number
  user_id: number
  order_no: string
  currency: string
  paid_minor: number
  net_units: number
  cleared_at: number
  original_quota: number
  available: number
  held: number
  consumed: number
  refunded: number
  created_at: number
}
type SubsitePaymentOrder = {
  id: number
  user_id: number
  order_no: string
  status: string
  currency: string
  paid_minor: number | null
  refunded_minor: number | null
  original_quota: number | null
  available: number | null
  created_at: number
}
export type SubsiteClosure = {
  available_paid_quota: number
  held_paid_quota: number
  pending_topups: number
  pending_refunds: number
  unused_codes: number
  open_withdrawals: number
  open_usage_holds: number
  pending_subscription_orders: number
  pending_subscription_refunds: number
  pending_subscription_settlements: number
  payment_disputes: number
}
export type SubsiteOwnerTransfer = {
  supply_credentials?: number
  owner_id: number
  can_transfer: boolean
  status: string
  open_holds: number
  pending_orders: number
  pending_refunds: number
  open_tickets: number
  active_codes: number
  open_withdrawals: number
  pending_disputes: number
  pending_commissions: number
  available_commission_units: number
  debt_units: number
}
type SubsiteOverviewPeriod = {
  start: number
  end: number
  recharge_minor: number
  charged_quota: number
  requests: number
  tokens: number
}
export type SubsiteOverview = {
  users: number
  enabled_groups: number
  open_tickets: number
  pending_refunds: number
  unsettled_recharges: number
  open_payment_disputes: number
  pending_reconciliation_quota: number
  token_logs_enabled: boolean
  today: SubsiteOverviewPeriod
  last_7_days: SubsiteOverviewPeriod
  last_30_days: SubsiteOverviewPeriod
}
export type SubsiteTakeover = {
  site_id: number
  allowed: boolean
  accepted_at: number
  available: number
  held: number
  disputed?: number
}
export type SubsiteRecovery = {
  expires_at: number
}
export type SubsiteRefund = {
  id: number
  user_id: number
  batch_id: number
  reference: string
  quota: number
  paid_minor: number
  currency: string
  status: 'pending' | 'queued' | 'processing' | 'refunded' | 'failed'
  evidence: string
  created_at: number
}
export type SubsitePaymentDispute = {
  id: number
  order_no: string
  reference: string
  reason: string
  status: 'open' | 'cleared' | 'loss_review' | 'applied'
  evidence: string
  loss_minor: number
  settlement_evidence: string
  net_loss_units: number
  created_at: number
  resolved_at: number
}
export type SubsiteSubscriptionSettlement = {
  id: number
  request_id: string
  user_id: number
  user_subscription_id: number
  pre_consumed: number
  final_quota: number
  cycle_started_at: number
  updated_at: number
}
export type SubsiteUsageCorrectionInput = {
  reference: string
  evidence: string
  remaining_quota: number
  floor_units: number
  procurement_units: number
}
export type SubsiteUsageCorrection = SubsiteUsageCorrectionInput & {
  id: number
  user_id: number
  returned_quota: number
  reversed_units: number
  rebate_loss_units: number
  created_at: number
}
export type SubsiteWalletHold = {
  id: number
  user_id: number
  team_id: number
  reference: string
  quota: number
  created_at: number
  status: 'held' | 'released' | 'settled'
  reviewed_by: number
  review_evidence: string
  known_result: boolean
  can_review: boolean
  can_settle: boolean
  can_waive: boolean
  expected_quota?: number
}
export type SubsiteSubscriptionOffer = { plan_id: number; price_minor: number }
export type SubsiteRewardRule = {
  enabled: boolean
  quota: number
  daily_limit: number
  total_limit: number
}
export type SubsiteRewardPolicy = {
  site_id: number
  version: number
  telegram_notifications: boolean
  checkin: SubsiteRewardRule
  telegram_trial: SubsiteRewardRule
  base_rate_bps: number
  consume_rebate_daily_limit: number
  consume_rebate_total_limit: number
}
export type SubsiteSubscriptionOrder = {
  id: number
  user_id: number
  plan_id: number
  trade_no: string
  status: string
  paid_minor: number
  closure_refund: '' | 'review' | 'processing' | 'refunded'
  closure_refund_minor: number
  closure_refund_version: number
}
export type SubsiteSubscriptionRefundAction = 'start' | 'confirm' | 'fail'
export type SubsiteSubscriptionOffers = {
  offers: SubsiteSubscriptionOffer[]
  plans: { id: number; title: string; price_amount: number; enabled: boolean }[]
  sales_enabled: boolean
}
export type SubsiteSecurity = {
  turnstile_mode: SubsiteSecurityMode
  turnstile_site_key: string
  turnstile_secret_configured: boolean
  captcha_provider?: 'turnstile' | 'tencent' | 'aliyun'
  captcha_prefix?: string
  captcha_cloud_id?: string
  captcha_cloud_key_configured?: boolean
  oauth_inherit_available?: Record<string, boolean>
  mail_mode: SubsiteSecurityMode
  mail_host: string
  mail_port: number
  mail_address: string
  mail_account: string
  mail_password_configured: boolean
  github_mode?: SubsiteSecurityMode
  github_client_id?: string
  github_client_secret_configured?: boolean
  google_mode?: SubsiteSecurityMode
  google_client_id?: string
  google_client_secret_configured?: boolean
  oidc_available?: boolean
  oidc_mode?: SubsiteSecurityMode
  oidc_client_id?: string
  oidc_client_secret_configured?: boolean
  linuxdo_mode?: SubsiteSecurityMode
  linuxdo_client_id?: string
  linuxdo_client_secret_configured?: boolean
  wechat_mode?: SubsiteSecurityMode
  wechat_client_id?: string
  wechat_client_secret_configured?: boolean
  dingtalk_mode?: SubsiteSecurityMode
  dingtalk_client_id?: string
  dingtalk_client_secret_configured?: boolean
}

export type ApplicationInput = Pick<
  SubsiteApplication,
  'name' | 'slug' | 'contact' | 'reason'
>
export type CreateSubsiteInput = Pick<Subsite, 'name' | 'slug' | 'owner_id'>
export type ReviewInput = {
  status: 'approved' | 'rejected' | 'closed'
  review_note: string
}
export type SubsitePolicy = Pick<
  Subsite,
  | 'status'
  | 'settlement_days'
  | 'commission_bps'
  | 'withdrawals_enabled'
  | 'invoice_enabled'
  | 'mixed_rebates'
  | 'takeover_enabled'
  | 'daily_operating_limit_units'
  | 'max_redeem_quota'
>

const applicationPath = '/api/user/self/subsite-application'
const adminPath = '/api/admin/subsites'
export const ownerPath = (id: number) => `/api/subsites/${id}/owner`
const subsiteReadPath = (id: number, admin: boolean) =>
  admin ? `${adminPath}/${id}` : ownerPath(id)
const takeoverPath = '/api/user/self/subsite-takeover'

export async function read<T>(
  request: Promise<AxiosResponse<SubsiteResponse<T>>>
): Promise<T> {
  return requireServerSuccess((await request).data).data
}

export const maxSubsiteGroupBatchSize = 300

export const subsiteKeys = {
  applicationOffer: (userId: number | undefined) =>
    ['subsites', 'application-offer', userId] as const,
  applicationFee: ['subsites', 'application-fee'] as const,
  users: (id: number, params: PageParams & { username: string }) =>
    ['subsites', 'users', id, params] as const,
  userGroups: (id: number, userId: number, admin = false) =>
    ['subsites', 'user-groups', id, userId, admin] as const,
  userKeys: (id: number, userId: number, params: PageParams, admin = false) =>
    ['subsites', 'user-keys', id, userId, admin, params] as const,
  orders: (id: number, params: SubsiteOrderParams, admin = false) =>
    ['subsites', 'orders', id, admin, params] as const,
  announcements: (id: number, params: PageParams, admin = false) =>
    ['subsites', 'announcements', id, admin, params] as const,
  security: (id: number, admin = false) =>
    ['subsites', 'security', id, admin] as const,
  withdrawalConfig: (id: number, admin = false) =>
    ['subsites', 'withdrawal-config', id, admin] as const,
  withdrawals: (id: number, admin: boolean, params: PageParams) =>
    ['subsites', 'withdrawals', id, admin, params] as const,
  withdrawalDetail: (id: number, orderId: number, admin: boolean) =>
    ['subsites', 'withdrawal-detail', id, orderId, admin] as const,
  all: ['subsites'] as const,
  application: (userId: number | undefined) =>
    ['subsites', 'application', userId] as const,
  owner: (userId: number | undefined) => ['subsites', 'owner', userId] as const,
  notices: (userId: number, params: PageParams) =>
    ['subsites', 'notices', userId, params] as const,
  adminNotices: (siteId: number, params: PageParams) =>
    ['subsites', 'admin', siteId, 'notices', params] as const,
  overview: (id: number) => ['subsites', 'overview', id] as const,
  adminSites: (params: PageParams) =>
    ['subsites', 'admin', 'sites', params] as const,
  adminApplications: (params: PageParams) =>
    ['subsites', 'admin', 'applications', params] as const,
  adminWithdrawals: (params: AdminWithdrawalParams) =>
    ['subsites', 'admin', 'withdrawals', params] as const,
  adminWithdrawalSummary: ['subsites', 'admin', 'withdrawals', 'summary'] as const,
  adminSite: (id: number) => ['subsites', 'admin', 'detail', id] as const,
  adminUsers: (id: number, params: AdminSubsiteUserParams) =>
    ['subsites', 'admin', id, 'users', params] as const,
  closure: (id: number) => ['subsites', 'admin', id, 'closure'] as const,
  ownerTransfer: (id: number) =>
    ['subsites', 'admin', id, 'owner-transfer'] as const,
  takeover: (userId: number) => ['subsites', 'takeover', userId] as const,
  adminRecharges: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'recharges', params] as const,
  adminRefunds: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'refunds', params] as const,
  adminPaymentDisputes: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'payment-disputes', params] as const,
  adminUsageCorrections: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'usage-corrections', params] as const,
  adminWalletHolds: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'wallet-holds', params] as const,
  adminSubscriptionOffers: (id: number) =>
    ['subsites', 'admin', id, 'subscription-offers'] as const,
  adminRewards: (id: number) => ['subsites', 'admin', id, 'rewards'] as const,
  adminSubscriptionOrders: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'subscription-orders', params] as const,
  adminSubscriptionSettlements: (id: number, params: PageParams) =>
    ['subsites', 'admin', id, 'subscription-settlements', params] as const,
  commission: (id: number) => ['subsites', 'commission', id] as const,
  commissionEntries: (id: number, params: PageParams) =>
    ['subsites', 'commission-entries', id, params] as const,
  audit: (id: number, admin: boolean, params: PageParams) =>
    ['subsites', 'audit', id, admin, params] as const,
  redeemCodes: (id: number, params: RedeemCodeParams) =>
    ['subsites', 'redeem-codes', id, params] as const,
}

export function proofConfig(proof: SubsiteProof): AxiosRequestConfig {
  return {
    headers: {
      'Content-Type': 'application/json',
      'X-Security-Proof': proof.token,
    },
  }
}

export const subsites = {
  myReferral: (signal: AbortSignal) =>
    read<SubsiteReferralSummary>(
      api.get('/api/user/self/subsite-referrals', { signal })
    ),
  myReferralRecords: (params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteReferralRecord>>(
      api.get('/api/user/self/subsite-referrals/records', { params, signal })
    ),
  referrals: (id: number, signal: AbortSignal, admin = false) =>
    read<SubsiteReferralSettings>(
      api.get(`${subsiteReadPath(id, admin)}/referrals`, { signal })
    ),
  referralMembers: (
    id: number,
    params: PageParams & { username: string },
    signal: AbortSignal,
    admin = false
  ) =>
    read<SubsitePage<SubsiteReferralMember>>(
      api.get(`${subsiteReadPath(id, admin)}/referrals/users`, { params, signal })
    ),
  saveReferrals: (id: number, proof: SubsiteProof) =>
    read(api.put(`${ownerPath(id)}/referrals`, proof.body, proofConfig(proof))),
  saveReferralRate: (id: number, userId: number, proof: SubsiteProof) =>
    read(
      api.put(
        `${ownerPath(id)}/referrals/users/${userId}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  notices: (params: PageParams, signal: AbortSignal, siteId?: number) =>
    read<SubsitePage<SubsiteNotice>>(
      api.get(
        siteId === undefined
          ? '/api/user/self/subsite-notices'
          : `${adminPath}/${siteId}/notices`,
        { params, signal }
      )
    ),
  applicationOffer: (signal: AbortSignal) =>
    read<SubsiteApplicationOffer>(
      api.get(`${applicationPath}/fee`, { signal })
    ),
  applicationFee: (signal: AbortSignal) =>
    read<SubsiteApplicationFeePolicy>(
      api.get(`${adminPath}/application-fee`, { signal })
    ),
  saveApplicationFee: (proof: SubsiteProof) =>
    read(
      api.put(`${adminPath}/application-fee`, proof.body, proofConfig(proof))
    ),
  withdrawApplication: (id: number) =>
    read(api.post(`${applicationPath}/${id}/withdraw`)),
  users: (
    id: number,
    params: PageParams & { username: string },
    signal: AbortSignal
  ) =>
    read<SubsitePage<SubsiteUser>>(
      api.get(`${ownerPath(id)}/users`, { signal, params })
    ),
  userGroups: async (
    id: number,
    userId: number,
    signal: AbortSignal,
    admin = false
  ) => {
    const url = `${subsiteReadPath(id, admin)}/users/${userId}/groups`
    const first = await read<SubsitePage<SubsiteUserGroup>>(
      api.get(url, { signal, params: { p: 1, page_size: 100 } })
    )
    const remaining = Math.max(0, Math.ceil(first.total / first.page_size) - 1)
    const pages = await Promise.all(
      Array.from({ length: remaining }, (_, index) =>
        read<SubsitePage<SubsiteUserGroup>>(
          api.get(url, {
            signal,
            params: { p: index + 2, page_size: first.page_size },
          })
        )
      )
    )
    return [first, ...pages].flatMap((page) => page.items)
  },
  saveUserStatus: (id: number, proof: SubsiteProof) =>
    read(
      api.put(`${ownerPath(id)}/users/status`, proof.body, proofConfig(proof))
    ),
  sendUserResetEmail: (id: number, userId: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${ownerPath(id)}/users/${userId}/reset-email`,
        proof.body,
        proofConfig(proof)
      )
    ),
  userKeys: (
    id: number,
    userId: number,
    params: PageParams,
    signal: AbortSignal,
    admin = false
  ) =>
    read<SubsitePage<ApiKey>>(
      api.get(`${subsiteReadPath(id, admin)}/users/${userId}/tokens`, {
        params,
        signal,
      })
    ),
  saveUserGroup: (id: number, proof: SubsiteProof) =>
    read(
      api.put(`${ownerPath(id)}/users/group`, proof.body, proofConfig(proof))
    ),
  disableUserKey: (
    id: number,
    userId: number,
    tokenId: number,
    proof: SubsiteProof
  ) =>
    read(
      api.post(
        `${ownerPath(id)}/users/${userId}/tokens/${tokenId}/disable`,
        proof.body,
        proofConfig(proof)
      )
    ),
  orders: (
    id: number,
    params: SubsiteOrderParams,
    signal: AbortSignal,
    admin = false
  ) =>
    read<SubsitePage<SubsitePaymentOrder>>(
      api.get(`${subsiteReadPath(id, admin)}/orders`, {
        signal,
        params: { ...params, view: 'payments' },
      })
    ),
  announcements: (
    id: number,
    params: PageParams,
    signal: AbortSignal,
    admin = false
  ) =>
    read<SubsitePage<ManagedBulletin>>(
      api.get(`${admin ? `${adminPath}/${id}` : ownerPath(id)}/announcements`, {
        signal,
        params,
      })
    ),
  saveAnnouncement: (id: number, body: BulletinInput, itemId?: number) => {
    const url = `${ownerPath(id)}/announcements`
    return itemId
      ? read(api.put(`${url}/${itemId}`, body))
      : read(api.post(url, body))
  },
  removeAnnouncement: (id: number, itemId: number) =>
    read(api.delete(`${ownerPath(id)}/announcements/${itemId}`)),
  withdrawalConfig: (id: number, signal: AbortSignal, admin = false) =>
    read<AffiliateCashConfig>(
      api.get(`${admin ? `${adminPath}/${id}` : ownerPath(id)}/withdrawals/config`, { signal })
    ),
  withdrawals: (
    id: number,
    admin: boolean,
    params: PageParams,
    signal: AbortSignal
  ) =>
    read<SubsitePage<SubsiteWithdrawal>>(
      api.get(`${admin ? `${adminPath}/${id}` : ownerPath(id)}/withdrawals`, {
        signal,
        params,
      })
    ),
  withdrawalDetail: (
    id: number,
    orderId: number,
    admin: boolean,
    signal: AbortSignal
  ) =>
    read<SubsiteWithdrawalDetail>(
      api.get(
        `${admin ? `${adminPath}/${id}` : ownerPath(id)}/withdrawals/${orderId}`,
        { signal }
      )
    ),
  previewWithdrawal: (id: number, input: AffiliateWithdrawalInput) =>
    read<AffiliateWithdrawalPreview>(
      api.post(`${ownerPath(id)}/withdrawals/preview`, input)
    ),
  createWithdrawal: (id: number, proof: SubsiteProof) =>
    read(
      api.post(`${ownerPath(id)}/withdrawals`, proof.body, proofConfig(proof))
    ),
  actOnWithdrawal: (
    id: number,
    orderId: number,
    admin: boolean,
    proof: SubsiteProof
  ) =>
    read(
      api.post(
        `${admin ? `${adminPath}/${id}` : ownerPath(id)}/withdrawals/${orderId}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  security: (id: number, signal: AbortSignal, admin = false) =>
    read<SubsiteSecurity>(
      api.get(`${admin ? `${adminPath}/${id}` : ownerPath(id)}/security`, { signal })
    ),
  saveSecurity: (id: number, proof: SubsiteProof) =>
    read(api.put(`${ownerPath(id)}/security`, proof.body, proofConfig(proof))),
  testMail: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${ownerPath(id)}/security/test-mail`,
        proof.body,
        proofConfig(proof)
      )
    ),
  resetSecurity: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/security/reset`,
        proof.body,
        proofConfig(proof)
      )
    ),
  sendRecoveryEmail: (id: number, userId: number, proof: SubsiteProof) =>
    read<SubsiteRecovery>(
      api.post(
        `${adminPath}/${id}/users/${userId}/recovery`,
        proof.body,
        proofConfig(proof)
      )
    ),
  application: (signal: AbortSignal) =>
    read<SubsiteApplication | null>(api.get(applicationPath, { signal })),
  apply: (
    body: ApplicationInput & {
      accept_fee: boolean
      fee_quota: number
      request_id: string
    }
  ) => read<SubsiteApplication>(api.post(applicationPath, body)),
  ownSite: (signal: AbortSignal) =>
    read<SubsiteDetail>(api.get('/api/subsites/owner', { signal })),
  ownerOverview: (id: number, signal: AbortSignal) =>
    read<SubsiteOverview>(api.get(`${ownerPath(id)}/overview`, { signal })),
  saveBrand: (id: number, body: SubsiteBrand) =>
    read(api.put(ownerPath(id), body)),
  addDomain: (id: number, host: string) =>
    read<SubsiteDomain>(api.post(`${ownerPath(id)}/domains`, { host })),
  verifyDomain: (id: number, domainId: number, stage?: 'dns') =>
    read<SubsiteDomainReadiness>(
      api.post(
        `${ownerPath(id)}/domains/${domainId}/verify-dns${stage === 'dns' ? '?stage=dns' : ''}`
      )
    ),
  removeDomain: (
    id: number,
    domainId: number,
    admin: boolean,
    proof: SubsiteProof
  ) =>
    read(
      api.delete(
        `${admin ? `${adminPath}/${id}` : ownerPath(id)}/domains/${domainId}`,
        {
          ...proofConfig(proof),
          data: proof.body,
        }
      )
    ),
  setPrimaryDomain: (
    id: number,
    domainId: number,
    admin: boolean,
    proof: SubsiteProof
  ) =>
    read(
      api.put(
        `${admin ? `${adminPath}/${id}` : ownerPath(id)}/domains/${domainId}/primary`,
        proof.body,
        proofConfig(proof)
      )
    ),
  saveGroups: (
    id: number,
    groups: Omit<SubsiteGroup, 'base_ratio' | 'authorized'>[]
  ) => read(api.put(`${ownerPath(id)}/groups`, { groups })),
  adminList: (params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<Subsite>>(api.get(adminPath, { signal, params })),
  adminDetail: (id: number, signal: AbortSignal) =>
    read<SubsiteDetail>(api.get(`${adminPath}/${id}`, { signal })),
  adminUsers: (id: number, params: AdminSubsiteUserParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteUser>>(
      api.get(`${adminPath}/${id}/users`, {
        params: { ...params, details: 1 },
        signal,
      })
    ),
  deleteSubsite: (id: number, proof: SubsiteProof) =>
    read<{ refunded_quota: number }>(
      api.delete(`${adminPath}/${id}`, {
        ...proofConfig(proof),
        data: proof.body,
      })
    ),
  revokeOpening: (id: number, proof: SubsiteProof) =>
    read<{ refunded_quota: number }>(
      api.post(
        `${adminPath}/${id}/revoke-opening`,
        proof.body,
        proofConfig(proof)
      )
    ),
  closure: (id: number, signal: AbortSignal) =>
    read<SubsiteClosure>(api.get(`${adminPath}/${id}/closure`, { signal })),
  reconcileClosure: (id: number, proof: SubsiteProof) =>
    read<SubsiteClosure>(
      api.post(
        `${adminPath}/${id}/closure/reconcile`,
        proof.body,
        proofConfig(proof)
      )
    ),
  takeover: (signal: AbortSignal) =>
    read<SubsiteTakeover>(api.get(takeoverPath, { signal })),
  acceptTakeover: (proof: SubsiteProof) =>
    read<SubsiteTakeover>(
      api.post(takeoverPath, proof.body, proofConfig(proof))
    ),
  adminRecharges: (id: number, params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteOrder>>(
      api.get(`${adminPath}/${id}/recharges`, { signal, params })
    ),
  adminRefunds: (id: number, params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteRefund>>(
      api.get(`${adminPath}/${id}/refunds`, { signal, params })
    ),
  adminPaymentDisputes: (id: number, params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<SubsitePaymentDispute>>(
      api.get(`${adminPath}/${id}/payment-disputes`, { signal, params })
    ),
  adminUsageCorrections: (
    id: number,
    params: PageParams,
    signal: AbortSignal
  ) =>
    read<SubsitePage<SubsiteUsageCorrection>>(
      api.get(`${adminPath}/${id}/usage-corrections`, { params, signal })
    ),
  recordUsageCorrection: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/usage-corrections`,
        proof.body,
        proofConfig(proof)
      )
    ),
  adminWalletHolds: (id: number, params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteWalletHold>>(
      api.get(`${adminPath}/${id}/wallet-holds`, { params, signal })
    ),
  resolveWalletHold: (id: number, holdId: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/wallet-holds/${holdId}/resolve`,
        proof.body,
        proofConfig(proof)
      )
    ),
  savePaymentDispute: (
    id: number,
    proof: SubsiteProof,
    disputeId?: number,
    apply = false
  ) =>
    read(
      api.post(
        `${adminPath}/${id}/payment-disputes${disputeId === undefined ? '' : `/${disputeId}${apply ? '/apply' : ''}`}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  adminSubscriptionOffers: (id: number, signal: AbortSignal) =>
    read<SubsiteSubscriptionOffers>(
      api.get(`${adminPath}/${id}/subscription-offers`, { signal })
    ),
  adminRewards: (id: number, signal: AbortSignal) =>
    read<SubsiteRewardPolicy>(
      api.get(`${adminPath}/${id}/rewards`, { signal })
    ),
  saveRewards: (id: number, proof: SubsiteProof) =>
    read(api.put(`${adminPath}/${id}/rewards`, proof.body, proofConfig(proof))),
  saveSubscriptionOffers: (id: number, proof: SubsiteProof) =>
    read(
      api.put(
        `${adminPath}/${id}/subscription-offers`,
        proof.body,
        proofConfig(proof)
      )
    ),
  adminSubscriptionOrders: (
    id: number,
    params: PageParams,
    signal: AbortSignal
  ) =>
    read<SubsitePage<SubsiteSubscriptionOrder>>(
      api.get(`${adminPath}/${id}/subscription-orders`, { signal, params })
    ),
  adminSubscriptionSettlements: (
    id: number,
    params: PageParams,
    signal: AbortSignal
  ) =>
    read<SubsitePage<SubsiteSubscriptionSettlement>>(
      api.get(`${adminPath}/${id}/subscription-settlements`, { signal, params })
    ),
  settleSubscriptionShortfall: (
    id: number,
    recordId: number,
    proof: SubsiteProof
  ) =>
    read(
      api.post(
        `${adminPath}/${id}/subscription-settlements/${recordId}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  refundSubscription: (
    id: number,
    orderId: number,
    action: SubsiteSubscriptionRefundAction,
    proof: SubsiteProof
  ) =>
    read(
      api.post(
        `${adminPath}/${id}/subscription-orders/${orderId}/refund${action === 'confirm' ? '' : `/${action}`}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  clearRecharge: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/recharges/clear`,
        proof.body,
        proofConfig(proof)
      )
    ),
  reserveRefund: (id: number, proof: SubsiteProof) =>
    read<SubsiteRefund>(
      api.post(`${adminPath}/${id}/refunds`, proof.body, proofConfig(proof))
    ),
  startRefund: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/refunds/start`,
        proof.body,
        proofConfig(proof)
      )
    ),
  resolveRefund: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/refunds/resolve`,
        proof.body,
        proofConfig(proof)
      )
    ),
  adminCreate: (proof: SubsiteProof) =>
    read(api.post(adminPath, proof.body, proofConfig(proof))),
  adminPolicy: (id: number, proof: SubsiteProof) =>
    read(api.patch(`${adminPath}/${id}`, proof.body, proofConfig(proof))),
  ownerTransferPreview: (id: number, signal: AbortSignal) =>
    read<SubsiteOwnerTransfer>(
      api.get(`${adminPath}/${id}/owner-transfer`, { signal })
    ),
  transferOwner: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/${id}/owner-transfer`,
        proof.body,
        proofConfig(proof)
      )
    ),
  adminGroups: (id: number, proof: SubsiteProof) =>
    read(api.put(`${adminPath}/${id}/groups`, proof.body, proofConfig(proof))),
  adminGroupImpact: (id: number, body: { groups: SubsiteGroup[] }) =>
    read<SubsiteGroupImpact[]>(
      api.post(`${adminPath}/${id}/groups/preview`, body)
    ),
  adminDomain: (id: number, domainId: number, proof: SubsiteProof) =>
    read(
      api.put(
        `${adminPath}/${id}/domains/${domainId}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  adminApplications: (params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteApplication>>(
      api.get(`${adminPath}/applications`, { signal, params })
    ),
  adminWithdrawals: (params: AdminWithdrawalParams, signal: AbortSignal) =>
    read<SubsitePage<AdminSubsiteWithdrawal>>(
      api.get(`${adminPath}/withdrawals`, { signal, params })
    ),
  adminWithdrawalSummary: (signal: AbortSignal) =>
    read<AdminWithdrawalSummary>(
      api.get(`${adminPath}/withdrawals/summary`, { signal })
    ),
  reviewApplication: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${adminPath}/applications/${id}`,
        proof.body,
        proofConfig(proof)
      )
    ),
  ownerCommission: (id: number, signal: AbortSignal) =>
    read<SubsiteCommission>(api.get(`${ownerPath(id)}/commission`, { signal })),
  commissionEntries: (id: number, params: PageParams, signal: AbortSignal) =>
    read<SubsitePage<CommissionEntry>>(
      api.get(`${ownerPath(id)}/commission/entries`, { params, signal })
    ),
  transferCommission: (id: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${ownerPath(id)}/commission/transfer`,
        proof.body,
        proofConfig(proof)
      )
    ),
  audit: (
    id: number,
    admin: boolean,
    params: PageParams,
    signal: AbortSignal
  ) =>
    read<SubsitePage<SubsiteAudit>>(
      api.get(`${admin ? `${adminPath}/${id}` : ownerPath(id)}/audit`, {
        params,
        signal,
      })
    ),
  operatingTransfer: (id: number, proof: SubsiteProof) =>
    read(
      api.post(`${ownerPath(id)}/transfers`, proof.body, proofConfig(proof))
    ),
  redeemCodes: (id: number, params: RedeemCodeParams, signal: AbortSignal) =>
    read<SubsitePage<SubsiteRedeemCode>>(
      api.get(`${ownerPath(id)}/redeem-codes`, { params, signal })
    ),
  createRedeemCodes: (id: number, proof: SubsiteProof) =>
    read<SubsiteRedeemCode[]>(
      api.post(`${ownerPath(id)}/redeem-codes`, proof.body, proofConfig(proof))
    ),
  revokeRedeemCode: (id: number, codeId: number, proof: SubsiteProof) =>
    read(
      api.post(
        `${ownerPath(id)}/redeem-codes/${codeId}/revoke`,
        proof.body,
        proofConfig(proof)
      )
    ),
}
