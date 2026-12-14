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
import { Clock3, Gift } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import type { WelfareDrawHistoryItem } from '@/features/welfare/api'
import { DrawChanceLabel } from '@/features/welfare/components/draw-chance-label'
import { formatQuota, formatTimestampToDate } from '@/lib/format'

interface HistoryCardProps {
  history: WelfareDrawHistoryItem[]
}

export function HistoryCard(props: HistoryCardProps) {
  const { t } = useTranslation()

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2'>
          <Clock3 className='size-4 text-muted-foreground' aria-hidden='true' />
          {t('Draw history')}
        </CardTitle>
      </CardHeader>
      <CardContent>
        {props.history.length === 0 ? (
          <p className='py-6 text-center text-sm text-muted-foreground'>
            {t('No draw records yet')}
          </p>
        ) : (
          <ul className='divide-y'>
            {props.history.map((item, index) => (
              <li
                className='flex flex-col gap-2 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between'
                key={item.id ?? `${item.created_at}-${index}`}
              >
                <div className='min-w-0'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <Badge variant='outline'>
                      <DrawChanceLabel type={item.draw_type} />
                    </Badge>
                    <span className='font-medium'>
                      {item.won ? item.prize_name : t('No prize')}
                    </span>
                  </div>
                  <div className='mt-1 text-xs text-muted-foreground'>
                    {formatTimestampToDate(item.created_at)}
                    {item.won && item.prize_quota > 0 && (
                      <> · {formatQuota(item.prize_quota)}</>
                    )}
                  </div>
                </div>
                {item.redemption_code && (
                  <div className='flex min-w-0 items-center gap-2'>
                    <code className='max-w-full truncate rounded bg-muted px-2 py-1 text-xs'>
                      {item.redemption_code}
                    </code>
                    <CopyButton
                      aria-label={t('Copy redemption code')}
                      value={item.redemption_code}
                      variant='outline'
                    />
                    <Gift
                      aria-hidden='true'
                      className='size-4 shrink-0 text-primary'
                    />
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}
