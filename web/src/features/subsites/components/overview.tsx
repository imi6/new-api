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
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import { subsites, subsiteKeys } from '../api'

export function SubsiteOverviewPanel(props: {
  siteId: number
  domainRecheckFailed: boolean
  onViewDomains: () => void
}) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: subsiteKeys.overview(props.siteId),
    queryFn: ({ signal }) => subsites.ownerOverview(props.siteId, signal),
  })

  return (
    <div className='grid gap-4'>
      {props.domainRecheckFailed && (
        <Alert>
          <AlertDescription className='flex flex-wrap items-center gap-2'>
            {t(
              'A domain recheck failed. Confirm its DNS records, certificate, and proxy settings.'
            )}
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={props.onViewDomains}
            >
              {t('Domains')}
            </Button>
          </AlertDescription>
        </Alert>
      )}
      {query.isPending && <LoadingState />}
      {query.isError && <ErrorState onRetry={() => void query.refetch()} />}
      {query.data && <SubsiteUsageOverview summary={query.data} />}
    </div>
  )
}

export function SubsiteUsageOverview({
  summary,
}: {
  summary: Awaited<ReturnType<typeof subsites.ownerOverview>>
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const metrics = [
    [t('Users'), formatNumber(summary.users, locale)],
    [t('Enabled groups'), formatNumber(summary.enabled_groups, locale)],
    [t('Open support tickets'), formatNumber(summary.open_tickets, locale)],
    [t('Pending refunds'), formatNumber(summary.pending_refunds, locale)],
    [
      t('Unsettled recharges'),
      formatNumber(summary.unsettled_recharges, locale),
    ],
    [
      t('Open payment disputes'),
      formatNumber(summary.open_payment_disputes, locale),
    ],
    [
      t('Quota held for reconciliation'),
      formatQuotaWithCurrency(summary.pending_reconciliation_quota, { locale }),
    ],
  ] as const
  const periods = [
    { label: t('Today'), data: summary.today },
    { label: t('Last 7 days'), data: summary.last_7_days },
    { label: t('Last 30 days'), data: summary.last_30_days },
  ]
  return (
    <div className='grid gap-4'>
      <Card>
        <CardHeader>
          <CardTitle>{t('Subsite overview')}</CardTitle>
        </CardHeader>
        <CardContent>
          <dl className='grid grid-cols-2 gap-4 sm:grid-cols-4'>
            {metrics.map(([label, value]) => (
              <div key={label}>
                <dt className='text-muted-foreground text-sm'>{label}</dt>
                <dd className='text-lg font-semibold tabular-nums'>{value}</dd>
              </div>
            ))}
          </dl>
        </CardContent>
      </Card>
      <section className='grid gap-3' aria-label={t('Usage and recharges')}>
        <p className='text-muted-foreground text-sm'>
          {t('Reporting time zone: UTC+8')}
        </p>
        <div className='grid gap-4 sm:grid-cols-3'>
          {periods.map(({ label, data }) => (
            <Card key={label}>
              <CardHeader>
                <CardTitle>{label}</CardTitle>
              </CardHeader>
              <CardContent>
                <dl className='grid grid-cols-2 gap-4 text-sm'>
                  {[
                    [
                      t('Recharge total'),
                      `${formatNumber(data.recharge_minor / 100, locale)} CNY`,
                    ],
                    [
                      t('Charged quota'),
                      formatQuotaWithCurrency(data.charged_quota, { locale }),
                    ],
                    [t('Requests'), formatNumber(data.requests, locale)],
                    [
                      t('Tokens'),
                      summary.token_logs_enabled
                        ? formatNumber(data.tokens, locale)
                        : '—',
                    ],
                  ].map(([metric, value]) => (
                    <div key={metric}>
                      <dt className='text-muted-foreground'>{metric}</dt>
                      <dd className='font-medium tabular-nums'>{value}</dd>
                    </div>
                  ))}
                </dl>
              </CardContent>
            </Card>
          ))}
        </div>
      </section>
    </div>
  )
}
