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
import { useRef, useState } from 'react'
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
import { formatTimestamp } from '@/lib/format'

import {
  adminOperatingReports,
  type CommissionEntry,
} from '../admin-operating-api'
import { subsites, subsiteKeys, type Subsite } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'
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

export function SubsiteCommissionPanel({
  site,
  admin = false,
}: {
  site: Subsite
  admin?: boolean
}) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(transferSchema),
    defaultValues: { amount: '' },
  })
  const retry = useRef<{ amount_units: number; reference: string } | null>(null)
  const commission = useQuery({
    queryKey: admin
      ? adminOperatingReports.key(site.id, 'commission')
      : subsiteKeys.commission(site.id),
    queryFn: ({ signal }) =>
      admin
        ? adminOperatingReports.commission(site.id, signal)
        : subsites.ownerCommission(site.id, signal),
  })
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const entries = useQuery({
    queryKey: admin
      ? adminOperatingReports.key(site.id, 'commission/entries', params)
      : subsiteKeys.commissionEntries(site.id, params),
    queryFn: ({ signal }) =>
      admin
        ? adminOperatingReports.commissionEntries(site.id, params, signal)
        : subsites.commissionEntries(site.id, params, signal),
    enabled: admin || commission.isSuccess,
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
  const money = (units: number) =>
    formatBillingCurrencyFromUSD(units / unitsPerUsd, {
      locale,
      digitsLarge: 6,
      digitsSmall: 6,
    })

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
            {admin && (
              <p className='text-muted-foreground text-sm'>
                {t('Current owner ID')} · {site.owner_id}
              </p>
            )}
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
                    {money(Number(amount))}
                  </dd>
                </div>
              ))}
            </dl>
            {!admin &&
              site.status === 'active' &&
              summary.available_units > 0 && (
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
        {(admin || summary) && (
          <section className='grid min-w-0 gap-3'>
            <h4 className='font-semibold'>{t('Commission entries')}</h4>
            {entries.isPending && <LoadingState />}
            {entries.isError && (
              <ErrorState onRetry={() => void entries.refetch()} />
            )}
            {entries.isSuccess && (
              <SubsiteTable<CommissionEntry>
                page={entries.data}
                pagination={pagination}
                onPaginationChange={setPagination}
                busy={entries.isFetching}
                columns={[
                  ...(admin
                    ? [
                        {
                          id: 'owner',
                          header: t('Owner user ID'),
                          cell: (row: { owner_id?: number; id: number }) =>
                            row.owner_id || '—',
                        },
                      ]
                    : []),
                  {
                    id: 'reference',
                    header: t('Reference'),
                    cell: (row) => row.reference,
                  },
                  {
                    id: 'gross',
                    header: t('Gross commission'),
                    cell: (row) => money(row.gross_units),
                  },
                  {
                    id: 'confirmed',
                    header: t('Confirmed commission'),
                    cell: (row) =>
                      row.confirmed_at ? money(row.confirmed_units) : '—',
                  },
                  {
                    id: 'reversed',
                    header: t('Reversed commission'),
                    cell: (row) => money(row.reversed_units),
                  },
                  {
                    id: 'spent',
                    header: t('Commission used'),
                    cell: (row) => money(row.spent_units),
                  },
                  {
                    id: 'status',
                    header: t('Status'),
                    cell: (row) => {
                      if (row.frozen_at) return t('Frozen by payment disputes')
                      return row.confirmed_at
                        ? t('Settled')
                        : t('Pending settlement')
                    },
                  },
                  {
                    id: 'available',
                    header: t('Settlement eligibility time'),
                    cell: (row) => formatTimestamp(row.available_at),
                  },
                  {
                    id: 'time',
                    header: t('Confirmation time'),
                    cell: (row) =>
                      row.confirmed_at
                        ? formatTimestamp(row.confirmed_at)
                        : '—',
                  },
                ]}
              />
            )}
          </section>
        )}
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
