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
import { CalendarDays, Plus, Sparkles, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import type { WelfareEvent, WelfareWheelStatus } from '@/features/welfare/api'
import {
  isValidWelfareEvents,
  MAX_EVENT_DRAWS,
  MAX_EVENTS,
} from '@/features/welfare/event-settings'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

interface WelfareEventEditorProps {
  events: WelfareEvent[]
  disabled: boolean
  onChange(events: WelfareEvent[]): void
}

export function WelfareEventEditor(props: WelfareEventEditorProps) {
  const { t } = useTranslation()
  function updateEvent(id: string, changes: Partial<Omit<WelfareEvent, 'id'>>) {
    props.onChange(
      props.events.map((event) =>
        event.id === id ? { ...event, ...changes } : event
      )
    )
  }
  function addEvent() {
    const id = crypto.getRandomValues(new Uint32Array(4)).join('-')
    props.onChange([
      ...props.events,
      { id, title: '', start_date: '', end_date: '', daily_draws: 1 },
    ])
  }
  return (
    <fieldset
      className='grid gap-3 rounded-xl border p-4'
      disabled={props.disabled}
    >
      <legend className='px-1 text-sm font-medium'>
        {t('Seasonal events')}
      </legend>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Business dates follow the server time zone. Each active event adds daily chances to the wheel.'
        )}
      </p>
      {props.events.map((event) => (
        <div
          key={event.id}
          className='grid gap-3 rounded-lg border p-3 sm:grid-cols-2 lg:grid-cols-[2fr_1.2fr_1.2fr_1fr_auto] lg:items-end'
        >
          <Field>
            <FieldLabel htmlFor={`event-name-${event.id}`}>
              {t('Name')}
            </FieldLabel>
            <Input
              id={`event-name-${event.id}`}
              value={event.title}
              required
              onChange={(e) => updateEvent(event.id, { title: e.target.value })}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor={`event-start-${event.id}`}>
              {t('Start date')}
            </FieldLabel>
            <Input
              id={`event-start-${event.id}`}
              type='date'
              value={event.start_date}
              required
              max={event.end_date || undefined}
              onChange={(e) =>
                updateEvent(event.id, { start_date: e.target.value })
              }
            />
          </Field>
          <Field>
            <FieldLabel htmlFor={`event-end-${event.id}`}>
              {t('End date')}
            </FieldLabel>
            <Input
              id={`event-end-${event.id}`}
              type='date'
              value={event.end_date}
              required
              min={event.start_date || undefined}
              onChange={(e) =>
                updateEvent(event.id, { end_date: e.target.value })
              }
            />
          </Field>
          <Field>
            <FieldLabel htmlFor={`event-draws-${event.id}`}>
              {t('Daily bonus draws')}
            </FieldLabel>
            <Input
              id={`event-draws-${event.id}`}
              type='number'
              min={1}
              max={MAX_EVENT_DRAWS}
              step={1}
              value={event.daily_draws || ''}
              required
              onChange={(e) =>
                updateEvent(event.id, { daily_draws: Number(e.target.value) })
              }
            />
          </Field>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            aria-label={t('Remove')}
            onClick={() =>
              props.onChange(props.events.filter((row) => row.id !== event.id))
            }
          >
            <Trash2 aria-hidden='true' />
          </Button>
        </div>
      ))}
      {!isValidWelfareEvents(props.events) && (
        <p role='alert' className='text-destructive text-xs'>
          {t(
            'Each event needs a name of up to 80 characters, valid start and end dates, and a positive whole draw count. All events together can offer up to 10000 draws per day.'
          )}
        </p>
      )}
      <Button
        type='button'
        variant='outline'
        size='sm'
        className='justify-self-start'
        disabled={props.disabled || props.events.length >= MAX_EVENTS}
        onClick={addEvent}
      >
        <Plus aria-hidden='true' />
        {t('Add seasonal event')}
      </Button>
    </fieldset>
  )
}

type EventStatus = Pick<
  WelfareWheelStatus,
  'business_date' | 'events' | 'seasonal_draw_remaining'
>

export function WelfareEvents(props: { status: EventStatus }) {
  const { t, i18n } = useTranslation()
  const today = props.status.business_date
  if (!today || !props.status.events) return null
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const events = props.status.events
    .filter((event) => event.end_date >= today)
    .sort(
      (a, b) =>
        a.start_date.localeCompare(b.start_date) ||
        a.end_date.localeCompare(b.end_date)
    )
  const active = events.filter((event) => event.start_date <= today)
  return (
    <div className='grid gap-4 md:grid-cols-2'>
      <Card role='region' aria-label={t('Event calendar')}>
        <CardHeader>
          <CardTitle className='flex items-center gap-2'>
            <CalendarDays aria-hidden='true' className='text-primary size-5' />
            {t('Event calendar')}
          </CardTitle>
        </CardHeader>
        <CardContent>
          {events.length === 0 ? (
            <EmptyState
              title={t('No seasonal events scheduled')}
              icon={CalendarDays}
              className='min-h-0 py-4'
            />
          ) : (
            <ul className='divide-y'>
              {events.map((event) => (
                <li
                  key={event.id}
                  className='flex items-start justify-between gap-2 py-2 first:pt-0'
                >
                  <div className='min-w-0'>
                    <p className='font-medium break-words'>{event.title}</p>
                    <p className='text-muted-foreground text-xs tabular-nums'>
                      <time dateTime={event.start_date}>
                        {event.start_date}
                      </time>
                      {event.end_date !== event.start_date && (
                        <>
                          {' '}
                          –{' '}
                          <time dateTime={event.end_date}>
                            {event.end_date}
                          </time>
                        </>
                      )}
                    </p>
                  </div>
                  <Badge variant='outline'>
                    {event.start_date <= today ? t('Active') : t('Scheduled')}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
      <Card role='region' aria-label={t('Seasonal events')}>
        <CardHeader>
          <CardTitle className='flex items-center gap-2'>
            <Sparkles aria-hidden='true' className='text-primary size-5' />
            {t('Seasonal events')}
          </CardTitle>
        </CardHeader>
        <CardContent className='grid gap-3'>
          {active.length === 0 ? (
            <EmptyState
              title={t('No seasonal events today')}
              icon={Sparkles}
              className='min-h-0 py-4'
            />
          ) : (
            <>
              <p className='font-medium'>
                {t('Seasonal draws remaining today: {{count}}', {
                  replace: {
                    count: formatNumber(
                      props.status.seasonal_draw_remaining ?? 0,
                      locale
                    ),
                  },
                })}
              </p>
              <ul className='grid gap-2'>
                {active.map((event) => (
                  <li
                    key={event.id}
                    className='flex flex-wrap items-center justify-between gap-2'
                  >
                    <span className='min-w-0 break-words'>{event.title}</span>
                    <span className='text-muted-foreground'>
                      {t('Daily bonus draws: {{count}}', {
                        replace: {
                          count: formatNumber(event.daily_draws, locale),
                        },
                      })}
                    </span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
