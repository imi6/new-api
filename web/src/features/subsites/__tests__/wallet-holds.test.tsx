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

import type { SubsiteWalletHold } from '../api'
import { SubsiteWalletHolds } from '../components/wallet-holds'

it('offers manual review only for an unknown outcome and requires a matching reference', async () => {
  const user = userEvent.setup()
  const pending: SubsiteWalletHold = {
    id: 1,
    user_id: 15,
    team_id: 0,
    reference: 'known-request',
    quota: 1500,
    created_at: 1796112000,
    status: 'held',
    reviewed_by: 0,
    review_evidence: '',
    known_result: true,
    can_review: false,
    can_settle: false,
  }
  const unknown: SubsiteWalletHold = {
    ...pending,
    id: 2,
    reference: 'unknown-request',
    known_result: false,
    can_review: true,
    can_settle: true,
  }
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: { page: 1, page_size: 20, total: 2, items: [pending, unknown] },
    },
  })
  try {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <SubsiteWalletHolds siteId={7} />
      </QueryClientProvider>
    )
    const knownRow = await screen.findByRole('row', {
      name: /known-request.*Pending settlement/,
    })
    expect(
      within(knownRow).queryByRole('button', { name: 'Release held quota' })
    ).not.toBeInTheDocument()

    const unknownRow = screen.getByRole('row', {
      name: /unknown-request.*Review required/,
    })
    await user.click(
      within(unknownRow).getByRole('button', { name: 'Confirm usage charge' })
    )
    const dialog = await screen.findByRole('dialog', {
      name: 'Confirm usage charge',
    })
    expect(within(dialog).getByText('unknown-request')).toBeVisible()
    expect(
      within(dialog).getByRole('spinbutton', { name: 'Confirmed usage quota' })
    ).toBeRequired()
    expect(
      within(dialog).getByRole('textbox', { name: 'Settlement evidence' })
    ).toBeRequired()
  } finally {
    get.mockRestore()
  }
})
