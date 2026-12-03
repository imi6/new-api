import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Gift, RefreshCw, User, Clock, Wallet } from 'lucide-react'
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
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { AFFILIATE_CASH_QUERY_KEY } from '@/features/affiliate-cash/api'
import { formatUAmount } from '@/features/affiliate-cash/lib/amount'
import { useAffiliateCash } from '@/features/affiliate-cash/lib/use-affiliate-cash'
import { subsites } from '@/features/subsites/api'
import { SubsiteReferralRequirementsCard } from '@/features/subsites/components/referral-requirements'
import {
  getAffiliateCode,
  getAffiliateRebate,
  type AffiliateRebateSummary,
} from '@/features/wallet/api'
import { generateAffiliateLink } from '@/features/wallet/lib'
import type { UserWalletData } from '@/features/wallet/types'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { getSelf } from '@/lib/api'
import { formatNumber, formatQuota } from '@/lib/format'
import { getServerErrorMessage } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { AffiliateCashHistory } from './components/affiliate-cash-history'
import { AffiliateClaimCard } from './components/affiliate-claim-card'
import { AffiliateRebateGuide } from './components/affiliate-rebate-guide'
import { AffiliateWithdrawalCard } from './components/affiliate-withdrawal-card'
import { SubsiteReferralRecords } from './components/subsite-referral-records'

// ─────────────────────────────────────────────────────────────────────────────
// Stat card
// ─────────────────────────────────────────────────────────────────────────────

interface StatCardProps {
  icon: React.ReactNode
  label: string
  value: string
  sub?: string
  tone?: 'default' | 'orange' | 'teal' | 'yellow'
}

function StatCard(props: StatCardProps) {
  const toneClass: Record<string, string> = {
    default: 'bg-muted/40',
    orange: 'bg-orange-50/70 dark:bg-orange-950/20',
    teal: 'bg-teal-50/70 dark:bg-teal-950/20',
    yellow: 'bg-yellow-50/70 dark:bg-yellow-950/20',
  }
  return (
    <div
      className={`flex flex-col gap-2 rounded-xl border p-4 ${toneClass[props.tone ?? 'default']}`}
    >
      <div className='flex items-center gap-2'>
        <span className='text-muted-foreground'>{props.icon}</span>
        <span className='text-muted-foreground text-xs'>{props.label}</span>
      </div>
      <div className='text-xl font-bold tabular-nums'>{props.value}</div>
      {props.sub != null && (
        <div className='text-muted-foreground text-xs'>{props.sub}</div>
      )}
    </div>
  )
}

// ─────────────────────────────────────────────────────────────────────────────
// Main page
// ─────────────────────────────────────────────────────────────────────────────

const INVITEE_PAGE_SIZE = 10

export function ReferralPage() {
  const { status, loading, isPlaceholderData, error, refetch } = useStatus()
  const user = useAuthStore((state) => state.auth.user)
  if (!user) return <LoadingState />
  const siteStatus = isPlaceholderData || error ? null : status
  const afterSalesOnly = user.subsite_after_sales_only === true
  const siteId = afterSalesOnly ? user.home_site_id : siteStatus?.subsite_id
  if (typeof siteId === 'number' && siteId > 0) {
    return (
      <SubsiteReferralPage
        key={`${siteId}:${user.id}`}
        siteId={siteId}
        userId={user.id}
        afterSalesOnly={
          afterSalesOnly || siteStatus?.subsite_commerce_enabled !== true
        }
      />
    )
  }
  if (afterSalesOnly || !siteStatus) {
    return loading || isPlaceholderData ? (
      <LoadingState />
    ) : (
      <ErrorState onRetry={() => void refetch()} />
    )
  }
  return <PlatformReferralPage />
}

