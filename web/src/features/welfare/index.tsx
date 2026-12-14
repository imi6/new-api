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
import { CalendarClock, Coins, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  getWelfareWheelStatus,
  WELFARE_WHEEL_QUERY_KEY,
} from '@/features/welfare/api'
import { DailySpendingChallenge } from '@/features/welfare/components/daily-spending-challenge'
import { HistoryCard } from '@/features/welfare/components/history-card'
import { WelfareEvents } from '@/features/welfare/components/welfare-events'
import { WheelCard } from '@/features/welfare/components/wheel-card'
import { formatQuota } from '@/lib/format'

export function WelfareCenterPage() {
  const { t } = useTranslation()
  const statusQuery = useQuery({
    queryKey: WELFARE_WHEEL_QUERY_KEY,
    queryFn: ({ signal }) => getWelfareWheelStatus(signal),
    refetchOnWindowFocus: true,
  })
  const requiredDays = statusQuery.data?.required_registration_days ?? 0
  const requiredRecharge = statusQuery.data?.required_recharge_quota ?? 0

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Welfare center')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          disabled={statusQuery.isFetching}
          onClick={() => void statusQuery.refetch()}
        >
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto grid w-full max-w-7xl gap-4'>
          <section className='overflow-hidden rounded-2xl border bg-gradient-to-br from-amber-500/10 via-background to-primary/10 p-5 sm:p-7'>
            <div className='flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between'>
              <div className='max-w-2xl'>
                <p className='text-sm leading-6 text-muted-foreground sm:text-base'>
                  {t(
                    'Take part in platform activities, collect chances, and redeem your rewards from one place.'
                  )}
                </p>
              </div>
              {(requiredDays > 0 || requiredRecharge > 0) && (
                <div className='flex flex-wrap gap-2'>
                  {requiredDays > 0 && (
                    <PolicyBadge icon={CalendarClock}>
                      {t('Account older than {{days}} days', {
                        days: requiredDays,
                      })}
                    </PolicyBadge>
                  )}
                  {requiredRecharge > 0 && (
                    <PolicyBadge icon={Coins}>
                      {t('Paid top-ups over {{amount}}', {
                        amount: formatQuota(requiredRecharge),
                      })}
                    </PolicyBadge>
                  )}
                </div>
              )}
            </div>
          </section>

          {statusQuery.isPending && <LoadingState />}
          {statusQuery.isError && (
            <ErrorState onRetry={() => void statusQuery.refetch()} />
          )}
          {statusQuery.data && (
            <>
              <WheelCard status={statusQuery.data} />
              <DailySpendingChallenge status={statusQuery.data} />
              <WelfareEvents status={statusQuery.data} />
              <HistoryCard history={statusQuery.data.history} />
            </>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function PolicyBadge(props: {
  icon: LucideIcon
  children: ReactNode
}) {
  const Icon = props.icon
  return (
    <Card className='border-border/70 bg-background/80'>
      <CardContent className='flex items-center gap-2 px-3 py-2 text-xs font-medium'>
        <Icon className='size-4 text-primary' aria-hidden='true' />
        {props.children}
      </CardContent>
    </Card>
  )
}
