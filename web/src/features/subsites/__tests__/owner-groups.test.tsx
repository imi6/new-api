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

import type { Subsite, SubsiteGroup } from '../api'
import { OwnerGroups } from '../components/owner-groups'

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
  mixed_rebates: false,
  takeover_enabled: false,
  daily_operating_limit_units: 0,
  max_redeem_quota: 0,
}

const groups: SubsiteGroup[] = [
  { group_name: 'alpha', base_ratio: 1, retail_ratio: 1, revision: 10 },
  { group_name: 'beta', base_ratio: 1.5, retail_ratio: 1.5, revision: 20 },
  { group_name: 'gamma', base_ratio: 4, retail_ratio: 4, revision: 30 },
].map((group) => ({
  ...group,
  display_name: '',
  description: '',
  authorized: true,
  enabled: true,
}))

function renderGroups(readOnly = false, entries = groups) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <OwnerGroups site={site} groups={entries} readOnly={readOnly} />
    </QueryClientProvider>
  )
}

it('shows both prices and the exact markup for a group found by ID or display name', async () => {
  const user = userEvent.setup()
  renderGroups(false, [
    {
      ...groups[0],
      id: 10,
      group_name: 'Kiro',
      platform: '14',
      display_name: 'Coding',
      base_ratio: 0.05,
      retail_ratio: 0.055,
    },
    { ...groups[1], id: 21 },
  ])

  const search = screen.getByPlaceholderText(/search.*group.*id/i)
  await user.type(search, '#10')
  const row = screen.getByRole('row', { name: /Kiro/ })
  for (const value of [
    '#10',
    'Coding',
    'Anthropic',
    '0.05x',
    '0.055x',
    '+0.0050x',
  ]) {
    expect(within(row).getByText(value)).toBeVisible()
  }
  expect(screen.queryByRole('row', { name: /beta/ })).toBeNull()
  await user.clear(search)
  await user.type(search, 'coding')
  expect(screen.getByRole('row', { name: /Kiro/ })).toBeVisible()
})

it('excludes a platform-disabled group from pricing, search and bulk updates', async () => {
  const user = userEvent.setup()
  renderGroups(false, [
    groups[0],
    { ...groups[1], platform_disabled: true },
    { ...groups[2], enabled: false },
  ])

  expect(screen.getByRole('row', { name: /alpha/ })).toBeVisible()
  expect(screen.getByRole('row', { name: /gamma/ })).toBeVisible()
  expect(screen.queryByRole('row', { name: /beta/ })).toBeNull()
  expect(screen.getByRole('button', { name: 'Apply to 2 groups' })).toBeVisible()

  await user.type(screen.getByPlaceholderText(/search.*group.*id/i), 'beta')
  expect(screen.queryByRole('row', { name: /beta/ })).toBeNull()
  expect(screen.queryByRole('button', { name: /apply to/i })).toBeNull()
})

it('applies the percentage only to selected rows and respects the absolute multiplier limit', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  renderGroups(false, [
    { ...groups[0], base_ratio: 0.05, retail_ratio: 0.05 },
    groups[1],
    { ...groups[2], base_ratio: 45000, retail_ratio: 45000, enabled: false },
  ])

  await user.click(screen.getByRole('checkbox', { name: 'Select alpha' }))
  await user.click(screen.getByRole('checkbox', { name: 'Select gamma' }))
  const percent = screen.getByRole('spinbutton', {
    name: 'Markup on platform floor (%)',
  })
  await user.clear(percent)
  await user.type(percent, '300')
  await user.click(screen.getByRole('button', { name: 'Apply to 2 groups' }))
  const confirm = await screen.findByRole('alertdialog')
  expect(put).not.toHaveBeenCalled()
  await user.click(
    within(confirm).getByRole('button', { name: 'Save changes' })
  )
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(put).toHaveBeenCalledWith('/api/subsites/7/owner/groups', {
    groups: [
      expect.objectContaining({
        group_name: 'alpha',
        retail_ratio: 0.2,
        enabled: true,
        revision: 10,
      }),
      expect.objectContaining({
        group_name: 'gamma',
        retail_ratio: 100000,
        enabled: false,
        revision: 30,
      }),
    ],
  })
})