function SubsiteReferralPage(props: {
  siteId: number
  userId: number
  afterSalesOnly: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const summary = useQuery({
    queryKey: ['subsites', 'my-referral', props.siteId, props.userId],
    queryFn: ({ signal }) => subsites.myReferral(signal),
  })
  const data = summary.data
  const inviteLink = !props.afterSalesOnly && data?.invite_code
    ? generateAffiliateLink(data.invite_code)
    : ''
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Referral rebate')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='mx-auto grid w-full max-w-7xl gap-4'>
          {summary.isPending && <LoadingState />}
          {summary.isError && (
            <ErrorState onRetry={() => void summary.refetch()} />
          )}
          {data && (
            <>
              {!props.afterSalesOnly && (
                <p className='text-muted-foreground text-sm'>
                  {data.enabled
                    ? t(
                        'Settled rebates are credited automatically to your subsite wallet when you meet the paid-usage threshold and the full rebate fits within your available limit.'
                      )
                    : t('Referral rebate is disabled')}
                </p>
              )}
              {!props.afterSalesOnly &&
                data.enabled &&
                data.effective_rate_bps === 0 && (
                  <p className='text-muted-foreground text-sm'>
                    {t('Your current rebate rate is 0%.')}
                  </p>
                )}
              <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4'>
                <StatCard
                  icon={<User size={16} />}
                  label={t('Invited users')}
                  value={formatNumber(data.invitees, locale)}
                />
                {!props.afterSalesOnly && (
                  <StatCard
                    icon={<Gift size={16} />}
                    label={t('Effective rebate rate')}
                    value={`${formatNumber(data.effective_rate_bps / 100, locale)}%`}
                  />
                )}
                <StatCard
                  icon={<Wallet size={16} />}
                  label={t('Credited quota')}
                  value={formatQuota(data.credited_quota)}
                />
                <StatCard
                  icon={<Clock size={16} />}
                  label={t('Pending settlement')}
                  value={formatQuota(data.pending_quota)}
                />
                <StatCard
                  icon={<Clock size={16} />}
                  label={t('Frozen by payment disputes')}
                  value={formatQuota(data.frozen_quota)}
                />
                <StatCard
                  icon={<Wallet size={16} />}
                  label={t('Unrecovered rebate')}
                  value={formatQuota(data.unrecovered_quota)}
                />
                {!props.afterSalesOnly && data.own_paid_quota != null && (
                  <StatCard
                    icon={<Wallet size={16} />}
                    label={t('Your cumulative paid consumption')}
                    value={formatQuota(data.own_paid_quota)}
                  />
                )}
                {!props.afterSalesOnly &&
                  data.weekly_rebate_available_quota != null && (
                    <StatCard
                      icon={<Clock size={16} />}
                      label={t('Remaining 7-day automatic rebate limit')}
                      value={formatQuota(data.weekly_rebate_available_quota)}
                    />
                  )}
              </div>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Pending and frozen amounts are estimates. Rebates already spent before a reversal are shown as unrecovered.'
                )}
              </p>
              {!props.afterSalesOnly &&
                data.weekly_rebate_available_quota != null && (
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'The remaining automatic rebate limit equals your paid consumption over the last 7 calendar days multiplied by your current rate, less rebates credited in that period.'
                    )}
                  </p>
                )}
              {!props.afterSalesOnly && data.requirements && (
                <SubsiteReferralRequirementsCard
                  requirements={data.requirements}
                />
              )}
              {inviteLink && (
                <Card>
                  <CardContent className='grid gap-3'>
                    <p className='font-medium'>{t('Your Referral Link')}</p>
                    <div className='flex items-center gap-2'>
                      <Input
                        value={inviteLink}
                        readOnly
                        aria-label={t('Your Referral Link')}
                      />
                      <CopyButton value={inviteLink} variant='outline' />
                    </div>
                    <div className='flex items-center gap-2'>
                      <span className='text-muted-foreground text-sm'>
                        {t('Invite code')}
                      </span>
                      <code>{data.invite_code}</code>
                      <CopyButton
                        value={data.invite_code}
                        tooltip={t('Copy invite code')}
                      />
                    </div>
                  </CardContent>
                </Card>
              )}
            </>
          )}
          <SubsiteReferralRecords siteId={props.siteId} userId={props.userId} />
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function PlatformReferralPage() {
  const { t } = useTranslation()

  const [user, setUser] = useState<UserWalletData | null>(null)
  const [userLoading, setUserLoading] = useState(true)
  const [summary, setSummary] = useState<AffiliateRebateSummary | null>(null)
  const [summaryLoading, setSummaryLoading] = useState(true)
  const [affiliateCode, setAffiliateCode] = useState('')
  const [affiliateLink, setAffiliateLink] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const [inviteePage, setInviteePage] = useState(1)
  const cash = useAffiliateCash()
  const queryClient = useQueryClient()

  const fetchAll = useCallback(async () => {
    await Promise.all([
      getSelf().then((res) => {
        if (res.success && res.data) setUser(res.data as UserWalletData)
        setUserLoading(false)
      }),
      getAffiliateRebate().then((res) => {
        if (res.success && res.data) setSummary(res.data)
        setSummaryLoading(false)
      }),
      getAffiliateCode().then((res) => {
        if (res.success && res.data) {
          setAffiliateCode(res.data)
          setAffiliateLink(generateAffiliateLink(res.data))
        }
      }),
    ])
  }, [])

  useEffect(() => {
    fetchAll().catch(() => {
      setUserLoading(false)
      setSummaryLoading(false)
    })
  }, [fetchAll])

  const handleRefresh = async () => {
    setRefreshing(true)
    await Promise.all([fetchAll(), cash.refetch()]).catch(() => undefined)
    setRefreshing(false)
  }

  const handleCashChanged = async () => {
    // 资金操作已经成功，后续视图刷新失败不能被当作扣款失败重试。
    await Promise.allSettled([
      queryClient.invalidateQueries({ queryKey: AFFILIATE_CASH_QUERY_KEY }),
      fetchAll(),
    ])
  }

  const claimable = summary?.claimable ?? 0
  const accrued = summary?.accrued ?? 0

  const affCount = user?.aff_count ?? 0

  // The summary returns every invitee at once, so the list pages locally.
  const invitees = summary?.invitees ?? []
  const inviteePageCount = Math.max(
    1,
    Math.ceil(invitees.length / INVITEE_PAGE_SIZE)
  )
  // A refresh can shrink the list; stay on the last page that still exists.
  const currentInviteePage = Math.min(inviteePage, inviteePageCount)
  const pagedInvitees = invitees.slice(
    (currentInviteePage - 1) * INVITEE_PAGE_SIZE,
    currentInviteePage * INVITEE_PAGE_SIZE
  )

  return (
    <SectionPageLayout stackActionsOnMobile>
      <SectionPageLayout.Title>{t('Referral rebate')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <AffiliateRebateGuide summary={summary} />
        <Button
          variant='outline'
          size='sm'
          onClick={handleRefresh}
          disabled={refreshing}
          aria-label={t('Refresh')}
        >
          <RefreshCw
            className={`mr-1.5 size-3.5 ${refreshing ? 'animate-spin' : ''}`}
            aria-hidden='true'
          />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto flex w-full max-w-7xl flex-col gap-4'>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Share your invitation and choose how to claim your consumption rebate.'
            )}
          </p>

          {/* Stat cards */}
          <div className='grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5'>
            {userLoading || summaryLoading ? (
              ['rate', 'invitees', 'unclaimed', 'accrued', 'u'].map((name) => (
                <Skeleton key={name} className='h-24 rounded-xl' />
              ))
            ) : (
              <>
                <StatCard
                  tone='orange'
                  icon={<Gift className='size-4' />}
                  label={t('Rebate rate')}
                  value={`${summary?.percent ?? 0}%`}
                  sub={t('Current account effective rate')}
                />
                <StatCard
                  tone='default'
                  icon={<User className='size-4' />}
                  label={t('Invited users')}
                  value={String(summary?.invitees?.length ?? affCount)}
                  sub={t('Completed binding users')}
                />
                <StatCard
                  tone='teal'
                  icon={<Clock className='size-4' />}
                  label={t('Unclaimed rebate')}
                  value={formatQuota(claimable)}
                  sub={t('Subject to current claim limits')}
                />
                <StatCard
                  tone='yellow'
                  icon={<Gift className='size-4' />}
                  label={t('Accrued rebate')}
                  value={formatQuota(accrued)}
                  sub={t('Total rebate earned')}
                />
                <StatCard
                  tone='teal'
                  icon={<Wallet className='size-4' />}
                  label={t('Available U')}
                  value={cash.data ? formatUAmount(cash.data.u_available) : '—'}
                  sub={t('Separate from platform balance')}
                />
              </>
            )}
          </div>

          <div className='grid gap-4 lg:grid-cols-[1fr_320px]'>
            {/* Left: invite code + invitees */}
            <div className='flex flex-col gap-4'>
              <Card>
                <CardContent className='flex flex-col gap-4 p-4'>
                  <div className='flex items-center gap-3'>
                    <div className='flex size-9 shrink-0 items-center justify-center rounded-lg bg-orange-100 dark:bg-orange-900/30'>
                      <Gift
                        className='size-5 text-orange-500 dark:text-orange-400'
                        aria-hidden='true'
                      />
                    </div>
                    <div>
                      <h3 className='text-sm font-semibold'>
                        {t('Exclusive invite')}
                      </h3>
                      <p className='text-muted-foreground text-xs'>
                        {t('Copy invite code or register link for new users.')}
                      </p>
                    </div>
                  </div>

                  <div className='flex flex-col gap-2'>
                    <label className='text-xs font-medium'>
                      {t('Invite code')}
                    </label>
                    <div className='flex items-center gap-2'>
                      <Input
                        value={affiliateCode}
                        readOnly
                        className='font-mono text-sm'
                        aria-label={t('Invite code')}
                      />
                      <CopyButton
                        value={affiliateCode}
                        variant='outline'
                        className='size-9 shrink-0'
                        iconClassName='size-4'
                        tooltip={t('Copy invite code')}
                        aria-label={t('Copy invite code')}
                      />
                    </div>
                  </div>

                  <div className='flex flex-col gap-2'>
                    <label className='text-xs font-medium'>
                      {t('Invite link')}
                    </label>
                    <div className='flex items-center gap-2'>
                      <Input
                        value={affiliateLink}
                        readOnly
                        className='font-mono text-xs'
                        aria-label={t('Invite link')}
                      />
                      <CopyButton
                        value={affiliateLink}
                        variant='outline'
                        className='size-9 shrink-0'
                        iconClassName='size-4'
                        tooltip={t('Copy referral link')}
                        aria-label={t('Copy referral link')}
                      />
                    </div>
                  </div>
                </CardContent>
              </Card>

              {/* Rebate groups card */}
              {!summaryLoading && summary != null && (
                <Card>
                  <CardContent className='flex flex-col gap-3 p-4'>
                    <h3 className='text-sm font-semibold'>
                      {t('Groups that earn rebate')}
                    </h3>
                    {(summary.rebate_groups ?? []).length === 0 ? (
                      <p className='text-muted-foreground text-sm'>
                        {t('All groups earn rebate')}
                      </p>
                    ) : (
                      <div className='flex flex-wrap gap-1.5'>
                        {summary.rebate_groups.map((group) => (
                          <Badge
                            key={group}
                            variant='secondary'
                            className='text-xs'
                          >
                            {group}
                          </Badge>
                        ))}
                      </div>
                    )}
                  </CardContent>
                </Card>
              )}

              {/* Invitee list */}
              <Card>
                <CardContent className='flex flex-col gap-3 p-4'>
                  <h3 className='text-sm font-semibold'>
                    {t('Invitees')}
                    <span className='text-muted-foreground ml-1.5 text-xs font-normal'>
                      {t('{{count}} records', {
                        count: summary?.invitees?.length ?? 0,
                      })}
                    </span>
                  </h3>
                  {summaryLoading && <Skeleton className='h-20 rounded-lg' />}
                  {!summaryLoading && invitees.length === 0 && (
                    <div className='flex flex-col items-center gap-2 py-8'>
                      <div className='bg-muted flex size-12 items-center justify-center rounded-full'>
                        <User
                          className='text-muted-foreground size-6'
                          aria-hidden='true'
                        />
                      </div>
                      <p className='text-muted-foreground text-sm'>
                        {t('No invitees yet')}
                      </p>
                    </div>
                  )}
                  {!summaryLoading &&
                    pagedInvitees.map((invitee) => (
                      <div
                        key={invitee.user_id}
                        className='flex items-center justify-between gap-3 rounded-lg border px-3 py-2 text-sm'
                      >
                        <span className='truncate'>{invitee.username}</span>
                        <span className='text-muted-foreground shrink-0'>
                          {t('Paid consumption')}{' '}
                          {formatQuota(invitee.paid_consumed)}
                        </span>
                        <span className='shrink-0 font-semibold tabular-nums'>
                          {formatQuota(invitee.rebate)}
                        </span>
                      </div>
                    ))}
                  {/* Same pager layout as the rebate bill below. */}
                  {!summaryLoading && inviteePageCount > 1 && (
                    <div className='flex items-center justify-between gap-3'>
                      <p className='text-muted-foreground text-xs tabular-nums'>
                        {currentInviteePage} / {inviteePageCount}
                      </p>
                      <div className='flex gap-2'>
                        <Button
                          size='sm'
                          variant='outline'
                          disabled={currentInviteePage <= 1}
                          onClick={() => setInviteePage(currentInviteePage - 1)}
                        >
                          {t('Previous page')}
                        </Button>
                        <Button
                          size='sm'
                          variant='outline'
                          disabled={currentInviteePage >= inviteePageCount}
                          onClick={() => setInviteePage(currentInviteePage + 1)}
                        >
                          {t('Next page')}
                        </Button>
                      </div>
                    </div>
                  )}
                </CardContent>
              </Card>
            </div>

            {/* 返利领取与 U 提现使用同一个后端账户快照。 */}
            <div className='flex flex-col gap-4'>
              {cash.isError && (
                <ErrorState
                  className='min-h-32'
                  description={getServerErrorMessage(cash.error)}
                  onRetry={() => {
                    void cash.refetch()
                  }}
                />
              )}
              {!cash.isError && !cash.data && (
                <Skeleton className='h-80 rounded-xl' />
              )}
              {!cash.isError && cash.data && (
                <>
                  <AffiliateClaimCard
                    summary={cash.data}
                    onChanged={handleCashChanged}
                  />
                  <AffiliateWithdrawalCard
                    summary={cash.data}
                    onChanged={handleCashChanged}
                  />
                </>
              )}
            </div>
          </div>
          <AffiliateCashHistory />
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
