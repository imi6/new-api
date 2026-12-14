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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { WelfareWheelStatus } from '../api'
import { DailySpendingChallenge } from '../components/daily-spending-challenge'
import { WheelCard } from '../components/wheel-card'

afterEach(() => {
  vi.restoreAllMocks()
})

const status: WelfareWheelStatus = {
  enabled: true,
  eligible: true,
  reason: '',
  is_admin: false,
  registration_days: 10,
  required_registration_days: 0,
  paid_recharge_quota: 0,
  required_recharge_quota: 0,
  daily_free_limit: 4,
  daily_invite_limit: 2,
  ip_daily_limit: 6,
  free_draw_available: true,
  free_draw_remaining: 3,
  invite_draw_count: 0,
  ip_draws_remaining: 3,
  prize_labels: ['Prize'],
  history: [],
}

it('shows all remaining free draws and disables invitation draws when the daily cap is reached', async () => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <WheelCard status={status} />
    </QueryClientProvider>
  )
  const user = userEvent.setup()
  await user.click(
    screen.getByRole('button', { name: 'Choose a chance to spin' })
  )
  const choices = within(
    await screen.findByRole('dialog', { name: 'Choose a chance to spin' })
  )
  expect(
    choices.getByRole('button', {
      name: /Use daily chance.*Remaining chances: 3/,
    })
  ).toBeEnabled()
  expect(
    choices.getByRole('button', {
      name: /Use invitation chance.*Remaining chances: 0/,
    })
  ).toBeDisabled()
  expect(choices.queryByRole('button', { name: /Use task chance/ })).toBeNull()
})

it('shows the three daily totals in the challenge header only while spending tiers are configured', () => {
  const { rerender } = render(
    <DailySpendingChallenge
      status={{
        ...status,
        spend_tiers: [{ threshold_usd: '1', threshold_quota: 100, draws: 1 }],
      }}
    />
  )
  const header = screen
    .getByText('Task challenges')
    .closest('[data-slot="card-header"]')
  for (const label of [
    'Paid usage today',
    'Task draws earned today',
    'Task draws remaining today',
  ]) {
    expect(header).toContainElement(screen.getByText(label))
  }

  rerender(<DailySpendingChallenge status={{ ...status, spend_tiers: [] }} />)
  expect(
    screen.getByText('No spending challenge is active today.')
  ).toBeVisible()
  expect(screen.queryAllByRole('term')).toHaveLength(0)
})

it('shows progress for each spending tier and uses the selected task chance even with free chances available', async () => {
  const taskStatus = {
    ...status,
    daily_spend_quota: 100,
    spend_tiers: [
      { threshold_usd: '1', threshold_quota: 100, draws: 1 },
      { threshold_usd: '2', threshold_quota: 200, draws: 2 },
    ],
    task_draw_earned: 1,
    task_draw_remaining: 1,
  }
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        draw_type: 'task',
        won: false,
        prize_name: '',
        prize_quota: 0,
        redemption_code: '',
        segment_index: 0,
        segments: ['No prize'],
      },
    },
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <DailySpendingChallenge status={taskStatus} />
      <WheelCard status={taskStatus} />
    </QueryClientProvider>
  )
  expect(screen.getByText('Completed')).toBeVisible()
  expect(screen.getByText('In Progress')).toBeVisible()
  const user = userEvent.setup()
  await user.click(
    screen.getByRole('button', { name: 'Choose a chance to spin' })
  )
  const choices = within(
    await screen.findByRole('dialog', { name: 'Choose a chance to spin' })
  )
  await user.click(
    choices.getByRole('button', {
      name: /Use task chance.*Remaining chances: 1/,
    })
  )
  const result = await screen.findByRole('dialog', {
    name: 'No prize this time',
  })
  expect(result).toHaveAccessibleDescription('Task chance')
  expect(post).toHaveBeenCalledWith('/api/user/welfare/wheel', { type: 'task' })
})
