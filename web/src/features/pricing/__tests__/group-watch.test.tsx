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

import { GroupLabelsContext } from '@/components/group-labels-context'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { GroupWatchDialog } from '../components/group-watch-dialog'

vi.mock('@/hooks/use-status', () => ({
  useStatus: () => ({
    status: { subsite_id: 7, subsite_commerce_enabled: true },
  }),
}))

const watchPath = '/api/user/self/group-watches'

function renderWatches() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <GroupLabelsContext
        value={{
          labels: {},
          presentation: {
            premium: { display_name: 'Premium access', sort_order: 1 },
          },
        }}
      >
        <GroupWatchDialog groups={['premium']} selectedGroup='premium' />
      </GroupLabelsContext>
    </QueryClientProvider>
  )
}

afterEach(() => {
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
})

it('does not request private group watches before login', () => {
  const get = vi.spyOn(api, 'get')
  renderWatches()
  expect(screen.queryByRole('button', { name: 'Group watches' })).toBeNull()
  expect(get).not.toHaveBeenCalled()
})

it('follows the selected group by canonical name and can unfollow it', async () => {
  useAuthStore.getState().auth.setUser({ id: 12, role: 1, username: 'member' })
  const user = userEvent.setup()
  let groups: string[] = []
  vi.spyOn(api, 'get').mockImplementation(async () => ({
    data: { success: true, data: { groups, events: [], unread_count: 0 } },
  }))
  const post = vi.spyOn(api, 'post').mockImplementation(async (_, input) => {
    const change = input as { group_name: string; enabled: boolean }
    groups = change.enabled ? [change.group_name] : []
    return { data: { success: true } }
  })

  renderWatches()
  await user.click(screen.getByRole('button', { name: 'Group watches' }))
  const dialog = await screen.findByRole('dialog')
  await user.click(
    await within(dialog).findByRole('button', { name: 'Follow' })
  )
  expect(post).toHaveBeenLastCalledWith(watchPath, {
    group_name: 'premium',
    enabled: true,
  })

  await user.click(
    await within(dialog).findByRole('button', {
      name: 'Unfollow Premium access',
    })
  )
  expect(post).toHaveBeenLastCalledWith(watchPath, {
    group_name: 'premium',
    enabled: false,
  })
  expect(await within(dialog).findByText('No followed groups')).toBeVisible()
})

it('shows old and new multipliers and clears the unread indicator', async () => {
  useAuthStore.getState().auth.setUser({ id: 12, role: 1, username: 'member' })
  const user = userEvent.setup()
  let read = false
  vi.spyOn(api, 'get').mockImplementation(async () => ({
    data: {
      success: true,
      data: {
        groups: ['premium'],
        unread_count: read ? 0 : 1,
        events: [
          {
            id: 1,
            group_name: 'premium',
            display_name: 'Premium access',
            old_ratio: 1.5,
            new_ratio: 2,
            created_at: 1796118400,
            read,
          },
        ],
      },
    },
  }))
  const post = vi.spyOn(api, 'post').mockImplementation(async () => {
    read = true
    return { data: { success: true } }
  })

  renderWatches()
  const trigger = screen.getByRole('button', { name: /Group watches/ })
  expect(await within(trigger).findByText('1')).toBeVisible()
  await user.click(trigger)
  const dialog = await screen.findByRole('dialog')
  await user.click(within(dialog).getByRole('tab', { name: 'Price alerts' }))
  expect(
    within(dialog).getByText(/Ratio changed from 1.5x to 2x/)
  ).toBeVisible()
  expect(within(dialog).getByText('Unread')).toBeVisible()
  await user.click(
    within(dialog).getByRole('button', { name: 'Mark all as read' })
  )
  expect(post).toHaveBeenCalledWith(`${watchPath}/read`, {})
  await waitFor(() => expect(within(dialog).queryByText('Unread')).toBeNull())
  await user.keyboard('{Escape}')
  expect(
    await screen.findByRole('button', { name: 'Group watches' })
  ).toBeVisible()
})
