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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { SubsiteTicketManagement } from '@/features/support-tickets'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'

import {
  domainActivationPollInterval,
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsitePolicy,
} from '../api'
import { subsitePolicySchema } from '../lib/schemas'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { AdminSubsiteFinance } from './admin-finance'
import { AdminSubsiteGroups } from './admin-groups'
import {
  AdminSubsiteOperations,
  AdminSubsiteRedeemCodes,
} from './admin-operating-data'
import { SubsiteAnnouncements } from './announcements'
import { SubsiteBrandForm } from './brand-form'
import { SubsiteClosurePanel, SubsiteClosureSummary } from './closure'
import { SubsiteDomains } from './domains'
import { SubsiteOrders, SubsiteUsers } from './operations'
import { OwnerGroups } from './owner-groups'
import { SubsiteOwnerTransferPanel } from './owner-transfer'
import { SubsitePaymentDisputes } from './payment-disputes'
import { SubsiteRecoveryPanel } from './recovery'
import { SubsiteReferrals } from './referrals'
import { SubsiteRewardPanel } from './rewards'
import { SubsiteSelfOperated } from './self-operated'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteSubscriptionOfferPanel } from './subscription-offers'
import { SubsiteSubscriptionOrdersPanel } from './subscription-orders'
import { SubsiteSubscriptionSettlements } from './subscription-settlements'
import { SubsiteAuditPanel } from './subsite-audit'
import { SubsiteNoticePanel } from './subsite-notices'
import { ResetSubsiteSecurity, SubsiteSecurityPanel } from './subsite-security'
import { TextField } from './text-field'
import { SubsiteUsageCorrections } from './usage-corrections'
import { SubsiteWalletHolds } from './wallet-holds'
import { SubsiteWithdrawals } from './withdrawals'

type PolicyValues = z.infer<typeof subsitePolicySchema>

