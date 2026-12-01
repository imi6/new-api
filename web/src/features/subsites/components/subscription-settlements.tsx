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

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatTimestamp } from '@/lib/format'

import {
  subsites,
  subsiteKeys,
  type SubsiteSubscriptionSettlement,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

type Settlement = {
  row: SubsiteSubscriptionSettlement
  action: 'retry' | 'waive'
}

export function SubsiteSubscriptionSettlements({ siteId }: { siteId: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [settlement, setSettlement] = useState<Settlement | null>(null)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const query = useQuery({
    queryKey: subsiteKeys.adminSubscriptionSettlements(siteId, params),
    queryFn: ({ signal }) =>
      subsites.adminSubscriptionSettlements(siteId, params, signal),
    placeholderData: keepPreviousData,
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subscription settlement shortfalls')}</CardTitle>
      </CardHeader>
      <CardContent>
        {query.isPending && <LoadingState />}
        {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
        {query.isSuccess && (
          <SubsiteTable
            page={query.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={query.isFetching}
            columns={[
              {
                id: 'request',
                header: t('Request ID'),
                cell: (row) => row.request_id,
              },
              { id: 'user', header: t('User ID'), cell: (row) => row.user_id },
              {
                id: 'subscription',
                header: t('Subscription ID'),
                cell: (row) => row.user_subscription_id,
              },
              {
                id: 'cycle',
                header: t('Billing cycle start'),
                cell: (row) => formatTimestamp(row.cycle_started_at),
              },
              {
                id: 'time',
                header: t('Updated at'),
                cell: (row) => formatTimestamp(row.updated_at),
              },
              {
                id: 'delta',
                header: t('Unsettled quota'),
                cell: (row) =>
                  formatQuotaWithCurrency(row.final_quota - row.pre_consumed, {
                    locale,
                  }),
              },
              {
                id: 'actions',
                header: t('Actions'),
                cell: (row) => (
                  <div className='flex flex-wrap gap-2'>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={query.isPlaceholderData}
                      onClick={() => setSettlement({ row, action: 'retry' })}
                    >
                      {t('Retry settlement')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={query.isPlaceholderData}
                      onClick={() => setSettlement({ row, action: 'waive' })}
                    >
                      {t('Waive shortfall')}
                    </Button>
                  </div>
                ),
              },
            ]}
          />
        )}
      </CardContent>
      {settlement && (
        <SettlementDialog
          siteId={siteId}
          settlement={settlement}
          onClose={() => setSettlement(null)}
          onSaved={() => {
            if (query.data?.items.length === 1 && pagination.pageIndex > 0) {
              setPagination((page) => ({
                ...page,
                pageIndex: page.pageIndex - 1,
              }))
            }
          }}
        />
      )}
    </Card>
  )
}

const schema = z.object({
  evidence: z.string().trim().min(1, 'Required').max(100),
})

function SettlementDialog({
  siteId,
  settlement,
  onClose,
  onSaved,
}: {
  siteId: number
  settlement: Settlement
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: { evidence: '' },
  })
  const { row, action } = settlement
  const retry = action === 'retry'
  const title = retry ? t('Retry settlement') : t('Waive shortfall')
  const save = useMutation({
    mutationFn: async ({ evidence }: z.infer<typeof schema>) => {
      const proof = await verification.authorize(
        siteId,
        `subscription_settlement/${row.id}`,
        { action, evidence }
      )
      if (!proof) return false
      await subsites.settleSubscriptionShortfall(siteId, row.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      onSaved()
      onClose()
      await client.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <>
      <Dialog
        open={!verification.isActive}
        onOpenChange={(open) => {
          if (!open && !save.isPending) onClose()
        }}
        title={title}
        description={
          retry
            ? t(
                'Retry charging the shortfall against the original subscription cycle.'
              )
            : t(
                'Close the settlement and waive the amount still owed for this request.'
              )
        }
      >
        <p className='text-muted-foreground mb-3 text-sm break-all'>
          {row.request_id}
        </p>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((values) => save.mutate(values))}>
            <fieldset className='grid gap-3' disabled={save.isPending}>
              <TextField
                control={form.control}
                name='evidence'
                label={t('Settlement evidence')}
                required
              />
              <div className='flex justify-end gap-2'>
                <Button type='button' variant='outline' onClick={onClose}>
                  {t('Cancel')}
                </Button>
                <Button
                  type='submit'
                  variant={retry ? 'default' : 'destructive'}
                >
                  {title}
                </Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
