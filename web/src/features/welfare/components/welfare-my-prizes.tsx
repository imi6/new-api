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
import { Gift, LoaderCircle } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import type { StaticDataTableColumn } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getSelf } from '@/lib/api'
import { formatQuota, formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { getServerErrorMessage } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { WELFARE_WHEEL_QUERY_KEY } from '../api'
import {
  getWelfarePrizes,
  redeemWelfarePrize,
  WELFARE_DRAW_LEDGER_QUERY_KEY,
  WELFARE_PRIZES_QUERY_KEY,
  type WelfarePrizeRecord,
  type WelfareRecordsPage,
} from '../records-api'
import { DrawChanceLabel } from './draw-chance-label'
import { WelfarePrizeStatus, WelfareRecordTable } from './welfare-record-table'

export function WelfareMyPrizes() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 10 })
  const prizes = useQuery({
    queryKey: [...WELFARE_PRIZES_QUERY_KEY, userId, pagination],
    queryFn: ({ signal }) =>
      getWelfarePrizes(pagination.pageIndex + 1, pagination.pageSize, signal),
    enabled: userId != null,
    meta: { errorToast: false },
  })
  const redemption = useMutation({
    mutationFn: (input: { prizeId: number; userId: number }) =>
      redeemWelfarePrize(input.prizeId),
    retry: false,
    meta: { errorToast: false },
    onSuccess: async (result, input) => {
      const prizeKey = [...WELFARE_PRIZES_QUERY_KEY, input.userId]
      client.setQueriesData<WelfareRecordsPage<WelfarePrizeRecord>>(
        { queryKey: prizeKey },
        (page) =>
          page && {
            ...page,
            items: page.items.map((item) =>
              item.id === input.prizeId
                ? {
                    ...item,
                    redemption_status: 'redeemed',
                    redemption_code: '',
                  }
                : item
            ),
          }
      )
      toast.success(
        result.quota > 0
          ? t('Bonus code redeemed for {{quota}}', {
              quota: formatQuota(result.quota),
            })
          : t('Redeemed')
      )
      await Promise.allSettled([
        client.invalidateQueries({ queryKey: prizeKey }),
        client.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY }),
        client.invalidateQueries({ queryKey: WELFARE_DRAW_LEDGER_QUERY_KEY }),
        getSelf().then((response) => {
          const session = useAuthStore.getState().auth
          const updated = response?.data
          if (
            response?.success &&
            updated?.id === input.userId &&
            typeof updated.quota === 'number' &&
            Number.isFinite(updated.quota) &&
            session.user?.id === input.userId
          ) {
            session.setUser({ ...session.user, quota: updated.quota })
          }
        }),
      ])
    },
    onError: (error, input) => {
      handleServerError(error, t('Redemption failed'))
      void client.invalidateQueries({
        queryKey: [...WELFARE_PRIZES_QUERY_KEY, input.userId],
      })
    },
  })

  if (userId == null) return null

  const columns: StaticDataTableColumn<WelfarePrizeRecord>[] = [
    {
      id: 'prize',
      header: t('Prize name'),
      cell: (row) => (
        <div className='grid gap-1'>
          <span className='font-medium break-words'>{row.prize_name}</span>
          {row.prize_quota > 0 && (
            <span className='text-muted-foreground text-xs'>
              {formatQuota(row.prize_quota)}
            </span>
          )}
        </div>
      ),
    },
    {
      id: 'time',
      header: t('Time'),
      cell: (row) => (
        <div className='grid gap-1'>
          <span>{formatTimestampToDate(row.created_at)}</span>
          <span className='text-muted-foreground text-xs'>
            <DrawChanceLabel type={row.draw_type} />
          </span>
        </div>
      ),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (row) => <WelfarePrizeStatus status={row.redemption_status} />,
    },
    {
      id: 'actions',
      header: t('Actions'),
      cell: (row) => {
        if (row.redemption_status === 'available') {
          return (
            <Button
              size='sm'
              variant='outline'
              disabled={redemption.isPending}
              onClick={() => redemption.mutate({ prizeId: row.id, userId })}
            >
              {redemption.isPending &&
                redemption.variables?.prizeId === row.id && (
                  <LoaderCircle
                    className='motion-safe:animate-spin'
                    aria-hidden='true'
                  />
                )}
              {t('Redeem')}
            </Button>
          )
        }
        if (row.redemption_status === 'external' && row.redemption_code) {
          return (
            <div className='grid gap-1'>
              <div className='flex min-w-0 flex-wrap items-center gap-2'>
                <code
                  className='max-w-64 text-xs break-all select-all'
                  dir='auto'
                >
                  {row.redemption_code}
                </code>
                <CopyButton
                  value={row.redemption_code}
                  size='sm'
                  variant='outline'
                  aria-label={t('Copy redemption code')}
                />
              </div>
              <p className='text-muted-foreground max-w-64 text-xs'>
                {t('Redeem this code with the prize provider.')}
              </p>
            </div>
          )
        }
        return '—'
      },
    },
  ]

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2'>
          <Gift className='text-muted-foreground size-4' aria-hidden='true' />
          {t('My prizes')}
        </CardTitle>
      </CardHeader>
      <CardContent>
        {prizes.isPending && <LoadingState className='min-h-32' />}
        {prizes.isError && (
          <ErrorState
            className='min-h-32'
            description={getServerErrorMessage(prizes.error)}
            onRetry={() => void prizes.refetch()}
          />
        )}
        {!prizes.isError && prizes.data && (
          <WelfareRecordTable
            columns={columns}
            page={prizes.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={prizes.isFetching}
            emptyTitle={t('No prizes yet')}
            label={t('My prizes')}
          />
        )}
      </CardContent>
    </Card>
  )
}
