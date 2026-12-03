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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Layers, Plus, Server } from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { MultiSelect } from '@/components/multi-select'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import type { ComboboxInputOption } from '@/components/ui/combobox-input'
import { Form } from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { ChannelTypeLogo } from '@/features/channels/components/channel-type-badge'
import { PLATFORM_TYPE_OPTIONS } from '@/features/keys/lib/api-key-group-platforms'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { getServerErrorStatus } from '@/lib/server-error-message'

import { useSubsiteVerification } from '../lib/use-subsite-verification'
import {
  supply,
  supplyKey,
  type SupplyAccount,
  type SupplyAccountInput,
  type SupplyGroup,
  type SupplyGroupInput,
} from '../supply-api'
import { GroupAccountsDialog } from './group-accounts-dialog'
import { TextField } from './text-field'

// 旧平台标识用于账号与分组关联，也是已保存密钥的加密上下文。
const legacyPlatformValues = new Map([
  [1, 'openai'],
  [14, 'anthropic'],
  [24, 'gemini'],
])
const supplyPlatforms = new Map(
  PLATFORM_TYPE_OPTIONS.map((option) => [
    legacyPlatformValues.get(option.value) ?? String(option.value),
    option,
  ])
)

type Selection =
  | { kind: 'group'; row?: SupplyGroup }
  | { kind: 'account'; row?: SupplyAccount }
type RemoveSelection = {
  kind: 'group' | 'account'
  row: SupplyGroup | SupplyAccount
}

const editorSchema = z.object({
  name: z.string().trim().min(1, 'Required'),
  description: z
    .string()
    .refine(
      (value) => [...value].length <= 512 && !/\p{Cc}/u.test(value),
      'Enter up to 512 characters without control characters.'
    ),
  platform: z
    .string()
    .refine((value) => supplyPlatforms.has(value), 'Required'),
  enabled: z.boolean(),
  billing_mode: z.enum(['balance_only', 'bonus_only']),
  ratio: z.number().positive('Invalid group settings'),
  base_url: z.string().trim(),
  api_key: z.string().trim(),
  group_ids: z.array(z.number().int().positive()),
})
type FormValues = z.infer<typeof editorSchema>

type SupplyPanelProps = {
  siteId: number
  readOnly?: boolean
  admin?: boolean
}

export function SubsiteSelfOperated(props: SupplyPanelProps) {
  return (
    <SupplyPanel
      key={[props.siteId, Boolean(props.readOnly), Boolean(props.admin)].join(
        ':'
      )}
      {...props}
    />
  )
}

