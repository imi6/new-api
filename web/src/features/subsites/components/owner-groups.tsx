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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useFieldArray, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  apiKeyGroupPlatform,
  apiKeyPlatformLabel,
  rankGroupPlatforms,
} from '@/features/keys/lib/api-key-group-platforms'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  maxSubsiteGroupBatchSize,
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteGroup,
} from '../api'
import { subsiteGroupsSchema } from '../lib/schemas'
import { TextField } from './text-field'

type GroupValues = z.infer<typeof subsiteGroupsSchema>
type GroupChanges = Parameters<typeof subsites.saveGroups>[1]
type GroupVisibility = 'visible' | 'hidden' | 'unconfigured'
type GroupSort =
  | 'visible'
  | 'unconfigured'
  | 'multiplier'
  | 'spread'
  | 'default'

function groupVisibility(group: SubsiteGroup): GroupVisibility {
  if (group.configured === false) return 'unconfigured'
  return group.authorized && group.enabled ? 'visible' : 'hidden'
}

function hasGroupChanges(
  group: GroupValues['groups'][number],
  original: SubsiteGroup
) {
  return (
    group.enabled !== original.enabled ||
    group.display_name.trim() !== original.display_name ||
    group.description.trim() !== original.description ||
    group.retail_ratio !== original.retail_ratio ||
    (group.sort_order ?? 0) !== (original.sort_order ?? 0)
  )
}

