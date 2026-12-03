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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { formatTimestamp } from '@/lib/format'

import { subsiteKeys, subsites } from '../api'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteTable } from './subsite-table'

export function AdminSubsiteUsers(props: { siteId: number }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [keyword, setKeyword] = useState('')
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    keyword,
  }
  const users = useQuery({
    queryKey: subsiteKeys.adminUsers(props.siteId, params),
    queryFn: ({ signal }) => subsites.adminUsers(props.siteId, params, signal),
  })
  const searchLabel = t('Search by exact user ID or username')
  return (
    <Card>
      <CardContent className='grid gap-4'>
        <form
          className='flex max-w-md gap-2'
          onSubmit={(event) => {
            event.preventDefault()
            setKeyword(search.trim())
            setPagination((current) => ({ ...current, pageIndex: 0 }))
          }}
        >
          <Input
            type='search'
            aria-label={searchLabel}
            placeholder={searchLabel}
            value={search}
            onChange={(event) => setSearch(event.currentTarget.value)}
          />
          <Button type='submit' variant='outline'>
            {t('Search')}
          </Button>
        </form>
        {users.isPending && <LoadingState />}
        {users.isError && <ErrorState onRetry={() => void users.refetch()} />}
        {users.isSuccess && (
          <SubsiteTable
            page={users.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={users.isFetching}
            emptyContent={t('No Users Found')}
            columns={[
              { id: 'id', header: t('User ID'), cell: (row) => row.id },
              {
                id: 'username',
                header: t('Username'),
                cell: (row) => row.username,
              },
              {
                id: 'display_name',
                header: t('Display name'),
                cell: (row) => row.display_name || '—',
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) => (
                  <SubsiteStatusBadge
                    status={row.status === 1 ? 'active' : 'disabled'}
                  />
                ),
              },
              {
                id: 'created_at',
                header: t('Registration time'),
                cell: (row) =>
                  row.created_at ? formatTimestamp(row.created_at) : '—',
              },
            ]}
          />
        )}
      </CardContent>
    </Card>
  )
}
