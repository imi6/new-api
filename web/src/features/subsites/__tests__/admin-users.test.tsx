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
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { AdminSiteDetail } from '../components/admin-site-detail'

it('shows the selected subsite’s registered users and searches from page one', async () => {
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const get = vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    if (url === '/api/admin/subsites/19') {
      const site = {
        id: 19,
        name: 'Example',
        status: 'active',
        settlement_days: 7,
        commission_bps: 10000,
        withdrawals_enabled: true,
        invoice_enabled: false,
        mixed_rebates: false,
        daily_operating_limit_units: 0,
        max_redeem_quota: 0,
      }
      return { data: { success: true, data: { site } } }
    }
    if (url === '/api/admin/subsites/19/users/42/tokens') {
      return {
        data: {
          success: true,
          data: {
            page: 1, page_size: 20, total: 1,
            items: [{ id: 12, name: 'Member key', key: 'masked…1234', status: 1 }],
          },
        },
      }
    }
    if (url !== '/api/admin/subsites/19/users' || config?.params?.details !== 1) {
      throw new Error('Section data unavailable')
    }
    const { p, page_size, keyword } = config?.params ?? {}
    const member = {
      id: p === 1 ? 42 : 16,
      username: p === 1 ? 'first-member' : 'older-member',
      display_name: 'Registered member',
      status: 1,
      created_at: 0,
      key_count: 1,
      paid_top_up_quota: 80000,
      wallet: {
        available_quota: 36000,
        spent_quota: 44000,
        settled_requests: 27,
        last_settled_at: 1700000000,
      },
    }
    const items = !keyword || keyword === String(member.id) ? [member] : []
    const total = keyword ? items.length : 21
    return {
      data: { success: true, data: { page: p, page_size, total, items } },
    }
  })
  try {
    render(
      <QueryClientProvider client={client}>
        <AdminSiteDetail id={19} onRemoved={vi.fn()} />
      </QueryClientProvider>
    )
    await user.click(
      await screen.findByRole('tab', { name: 'Registered users' })
    )
    const row = await screen.findByRole('row', { name: /42 first-member/ })
    expect(within(row).getByText('Registered member')).toBeVisible()
    expect(within(row).getByText('Active')).toBeVisible()
    expect(within(row).getByText('—')).toBeVisible()
    expect(within(row).getByText('27')).toBeVisible()
    expect(within(row).queryByRole('button', { name: 'Disable' })).toBeNull()
    await user.click(within(row).getByRole('button', { name: 'API Keys' }))
    expect(await screen.findByText('masked…1234')).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Disable' })).toBeNull()
    await user.keyboard('{Escape}')
    await user.click(screen.getByRole('button', { name: 'Go to next page' }))
    expect(await screen.findByText('older-member')).toBeVisible()
    const search = screen.getByRole('searchbox')
    await user.type(search, '42{Enter}')
    expect(await screen.findByText('first-member')).toBeVisible()
    expect(screen.queryByText('older-member')).not.toBeInTheDocument()
    await user.clear(search)
    await user.type(search, 'missing{Enter}')
    expect(await screen.findByText('No Users Found')).toBeVisible()
    expect(screen.queryByText('first-member')).not.toBeInTheDocument()
  } finally {
    get.mockRestore()
    client.clear()
  }
})
