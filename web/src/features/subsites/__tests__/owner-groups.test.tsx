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
  max_markup: 3,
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

it('applies a common multiplier and enablement only to selected rows before saving once', async () => {
  const user = userEvent.setup()
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: null },
  })
  renderGroups()

  const selectAll = screen.getByRole('checkbox', { name: 'Select all' })
  await user.click(selectAll)
  expect(selectAll).toBeChecked()
  expect(screen.getByText('Invalid group settings')).toBeInTheDocument()

  await user.click(screen.getByRole('checkbox', { name: 'Select gamma' }))
  expect(selectAll).toBePartiallyChecked()
  expect(screen.getByText('Allowed range: 1.5 to 3')).toBeInTheDocument()

  const multiplier = screen.getByRole('spinbutton', {
    name: 'Retail multiplier',
    description: 'Allowed range: 1.5 to 3',
  })
  const apply = screen.getByRole('button', { name: 'Apply to draft' })
  await user.type(multiplier, '4')
  expect(apply).toBeDisabled()
  await user.clear(multiplier)
  await user.type(multiplier, '2.25')
  expect(apply).toBeEnabled()
  await user.click(apply)

  const switches = screen.getAllByRole('switch', { name: 'Enabled' })
  await user.click(screen.getByRole('button', { name: 'Disable' }))
  expect(switches[0]).not.toBeChecked()
  expect(switches[1]).not.toBeChecked()
  expect(switches[2]).toBeChecked()

  await user.click(screen.getByRole('button', { name: 'Enable' }))
  expect(switches[0]).toBeChecked()
  expect(switches[1]).toBeChecked()
  await user.click(screen.getByRole('button', { name: 'Disable' }))
  expect(put).not.toHaveBeenCalled()

  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
  expect(put).toHaveBeenCalledWith('/api/subsites/7/owner/groups', {
    groups: [
      {
        group_name: 'alpha',
        display_name: '',
        description: '',
        enabled: false,
        retail_ratio: 2.25,
        revision: 10,
      },
      {
        group_name: 'beta',
        display_name: '',
        description: '',
        enabled: false,
        retail_ratio: 2.25,
        revision: 20,
      },
    ],
  })
  await waitFor(() => expect(selectAll).not.toBeChecked())
})

it('keeps group pricing read-only when editing is unavailable', () => {
  renderGroups(true)

  expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
})

it('limits bulk selection to the filtered groups and saves just the edited quotes', async () => {
  const user = userEvent.setup()
  const put = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: null },
  })
  renderGroups(false, [
    { ...groups[0], enabled: false, configured: true },
    { ...groups[1], enabled: true, configured: false },
    groups[2],
  ])

  const filter = screen.getByRole('combobox', { name: 'Group visibility' })
  await user.click(filter)
  expect(
    await screen.findByRole('option', { name: 'Visible (2)' })
  ).toBeVisible()
  await user.click(screen.getByRole('option', { name: 'Hidden (1)' }))
  expect(screen.getByRole('checkbox', { name: 'Select alpha' })).toBeVisible()
  expect(screen.queryByRole('checkbox', { name: 'Select beta' })).toBeNull()
  expect(screen.queryByRole('checkbox', { name: 'Select gamma' })).toBeNull()

  await user.click(
    screen.getByRole('checkbox', { name: 'Select filtered groups' })
  )
  await user.click(screen.getByRole('button', { name: 'Enable' }))
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  const review = await screen.findByRole('alertdialog', {
    name: 'Review prices',
  })
  expect(within(review).getByText('alpha')).toBeVisible()
  expect(within(review).queryByText('beta')).toBeNull()
  expect(put).not.toHaveBeenCalled()
  await user.click(within(review).getByRole('button', { name: 'Save changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/subsites/7/owner/groups', {
      groups: [
        {
          group_name: 'alpha',
          display_name: '',
          description: '',
          enabled: true,
          retail_ratio: 1,
          revision: 10,
        },
      ],
    })
  )
})

it('clears a previous selection when changing the search scope', async () => {
  const user = userEvent.setup()
  renderGroups()

  await user.click(screen.getByRole('checkbox', { name: 'Select alpha' }))
  await user.type(
    screen.getByRole('textbox', {
      name: 'Search groups by name or description',
    }),
    'beta'
  )
  expect(
    screen.getByRole('checkbox', { name: 'Select beta' })
  ).not.toBeChecked()
  expect(screen.queryByRole('button', { name: 'Disable' })).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Clear filters' }))
  expect(
    screen.getByRole('checkbox', { name: 'Select alpha' })
  ).not.toBeChecked()
})
