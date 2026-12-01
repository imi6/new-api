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
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { formatTimestamp } from '@/lib/format'

import { subsiteKeys, subsites, type SubsitePaymentDispute } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

type DisputeAction =
  | { kind: 'open' }
  | { kind: 'review' | 'apply'; dispute: SubsitePaymentDispute }

export function SubsitePaymentDisputes({ siteId }: { siteId: number }) {
  const { t, i18n } = useTranslation()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [action, setAction] = useState<DisputeAction | null>(null)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const disputes = useQuery({
    queryKey: subsiteKeys.adminPaymentDisputes(siteId, params),
    queryFn: ({ signal }) =>
      subsites.adminPaymentDisputes(siteId, params, signal),
    placeholderData: keepPreviousData,
  })
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const money = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'CNY',
  })

  return (
    <Card>
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle>{t('Payment disputes')}</CardTitle>
        <Button
          size='sm'
          variant='outline'
          onClick={() => setAction({ kind: 'open' })}
        >
          {t('Record payment dispute')}
        </Button>
      </CardHeader>
      <CardContent>
        {disputes.isPending && <LoadingState />}
        {disputes.isError && (
          <ErrorState onRetry={() => void disputes.refetch()} />
        )}
        {disputes.isSuccess && (
          <SubsiteTable
            page={disputes.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={disputes.isFetching}
            columns={[
              {
                id: 'order',
                header: t('Order No.'),
                cell: (row) => row.order_no,
              },
              {
                id: 'reference',
                header: t('Reference'),
                cell: (row) => row.reference,
              },
              {
                id: 'reason',
                header: t('Reason'),
                cell: (row) => (
                  <span className='block max-w-56 break-words whitespace-normal'>
                    {row.reason}
                  </span>
                ),
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) => <SubsiteStatusBadge status={row.status} />,
              },
              {
                id: 'loss',
                header: t('Confirmed loss'),
                cell: (row) =>
                  row.status === 'open'
                    ? '—'
                    : money.format(row.loss_minor / 100),
              },
              {
                id: 'evidence',
                header: t('Payment evidence'),
                cell: (row) => row.evidence || '—',
              },
              {
                id: 'settlement',
                header: t('Loss write-off'),
                cell: (row) =>
                  row.status === 'applied' ? (
                    <div className='grid gap-1'>
                      <span>
                        {formatBillingCurrencyFromUSD(
                          row.net_loss_units / 1_000_000,
                          { locale, digitsLarge: 6, digitsSmall: 6 }
                        )}
                      </span>
                      <span className='text-muted-foreground text-xs'>
                        {row.settlement_evidence}
                      </span>
                    </div>
                  ) : (
                    '—'
                  ),
              },
              {
                id: 'time',
                header: t('Time'),
                cell: (row) => formatTimestamp(row.created_at),
              },
              {
                id: 'actions',
                header: t('Actions'),
                cell: (row) =>
                  (row.status === 'open' || row.status === 'loss_review') && (
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={disputes.isPlaceholderData}
                      onClick={() =>
                        setAction({
                          kind: row.status === 'open' ? 'review' : 'apply',
                          dispute: row,
                        })
                      }
                    >
                      {row.status === 'open'
                        ? t('Review payment dispute')
                        : t('Write off loss')}
                    </Button>
                  ),
              },
            ]}
          />
        )}
      </CardContent>
      {action && (
        <DisputeDialog
          siteId={siteId}
          action={action}
          onClose={() => setAction(null)}
        />
      )}
    </Card>
  )
}

const schema = z.object({
  order_no: z.string().trim().max(100),
  reference: z.string().trim().max(100),
  reason: z.string().trim().max(512),
  evidence: z.string().trim().max(100),
  loss_minor: z.number().int().min(0).max(Number.MAX_SAFE_INTEGER).optional(),
  net_loss_units: z
    .number()
    .int()
    .min(0)
    .max(Number.MAX_SAFE_INTEGER)
    .optional(),
})

function DisputeDialog({
  siteId,
  action,
  onClose,
}: {
  siteId: number
  action: DisputeAction
  onClose: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const open = action.kind === 'open'
  const applying = action.kind === 'apply'
  const amountField = applying ? 'net_loss_units' : 'loss_minor'
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(
      schema.superRefine((values, context) => {
        const required = open
          ? (['order_no', 'reference', 'reason'] as const)
          : (['evidence', amountField] as const)
        for (const field of required) {
          if (values[field] === '' || values[field] === undefined) {
            context.addIssue({
              code: 'custom',
              path: [field],
              message: 'Required',
            })
          }
        }
      })
    ),
    defaultValues: { order_no: '', reference: '', reason: '', evidence: '' },
  })
  const dialogText = {
    open: {
      title: t('Record payment dispute'),
      description: t(
        'Recording a dispute freezes the affected order balance and commission.'
      ),
    },
    review: {
      title: t('Review payment dispute'),
      description: t(
        'Enter zero loss only after the payment provider confirms the full amount was received.'
      ),
    },
    apply: {
      title: t('Write off loss'),
      description: t(
        'Use the final settlement evidence to record the confirmed loss against the original order.'
      ),
    },
  }[action.kind]
  const save = useMutation({
    mutationFn: async (values: z.infer<typeof schema>) => {
      if (action.kind === 'open') {
        const { order_no, reference, reason } = values
        const proof = await verification.authorize(
          siteId,
          'payment_dispute_open',
          { order_no, reference, reason }
        )
        if (!proof) return false
        await subsites.savePaymentDispute(siteId, proof)
      } else {
        const { evidence, loss_minor, net_loss_units } = values
        const proof = await verification.authorize(
          siteId,
          `payment_dispute_${applying ? 'apply' : 'review'}/${action.dispute.id}`,
          applying ? { evidence, net_loss_units } : { evidence, loss_minor }
        )
        if (!proof) return false
        await subsites.savePaymentDispute(
          siteId,
          proof,
          action.dispute.id,
          applying
        )
      }
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      onClose()
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })

  return (
    <>
      <Dialog
        open={!verification.isActive}
        onOpenChange={(value) => {
          if (!value && !save.isPending) onClose()
        }}
        title={dialogText.title}
        description={dialogText.description}
      >
        {action.kind !== 'open' && (
          <p className='text-muted-foreground mb-3 text-sm break-all'>
            {action.dispute.order_no}
          </p>
        )}
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
            <fieldset className='grid gap-3' disabled={save.isPending}>
              {open ? (
                <>
                  <TextField
                    control={form.control}
                    name='order_no'
                    label={t('Order No.')}
                    required
                  />
                  <TextField
                    control={form.control}
                    name='reference'
                    label={t('Payment provider dispute reference')}
                    required
                  />
                  <TextField
                    control={form.control}
                    name='reason'
                    label={t('Reason')}
                    required
                  />
                </>
              ) : (
                <>
                  <TextField
                    control={form.control}
                    name='evidence'
                    label={t('Payment evidence')}
                    required
                  />
                  <TextField
                    control={form.control}
                    name={amountField}
                    label={
                      applying
                        ? t('Net loss (millionths of USD)')
                        : t('Confirmed loss (CNY cents)')
                    }
                    type='number'
                    required
                  />
                </>
              )}
              <div className='flex justify-end gap-2'>
                <Button type='button' variant='outline' onClick={onClose}>
                  {t('Cancel')}
                </Button>
                <Button
                  type='submit'
                  variant={applying ? 'destructive' : 'default'}
                >
                  {dialogText.title}
                </Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
