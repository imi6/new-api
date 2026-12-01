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
import { Bell } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import {
  getGroupDisplayName,
  useGroupPresentation,
} from '@/components/group-labels-context'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useStatus } from '@/hooks/use-status'
import { formatTimestampToDate } from '@/lib/format'
import { useAuthStore } from '@/stores/auth-store'

import {
  getGroupWatches,
  markGroupPriceAlertsRead,
  setGroupWatch,
} from '../api'

export function GroupWatchDialog(props: {
  groups: string[]
  selectedGroup: string
}) {
  const { t } = useTranslation()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const { status } = useStatus()
  const presentation = useGroupPresentation()
  const queryClient = useQueryClient()
  const [pickedGroup, setPickedGroup] = useState<string | null>(null)
  const queryKey = ['group-watches', status?.subsite_id ?? 0, userId] as const
  const available = Boolean(
    userId && status && (!status.subsite_id || status.subsite_commerce_enabled)
  )
  const overview = useQuery({
    queryKey,
    queryFn: ({ signal }) => getGroupWatches(signal),
    enabled: available,
    staleTime: 30_000,
    refetchInterval: 60_000,
    meta: { errorToast: false },
  })
  const { mutate: changeWatch, isPending: changingWatch } = useMutation({
    mutationFn: setGroupWatch,
    onSuccess: () => queryClient.invalidateQueries({ queryKey }),
  })
  const { mutate: markRead, isPending: markingRead } = useMutation({
    mutationFn: markGroupPriceAlertsRead,
    onSuccess: () => queryClient.invalidateQueries({ queryKey }),
  })

  if (!available) return null

  const watchedGroups = overview.data?.groups ?? []
  const unreadCount = overview.data?.unread_count ?? 0
  const options = props.groups
    .filter((group) => !watchedGroups.includes(group))
    .map((group) => ({
      value: group,
      label: getGroupDisplayName(presentation, group),
    }))
  const requestedGroup = pickedGroup ?? props.selectedGroup
  const selectedGroup = options.some(
    (option) => option.value === requestedGroup
  )
    ? requestedGroup
    : null

  return (
    <Dialog
      title={t('Group watches')}
      description={t(
        'Follow a group to receive alerts when its multiplier changes.'
      )}
      contentClassName='sm:max-w-lg'
      onOpenChange={(open) => {
        if (open) setPickedGroup(null)
      }}
      trigger={
        <Button type='button' variant='outline' size='sm'>
          <Bell aria-hidden='true' className='size-4' />
          {t('Group watches')}
          {unreadCount > 0 && (
            <Badge variant='destructive' className='px-1.5 tabular-nums'>
              {unreadCount > 99 ? '99+' : unreadCount}
            </Badge>
          )}
        </Button>
      }
    >
      {overview.isPending && <LoadingState />}
      {overview.isError && !overview.data && (
        <ErrorState onRetry={() => void overview.refetch()} />
      )}
      {overview.data && (
        <Tabs defaultValue='groups' className='gap-4'>
          <TabsList className='w-full'>
            <TabsTrigger value='groups'>{t('Followed groups')}</TabsTrigger>
            <TabsTrigger value='alerts'>{t('Price alerts')}</TabsTrigger>
          </TabsList>
          <TabsContent value='groups' className='space-y-3'>
            <div className='flex gap-2'>
              <Select
                items={options}
                value={selectedGroup}
                onValueChange={setPickedGroup}
                disabled={!options.length || changingWatch}
              >
                <SelectTrigger
                  aria-label={t('Select a group')}
                  className='min-w-0 flex-1'
                >
                  <SelectValue placeholder={t('Select a group')} />
                </SelectTrigger>
                <SelectContent>
                  {options.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                type='button'
                size='sm'
                disabled={!selectedGroup || changingWatch}
                onClick={() => {
                  if (selectedGroup) {
                    changeWatch({ group_name: selectedGroup, enabled: true })
                  }
                }}
              >
                {t('Follow')}
              </Button>
            </div>
            {watchedGroups.length ? (
              <ul className='divide-y rounded-lg border px-3'>
                {watchedGroups.map((group) => (
                  <li
                    key={group}
                    className='flex items-center justify-between gap-3 py-2'
                  >
                    <span className='min-w-0 text-sm wrap-anywhere'>
                      {getGroupDisplayName(presentation, group)}
                    </span>
                    <Button
                      type='button'
                      size='sm'
                      variant='ghost'
                      disabled={changingWatch}
                      onClick={() =>
                        changeWatch({ group_name: group, enabled: false })
                      }
                      aria-label={t('Unfollow {{group}}', {
                        group: getGroupDisplayName(presentation, group),
                      })}
                    >
                      {t('Unfollow')}
                    </Button>
                  </li>
                ))}
              </ul>
            ) : (
              <p className='text-muted-foreground text-sm'>
                {t('No followed groups')}
              </p>
            )}
          </TabsContent>
          <TabsContent value='alerts' className='space-y-3'>
            {unreadCount > 0 && (
              <div className='flex justify-end'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  disabled={markingRead}
                  onClick={() => markRead()}
                >
                  {t('Mark all as read')}
                </Button>
              </div>
            )}
            {overview.data.events.length ? (
              <ul className='divide-y rounded-lg border px-3'>
                {overview.data.events.map((event) => (
                  <li
                    key={event.id}
                    className='flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 py-2 text-sm'
                  >
                    <div className='min-w-0 space-y-1'>
                      <div className='flex items-center gap-2'>
                        <span className='font-medium wrap-anywhere'>
                          {event.display_name || event.group_name}
                        </span>
                        {!event.read && (
                          <Badge variant='secondary'>{t('Unread')}</Badge>
                        )}
                      </div>
                      <p className='text-muted-foreground tabular-nums'>
                        {t(
                          'Ratio changed from {{from}}x to {{to}}x on {{date}}',
                          {
                            from: event.old_ratio,
                            to: event.new_ratio,
                            date: formatTimestampToDate(event.created_at),
                          }
                        )}
                      </p>
                    </div>
                  </li>
                ))}
              </ul>
            ) : (
              <p className='text-muted-foreground text-sm'>
                {t('No price alerts')}
              </p>
            )}
          </TabsContent>
        </Tabs>
      )}
    </Dialog>
  )
}
