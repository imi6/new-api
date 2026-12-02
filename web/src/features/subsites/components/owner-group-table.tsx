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
import { Eye, EyeOff, Pencil } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  StaticDataTable,
  StaticRowActions,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { ChannelTypeLogo } from '@/features/channels/components/channel-type-badge'
import {
  apiKeyPlatformLabel,
  OTHER_PLATFORM,
} from '@/features/keys/lib/api-key-group-platforms'
import { toIntlLocale } from '@/i18n/languages'

import type { SubsiteGroup } from '../api'
import {
  displayRetailRatio,
  formatGroupRatio,
  formatGroupSpread,
  groupRatioCeiling,
} from '../lib/group-pricing'

export type OwnerPriceRow = { group: SubsiteGroup; platform: string }

export function OwnerGroupTable(props: {
  rows: OwnerPriceRow[]
  selected: Set<string>
  readOnly: boolean
  busy: boolean
  filtered: boolean
  maxMarkup: number
  onSelect: (selection: Set<string>) => void
  onEdit: (group: SubsiteGroup, focusName: boolean) => void
  onToggle: (group: SubsiteGroup) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const columns: StaticDataTableColumn<OwnerPriceRow>[] = []
  if (!props.readOnly) {
    const selectedCount = props.rows.filter(({ group }) =>
      props.selected.has(group.group_name)
    ).length
    columns.push({
      id: 'selection',
      className: 'w-9',
      header: (
        <Checkbox
          checked={selectedCount > 0 && selectedCount === props.rows.length}
          indeterminate={selectedCount > 0 && selectedCount < props.rows.length}
          disabled={props.busy || props.rows.length === 0}
          aria-label={
            props.filtered ? t('Select filtered groups') : t('Select all')
          }
          onCheckedChange={(checked) =>
            props.onSelect(
              checked
                ? new Set(props.rows.map(({ group }) => group.group_name))
                : new Set()
            )
          }
        />
      ),
      cell: ({ group }) => (
        <Checkbox
          checked={props.selected.has(group.group_name)}
          disabled={props.busy}
          aria-label={t('Select {{name}}', { name: group.group_name })}
          onCheckedChange={(checked) => {
            const next = new Set(props.selected)
            if (checked) next.add(group.group_name)
            else next.delete(group.group_name)
            props.onSelect(next)
          }}
        />
      ),
    })
  }
  const numeric = 'text-right tabular-nums'
  columns.push(
    {
      id: 'platform-group',
      header: t('Platform group'),
      cell: ({ group, platform }) => (
        <div className='grid justify-items-start gap-1.5'>
          <span className='inline-flex items-baseline gap-1.5 font-medium whitespace-nowrap'>
            {group.group_name}
            {group.id !== undefined && (
              <small className='text-muted-foreground font-normal tabular-nums'>
                #{group.id}
              </small>
            )}
          </span>
          <Badge variant='secondary'>
            {platform !== OTHER_PLATFORM && (
              <ChannelTypeLogo type={Number(platform)} size={13} />
            )}
            {apiKeyPlatformLabel(platform, t)}
          </Badge>
        </div>
      ),
    },
    {
      id: 'display-name',
      header: t('Display name'),
      cell: ({ group }) => (
        <div className='flex items-center gap-1'>
          <span
            className='whitespace-nowrap'
            title={group.description || undefined}
          >
            {group.display_name || group.group_name}
          </span>
          {!props.readOnly && (
            <Button
              type='button'
              variant='ghost'
              size='icon-sm'
              disabled={props.busy}
              aria-label={t('Rename {{name}}', { name: group.group_name })}
              onClick={() => props.onEdit(group, true)}
            >
              <Pencil aria-hidden='true' className='size-3.5' />
            </Button>
          )}
        </div>
      ),
    },
    {
      id: 'floor',
      header: t('Platform floor'),
      className: numeric,
      cellClassName: numeric,
      cell: ({ group }) => (
        <div className='grid gap-0.5 whitespace-nowrap'>
          <span>{formatGroupRatio(group.base_ratio, locale)}</span>
          <small className='text-muted-foreground'>
            ≤{' '}
            {formatGroupRatio(
              groupRatioCeiling(group.base_ratio, props.maxMarkup),
              locale
            )}
          </small>
        </div>
      ),
    },
    {
      id: 'price',
      header: t('Subsite price'),
      className: numeric,
      cellClassName: numeric,
      cell: ({ group }) => (
        <strong className='font-semibold'>
          {formatGroupRatio(
            displayRetailRatio(
              group.retail_ratio,
              group.base_ratio,
              props.maxMarkup
            ),
            locale
          )}
        </strong>
      ),
    },
    {
      id: 'spread',
      header: t('Price markup'),
      className: numeric,
      cellClassName: numeric,
      cell: ({ group }) => (
        <span
          className={
            group.retail_ratio > group.base_ratio
              ? 'text-success font-medium'
              : undefined
          }
        >
          {formatGroupSpread(group.retail_ratio, group.base_ratio, locale)}
        </span>
      ),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: ({ group }) => (
        <Badge
          variant='secondary'
          className={group.enabled ? 'bg-success/10 text-success' : undefined}
        >
          {group.enabled ? t('Listed') : t('Hidden')}
        </Badge>
      ),
    }
  )
  if (!props.readOnly) {
    columns.push({
      id: 'actions',
      header: t('Actions'),
      className: 'text-right',
      cell: ({ group }) => (
        <div className='flex items-center justify-end gap-1'>
          <Button
            variant='ghost'
            type='button'
            size='sm'
            disabled={props.busy}
            aria-label={
              group.enabled
                ? t('Hide {{name}}', { name: group.group_name })
                : t('Show {{name}}', { name: group.group_name })
            }
            onClick={() => props.onToggle(group)}
          >
            {group.enabled ? (
              <EyeOff aria-hidden='true' />
            ) : (
              <Eye aria-hidden='true' />
            )}
            {group.enabled ? t('Hide') : t('Show')}
          </Button>
          <StaticRowActions
            editLabel={t('Edit {{name}}', { name: group.group_name })}
            editDisabled={props.busy}
            menuLabel={t('Actions')}
            deleteLabel={t('Delete')}
            onEdit={() => props.onEdit(group, false)}
          />
        </div>
      ),
    })
  }
  return (
    <StaticDataTable<OwnerPriceRow>
      data={props.rows}
      getRowKey={({ group }) => group.group_name}
      tableClassName='min-w-[54rem]'
      columns={columns}
      emptyContent={t('No groups match your filters')}
    />
  )
}
