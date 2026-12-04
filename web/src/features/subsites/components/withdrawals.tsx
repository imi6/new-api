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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatUAmount } from '@/features/affiliate-cash/lib/amount'
import type {
  AffiliateCashConfig,
  AffiliateWithdrawal,
} from '@/features/affiliate-cash/types'
import {
  withdrawalActions,
  type AffiliateWithdrawalActionName,
} from '@/features/affiliate-rewards/cash-types'
import { WithdrawalActionDialog } from '@/features/affiliate-rewards/components/withdrawal-action-dialog'
import { WithdrawalStatus } from '@/features/affiliate-rewards/components/withdrawal-status'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { AffiliateWithdrawalCard } from '@/features/referral/components/affiliate-withdrawal-card'
import { formatTimestamp } from '@/lib/format'

import { subsiteKeys, subsites, type Subsite } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'

export function SubsiteWithdrawals({
  site,
  admin,
}: {
  site: Subsite
  admin: boolean
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [chosen, setChosen] = useState<{
    row: AffiliateWithdrawal
    action: AffiliateWithdrawalActionName
  } | null>(null)
  const [cancelling, setCancelling] = useState<{
    row: AffiliateWithdrawal
    reference: string
  } | null>(null)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const config = useQuery({
    queryKey: subsiteKeys.withdrawalConfig(site.id, admin),
    queryFn: ({ signal }) => subsites.withdrawalConfig(site.id, signal, admin),
  })
  const list = useQuery({
    queryKey: subsiteKeys.withdrawals(site.id, admin, params),
    queryFn: ({ signal }) =>
      subsites.withdrawals(site.id, admin, params, signal),
    placeholderData: keepPreviousData,
  })
  async function refresh() {
    await client.invalidateQueries({ queryKey: subsiteKeys.all })
  }
  const cancel = useMutation({
    mutationFn: async ({ row, reference }: NonNullable<typeof cancelling>) => {
      const proof = await verification.authorize(
        site.id,
        `withdrawal_action/${row.id}`,
        {
          action: 'cancel',
          expected_version: row.version,
          request_id: reference,
        }
      )
      if (!proof) return false
      await subsites.actOnWithdrawal(site.id, row.id, false, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setCancelling(null)
      await refresh()
      toast.success(t('Operation successful'))
    },
  })
  const labels = {
    approve: t('Approve'),
    reject: t('Reject'),
    start: t('Mark as paying'),
    complete: t('Complete payout'),
    fail_release: t('Confirm failure and release'),
    fail_retry: t('Confirm failure and retry'),
    correct: t('Add correction'),
  }
  return (
    <div className='grid gap-4'>
      {config.isPending && <LoadingState />}
      {config.isError && <ErrorState onRetry={() => void config.refetch()} />}
      {config.isSuccess && admin && <WithdrawalRules config={config.data} />}
      {config.isSuccess && !admin && (
        <AffiliateWithdrawalCard
          summary={{
            config: config.data,
            can_withdraw: config.data.withdrawal_enabled,
            withdrawal_reason: '',
          }}
          previewWithdrawal={(input) => subsites.previewWithdrawal(site.id, input)}
          submitWithdrawal={async (input) => {
            const proof = await verification.authorize(site.id, 'withdrawal_create', input)
            if (!proof) return false
            await subsites.createWithdrawal(site.id, proof)
            return true
          }}
          verificationActive={verification.isActive}
          onChanged={refresh}
        />
      )}
      <Card>
        <CardHeader>
          <CardTitle>{t('Withdrawals')}</CardTitle>
        </CardHeader>
        <CardContent>
          {list.isPending && <LoadingState />}
          {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
          {list.isSuccess && (
            <SubsiteTable
              page={list.data}
              pagination={pagination}
              onPaginationChange={setPagination}
              busy={list.isFetching}
              columns={[
                { id: 'id', header: t('ID'), cell: (row) => row.id },
                {
                  id: 'amount',
                  header: t('Requested amount'),
                  cell: (row) => formatUAmount(row.amount),
                },
                {
                  id: 'fee',
                  header: t('Withdrawal fee'),
                  cell: (row) => formatUAmount(row.fee),
                },
                {
                  id: 'net',
                  header: t('Expected payout'),
                  cell: (row) => formatUAmount(row.net_amount),
                },
                {
                  id: 'status',
                  header: t('Status'),
                  cell: (row) => <WithdrawalStatus status={row.status} />,
                },
                {
                  id: 'network',
                  header: t('Network'),
                  cell: (row) => row.network,
                },
                {
                  id: 'address',
                  header: t('Receiving address'),
                  cell: (row) => row.address,
                },
                {
                  id: 'transaction',
                  header: t('Transaction ID'),
                  cell: (row) => row.transaction_id || '—',
                },
                {
                  id: 'time',
                  header: t('Time'),
                  cell: (row) => formatTimestamp(row.created_at),
                },
                {
                  id: 'actions',
                  header: t('Actions'),
                  cell: (row) => (
                    <div className='flex flex-wrap gap-1'>
                      {admin &&
                        withdrawalActions(row.status).map((action) => (
                          <Button
                            key={action}
                            size='sm'
                            variant='outline'
                            disabled={list.isPlaceholderData}
                            onClick={() => setChosen({ row, action })}
                          >
                            {labels[action]}
                          </Button>
                        ))}
                      {!admin && row.status === 'pending' && (
                        <Button
                          size='sm'
                          variant='outline'
                          disabled={list.isPlaceholderData}
                          onClick={() =>
                            setCancelling({
                              row,
                              reference: crypto.randomUUID(),
                            })
                          }
                        >
                          {t('Cancel withdrawal')}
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
      {chosen && (
        <WithdrawalActionDialog
          key={`${chosen.row.id}-${chosen.action}`}
          withdrawal={chosen.row}
          action={chosen.action}
          label={labels[chosen.action]}
          submitAction={async (body) => {
            const proof = await verification.authorize(
              site.id,
              `withdrawal_review/${chosen.row.id}`,
              body
            )
            if (!proof) return false
            await subsites.actOnWithdrawal(site.id, chosen.row.id, true, proof)
            await refresh()
            return true
          }}
          verificationActive={verification.isActive}
          onClose={() => setChosen(null)}
        />
      )}
      <ConfirmDialog
        open={cancelling !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !cancel.isPending) setCancelling(null)
        }}
        title={t('Cancel withdrawal')}
        desc={t('Cancellation returns the full frozen amount.')}
        destructive
        isLoading={cancel.isPending}
        handleConfirm={() => {
          if (cancelling) cancel.mutate(cancelling)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}

function WithdrawalRules({ config }: { config: AffiliateCashConfig }) {
  const { t } = useTranslation()
  const feeModes = {
    '': '—',
    fixed: t('Fixed fee'),
    percent: t('Percentage fee'),
    both: t('Fixed fee plus percentage'),
  }
  const minimumBases = {
    '': '—',
    requested: t('Requested amount'),
    net: t('Net payout amount'),
  }
  const feePolicies = {
    '': '—',
    refund: t('Refund the full reserved amount'),
    retain: t('Retain the quoted fee'),
  }
  const networks = config.networks.filter((network) => network.enabled)
  const rows = [
    [t('Minimum withdrawal'), formatUAmount(config.minimum_withdrawal)],
    [t('Minimum withdrawal basis'), minimumBases[config.minimum_basis]],
    [t('Withdrawal fee mode'), feeModes[config.fee_mode]],
    [t('Receiving network'), networks.map((network) => network.name).join(', ') || '—'],
    [t('Fee policy for user cancellation'), feePolicies[config.cancel_fee_policy]],
    [t('Fee policy after confirmed payment failure'), feePolicies[config.failed_fee_policy]],
  ]
  if (config.fee_mode === 'fixed' || config.fee_mode === 'both') {
    rows.push([t('Fixed fee'), formatUAmount(config.fee_fixed)])
  }
  if (config.fee_mode === 'percent' || config.fee_mode === 'both') {
    rows.push([t('Percentage fee'), `${config.fee_percent}%`])
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Allow commission withdrawals')}</CardTitle>
      </CardHeader>
      <CardContent>
        <dl className='grid gap-3 text-sm sm:grid-cols-2'>
          <div>
            <dt className='text-muted-foreground'>{t('Status')}</dt>
            <dd>
              {config.withdrawal_enabled && networks.length > 0
                ? t('Enabled')
                : t('Disabled')}
            </dd>
          </div>
          {rows.map(([label, value]) => (
            <div key={label}>
              <dt className='text-muted-foreground'>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  )
}
