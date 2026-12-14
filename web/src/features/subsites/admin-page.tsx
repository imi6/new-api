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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import {
  subsites,
  subsiteKeys,
  type CreateSubsiteInput,
  type SubsiteApplication,
} from './api'
import { AdminSiteDetail } from './components/admin-site-detail'
import { ApplicationFeePolicy } from './components/application-fee'
import { ApplicationReview } from './components/application-review'
import { CreateSubsiteForm } from './components/site-identity-form'
import { SubsiteStatusBadge } from './components/status-badge'
import { SubsiteTable } from './components/subsite-table'
import { AdminSubsiteWithdrawalApplications } from './components/withdrawals'
import { useSubsiteVerification } from './lib/use-subsite-verification'

export function SubsiteManagement() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [creating, setCreating] = useState(false)
  const [selectedSite, setSelectedSite] = useState<{
    id: number
    name: string
  } | null>(null)
  const [selectedApplication, setSelectedApplication] =
    useState<SubsiteApplication | null>(null)
  const [sitePagination, setSitePagination] = useState({
    pageIndex: 0,
    pageSize: 20,
  })
  const [applicationPagination, setApplicationPagination] = useState({
    pageIndex: 0,
    pageSize: 20,
  })
  const siteParams = {
    p: sitePagination.pageIndex + 1,
    page_size: sitePagination.pageSize,
  }
  const applicationParams = {
    p: applicationPagination.pageIndex + 1,
    page_size: applicationPagination.pageSize,
  }
  const sites = useQuery({
    queryKey: subsiteKeys.adminSites(siteParams),
    queryFn: ({ signal }) => subsites.adminList(siteParams, signal),
    placeholderData: keepPreviousData,
  })
  const applications = useQuery({
    queryKey: subsiteKeys.adminApplications(applicationParams),
    queryFn: ({ signal }) =>
      subsites.adminApplications(applicationParams, signal),
    placeholderData: keepPreviousData,
  })
  const create = useMutation({
    mutationFn: async (input: CreateSubsiteInput) => {
      const proof = await verification.authorize(0, 'admin_create', input)
      if (!proof) return false
      await subsites.adminCreate(proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setCreating(false)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Subsite management')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button onClick={() => setCreating(true)}>{t('Create subsite')}</Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <Tabs defaultValue='sites'>
          <TabsList className='max-w-full overflow-x-auto'>
            <TabsTrigger value='sites'>{t('Subsites')}</TabsTrigger>
            <TabsTrigger value='applications'>{t('Applications')}</TabsTrigger>
            <TabsTrigger value='fees'>
              {t('Subsite application fee')}
            </TabsTrigger>
            <TabsTrigger value='withdrawals'>
              {t('Subsite withdrawal applications')}
            </TabsTrigger>
          </TabsList>
          <TabsContent value='sites'>
            {sites.isPending && <LoadingState />}
            {sites.isError && (
              <ErrorState onRetry={() => void sites.refetch()} />
            )}
            {sites.isSuccess && (
              <SubsiteTable
                page={sites.data}
                pagination={sitePagination}
                onPaginationChange={setSitePagination}
                busy={sites.isFetching}
                columns={[
                  {
                    id: 'name',
                    header: t('Site Name'),
                    cell: (site) => site.name,
                  },
                  {
                    id: 'slug',
                    header: t('Subdomain prefix'),
                    cell: (site) => site.slug,
                  },
                  {
                    id: 'owner',
                    header: t('Owner user ID'),
                    cell: (site) => site.owner_id,
                  },
                  {
                    id: 'status',
                    header: t('Status'),
                    cell: (site) => <SubsiteStatusBadge status={site.status} />,
                  },
                  {
                    id: 'actions',
                    header: t('Actions'),
                    cell: (site) => (
                      <Button
                        variant='outline'
                        size='sm'
                        disabled={sites.isPlaceholderData}
                        onClick={() => setSelectedSite(site)}
                      >
                        {t('Manage')}
                      </Button>
                    ),
                  },
                ]}
              />
            )}
          </TabsContent>
          <TabsContent value='applications'>
            {applications.isPending && <LoadingState />}
            {applications.isError && (
              <ErrorState onRetry={() => void applications.refetch()} />
            )}
            {applications.isSuccess && (
              <SubsiteTable
                page={applications.data}
                pagination={applicationPagination}
                onPaginationChange={setApplicationPagination}
                busy={applications.isFetching}
                columns={[
                  {
                    id: 'name',
                    header: t('Site Name'),
                    cell: (application) => application.name,
                  },
                  {
                    id: 'slug',
                    header: t('Subdomain prefix'),
                    cell: (application) => application.slug,
                  },
                  {
                    id: 'user',
                    header: t('User ID'),
                    cell: (application) => application.user_id ?? '—',
                  },
                  {
                    id: 'status',
                    header: t('Status'),
                    cell: (application) => (
                      <SubsiteStatusBadge status={application.status} />
                    ),
                  },
                  {
                    id: 'actions',
                    header: t('Actions'),
                    cell: (application) => (
                      <Button
                        variant='outline'
                        size='sm'
                        disabled={applications.isPlaceholderData}
                        onClick={() => setSelectedApplication(application)}
                      >
                        {application.status === 'pending'
                          ? t('Review')
                          : t('Details')}
                      </Button>
                    ),
                  },
                ]}
              />
            )}
          </TabsContent>
          <TabsContent value='fees'>
            <ApplicationFeePolicy />
          </TabsContent>
          <TabsContent value='withdrawals'>
            <AdminSubsiteWithdrawalApplications />
          </TabsContent>
        </Tabs>
        <Dialog
          open={creating}
          onOpenChange={(open) => {
            if (!create.isPending) setCreating(open)
          }}
          title={t('Create subsite')}
        >
          {creating && (
            <CreateSubsiteForm
              onSubmit={(input) => create.mutate(input)}
              pending={create.isPending}
            />
          )}
          <SecureVerificationDialog {...verification.dialogProps} />
        </Dialog>
        <Dialog
          open={selectedSite !== null}
          onOpenChange={(open) => {
            if (open) return
            setSelectedSite(null)
            void sites.refetch()
          }}
          title={selectedSite?.name}
          contentClassName='sm:max-w-6xl'
        >
          {selectedSite && (
            <AdminSiteDetail
              id={selectedSite.id}
              onRemoved={() => {
                setSelectedSite(null)
                void queryClient.invalidateQueries({
                  queryKey: subsiteKeys.all,
                  refetchType: 'none',
                })
                if (
                  sites.data?.items.length === 1 &&
                  sitePagination.pageIndex > 0
                ) {
                  setSitePagination((current) => ({
                    ...current,
                    pageIndex: current.pageIndex - 1,
                  }))
                } else {
                  void sites.refetch()
                }
                void applications.refetch()
              }}
            />
          )}
        </Dialog>
        <Dialog
          open={selectedApplication !== null}
          onOpenChange={(open) => {
            if (!open) setSelectedApplication(null)
          }}
          title={selectedApplication?.name}
        >
          {selectedApplication && (
            <ApplicationReview
              application={selectedApplication}
              onComplete={() => setSelectedApplication(null)}
            />
          )}
        </Dialog>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
