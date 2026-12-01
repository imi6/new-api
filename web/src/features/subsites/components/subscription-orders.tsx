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
import { formatNumber } from '@/lib/format'

import {
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteSubscriptionOrder,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

export function SubsiteSubscriptionOrdersPanel({ site }: { site: Subsite }) {
  const { t, i18n } = useTranslation()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [order, setOrder] = useState<SubsiteSubscriptionOrder | null>(null)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const query = useQuery({
    queryKey: subsiteKeys.adminSubscriptionOrders(site.id, params),
    queryFn: ({ signal }) =>
      subsites.adminSubscriptionOrders(site.id, params, signal),
    placeholderData: keepPreviousData,
  })
  const refundStatuses = {
    review: t('Pending review'),
    processing: t('Processing refund'),
    refunded: t('Refunded'),
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subscription orders')}</CardTitle>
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
                id: 'number',
                header: t('Order No.'),
                cell: (row) => row.trade_no,
              },
              { id: 'user', header: t('User ID'), cell: (row) => row.user_id },
              { id: 'plan', header: t('Plan ID'), cell: (row) => row.plan_id },
              {
                id: 'paid',
                header: t('Amount paid'),
                cell: (row) =>
                  `${formatNumber(row.paid_minor / 100, locale)} CNY`,
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) =>
                  row.status === 'success' ? (
                    t('Paid')
                  ) : (
                    <SubsiteStatusBadge status={row.status} />
                  ),
              },
              {
                id: 'refund',
                header: t('Refund status'),
                cell: (row) =>
                  row.closure_refund ? refundStatuses[row.closure_refund] : '—',
              },
              {
                id: 'total',
                header: t('Refund amount'),
                cell: (row) =>
                  row.closure_refund_minor > 0
                    ? `${formatNumber(row.closure_refund_minor / 100, locale)} CNY`
                    : '—',
              },
              {
                id: 'actions',
                header: t('Actions'),
                cell: (row) =>
                  site.status === 'closed' &&
                  (row.closure_refund === 'review' ||
                    row.closure_refund === 'processing') && (
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={query.isPlaceholderData}
                      onClick={() => setOrder(row)}
                    >
                      {row.closure_refund === 'review'
                        ? t('Start subscription refund')
                        : t('Record refund payment')}
                    </Button>
                  ),
              },
            ]}
          />
        )}
      </CardContent>
      {order && (
        <SubscriptionRefundDialog
          siteId={site.id}
          order={order}
          close={() => setOrder(null)}
        />
      )}
    </Card>
  )
}

const schema = z.object({
  paid_minor: z.number().int().positive().max(Number.MAX_SAFE_INTEGER),
  evidence: z.string().trim().max(191),
})

function SubscriptionRefundDialog({
  siteId,
  order,
  close,
}: {
  siteId: number
  order: SubsiteSubscriptionOrder
  close: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const start = order.closure_refund === 'review'
  const form = useForm({
    resolver: zodResolver(schema),
    defaultValues: {
      paid_minor: start ? order.paid_minor : order.closure_refund_minor,
      evidence: '',
    },
  })
  const refund = useMutation({
    mutationFn: async (input: z.infer<typeof schema>) => {
      if (start && input.paid_minor > order.paid_minor) {
        form.setError('paid_minor', {
          message: 'The refund cannot exceed the original payment.',
        })
        return false
      }
      if (!start && !input.evidence) {
        form.setError('evidence', { message: 'Required' })
        return false
      }
      const body = start
        ? { paid_minor: input.paid_minor }
        : { paid_minor: order.closure_refund_minor, evidence: input.evidence }
      const action = start ? 'subscription_refund_start' : 'subscription_refund'
      const proof = await verification.authorize(
        siteId,
        `${action}/${order.id}`,
        body
      )
      if (!proof) return false
      await subsites.refundSubscription(siteId, order.id, start, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      close()
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const title = start
    ? t('Start subscription refund')
    : t('Record refund payment')
  return (
    <>
      <Dialog
        open={!verification.isActive}
        title={title}
        onOpenChange={(open) => {
          if (!open && !refund.isPending) close()
        }}
      >
        <p className='text-muted-foreground mb-3 text-sm break-all'>
          {order.trade_no}
        </p>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => refund.mutate(input))}>
            <fieldset className='grid gap-4' disabled={refund.isPending}>
              <TextField
                control={form.control}
                name='paid_minor'
                label={t('Refund amount (CNY cents)')}
                type='number'
                disabled={!start}
              />
              {!start && (
                <TextField
                  control={form.control}
                  name='evidence'
                  label={t('Payment evidence')}
                  required
                />
              )}
              <div>
                <Button type='submit'>{title}</Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
