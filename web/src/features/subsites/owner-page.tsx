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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  Banknote,
  BookOpen,
  Coins,
  Gift,
  Globe,
  Headphones,
  Layers,
  LayoutDashboard,
  Megaphone,
  Palette,
  Receipt,
  ScrollText,
  Server,
  ShieldCheck,
  UserPlus,
  Users,
  Wallet,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SubsiteTicketManagement } from '@/features/support-tickets'
import { toIntlLocale } from '@/i18n/languages'
import { getSelf } from '@/lib/api'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import {
  domainActivationPollInterval,
  subsites,
  subsiteKeys,
  type ApplicationInput,
  type SubsiteDetail,
} from './api'
import { SubsiteAnnouncements } from './components/announcements'
import {
  SubsiteApplicationEligibility,
  SubsiteApplicationSummary,
} from './components/application-summary'
import { SubsiteBrandForm } from './components/brand-form'
import { SubsiteCommissionPanel } from './components/commission'
import { SubsiteDomains } from './components/domains'
import { SubsiteOperatingCredit } from './components/operating-credit'
import { SubsiteOrders, SubsiteUsers } from './components/operations'
import { SubsiteOverviewPanel } from './components/overview'
import { OwnerGroups } from './components/owner-groups'
import { SubsiteReferrals } from './components/referrals'
import { SubsiteSelfOperated } from './components/self-operated'
import { SubsiteApplicationForm } from './components/site-identity-form'
import { SubsiteStatusBadge } from './components/status-badge'
import { SubsiteAuditPanel } from './components/subsite-audit'
import { SubsiteNoticePanel } from './components/subsite-notices'
import { SubsiteSecurityPanel } from './components/subsite-security'
import { SubsiteWithdrawals } from './components/withdrawals'

