import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber, formatTimestamp } from '@/lib/format'

import { adminOperatingReports } from '../admin-operating-api'
import type { Subsite } from '../api'
import { SubsiteCommissionPanel } from './commission'
import { SubsiteOperatingCredit } from './operating-credit'
import { SubsiteUsageOverview } from './overview'
import { SubsiteTable } from './subsite-table'

export function AdminSubsiteRedeemCodes({ site }: { site: Subsite }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const counts = useQuery({
    queryKey: adminOperatingReports.key(site.id, 'redeem-codes/summary'),
    queryFn: ({ signal }) => adminOperatingReports.codeCounts(site.id, signal),
  })
  const totals = {
    all: 0,
    standard: 0,
    bonus: 0,
    unused: 0,
    used: 0,
    revoked: 0,
    expired: 0,
  }
  for (const row of counts.data ?? []) {
    totals.all += row.total
    if (row.kind === 'bonus') totals.bonus += row.total
    else if (!row.kind) totals.standard += row.total
    if (
      row.status === 'unused' ||
      row.status === 'used' ||
      row.status === 'revoked' ||
      row.status === 'expired'
    ) {
      totals[row.status] += row.total
    }
  }
  return (
    <div className='grid gap-4'>
      <Card>
        <CardHeader>
          <CardTitle>{t('Redemption Codes')}</CardTitle>
        </CardHeader>
        <CardContent>
          {counts.isPending && <LoadingState />}
          {counts.isError && (
            <ErrorState onRetry={() => void counts.refetch()} />
          )}
          {counts.isSuccess && (
            <dl className='grid grid-cols-2 gap-3 sm:grid-cols-4'>
              {(
                [
                  [t('Total'), totals.all],
                  [t('Redemption Codes'), totals.standard],
                  [t('Bonus codes'), totals.bonus],
                  [t('Unused'), totals.unused],
                  [t('Used'), totals.used],
                  [t('Revoked'), totals.revoked],
                  [t('Expired'), totals.expired],
                ] as const
              ).map(([label, total]) => (
                <div key={label}>
                  <dt className='text-muted-foreground text-sm'>{label}</dt>
                  <dd className='font-semibold tabular-nums'>
                    {formatNumber(total, locale)}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </CardContent>
      </Card>
      <Tabs defaultValue='standard'>
        <TabsList>
          <TabsTrigger value='standard'>{t('Redemption Codes')}</TabsTrigger>
          <TabsTrigger value='bonus'>{t('Bonus codes')}</TabsTrigger>
        </TabsList>
        {(['standard', 'bonus'] as const).map((kind) => (
          <TabsContent key={kind} value={kind}>
            <SubsiteOperatingCredit site={site} kind={kind} admin />
          </TabsContent>
        ))}
      </Tabs>
    </div>
  )
}

export function AdminSubsiteOperations({ site }: { site: Subsite }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const overview = useQuery({
    queryKey: adminOperatingReports.key(site.id, 'overview'),
    queryFn: ({ signal }) => adminOperatingReports.overview(site.id, signal),
  })
  const transfers = useQuery({
    queryKey: adminOperatingReports.key(site.id, 'transfers', params),
    queryFn: ({ signal }) =>
      adminOperatingReports.transfers(site.id, params, signal),
  })
  return (
    <div className='grid gap-4'>
      {overview.isPending && <LoadingState />}
      {overview.isError && (
        <ErrorState onRetry={() => void overview.refetch()} />
      )}
      {overview.isSuccess && <SubsiteUsageOverview summary={overview.data} />}
      <SubsiteCommissionPanel site={site} admin />
      <Card>
        <CardHeader>
          <CardTitle>{t('Transfer to subsite user')}</CardTitle>
        </CardHeader>
        <CardContent>
          {transfers.isPending && <LoadingState />}
          {transfers.isError && (
            <ErrorState onRetry={() => void transfers.refetch()} />
          )}
          {transfers.isSuccess && (
            <SubsiteTable
              page={transfers.data}
              busy={transfers.isFetching}
              pagination={pagination}
              onPaginationChange={setPagination}
              columns={[
                {
                  id: 'owner',
                  header: t('Owner user ID'),
                  cell: (row) => row.owner_id,
                },
                {
                  id: 'user',
                  header: t('User ID'),
                  cell: (row) => row.user_id,
                },
                {
                  id: 'quota',
                  header: t('Amount'),
                  cell: (row) => formatQuotaWithCurrency(row.quota, { locale }),
                },
                {
                  id: 'source',
                  header: t('Source'),
                  cell: (row) =>
                    row.source === 'platform'
                      ? t('Platform balance')
                      : t('Commission'),
                },
                {
                  id: 'id',
                  header: 'ID',
                  cell: (row) => row.id,
                },
                {
                  id: 'time',
                  header: t('Created At'),
                  cell: (row) => formatTimestamp(row.created_at),
                },
              ]}
            />
          )}
        </CardContent>
      </Card>
    </div>
  )
}
