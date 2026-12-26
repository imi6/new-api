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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { WelfareWheelPrizeManagementPage } from '../admin-prizes-page'
import type { WelfareWheelPrizeAdminConfig } from '../api'

afterEach(() => {
  vi.restoreAllMocks()
})

async function renderPrizeSettings() {
  const config: WelfareWheelPrizeAdminConfig = {
    paused: false,
    no_prize_percentage: 50,
    required_registration_days: 7,
    required_recharge_usd: '300',
    daily_free_limit: 1,
    daily_invite_limit: 1,
    prizes: [
      { name: 'Silver', weight: 1, enabled: true, stock_count: 8 },
      { name: 'Gold', weight: 3, enabled: true, stock_count: 2 },
      { name: 'Platinum', weight: 100, enabled: true, stock_count: 0 },
    ],
  }
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: config },
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: WelfareWheelPrizeManagementPage }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('group', { name: 'Silver' })
}

it('distributes the winning odds among enabled prizes with stock and warns on low or empty stock', async () => {
  await renderPrizeSettings()
  const silver = within(screen.getByRole('group', { name: 'Silver' }))
  const gold = within(screen.getByRole('group', { name: 'Gold' }))
  const platinum = within(screen.getByRole('group', { name: 'Platinum' }))

  expect(silver.getByText('12.5%')).toBeVisible()
  expect(gold.getByText('37.5%')).toBeVisible()
  expect(gold.getByText('Low stock')).toBeVisible()
  expect(platinum.getByText('0%')).toBeVisible()
  expect(platinum.getByText('Out of stock')).toBeVisible()

  await userEvent.setup().click(gold.getByRole('switch', { name: 'Enabled' }))
  expect(silver.getByText('50%')).toBeVisible()
})

it('pauses draws independently while keeping unsaved prize settings', async () => {
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  await renderPrizeSettings()
  const user = userEvent.setup()
  const field = screen.getByRole('spinbutton', {
    name: 'No-prize probability (%)',
  })
  await user.clear(field)
  await user.type(field, '60')
  await user.click(screen.getByRole('button', { name: 'Pause wheel' }))

  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Resume wheel' })).toBeEnabled()
  )
  expect(put).toHaveBeenCalledExactlyOnceWith('/api/welfare/admin/prizes', {
    paused: true,
  })
  expect(field).toHaveValue(60)
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled()
})
