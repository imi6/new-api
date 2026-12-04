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
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { Subsite, SubsiteRewardPolicy } from '../api'
import { SubsiteReferrals } from '../components/referrals'
import { SubsiteRewardPanel } from '../components/rewards'

vi.mock('../lib/use-subsite-verification', () => ({
  useSubsiteVerification: () => ({
    authorize: async (_site: number, _action: string, input: object) => ({
      body: JSON.stringify(input),
      token: 'test-proof',
    }),
    dialogProps: { state: { phase: 'idle' } },
    isActive: false,
  }),
}))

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
  withdrawals_enabled: false,
  mixed_rebates: true,
  takeover_enabled: false,
  daily_operating_limit_units: 0,
  max_redeem_quota: 0,
}

function renderReferrals(
  readOnly = false,
  initialSiteRate: number | null = 150,
  authorized = true
) {
  const root = '/api/subsites/7/owner/referrals'
  const policy = {
    authorized,
    enabled: authorized,
    rate_bps: initialSiteRate,
    base_rate_bps: 1000,
    max_rate_bps: 10000,
    available_commission_units: 1250000,
    owner_available_quota: 0,
    version: 3,
    requirements: {
      downstream_minimum: 500000,
      upstream_minimum: 1000000,
      rebate_groups: ['paid-group'],
    },
  }
  const member = {
    id: 19,
    username: 'test-member',
    rate_bps: null as number | null,
  }
  vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === root
          ? { ...policy }
          : {
              page: 1,
              total: 1,
              page_size: 20,
              items: [{ ...member }],
            },
    },
  }))
  const put = vi
    .spyOn(api, 'put')
    .mockImplementation(async (url, body: unknown) => {
      if (typeof body !== 'string') throw new Error('Expected a signed body')
      const update = JSON.parse(body)
      if (url === root) Object.assign(policy, update)
      if (url === `${root}/users/19`) member.rate_bps = update.rate_bps
      policy.version++
      return { data: { success: true } }
    })
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <SubsiteReferrals site={site} readOnly={readOnly} />
    </QueryClientProvider>
  )
  return put
}

it('groups settings and subsidy funds in the responsive row above individual rates', async () => {
  renderReferrals()

  const settings = await screen.findByRole('region', {
    name: 'Subsite referral rebate settings',
  })
  const funds = screen.getByRole('region', { name: 'Owner subsidy funds' })
  const overrides = screen.getByRole('region', {
    name: 'Individual rebate rates',
  })
  const overview = settings.parentElement

  expect(overview).toHaveClass(
    'grid',
    'lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]'
  )
  expect(overview).toContainElement(funds)
  expect(overview).not.toContainElement(overrides)
  expect(
    within(settings).getByRole('switch', {
      name: 'Enable subsite referral rebates',
    })
  ).toBeChecked()
  expect(within(funds).getByText('Available subsite commission')).toBeVisible()
  expect(within(funds).getByText("Owner's available balance")).toBeVisible()
  expect(
    within(funds).getByText('Commission settlement period: 7 days')
  ).toBeVisible()
  expect(within(funds).getAllByRole('listitem')).toHaveLength(4)
  expect(screen.getByText('Invitee paid-usage threshold')).toBeVisible()
  expect(screen.getByText('Inviter paid-usage threshold')).toBeVisible()
  expect(screen.getByText('paid-group')).toBeVisible()
})

