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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { StaticDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatTimestamp } from '@/lib/format'

import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { teams, teamKeys, teamRoleLabel, type TeamMember } from '../teams-api'
import { SubsiteStatusBadge } from './status-badge'
import { SubsiteTable } from './subsite-table'
import { TeamEditForm, type TeamFormMode } from './team-edit-form'

export function TeamWorkspace(props: {
  id: number
  userId: number | undefined
  siteActive: boolean
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [form, setForm] = useState<TeamFormMode | null>(null)
  const [usagePagination, setUsagePagination] = useState({
    pageIndex: 0,
    pageSize: 10,
  })
  const [confirm, setConfirm] = useState<
    | { kind: 'close' }
    | { kind: 'remove' | 'transfer'; member: TeamMember }
    | null
  >(null)
  const query = useQuery({
    queryKey: teamKeys.detail(props.userId, props.id),
    queryFn: ({ signal }) => teams.detail(props.id, signal),
  })
  const team = query.data
  const usageParams = {
    p: usagePagination.pageIndex + 1,
    page_size: usagePagination.pageSize,
  }
  const usage = useQuery({
    queryKey: teamKeys.usage(props.userId, props.id, usageParams),
    queryFn: ({ signal }) => teams.usage(props.id, usageParams, signal),
    enabled: team?.membership === 'active',
  })
  const refresh = async () => {
    await client.invalidateQueries({ queryKey: teamKeys.account(props.userId) })
    toast.success(t('Saved successfully'))
  }
  const join = useMutation({
    mutationFn: () => teams.join(props.id),
    onSuccess: refresh,
  })
  const operate = useMutation({
    mutationFn: async (action: NonNullable<typeof confirm>) => {
      if (action.kind === 'remove') {
        await teams.saveMember(props.id, {
          user_id: action.member.user_id,
          role: 'removed',
          quota_limit: action.member.quota_limit,
        })
        return true
      }
      const close = action.kind === 'close'
      const body = close ? {} : { user_id: action.member.user_id }
      const proof = await verification.authorize(
        0,
        `team_${close ? 'close' : 'transfer'}/${props.id}`,
        body
      )
      if (!proof) return false
      await teams.operate(props.id, close ? 'close' : 'transfer-owner', proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setConfirm(null)
      await refresh()
    },
  })
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const quota = (value: number) => formatQuotaWithCurrency(value, { locale })
  const active = props.siteActive && team?.status === 'active'
  const owner = active && team?.role === 'owner'
  const canFund = active && (team?.role === 'owner' || team?.role === 'admin')
  const groups = Object.entries(team?.groups ?? {}).sort(([left], [right]) =>
    left.localeCompare(right, locale)
  )
  let title = ''
  let desc = ''
  if (confirm?.kind === 'close') {
    title = t('Close team')
    desc = t(
      'Closing the team stops its API keys and returns unused contributions to their original funders.'
    )
  } else if (confirm?.kind === 'transfer') {
    title = t('Transfer team ownership')
    desc = t(
      'User #{{id}} will become the team owner. You will remain a team administrator.',
      { id: confirm.member.user_id }
    )
  } else if (confirm?.kind === 'remove') {
    title = t('Remove team member')
    desc = t('Remove user #{{id}} from this team?', {
      id: confirm.member.user_id,
    })
  }

  return (
    <>
      <Dialog
        open={!form && !confirm}
        onOpenChange={(open) => {
          if (!open && !join.isPending && !form && !confirm) props.onClose()
        }}
        title={team?.name ?? t('Teams')}
        contentClassName='sm:max-w-4xl'
      >
        {query.isPending && <LoadingState />}
        {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
        {team?.membership === 'invited' && (
          <div className='flex flex-wrap items-center justify-between gap-3'>
            <SubsiteStatusBadge status='invited' />
            {active && (
              <Button disabled={join.isPending} onClick={() => join.mutate()}>
                {t('Accept team invitation')}
              </Button>
            )}
          </div>
        )}
        {team?.membership === 'active' && (
          <div className='grid min-w-0 gap-5'>
            <div className='flex flex-wrap items-center gap-2'>
              <SubsiteStatusBadge status={team.status} />
              <span className='text-muted-foreground text-sm'>
                {teamRoleLabel(team.role, t)}
              </span>
            </div>
            <dl className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
              {[
                [t('Available balance'), team.available],
                [t('Held team balance'), team.held],
                [t('Frozen by payment disputes'), team.disputed ?? 0],
                [t('Charged quota'), team.used],
              ].map(([label, value]) => (
                <div key={label} className='rounded-lg border p-3'>
                  <dt className='text-muted-foreground text-sm'>{label}</dt>
                  <dd className='font-medium tabular-nums'>
                    {quota(Number(value))}
                  </dd>
                </div>
              ))}
            </dl>
            <div className='flex flex-wrap gap-2'>
              {canFund && (
                <Button size='sm' onClick={() => setForm({ kind: 'fund' })}>
                  {t('Fund team')}
                </Button>
              )}
              {owner && (
                <Button
                  size='sm'
                  variant='outline'
                  onClick={() => setForm({ kind: 'member' })}
                >
                  {t('Invite team member')}
                </Button>
              )}
              {owner && (
                <Button
                  size='sm'
                  variant='outline'
                  disabled={team.held > 0}
                  onClick={() => setConfirm({ kind: 'close' })}
                >
                  {t('Close team')}
                </Button>
              )}
            </div>
            {active && (
              <section
                className='grid gap-2'
                aria-label={t('Available groups')}
              >
                <h3 className='text-sm font-medium'>{t('Available groups')}</h3>
                {groups.length > 0 ? (
                  <ul className='flex flex-wrap gap-2'>
                    {groups.map(([group, description]) => (
                      <li
                        key={group}
                        className='rounded-md border px-2 py-1 text-sm'
                        title={description}
                      >
                        {group}
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className='text-muted-foreground text-sm'>
                    {t('No groups available')}
                  </p>
                )}
              </section>
            )}
            <section className='grid gap-2' aria-label={t('Team usage')}>
              <h3 className='text-sm font-medium'>{t('Team usage')}</h3>
              {usage.isPending && <LoadingState />}
              {usage.isError && (
                <ErrorState onRetry={() => void usage.refetch()} />
              )}
              {usage.data && (
                <SubsiteTable
                  page={usage.data}
                  busy={usage.isFetching}
                  pagination={usagePagination}
                  onPaginationChange={setUsagePagination}
                  columns={[
                    {
                      id: 'user',
                      header: t('User ID'),
                      cell: (row) => row.user_id,
                    },
                    {
                      id: 'group',
                      header: t('Group'),
                      cell: (row) => row.group_name || '–',
                    },
                    {
                      id: 'quota',
                      header: t('Charged quota'),
                      cell: (row) => quota(row.quota),
                    },
                    {
                      id: 'time',
                      header: t('Time'),
                      cell: (row) => formatTimestamp(row.finished_at),
                    },
                  ]}
                />
              )}
            </section>
            <section className='grid gap-2' aria-label={t('Team members')}>
              <h3 className='text-sm font-medium'>{t('Team members')}</h3>
              <StaticDataTable
                data={team.members ?? []}
                getRowKey={(member) => member.user_id}
                columns={[
                  {
                    id: 'user',
                    header: t('User ID'),
                    cell: (member) => member.user_id,
                  },
                  {
                    id: 'role',
                    header: t('Role'),
                    cell: (member) => teamRoleLabel(member.role, t),
                  },
                  {
                    id: 'status',
                    header: t('Status'),
                    cell: (member) => (
                      <SubsiteStatusBadge status={member.status} />
                    ),
                  },
                  {
                    id: 'quota',
                    header: t('Quota limit'),
                    cell: (member) =>
                      member.quota_limit > 0
                        ? quota(member.quota_limit)
                        : t('No limit'),
                  },
                  {
                    id: 'actions',
                    header: t('Actions'),
                    cell: (member) =>
                      owner &&
                      member.role !== 'owner' && (
                        <div className='flex flex-wrap gap-2'>
                          <Button
                            size='sm'
                            variant='outline'
                            onClick={() => setForm({ kind: 'member', member })}
                          >
                            {t('Edit')}
                          </Button>
                          {member.status === 'active' && (
                            <Button
                              size='sm'
                              variant='outline'
                              onClick={() =>
                                setConfirm({ kind: 'transfer', member })
                              }
                            >
                              {t('Transfer team ownership')}
                            </Button>
                          )}
                          <Button
                            size='sm'
                            variant='ghost'
                            onClick={() =>
                              setConfirm({ kind: 'remove', member })
                            }
                          >
                            {t('Remove')}
                          </Button>
                        </div>
                      ),
                  },
                ]}
              />
            </section>
            {(team.role === 'owner' || team.role === 'admin') && (
              <section
                className='grid gap-2'
                aria-label={t('Team funding history')}
              >
                <h3 className='text-sm font-medium'>
                  {t('Team funding history')}
                </h3>
                <StaticDataTable
                  data={team.funding ?? []}
                  getRowKey={(row) => row.id}
                  emptyContent={t('No results found')}
                  columns={[
                    {
                      id: 'user',
                      header: t('User ID'),
                      cell: (row) => row.user_id,
                    },
                    {
                      id: 'quota',
                      header: t('Amount'),
                      cell: (row) => quota(row.quota),
                    },
                    {
                      id: 'reference',
                      header: t('Reference'),
                      cell: (row) => row.reference,
                    },
                    {
                      id: 'time',
                      header: t('Time'),
                      cell: (row) => formatTimestamp(row.created_at),
                    },
                  ]}
                />
              </section>
            )}
          </div>
        )}
      </Dialog>
      {form && (
        <TeamEditForm
          teamId={props.id}
          mode={form}
          onClose={() => setForm(null)}
          onSaved={refresh}
        />
      )}
      <ConfirmDialog
        open={confirm !== null && !verification.isActive}
        title={title}
        desc={desc}
        destructive={confirm?.kind !== 'transfer'}
        confirmText={title}
        isLoading={operate.isPending}
        onOpenChange={(open) => {
          if (!open && !operate.isPending) setConfirm(null)
        }}
        handleConfirm={() => {
          if (confirm) operate.mutate(confirm)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
