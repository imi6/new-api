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

import type { SubsiteSubscriptionOrder } from '../api'
import { SubsiteSubscriptionOrdersPanel } from '../components/subscription-orders'

afterEach(() => vi.restoreAllMocks())

it('requires payment evidence to retry a processing refund', async () => {
  const user = userEvent.setup()
  const processing: SubsiteSubscriptionOrder = {
    id: 1,
    user_id: 15,
    plan_id: 2,
    trade_no: 'processing-refund',
    status: 'success',
    paid_minor: 200,
    closure_refund: 'processing',
    closure_refund_minor: 100,
    closure_refund_version: 1,
  }
  const refunded: SubsiteSubscriptionOrder = {
    ...processing,
    id: 2,
    trade_no: 'completed-refund',
    closure_refund: 'refunded',
  }
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        page: 1,
        page_size: 20,
        total: 2,
        items: [processing, refunded],
      },
    },
  })

  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteSubscriptionOrdersPanel site={{ id: 7, status: 'closed' }} />
    </QueryClientProvider>
  )

  const completed = await screen.findByRole('row', { name: /completed-refund/ })
  expect(
    within(completed).queryByRole('button', {
      name: 'Confirm failure and retry',
    })
  ).not.toBeInTheDocument()
  const pending = screen.getByRole('row', { name: /processing-refund/ })
  await user.click(
    within(pending).getByRole('button', { name: 'Confirm failure and retry' })
  )
  const dialog = await screen.findByRole('dialog', {
    name: 'Confirm failure and retry',
  })
  expect(
    within(dialog).getByRole('textbox', { name: 'Payment evidence' })
  ).toBeRequired()
})
