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
import { CalendarDays, ListChecks, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'

export function ActivityPlaceholders() {
  const { t } = useTranslation()
  const activities = [
    { icon: CalendarDays, title: t('Event calendar') },
    { icon: ListChecks, title: t('Task challenges') },
    { icon: Sparkles, title: t('Seasonal events') },
  ]

  return (
    <section className='grid gap-3 sm:grid-cols-3' aria-label={t('More activities')}>
      {activities.map((activity) => {
        const Icon = activity.icon
        return (
          <Card className='border-dashed bg-muted/20' key={activity.title}>
            <CardContent className='flex min-h-24 items-center justify-between gap-3 p-4'>
              <div className='flex items-center gap-3'>
                <span className='grid size-10 place-items-center rounded-xl bg-background text-muted-foreground'>
                  <Icon className='size-5' aria-hidden='true' />
                </span>
                <span className='font-medium'>{activity.title}</span>
              </div>
              <Badge variant='secondary'>{t('Coming soon')}</Badge>
            </CardContent>
          </Card>
        )
      })}
    </section>
  )
}
