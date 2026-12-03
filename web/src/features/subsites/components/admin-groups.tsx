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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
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
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { getGroupRatios } from '@/features/channels/api'
import {
  apiKeyGroupPlatform,
  apiKeyPlatformLabel,
  rankGroupPlatforms,
} from '@/features/keys/lib/api-key-group-platforms'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  maxSubsiteGroupBatchSize as maxGroupBatchSize,
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteGroup,
  type SubsiteGroupImpact,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { TextField } from './text-field'

const policySchema = z.object({
  base_ratio: z.number().positive().max(100000),
  procurement_rate: z
    .string()
    .trim()
    .refine(
      (value) => value === '' || (Number(value) > 0 && Number(value) <= 100000),
      'Enter a multiplier greater than zero and no more than 100000.'
    ),
  authorized: z.boolean(),
})

function authorizationDraft(
  group: SubsiteGroup,
  authorized: boolean,
  baseRatio: number
): SubsiteGroup {
  const followsBase = group.create_only || group.configured === false
  return {
    ...group,
    authorized,
    base_ratio: baseRatio,
    enabled: authorized && (followsBase || group.enabled),
    retail_ratio: followsBase ? baseRatio : group.retail_ratio,
  }
}

export function AdminSubsiteGroups({
  site,
  groups,
}: {
  site: Subsite
  groups: SubsiteGroup[]
}) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [authorization, setAuthorization] = useState('all')
  const [visibility, setVisibility] = useState('all')
  const [platform, setPlatform] = useState('all')
  const [sort, setSort] = useState('default')
  const [bulkBase, setBulkBase] = useState('')
  const [confirmation, setConfirmation] = useState<{
    body: { groups: SubsiteGroup[] }
    impact: SubsiteGroupImpact[]
    action?: 'authorize' | 'revoke' | 'base'
  } | null>(null)
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const readOnly = site.status === 'closed'
  const available = useQuery({
    queryKey: ['group-ratios'],
    queryFn: getGroupRatios,
    staleTime: 60_000,
    enabled: !readOnly,
  })
  const configured = new Set(groups.map((group) => group.group_name))
  const newGroups: SubsiteGroup[] = readOnly
    ? []
    : Object.entries(available.data ?? {})
        .filter(([name]) => name !== 'auto' && !configured.has(name))
        .sort(([left], [right]) => left.localeCompare(right))
        .map(([name, ratio]) => ({
          group_name: name,
          display_name: '',
          description: '',
          authorized: false,
          enabled: false,
          base_ratio: ratio,
          retail_ratio: ratio,
          create_only: true,
        }))
  const sortedGroups = [...groups, ...newGroups]
  const groupPlatforms = new Map(
    sortedGroups.map((group) => [
      group.group_name,
      apiKeyGroupPlatform(group.group_name, {
        [group.group_name]: group.platform ?? '',
      }),
    ])
  )
  const platforms = rankGroupPlatforms(groupPlatforms.values(), t)
  const authorizedCount = groups.filter((group) => group.authorized).length
  const keyword = search.trim().toLowerCase()
  const searchId = /^#?\d+$/.test(keyword) ? keyword.replace(/^#/, '') : ''
  if (sort === 'name') {
    sortedGroups.sort((left, right) =>
      left.group_name.localeCompare(right.group_name)
    )
  } else if (sort === 'ratio') {
    sortedGroups.sort((left, right) => left.base_ratio - right.base_ratio)
  }
  const filtered = sortedGroups.filter((group) => {
    const visible = group.authorized && group.enabled
    return (
      (authorization === 'all' ||
        group.authorized === (authorization === 'authorized')) &&
      (visibility === 'all' || visible === (visibility === 'visible')) &&
      (platform === 'all' ||
        groupPlatforms.get(group.group_name) === platform) &&
      (!keyword ||
        group.group_name.toLowerCase().includes(keyword) ||
        group.display_name.toLowerCase().includes(keyword) ||
        (searchId !== '' && String(group.id ?? '').includes(searchId)))
    )
  })
  const filteredNames = new Set(filtered.map((group) => group.group_name))
  const canAuthorize = filtered.filter(
    (group) =>
      !group.authorized &&
      (!group.create_only ||
        (group.base_ratio > 0 && group.base_ratio <= 100000))
  )
  const canRevoke = filtered.filter((group) => group.authorized)
  const bulkBaseRatio = Number(bulkBase)
  const bulkBaseValid = bulkBaseRatio > 0 && bulkBaseRatio <= 100000
  const baseChanges = filtered.filter(
    (group) => !group.create_only && group.base_ratio !== bulkBaseRatio
  )
  const filtersActive = Boolean(
    keyword ||
    authorization !== 'all' ||
    visibility !== 'all' ||
    platform !== 'all'
  )
  const preview = useMutation({
    mutationFn: async (input: {
      groups: SubsiteGroup[]
      action?: 'authorize' | 'revoke' | 'base'
    }) => {
      const body = { groups: input.groups }
      const impact = await subsites.adminGroupImpact(site.id, body)
      setConfirmation({ body, impact: impact ?? [], action: input.action })
    },
  })
  const update = useMutation({
    mutationFn: async (body: { groups: SubsiteGroup[] }) => {
      const proof = await verification.authorize(site.id, 'groups_update', body)
      if (!proof) return false
      await subsites.adminGroups(site.id, proof)
      return true
    },
    onSuccess: async (saved, body) => {
      if (!saved) return
      setConfirmation(null)
      setBulkBase('')
      if (body.groups.some((group) => group.group_name === selected)) {
        setSelected(null)
      }
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const busy = preview.isPending || update.isPending || confirmation !== null

  function previewAuthorization(group: SubsiteGroup) {
    preview.mutate({ groups: [group] })
  }

  let actionSummary: string | undefined
  if (confirmation?.action === 'authorize') {
    actionSummary = t('Authorize filtered groups ({{count}})', {
      count: confirmation.body.groups.length,
    })
  } else if (confirmation?.action === 'revoke') {
    actionSummary = t('Revoke filtered authorizations ({{count}})', {
      count: confirmation.body.groups.length,
    })
  } else if (confirmation?.action === 'base') {
    actionSummary = t('Set filtered base multipliers ({{count}})', {
      count: confirmation.body.groups.length,
    })
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Group authorization')}</CardTitle>
        <CardDescription>
          {t('Newly authorized groups are enabled at the base multiplier.')}
        </CardDescription>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {sortedGroups.length > 0 && (
          <div className='grid gap-3 rounded-lg border p-3'>
            <ToggleGroup
              aria-label={t('Group authorization')}
              value={[authorization]}
              onValueChange={(values) => setAuthorization(values[0] ?? 'all')}
              variant='outline'
              size='sm'
              spacing={2}
              className='flex-wrap'
            >
              <ToggleGroupItem value='all'>
                {t('All')}{' '}
                <span className='tabular-nums'>{sortedGroups.length}</span>
              </ToggleGroupItem>
              <ToggleGroupItem value='authorized'>
                {t('Authorized')}{' '}
                <span className='tabular-nums'>{authorizedCount}</span>
              </ToggleGroupItem>
              <ToggleGroupItem value='unauthorized'>
                {t('Unauthorized')}{' '}
                <span className='tabular-nums'>
                  {sortedGroups.length - authorizedCount}
                </span>
              </ToggleGroupItem>
            </ToggleGroup>
            <div className='flex flex-wrap items-center gap-2'>
              <Input
                type='search'
                className='w-full sm:max-w-72'
                aria-label={t('Search groups...')}
                placeholder={t('Search groups...')}
                value={search}
                onChange={(event) => setSearch(event.currentTarget.value)}
              />
              <Select
                value={visibility}
                onValueChange={(value) => setVisibility(value ?? 'all')}
              >
                <SelectTrigger aria-label={t('Group visibility')}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('Group visibility')}</SelectItem>
                  <SelectItem value='visible'>{t('Visible')}</SelectItem>
                  <SelectItem value='hidden'>{t('Hidden')}</SelectItem>
                </SelectContent>
              </Select>
              <Select
                value={platform}
                onValueChange={(value) => setPlatform(value ?? 'all')}
              >
                <SelectTrigger aria-label={t('Platform')}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('All platforms')}</SelectItem>
                  {platforms.map(([value]) => (
                    <SelectItem key={value} value={value}>
                      {apiKeyPlatformLabel(value, t)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={sort}
                onValueChange={(value) => setSort(value ?? 'default')}
              >
                <SelectTrigger aria-label={t('Sort order')}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='default'>{t('Default order')}</SelectItem>
                  <SelectItem value='name'>{t('Group name')}</SelectItem>
                  <SelectItem value='ratio'>
                    {t('Lowest base multiplier first')}
                  </SelectItem>
                </SelectContent>
              </Select>
              {filtersActive && (
                <Button
                  size='sm'
                  variant='ghost'
                  onClick={() => {
                    setSearch('')
                    setAuthorization('all')
                    setVisibility('all')
                    setPlatform('all')
                    setSort('default')
                  }}
                >
                  {t('Clear filters')}
                </Button>
              )}
            </div>
            {!readOnly && filtersActive && (
              <div className='flex flex-wrap items-center gap-2'>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={
                    busy ||
                    canAuthorize.length === 0 ||
                    canAuthorize.length > maxGroupBatchSize
                  }
                  onClick={() =>
                    preview.mutate({
                      groups: canAuthorize.map((group) =>
                        authorizationDraft(group, true, group.base_ratio)
                      ),
                      action: 'authorize',
                    })
                  }
                >
                  {t('Authorize filtered groups ({{count}})', {
                    count: canAuthorize.length,
                  })}
                </Button>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={
                    busy ||
                    canRevoke.length === 0 ||
                    canRevoke.length > maxGroupBatchSize
                  }
                  onClick={() =>
                    preview.mutate({
                      groups: canRevoke.map((group) =>
                        authorizationDraft(group, false, group.base_ratio)
                      ),
                      action: 'revoke',
                    })
                  }
                >
                  {t('Revoke filtered authorizations ({{count}})', {
                    count: canRevoke.length,
                  })}
                </Button>
                <Input
                  type='number'
                  step='any'
                  aria-label={t('Base multiplier for filtered groups')}
                  placeholder={t('Base multiplier')}
                  aria-invalid={bulkBase !== '' && !bulkBaseValid}
                  className='w-36'
                  value={bulkBase}
                  disabled={busy}
                  onChange={(event) => setBulkBase(event.currentTarget.value)}
                />
                <Button
                  size='sm'
                  variant='outline'
                  disabled={
                    busy ||
                    !bulkBaseValid ||
                    baseChanges.length === 0 ||
                    baseChanges.length > maxGroupBatchSize
                  }
                  onClick={() =>
                    preview.mutate({
                      groups: baseChanges.map((group) =>
                        authorizationDraft(
                          group,
                          group.authorized,
                          bulkBaseRatio
                        )
                      ),
                      action: 'base',
                    })
                  }
                >
                  {t('Set filtered base multipliers ({{count}})', {
                    count: baseChanges.length,
                  })}
                </Button>
                {filtered.length > maxGroupBatchSize && (
                  <p className='text-muted-foreground w-full text-xs'>
                    {t(
                      'Narrow the filters to update at most {{count}} groups at a time.',
                      { count: maxGroupBatchSize }
                    )}
                  </p>
                )}
              </div>
            )}
          </div>
        )}
        {sortedGroups.length === 0 && !available.isLoading && (
          <EmptyState
            title={t('No groups assigned to this subsite')}
            className='min-h-24'
          />
        )}
        {sortedGroups.length > 0 && filtered.length === 0 && (
          <EmptyState
            title={t('No groups match your filters')}
            className='min-h-24'
          />
        )}
        {sortedGroups.map((group) => {
          const visible = filteredNames.has(group.group_name)
          if (group.create_only && selected !== group.group_name) {
            if (!visible) return null
            return (
              <div
                key={group.group_name}
                className='flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3'
              >
                <div className='flex flex-wrap items-center gap-2'>
                  <span className='font-medium break-all'>
                    {group.group_name}
                  </span>
                  <Badge variant='secondary'>{t('Not configured')}</Badge>
                </div>
                <Button
                  size='sm'
                  variant='outline'
                  disabled={busy}
                  onClick={() => setSelected(group.group_name)}
                >
                  {t('Configure')}
                </Button>
              </div>
            )
          }
          return (
            <div key={group.group_name} hidden={!visible}>
              <GroupAuthorizationForm
                group={group}
                readOnly={readOnly}
                busy={busy}
                newGroup={group.create_only}
                onSubmit={previewAuthorization}
              />
            </div>
          )
        })}
      </CardContent>
      <GroupPricingImpactDialog
        open={confirmation !== null && !verification.isActive}
        impact={confirmation?.impact ?? []}
        isLoading={update.isPending}
        onOpenChange={(open) => {
          if (!open && !update.isPending) setConfirmation(null)
        }}
        handleConfirm={() => {
          if (confirmation) update.mutate(confirmation.body)
        }}
      >
        {confirmation && actionSummary && (
          <p className='text-sm'>
            {actionSummary}
            {' · '}
            <span className='break-words'>
              {confirmation.body.groups
                .map((group) => group.group_name)
                .join(', ')}
            </span>
          </p>
        )}
      </GroupPricingImpactDialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}

function GroupAuthorizationForm({
  group,
  readOnly,
  newGroup = false,
  busy,
  onSubmit,
}: {
  group: SubsiteGroup
  readOnly: boolean
  newGroup?: boolean
  busy: boolean
  onSubmit: (group: SubsiteGroup) => void
}) {
  const { t } = useTranslation()
  const form = useForm({
    resolver: zodResolver(policySchema),
    values: {
      base_ratio: group.base_ratio,
      procurement_rate: group.procurement_rate?.toString() ?? '',
      authorized: newGroup || group.authorized,
    },
  })
  return (
    <div className='grid gap-3 rounded-lg border p-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='font-medium break-all'>{group.group_name}</span>
        {newGroup ? (
          <Badge variant='secondary'>{t('Not configured')}</Badge>
        ) : (
          <SubsiteStatusBadge
            status={group.authorized && group.enabled ? 'active' : 'disabled'}
          />
        )}
        {!newGroup && (
          <>
            <Badge variant='outline'>
              {t('Commission')} · {t(group.commission_eligible ? 'Yes' : 'No')}
            </Badge>
            <Badge variant='outline'>
              {t('Consumption rebate')} · {t(group.rebate_eligible ? 'Yes' : 'No')}
            </Badge>
          </>
        )}
      </div>
      <Form {...form}>
        <form
          onSubmit={form.handleSubmit((input) => {
            onSubmit({
              ...authorizationDraft(group, input.authorized, input.base_ratio),
              procurement_rate: input.procurement_rate
                ? Number(input.procurement_rate)
                : null,
            })
          })}
        >
          <fieldset
            className='flex flex-wrap items-end gap-4'
            disabled={readOnly || busy}
          >
            <TextField
              control={form.control}
              name='base_ratio'
              label={t('Base multiplier')}
              type='number'
              step='any'
              required
            />
            <TextField
              control={form.control}
              name='procurement_rate'
              label={t('Procurement multiplier')}
            />
            <FormField
              control={form.control}
              name='authorized'
              render={({ field }) => (
                <FormItem className='flex h-8 items-center gap-2'>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                      disabled={readOnly || busy}
                    />
                  </FormControl>
                  <FormLabel>{t('Authorized')}</FormLabel>
                </FormItem>
              )}
            />
            {!readOnly && (
              <Button
                type='submit'
                disabled={!newGroup && !form.formState.isDirty}
              >
                {t('Save changes')}
              </Button>
            )}
          </fieldset>
        </form>
      </Form>
    </div>
  )
}

export function GroupPricingImpactDialog(props: {
  open: boolean
  impact: SubsiteGroupImpact[]
  isLoading: boolean
  onOpenChange: (open: boolean) => void
  handleConfirm: () => void
  children?: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const ratio = new Intl.NumberFormat(locale, { maximumFractionDigits: 20 })
  const { impact, children, ...dialog } = props
  return (
    <ConfirmDialog
      {...dialog}
      title={t('Group pricing impact')}
      desc={t(
        'Review the subsite groups and user prices affected by this change.'
      )}
      confirmText={t('Save changes')}
    >
      <div className='max-h-72 space-y-2 overflow-auto text-sm'>
        {children}
        {impact.length === 0 && (
          <p className='text-muted-foreground'>
            {t('No existing quotes are affected.')}
          </p>
        )}
        {impact.map((item) => (
          <div
            className='grid gap-1 rounded-md border px-3 py-2'
            key={`${item.site_id}:${item.group_id}`}
          >
            <div className='flex flex-wrap items-center gap-2'>
              <span className='font-medium break-all'>{item.group_name}</span>
              <span className='text-muted-foreground'>#{item.site_id}</span>
              {item.will_disable && <SubsiteStatusBadge status='disabled' />}
            </div>
            <div>
              {t('Base multiplier')} {ratio.format(item.current_base_ratio)} →{' '}
              {ratio.format(item.next_base_ratio)}
            </div>
            <div>
              {t('Retail multiplier')} {ratio.format(item.retail_ratio)}
            </div>
            <div>
              {t('Affected user prices')}{' '}
              {formatNumber(item.affected_user_count, locale)}
            </div>
            {Boolean(item.affected_user_ids?.length) && (
              <p className='text-muted-foreground break-all'>
                {t('User ID')} {item.affected_user_ids?.join(', ')}
              </p>
            )}
          </div>
        ))}
      </div>
    </ConfirmDialog>
  )
}
