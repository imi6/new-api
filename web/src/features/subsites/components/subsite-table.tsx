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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  DataTablePagination,
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'

import type { SubsitePage } from '../api'

export function SubsiteTable<T extends { id: number }>(props: {
  page: SubsitePage<T>
  columns: StaticDataTableColumn<T>[]
  pagination: PaginationState
  onPaginationChange: OnChangeFn<PaginationState>
  busy: boolean
  emptyContent?: ReactNode
}) {
  const { t } = useTranslation()
  const table = useReactTable({
    data: props.page.items,
    columns: [],
    manualPagination: true,
    rowCount: props.page.total,
    state: { pagination: props.pagination },
    onPaginationChange: props.onPaginationChange,
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <div className='grid gap-4' aria-busy={props.busy}>
      <StaticDataTable
        data={props.page.items}
        getRowKey={(row) => row.id}
        columns={props.columns}
        emptyContent={props.emptyContent ?? t('No results found')}
      />
      {(props.emptyContent === undefined ||
        props.page.total > 0 ||
        props.pagination.pageIndex > 0) && <DataTablePagination table={table} />}
    </div>
  )
}
