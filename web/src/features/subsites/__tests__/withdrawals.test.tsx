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
import { render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import type { AffiliateCashConfig } from '@/features/affiliate-cash/types'
import { api } from '@/lib/api'

import type { Subsite } from '../api'
import { SubsiteWithdrawals } from '../components/withdrawals'

const site: Subsite = {
  id: 7,
  owner_id: 11,
  slug: 'example',
  status: 'active',
  name: 'Example',
  tagline: '',
  contact: '',
  logo_url: '',
  footer: '',
  show_main_announcements: true,
  settlement_days: 7,
  commission_bps: 0,
  withdrawals_enabled: true,
  mixed_rebates: false,
  takeover_enabled: false,
  daily_operating_limit_units: 0,
  max_redeem_quota: 0,
}

const withdrawalConfig: AffiliateCashConfig = {
  exchange_enabled: false,
  withdrawal_enabled: true,
  exchange_rate: '1',
  minimum_withdrawal: '1',
  fee_mode: 'fixed',
  fee_fixed: '0',
  fee_percent: '',
  minimum_basis: 'requested',
  cancel_fee_policy: 'refund',
  failed_fee_policy: 'refund',
  networks: [{ id: 'ethereum', name: 'Ethereum', enabled: true }],
  version: 'test',
  currency: 'USDT',
  precision: 6,
}

afterEach(() => vi.restoreAllMocks())

it('shows effective withdrawal rules to the administrator without a withdrawal form', async () => {
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => ({
    data: {
      success: true,
      data: path === '/api/admin/subsites/7/withdrawals/config'
        ? { ...withdrawalConfig, fee_mode: 'percent', fee_percent: '0.5' }
        : { items: [], total: 0, page: 1, page_size: 20 },
    },
  }))
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteWithdrawals site={site} admin />
    </QueryClientProvider>
  )
  expect(await screen.findByText('Ethereum')).toBeVisible()
  expect(screen.getByText('0.5%')).toBeVisible()
  expect(screen.getByText('1 U')).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Review withdrawal' })).toBeNull()
  expect(get.mock.calls.every(([url]) => url.startsWith('/api/admin/subsites/7/'))).toBe(true)
})

it.each([
  ['suspended', true],
  ['closed', true],
  ['closed', false],
  ['pending', false],
] as const)(
  'uses the withdrawal configuration for a %s subsite (enabled=%s)',
  async (status, enabled) => {
    vi.spyOn(api, 'get').mockImplementation(async (path) => ({
      data: {
        success: true,
        data: path.endsWith('/withdrawals/config')
          ? { ...withdrawalConfig, withdrawal_enabled: enabled }
          : { items: [], total: 0, page: 1, page_size: 20 },
      },
    }))

    render(
      <QueryClientProvider client={new QueryClient()}>
        <SubsiteWithdrawals site={{ ...site, status }} admin={false} />
      </QueryClientProvider>
    )

    const review = await screen.findByRole('button', {
      name: 'Review withdrawal',
    })
    if (enabled) {
      expect(review).toBeEnabled()
    } else {
      expect(review).toBeDisabled()
      expect(
        screen.getByText('Withdrawal is currently unavailable')
      ).toBeVisible()
    }
  }
)
