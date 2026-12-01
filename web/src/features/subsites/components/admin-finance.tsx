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
import { useRef, useState } from 'react'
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
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber, formatTimestamp } from '@/lib/format'

import {
  subsiteKeys,
  subsites,
  type SubsiteOrder,
  type SubsiteRefund,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

type FinanceAction =
  | { kind: 'clear'; order: SubsiteOrder }
  | { kind: 'reserve'; order: SubsiteOrder }
  | { kind: 'start'; refund: SubsiteRefund }
  | { kind: 'resolve'; refund: SubsiteRefund; paid: boolean }

export function AdminSubsiteFinance({ siteId }: { siteId: number }) {
  const { t, i18n } = useTranslation()
  const [orderPage, setOrderPage] = useState({ pageIndex: 0, pageSize: 20 })
  const [refundPage, setRefundPage] = useState({ pageIndex: 0, pageSize: 20 })
  const [action, setAction] = useState<FinanceAction | null>(null)
  const orderParams = {
    p: orderPage.pageIndex + 1,
    page_size: orderPage.pageSize,
  }
  const refundParams = {
    p: refundPage.pageIndex + 1,
    page_size: refundPage.pageSize,
  }
  const orders = useQuery({
    queryKey: subsiteKeys.adminRecharges(siteId, orderParams),
    queryFn: ({ signal }) =>
      subsites.adminRecharges(siteId, orderParams, signal),
    placeholderData: keepPreviousData,
  })
  const refunds = useQuery({
    queryKey: subsiteKeys.adminRefunds(siteId, refundParams),
    queryFn: ({ signal }) =>
      subsites.adminRefunds(siteId, refundParams, signal),
    placeholderData: keepPreviousData,
  })
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>{t('Recharge reconciliation')}</CardTitle>
        </CardHeader>
        <CardContent>
          {orders.isPending && <LoadingState />}
          {orders.isError && (
            <ErrorState onRetry={() => void orders.refetch()} />
          )}
          {orders.isSuccess && (
            <SubsiteTable
              page={orders.data}
              pagination={orderPage}
              onPaginationChange={setOrderPage}
              busy={orders.isFetching}
              columns={[
                {
                  id: 'order',
                  header: t('Order No.'),
                  cell: (row) => row.order_no,
                },
                {
                  id: 'user',
                  header: t('User ID'),
                  cell: (row) => row.user_id,
                },
                {
                  id: 'paid',
                  header: t('Amount paid'),
                  cell: (row) =>
                    `${formatNumber(row.paid_minor / 100, locale)} ${row.currency}`,
                },
                {
                  id: 'available',
                  header: t('Available paid balance'),
                  cell: (row) =>
                    formatQuotaWithCurrency(row.available, { locale }),
                },
                {
                  id: 'cleared',
                  header: t('Cleared at'),
                  cell: (row) =>
                    row.cleared_at
                      ? formatTimestamp(row.cleared_at)
                      : t('Pending settlement'),
                },
                {
                  id: 'actions',
                  header: t('Actions'),
                  cell: (row) => (
                    <div className='flex flex-wrap gap-2'>
                      {!row.cleared_at && (
                        <Button
                          variant='outline'
                          size='sm'
                          disabled={orders.isPlaceholderData}
                          onClick={() =>
                            setAction({ kind: 'clear', order: row })
                          }
                        >
                          {t('Record settlement')}
                        </Button>
                      )}
                      {row.available > 0 && (
                        <Button
                          variant='outline'
                          size='sm'
                          disabled={orders.isPlaceholderData}
                          onClick={() =>
                            setAction({ kind: 'reserve', order: row })
                          }
                        >
                          {t('Reserve refund')}
                        </Button>
                      )}
                    </div>
                  ),
                },
              ]}
            />
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>{t('Refunds')}</CardTitle>
        </CardHeader>
        <CardContent>
          {refunds.isPending && <LoadingState />}
          {refunds.isError && (
            <ErrorState onRetry={() => void refunds.refetch()} />
          )}
          {refunds.isSuccess && (
            <SubsiteTable
              page={refunds.data}
              pagination={refundPage}
              onPaginationChange={setRefundPage}
              busy={refunds.isFetching}
              columns={[
                {
                  id: 'reference',
                  header: t('Reference'),
                  cell: (row) => row.reference,
                },
                {
                  id: 'user',
                  header: t('User ID'),
                  cell: (row) => row.user_id,
                },
                {
                  id: 'batch',
                  header: t('Recharge batch ID'),
                  cell: (row) => row.batch_id,
                },
                {
                  id: 'amount',
                  header: t('Refund amount'),
                  cell: (row) =>
                    `${formatNumber(row.paid_minor / 100, locale)} ${row.currency}`,
                },
                {
                  id: 'status',
                  header: t('Status'),
                  cell: (row) => (
                    <SubsiteStatusBadge
                      status={refundBadgeStatus[row.status]}
                    />
                  ),
                },
                {
                  id: 'evidence',
                  header: t('Payment evidence'),
                  cell: (row) => row.evidence || '—',
                },
                {
                  id: 'actions',
                  header: t('Actions'),
                  cell: (row) => {
                    if (row.status === 'queued') {
                      return (
                        <Button
                          variant='outline'
                          size='sm'
                          disabled={refunds.isPlaceholderData}
                          onClick={() =>
                            setAction({ kind: 'start', refund: row })
                          }
                        >
                          {t('Start refund')}
                        </Button>
                      )
                    }
                    if (row.status !== 'pending' && row.status !== 'processing') {
                      return null
                    }
                    return (
                      <div className='flex flex-wrap gap-2'>
                        <Button
                          variant='outline'
                          size='sm'
                          disabled={refunds.isPlaceholderData}
                          onClick={() =>
                            setAction({
                              kind: 'resolve',
                              refund: row,
                              paid: true,
                            })
                          }
                        >
                          {t('Record refund payment')}
                        </Button>
                        <Button
                          variant='outline'
                          size='sm'
                          disabled={refunds.isPlaceholderData}
                          onClick={() =>
                            setAction({
                              kind: 'resolve',
                              refund: row,
                              paid: false,
                            })
                          }
                        >
                          {t('Confirm refund failure')}
                        </Button>
                      </div>
                    )
                  },
                },
              ]}
            />
          )}
        </CardContent>
      </Card>
      {action && (
        <FinanceActionDialog
          siteId={siteId}
          action={action}
          close={() => setAction(null)}
        />
      )}
    </>
  )
}

const schema = z.object({
  quota: z.number().int().min(0).max(Number.MAX_SAFE_INTEGER),
  net_units: z.number().int().min(0).max(Number.MAX_SAFE_INTEGER),
  cleared_at: z.string(),
  evidence: z.string().trim().max(191),
})

const refundBadgeStatus = {
  queued: 'refund-queued',
  processing: 'refund-processing',
  pending: 'refund-legacy-pending',
  refunded: 'refunded',
  failed: 'failed',
}

function FinanceActionDialog({
  siteId,
  action,
  close,
}: {
  siteId: number
  action: FinanceAction
  close: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const retry = useRef<{ quota: number; reference: string } | null>(null)
  const form = useForm({
    resolver: zodResolver(schema),
    defaultValues: {
      quota: action.kind === 'reserve' ? action.order.available : 0,
      net_units: 0,
      cleared_at: '',
      evidence: '',
    },
  })
  const save = useMutation({
    mutationFn: async (values: z.infer<typeof schema>) => {
      if (action.kind === 'clear') {
        const clearedAt = Math.floor(
          new Date(values.cleared_at).getTime() / 1000
        )
        if (
          !Number.isFinite(clearedAt) ||
          clearedAt <= 0 ||
          clearedAt > Date.now() / 1000
        ) {
          form.setError('cleared_at', {
            message: 'Enter the completed settlement time.',
          })
          return false
        }
        const proof = await verification.authorize(siteId, 'recharge_clear', {
          order_no: action.order.order_no,
          net_units: values.net_units,
          cleared_at: clearedAt,
        })
        if (!proof) return false
        await subsites.clearRecharge(siteId, proof)
      } else if (action.kind === 'reserve') {
        const { quota } = values
        if (quota <= 0 || quota > action.order.available) {
          form.setError('quota', {
            message: 'Enter a positive quota within the refundable balance.',
          })
          return false
        }
        if (retry.current?.quota !== quota) {
          retry.current = { quota, reference: crypto.randomUUID() }
        }
        const proof = await verification.authorize(siteId, 'refund_reserve', {
          user_id: action.order.user_id,
          order_no: action.order.order_no,
          ...retry.current,
        })
        if (!proof) return false
        await subsites.reserveRefund(siteId, proof)
      } else if (action.kind === 'start') {
        const proof = await verification.authorize(siteId, 'refund_start', {
          user_id: action.refund.user_id,
          reference: action.refund.reference,
        })
        if (!proof) return false
        await subsites.startRefund(siteId, proof)
      } else {
        if (!values.evidence) {
          form.setError('evidence', {
            message: 'Enter the payment provider’s evidence.',
          })
          return false
        }
        const proof = await verification.authorize(siteId, 'refund_resolve', {
          user_id: action.refund.user_id,
          reference: action.refund.reference,
          paid: action.paid,
          evidence: values.evidence,
        })
        if (!proof) return false
        await subsites.resolveRefund(siteId, proof)
      }
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      close()
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  let title: string
  let description: string
  if (action.kind === 'clear') {
    title = t('Record settlement')
    description = t(
      'Use the net amount and settlement time from the payment provider.'
    )
  } else if (action.kind === 'reserve') {
    title = t('Reserve refund')
    description = t(
      'Reserve the indicated quota and add the refund to the queue.'
    )
  } else if (action.kind === 'start') {
    title = t('Start refund')
    description = t(
      'After confirming this step, verify the original payment order and send the refund through its payment provider.'
    )
  } else if (action.paid) {
    title = t('Record refund payment')
    description = t(
      'Record the provider’s receipt after verifying that the refund was paid.'
    )
  } else {
    title = t('Confirm refund failure')
    description = t(
      'Release the held quota after the payment provider confirms that the refund was not paid.'
    )
  }
  return (
    <>
      <Dialog
        open={!verification.isActive}
        onOpenChange={(open) => {
          if (!open && !save.isPending) close()
        }}
        title={title}
        description={description}
      >
        <p className='text-muted-foreground mb-3 text-sm break-all'>
          {'refund' in action ? action.refund.reference : action.order.order_no}
        </p>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
            <fieldset disabled={save.isPending} className='grid gap-3'>
              {action.kind === 'clear' && (
                <>
                  <TextField
                    control={form.control}
                    name='net_units'
                    label={t('Net settlement (millionths of USD)')}
                    type='number'
                    required
                  />
                  <TextField
                    control={form.control}
                    name='cleared_at'
                    label={t('Cleared at')}
                    type='datetime-local'
                    required
                  />
                </>
              )}
              {action.kind === 'reserve' && (
                <TextField
                  control={form.control}
                  name='quota'
                  label={t('Refund quota units')}
                  type='number'
                  required
                />
              )}
              {action.kind === 'resolve' && (
                <TextField
                  control={form.control}
                  name='evidence'
                  label={t('Payment evidence')}
                  required
                />
              )}
              <div className='flex justify-end gap-2'>
                <Button type='button' variant='outline' onClick={close}>
                  {t('Cancel')}
                </Button>
                <Button
                  type='submit'
                  variant={
                    action.kind === 'resolve' && !action.paid
                      ? 'destructive'
                      : 'default'
                  }
                >
                  {title}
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
