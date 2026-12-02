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
import { formatQuota } from '@/lib/format'

import { SubsiteReferralRecords } from '../components/subsite-referral-records'

function renderRecords() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <SubsiteReferralRecords siteId={7} userId={13} />
    </QueryClientProvider>
  )
}

it('shows net credit and reversed quota independently, then retrieves the next page', async () => {
  const user = userEvent.setup()
  const record = {
    id: 21,
    business_date: '2026-12-01',
    finished_at: 1796170000,
    status: 'partially_reversed',
    proposed_quota: 5000000,
    credited_quota: 3000000,
    reversed_quota: 1000000,
  }
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { page: 1, page_size: 20, total: 21, items: [record] },
      },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          page: 2,
          page_size: 20,
          total: 21,
          items: [
            {
              ...record,
              id: 1,
              business_date: '2026-11-30',
              status: 'frozen',
              finished_at: 0,
            },
          ],
        },
      },
    })
  renderRecords()
  const row = await screen.findByRole('row', { name: /Partially reversed/ })
  expect(
    within(row).getByText(formatQuota(record.proposed_quota))
  ).toBeVisible()
  expect(
    within(row).getByText(formatQuota(record.credited_quota))
  ).toBeVisible()
  expect(
    within(row).getByText(formatQuota(record.reversed_quota))
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Go to next page' }))
  const frozen = await screen.findByRole('row', {
    name: /Frozen by payment disputes/,
  })
  expect(within(frozen).getByText('—')).toBeVisible()
  expect(get).toHaveBeenLastCalledWith(
    '/api/user/self/subsite-referrals/records',
    {
      params: { p: 2, page_size: 20 },
      signal: expect.any(AbortSignal),
    }
  )
})

it('allows retrying a failed request and shows an empty ledger when no entries exist', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get')
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: { page: 1, page_size: 20, total: 0, items: [] },
      },
    })
  renderRecords()
  await user.click(await screen.findByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No records')).toBeVisible()
  expect(screen.queryByRole('table')).not.toBeInTheDocument()
})
