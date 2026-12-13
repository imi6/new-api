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
import { ChevronLeft, ChevronRight, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { searchRedemptions } from '@/features/redemption-codes/api'
import { REDEMPTION_STATUS } from '@/features/redemption-codes/constants'
import type { WelfareWheelPrizeSetting } from '@/features/welfare/api'
import { useDebounce } from '@/hooks/use-debounce'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

interface PrizeCodesDialogProps {
  prize: WelfareWheelPrizeSetting
  disabled: boolean
  excludedIds: number[]
  onApply: (manualCodes: string[], redemptionIds: number[]) => void
}

const PAGE_SIZE = 10

export function PrizeCodesDialog(props: PrizeCodesDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const textId = useId()
  const [open, setOpen] = useState(false)
  const [manualText, setManualText] = useState('')
  const [selectedIds, setSelectedIds] = useState<number[]>([])
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const searchTerm = useDebounce(keyword.trim(), 250)
  const isSearching = searchTerm !== keyword.trim()
  const codes = useQuery({
    queryKey: ['welfare', 'admin', 'prize-redemptions', searchTerm, page],
    enabled: open && !isSearching,
    queryFn: async () => {
      const response = requireServerSuccess(
        await searchRedemptions({
          keyword: searchTerm,
          status: String(REDEMPTION_STATUS.ENABLED),
          p: page,
          page_size: PAGE_SIZE,
        })
      )
      const now = Math.floor(Date.now() / 1000)
      return {
        total: response.data?.total ?? 0,
        items: (response.data?.items ?? [])
          .filter(
            (item) =>
              item.status === REDEMPTION_STATUS.ENABLED &&
              (item.reserved_user_id ?? 0) === 0 &&
              (item.expired_time === 0 || item.expired_time > now) &&
              !item.name.trim().startsWith('转盘奖品:')
          )
          .map(({ id, name, quota }) => ({ id, name, quota })),
      }
    },
  })
  const available = (codes.data?.items ?? []).filter(
    (item) => !props.excludedIds.includes(item.id)
  )
  const pageCount = Math.max(1, Math.ceil((codes.data?.total ?? 0) / PAGE_SIZE))
  const showResults = !isSearching && codes.isSuccess

  function openDialog(next: boolean) {
    if (next) {
      setManualText(props.prize.manual_codes?.join('\n') ?? '')
      setSelectedIds(props.prize.redemption_ids ?? [])
      setKeyword('')
      setPage(1)
    }
    setOpen(next)
  }

  function applyCodes() {
    props.onApply(
      manualText
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean),
      selectedIds
    )
    setOpen(false)
  }

  return (
    <Dialog
      open={open}
      onOpenChange={openDialog}
      title={t('Configure prize codes')}
      trigger={
        <Button disabled={props.disabled} size='sm' variant='outline'>
          {t('Configure prize codes')}
        </Button>
      }
      footer={
        <>
          <Button variant='outline' onClick={() => setOpen(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={applyCodes}>{t('Apply')}</Button>
        </>
      }
    >
      <div className='grid gap-4'>
        <div className='grid gap-1.5'>
          <label className='text-sm font-medium' htmlFor={textId}>
            {t('Manual prize codes')}
          </label>
          <Textarea
            id={textId}
            autoComplete='off'
            autoCapitalize='off'
            className='max-h-32 font-mono'
            onChange={(event) => setManualText(event.target.value)}
            placeholder={t('One code per line')}
            rows={3}
            spellCheck={false}
            value={manualText}
          />
        </div>
        <div className='grid gap-2'>
          <label className='text-sm font-medium' htmlFor={`${textId}-search`}>
            {t('Select existing redemption codes')}
          </label>
          <Input
            id={`${textId}-search`}
            onChange={(event) => {
              setKeyword(event.target.value)
              setPage(1)
            }}
            placeholder={t('Search...')}
            type='search'
            value={keyword}
          />
          {selectedIds.length > 0 && (
            <div className='flex flex-wrap items-center gap-2'>
              <span className='text-muted-foreground text-sm'>
                {t('Selected {{count}}', { count: selectedIds.length })}
              </span>
              <Button
                className='h-7'
                onClick={() => setSelectedIds([])}
                size='sm'
                variant='ghost'
              >
                {t('Clear selection')}
              </Button>
              <div className='flex max-h-28 basis-full flex-wrap gap-1 overflow-y-auto'>
                {selectedIds.map((id) => (
                  <Button
                    key={id}
                    aria-label={t('Remove {{value}}', { value: `#${id}` })}
                    className='h-7'
                    onClick={() =>
                      setSelectedIds((current) =>
                        current.filter((value) => value !== id)
                      )
                    }
                    size='sm'
                    variant='outline'
                  >
                    #{id}
                    <X aria-hidden='true' />
                  </Button>
                ))}
              </div>
            </div>
          )}
          {(isSearching || codes.isPending) && (
            <LoadingState className='min-h-20' size='sm' />
          )}
          {!isSearching && codes.isError && (
            <ErrorState className='min-h-20' onRetry={() => void codes.refetch()} />
          )}
          {showResults && available.length === 0 && (
            <p className='text-muted-foreground rounded-lg border p-3 text-sm'>
              {t('No available redemption codes')}
            </p>
          )}
          {showResults && available.length > 0 && (
            <ul className='max-h-56 divide-y overflow-y-auto rounded-lg border'>
              {available.map((item) => (
                <li key={item.id}>
                  <label className='flex cursor-pointer items-center gap-3 px-3 py-2'>
                    <Checkbox
                      checked={selectedIds.includes(item.id)}
                      onCheckedChange={(checked) =>
                        setSelectedIds((current) =>
                          checked
                            ? [...current, item.id]
                            : current.filter((id) => id !== item.id)
                        )
                      }
                    />
                    <span className='min-w-0 flex-1 truncate text-sm'>
                      {item.name}
                    </span>
                    <span className='text-muted-foreground text-xs'>
                      #{item.id} · {formatQuota(item.quota)}
                    </span>
                  </label>
                </li>
              ))}
            </ul>
          )}
          {showResults && (pageCount > 1 || page > 1) && (
            <div className='flex items-center justify-end gap-2'>
              <Button
                aria-label={t('Previous page')}
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
                size='icon'
                variant='outline'
              >
                <ChevronLeft aria-hidden='true' />
              </Button>
              <span className='text-muted-foreground text-sm tabular-nums'>
                {formatNumber(page, locale)} / {formatNumber(pageCount, locale)}
              </span>
              <Button
                aria-label={t('Next page')}
                disabled={page >= pageCount}
                onClick={() => setPage(page + 1)}
                size='icon'
                variant='outline'
              >
                <ChevronRight aria-hidden='true' />
              </Button>
            </div>
          )}
        </div>
      </div>
    </Dialog>
  )
}