export function AdminSiteDetail(props: { id: number; onRemoved: () => void }) {
  const { t } = useTranslation()
  const siteQuery = useQuery({
    queryKey: subsiteKeys.adminSite(props.id),
    queryFn: ({ signal }) => subsites.adminDetail(props.id, signal),
    refetchInterval: ({ state }) => domainActivationPollInterval(state.data),
  })
  const detail = siteQuery.data
  if (siteQuery.isPending) return <LoadingState />
  if (siteQuery.isError || !detail?.site) {
    return <ErrorState onRetry={() => void siteQuery.refetch()} />
  }

  const { site } = detail
  return (
    <Tabs key={site.id} defaultValue='settings'>
      <TabsList className='w-full flex-wrap justify-start gap-y-1 group-data-horizontal/tabs:h-auto'>
        <TabsTrigger value='settings'>{t('Settings')}</TabsTrigger>
        <TabsTrigger value='overview'>{t('Overview')}</TabsTrigger>
        <TabsTrigger value='codes'>{t('Redeem codes')}</TabsTrigger>
        <TabsTrigger value='users'>{t('Registered users')}</TabsTrigger>
        <TabsTrigger value='orders'>{t('Recharge orders')}</TabsTrigger>
        <TabsTrigger value='referrals'>{t('Referral rebates')}</TabsTrigger>
        <TabsTrigger value='groups'>{t('Group pricing')}</TabsTrigger>
        <TabsTrigger value='supply'>{t('Self-operated channels')}</TabsTrigger>
        <TabsTrigger value='finance'>{t('Finance')}</TabsTrigger>
        <TabsTrigger value='tickets'>{t('Support tickets')}</TabsTrigger>
        <TabsTrigger value='announcements'>{t('Announcements')}</TabsTrigger>
        <TabsTrigger value='brand'>{t('Branding')}</TabsTrigger>
        <TabsTrigger value='security'>{t('Security')}</TabsTrigger>
        <TabsTrigger value='closure'>{t('Closure reconciliation')}</TabsTrigger>
        <TabsTrigger value='audit'>{t('Audit Logs')}</TabsTrigger>
      </TabsList>
      <TabsContent value='settings' className='grid gap-4'>
        <SitePolicy
          site={site}
          hasOpeningApplication={(detail.opening_application_id ?? 0) > 0}
          onRemoved={props.onRemoved}
        />
        <SubsiteOwnerTransferPanel siteId={site.id} />
        <SubsiteDomains
          site={site}
          domains={detail.domains ?? []}
          admin
          readOnly={site.status === 'closed'}
        />
        <AdminSubsiteGroups
          site={site}
          groups={detail.groups ?? []}
          platformGroupRatios={detail.platform_group_ratios}
        />
        <SubsiteRecoveryPanel siteId={site.id} />
        <SubsiteRewardPanel site={site} />
      </TabsContent>
      <TabsContent value='overview'>
        <AdminSubsiteOperations site={site} />
      </TabsContent>
      <TabsContent value='codes'>
        <AdminSubsiteRedeemCodes site={site} />
      </TabsContent>
      <TabsContent value='users'>
        <SubsiteUsers
          siteId={site.id}
          groups={detail.groups ?? []}
          readOnly
          admin
        />
      </TabsContent>
      <TabsContent value='orders'>
        <SubsiteOrders siteId={site.id} admin />
      </TabsContent>
      <TabsContent value='referrals'>
        <SubsiteReferrals site={site} readOnly admin />
      </TabsContent>
      <TabsContent value='groups'>
        <OwnerGroups site={site} groups={detail.groups ?? []} readOnly />
      </TabsContent>
      <TabsContent value='tickets'>
        <SubsiteTicketManagement siteId={site.id} active inspection />
      </TabsContent>
      <TabsContent value='announcements' className='grid gap-4'>
        <SubsiteAnnouncements siteId={site.id} readOnly admin />
        <SubsiteNoticePanel siteId={site.id} />
      </TabsContent>
      <TabsContent value='brand'>
        <SubsiteBrandForm site={site} readOnly />
      </TabsContent>
      <TabsContent value='security'>
        <SubsiteSecurityPanel siteId={site.id} readOnly admin />
      </TabsContent>
      <TabsContent value='supply'>
        <SubsiteSelfOperated
          siteId={site.id}
          admin
          readOnly={site.status === 'suspended' || site.status === 'closed'}
        />
      </TabsContent>
      <TabsContent value='finance' className='grid gap-4'>
        <AdminSubsiteFinance siteId={site.id} />
        <SubsitePaymentDisputes siteId={site.id} />
        <SubsiteSubscriptionOfferPanel site={site} />
        <SubsiteSubscriptionOrdersPanel site={site} />
        <SubsiteSubscriptionSettlements siteId={site.id} />
        <SubsiteUsageCorrections siteId={site.id} />
        <SubsiteWalletHolds siteId={site.id} />
        <SubsiteWithdrawals site={site} admin />
      </TabsContent>
      <TabsContent value='closure'>
        <SubsiteClosurePanel site={site} />
      </TabsContent>
      <TabsContent value='audit'>
        <SubsiteAuditPanel siteId={site.id} admin />
      </TabsContent>
    </Tabs>
  )
}

