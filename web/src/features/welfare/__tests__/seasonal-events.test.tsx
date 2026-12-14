import { render, screen, within } from '@testing-library/react'
import { expect, it } from 'vitest'

import { WelfareEvents } from '../components/welfare-events'
import { isValidWelfareEvents } from '../event-settings'

const holiday = {
  id: 'winter',
  title: 'Winter festival',
  start_date: '2026-12-25',
  end_date: '2026-12-26',
  daily_draws: 3,
}

it('shows scheduled dates in the calendar and only active rewards for the server day', () => {
  const next = {
    ...holiday,
    id: 'new-year',
    title: 'New Year',
    start_date: '2027-01-01',
    end_date: '2027-01-02',
  }
  render(
    <WelfareEvents
      status={{
        business_date: holiday.end_date,
        events: [next, holiday],
        seasonal_draw_remaining: 1,
      }}
    />
  )
  const calendar = within(
    screen.getByRole('region', { name: 'Event calendar' })
  )
  expect(calendar.getByText(next.title)).toBeVisible()
  expect(calendar.getByText('Scheduled')).toBeVisible()
  const active = within(screen.getByRole('region', { name: 'Seasonal events' }))
  expect(active.getByText(holiday.title)).toBeVisible()
  expect(active.getByText('Seasonal draws remaining today: 1')).toBeVisible()
  expect(active.queryByText(next.title)).not.toBeInTheDocument()
})

it('accepts a one-day event and rejects impossible dates or excessive daily rewards', () => {
  expect(
    isValidWelfareEvents([{ ...holiday, end_date: holiday.start_date }])
  ).toBe(true)
  expect(isValidWelfareEvents([{ ...holiday, start_date: '2026-02-30' }])).toBe(
    false
  )
  expect(
    isValidWelfareEvents([
      holiday,
      { ...holiday, id: 'second', daily_draws: 9998 },
    ])
  ).toBe(false)
})
