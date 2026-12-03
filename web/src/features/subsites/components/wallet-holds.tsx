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

import { subsites, subsiteKeys, type SubsiteWalletHold } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

type Review = { row: SubsiteWalletHold; action: 'settle' | 'release' | 'waive' }

export function SubsiteWalletHolds(props: { siteId: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [review, setReview] = useState<Review | null>(null)
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const query = useQuery({
    queryKey: subsiteKeys.adminWalletHolds(props.siteId, params),
    queryFn: ({ signal }) =>
      subsites.adminWalletHolds(props.siteId, params, signal),
    placeholderData: keepPreviousData,
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Wallet holds to reconcile')}</CardTitle>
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
                id: 'reference',
                header: t('Request ID'),
                cell: (row) => row.reference,
              },
              { id: 'user', header: t('User ID'), cell: (row) => row.user_id },
              {
                id: 'created',
                header: t('Created At'),
                cell: (row) => formatTimestamp(row.created_at),
              },
              {
                id: 'quota',
                header: t('Amount'),
                cell: (row) => formatQuotaWithCurrency(row.quota, { locale }),
              },
              {
                id: 'expected_quota',
                header: t('Confirmed usage quota'),
                cell: (row) =>
                  row.expected_quota == null
                    ? '—'
                    : formatQuotaWithCurrency(row.expected_quota, { locale }),
              },
              {
                id: 'status',
                header: t('Status'),
                cell: (row) => {
                  if (row.status === 'released') return t('Released')
                  if (row.status === 'settled') return t('Settled')
                  return row.known_result
                    ? t('Pending settlement')
                    : t('Review required')
                },
              },
              {
                id: 'evidence',
                header: t('Settlement evidence'),
                cell: (row) => row.review_evidence || '—',
              },
              {
                id: 'actions',
                header: t('Actions'),
                cell: (row) =>
                  row.can_waive ? (
                    <Button
                      size='sm'
                      variant='outline'
                      disabled={query.isPlaceholderData}
                      onClick={() => setReview({ row, action: 'waive' })}
                    >
                      {t('Waive shortfall')}
                    </Button>
                  ) : row.can_review && (
                    <div className='flex flex-wrap gap-2'>
                      {row.can_settle && (
                        <Button
                          size='sm'
                          variant='outline'
                          disabled={query.isPlaceholderData}
                          onClick={() => setReview({ row, action: 'settle' })}
                        >
                          {t('Confirm usage charge')}
                        </Button>
                      )}
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={query.isPlaceholderData}
                        onClick={() => setReview({ row, action: 'release' })}
                      >
                        {t('Release held quota')}
                      </Button>
                    </div>
                  ),
              },
            ]}
          />
        )}
      </CardContent>
      {review && (
        <WalletHoldReview
          siteId={props.siteId}
          review={review}
          onClose={() => setReview(null)}
        />
      )}
    </Card>
  )
}

const schema = z.object({
  evidence: z.string().trim().min(1, 'Required').max(512),
  quota: z.number().int().min(0).max(Number.MAX_SAFE_INTEGER).nullable(),
})

function WalletHoldReview(props: {
  siteId: number
  review: Review
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(schema),
    defaultValues: { evidence: '', quota: null },
  })
  const { row, action } = props.review
  const settling = action === 'settle'
  const waive = action === 'waive'
  const title = waive
    ? t('Waive shortfall')
    : settling
      ? t('Confirm usage charge')
      : t('Release held quota')
  const save = useMutation({
    mutationFn: async (input: z.infer<typeof schema>) => {
      if (settling && input.quota === null) {
        form.setError('quota', { message: 'Required' })
        return false
      }
      const proof = await verification.authorize(
        props.siteId,
        `wallet_hold_review/${row.id}`,
        {
          action,
          evidence: input.evidence,
          ...(settling ? { quota: input.quota } : {}),
        }
      )
      if (!proof) return false
      await subsites.resolveWalletHold(props.siteId, row.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      props.onClose()
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <>
      <Dialog
        open={!verification.isActive}
        onOpenChange={(open) => {
          if (!open && !save.isPending) props.onClose()
        }}
        title={title}
        description={
          waive
            ? t('Close the settlement and waive the amount still owed for this request.')
            : t('Verify the upstream result for this request before resolving the hold.')
        }
      >
        <p className='text-muted-foreground mb-3 text-sm break-all'>
          {row.reference}
        </p>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
            <fieldset className='grid gap-3' disabled={save.isPending}>
              {settling && (
                <TextField
                  control={form.control}
                  name='quota'
                  type='number'
                  label={t('Confirmed usage quota')}
                  required
                />
              )}
              <TextField
                control={form.control}
                name='evidence'
                label={t('Settlement evidence')}
                required
              />
              <div className='flex justify-end gap-2'>
                <Button type='button' variant='outline' onClick={props.onClose}>
                  {t('Cancel')}
                </Button>
                <Button
                  type='submit'
                  variant={settling ? 'default' : 'destructive'}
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
