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
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { formatUAmount } from '@/features/affiliate-cash/lib/amount'
import { WithdrawalStatus } from '@/features/affiliate-rewards/components/withdrawal-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { formatTimestampToDate } from '@/lib/format'

import { subsiteKeys, subsites } from '../api'

export function SubsiteWithdrawalDetailDialog(props: {
  siteId: number
  withdrawalId: number
  admin: boolean
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const actionLabels: Record<string, string> = {
    approve: t('Approve'),
    reject: t('Reject'),
    start: t('Mark as paying'),
    complete: t('Complete payout'),
    fail_release: t('Confirm failure and release'),
    fail_retry: t('Confirm failure and retry'),
    correct: t('Add correction'),
    cancel: t('Cancel withdrawal'),
  }
  const query = useQuery({
    queryKey: subsiteKeys.withdrawalDetail(
      props.siteId,
      props.withdrawalId,
      props.admin
    ),
    queryFn: ({ signal }) =>
      subsites.withdrawalDetail(
        props.siteId,
        props.withdrawalId,
        props.admin,
        signal
      ),
  })
  const order = query.data?.withdrawal

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={t('Withdrawal details')}
      contentClassName='sm:max-w-3xl'
    >
      {query.isPending && <LoadingState />}
      {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
      {order && (
        <div className='space-y-5'>
          <WithdrawalStatus status={order.status} />
          <dl className='grid gap-3 rounded-lg border p-4 sm:grid-cols-3'>
            <div>
              <dt className='text-muted-foreground text-xs'>
                {t('Requested amount')}
              </dt>
              <dd className='font-semibold'>{formatUAmount(order.amount)}</dd>
            </div>
            {order.commission_debit_units !== undefined && (
              <div>
                <dt className='text-muted-foreground text-xs'>
                  {t('Commission used')}
                </dt>
                <dd className='font-semibold'>
                  {formatBillingCurrencyFromUSD(
                    order.commission_debit_units / 1_000_000,
                    { locale, digitsLarge: 6, digitsSmall: 6 }
                  )}
                </dd>
              </div>
            )}
            <div>
              <dt className='text-muted-foreground text-xs'>{t('Quoted fee')}</dt>
              <dd>{formatUAmount(order.fee)}</dd>
            </div>
            <div>
              <dt className='text-muted-foreground text-xs'>
                {t('Expected payout')}
              </dt>
              <dd className='font-semibold'>{formatUAmount(order.net_amount)}</dd>
            </div>
            <div>
              <dt className='text-muted-foreground text-xs'>{t('Actual payout')}</dt>
              <dd>{formatUAmount(order.actual_amount)}</dd>
            </div>
            <div>
              <dt className='text-muted-foreground text-xs'>{t('User ID')}</dt>
              <dd>{order.user_id}</dd>
            </div>
            <div>
              <dt className='text-muted-foreground text-xs'>{t('Network')}</dt>
              <dd>{order.network}</dd>
            </div>
            <div>
              <dt className='text-muted-foreground text-xs'>{t('Time')}</dt>
              <dd>{formatTimestampToDate(order.created_at)}</dd>
            </div>
            <div className='sm:col-span-3'>
              <dt className='text-muted-foreground text-xs'>
                {t('Recipient address')}
              </dt>
              <dd className='flex items-center gap-2'>
                <span className='break-all'>{order.address}</span>
                <CopyButton value={order.address} />
              </dd>
            </div>
            {order.transaction_id && (
              <div className='sm:col-span-3'>
                <dt className='text-muted-foreground text-xs'>
                  {t('Transaction hash')}
                </dt>
                <dd className='flex items-center gap-2'>
                  <span className='break-all'>{order.transaction_id}</span>
                  <CopyButton value={order.transaction_id} />
                </dd>
              </div>
            )}
          </dl>
          <section className='space-y-2'>
            <h3 className='text-sm font-semibold'>{t('Payment attempts')}</h3>
            {query.data?.attempts.length === 0 && (
              <p className='text-muted-foreground text-sm'>
                {t('No payment attempts yet')}
              </p>
            )}
            {query.data?.attempts.map((event) => (
              <div
                key={event.id}
                className='space-y-2 rounded-lg border p-3 text-sm'
              >
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <p>
                    {formatTimestampToDate(event.created_at)} ·{' '}
                    {actionLabels[event.action] ?? event.action} ·{' '}
                    {t('Operator ID')}: {event.operator_id}
                  </p>
                  <WithdrawalStatus status={event.status} />
                </div>
                {event.actual_amount && (
                  <p>
                    {t('Actual payout')}: {formatUAmount(event.actual_amount)}
                  </p>
                )}
                {event.network && (
                  <p>
                    {t('Network')}: {event.network}
                  </p>
                )}
                {event.address && (
                  <p className='break-all'>
                    {t('Recipient address')}: {event.address}
                  </p>
                )}
                {event.transaction_id && (
                  <p className='flex items-center gap-2'>
                    {t('Transaction hash')}:
                    <span className='break-all'>{event.transaction_id}</span>
                    <CopyButton value={event.transaction_id} />
                  </p>
                )}
                {event.reason && (
                  <p className='break-words whitespace-pre-wrap'>{event.reason}</p>
                )}
              </div>
            ))}
          </section>
          <section className='space-y-2'>
            <h3 className='text-sm font-semibold'>{t('Corrections')}</h3>
            {query.data?.corrections.length === 0 && (
              <p className='text-muted-foreground text-sm'>{t('No corrections')}</p>
            )}
            {query.data?.corrections.map((event) => (
              <div key={event.id} className='rounded-lg border p-3 text-sm'>
                <p>
                  {formatTimestampToDate(event.created_at)} · {t('Operator ID')}:{' '}
                  {event.operator_id}
                </p>
                <p className='mt-1 break-words whitespace-pre-wrap'>
                  {event.reason}
                </p>
              </div>
            ))}
          </section>
        </div>
      )}
    </Dialog>
  )
}