export function MySubsite() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [request, setRequest] = useState<{
    input: ApplicationInput
    quota: number
    id: string
  } | null>(null)
  const attempt = useRef<{
    userId: number | undefined
    previousApplicationId: number | undefined
    input: string
    id: string
  } | null>(null)
  const [withdrawing, setWithdrawing] = useState(false)
  const userId = useAuthStore((state) => state.auth.user?.id)
  const site = useQuery({
    queryKey: subsiteKeys.owner(userId),
    queryFn: ({ signal }) => subsites.ownSite(signal),
    refetchInterval: ({ state }) => domainActivationPollInterval(state.data),
  })
  const application = useQuery({
    queryKey: subsiteKeys.application(userId),
    queryFn: ({ signal }) => subsites.application(signal),
    enabled: site.isSuccess && !site.data.site,
  })
  const canRequest =
    site.isSuccess &&
    !site.data.site &&
    application.isSuccess &&
    application.data?.status !== 'pending'
  const offer = useQuery({
    queryKey: subsiteKeys.applicationOffer(userId),
    queryFn: ({ signal }) => subsites.applicationOffer(signal),
    enabled: canRequest,
    refetchOnMount: 'always',
  })
  const balance = useQuery({
    queryKey: [...subsiteKeys.all, 'application-balance', userId],
    queryFn: async () => {
      const response = requireServerSuccess(await getSelf()) as {
        data?: { id: number; quota?: number }
      }
      if (
        response.data?.id !== userId ||
        typeof response.data?.quota !== 'number' ||
        !Number.isSafeInteger(response.data.quota)
      ) {
        throw new Error('Invalid application balance')
      }
      return response.data.quota
    },
    enabled:
      !!userId &&
      canRequest &&
      !!offer.data?.application_enabled &&
      !!offer.data.enabled &&
      (offer.data.fee_quota > 0 || offer.data.minimum_paid_quota > 0),
    refetchOnMount: 'always',
  })
  const charge = offer.data?.charge_quota ?? 0
  const insufficientBalance =
    !!offer.data?.can_apply &&
    charge > 0 &&
    balance.data !== undefined &&
    balance.data < charge
  const paidSubmissionBlocked =
    charge > 0 && (!balance.isSuccess || insufficientBalance)
  const queryClient = useQueryClient()
  const apply = useMutation({
    mutationFn: ({ input, quota, id }: NonNullable<typeof request>) =>
      subsites.apply({
        ...input,
        accept_fee: quota > 0,
        fee_quota: quota,
        request_id: id,
      }),
    onSuccess: async (current) => {
      attempt.current = null
      setRequest(null)
      queryClient.setQueryData(subsiteKeys.application(userId), current)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(
        current.status === 'approved'
          ? t('Subsite application approved')
          : t('Application submitted')
      )
    },
    onError: () =>
      void queryClient.invalidateQueries({
        queryKey: subsiteKeys.application(userId),
      }),
    onSettled: () => {
      void queryClient.invalidateQueries({
        queryKey: subsiteKeys.applicationOffer(userId),
      })
      void queryClient.invalidateQueries({
        queryKey: [...subsiteKeys.all, 'application-balance', userId],
      })
    },
  })
  const withdraw = useMutation({
    mutationFn: (id: number) => subsites.withdrawApplication(id),
    onSuccess: async () => {
      setWithdrawing(false)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })

  function renderContent() {
    if (site.isError) return <ErrorState onRetry={() => void site.refetch()} />
    if (site.data?.site) return <OwnerConsole detail={site.data} />
    if (application.isError) {
      return <ErrorState onRetry={() => void application.refetch()} />
    }
    if (site.isPending || application.isPending) return <LoadingState />

    const current = application.data
    return (
      <div className='grid gap-5'>
        {current && (
          <SubsiteApplicationSummary
            application={current}
            onWithdraw={() => setWithdrawing(true)}
          />
        )}
        {canRequest && offer.isPending && <LoadingState />}
        {canRequest && offer.isError && (
          <ErrorState onRetry={() => void offer.refetch()} />
        )}
        {canRequest && offer.isSuccess && !offer.data.application_enabled && (
          <Card>
            <CardContent>{t('Subsite applications are closed')}</CardContent>
          </Card>
        )}
        {canRequest && offer.isSuccess && offer.data.application_enabled && (
          <>
            {offer.data.enabled && (
              <SubsiteApplicationEligibility
                offer={offer.data}
                balance={balance.data}
                insufficientBalance={insufficientBalance}
              />
            )}
            {offer.data.can_apply ? (
              <Card>
                <CardHeader className='flex flex-wrap items-start justify-between gap-3 px-4 sm:px-6'>
                  <CardTitle className='text-lg font-semibold'>
                    {t('Subsite application information')}
                  </CardTitle>
                  {!offer.data.enabled &&
                    offer.data.total_paid_quota !== undefined && (
                      <dl className='bg-muted/45 flex flex-wrap items-baseline gap-x-2 gap-y-1 rounded-lg px-3 py-2'>
                        <dt className='text-muted-foreground text-xs'>
                          {t('Recharge total')}
                        </dt>
                        <dd className='font-semibold tabular-nums'>
                          {formatQuotaWithCurrency(
                            offer.data.total_paid_quota,
                            { locale, abbreviate: false }
                          )}
                        </dd>
                      </dl>
                    )}
                </CardHeader>
                <CardContent className='grid gap-4 px-4 sm:px-6'>
                  {charge > 0 && balance.isPending && <LoadingState />}
                  {charge > 0 && balance.isError && (
                    <ErrorState onRetry={() => void balance.refetch()} />
                  )}
                  <SubsiteApplicationForm
                    pending={apply.isPending}
                    disabled={paidSubmissionBlocked}
                    amount={
                      charge > 0
                        ? formatQuotaWithCurrency(charge, {
                            locale,
                            abbreviate: false,
                          })
                        : undefined
                    }
                    onSubmit={(input) => {
                      if (paidSubmissionBlocked || apply.isPending) return
                      const payload = JSON.stringify(input)
                      if (
                        attempt.current?.userId !== userId ||
                        attempt.current?.previousApplicationId !==
                          current?.id ||
                        attempt.current?.input !== payload
                      ) {
                        attempt.current = {
                          userId,
                          previousApplicationId: current?.id,
                          input: payload,
                          id: crypto.randomUUID(),
                        }
                      }
                      const next = {
                        input,
                        quota: charge,
                        id: attempt.current.id,
                      }
                      if (charge > 0) setRequest(next)
                      else apply.mutate(next)
                    }}
                  />
                </CardContent>
              </Card>
            ) : (
              (!offer.data.enabled ||
                (offer.data.minimum_paid_quota > 0 &&
                  offer.data.fee_quota === 0)) && (
                <p className='text-muted-foreground text-sm'>
                  {t('Subsite applications are unavailable for this account')}
                </p>
              )
            )}
          </>
        )}
        <ConfirmDialog
          open={request !== null}
          onOpenChange={(open) => {
            if (!open && !apply.isPending) setRequest(null)
          }}
          title={t('Confirm application fee')}
          desc={
            <div className='grid gap-2'>
              <p>
                {t(
                  'Submitting this application deducts {{amount}} from your platform balance.',
                  {
                    amount: formatQuotaWithCurrency(request?.quota ?? 0, {
                      locale,
                      abbreviate: false,
                    }),
                  }
                )}
              </p>
              {offer.data?.automatic_approval && (
                <p>{t('Eligible applications can be approved immediately.')}</p>
              )}
              <p>
                {t(
                  'If an administrator deletes the subsite or revokes its opening, the application fee is refunded to your platform balance.'
                )}
              </p>
            </div>
          }
          isLoading={apply.isPending}
          disabled={
            !offer.data?.can_apply ||
            request?.quota !== charge ||
            paidSubmissionBlocked
          }
          handleConfirm={() => {
            if (
              request &&
              offer.data?.can_apply &&
              request.quota === charge &&
              !paidSubmissionBlocked
            ) {
              apply.mutate(request)
            }
          }}
        />
        <ConfirmDialog
          open={withdrawing}
          onOpenChange={(open) => {
            if (!withdraw.isPending) setWithdrawing(open)
          }}
          title={t('Withdraw application')}
          desc={t(
            'Any paid application fee will be returned to your platform balance.'
          )}
          isLoading={withdraw.isPending}
          handleConfirm={() => {
            if (current?.status === 'pending') withdraw.mutate(current.id)
          }}
        />
      </div>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('My subsite')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button variant='outline' render={<Link to='/my-subsite/guide' />}>
          <BookOpen aria-hidden='true' />
          {t('Subsite setup guide')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto flex w-full max-w-7xl flex-col gap-4'>
          {renderContent()}
          {userId && <SubsiteNoticePanel key={userId} userId={userId} />}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

export function OwnerConsole(props: { detail: SubsiteDetail }) {
  const { t, i18n } = useTranslation()
  const [tab, setTab] = useState('overview')
  const domainToFocus = useRef<number | null>(null)
  useEffect(() => {
    if (tab === 'domains' && domainToFocus.current !== null) {
      document
        .querySelector<HTMLElement>(`#subsite-domain-${domainToFocus.current}`)
        ?.focus()
      domainToFocus.current = null
    }
  }, [tab])
  const site = props.detail.site
  if (!site) return null
  const readOnly = site.status === 'suspended' || site.status === 'closed'
  const groups = (props.detail.groups ?? []).filter((group) => group.authorized)
  const failedDomains = (props.detail.domains ?? []).filter(
    (domain) => domain.status !== 'retired' && (domain.failed_since ?? 0) > 0
  )
  const tabs = [
    { value: 'overview', label: t('Overview'), icon: LayoutDashboard },
    { value: 'brand', label: t('Branding'), icon: Palette },
    { value: 'domains', label: t('Domains'), icon: Globe },
    { value: 'groups', label: t('Group pricing'), icon: Layers },
    { value: 'supply', label: t('Self-operated channels'), icon: Server },
    { value: 'users', label: t('Users'), icon: Users },
    { value: 'orders', label: t('Recharge orders'), icon: Receipt },
    { value: 'tickets', label: t('Support tickets'), icon: Headphones },
    { value: 'announcements', label: t('Announcements'), icon: Megaphone },
    { value: 'commission', label: t('Commission'), icon: Coins },
    { value: 'referrals', label: t('Referral rebates'), icon: UserPlus },
    { value: 'credit', label: t('Operating funds'), icon: Wallet },
    { value: 'bonus', label: t('Bonus codes'), icon: Gift },
    { value: 'withdrawals', label: t('Withdrawals'), icon: Banknote },
    { value: 'audit', label: t('Audit Logs'), icon: ScrollText },
    { value: 'security', label: t('Security'), icon: ShieldCheck },
  ]
  return (
    <div className='grid gap-4'>
      <div className='flex min-w-0 flex-wrap items-center gap-3 px-1'>
        <h3 className='text-lg font-semibold break-all'>{site.name}</h3>
        <SubsiteStatusBadge status={site.status} />
      </div>
      <Tabs value={tab} onValueChange={setTab} className='min-w-0'>
        <TabsList className='w-full flex-wrap justify-start gap-y-1 group-data-horizontal/tabs:h-auto'>
          {tabs.map(({ value, label, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className='h-8 flex-none'>
              <Icon aria-hidden='true' />
              {label}
              {value === 'domains' && failedDomains.length > 0 && (
                <Badge variant='warning' title={t('Domain recheck failed')}>
                  {formatNumber(
                    failedDomains.length,
                    toIntlLocale(i18n.language)
                  )}
                </Badge>
              )}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value='overview'>
          <SubsiteOverviewPanel
            siteId={site.id}
            domainRecheckFailed={failedDomains.length > 0}
            onViewDomains={() => {
              domainToFocus.current = failedDomains[0]?.id ?? null
              setTab('domains')
            }}
          />
        </TabsContent>
        <TabsContent value='brand'>
          <SubsiteBrandForm key={site.id} site={site} readOnly={readOnly} />
        </TabsContent>
        <TabsContent value='domains'>
          <SubsiteDomains
            site={site}
            domains={props.detail.domains ?? []}
            cnameTarget={props.detail.cname_target}
            cnameClaimEnabled={props.detail.cname_claim_enabled}
            readOnly={readOnly}
          />
        </TabsContent>
        <TabsContent value='groups'>
          <OwnerGroups
            key={site.id}
            site={site}
            groups={groups}
            readOnly={readOnly}
          />
        </TabsContent>
        <TabsContent value='supply'>
          <SubsiteSelfOperated
            key={site.id}
            siteId={site.id}
            readOnly={readOnly}
          />
        </TabsContent>
        <TabsContent value='users'>
          <SubsiteUsers
            key={site.id}
            siteId={site.id}
            groups={groups}
            readOnly={readOnly}
          />
        </TabsContent>
        <TabsContent value='orders'>
          <SubsiteOrders key={site.id} siteId={site.id} />
        </TabsContent>
        <TabsContent value='tickets'>
          <SubsiteTicketManagement
            siteId={site.id}
            active={site.status === 'active'}
          />
        </TabsContent>
        <TabsContent value='announcements'>
          <SubsiteAnnouncements siteId={site.id} readOnly={readOnly} />
        </TabsContent>
        <TabsContent value='commission'>
          <SubsiteCommissionPanel site={site} />
        </TabsContent>
        <TabsContent value='referrals'>
          <SubsiteReferrals site={site} readOnly={readOnly} />
        </TabsContent>
        <TabsContent value='credit'>
          <SubsiteOperatingCredit
            key={site.id}
            site={site}
            platformFundingEnabled={props.detail.platform_funding_enabled}
          />
        </TabsContent>
        <TabsContent value='bonus'>
          <SubsiteOperatingCredit key={site.id} site={site} kind='bonus' />
        </TabsContent>
        <TabsContent value='withdrawals'>
          <SubsiteWithdrawals site={site} admin={false} />
        </TabsContent>
        <TabsContent value='audit'>
          <SubsiteAuditPanel siteId={site.id} admin={false} />
        </TabsContent>
        <TabsContent value='security'>
          <SubsiteSecurityPanel siteId={site.id} readOnly={readOnly} />
        </TabsContent>
      </Tabs>
    </div>
  )
}
