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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { WelfareDrawLedger } from '../components/welfare-draw-ledger'
import { WelfareMyPrizes } from '../components/welfare-my-prizes'
import type { WelfarePrizeRecord } from '../records-api'

const prize: WelfarePrizeRecord = {
  id: 15,
  draw_type: 'task',
  prize_name: 'Platform reward',
  prize_quota: 5000,
  redemption_code: 'platform-code',
  won: true,
  created_at: 1797400000,
  redemption_status: 'available',
}

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
})

it('redeems an internal prize by draw ID and keeps an external code available to copy', async () => {
  const user = userEvent.setup()
  useAuthStore.getState().auth.setUser({
    id: 41,
    username: 'wheel-user',
    role: 1,
    quota: 1000,
  })
  let redeemed = false
  vi.spyOn(api, 'get').mockImplementation(async (path: string) => {
    const data =
      path === '/api/user/self'
        ? { id: 41, quota: 6000 }
        : {
            items: [
              {
                ...prize,
                redemption_status: redeemed ? 'redeemed' : 'available',
              },
              {
                ...prize,
                id: 16,
                prize_name: 'Partner reward',
                prize_quota: 0,
                redemption_status: 'external',
                redemption_code: 'partner-code',
              },
            ],
            total: 2,
            page: 1,
            page_size: 10,
          }
    return { data: { success: true, data } }
  })
  const redeem = vi.spyOn(api, 'post').mockImplementation(async () => {
    redeemed = true
    return { data: { success: true, data: { quota: 5000 } } }
  })

  render(
    <QueryClientProvider client={new QueryClient()}>
      <WelfareMyPrizes />
    </QueryClientProvider>
  )

  await user.click(await screen.findByRole('button', { name: 'Redeem' }))
  expect(redeem).toHaveBeenCalledExactlyOnceWith(
    '/api/user/welfare/wheel/prizes/15/redeem'
  )
  expect(await screen.findByText('Redeemed')).toBeVisible()
  const partnerRow = screen.getByRole('row', { name: /Partner reward/ })
  expect(within(partnerRow).getByText('partner-code')).toBeVisible()
  expect(
    within(partnerRow).getByRole('button', { name: 'Copy redemption code' })
  ).toBeEnabled()
  expect(
    within(partnerRow).queryByRole('button', { name: 'Redeem' })
  ).toBeNull()
  await waitFor(() =>
    expect(useAuthStore.getState().auth.user?.quota).toBe(6000)
  )
})

it('requests the next page of prizes and shows winnings older than the first ten', async () => {
  const user = userEvent.setup()
  useAuthStore
    .getState()
    .auth.setUser({ id: 41, username: 'wheel-user', role: 1 })
  const list = vi
    .spyOn(api, 'get')
    .mockImplementation(async (_path, config) => {
      const page = config?.params.p ?? 1
      return {
        data: {
          success: true,
          data: {
            items:
              page === 1
                ? [prize]
                : [{ ...prize, id: 4, prize_name: 'Older reward' }],
            total: 11,
            page,
            page_size: 10,
          },
        },
      }
    })

  render(
    <QueryClientProvider client={new QueryClient()}>
      <WelfareMyPrizes />
    </QueryClientProvider>
  )

  await user.click(
    await screen.findByRole('button', { name: 'Go to next page' })
  )
  expect(await screen.findByText('Older reward')).toBeVisible()
  expect(list).toHaveBeenLastCalledWith(
    '/api/user/welfare/wheel/prizes',
    expect.objectContaining({ params: { p: 2, page_size: 10 } })
  )
})

it('applies account and prize filters together to the admin ledger', async () => {
  const user = userEvent.setup()
  const list = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        records: { items: [], total: 0, page: 1, page_size: 10 },
        participants: 0,
        draws: 0,
        awarded: 0,
        redeemed: 0,
      },
    },
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <WelfareDrawLedger />
    </QueryClientProvider>
  )

  const filters = screen.getByRole('form', { name: 'Filters' })
  await user.type(within(filters).getByLabelText('User ID'), '041')
  await user.click(
    within(filters).getByRole('button', { name: 'Apply Filters' })
  )
  expect(await within(filters).findByRole('alert')).toHaveTextContent(
    'Invalid user ID'
  )
  await user.clear(within(filters).getByLabelText('User ID'))
  await user.type(within(filters).getByLabelText('User ID'), '41')
  await user.type(
    within(filters).getByLabelText('Prize name'),
    'Platform reward'
  )
  await user.click(
    within(filters).getByRole('button', { name: 'Apply Filters' })
  )
  await waitFor(() =>
    expect(list).toHaveBeenLastCalledWith(
      '/api/welfare/admin/prizes/draws',
      expect.objectContaining({
        params: expect.objectContaining({
          p: 1,
          user_id: '41',
          prize_name: 'Platform reward',
        }),
      })
    )
  )
})
