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
import { webcrypto } from 'node:crypto'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { Subsite, SubsiteGroup } from '../api'
import { AdminSubsiteGroups } from '../components/admin-groups'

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
  {
    id: 31,
    group_name: 'GPT stable',
    display_name: 'Core plan',
    description: '',
    authorized: true,
    enabled: true,
    base_ratio: 1,
    retail_ratio: 2,
  },
  {
    id: 52,
    group_name: 'Claude test',
    display_name: 'Private pricing',
    description: '',
    authorized: true,
    enabled: false,
    base_ratio: 1,
    retail_ratio: 1,
  },
  {
    id: 73,
    group_name: 'Claude reserve',
    display_name: 'Parked',
    description: '',
    authorized: false,
    enabled: false,
    configured: false,
    base_ratio: 2,
    retail_ratio: 2,
  },
]

function renderGroups(
  platformGroupRatios?: Record<string, number>,
  assignedGroups = groups
) {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        scope: 'subsite.action',
        methods: [{ method: 'password', available: true }],
        oauth_providers: [],
        password_encryption_enabled: false,
      },
    },
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminSubsiteGroups
        site={site}
        groups={assignedGroups}
        platformGroupRatios={platformGroupRatios}
      />
    </QueryClientProvider>
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
})

it('filters by authorization and group ID while preserving hidden row edits', async () => {
  const user = userEvent.setup()
  renderGroups()

  const input = screen.getAllByRole('spinbutton', {
    name: 'Base multiplier',
  })[0]
  await user.clear(input)
  await user.type(input, '1.5')
  await user.click(screen.getByRole('button', { name: 'Unauthorized 1' }))
  expect(screen.getByText('Claude reserve')).toBeVisible()
  expect(screen.getByText('GPT stable')).not.toBeVisible()
  expect(screen.getByText('Claude test')).not.toBeVisible()

  const search = screen.getByRole('searchbox', { name: 'Search groups...' })
  await user.type(search, '#52')
  expect(screen.getByText('No groups match your filters')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'All 3' }))
  expect(screen.getByText('Claude test')).toBeVisible()
  expect(screen.getByText('Claude reserve')).not.toBeVisible()

  await user.click(screen.getByRole('button', { name: 'Clear filters' }))
  expect(screen.getByText('GPT stable')).toBeVisible()
  expect(input).toHaveValue(1.5)
})

it('authorizes only the matched groups and publishes defaults at their individual base multipliers', async () => {
  const user = userEvent.setup()
  const disabledGroup: SubsiteGroup = {
    ...groups[2],
    id: 74,
    group_name: 'Claude reserve disabled',
    authorized: true,
    enabled: true,
    platform_disabled: true,
  }
  renderGroups(
    {
      'Claude reserve premium': 1.5,
      'Claude reserve disabled': 2,
      'GPT stable': 1,
      auto: 1,
    },
    [...groups, disabledGroup]
  )
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: [] },
  })

  expect(screen.getByText('Claude reserve premium')).toBeVisible()
  expect(screen.queryByText('Claude reserve disabled')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'All 4' })).toBeVisible()
  expect(screen.getByRole('button', { name: 'Authorized 2' })).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Unauthorized 2' }))
  await user.type(screen.getByRole('searchbox'), 'reserve')
  await user.click(screen.getByRole('button', { name: 'Configure' }))
  expect(
    screen.getAllByRole('spinbutton', { name: 'Base multiplier' })[0]
  ).toBeVisible()
  await user.click(
    screen.getByRole('button', { name: 'Authorize filtered groups (2)' })
  )

  expect(await screen.findByRole('alertdialog')).toBeVisible()
  expect(post).toHaveBeenCalledWith('/api/admin/subsites/7/groups/preview', {
    groups: [
      { ...groups[2], authorized: true, enabled: true },
      {
        group_name: 'Claude reserve premium',
        display_name: '',
        description: '',
        authorized: true,
        enabled: true,
        base_ratio: 1.5,
        retail_ratio: 1.5,
        create_only: true,
      },
    ],
  })
})

