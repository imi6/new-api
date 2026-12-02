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
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { subsites, type SubsiteReferralRecord } from '@/features/subsites/api'
import { SubsiteTable } from '@/features/subsites/components/subsite-table'
import { formatQuota, formatTimestamp } from '@/lib/format'

export function SubsiteReferralRecords(props: {
  siteId: number
  userId: number
}) {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const records = useQuery({
    queryKey: [
      'subsites',
      'my-referral-records',
      props.siteId,
      props.userId,
      params,
    ],
    queryFn: ({ signal }) => subsites.myReferralRecords(params, signal),
    placeholderData: keepPreviousData,
  })
  const labels: Record<SubsiteReferralRecord['status'], string> = {
    pending: t('Pending settlement'),
    frozen: t('Frozen by payment disputes'),
    credited: t('Rebate granted to wallet'),
    ungranted: t('No rebate granted'),
    partially_reversed: t('Partially reversed'),
    reversed: t('Fully reversed'),
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Rebate ledger')}</CardTitle>
      </CardHeader>
      <CardContent>
        {records.isPending && <LoadingState />}
        {records.isError && (
          <ErrorState onRetry={() => void records.refetch()} />
        )}
        {records.isSuccess && records.data.total === 0 && (
          <EmptyState title={t('No records')} />
        )}
        {records.isSuccess && records.data.total > 0 && (
          <SubsiteTable
            page={records.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={records.isFetching}
            columns={[
              { id: 'id', header: t('ID'), cell: (row) => row.id },
              {
                id: 'date',
                header: t('Business date'),
                cell: (row) => row.business_date,
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) => (
                  <Badge variant='outline'>
                    {labels[row.status] ?? t('Unknown')}
                  </Badge>
                ),
              },
              {
                id: 'estimate',
                header: t('Estimated rebate'),
                cell: (row) => formatQuota(row.proposed_quota),
              },
              {
                id: 'credited',
                header: t('Net credited'),
                cell: (row) => formatQuota(row.credited_quota),
              },
              {
                id: 'reversed',
                header: t('Rebate reversal'),
                cell: (row) => formatQuota(row.reversed_quota),
              },
              {
                id: 'finished',
                header: t('Cleared at'),
                cell: (row) =>
                  row.finished_at ? formatTimestamp(row.finished_at) : '—',
              },
            ]}
          />
        )}
      </CardContent>
    </Card>
  )
}
