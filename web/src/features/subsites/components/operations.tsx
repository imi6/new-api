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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatTimestamp } from '@/lib/format'

import {
  subsiteKeys,
  subsites,
  type SubsiteGroup,
  type SubsiteUser,
  type SubsiteUserGroup,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

export function SubsiteUsers({
  siteId,
  groups,
  readOnly,
}: {
  siteId: number
  groups: SubsiteGroup[]
  readOnly: boolean
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [search, setSearch] = useState('')
  const [username, setUsername] = useState('')
  const [manage, setManage] = useState<SubsiteUser | null>(null)
  const [keyUser, setKeyUser] = useState<SubsiteUser | null>(null)
  const [statusTarget, setStatusTarget] = useState<SubsiteUser | null>(null)
  const [resetTarget, setResetTarget] = useState<SubsiteUser | null>(null)
  const params = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    username,
  }
  const list = useQuery({
    queryKey: subsiteKeys.users(siteId, params),
    queryFn: ({ signal }) => subsites.users(siteId, params, signal),
    placeholderData: keepPreviousData,
  })
  const changeStatus = useMutation({
    mutationFn: async (target: SubsiteUser) => {
      const proof = await verification.authorize(siteId, 'user_status', {
        user_id: target.id,
        status: target.status === 1 ? 2 : 1,
      })
      if (!proof) return false
      await subsites.saveUserStatus(siteId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setStatusTarget(null)
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const statusLabel =
    statusTarget?.status === 1 ? t('Disable user') : t('Enable user')
  const resetEmail = useMutation({
    mutationFn: async (target: SubsiteUser) => {
      const proof = await verification.authorize(
        siteId,
        `user_reset_email/${target.id}`,
        {}
      )
      if (!proof) return false
      await subsites.sendUserResetEmail(siteId, target.id, proof)
      return true
    },
    onSuccess: (sent) => {
      if (!sent) return
      setResetTarget(null)
      toast.success(t('Reset email sent'))
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Users')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        <form
          className='flex max-w-sm gap-2'
          onSubmit={(event) => {
            event.preventDefault()
            setUsername(search.trim())
            setPagination((current) => ({ ...current, pageIndex: 0 }))
          }}
        >
          <Input
            value={search}
            onChange={(event) => setSearch(event.currentTarget.value)}
            placeholder={t('Username')}
            aria-label={t('Username')}
          />
          <Button type='submit' variant='outline'>
            {t('Search')}
          </Button>
        </form>
        {list.isPending && <LoadingState />}
        {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
        {list.isSuccess && (
          <SubsiteTable
            page={list.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={list.isFetching}
            columns={[
              { id: 'id', header: t('User ID'), cell: (row) => row.id },
              {
                id: 'username',
                header: t('Username'),
                cell: (row) => row.username,
              },
              {
                id: 'name',
                header: t('Display name'),
                cell: (row) => row.display_name || '—',
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) => (
                  <SubsiteStatusBadge
                    status={row.status === 1 ? 'active' : 'disabled'}
                  />
                ),
              },
              {
                id: 'actions',
                header: t('Actions'),
                cell: (row) => (
                  <div className='flex flex-wrap gap-1'>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={list.isPlaceholderData}
                      onClick={() => setManage(row)}
                    >
                      {t('Group pricing')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={list.isPlaceholderData}
                      onClick={() => setKeyUser(row)}
                    >
                      {t('API Keys')}
                    </Button>
                    {!readOnly && (
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={list.isPlaceholderData}
                        onClick={() => setStatusTarget(row)}
                      >
                        {row.status === 1 ? t('Disable') : t('Enable')}
                      </Button>
                    )}
                    {!readOnly && row.status === 1 && (
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={list.isPlaceholderData}
                        onClick={() => setResetTarget(row)}
                      >
                        {t('Send reset email')}
                      </Button>
                    )}
                  </div>
                ),
              },
            ]}
          />
        )}
      </CardContent>
      <Dialog
        open={manage !== null}
        onOpenChange={(open) => {
          if (!open) setManage(null)
        }}
        title={manage?.username}
        contentClassName='sm:max-w-xl'
      >
        {manage && (
          <UserGroupList
            siteId={siteId}
            userId={manage.id}
            groups={groups}
            readOnly={readOnly}
          />
        )}
      </Dialog>
      <Dialog
        open={keyUser !== null}
        onOpenChange={(open) => {
          if (!open) setKeyUser(null)
        }}
        title={keyUser?.username}
        contentClassName='sm:max-w-2xl'
      >
        {keyUser && (
          <SubsiteUserKeys
            siteId={siteId}
            userId={keyUser.id}
            readOnly={readOnly}
          />
        )}
      </Dialog>
      <ConfirmDialog
        open={statusTarget !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !changeStatus.isPending) setStatusTarget(null)
        }}
        title={statusLabel}
        desc={statusTarget?.username ?? ''}
        isLoading={changeStatus.isPending}
        handleConfirm={() => {
          if (statusTarget) changeStatus.mutate(statusTarget)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
      <ConfirmDialog
        open={resetTarget !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !resetEmail.isPending) setResetTarget(null)
        }}
        title={t('Send reset email')}
        desc={resetTarget?.username ?? ''}
        isLoading={resetEmail.isPending}
        handleConfirm={() => {
          if (resetTarget) resetEmail.mutate(resetTarget)
        }}
      />
    </Card>
  )
}

function SubsiteUserKeys({
  siteId,
  userId,
  readOnly,
}: {
  siteId: number
  userId: number
  readOnly: boolean
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [target, setTarget] = useState<{ id: number; name: string } | null>(
    null
  )
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const list = useQuery({
    queryKey: subsiteKeys.userKeys(siteId, userId, params),
    queryFn: ({ signal }) => subsites.userKeys(siteId, userId, params, signal),
    placeholderData: keepPreviousData,
  })
  const disable = useMutation({
    mutationFn: async (tokenId: number) => {
      const proof = await verification.authorize(
        siteId,
        `user_token_disable/${userId}/${tokenId}`,
        {}
      )
      if (!proof) return false
      await subsites.disableUserKey(siteId, userId, tokenId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setTarget(null)
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  if (list.isPending) return <LoadingState />
  if (list.isError) return <ErrorState onRetry={() => void list.refetch()} />
  const labels: Record<number, string> = {
    1: t('Enabled'),
    2: t('Disabled'),
    3: t('Expired'),
    4: t('Exhausted'),
  }
  return (
    <>
      <SubsiteTable
        page={list.data}
        pagination={pagination}
        onPaginationChange={setPagination}
        busy={list.isFetching}
        columns={[
          { id: 'name', header: t('Name'), cell: (row) => row.name },
          { id: 'key', header: t('API Key'), cell: (row) => row.key },
          { id: 'group', header: t('Group'), cell: (row) => row.group || '—' },
          {
            id: 'status',
            header: t('Status'),
            cell: (row) => labels[row.status] ?? '—',
          },
          {
            id: 'actions',
            header: t('Actions'),
            cell: (row) =>
              !readOnly &&
              row.status === 1 && (
                <Button
                  size='sm'
                  variant='outline'
                  disabled={list.isPlaceholderData}
                  onClick={() => setTarget(row)}
                >
                  {t('Disable')}
                </Button>
              ),
          },
        ]}
      />
      <ConfirmDialog
        open={target !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !disable.isPending) setTarget(null)
        }}
        title={t('Disable API key')}
        desc={target?.name ?? ''}
        isLoading={disable.isPending}
        handleConfirm={() => {
          if (target) disable.mutate(target.id)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}

function UserGroupList({
  siteId,
  userId,
  groups,
  readOnly,
}: {
  siteId: number
  userId: number
  groups: SubsiteGroup[]
  readOnly: boolean
}) {
  const { t } = useTranslation()
  const result = useQuery({
    queryKey: subsiteKeys.userGroups(siteId, userId),
    queryFn: ({ signal }) => subsites.userGroups(siteId, userId, signal),
  })
  if (result.isPending) return <LoadingState />
  if (result.isError) {
    return <ErrorState onRetry={() => void result.refetch()} />
  }
  return (
    <div className='grid gap-3'>
      {groups.length === 0 && (
        <p className='text-muted-foreground text-sm'>
          {t('No groups assigned to this subsite')}
        </p>
      )}
      {groups.map(
        (group) =>
          group.id && (
            <UserGroupForm
              key={group.id}
              siteId={siteId}
              userId={userId}
              group={{ ...group, id: group.id }}
              value={result.data.find(
                (item) => item.subsite_group_id === group.id
              )}
              readOnly={readOnly}
            />
          )
      )}
    </div>
  )
}

const userGroupSchema = z.object({
  enabled: z.boolean(),
  ratio: z.number().min(0).max(100000),
})

function UserGroupForm({
  siteId,
  userId,
  group,
  value,
  readOnly,
}: {
  siteId: number
  userId: number
  group: SubsiteGroup & { id: number }
  value?: SubsiteUserGroup
  readOnly: boolean
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(userGroupSchema),
    values: { enabled: value?.enabled ?? true, ratio: value?.ratio ?? 0 },
  })
  const save = useMutation({
    mutationFn: async (input: z.infer<typeof userGroupSchema>) => {
      const proof = await verification.authorize(siteId, 'user_group', {
        user_id: userId,
        subsite_group_id: group.id,
        ...input,
      })
      if (!proof) return false
      await subsites.saveUserGroup(siteId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <div className='grid gap-3 rounded-lg border p-3'>
      <p className='font-medium break-words'>
        {group.display_name || group.group_name}
      </p>
      <Form {...form}>
        <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
          <fieldset
            className='flex flex-wrap items-end gap-3'
            disabled={readOnly || save.isPending}
          >
            <TextField
              control={form.control}
              name='ratio'
              label={t('Personal multiplier (0 uses the site price)')}
              type='number'
              step='any'
              required
            />
            <FormField
              control={form.control}
              name='enabled'
              render={({ field }) => (
                <FormItem className='flex h-8 items-center gap-2'>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                      disabled={readOnly || save.isPending}
                    />
                  </FormControl>
                  <FormLabel>{t('Enabled')}</FormLabel>
                </FormItem>
              )}
            />
            {!readOnly && (
              <Button type='submit' disabled={!form.formState.isDirty}>
                {t('Save changes')}
              </Button>
            )}
          </fieldset>
        </form>
      </Form>
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}

export function SubsiteOrders({ siteId }: { siteId: number }) {
  const { t, i18n } = useTranslation()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const list = useQuery({
    queryKey: subsiteKeys.orders(siteId, params),
    queryFn: ({ signal }) => subsites.orders(siteId, params, signal),
    placeholderData: keepPreviousData,
  })
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Recharge orders')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {list.isPending && <LoadingState />}
        {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
        {list.isSuccess && (
          <SubsiteTable
            page={list.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={list.isFetching}
            columns={[
              {
                id: 'order',
                header: t('Order No.'),
                cell: (row) => row.order_no,
              },
              { id: 'user', header: t('User ID'), cell: (row) => row.user_id },
              {
                id: 'credited',
                header: t('Credited quota'),
                cell: (row) =>
                  formatQuotaWithCurrency(row.original_quota, { locale }),
              },
              {
                id: 'available',
                header: t('Available'),
                cell: (row) =>
                  formatQuotaWithCurrency(row.available, { locale }),
              },
              {
                id: 'refunded',
                header: t('Refunded'),
                cell: (row) =>
                  formatQuotaWithCurrency(row.refunded, { locale }),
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