it('confirms publishing at the floor and sends only the chosen hidden group', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  renderGroups(false, [
    { ...groups[0], enabled: false, configured: true },
    groups[1],
  ])
  await user.click(screen.getByRole('button', { name: /^Hidden.*1/ }))
  expect(screen.queryByRole('row', { name: /beta/ })).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Show alpha' }))
  const confirm = await screen.findByRole('alertdialog', {
    name: 'Review prices',
  })
  expect(put).not.toHaveBeenCalled()
  await user.click(
    within(confirm).getByRole('button', { name: 'Save changes' })
  )
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/subsites/7/owner/groups', {
      groups: [
        expect.objectContaining({
          group_name: 'alpha',
          enabled: true,
          retail_ratio: 1,
          revision: 10,
        }),
      ],
    })
  )
})

it('moves a price below the updated platform floor to awaiting setup', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  renderGroups(false, [
    {
      ...groups[0],
      base_ratio: 3,
      retail_ratio: 2,
      enabled: false,
      configured: true,
      needs_reconfigure: true,
    },
    groups[1],
  ])

  const pending = screen.getByRole('button', { name: /Awaiting setup.*1/ })
  await user.click(pending)
  const row = screen.getByRole('row', { name: /alpha/ })
  expect(within(row).getByText('Awaiting setup')).toBeVisible()
  expect(screen.queryByRole('row', { name: /beta/ })).toBeNull()

  await user.click(within(row).getByRole('button', { name: 'Edit alpha' }))
  const dialog = await screen.findByRole('dialog', { name: 'Edit group: alpha' })
  const price = within(dialog).getByRole('spinbutton', {
    name: 'Retail multiplier',
  })
  await user.clear(price)
  await user.type(price, '3.5')
  await user.click(
    within(dialog).getByRole('switch', {
      name: 'Show this group to subsite users',
    })
  )
  await user.click(
    within(dialog).getByRole('button', { name: 'Save changes' })
  )

  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/subsites/7/owner/groups', {
      groups: [
        expect.objectContaining({
          group_name: 'alpha',
          enabled: true,
          retail_ratio: 3.5,
          revision: 10,
        }),
      ],
    })
  )
})

it('keeps prices searchable without offering write actions in read-only mode', async () => {
  const user = userEvent.setup()
  renderGroups(true)
  await user.type(screen.getByPlaceholderText(/search.*group.*id/i), 'beta')
  expect(screen.getByRole('row', { name: /beta/ })).toBeVisible()
  expect(screen.queryByRole('checkbox')).toBeNull()
  expect(
    screen.queryByRole('button', { name: /apply to|edit beta|hide beta/i })
  ).toBeNull()
})

it('shows only the platform floor and saves a price above three times the floor', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  renderGroups(false, [{ ...groups[0], base_ratio: 0.7, retail_ratio: 1 }])
  expect(screen.getByText('0.7x')).toBeVisible()
  expect(screen.queryByText(/≤\s*2\.1x/)).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Edit alpha' }))
  const dialog = await screen.findByRole('dialog', {
    name: 'Edit group: alpha',
  })
  const price = within(dialog).getByRole('spinbutton', {
    name: 'Retail multiplier',
  })
  const save = within(dialog).getByRole('button', { name: 'Save changes' })
  await user.clear(price)
  await user.type(price, '0.6')
  await user.click(save)
  await waitFor(() => expect(price).toHaveAttribute('aria-invalid', 'true'))
  expect(put).not.toHaveBeenCalled()
  await user.clear(price)
  await user.type(price, '2.2')
  await user.click(save)
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/subsites/7/owner/groups', {
      groups: [
        expect.objectContaining({
          group_name: 'alpha',
          retail_ratio: 2.2,
          revision: 10,
        }),
      ],
    })
  )
})
