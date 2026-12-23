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

import type { AffiliateCashConfig } from '@/features/affiliate-cash/types'
import { AffiliateWithdrawalCard } from '@/features/referral/components/affiliate-withdrawal-card'
import { api } from '@/lib/api'

import type { AdminSubsiteWithdrawal, Subsite } from '../api'
import {
  AdminSubsiteWithdrawalApplications,
  SubsiteWithdrawals,
} from '../components/withdrawals'
import * as verification from '../lib/use-subsite-verification'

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

it('reviews a withdrawal from the cross-site list against its original site and order version', async () => {
  const user = userEvent.setup()
  const order: AdminSubsiteWithdrawal = {
    id: 32,
    site_id: 7,
    site_name: 'First site',
    user_id: 1001,
    version: 1,
    amount: '3',
    fee: '1',
    net_amount: '2',
    status: 'pending',
    network: 'tron',
    address: 'recipient',
    config_version: 'v1',
    transaction_id: '',
    reason: '',
    created_at: 100,
    updated_at: 100,
    paid_at: 0,
    cancel_fee_policy: 'refund',
    failed_fee_policy: 'refund',
  }
  const items = [
    order,
    { ...order, id: 43, site_id: 19, site_name: 'Second site', user_id: 1002, version: 3 },
  ]
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data: url.endsWith('/summary')
        ? { pending_count: 2, completed_net_amount: '0', completed_fee: '0' }
        : { items, total: 2, page: 1, page_size: 20 },
    },
  }))
  const authorize = vi.fn(async (_site: number, _action: string, input: object) => ({
    body: JSON.stringify(input),
    token: 'review-proof',
  }))
  vi.spyOn(verification, 'useSubsiteVerification').mockReturnValue({
    authorize,
    isActive: false,
    dialogProps: {
      state: { phase: 'idle' },
      passkeyDomains: null,
      onCancel: vi.fn(),
      onRetry: vi.fn(),
      onInputChange: vi.fn(),
      onVerify: vi.fn(),
    },
  })
  const post = vi.spyOn(api, 'post').mockResolvedValue({ data: { success: true } })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminSubsiteWithdrawalApplications />
    </QueryClientProvider>
  )
  const row = await screen.findByRole('row', { name: /Second site/ })
  await user.click(within(row).getByRole('button', { name: 'Approve' }))
  const dialog = await screen.findByRole('alertdialog', { name: 'Approve' })
  await user.click(within(dialog).getByRole('button', { name: 'Approve' }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(authorize).toHaveBeenCalledWith(
    19,
    'withdrawal_review/43',
    expect.objectContaining({ action: 'approve', expected_version: 3 })
  )
  expect(post).toHaveBeenCalledWith(
    '/api/admin/subsites/19/withdrawals/43',
    JSON.stringify(authorize.mock.calls[0][2]),
    { headers: { 'Content-Type': 'application/json', 'X-Security-Proof': 'review-proof' } }
  )
})

it('shows effective withdrawal rules to the administrator without a withdrawal form', async () => {
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => ({
    data: {
      success: true,
      data: path === '/api/admin/subsites/7/withdrawals/config'
        ? {
            ...withdrawalConfig,
            fee_mode: 'percent',
            fee_percent: '0.5',
            cancel_fee_policy: 'retain',
            failed_fee_policy: 'retain',
          }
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
  expect(screen.getAllByText('Refund the full reserved amount')).toHaveLength(2)
  expect(screen.queryByRole('button', { name: 'Review withdrawal' })).toBeNull()
  expect(get.mock.calls.every(([url]) => url.startsWith('/api/admin/subsites/7/'))).toBe(true)
})

it('opens withdrawal history with the original reason and payment attempts', async () => {
  const user = userEvent.setup()
  const order: AdminSubsiteWithdrawal = {
    id: 32,
    site_id: 7,
    site_name: 'First site',
    user_id: 1001,
    version: 2,
    amount: '3',
    fee: '1',
    net_amount: '2',
    status: 'completed',
    network: 'tron',
    address: 'recipient',
    config_version: 'v1',
    transaction_id: '0x' + 'a'.repeat(64),
    reason: '',
    created_at: 100,
    updated_at: 110,
    paid_at: 0,
    cancel_fee_policy: 'refund',
    failed_fee_policy: 'refund',
    commission_debit_units: 2_000_000,
  }
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => ({
    data: {
      success: true,
      data: path.endsWith('/withdrawals/config')
        ? withdrawalConfig
        : path.endsWith('/withdrawals/32')
          ? {
              withdrawal: order,
              attempts: [
                {
                  id: 3,
                  operator_id: 1,
                  action: 'complete',
                  status: 'completed',
                  reason: 'Payment completed',
                  transaction_id: '0x' + 'a'.repeat(64),
                  actual_amount: '',
                  network: 'tron',
                  address: 'recipient',
                  created_at: 110,
                },
              ],
              corrections: [],
            }
          : { items: [order], total: 1, page: 1, page_size: 20 },
    },
  }))
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteWithdrawals site={site} admin />
    </QueryClientProvider>
  )

  await user.click(await screen.findByRole('button', { name: 'Details' }))

  expect(await screen.findByText('Payment completed')).toBeVisible()
  expect(screen.getByText('Complete payout')).toBeVisible()
  expect(screen.getAllByText('0x' + 'a'.repeat(64))).toHaveLength(2)
  expect(screen.getByText('Commission used')).toBeVisible()
  expect(get).toHaveBeenCalledWith(
    '/api/admin/subsites/7/withdrawals/32',
    expect.objectContaining({ signal: expect.any(AbortSignal) })
  )
})

it('shows both the U payout and the USD commission debit in the subsite confirmation', async () => {
  const user = userEvent.setup()
  const previewWithdrawal = vi.fn(async () => ({
    amount: '1.5',
    fee: '0.1',
    net_amount: '1.4',
    network: 'ethereum',
    address: 'recipient',
    config_version: 'test',
    cancel_fee_policy: 'refund' as const,
    failed_fee_policy: 'refund' as const,
    can_submit: true,
    reason: '',
    commission_debit_units: 1_234_567,
  }))
  render(
    <AffiliateWithdrawalCard
      summary={{
        config: withdrawalConfig,
        can_withdraw: true,
        withdrawal_reason: '',
      }}
      previewWithdrawal={previewWithdrawal}
      onChanged={async () => {}}
    />
  )

  await user.type(screen.getByLabelText('Withdrawal amount (U)'), '1.5')
  await user.click(screen.getByRole('combobox', { name: 'Receiving network' }))
  await user.click(await screen.findByRole('option', { name: 'Ethereum' }))
  await user.type(screen.getByLabelText('Receiving address'), 'recipient')
  await user.click(screen.getByRole('button', { name: 'Review withdrawal' }))

  expect(await screen.findByText('Withdrawal amount')).toBeVisible()
  expect(screen.getByText('Commission used')).toBeVisible()
  expect(screen.getByText(/\$1\.234567/)).toBeVisible()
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