function SupplyPanel(props: SupplyPanelProps) {
  const { t, i18n } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const query = useQuery({
    queryKey: supplyKey(props.siteId, props.admin),
    queryFn: ({ signal }) => supply.list(props.siteId, signal, props.admin),
  })
  const [tab, setTab] = useState<'group' | 'account'>('group')
  const [search, setSearch] = useState('')
  const [platform, setPlatform] = useState('')
  const [status, setStatus] = useState('')
  const [editor, setEditor] = useState<Selection | null>(null)
  const [linkEditor, setLinkEditor] = useState<{
    group: SupplyGroup
    accounts: SupplyAccount[]
  } | null>(null)
  const [removing, setRemoving] = useState<RemoveSelection | null>(null)
  const [busy, setBusy] = useState(false)
  const lock = useRef(false)
  const platformOptions = useMemo(
    () =>
      Array.from(supplyPlatforms, ([value, option]) => ({
        value,
        label: t(option.label),
        icon: <ChannelTypeLogo type={option.value} size={16} />,
      })),
    [t]
  )

  if (query.isPending) return <LoadingState />
  if (query.isError) return <ErrorState onRetry={() => void query.refetch()} />
  const groups = query.data.groups ?? []
  const accounts = query.data.accounts ?? []
  const groupsById = new Map(groups.map((group) => [group.id, group]))
  const accountCounts = new Map<number, { enabled: number; total: number }>()
  for (const account of accounts) {
    for (const groupId of account.group_ids ?? []) {
      const count = accountCounts.get(groupId) ?? { enabled: 0, total: 0 }
      count.total++
      if (account.enabled && !account.admin_disabled) count.enabled++
      accountCounts.set(groupId, count)
    }
  }
  const needle = search.trim().toLowerCase()
  const searchLabel =
    tab === 'group' ? t('Search groups by name or description') : t('Search')
  const matches = (row: SupplyAccount | SupplyGroup) =>
    (!platform || row.platform === platform) &&
    (!status ||
      (row.enabled && !row.admin_disabled) === (status === 'enabled')) &&
    (row.name.toLowerCase().includes(needle) ||
      ('description' in row &&
        row.description?.toLowerCase().includes(needle)) ||
      ('base_url' in row && row.base_url.toLowerCase().includes(needle)))
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const ratioFormat = new Intl.NumberFormat(locale, {
    maximumSignificantDigits: 17,
  })
  const modeName = (mode: SupplyGroup['billing_mode']) =>
    mode === 'balance_only' ? t('Personal balance') : t('Subsite bonus balance')
  const platformCell = (row: SupplyGroup | SupplyAccount) => {
    const option = supplyPlatforms.get(row.platform)
    return (
      <span className='inline-flex items-center gap-1.5 whitespace-nowrap'>
        <ChannelTypeLogo type={option?.value ?? 0} size={16} />
        {option ? t(option.label) : row.platform}
      </span>
    )
  }
  const groupColumns: StaticDataTableColumn<SupplyGroup>[] = [
    {
      id: 'name',
      header: t('Group name'),
      cell: (row) => (
        <div className='grid max-w-sm gap-0.5'>
          <span>{row.name}</span>
          {row.description && (
            <span className='text-muted-foreground text-xs wrap-anywhere whitespace-normal'>
              {row.description}
            </span>
          )}
        </div>
      ),
    },
    {
      id: 'platform',
      header: t('Platform'),
      cell: platformCell,
    },
    {
      id: 'mode',
      header: t('Funding mode'),
      cell: (row) => modeName(row.billing_mode),
    },
    {
      id: 'ratio',
      header: t('Ratio'),
      cell: (row) => ratioFormat.format(row.ratio),
    },
    {
      id: 'accounts',
      header: t('Linked accounts'),
      cell: (row) => {
        const counts = accountCounts.get(row.id)
        return t('{{enabled}} enabled / {{total}} linked', {
          enabled: formatNumber(counts?.enabled ?? 0, locale),
          total: formatNumber(counts?.total ?? 0, locale),
        })
      },
    },
  ]
  const accountColumns: StaticDataTableColumn<SupplyAccount>[] = [
    { id: 'name', header: t('Name'), cell: (row) => row.name },
    {
      id: 'platform',
      header: t('Platform'),
      cell: platformCell,
    },
    {
      id: 'url',
      header: t('API Base URL'),
      cell: (row) => (
        <span className='break-all whitespace-normal'>{row.base_url}</span>
      ),
    },
    {
      id: 'groups',
      header: t('Groups'),
      cell: (row) => (
        <div className='flex max-w-md flex-wrap gap-1'>
          {(row.group_ids ?? []).map((id) => (
            <Badge key={id} variant='outline'>
              {groupsById.get(id)?.name ?? id}
            </Badge>
          ))}
          {!row.group_ids?.length && '—'}
        </div>
      ),
    },
  ]
  const statusColumn: StaticDataTableColumn<SupplyGroup | SupplyAccount> = {
    id: 'status',
    header: t('Status'),
    cell: (row) => (
      <div className='flex flex-wrap gap-1'>
        <Badge
          variant={row.enabled && !row.admin_disabled ? 'secondary' : 'outline'}
        >
          {row.enabled && !row.admin_disabled ? t('Enabled') : t('Disabled')}
        </Badge>
        {row.admin_disabled && (
          <Badge variant='outline'>{t('Disabled by platform')}</Badge>
        )}
      </div>
    ),
  }
  groupColumns.push(statusColumn)
  accountColumns.push(statusColumn)
  if (props.admin) {
    const ownerStatus: StaticDataTableColumn<SupplyGroup | SupplyAccount> = {
      id: 'owner-status',
      header: t('Owner setting'),
      cell: (row) => (row.enabled ? t('Enabled') : t('Disabled')),
    }
    groupColumns.push(ownerStatus)
    accountColumns.push(ownerStatus)
  }
  function actions(
    selection: Selection & { row: SupplyGroup | SupplyAccount }
  ) {
    if (props.admin) {
      return (
        <Button
          size='sm'
          variant='outline'
          disabled={busy}
          onClick={() => void moderate(selection)}
        >
          {selection.row.admin_disabled
            ? t('Lift platform restriction')
            : t('Disable for this subsite')}
        </Button>
      )
    }
    const hasRestrictedGroup =
      selection.kind === 'account' &&
      selection.row.group_ids.some((id) => groupsById.get(id)?.admin_disabled)
    return (
      <div className='flex gap-2'>
        {selection.kind === 'group' && (
          <Button
            size='sm'
            variant='outline'
            disabled={busy || selection.row.admin_disabled}
            onClick={() =>
              setLinkEditor({
                group: selection.row,
                accounts: accounts.filter(
                  (account) => account.platform === selection.row.platform
                ),
              })
            }
          >
            {t('Manage linked accounts')}
          </Button>
        )}
        <Button
          size='sm'
          variant='outline'
          disabled={busy || selection.row.admin_disabled}
          onClick={() => setEditor(selection)}
        >
          {t('Edit')}
        </Button>
        <Button
          size='sm'
          variant='ghost'
          disabled={busy || selection.row.admin_disabled || hasRestrictedGroup}
          title={hasRestrictedGroup ? t('Disabled by platform') : undefined}
          onClick={() =>
            setRemoving({ kind: selection.kind, row: selection.row })
          }
        >
          {t('Delete')}
        </Button>
      </div>
    )
  }
  if (!props.readOnly) {
    groupColumns.push({
      id: 'actions',
      header: t('Actions'),
      cell: (row) => actions({ kind: 'group', row }),
    })
    accountColumns.push({
      id: 'actions',
      header: t('Actions'),
      cell: (row) => actions({ kind: 'account', row }),
    })
  }

  async function moderate({ kind, row }: RemoveSelection) {
    if (!props.admin || lock.current || props.readOnly) return
    lock.current = true
    setBusy(true)
    try {
      const input = { enabled: row.admin_disabled, version: row.version }
      const proof = await verification.authorize(
        props.siteId,
        'supply_' + kind + '_status/' + row.id,
        input,
        {
          description: row.name,
          title: row.admin_disabled
            ? t('Lift platform restriction')
            : t('Disable for this subsite'),
        }
      )
      if (!proof) return
      await supply.setStatus(props.siteId, kind, row.id, proof)
      toast.success(t('Saved successfully'))
    } catch (error) {
      handleServerError(error, t('Please try again later.'))
    } finally {
      await Promise.all(
        [true, false].map((admin) =>
          client.invalidateQueries({
            queryKey: supplyKey(props.siteId, admin),
            exact: true,
          })
        )
      )
      lock.current = false
      setBusy(false)
    }
  }

  async function save(selection: Selection, values: FormValues) {
    if (lock.current || props.readOnly || props.admin) return
    lock.current = true
    setBusy(true)
    try {
      const { name, platform, enabled } = values
      const row = selection.row
      const version = row?.version ?? 0
      if (selection.kind === 'group') {
        const input: SupplyGroupInput = {
          name,
          description: values.description.trim(),
          platform,
          billing_mode: row?.billing_mode ?? values.billing_mode,
          ratio: values.ratio,
          enabled,
          version,
        }
        const action = row
          ? 'supply_group_update/' + row.id
          : 'supply_group_create'
        const proof = await verification.authorize(props.siteId, action, input)
        if (!proof) return
        await supply.saveGroup(props.siteId, row?.id, proof)
      } else {
        const input: SupplyAccountInput = {
          name,
          platform,
          base_url: values.base_url,
          api_key: values.api_key,
          group_ids: values.group_ids,
          enabled,
          version,
        }
        const action = row
          ? 'supply_account_update/' + row.id
          : 'supply_account_create'
        // 凭据只存在本次提交的表单和请求中，避免进入 React Query 的变更缓存。
        const proof = await verification.authorize(props.siteId, action, input)
        if (!proof) return
        await supply.saveAccount(props.siteId, row?.id, proof)
      }
      setEditor(null)
      toast.success(t('Saved successfully'))
      await client.invalidateQueries({
        queryKey: supplyKey(props.siteId),
        exact: true,
      })
    } catch (error) {
      handleServerError(error, t('Please try again later.'))
      if (getServerErrorStatus(error) === 409) {
        await client.invalidateQueries({
          queryKey: supplyKey(props.siteId),
          exact: true,
        })
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  async function remove() {
    if (!removing || lock.current || props.readOnly || props.admin) return
    lock.current = true
    setBusy(true)
    const { kind, row } = removing
    setRemoving(null)
    try {
      const action = 'supply_' + kind + '_delete/' + row.id
      const proof = await verification.authorize(props.siteId, action, {
        version: row.version,
      })
      if (!proof) return
      if (kind === 'group') {
        await supply.removeGroup(props.siteId, row.id, proof)
      } else {
        await supply.removeAccount(props.siteId, row.id, proof)
      }
      toast.success(t('Deleted successfully'))
      await client.invalidateQueries({
        queryKey: supplyKey(props.siteId),
        exact: true,
      })
    } catch (error) {
      handleServerError(error, t('Please try again later.'))
      if (getServerErrorStatus(error) === 409) {
        await client.invalidateQueries({
          queryKey: supplyKey(props.siteId),
          exact: true,
        })
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  async function saveGroupAccounts(
    previousIds: number[],
    selectedIds: number[]
  ) {
    if (!linkEditor || lock.current || props.readOnly || props.admin) return
    lock.current = true
    setBusy(true)
    const { group } = linkEditor
    try {
      const proof = await verification.authorize(
        props.siteId,
        `supply_group_accounts/${group.id}`,
        {
          version: group.version,
          previous_account_ids: previousIds,
          account_ids: selectedIds,
        },
        { title: t('Manage linked accounts'), description: group.name }
      )
      if (!proof) return
      await supply.setGroupAccounts(props.siteId, group.id, proof)
      setLinkEditor(null)
      toast.success(t('Saved successfully'))
      await client.invalidateQueries({
        queryKey: ['subsites', 'supply', props.siteId],
      })
    } catch (error) {
      handleServerError(error, t('Please try again later.'))
      const status = getServerErrorStatus(error)
      if (status === 409 || status === 403 || status === 404) {
        setLinkEditor(null)
        await query.refetch()
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  let emptyLabel =
    tab === 'group' ? t('No self-operated groups') : t('No upstream accounts')
  if (search || status || platform) emptyLabel = t('No matching items')
  const empty = (
    <EmptyState
      title={emptyLabel}
      icon={tab === 'group' ? Layers : Server}
      className='min-h-36'
    />
  )
  return (
    <Tabs
      value={tab}
      onValueChange={(value) => {
        if (value !== 'group' && value !== 'account') return
        setTab(value)
        setSearch('')
        setPlatform('')
        setStatus('')
      }}
    >
      <TabsList>
        <TabsTrigger value='group'>
          <Layers aria-hidden />
          {t('Self-operated groups')}
        </TabsTrigger>
        <TabsTrigger value='account'>
          <Server aria-hidden />
          {t('Upstream accounts')}
        </TabsTrigger>
      </TabsList>
      <Card>
        <CardHeader>
          <div className='flex flex-wrap items-center justify-between gap-3'>
            <CardTitle>
              {tab === 'group'
                ? t('Self-operated groups')
                : t('Upstream accounts')}
            </CardTitle>
            {!props.readOnly && !props.admin && (
              <Button
                size='sm'
                disabled={busy}
                onClick={() => setEditor({ kind: tab })}
              >
                <Plus aria-hidden />
                {tab === 'group'
                  ? t('Create self-operated group')
                  : t('Add upstream account')}
              </Button>
            )}
          </div>
          <CardDescription>
            {t(
              'A self-operated group uses the subsite owner’s upstream accounts. The owner pays the upstream provider for usage.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='grid gap-3'>
          <div className='grid gap-2 sm:grid-cols-[minmax(12rem,1fr)_auto_auto]'>
            <Input
              type='search'
              value={search}
              aria-label={searchLabel}
              placeholder={searchLabel}
              onChange={(event) => setSearch(event.currentTarget.value)}
            />
            <Combobox
              aria-label={t('Platform')}
              value={platform}
              options={[
                { value: '', label: t('All platforms') },
                ...platformOptions,
              ]}
              onValueChange={(value) => setPlatform(value ?? '')}
              className='w-full sm:w-52'
              showSelectedIcon
            />
            <NativeSelect
              aria-label={t('Status')}
              value={status}
              onChange={(event) => setStatus(event.currentTarget.value)}
            >
              <NativeSelectOption value=''>
                {t('All statuses')}
              </NativeSelectOption>
              <NativeSelectOption value='enabled'>
                {t('Enabled')}
              </NativeSelectOption>
              <NativeSelectOption value='disabled'>
                {t('Disabled')}
              </NativeSelectOption>
            </NativeSelect>
          </div>
          <TabsContent value='group'>
            <StaticDataTable
              columns={groupColumns}
              data={groups.filter(matches)}
              getRowKey={(row) => row.id}
              emptyContent={empty}
            />
          </TabsContent>
          <TabsContent value='account'>
            <StaticDataTable
              columns={accountColumns}
              data={accounts.filter(matches)}
              getRowKey={(row) => row.id}
              emptyContent={empty}
            />
          </TabsContent>
        </CardContent>
      </Card>
      {editor && !props.readOnly && !props.admin && (
        <SupplyEditor
          selection={editor}
          groups={groups}
          platformOptions={platformOptions}
          busy={busy}
          verifying={verification.isActive}
          onClose={() => setEditor(null)}
          onSave={(values) => save(editor, values)}
        />
      )}
      {linkEditor && !props.readOnly && !props.admin && (
        <GroupAccountsDialog
          group={linkEditor.group}
          accounts={linkEditor.accounts}
          busy={busy}
          verifying={verification.isActive}
          onClose={() => setLinkEditor(null)}
          onSave={saveGroupAccounts}
        />
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null)
        }}
        title={t('Delete')}
        desc={t('Delete {{name}}?', { name: removing?.row.name ?? '' })}
        destructive
        confirmText={t('Delete')}
        isLoading={busy}
        handleConfirm={() => void remove()}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </Tabs>
  )
}

function SupplyEditor(props: {
  selection: Selection
  groups: SupplyGroup[]
  platformOptions: ComboboxInputOption[]
  busy: boolean
  verifying: boolean
  onClose: () => void
  onSave: (values: FormValues) => Promise<void>
}) {
  const { t } = useTranslation()
  const id = useId()
  const group =
    props.selection.kind === 'group' ? props.selection.row : undefined
  const account =
    props.selection.kind === 'account' ? props.selection.row : undefined
  const isGroup = props.selection.kind === 'group'
  const form = useForm<FormValues>({
    resolver: zodResolver(editorSchema),
    defaultValues: {
      name: props.selection.row?.name ?? '',
      description: group?.description ?? '',
      platform: props.selection.row?.platform ?? 'openai',
      enabled: props.selection.row?.enabled ?? true,
      billing_mode: group?.billing_mode ?? 'balance_only',
      ratio: group?.ratio ?? 1,
      base_url: account?.base_url ?? '',
      api_key: '',
      group_ids: account?.group_ids ?? [],
    },
  })
  const [platform, selectedGroups, enabled, baseURL] = useWatch({
    control: form.control,
    name: ['platform', 'group_ids', 'enabled', 'base_url'],
  })
  const groups = props.groups.filter(
    (item) => item.platform === platform && !item.admin_disabled
  )
  const restrictedGroups = props.groups.filter(
    (item) => item.admin_disabled && account?.group_ids.includes(item.id)
  )
  const restrictedIds = restrictedGroups.map((item) => item.id)
  const needsKey =
    !account?.has_api_key ||
    account.platform !== platform ||
    account.base_url !== baseURL.trim()
  let title = props.selection.row
    ? t('Edit upstream account')
    : t('Add upstream account')
  if (isGroup) {
    title = group
      ? t('Edit self-operated group')
      : t('Create self-operated group')
  }
  async function submit(values: FormValues) {
    if (!isGroup) {
      let url: URL
      try {
        url = new URL(values.base_url)
      } catch {
        form.setError(
          'base_url',
          { message: 'Enter a valid HTTPS URL.' },
          { shouldFocus: true }
        )
        return
      }
      if (
        url.protocol !== 'https:' ||
        url.username ||
        url.password ||
        url.search ||
        url.hash
      ) {
        form.setError(
          'base_url',
          { message: 'Enter a valid HTTPS URL.' },
          { shouldFocus: true }
        )
        return
      }
      if (needsKey && !values.api_key) {
        form.setError('api_key', { message: 'Required' }, { shouldFocus: true })
        return
      }
    }
    await props.onSave(values)
  }
  return (
    <Dialog
      open={!props.verifying}
      title={title}
      onOpenChange={(open) => {
        if (!open && !props.busy) props.onClose()
      }}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            disabled={props.busy}
            onClick={props.onClose}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form={id} disabled={props.busy}>
            {t('Save changes')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form id={id} onSubmit={form.handleSubmit(submit)}>
          <fieldset disabled={props.busy} className='grid min-w-0 gap-4'>
            <TextField
              control={form.control}
              name='name'
              label={isGroup ? t('Group name') : t('Name')}
              required
            />
            {isGroup && (
              <TextField
                control={form.control}
                name='description'
                label={t('Description')}
              />
            )}
            <div className='grid gap-1.5'>
              <Label htmlFor={id + '-platform'}>{t('Platform')}</Label>
              <Combobox
                id={id + '-platform'}
                options={props.platformOptions}
                value={platform}
                showSelectedIcon
                disabled={props.busy || restrictedGroups.length !== 0}
                onValueChange={(value) => {
                  if (!value || value === platform) return
                  form.setValue('platform', value, { shouldDirty: true })
                  form.setValue('group_ids', [], { shouldDirty: true })
                }}
              />
            </div>
            {isGroup ? (
              <div className='grid gap-4 sm:grid-cols-2'>
                <div className='grid gap-1.5'>
                  <Label htmlFor={id + '-mode'}>{t('Funding mode')}</Label>
                  <NativeSelect
                    id={id + '-mode'}
                    {...form.register('billing_mode')}
                    disabled={group != null}
                    aria-describedby={
                      group ? id + '-mode-description' : undefined
                    }
                  >
                    <NativeSelectOption value='balance_only'>
                      {t('Personal balance')}
                    </NativeSelectOption>
                    <NativeSelectOption value='bonus_only'>
                      {t('Subsite bonus balance')}
                    </NativeSelectOption>
                  </NativeSelect>
                  {group && (
                    <p
                      id={id + '-mode-description'}
                      className='text-muted-foreground text-xs'
                    >
                      {t('Create a new group to use a different funding source.')}
                    </p>
                  )}
                </div>
                <TextField
                  control={form.control}
                  name='ratio'
                  type='number'
                  step='any'
                  label={t('Ratio')}
                  required
                />
              </div>
            ) : (
              <>
                <TextField
                  control={form.control}
                  name='base_url'
                  type='url'
                  label={t('API Base URL')}
                  required
                  placeholder='https://api.example.com'
                />
                <TextField
                  control={form.control}
                  name='api_key'
                  type='password'
                  label={t('API Key')}
                  required={needsKey}
                  placeholder={
                    needsKey
                      ? undefined
                      : t('Leave blank to keep the current API key.')
                  }
                />
                <div className='grid gap-1.5'>
                  <Label htmlFor={id + '-groups'}>{t('Select groups')}</Label>
                  {restrictedGroups.map((item) => (
                    <Badge key={item.id} variant='outline'>
                      {item.name} · {t('Disabled by platform')}
                    </Badge>
                  ))}
                  <MultiSelect
                    id={id + '-groups'}
                    selected={selectedGroups
                      .filter((key) => !restrictedIds.includes(key))
                      .map(String)}
                    options={groups.map((item) => ({
                      value: String(item.id),
                      label: item.name,
                    }))}
                    onChange={(ids) =>
                      form.setValue(
                        'group_ids',
                        [...restrictedIds, ...ids.map(Number)],
                        { shouldDirty: true }
                      )
                    }
                    placeholder={
                      groups.length
                        ? t('Select groups')
                        : t('No groups available for this platform')
                    }
                    disabled={props.busy || !groups.length}
                    maxVisibleChips={5}
                  />
                </div>
              </>
            )}
            <div className='flex items-center gap-2'>
              <Switch
                id={id + '-enabled'}
                checked={enabled}
                disabled={props.busy}
                onCheckedChange={(checked) =>
                  form.setValue('enabled', checked, { shouldDirty: true })
                }
              />
              <Label htmlFor={id + '-enabled'}>{t('Enabled')}</Label>
            </div>
          </fieldset>
        </form>
      </Form>
    </Dialog>
  )
}
