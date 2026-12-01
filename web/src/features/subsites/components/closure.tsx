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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import {
  subsiteKeys,
  subsites,
  type Subsite,
  type SubsiteClosure,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'

export function SubsiteClosureSummary({
  summary,
}: {
  summary: SubsiteClosure
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const metrics = [
    [
      t('Available paid balance'),
      formatQuotaWithCurrency(summary.available_paid_quota, { locale }),
    ],
    [
      t('Held paid balance'),
      formatQuotaWithCurrency(summary.held_paid_quota, { locale }),
    ],
    [t('Pending recharges'), formatNumber(summary.pending_topups, locale)],
    [t('Pending refunds'), formatNumber(summary.pending_refunds, locale)],
    [t('Payment disputes'), formatNumber(summary.payment_disputes, locale)],
    [t('Unused redemption codes'), formatNumber(summary.unused_codes, locale)],
    [
      t('Unresolved withdrawals'),
      formatNumber(summary.open_withdrawals, locale),
    ],
    [
      t('Unsettled usage holds'),
      formatNumber(summary.open_usage_holds, locale),
    ],
    [
      t('Pending subscription orders'),
      formatNumber(summary.pending_subscription_orders, locale),
    ],
    [
      t('Pending subscription refunds'),
      formatNumber(summary.pending_subscription_refunds, locale),
    ],
    [
      t('Subscription settlement shortfalls'),
      formatNumber(summary.pending_subscription_settlements, locale),
    ],
  ]
  return (
    <dl className='grid grid-cols-2 gap-4 sm:grid-cols-3'>
      {metrics.map(([label, value]) => (
        <div key={label}>
          <dt className='text-muted-foreground text-sm'>{label}</dt>
          <dd className='font-medium tabular-nums'>{value}</dd>
        </div>
      ))}
    </dl>
  )
}

export function SubsiteClosurePanel({ site }: { site: Subsite }) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [confirm, setConfirm] = useState(false)
  const [confirmTakeover, setConfirmTakeover] = useState(false)
  const queryKey = subsiteKeys.closure(site.id)
  const closure = useQuery({
    queryKey,
    queryFn: ({ signal }) => subsites.closure(site.id, signal),
  })
  const reconcile = useMutation({
    mutationFn: async () => {
      const proof = await verification.authorize(
        site.id,
        'closure_reconcile',
        {}
      )
      return proof ? await subsites.reconcileClosure(site.id, proof) : null
    },
    onSuccess: async (summary) => {
      if (!summary) return
      setConfirm(false)
      client.setQueryData(queryKey, summary)
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Closure reconciliation completed'))
    },
  })
  const takeover = useMutation({
    mutationFn: async () => {
      const proof = await verification.authorize(site.id, 'policy_update', {
        takeover_enabled: !site.takeover_enabled,
      })
      if (!proof) return false
      await subsites.adminPolicy(site.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setConfirmTakeover(false)
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Closure reconciliation')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {closure.isPending && <LoadingState />}
        {closure.isError && (
          <ErrorState onRetry={() => void closure.refetch()} />
        )}
        {closure.data && <SubsiteClosureSummary summary={closure.data} />}
        {site.status === 'closed' && (
          <div className='flex flex-wrap gap-2'>
            <Button
              onClick={() => setConfirm(true)}
              disabled={
                reconcile.isPending || takeover.isPending || !closure.isSuccess
              }
            >
              {t('Reconcile closure')}
            </Button>
            <Button
              variant='outline'
              onClick={() => setConfirmTakeover(true)}
              disabled={reconcile.isPending || takeover.isPending}
            >
              {site.takeover_enabled
                ? t('Disable platform takeover')
                : t('Enable platform takeover')}
            </Button>
          </div>
        )}
      </CardContent>
      <ConfirmDialog
        open={confirm && !verification.isActive}
        title={t('Reconcile closure')}
        desc={t(
          'Reconcile unused codes and prepare eligible paid balances for review. Complete approved refunds through the original payment provider.'
        )}
        confirmText={t('Reconcile closure')}
        isLoading={reconcile.isPending}
        onOpenChange={(open) => {
          if (!reconcile.isPending) setConfirm(open)
        }}
        handleConfirm={() => reconcile.mutate()}
      />
      <ConfirmDialog
        open={confirmTakeover && !verification.isActive}
        title={
          site.takeover_enabled
            ? t('Disable platform takeover')
            : t('Enable platform takeover')
        }
        desc={
          site.takeover_enabled
            ? t('Stop accepting new takeover confirmations for this subsite.')
            : t(
                'Allow users of this closed subsite to confirm a transfer to the platform from their profile. New usage is charged at platform prices.'
              )
        }
        isLoading={takeover.isPending}
        onOpenChange={(open) => {
          if (!takeover.isPending) setConfirmTakeover(open)
        }}
        handleConfirm={() => takeover.mutate()}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