export function OwnerGroups(props: {
  site: Subsite
  groups: SubsiteGroup[]
  readOnly: boolean
}) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const form = useForm<GroupValues>({
    resolver: zodResolver(subsiteGroupsSchema),
    values: { groups: props.groups },
  })
  const { fields } = useFieldArray({ control: form.control, name: 'groups' })
  const drafts = useWatch({ control: form.control, name: 'groups' })
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [bulkMultiplier, setBulkMultiplier] = useState('')
  const [search, setSearch] = useState('')
  const [visibility, setVisibility] = useState<GroupVisibility | 'all'>('all')
  const [platform, setPlatform] = useState('')
  const [sort, setSort] = useState<GroupSort>('visible')
  const [publishReview, setPublishReview] = useState<{
    changes: GroupChanges
    newListings: GroupChanges
  } | null>(null)
  const multiplierRangeId = useId()
  const update = useMutation({
    mutationFn: (groups: GroupChanges) =>
      subsites.saveGroups(props.site.id, groups),
    onSuccess: async () => {
      setPublishReview(null)
      setSelected(new Set())
      setBulkMultiplier('')
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const ratio = new Intl.NumberFormat(locale, { maximumFractionDigits: 20 })
  const disabled = props.readOnly || update.isPending || publishReview !== null
  const groupsByName = new Map(
    props.groups.map((group) => [group.group_name, group])
  )
  const changeCount = drafts.filter((group) => {
    const original = groupsByName.get(group.group_name)
    return original && hasGroupChanges(group, original)
  }).length
  const tooManyChanges = changeCount > maxSubsiteGroupBatchSize

  function saveChanges({ groups }: GroupValues) {
    const changedGroups = groups.flatMap((group) => {
      const original = groupsByName.get(group.group_name)
      if (!original || !hasGroupChanges(group, original)) return []
      return [group]
    })
    if (
      changedGroups.length > 0 &&
      changedGroups.length <= maxSubsiteGroupBatchSize
    ) {
      const newListings = changedGroups.filter((group) => {
        const original = groupsByName.get(group.group_name)
        return (
          group.enabled &&
          original &&
          !original.enabled &&
          (original.configured === false ||
            group.retail_ratio <= original.base_ratio)
        )
      })
      if (newListings.length > 0) {
        setPublishReview({ changes: changedGroups, newListings })
      } else {
        update.mutate(changedGroups)
      }
    }
  }
  const counts = { visible: 0, hidden: 0, unconfigured: 0 }
  const groupPlatforms = new Map(
    props.groups.map((group) => [
      group.group_name,
      apiKeyGroupPlatform(group.group_name, {
        [group.group_name]: group.platform ?? '',
      }),
    ])
  )
  const platforms = rankGroupPlatforms(groupPlatforms.values(), t)
  const keyword = search.trim().toLowerCase()
  const rows = fields.flatMap((group, index) => {
    const original = groupsByName.get(group.group_name)
    if (!original) return []
    const status = groupVisibility(original)
    const groupPlatform = groupPlatforms.get(group.group_name)
    counts[status]++
    if (
      (visibility !== 'all' && status !== visibility) ||
      (platform && platform !== groupPlatform) ||
      (keyword &&
        ![
          original.group_name,
          original.display_name,
          original.description,
        ].some((value) => value.toLowerCase().includes(keyword)))
    ) {
      return []
    }
    return [
      {
        group,
        original,
        platform: groupPlatform,
        status,
        index,
        min: original.base_ratio,
        max: Math.min(100000, original.base_ratio * props.site.max_markup),
      },
    ]
  })
  if (sort === 'visible' || sort === 'unconfigured') {
    rows.sort(
      (first, second) =>
        Number(second.status === sort) - Number(first.status === sort)
    )
  } else if (sort === 'multiplier') {
    rows.sort(
      (first, second) =>
        second.original.retail_ratio - first.original.retail_ratio
    )
  } else if (sort === 'spread') {
    rows.sort(
      (first, second) =>
        second.original.retail_ratio -
        second.min -
        (first.original.retail_ratio - first.min)
    )
  }
  const hasFilters = visibility !== 'all' || platform !== '' || keyword !== ''
  const selectedRows = rows.filter(({ group }) =>
    selected.has(group.group_name)
  )
  const selectedCount = selectedRows.length
  const visibilityLabels = {
    visible: t('Visible'),
    hidden: t('Hidden'),
    unconfigured: t('Not configured'),
  }
  const sortLabels = {
    visible: t('Visible groups first'),
    unconfigured: t('Unconfigured groups first'),
    multiplier: t('Highest retail multiplier first'),
    spread: t('Largest multiplier spread first'),
    default: t('Default order'),
  }
  const minimum = selectedRows.reduce((min, row) => Math.max(min, row.min), 0)
  const maximum = selectedRows.reduce(
    (max, row) => Math.min(max, row.max),
    100000
  )
  const canEnable = selectedRows.every(({ index, min, max }) => {
    const multiplier = drafts[index]?.retail_ratio
    return multiplier !== undefined && multiplier >= min && multiplier <= max
  })
  const multiplier = Number(bulkMultiplier)
  const selectionTooLarge = selectedCount > maxSubsiteGroupBatchSize
  const canApplyMultiplier =
    !selectionTooLarge &&
    bulkMultiplier !== '' &&
    multiplier >= minimum &&
    multiplier <= maximum

  function setSelectedEnabled(enabled: boolean) {
    for (const { index } of selectedRows) {
      form.setValue(`groups.${index}.enabled`, enabled, { shouldDirty: true })
    }
  }

  function resetFilters() {
    setVisibility('all')
    setPlatform('')
    setSearch('')
    setSelected(new Set())
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Group pricing')}</CardTitle>
      </CardHeader>
      <CardContent>
        {fields.length === 0 ? (
          <EmptyState
            title={t('No groups assigned to this subsite')}
            className='min-h-32'
          />
        ) : (
          <Form {...form}>
            <form onSubmit={form.handleSubmit(saveChanges, resetFilters)}>
              <fieldset disabled={disabled} className='grid gap-4'>
                <div className='flex flex-wrap gap-2'>
                  <Input
                    className='min-w-44 flex-1'
                    aria-label={t('Search groups by name or description')}
                    placeholder={t('Search groups by name or description')}
                    value={search}
                    onChange={(event) => {
                      setSearch(event.currentTarget.value)
                      setSelected(new Set())
                    }}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter') event.preventDefault()
                    }}
                  />
                  <Select
                    value={visibility}
                    onValueChange={(value) => {
                      if (!value) return
                      setVisibility(value)
                      setSelected(new Set())
                    }}
                  >
                    <SelectTrigger aria-label={t('Group visibility')}>
                      <SelectValue>
                        {visibility === 'all'
                          ? t('All')
                          : visibilityLabels[visibility]}
                      </SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='all'>
                        {t('All')} ({fields.length})
                      </SelectItem>
                      {(['visible', 'hidden', 'unconfigured'] as const).map(
                        (status) => (
                          <SelectItem key={status} value={status}>
                            {visibilityLabels[status]} ({counts[status]})
                          </SelectItem>
                        )
                      )}
                    </SelectContent>
                  </Select>
                  {platforms.length > 0 && (
                    <Select
                      value={platform || 'all'}
                      onValueChange={(value) => {
                        setPlatform(value && value !== 'all' ? value : '')
                        setSelected(new Set())
                      }}
                    >
                      <SelectTrigger aria-label={t('Platform')}>
                        <SelectValue>
                          {platform
                            ? apiKeyPlatformLabel(platform, t)
                            : t('All platforms')}
                        </SelectValue>
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value='all'>
                          {t('All platforms')}
                        </SelectItem>
                        {platforms.map(([value]) => (
                          <SelectItem key={value} value={value}>
                            {apiKeyPlatformLabel(value, t)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                  <Select
                    value={sort}
                    onValueChange={(value) => value && setSort(value)}
                  >
                    <SelectTrigger aria-label={t('Sort order')}>
                      <SelectValue>{sortLabels[sort]}</SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='visible'>
                        {sortLabels.visible}
                      </SelectItem>
                      <SelectItem value='unconfigured'>
                        {sortLabels.unconfigured}
                      </SelectItem>
                      <SelectItem value='multiplier'>
                        {sortLabels.multiplier}
                      </SelectItem>
                      <SelectItem value='spread'>
                        {sortLabels.spread}
                      </SelectItem>
                      <SelectItem value='default'>
                        {sortLabels.default}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  {hasFilters && (
                    <Button
                      type='button'
                      variant='ghost'
                      onClick={resetFilters}
                    >
                      {t('Clear filters')}
                    </Button>
                  )}
                </div>
                {counts.unconfigured > 0 && (
                  <p className='text-muted-foreground text-sm'>
                    {t(
                      'Newly authorized groups are hidden until you set their price and turn on visibility.'
                    )}
                  </p>
                )}
                {!props.readOnly && rows.length > 0 && (
                  <div className='bg-muted/40 space-y-2 rounded-lg border p-3'>
                    <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
                      <label className='flex items-center gap-2 text-sm'>
                        <Checkbox
                          checked={selectedCount === rows.length}
                          indeterminate={
                            selectedCount > 0 && selectedCount < rows.length
                          }
                          onCheckedChange={(checked) =>
                            setSelected(
                              checked
                                ? new Set(
                                    rows.map(({ group }) => group.group_name)
                                  )
                                : new Set()
                            )
                          }
                          disabled={disabled}
                        />
                        {hasFilters
                          ? t('Select filtered groups')
                          : t('Select all')}
                      </label>
                      {selectedCount > 0 && (
                        <>
                          <span
                            role='status'
                            className='text-muted-foreground text-sm'
                          >
                            {t('Selected {{count}}', { count: selectedCount })}
                          </span>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            disabled={
                              disabled || selectionTooLarge || !canEnable
                            }
                            onClick={() => setSelectedEnabled(true)}
                          >
                            {t('Enable')}
                          </Button>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            disabled={disabled || selectionTooLarge}
                            onClick={() => setSelectedEnabled(false)}
                          >
                            {t('Disable')}
                          </Button>
                        </>
                      )}
                    </div>
                    {selectionTooLarge && (
                      <p className='text-muted-foreground text-xs'>
                        {t(
                          'Narrow the filters to update at most {{count}} groups at a time.',
                          { count: maxSubsiteGroupBatchSize }
                        )}
                      </p>
                    )}
                    {selectedCount > 0 && (
                      <div className='flex flex-wrap items-end gap-2'>
                        <label className='grid w-40 gap-1 text-sm'>
                          {t('Retail multiplier')}
                          <Input
                            type='number'
                            step='any'
                            value={bulkMultiplier}
                            disabled={disabled}
                            aria-describedby={multiplierRangeId}
                            aria-invalid={
                              bulkMultiplier !== '' && !canApplyMultiplier
                            }
                            onChange={(event) =>
                              setBulkMultiplier(event.currentTarget.value)
                            }
                            onKeyDown={(event) => {
                              if (event.key === 'Enter') event.preventDefault()
                            }}
                          />
                        </label>
                        <Button
                          type='button'
                          variant='outline'
                          disabled={disabled || !canApplyMultiplier}
                          onClick={() => {
                            for (const { index } of selectedRows) {
                              const name =
                                `groups.${index}.retail_ratio` as const
                              form.setValue(name, multiplier, {
                                shouldDirty: true,
                              })
                              form.clearErrors(name)
                            }
                          }}
                        >
                          {t('Apply to draft')}
                        </Button>
                        <p
                          id={multiplierRangeId}
                          className='text-muted-foreground w-full text-xs'
                        >
                          {minimum <= maximum
                            ? t('Allowed range: {{min}} to {{max}}', {
                                min: ratio.format(minimum),
                                max: ratio.format(maximum),
                              })
                            : t('Invalid group settings')}
                        </p>
                      </div>
                    )}
                  </div>
                )}
                {rows.length === 0 && (
                  <EmptyState
                    title={t('No groups match your filters')}
                    className='min-h-24'
                  />
                )}
                {rows.map(
                  ({
                    group,
                    original,
                    platform: rowPlatform,
                    index,
                    status,
                  }) => (
                    <div
                      key={group.id}
                      className='grid gap-4 rounded-lg border p-4'
                    >
                      <div className='flex flex-wrap items-center justify-between gap-3'>
                        <div className='flex min-w-0 items-center gap-3'>
                          {!props.readOnly && (
                            <Checkbox
                              aria-label={t('Select {{name}}', {
                                name: group.group_name,
                              })}
                              checked={selected.has(group.group_name)}
                              disabled={disabled}
                              onCheckedChange={(checked) =>
                                setSelected((current) => {
                                  const next = new Set(current)
                                  if (checked) next.add(group.group_name)
                                  else next.delete(group.group_name)
                                  return next
                                })
                              }
                            />
                          )}
                          <div className='min-w-0'>
                            <div className='flex flex-wrap items-center gap-2'>
                              <p className='font-medium break-words'>
                                {group.group_name}
                              </p>
                              <Badge
                                variant='secondary'
                                className={
                                  status === 'visible'
                                    ? 'bg-success/10 text-success'
                                    : undefined
                                }
                              >
                                {visibilityLabels[status]}
                              </Badge>
                              {rowPlatform && (
                                <Badge variant='outline'>
                                  {apiKeyPlatformLabel(rowPlatform, t)}
                                </Badge>
                              )}
                            </div>
                            <p className='text-muted-foreground text-sm'>
                              {t('Base multiplier')}{' '}
                              {formatNumber(original.base_ratio, locale)}
                            </p>
                          </div>
                        </div>
                        <FormField
                          control={form.control}
                          name={`groups.${index}.enabled`}
                          render={({ field }) => (
                            <FormItem className='flex items-center gap-2'>
                              <FormControl>
                                <Switch
                                  checked={field.value}
                                  onCheckedChange={field.onChange}
                                  disabled={disabled}
                                />
                              </FormControl>
                              <FormLabel>{t('Enabled')}</FormLabel>
                            </FormItem>
                          )}
                        />
                      </div>
                      <div className='grid gap-4 sm:grid-cols-3'>
                        <TextField
                          control={form.control}
                          name={`groups.${index}.display_name`}
                          label={t('Display name')}
                        />
                        <TextField
                          control={form.control}
                          name={`groups.${index}.retail_ratio`}
                          label={t('Retail multiplier')}
                          type='number'
                          step='any'
                          required
                        />
                        <TextField
                          control={form.control}
                          name={`groups.${index}.sort_order`}
                          label={t('Sort order')}
                          type='number'
                        />
                      </div>
                      <TextField
                        control={form.control}
                        name={`groups.${index}.description`}
                        label={t('Description')}
                      />
                    </div>
                  )
                )}
                <div className='space-y-2'>
                  {tooManyChanges && (
                    <p className='text-destructive text-sm' role='alert'>
                      {t('Save at most {{count}} changed groups at a time.', {
                        count: maxSubsiteGroupBatchSize,
                      })}
                    </p>
                  )}
                  <Button
                    type='submit'
                    disabled={changeCount === 0 || tooManyChanges}
                  >
                    {t('Save changes')}
                  </Button>
                </div>
              </fieldset>
            </form>
          </Form>
        )}
      </CardContent>
      <ConfirmDialog
        open={publishReview !== null}
        onOpenChange={(open) => {
          if (!open && !update.isPending) setPublishReview(null)
        }}
        title={t('Review prices')}
        desc={t(
          'Confirm these retail multipliers before making the groups visible to users.'
        )}
        confirmText={t('Save changes')}
        isLoading={update.isPending}
        disabled={props.readOnly}
        handleConfirm={() => {
          if (publishReview && !props.readOnly) {
            update.mutate(publishReview.changes)
          }
        }}
      >
        <ul className='max-h-56 space-y-1 overflow-y-auto text-sm'>
          {publishReview?.newListings.map((group) => (
            <li
              key={group.group_name}
              className='flex items-baseline justify-between gap-3'
            >
              <span className='min-w-0 break-words'>{group.group_name}</span>
              <span className='shrink-0 tabular-nums'>
                {ratio.format(group.retail_ratio)}
              </span>
            </li>
          ))}
        </ul>
      </ConfirmDialog>
    </Card>
  )
}
