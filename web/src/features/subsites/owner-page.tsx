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
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SubsiteTicketManagement } from '@/features/support-tickets'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { useAuthStore } from '@/stores/auth-store'

import {
  subsites,
  subsiteKeys,
  type ApplicationInput,
  type SubsiteDetail,
} from './api'
import { SubsiteAnnouncements } from './components/announcements'
import { SubsiteBrandForm } from './components/brand-form'
import { SubsiteCommissionPanel } from './components/commission'
import { SubsiteDomains } from './components/domains'
import { SubsiteOperatingCredit } from './components/operating-credit'
import { SubsiteOrders, SubsiteUsers } from './components/operations'
import { SubsiteOverviewPanel } from './components/overview'
import { OwnerGroups } from './components/owner-groups'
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
    input: string
    id: string
  } | null>(null)
  const [withdrawing, setWithdrawing] = useState(false)
  const userId = useAuthStore((state) => state.auth.user?.id)
  const site = useQuery({
    queryKey: subsiteKeys.owner(userId),
    queryFn: ({ signal }) => subsites.ownSite(signal),
  })
  const application = useQuery({
    queryKey: subsiteKeys.application(userId),
    queryFn: ({ signal }) => subsites.application(signal),
    enabled: site.isSuccess && !site.data.site,
  })
  const canRequest =
    application.isSuccess &&
    !site.data?.site &&
    (!application.data ||
      ['rejected', 'closed', 'withdrawn'].includes(application.data.status))
  const offer = useQuery({
    queryKey: subsiteKeys.applicationOffer(userId),
    queryFn: ({ signal }) => subsites.applicationOffer(signal),
    enabled: canRequest,
  })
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
      toast.success(t('Application submitted'))
    },
    onError: () =>
      void queryClient.invalidateQueries({
        queryKey: subsiteKeys.application(userId),
      }),
    onSettled: () =>
      void queryClient.invalidateQueries({
        queryKey: subsiteKeys.applicationOffer(userId),
      }),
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
      <Card>
        <CardHeader>
          <CardTitle>{t('Apply for a subsite')}</CardTitle>
        </CardHeader>
        <CardContent className='grid gap-4'>
          {current && (
            <div className='grid gap-2 rounded-lg border p-4'>
              <div className='flex flex-wrap items-center gap-3'>
                <span className='font-medium'>{current.name}</span>
                <SubsiteStatusBadge status={current.status} />
              </div>
              {current.review_note && (
                <p className='text-muted-foreground text-sm break-words'>
                  {current.review_note}
                </p>
              )}
              {current.fee && current.fee.charged_quota > 0 && (
                <p className='text-muted-foreground text-sm'>
                  {t('Subsite application fee')}{' '}
                  {formatQuotaWithCurrency(current.fee.charged_quota, {
                    locale,
                  })}{' '}
                  ·{' '}
                  {current.fee.status === 'refunded'
                    ? t('Refunded')
                    : t('Paid')}
                </p>
              )}
              {current.status === 'pending' && (
                <div>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() => setWithdrawing(true)}
                  >
                    {t('Withdraw application')}
                  </Button>
                </div>
              )}
            </div>
          )}
          {canRequest && offer.isPending && <LoadingState />}
          {canRequest && offer.isError && (
            <ErrorState onRetry={() => void offer.refetch()} />
          )}
          {canRequest && offer.isSuccess && !offer.data.application_enabled && (
            <p className='text-muted-foreground text-sm'>
              {t('Subsite applications are closed')}
            </p>
          )}
          {canRequest && offer.isSuccess && offer.data.application_enabled && (
            <>
              {offer.data.enabled && (
                <dl className='grid gap-1 text-sm'>
                  <div>
                    <dt className='inline font-medium'>
                      {t('Verified recharge total')}
                    </dt>{' '}
                    <dd className='inline'>
                      {formatQuotaWithCurrency(offer.data.verified_paid_quota, {
                        locale,
                      })}
                    </dd>
                  </div>
                  <div>
                    <dt className='inline font-medium'>
                      {t('Recharge threshold for a free application')}
                    </dt>{' '}
                    <dd className='inline'>
                      {formatQuotaWithCurrency(offer.data.minimum_paid_quota, {
                        locale,
                      })}
                    </dd>
                  </div>
                  <div>
                    <dt className='inline font-medium'>
                      {t('Subsite application fee')}
                    </dt>{' '}
                    <dd className='inline'>
                      {formatQuotaWithCurrency(offer.data.charge_quota, {
                        locale,
                      })}
                    </dd>
                  </div>
                </dl>
              )}
              {offer.data.can_apply ? (
                <SubsiteApplicationForm
                  pending={apply.isPending}
                  onSubmit={(input) => {
                    const payload = JSON.stringify(input)
                    if (
                      attempt.current?.userId !== userId ||
                      attempt.current?.input !== payload
                    ) {
                      attempt.current = {
                        userId,
                        input: payload,
                        id: crypto.randomUUID(),
                      }
                    }
                    const quota = offer.data.charge_quota
                    const next = { input, quota, id: attempt.current.id }
                    if (quota > 0) setRequest(next)
                    else apply.mutate(next)
                  }}
                />
              ) : (
                <p className='text-muted-foreground text-sm'>
                  {t('Subsite applications are unavailable for this account')}
                </p>
              )}
            </>
          )}
          <ConfirmDialog
            open={request !== null}
            onOpenChange={(open) => {
              if (!open && !apply.isPending) setRequest(null)
            }}
            title={t('Confirm application fee')}
            desc={t(
              'Submitting this application deducts {{amount}} from your platform balance.',
              {
                amount: formatQuotaWithCurrency(request?.quota ?? 0, {
                  locale,
                }),
              }
            )}
            isLoading={apply.isPending}
            handleConfirm={() => {
              if (request) apply.mutate(request)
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
        </CardContent>
      </Card>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('My subsite')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='mx-auto max-w-5xl space-y-4'>
          {renderContent()}
          {userId && <SubsiteNoticePanel key={userId} userId={userId} />}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

export function OwnerConsole(props: { detail: SubsiteDetail }) {
  const { t } = useTranslation()
  const site = props.detail.site
  if (!site) return null
  const readOnly = site.status === 'suspended' || site.status === 'closed'
  const groups = (props.detail.groups ?? []).filter((group) => group.authorized)
  return (
    <div className='grid gap-4'>
      <div className='flex min-w-0 flex-wrap items-center gap-3 px-1'>
        <h3 className='text-lg font-semibold break-all'>{site.name}</h3>
        <SubsiteStatusBadge status={site.status} />
      </div>
      <Tabs defaultValue='overview'>
        <TabsList className='max-w-full justify-start overflow-x-auto'>
          <TabsTrigger value='overview'>{t('Overview')}</TabsTrigger>
          <TabsTrigger value='brand'>{t('Branding')}</TabsTrigger>
          <TabsTrigger value='domains'>{t('Domains')}</TabsTrigger>
          <TabsTrigger value='groups'>{t('Group pricing')}</TabsTrigger>
          <TabsTrigger value='users'>{t('Users')}</TabsTrigger>
          <TabsTrigger value='orders'>{t('Recharge orders')}</TabsTrigger>
          <TabsTrigger value='tickets'>{t('Support tickets')}</TabsTrigger>
          <TabsTrigger value='announcements'>{t('Announcements')}</TabsTrigger>
          <TabsTrigger value='commission'>{t('Commission')}</TabsTrigger>
          <TabsTrigger value='credit'>{t('Operating funds')}</TabsTrigger>
          <TabsTrigger value='withdrawals'>{t('Withdrawals')}</TabsTrigger>
          <TabsTrigger value='audit'>{t('Audit Logs')}</TabsTrigger>
          <TabsTrigger value='security'>{t('Security')}</TabsTrigger>
        </TabsList>
        <TabsContent value='overview'>
          <SubsiteOverviewPanel siteId={site.id} />
        </TabsContent>
        <TabsContent value='brand'>
          <SubsiteBrandForm key={site.id} site={site} readOnly={readOnly} />
        </TabsContent>
        <TabsContent value='domains'>
          <SubsiteDomains
            site={site}
            domains={props.detail.domains ?? []}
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
        <TabsContent value='users'>
          <SubsiteUsers siteId={site.id} groups={groups} readOnly={readOnly} />
        </TabsContent>
        <TabsContent value='orders'>
          <SubsiteOrders siteId={site.id} />
        </TabsContent>
        <TabsContent value='tickets'>
          <SubsiteTicketManagement siteId={site.id} />
        </TabsContent>
        <TabsContent value='announcements'>
          <SubsiteAnnouncements siteId={site.id} readOnly={readOnly} />
        </TabsContent>
        <TabsContent value='commission'>
          <SubsiteCommissionPanel site={site} />
        </TabsContent>
        <TabsContent value='credit'>
          <SubsiteOperatingCredit
            site={site}
            platformFundingEnabled={props.detail.platform_funding_enabled}
          />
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
