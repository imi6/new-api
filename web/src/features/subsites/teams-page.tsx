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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useStatus } from '@/hooks/use-status'
import { useAuthStore } from '@/stores/auth-store'

import { SubsiteStatusBadge } from './components/status-badge'
import { SubsiteTable } from './components/subsite-table'
import { TeamWorkspace } from './components/team-workspace'
import { teamKeys, teamRoleLabel, teams } from './teams-api'

export function SubsiteTeams() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const { status } = useStatus()
  const canCreate = status?.subsite_commerce_enabled === true
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [teamId, setTeamId] = useState<number | null>(null)
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const query = useQuery({
    queryKey: teamKeys.list(userId, params),
    queryFn: ({ signal }) => teams.list(params, signal),
    placeholderData: keepPreviousData,
  })
  const create = useMutation({
    mutationFn: (teamName: string) => teams.create(teamName),
    onSuccess: async () => {
      setCreating(false)
      setName('')
      setPagination((current) => ({ ...current, pageIndex: 0 }))
      await client.invalidateQueries({ queryKey: teamKeys.account(userId) })
      toast.success(t('Team created'))
    },
  })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Teams')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {canCreate && (
          <Button onClick={() => setCreating(true)}>{t('Create team')}</Button>
        )}
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto max-w-7xl'>
          {query.isPending && <LoadingState />}
          {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
          {query.isSuccess && (
            <SubsiteTable
              page={query.data}
              pagination={pagination}
              onPaginationChange={setPagination}
              busy={query.isFetching}
              columns={[
                { id: 'name', header: t('Name'), cell: (team) => team.name },
                {
                  id: 'role',
                  header: t('Role'),
                  cell: (team) => teamRoleLabel(team.role, t),
                },
                {
                  id: 'status',
                  header: t('Status'),
                  cell: (team) => <SubsiteStatusBadge status={team.status} />,
                },
                {
                  id: 'membership',
                  header: t('Membership'),
                  cell: (team) => (
                    <SubsiteStatusBadge status={team.membership} />
                  ),
                },
                {
                  id: 'actions',
                  header: t('Actions'),
                  cell: (team) => (
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={query.isPlaceholderData}
                      onClick={() => setTeamId(team.id)}
                    >
                      {t('View')}
                    </Button>
                  ),
                },
              ]}
            />
          )}
        </div>
        <Dialog
          open={creating}
          title={t('Create team')}
          onOpenChange={(open) => {
            if (create.isPending) return
            setCreating(open)
            if (!open) setName('')
          }}
        >
          <form
            className='grid gap-3'
            onSubmit={(event) => {
              event.preventDefault()
              const value = name.trim()
              if (value && !create.isPending) create.mutate(value)
            }}
          >
            <Label htmlFor='team-name'>{t('Team name')}</Label>
            <Input
              id='team-name'
              value={name}
              maxLength={128}
              required
              disabled={create.isPending}
              onChange={(event) => setName(event.currentTarget.value)}
            />
            <div>
              <Button
                variant='default'
                type='submit'
                disabled={create.isPending || !name.trim()}
              >
                {t('Create team')}
              </Button>
            </div>
          </form>
        </Dialog>
        {teamId !== null && (
          <TeamWorkspace
            key={teamId}
            id={teamId}
            userId={userId}
            siteActive={canCreate}
            onClose={() => setTeamId(null)}
          />
        )}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
