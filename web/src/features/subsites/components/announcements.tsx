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
import { BulletinDialog } from '@/features/bulletins/components/bulletin-dialog'
import { BulletinFormDialog } from '@/features/bulletins/components/bulletin-form-dialog'
import {
  BULLETIN_NOTIFY_LABEL_KEYS,
  BULLETIN_STATUS_LABEL_KEYS,
} from '@/features/bulletins/components/labels'
import type { ManagedBulletin } from '@/features/bulletins/types'
import { formatTimestamp } from '@/lib/format'

import { subsiteKeys, subsites } from '../api'
import { SubsiteTable } from './subsite-table'

export function SubsiteAnnouncements({
  siteId,
  readOnly: siteReadOnly,
  admin = false,
}: {
  siteId: number
  readOnly: boolean
  admin?: boolean
}) {
  const { t } = useTranslation()
  const readOnly = siteReadOnly || admin
  const client = useQueryClient()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [editing, setEditing] = useState<{
    item: ManagedBulletin | null
  } | null>(null)
  const [deleting, setDeleting] = useState<ManagedBulletin | null>(null)
  const [viewing, setViewing] = useState<ManagedBulletin | null>(null)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const list = useQuery({
    queryKey: subsiteKeys.announcements(siteId, params, admin),
    queryFn: ({ signal }) =>
      subsites.announcements(siteId, params, signal, admin),
    placeholderData: admin ? undefined : keepPreviousData,
  })
  const remove = useMutation({
    mutationFn: (id: number) => subsites.removeAnnouncement(siteId, id),
    onSuccess: async () => {
      if (list.data?.items.length === 1 && pagination.pageIndex > 0) {
        setPagination((page) => ({ ...page, pageIndex: page.pageIndex - 1 }))
      }
      setDeleting(null)
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Deleted successfully'))
    },
  })
  return (
    <Card>
      <CardHeader className='flex flex-row items-center justify-between gap-3'>
        <CardTitle>{t('Announcements')}</CardTitle>
        {!readOnly && (
          <Button size='sm' onClick={() => setEditing({ item: null })}>
            {t('New announcement')}
          </Button>
        )}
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
              { id: 'title', header: t('Title'), cell: (row) => row.title },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) => t(BULLETIN_STATUS_LABEL_KEYS[row.status]),
              },
              {
                id: 'notification',
                header: t('Notification'),
                cell: (row) => t(BULLETIN_NOTIFY_LABEL_KEYS[row.notify_mode]),
              },
              {
                id: 'time',
                header: t('Time'),
                cell: (row) => formatTimestamp(row.updated_at),
              },
              {
                id: 'actions',
                header: t('Actions'),
                cell: (row) =>
                  readOnly ? (
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={list.isPlaceholderData}
                      onClick={() => setViewing(row)}
                    >
                      {t('View')}
                    </Button>
                  ) : (
                    <div className='flex flex-wrap gap-1'>
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={list.isPlaceholderData}
                        onClick={() => setEditing({ item: row })}
                      >
                        {t('Edit')}
                      </Button>
                      <Button
                        size='sm'
                        variant='ghost'
                        disabled={list.isPlaceholderData}
                        onClick={() => setDeleting(row)}
                      >
                        {t('Delete')}
                      </Button>
                    </div>
                  ),
              },
            ]}
          />
        )}
      </CardContent>
      {viewing && (
        <BulletinDialog
          open
          item={{
            title: viewing.title,
            content: viewing.content,
            shownAt: viewing.published_at,
          }}
          onDismiss={() => setViewing(null)}
          onConfirm={() => setViewing(null)}
          confirmLabel={t('Close')}
        >
          <dl className='grid gap-2 text-sm sm:grid-cols-3'>
            <div>
              <dt>{t('Pinned')}</dt>
              <dd>{viewing.pinned ? t('Yes') : t('No')}</dd>
            </div>
            <div>
              <dt>{t('Start time')}</dt>
              <dd>{viewing.starts_at ? formatTimestamp(viewing.starts_at) : '—'}</dd>
            </div>
            <div>
              <dt>{t('End time')}</dt>
              <dd>{viewing.ends_at ? formatTimestamp(viewing.ends_at) : '—'}</dd>
            </div>
          </dl>
        </BulletinDialog>
      )}
      {editing && (
        <BulletinFormDialog
          open
          onOpenChange={(open) => {
            if (!open) setEditing(null)
          }}
          editing={editing.item}
          saveBulletin={(input, id) =>
            subsites.saveAnnouncement(siteId, input, id)
          }
          onSaved={() =>
            void client.invalidateQueries({ queryKey: subsiteKeys.all })
          }
        />
      )}
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setDeleting(null)
        }}
        title={t('Delete announcement')}
        desc={deleting?.title ?? ''}
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => {
          if (deleting) remove.mutate(deleting.id)
        }}
      />
    </Card>
  )
}