it.each([
  { editBase: false, authorize: true, ratio: 2.2 },
  { editBase: true, authorize: true, ratio: 2.5 },
  { editBase: false, authorize: false, ratio: 2.2 },
])(
  'opens an authorized draft using the platform multiplier and previews only the chosen values ($editBase, $authorize)',
  async ({ editBase, authorize, ratio }) => {
    const user = userEvent.setup()
    renderGroups({ 'New group': 2.2 })
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: true, data: [] },
    })
    const save = vi.spyOn(api, 'put')
    await user.type(screen.getByRole('searchbox'), 'New group')
    await user.click(await screen.findByRole('button', { name: 'Configure' }))
    const base = screen.getByRole('spinbutton', { name: 'Base multiplier' })
    expect(base).toHaveValue(2.2)
    expect(screen.getByText('Not configured')).toBeVisible()
    const authorization = screen.getByRole('switch', { name: 'Authorized' })
    expect(authorization).toBeChecked()
    expect(post).not.toHaveBeenCalled()
    if (!authorize) await user.click(authorization)
    if (editBase) {
      await user.clear(base)
      await user.type(base, String(ratio))
    }
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByRole('alertdialog')).toBeVisible()
    expect(post).toHaveBeenCalledWith('/api/admin/subsites/7/groups/preview', {
      groups: [
        expect.objectContaining({
          group_name: 'New group',
          base_ratio: ratio,
          retail_ratio: ratio,
          authorized: authorize,
          enabled: authorize,
          create_only: true,
        }),
      ],
    })
    expect(save).not.toHaveBeenCalled()
  }
)

it('limits a bulk revocation to matched authorizations and verifies before saving', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  renderGroups()
  const post = vi.spyOn(api, 'post').mockImplementation(async (url) => ({
    data: {
      success: true,
      data: url.endsWith('/preview')
        ? []
        : {
            proof_token: 'groups-proof',
            method: 'password',
            scope: 'subsite.action',
            expires_at: Math.floor(Date.now() / 1000) + 300,
          },
    },
  }))
  const save = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: null } })

  await user.type(screen.getByRole('searchbox'), 'claude')
  await user.click(
    screen.getByRole('button', { name: 'Revoke filtered authorizations (1)' })
  )

  const dialog = await screen.findByRole('alertdialog', {
    name: 'Group pricing impact',
  })
  expect(dialog).toHaveTextContent('Claude test')
  expect(dialog).not.toHaveTextContent('Claude reserve')
  expect(dialog).not.toHaveTextContent('GPT stable')
  const group = { ...groups[1], authorized: false }
  expect(post).toHaveBeenCalledWith('/api/admin/subsites/7/groups/preview', {
    groups: [group],
  })
  expect(save).not.toHaveBeenCalled()

  await user.click(within(dialog).getByRole('button', { name: 'Save changes' }))
  await user.type(
    await screen.findByLabelText('Password', { selector: 'input' }),
    'test-password'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))

  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      '/api/admin/subsites/7/groups',
      JSON.stringify({ groups: [group] }),
      {
        headers: {
          'Content-Type': 'application/json',
          'X-Security-Proof': 'groups-proof',
        },
      }
    )
  )
})

it('previews the new base multiplier and surfaces an out-of-range listing before saving', async () => {
  const user = userEvent.setup()
  renderGroups()
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: [
        {
          site_id: site.id,
          group_id: 31,
          group_name: 'GPT stable',
          current_base_ratio: 1,
          next_base_ratio: 2.5,
          retail_ratio: 2,
          affected_user_count: 0,
          affected_user_ids: [],
          will_disable: true,
        },
      ],
    },
  })

  await user.type(screen.getByRole('searchbox'), 'core plan')
  const input = screen.getByRole('spinbutton', {
    name: 'Base multiplier for filtered groups',
  })
  await user.type(input, '2.5')
  await user.click(
    screen.getByRole('button', { name: 'Set filtered base multipliers (1)' })
  )

  const dialog = await screen.findByRole('alertdialog', {
    name: 'Group pricing impact',
  })
  expect(dialog).toHaveTextContent('GPT stable')
  expect(dialog).toHaveTextContent('Disabled')
  expect(dialog).not.toHaveTextContent('Claude test')
  expect(post).toHaveBeenCalledWith('/api/admin/subsites/7/groups/preview', {
    groups: [{ ...groups[0], base_ratio: 2.5 }],
  })
})
