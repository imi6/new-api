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
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { SupportTicketManagement } from '..'
import type { SupportTicket } from '../types'

const ticketPath = '/api/support/admin/tickets'
const client = new QueryClient()

afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.getState().auth.setUser(null)
})

it.each([
  {
    action: 'Close',
    status: 'closed',
    ticketId: 31,
    label: 'Closed',
  },
  {
    action: 'Reopen',
    status: 'open',
    ticketId: 32,
    label: 'Pending support',
  },
] as const)(
  '$action sends only the eligible ticket and refreshes its status',
  async ({ action, status, ticketId, label }) => {
    const user = userEvent.setup()
    const ticketFields = {
      user_id: 21,
      category: 'other',
      created_at: 1700000000,
      updated_at: 1700000001,
      last_reply_at: 1700000001,
      message_count: 2,
    } as const
    let tickets: SupportTicket[] = [
      { ...ticketFields, id: 31, status: 'waiting_user' },
      { ...ticketFields, id: 32, status: 'closed' },
    ]
    vi.spyOn(api, 'get').mockImplementation(async (url) => ({
      data: {
        success: true,
        data: url === ticketPath ? { items: tickets, total: 2 } : {},
      },
    }))
    const post = vi.spyOn(api, 'post').mockImplementation(async () => {
      tickets = tickets.map((ticket) =>
        ticket.id === ticketId ? { ...ticket, status } : ticket
      )
      return { data: { success: true, data: { requested: 1, updated: 1 } } }
    })
    useAuthStore
      .getState()
      .auth.setUser({ id: 11, username: 'admin', role: 100 })
    render(
      <QueryClientProvider client={client}>
        <SupportTicketManagement />
      </QueryClientProvider>
    )

    await user.click(await screen.findByRole('checkbox', { name: 'Select all' }))
    const toolbar = screen.getByRole('toolbar')
    expect(
      within(toolbar).getByRole('button', { name: 'Delete selected tickets' })
    ).toBeEnabled()
    const buttonName = `${action} selected tickets`
    await user.click(within(toolbar).getByRole('button', { name: buttonName }))
    const dialog = await screen.findByRole('alertdialog', {
      name: `${action} 1 selected tickets?`,
    })
    expect(post).not.toHaveBeenCalled()
    await user.click(within(dialog).getByRole('button', { name: buttonName }))

    const row = await screen.findByRole('row', {
      name: new RegExp(`#${ticketId}`),
    })
    expect(await within(row).findByText(label)).toBeVisible()
    expect(post).toHaveBeenCalledExactlyOnceWith(`${ticketPath}/batch-status`, {
      ids: [ticketId],
      status,
    })
    expect(screen.queryByRole('toolbar')).not.toBeInTheDocument()
  }
)
