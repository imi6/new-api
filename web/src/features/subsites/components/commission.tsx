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
import { useRef } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'

import { subsites, subsiteKeys, type Subsite } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

const unitsPerUsd = 1_000_000
const transferSchema = z.object({
  amount: z
    .string()
    .trim()
    .regex(
      /^\d+(?:\.\d{1,6})?$/,
      'Enter a USD amount with up to six decimal places.'
    ),
})

export function SubsiteCommissionPanel({ site }: { site: Subsite }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(transferSchema),
    defaultValues: { amount: '' },
  })
  const retry = useRef<{ amount_units: number; reference: string } | null>(null)
  const commission = useQuery({
    queryKey: subsiteKeys.commission(site.id),
    queryFn: ({ signal }) => subsites.ownerCommission(site.id, signal),
  })
  const transfer = useMutation({
    mutationFn: async ({ amount }: z.infer<typeof transferSchema>) => {
      const [whole, fraction = ''] = amount.split('.')
      const amountUnits =
        Number(whole) * unitsPerUsd + Number(fraction.padEnd(6, '0'))
      if (
        !Number.isSafeInteger(amountUnits) ||
        amountUnits <= 0 ||
        amountUnits > (commission.data?.available_units ?? 0)
      ) {
        form.setError('amount', {
          message: 'Enter an amount within your available commission.',
        })
        return false
      }
      if (retry.current?.amount_units !== amountUnits) {
        retry.current = {
          amount_units: amountUnits,
          reference: crypto.randomUUID(),
        }
      }
      const proof = await verification.authorize(
        site.id,
        'commission_transfer',
        retry.current
      )
      if (!proof) return false
      await subsites.transferCommission(site.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      retry.current = null
      form.reset()
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Transfer successful'))
    },
  })
  const summary = commission.data
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Commission')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {commission.isPending && <LoadingState />}
        {commission.isError && (
          <ErrorState onRetry={() => void commission.refetch()} />
        )}
        {summary && (
          <>
            <dl className='grid grid-cols-2 gap-4 sm:grid-cols-5'>
              {[
                [t('Available commission'), summary.available_units],
                [t('Pending settlement'), summary.pending_units],
                [t('Frozen commission'), summary.frozen_units],
                [t('Transferred commission'), summary.transferred_units],
                [t('Commission debt'), summary.debt_units],
              ].map(([label, amount]) => (
                <div key={label}>
                  <dt className='text-muted-foreground text-sm'>{label}</dt>
                  <dd className='font-semibold tabular-nums'>
                    {formatBillingCurrencyFromUSD(
                      Number(amount) / unitsPerUsd,
                      { locale, digitsLarge: 6, digitsSmall: 6 }
                    )}
                  </dd>
                </div>
              ))}
            </dl>
            {site.status === 'active' && summary.available_units > 0 && (
              <Form {...form}>
                <form
                  className='flex flex-wrap items-end gap-3'
                  onSubmit={form.handleSubmit((input) =>
                    transfer.mutate(input)
                  )}
                >
                  <TextField
                    control={form.control}
                    name='amount'
                    label={t('Amount in USD')}
                    disabled={transfer.isPending}
                    required
                  />
                  <Button type='submit' disabled={transfer.isPending}>
                    {t('Transfer to platform balance')}
                  </Button>
                </form>
              </Form>
            )}
          </>
        )}
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