function SitePolicy(props: {
  site: Subsite
  hasOpeningApplication: boolean
  onRemoved: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [action, setAction] = useState<
    'active' | 'suspended' | 'closed' | null
  >(null)
  const closure = useQuery({
    queryKey: subsiteKeys.closure(props.site.id),
    queryFn: ({ signal }) => subsites.closure(props.site.id, signal),
    enabled: action === 'closed',
  })
  const form = useForm<PolicyValues>({
    resolver: zodResolver(subsitePolicySchema),
    defaultValues: {
      settlement_days: props.site.settlement_days,
      commission_percent: props.site.commission_bps / 100,
      withdrawals_enabled: props.site.withdrawals_enabled,
      invoice_enabled: props.site.invoice_enabled === true,
      mixed_rebates: props.site.mixed_rebates,
      daily_operating_limit_units: props.site.daily_operating_limit_units,
      max_redeem_quota: props.site.max_redeem_quota,
    },
  })
  const update = useMutation({
    mutationFn: async (body: Partial<SubsitePolicy>) => {
      const proof = await verification.authorize(
        props.site.id,
        'policy_update',
        body
      )
      if (!proof) return false
      await subsites.adminPolicy(props.site.id, proof)
      return true
    },
    onSuccess: async (saved, body) => {
      if (!saved) return
      if (!body.status) {
        const { commission_bps, ...policy } = body
        const values = form.getValues()
        if (commission_bps !== undefined) {
          values.commission_percent = commission_bps / 100
        }
        form.reset({ ...values, ...policy })
      }
      setAction(null)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const closed = props.site.status === 'closed'
  const readOnly = closed || update.isPending
  const actionLabels = {
    active: t('Activate subsite'),
    suspended: t('Suspend subsite'),
    closed: t('Close subsite'),
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite policy')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        <div className='flex flex-wrap items-center gap-3'>
          <SubsiteStatusBadge status={props.site.status} />
          {props.site.status === 'active' && (
            <Button
              size='sm'
              variant='outline'
              disabled={readOnly}
              onClick={() => setAction('suspended')}
            >
              {actionLabels.suspended}
            </Button>
          )}
          {['pending', 'suspended'].includes(props.site.status) && (
            <Button
              size='sm'
              variant='outline'
              disabled={readOnly}
              onClick={() => setAction('active')}
            >
              {props.site.status === 'suspended'
                ? t('Resume subsite')
                : actionLabels.active}
            </Button>
          )}
          {props.site.status !== 'closed' && (
            <Button
              size='sm'
              variant='outline'
              disabled={readOnly}
              onClick={() => setAction('closed')}
            >
              {actionLabels.closed}
            </Button>
          )}
          {props.site.status !== 'closed' && (
            <ResetSubsiteSecurity siteId={props.site.id} />
          )}
          <RemoveSubsiteActions {...props} />
        </div>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(({ commission_percent, ...policy }) =>
              update.mutate(
                closed
                  ? { withdrawals_enabled: policy.withdrawals_enabled }
                  : {
                      ...policy,
                      commission_bps: Math.round(commission_percent * 100),
                    }
              )
            )}
          >
            <fieldset disabled={update.isPending} className='grid gap-4'>
              <div className='grid gap-4 sm:grid-cols-2'>
                <TextField
                  control={form.control}
                  name='settlement_days'
                  label={t('Settlement period (days)')}
                  type='number'
                  required
                  disabled={closed}
                />
                <TextField
                  control={form.control}
                  name='commission_percent'
                  label={t('Commission rate (%)')}
                  type='number'
                  step='0.01'
                  required
                  disabled={closed}
                />
              </div>
              <div className='grid gap-4 sm:grid-cols-2'>
                <TextField
                  control={form.control}
                  name='daily_operating_limit_units'
                  label={t('Daily operating limit (millionths of USD)')}
                  type='number'
                  required
                  disabled={closed}
                />
                <TextField
                  control={form.control}
                  name='max_redeem_quota'
                  label={t('Maximum quota per redemption code')}
                  type='number'
                  required
                  disabled={closed}
                />
              </div>
              <div className='flex flex-wrap items-center gap-x-8 gap-y-4'>
                <FormField
                  control={form.control}
                  name='withdrawals_enabled'
                  render={({ field }) => (
                    <FormItem className='flex items-center gap-3'>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={update.isPending}
                        />
                      </FormControl>
                      <FormLabel>{t('Allow commission withdrawals')}</FormLabel>
                    </FormItem>
                  )}
                />
                <FormField
                  control={form.control}
                  name='invoice_enabled'
                  render={({ field }) => (
                    <FormItem className='flex items-center gap-3'>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={readOnly}
                        />
                      </FormControl>
                      <FormLabel>{t('Allow invoice applications')}</FormLabel>
                    </FormItem>
                  )}
                />
              </div>
              <FormField
                control={form.control}
                name='mixed_rebates'
                render={({ field }) => (
                  <FormItem className='flex items-center gap-3'>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={readOnly}
                      />
                    </FormControl>
                    <FormLabel>{t('Combine rebates and commission')}</FormLabel>
                  </FormItem>
                )}
              />
              <div>
                <Button
                  type='submit'
                  disabled={
                    closed
                      ? !form.formState.dirtyFields.withdrawals_enabled
                      : !form.formState.isDirty
                  }
                >
                  {t('Save changes')}
                </Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </CardContent>
      <ConfirmDialog
        open={action !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !update.isPending) setAction(null)
        }}
        title={action ? actionLabels[action] : ''}
        desc={
          action === 'closed'
            ? t(
                'Closing this subsite stops new business and revokes its API keys. Existing payments, refunds, and withdrawals will still be reconciled.'
              )
            : props.site.name
        }
        destructive={action === 'closed'}
        isLoading={update.isPending}
        disabled={
          action === 'closed' && (!closure.isSuccess || closure.isFetching)
        }
        handleConfirm={() => {
          if (action) update.mutate({ status: action })
        }}
      >
        {action === 'closed' && (
          <>
            {closure.isPending && <LoadingState />}
            {closure.isError && (
              <ErrorState onRetry={() => void closure.refetch()} />
            )}
            {closure.data && <SubsiteClosureSummary summary={closure.data} />}
          </>
        )}
      </ConfirmDialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}

function RemoveSubsiteActions(props: {
  site: Subsite
  hasOpeningApplication: boolean
  onRemoved: () => void
}) {
  const { t, i18n } = useTranslation()
  const verification = useSubsiteVerification()
  const [action, setAction] = useState<'site_delete' | 'opening_revoke' | null>(
    null
  )
  const remove = useMutation({
    mutationFn: async (operation: NonNullable<typeof action>) => {
      const proof = await verification.authorize(props.site.id, operation, {})
      if (!proof) return null
      return operation === 'site_delete'
        ? subsites.deleteSubsite(props.site.id, proof)
        : subsites.revokeOpening(props.site.id, proof)
    },
    onSuccess: (result, operation) => {
      if (!result) return
      const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
      toast.success(
        operation === 'site_delete'
          ? t('Subsite deleted')
          : t('Subsite opening revoked'),
        {
          description: props.hasOpeningApplication
            ? t('Application fee refunded: {{amount}}', {
                amount: formatQuotaWithCurrency(result.refunded_quota, {
                  locale,
                  abbreviate: false,
                }),
              })
            : undefined,
        }
      )
      props.onRemoved()
    },
  })
  const title =
    action === 'site_delete'
      ? t('Delete subsite')
      : t('Revoke opening and allow reapplication')
  return (
    <>
      {props.hasOpeningApplication && (
        <Button
          size='sm'
          variant='outline'
          disabled={remove.isPending}
          onClick={() => setAction('opening_revoke')}
        >
          {t('Revoke opening and allow reapplication')}
        </Button>
      )}
      <Button
        size='sm'
        variant='destructive'
        disabled={remove.isPending}
        onClick={() => setAction('site_delete')}
      >
        {t('Delete subsite')}
      </Button>
      <ConfirmDialog
        open={action !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setAction(null)
        }}
        title={title}
        confirmText={title}
        destructive
        isLoading={remove.isPending}
        desc={
          <div className='grid gap-2'>
            <p>
              {action === 'site_delete'
                ? t('Delete {{site}}? The owner can apply for a new subsite.', {
                    site: props.site.name,
                  })
                : t(
                    'Revoke the opening of {{site}}? The applicant can submit a new application.',
                    { site: props.site.name }
                  )}
            </p>
            {props.hasOpeningApplication && (
              <p>
                {t(
                  "Any application fee paid will be refunded to the original applicant's platform balance."
                )}
              </p>
            )}
          </div>
        }
        handleConfirm={() => {
          if (action) remove.mutate(action)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
