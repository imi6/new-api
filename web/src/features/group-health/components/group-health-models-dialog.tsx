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

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Input } from '@/components/ui/input'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { getGroupHealthModels } from '../api'

interface GroupHealthModelsDialogProps {
  groupName: string | null
  onOpenChange: (open: boolean) => void
}

export function GroupHealthModelsDialog(props: GroupHealthModelsDialogProps) {
  const { t, i18n } = useTranslation()
  const [search, setSearch] = useState('')
  const query = useQuery({
    queryKey: ['group-health', 'models', props.groupName],
    queryFn: ({ signal }) => getGroupHealthModels(props.groupName ?? '', signal),
    enabled: props.groupName !== null,
    gcTime: 0,
    staleTime: 0,
    retry: false,
    meta: { errorToast: false, errorRedirect: false },
  })
  const models = query.data ?? []
  const keyword = search.trim().toLowerCase()
  const matches = keyword
    ? models.filter((model) => model.toLowerCase().includes(keyword))
    : models
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  let content
  if (query.isPending || (query.isError && query.isFetching)) {
    content = <LoadingState className='min-h-24' size='sm' />
  } else if (query.isError) {
    content = (
      <ErrorState
        className='min-h-24 p-3'
        title={t('Failed to load models')}
        onRetry={() => void query.refetch()}
      />
    )
  } else {
    content = (
      <div className='flex flex-col gap-3'>
        <p className='text-muted-foreground text-sm tabular-nums'>
          {t('{{count}} models', {
            replace: { count: formatNumber(models.length, locale) },
          })}
        </p>
        {models.length > 0 && (
          <Input
            type='search'
            value={search}
            onChange={(event) => setSearch(event.currentTarget.value)}
            aria-label={t('Search models')}
            placeholder={t('Search models')}
          />
        )}
        {matches.length > 0 ? (
          <ul
            className='max-h-[min(50dvh,24rem)] divide-y overflow-y-auto overscroll-contain rounded-md border'
            aria-label={t('Supported models')}
          >
            {matches.map((model) => (
              <li key={model} className='flex items-center gap-2 px-3 py-1.5'>
                <code className='min-w-0 flex-1 font-mono text-xs break-all'>
                  {model}
                </code>
                <CopyButton value={model} className='size-8' notify />
              </li>
            ))}
          </ul>
        ) : (
          <EmptyState
            className='min-h-24 p-3'
            title={
              models.length === 0 ? t('No models available') : t('No models found')
            }
          />
        )}
      </div>
    )
  }

  return (
    <Dialog
      open={props.groupName !== null}
      onOpenChange={(open) => {
        if (!open) setSearch('')
        props.onOpenChange(open)
      }}
      title={t('Supported models')}
      description={props.groupName ?? undefined}
      descriptionClassName='break-all pr-5'
      contentClassName='sm:max-w-lg'
    >
      {content}
    </Dialog>
  )
}
