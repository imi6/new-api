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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatBillingCurrencyFromUSD,
  formatQuotaWithCurrency,
} from '@/lib/currency'
import { formatTimestamp } from '@/lib/format'

import { subsites, subsiteKeys, type SubsiteUsageCorrectionInput } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

export function SubsiteUsageCorrections({ siteId }: { siteId: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [open, setOpen] = useState(false)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const query = useQuery({
    queryKey: subsiteKeys.adminUsageCorrections(siteId, params),
    queryFn: ({ signal }) =>
      subsites.adminUsageCorrections(siteId, params, signal),
    placeholderData: keepPreviousData,
  })
  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle>{t('Usage charge corrections')}</CardTitle>
        <Button size='sm' variant='outline' onClick={() => setOpen(true)}>
          {t('Correct usage charge')}
        </Button>
      </CardHeader>
      <CardContent>
        {query.isPending && <LoadingState />}
        {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
        {query.isSuccess && (
          <SubsiteTable
            page={query.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={query.isFetching}
            columns={[
              {
                id: 'reference',
                header: t('Reference'),
                cell: (row) => row.reference,
              },
              { id: 'user', header: t('User ID'), cell: (row) => row.user_id },
              {
                id: 'remaining',
                header: t('Remaining charged quota'),
                cell: (row) =>
                  formatQuotaWithCurrency(row.remaining_quota, { locale }),
              },
              {
                id: 'returned',
                header: t('Returned quota'),
                cell: (row) =>
                  formatQuotaWithCurrency(row.returned_quota, { locale }),
              },
              {
                id: 'commission',
                header: t('Commission reversed'),
                cell: (row) =>
                  formatBillingCurrencyFromUSD(row.reversed_units / 1_000_000, {
                    locale,
                    digitsLarge: 6,
                    digitsSmall: 6,
                  }),
              },
              {
                id: 'rebate',
                header: t('Rebate loss'),
                cell: (row) =>
                  formatBillingCurrencyFromUSD(
                    row.rebate_loss_units / 1_000_000,
                    { locale, digitsLarge: 6, digitsSmall: 6 }
                  ),
              },
              {
                id: 'evidence',
                header: t('Settlement evidence'),
                cell: (row) => row.evidence,
              },
              {
                id: 'time',
                header: t('Time'),
                cell: (row) => formatTimestamp(row.created_at),
              },
            ]}
          />
        )}
      </CardContent>
      {open && (
        <CorrectionDialog
          siteId={siteId}
          onClose={() => setOpen(false)}
          onSaved={() => setPagination((page) => ({ ...page, pageIndex: 0 }))}
        />
      )}
    </Card>
  )
}

const reference = z
  .string()
  .trim()
  .min(1, 'Required')
  .refine(
    (value) => new TextEncoder().encode(value).length <= 100,
    'Use at most 100 bytes.'
  )
const integer = z.number().int().min(0).max(Number.MAX_SAFE_INTEGER)
const schema = z
  .object({
    reference,
    evidence: reference,
    remaining_quota: integer,
    floor_units: integer,
    procurement_units: integer,
  })
  .superRefine((values, context) => {
    if (values.remaining_quota !== 0) return
    for (const field of ['floor_units', 'procurement_units'] as const) {
      if (values[field] !== 0) {
        context.addIssue({
          code: 'custom',
          path: [field],
          message: 'Enter zero for a full reversal.',
        })
      }
    }
  })

function CorrectionDialog({
  siteId,
  onClose,
  onSaved,
}: {
  siteId: number
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm<SubsiteUsageCorrectionInput>({
    resolver: zodResolver(schema),
    defaultValues: { reference: '', evidence: '' },
  })
  const save = useMutation({
    mutationFn: async (values: SubsiteUsageCorrectionInput) => {
      const proof = await verification.authorize(
        siteId,
        'usage_correction',
        values
      )
      if (!proof) return false
      await subsites.recordUsageCorrection(siteId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      onSaved()
      onClose()
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <>
      <Dialog
        open={!verification.isActive}
        onOpenChange={(open) => {
          if (!open && !save.isPending) onClose()
        }}
        title={t('Correct usage charge')}
        description={t(
          'Use the original quote to enter the corrected quota and costs. Zero in all three fields reverses the full charge.'
        )}
      >
        <Form {...form}>
          <form onSubmit={form.handleSubmit((values) => save.mutate(values))}>
            <fieldset className='grid gap-3' disabled={save.isPending}>
              <TextField
                control={form.control}
                name='reference'
                label={t('Reference')}
                required
              />
              <TextField
                control={form.control}
                name='evidence'
                label={t('Settlement evidence')}
                required
              />
              <TextField
                control={form.control}
                name='remaining_quota'
                label={t('Remaining charged quota units')}
                type='number'
                required
              />
              <TextField
                control={form.control}
                name='floor_units'
                label={t('Corrected floor amount (millionths of USD)')}
                type='number'
                required
              />
              <TextField
                control={form.control}
                name='procurement_units'
                label={t('Corrected procurement cost (millionths of USD)')}
                type='number'
                required
              />
              <div className='flex justify-end gap-2'>
                <Button type='button' variant='outline' onClick={onClose}>
                  {t('Cancel')}
                </Button>
                <Button type='submit'>{t('Correct usage charge')}</Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
