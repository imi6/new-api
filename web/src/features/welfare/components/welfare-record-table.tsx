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
  getCoreRowModel,
  useReactTable,
  type OnChangeFn,
  type PaginationState,
} from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import {
  DataTablePagination,
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'

import type {
  WelfareRecordsPage,
  WelfareRedemptionStatus,
} from '../records-api'

export function WelfareRecordTable<T extends { id: number }>(props: {
  columns: StaticDataTableColumn<T>[]
  page: WelfareRecordsPage<T>
  pagination: PaginationState
  onPaginationChange: OnChangeFn<PaginationState>
  busy: boolean
  emptyTitle: string
  label: string
}) {
  const table = useReactTable({
    columns: [],
    data: props.page.items,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    rowCount: props.page.total,
    state: { pagination: props.pagination },
    onPaginationChange: props.onPaginationChange,
  })
  return (
    <div aria-busy={props.busy} className='grid min-w-0 gap-3'>
      <StaticDataTable
        columns={props.columns}
        data={props.page.items}
        getRowKey={(row) => row.id}
        tableProps={{ 'aria-label': props.label }}
        emptyContent={
          <EmptyState className='min-h-32' title={props.emptyTitle} />
        }
      />
      {(props.page.total > props.pagination.pageSize ||
        props.pagination.pageIndex > 0) && (
        <DataTablePagination table={table} compact />
      )}
    </div>
  )
}

export function WelfarePrizeStatus(props: { status: WelfareRedemptionStatus }) {
  const { t } = useTranslation()
  switch (props.status) {
    case 'available':
      return <Badge variant='outline'>{t('Pending redemption')}</Badge>
    case 'redeemed':
      return <Badge variant='secondary'>{t('Redeemed')}</Badge>
    case 'external':
      return <Badge variant='outline'>{t('External code')}</Badge>
    case 'unavailable':
      return <Badge variant='outline'>{t('Unavailable')}</Badge>
    default:
      return <>—</>
  }
}
