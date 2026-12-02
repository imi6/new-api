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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import {
  apiKeyGroupPlatform,
  apiKeyPlatformLabel,
  rankGroupPlatforms,
} from '@/features/keys/lib/api-key-group-platforms'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { getServerErrorStatus } from '@/lib/server-error-message'

import { subsites, subsiteKeys, type Subsite, type SubsiteGroup } from '../api'
import {
  clampGroupRatio,
  displayRetailRatio,
  formatGroupRatio,
  groupRatioCeiling,
} from '../lib/group-pricing'
import { OwnerGroupBulk, type GroupPriceReview } from './owner-group-bulk'
import { OwnerGroupDialog } from './owner-group-dialog'
import { OwnerGroupTable } from './owner-group-table'

type GroupFilter = 'all' | 'visible' | 'hidden' | 'pending'
type GroupSort = 'visible' | 'multiplier' | 'spread' | 'default'

export function OwnerGroups(props: {
  site: Subsite
  groups: SubsiteGroup[]
  readOnly: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const [filter, setFilter] = useState<GroupFilter>('all')
  const [platform, setPlatform] = useState('')
  const [keyword, setKeyword] = useState('')
  const [sort, setSort] = useState<GroupSort>('visible')
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [editing, setEditing] = useState<{
    group: SubsiteGroup
    focusName: boolean
  } | null>(null)
  const [review, setReview] = useState<GroupPriceReview | null>(null)
  const update = useMutation({
    mutationFn: (groups: SubsiteGroup[]) =>
      subsites.saveGroups(
        props.site.id,
        groups.map((group) => ({
          group_name: group.group_name,
          display_name: group.display_name,
          description: group.description,
          enabled: group.enabled,
          retail_ratio: group.retail_ratio,
          sort_order: group.sort_order,
          revision: group.revision,
        }))
      ),
    onSuccess: async () => {
      setEditing(null)
      setReview(null)
      setSelected(new Set())
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
    onError: async (error) => {
      handleServerError(error)
      if (getServerErrorStatus(error) === 409) {
        setReview(null)
        setEditing(null)
        await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      }
    },
  })
  const source = useMemo(
    () =>
      props.groups
        .filter((group) => group.authorized)
        .map((group) => ({
          group,
          platform: apiKeyGroupPlatform(group.group_name, {
            [group.group_name]: group.platform ?? '',
          }),
        })),
    [props.groups]
  )
  const platforms = rankGroupPlatforms(
    source.map((row) => row.platform),
    t
  )
  const counts = { all: source.length, visible: 0, hidden: 0, pending: 0 }
  const search = keyword.trim().toLowerCase()
  const rows = source.filter((row) => {
    const group = row.group
    const status = group.enabled ? 'visible' : 'hidden'
    counts[status]++
    if (group.configured === false) counts.pending++
    if (filter === 'pending' && group.configured !== false) return false
    if ((filter === 'visible' || filter === 'hidden') && filter !== status) {
      return false
    }
    if (platform && row.platform !== platform) return false
    if (
      search &&
      ![
        group.group_name,
        group.display_name,
        group.description,
        group.id === undefined ? '' : `#${group.id}`,
      ].some((value) => value.toLowerCase().includes(search))
    ) {
      return false
    }
    return true
  })
  if (sort === 'visible') {
    rows.sort((a, b) => Number(b.group.enabled) - Number(a.group.enabled))
  }
  if (sort === 'multiplier') {
    rows.sort((a, b) => b.group.retail_ratio - a.group.retail_ratio)
  }
  if (sort === 'spread') {
    rows.sort(
      (a, b) =>
        b.group.retail_ratio -
        b.group.base_ratio -
        (a.group.retail_ratio - a.group.base_ratio)
    )
  }
  const filtered = filter !== 'all' || platform !== '' || search !== ''
  const target = rows.filter(
    (row) => selected.size === 0 || selected.has(row.group.group_name)
  )
  const labels = {
    all: t('All'),
    visible: t('Published'),
    hidden: t('Hidden'),
    pending: t('Awaiting setup'),
  }
  function saveGroup(proposed: SubsiteGroup) {
    if (props.readOnly || update.isPending) return
    // 弹窗用打开时的版本提交，后台变价时由版本校验拒绝旧报价。
    const previous =
      editing?.group ??
      source.find(({ group }) => group.group_name === proposed.group_name)
        ?.group
    if (!previous) return
    if (
      !previous.enabled &&
      proposed.enabled &&
      proposed.retail_ratio <= previous.base_ratio
    ) {
      setReview({ groups: [proposed], clamped: 0 })
      return
    }
    update.mutate([proposed])
  }
  const busy = props.readOnly || update.isPending || review !== null
  return (
    <Card className='min-w-0'>
      <CardHeader>
        <CardTitle>{t('Group pricing')}</CardTitle>
        <CardDescription>
          {t(
            'Markup is the difference between the subsite price and the platform floor. Commission on eligible usage is calculated at {{rate}}%, with a {{days}}-day settlement period.',
            {
              rate: formatNumber(props.site.commission_bps / 100, locale),
              days: formatNumber(props.site.settlement_days, locale),
            }
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className='grid min-w-0 gap-4'>
        {source.length === 0 ? (
          <EmptyState
            title={t('No groups assigned to this subsite')}
            className='min-h-32'
          />
        ) : (
          <>
            <div
              className='flex flex-wrap gap-2'
              role='group'
              aria-label={t('Group visibility')}
            >
              {(['all', 'visible', 'hidden', 'pending'] as const).map((key) => (
                <Button
                  key={key}
                  variant={filter === key ? 'secondary' : 'outline'}
                  size='sm'
                  type='button'
                  aria-pressed={filter === key}
                  className='rounded-full'
                  onClick={() => {
                    if (filter !== key) {
                      setFilter(key)
                      setSelected(new Set())
                    }
                  }}
                >
                  {labels[key]}{' '}
                  <span className='text-muted-foreground tabular-nums'>
                    {formatNumber(counts[key], locale)}
                  </span>
                </Button>
              ))}
            </div>
            <div className='flex flex-wrap items-center gap-2'>
              <Input
                type='search'
                aria-label={t(
                  'Search original group name, display name or group ID...'
                )}
                placeholder={t(
                  'Search original group name, display name or group ID...'
                )}
                className='min-w-44 flex-1'
                value={keyword}
                onChange={(e) => {
                  setKeyword(e.currentTarget.value)
                  setSelected(new Set())
                }}
              />
              <NativeSelect
                aria-label={t('Platform')}
                value={platform}
                onChange={(e) => {
                  setPlatform(e.currentTarget.value)
                  setSelected(new Set())
                }}
              >
                <NativeSelectOption value=''>
                  {t('All platforms')}
                </NativeSelectOption>
                {platforms.map(([value]) => (
                  <NativeSelectOption key={value} value={value}>
                    {apiKeyPlatformLabel(value, t)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <NativeSelect
                aria-label={t('Sort order')}
                value={sort}
                onChange={(e) => setSort(e.currentTarget.value as GroupSort)}
              >
                <NativeSelectOption value='visible'>
                  {t('Visible groups first')}
                </NativeSelectOption>
                <NativeSelectOption value='multiplier'>
                  {t('Highest retail multiplier first')}
                </NativeSelectOption>
                <NativeSelectOption value='spread'>
                  {t('Largest multiplier spread first')}
                </NativeSelectOption>
                <NativeSelectOption value='default'>
                  {t('Default order')}
                </NativeSelectOption>
              </NativeSelect>
              {filtered && (
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => {
                    setFilter('all')
                    setKeyword('')
                    setPlatform('')
                    setSelected(new Set())
                  }}
                >
                  {t('Clear filters')}
                </Button>
              )}
            </div>
            {!props.readOnly && rows.length > 0 && (
              <OwnerGroupBulk
                groups={target.map((row) => row.group)}
                maxMarkup={props.site.max_markup}
                busy={busy}
                onReview={setReview}
              />
            )}
            <OwnerGroupTable
              rows={rows}
              selected={selected}
              busy={busy}
              filtered={filtered}
              readOnly={props.readOnly}
              maxMarkup={props.site.max_markup}
              onSelect={setSelected}
              onEdit={(group, focusName) => setEditing({ group, focusName })}
              onToggle={(group) => {
                if (
                  !group.enabled &&
                  (group.retail_ratio < group.base_ratio ||
                    group.retail_ratio >
                      groupRatioCeiling(
                        group.base_ratio,
                        props.site.max_markup
                      ))
                ) {
                  setEditing({ group, focusName: false })
                  return
                }
                saveGroup({
                  ...group,
                  enabled: !group.enabled,
                  retail_ratio: group.enabled
                    ? group.retail_ratio
                    : clampGroupRatio(
                        group.retail_ratio,
                        group.base_ratio,
                        props.site.max_markup
                      ),
                })
              }}
            />
          </>
        )}
      </CardContent>
      {editing && !props.readOnly && (
        <OwnerGroupDialog
          key={editing.group.group_name}
          group={editing.group}
          focusName={editing.focusName}
          maxMarkup={props.site.max_markup}
          busy={update.isPending || review !== null}
          onClose={() => setEditing(null)}
          onSave={saveGroup}
        />
      )}
      <ConfirmDialog
        open={review !== null}
        title={t('Review prices')}
        confirmText={t('Save changes')}
        disabled={props.readOnly}
        isLoading={update.isPending}
        onOpenChange={(open) => {
          if (!open && !update.isPending) setReview(null)
        }}
        desc={
          review?.strategy ??
          t(
            'Confirm these retail multipliers before making the groups visible to users.'
          )
        }
        handleConfirm={() => {
          if (review && !props.readOnly && !update.isPending) {
            update.mutate(review.groups)
          }
        }}
      >
        {review && (
          <>
            <p className='text-sm'>
              {t('Apply to {{count}} groups', { count: review.groups.length })}
            </p>
            {review.clamped > 0 && (
              <p className='text-muted-foreground text-xs'>
                {t('{{count}} prices limited to the allowed range', {
                  count: review.clamped,
                })}
              </p>
            )}
            <ul className='max-h-56 space-y-2 overflow-y-auto text-sm'>
              {review.groups.map((group) => (
                <li
                  key={group.group_name}
                  className='flex items-baseline gap-3'
                >
                  <span className='min-w-0 flex-1 break-words'>
                    {group.group_name}
                  </span>
                  <span className='tabular-nums'>
                    {formatGroupRatio(
                      displayRetailRatio(
                        group.retail_ratio,
                        group.base_ratio,
                        props.site.max_markup
                      ),
                      locale
                    )}
                  </span>
                  <span className='text-muted-foreground'>
                    {group.enabled ? t('Listed') : t('Hidden')}
                  </span>
                </li>
              ))}
            </ul>
          </>
        )}
      </ConfirmDialog>
    </Card>
  )
}
