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
import { ListChecks } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import type { WelfareWheelStatus } from '@/features/welfare/api'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'

export function DailySpendingChallenge({
  status,
}: {
  status: WelfareWheelStatus
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const tiers = status.spend_tiers
  if (!tiers) return null

  const spend = status.daily_spend_quota ?? 0
  const nextTier = tiers.find((tier) => tier.threshold_quota > spend)
  return (
    <Card>
      <CardHeader className='flex flex-col gap-3 md:flex-row md:justify-between'>
        <div className='grid min-w-0 gap-1'>
          <CardTitle className='flex items-center gap-2'>
            <ListChecks aria-hidden='true' className='text-primary size-5' />
            {t('Task challenges')}
          </CardTitle>
          {tiers.length > 0 && (
            <CardDescription>
              {t(
                'Progress follows the posting date of paid wallet usage. Gift credits and subscriptions do not count.'
              )}
            </CardDescription>
          )}
        </div>
        {tiers.length > 0 && (
          <dl className='flex max-w-full flex-wrap gap-x-8 gap-y-2 md:justify-end'>
            {[
              [t('Paid usage today'), formatQuota(spend)],
              [
                t('Task draws earned today'),
                formatNumber(status.task_draw_earned ?? 0, locale),
              ],
              [
                t('Task draws remaining today'),
                formatNumber(status.task_draw_remaining ?? 0, locale),
              ],
            ].map(([label, value]) => (
              <div key={label}>
                <dt className='text-muted-foreground text-sm'>{label}</dt>
                <dd className='text-lg font-semibold tabular-nums'>{value}</dd>
              </div>
            ))}
          </dl>
        )}
      </CardHeader>
      <CardContent>
        {tiers.length === 0 ? (
          <p className='text-muted-foreground text-sm'>
            {t('No spending challenge is active today.')}
          </p>
        ) : (
          <div className='space-y-4'>
            {nextTier && (
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Spend {{amount}} more to earn {{draws}} extra draws today',
                  {
                    amount: formatQuota(nextTier.threshold_quota - spend),
                    draws: formatNumber(nextTier.draws, locale),
                  }
                )}
              </p>
            )}
            <ul className='grid gap-4 sm:grid-cols-2'>
              {tiers.map((tier) => {
                const reached = spend >= tier.threshold_quota
                const label = t('Spend {{amount}} for {{draws}} extra draws', {
                  amount: formatQuota(tier.threshold_quota),
                  draws: formatNumber(tier.draws, locale),
                })
                return (
                  <li key={tier.threshold_usd} className='grid gap-2'>
                    <div className='flex flex-wrap items-center justify-between gap-2 text-sm'>
                      <span>{label}</span>
                      <Badge variant={reached ? 'secondary' : 'outline'}>
                        {reached ? t('Completed') : t('In Progress')}
                      </Badge>
                    </div>
                    <Progress
                      aria-label={label}
                      aria-valuetext={formatQuota(
                        Math.min(spend, tier.threshold_quota)
                      )}
                      locale={locale}
                      value={Math.min(spend, tier.threshold_quota)}
                      max={tier.threshold_quota}
                    />
                  </li>
                )
              })}
            </ul>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