it('sets a personal rate with the current version and restores the site rate when cleared', async () => {
  const user = userEvent.setup()
  const put = renderReferrals()
  await user.click(await screen.findByRole('button', { name: 'Edit' }))
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Individual rebate rates' })
  )
  await user.type(dialog.getByRole('spinbutton'), '0.75')
  await user.click(dialog.getByRole('button', { name: 'Save changes' }))
  await waitFor(() => expect(screen.getAllByText('0.75%')).toHaveLength(2))
  expect(put).toHaveBeenLastCalledWith(
    '/api/subsites/7/owner/referrals/users/19',
    JSON.stringify({ rate_bps: 75, version: 3 }),
    expect.objectContaining({
      headers: {
        'X-Security-Proof': 'test-proof',
        'Content-Type': 'application/json',
      },
    })
  )
  await user.click(screen.getByRole('button', { name: 'Edit' }))
  const nextDialog = within(
    await screen.findByRole('dialog', { name: 'Individual rebate rates' })
  )
  await user.clear(nextDialog.getByRole('spinbutton'))
  await user.click(nextDialog.getByRole('button', { name: 'Save changes' }))
  await waitFor(() => expect(screen.getByText('1.5%')).toBeVisible())
  expect(screen.getByText('Use default')).toBeVisible()
  expect(put).toHaveBeenLastCalledWith(
    '/api/subsites/7/owner/referrals/users/19',
    JSON.stringify({ rate_bps: null, version: 4 }),
    expect.anything()
  )
})

it('inherits the main site rate and previews the owner contribution above it', async () => {
  const user = userEvent.setup()
  const put = renderReferrals(false, null)
  expect(
    await screen.findByText('Platform share 10% · Your share 0%')
  ).toBeVisible()
  const rate = screen.getByRole('spinbutton', {
    name: 'Default subsite rebate rate (%)',
  })
  await user.type(rate, '11')
  expect(screen.getByText('Platform share 10% · Your share 1%')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/subsites/7/owner/referrals',
      JSON.stringify({ enabled: true, rate_bps: 1100, version: 3 }),
      expect.anything()
    )
  )
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Edit' })).toBeEnabled()
  )
  await user.clear(
    screen.getByRole('spinbutton', { name: 'Default subsite rebate rate (%)' })
  )
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenLastCalledWith(
      '/api/subsites/7/owner/referrals',
      JSON.stringify({ enabled: true, rate_bps: null, version: 4 }),
      expect.anything()
    )
  )
})

it('keeps the policy and individual rates read-only for a locked subsite', async () => {
  const put = renderReferrals(true)
  expect(await screen.findByRole('button', { name: 'Edit' })).toBeDisabled()
  expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true')
  expect(screen.getByRole('spinbutton')).toBeDisabled()
  expect(
    screen.queryByRole('button', { name: 'Save changes' })
  ).not.toBeInTheDocument()
  expect(put).not.toHaveBeenCalled()
})

it('explains who can enable referral rebates when the platform has disabled them', async () => {
  renderReferrals(false, null, false)

  expect(
    await screen.findByText(/contact the platform administrator to enable them/i)
  ).toBeVisible()
  expect(screen.queryByRole('switch')).not.toBeInTheDocument()
})

it('lets an administrator update a rebate budget while displaying the inherited rate', async () => {
  const user = userEvent.setup()
  const reward = { enabled: false, quota: 0, daily_limit: 0, total_limit: 0 }
  const policy: SubsiteRewardPolicy = {
    site_id: site.id,
    version: 3,
    telegram_notifications: false,
    checkin: reward,
    telegram_trial: reward,
    base_rate_bps: 1000,
    consume_rebate_daily_limit: 800,
    consume_rebate_total_limit: 1200,
  }
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: policy },
  })
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true },
  })
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <SubsiteRewardPanel site={site} />
    </QueryClientProvider>
  )

  expect(
    await screen.findByText('Inherits the main site rebate rate of 10%.')
  ).toBeVisible()
  expect(screen.getByText(/set both limits to 0/i)).toBeVisible()
  expect(
    screen.queryByRole('spinbutton', { name: 'Rebate rate (basis points)' })
  ).not.toBeInTheDocument()
  const dailyLimit = screen.getByRole('spinbutton', {
    name: 'Daily budget (quota units)',
  })
  await user.clear(dailyLimit)
  await user.type(dailyLimit, '950')
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/admin/subsites/7/rewards',
      JSON.stringify({
        telegram_notifications: false,
        checkin: reward,
        telegram_trial: reward,
        consume_rebate_daily_limit: 950,
        consume_rebate_total_limit: 1200,
        site_id: site.id,
        version: 3,
      }),
      expect.anything()
    )
  )
})
