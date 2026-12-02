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
import { z } from 'zod'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import { subsites, subsiteKeys } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

export function SubsiteOwnerTransferPanel({ siteId }: { siteId: number }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  return (
    <>
      <div>
        <Button variant='outline' onClick={() => setOpen(true)}>
          {t('Change subsite owner')}
        </Button>
      </div>
      {open && (
        <OwnerTransferDialog siteId={siteId} onClose={() => setOpen(false)} />
      )}
    </>
  )
}

const schema = z.object({
  new_owner_id: z.number().int().positive().max(Number.MAX_SAFE_INTEGER),
  reason: z.string().trim().min(1, 'Required').max(512),
})

function OwnerTransferDialog({
  siteId,
  onClose,
}: {
  siteId: number
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const query = useQuery({
    queryKey: subsiteKeys.ownerTransfer(siteId),
    queryFn: ({ signal }) => subsites.ownerTransferPreview(siteId, signal),
    staleTime: 0,
  })
  const summary = query.data
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: { reason: '' },
  })
  const transfer = useMutation({
    mutationFn: async (values: z.infer<typeof schema>) => {
      if (!summary?.can_transfer) return false
      if (values.new_owner_id === summary.owner_id) {
        form.setError('new_owner_id', { message: 'Choose a different owner.' })
        return false
      }
      const proof = await verification.authorize(siteId, 'owner_transfer', {
        ...values,
        expected_owner_id: summary.owner_id,
      })
      if (!proof) return false
      await subsites.transferOwner(siteId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      onClose()
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
    onSettled: () => void query.refetch(),
  })

  return (
    <>
      <Dialog
        open={!verification.isActive}
        onOpenChange={(open) => {
          if (!open && !transfer.isPending) onClose()
        }}
        title={t('Change subsite owner')}
        description={t(
          'Review pending orders, support tickets and balances before transferring the subsite.'
        )}
        contentClassName='sm:max-w-2xl'
      >
        {query.isPending && <LoadingState />}
        {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
        {summary && (
          <div className='grid gap-4'>
            <dl className='grid grid-cols-2 gap-3 sm:grid-cols-3'>
              {[
                [t('Current owner ID'), `#${summary.owner_id}`],
                [
                  t('Pending orders'),
                  formatNumber(summary.pending_orders, locale),
                ],
                [
                  t('Pending refunds'),
                  formatNumber(summary.pending_refunds, locale),
                ],
                [
                  t('Open support tickets'),
                  formatNumber(summary.open_tickets, locale),
                ],
                [
                  t('Unused redemption codes'),
                  formatNumber(summary.active_codes, locale),
                ],
                [
                  t('Unsettled usage holds'),
                  formatNumber(summary.open_holds, locale),
                ],
                [
                  t('Unresolved withdrawals'),
                  formatNumber(summary.open_withdrawals, locale),
                ],
                [
                  t('Payment disputes'),
                  formatNumber(summary.pending_disputes, locale),
                ],
                [
                  t('Pending commissions'),
                  formatNumber(summary.pending_commissions, locale),
                ],
                [
                  t('Available commission'),
                  formatBillingCurrencyFromUSD(
                    summary.available_commission_units / 1_000_000,
                    { locale, digitsLarge: 6, digitsSmall: 6 }
                  ),
                ],
                [
                  t('Commission debt'),
                  formatBillingCurrencyFromUSD(summary.debt_units / 1_000_000, {
                    locale,
                    digitsLarge: 6,
                    digitsSmall: 6,
                  }),
                ],
              ].map(([label, amount]) => (
                <div key={label}>
                  <dt className='text-muted-foreground text-sm'>{label}</dt>
                  <dd className='tabular-nums'>{amount}</dd>
                </div>
              ))}
            </dl>
            {Boolean(summary.supply_credentials) && (
              <p className='text-muted-foreground text-sm'>
                {t('Transferring ownership clears saved upstream API keys. The new owner must supply their own keys.')}
              </p>
            )}
            {!summary.can_transfer && (
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Pause the subsite and resolve outstanding items before transferring ownership.'
                )}
              </p>
            )}
            {summary.can_transfer && (
              <Form {...form}>
                <form
                  onSubmit={form.handleSubmit((values) =>
                    transfer.mutate(values)
                  )}
                >
                  <fieldset
                    disabled={
                      transfer.isPending || query.isFetching || query.isError
                    }
                    className='grid gap-3'
                  >
                    <TextField
                      control={form.control}
                      name='new_owner_id'
                      label={t('New owner ID')}
                      type='number'
                      required
                    />
                    <TextField
                      control={form.control}
                      name='reason'
                      label={t('Reason')}
                      required
                    />
                    <div className='flex justify-end gap-2'>
                      <Button type='button' variant='outline' onClick={onClose}>
                        {t('Cancel')}
                      </Button>
                      <Button type='submit'>{t('Change subsite owner')}</Button>
                    </div>
                  </fieldset>
                </form>
              </Form>
            )}
          </div>
        )}
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
