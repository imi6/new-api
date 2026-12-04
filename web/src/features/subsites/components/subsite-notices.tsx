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

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatTimestamp } from '@/lib/format'

import { subsiteKeys, subsites } from '../api'
import { SubsiteTable } from './subsite-table'

export function SubsiteNoticePanel(
  props: { userId: number } | { siteId: number }
) {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 10 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const notices = useQuery({
    queryKey:
      'siteId' in props
        ? subsiteKeys.adminNotices(props.siteId, params)
        : subsiteKeys.notices(props.userId, params),
    queryFn: ({ signal }) =>
      subsites.notices(
        params,
        signal,
        'siteId' in props ? props.siteId : undefined
      ),
    placeholderData: 'siteId' in props ? undefined : keepPreviousData,
    refetchOnWindowFocus: true,
    meta: { errorToast: false, errorRedirect: false },
  })
  if (
    'userId' in props &&
    (notices.isPending || (notices.isSuccess && !notices.data.total))
  ) {
    return null
  }

  const actions: Record<string, string> = {
    application_approved: t('Subsite application approved'),
    application_rejected: t('Subsite application rejected'),
    application_closed: t('Subsite application closed'),
    domain_recheck_failed: t('Domain recheck failed'),
    domain_recheck_disabled: t('Domain disabled after recheck'),
    domain_primary: t('Primary domain updated'),
    site_closed: t('Subsite closed'),
    site_delete: t('Subsite deleted'),
    opening_revoke: t('Subsite opening revoked'),
    quote_disabled: t('Group pricing disabled'),
    owner_transferred_out: t('Subsite transferred to another owner'),
    owner_transferred_in: t('You are now the subsite owner'),
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite notifications')}</CardTitle>
      </CardHeader>
      <CardContent>
        {notices.isPending && <LoadingState />}
        {notices.isError && (
          <ErrorState onRetry={() => void notices.refetch()} />
        )}
        {notices.isSuccess && (
          <SubsiteTable
            page={notices.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={notices.isFetching}
            columns={[
              {
                id: 'action',
                header: t('Notification'),
                cell: (row) => actions[row.action] ?? t('Subsite update'),
              },
              {
                id: 'site',
                header: t('Subsite'),
                cell: (row) => (row.site_id > 0 ? `#${row.site_id}` : '—'),
              },
              {
                id: 'subject',
                header: t('Subject ID'),
                cell: (row) =>
                  row.subject_id > 0 ? `#${row.subject_id}` : '—',
              },
              {
                id: 'time',
                header: t('Time'),
                cell: (row) => formatTimestamp(row.created_at),
              },
            ]}
          />
        )}
      </CardContent>
    </Card>
  )
}
