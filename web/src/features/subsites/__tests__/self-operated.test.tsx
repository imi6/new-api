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

import { SubsiteSelfOperated } from '../components/self-operated'
import type { SupplyAccount, SupplyGroup } from '../supply-api'

vi.mock('@/features/channels/components/channel-type-badge', () => ({
  ChannelTypeLogo: ({ type }: { type: number }) => (
    <span data-testid={`platform-logo-${type}`} />
  ),
}))

const group: SupplyGroup = {
  id: 2,
  name: 'Restricted group',
  description: 'Low latency <b>Asia</b>',
  platform: 'openai',
  billing_mode: 'balance_only',
  ratio: 1.5,
  enabled: false,
  admin_disabled: true,
  version: 3,
}
const account: SupplyAccount = {
  id: 3,
  name: 'Account A',
  platform: 'openai',
  base_url: 'https://example.com',
  enabled: true,
  admin_disabled: false,
  group_ids: [2],
  has_api_key: true,
  version: 4,
}

function renderSupply(
  admin = false,
  readOnly = false,
  list = () => ({ groups: [group], accounts: [account] })
) {
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => ({
    data: {
      success: true,
      data: path.endsWith('/supply')
        ? list()
        : {
            scope: 'subsite.action',
            methods: [{ method: '2fa', available: true }],
            oauth_providers: [],
            password_encryption_enabled: false,
          },
    },
  }))
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <SubsiteSelfOperated siteId={7} admin={admin} readOnly={readOnly} />
    </QueryClientProvider>
  )
  return get
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('searches for a platform with its logo and saves the selected platform on a new group', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  renderSupply()
  const post = vi.spyOn(api, 'post').mockImplementation(async (path) => ({
    data: {
      success: true,
      data:
        path === '/api/verify'
          ? {
              proof_token: 'group-proof',
              method: '2fa',
              scope: 'subsite.action',
              expires_at: Math.floor(Date.now() / 1000) + 60,
            }
          : {},
    },
  }))
  await user.click(
    await screen.findByRole('button', { name: 'Create self-operated group' })
  )
  const editor = within(
    await screen.findByRole('dialog', { name: 'Create self-operated group' })
  )
  await user.type(editor.getByLabelText('Group name'), 'DeepSeek group')
  const platform = editor.getByRole('combobox', { name: 'Platform' })
  await user.click(platform)
  await user.type(platform, 'deep')
  const option = await screen.findByRole('option', { name: 'DeepSeek' })
  expect(within(option).getByTestId('platform-logo-43')).toBeInTheDocument()
  expect(screen.queryByRole('option', { name: 'Gemini' })).toBeNull()
  await user.click(option)
  expect(platform).toHaveValue('DeepSeek')
  expect(editor.getByTestId('platform-logo-43')).toBeInTheDocument()
  await user.click(editor.getByRole('button', { name: 'Save changes' }))
  await user.type(
    await screen.findByLabelText(/Authenticator code/, { selector: 'input' }),
    '123456'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/subsites/7/owner/supply/groups',
      expect.stringContaining('"platform":"43"'),
      expect.objectContaining({
        headers: expect.objectContaining({ 'X-Security-Proof': 'group-proof' }),
      })
    )
  )
})

it('finds groups by description and displays the saved description as plain text in the list and editor', async () => {
  const user = userEvent.setup()
  renderSupply(false, false, () => ({
    groups: [{ ...group, admin_disabled: false }],
    accounts: [],
  }))
  const search = await screen.findByRole('searchbox', {
    name: 'Search groups by name or description',
  })
  await user.type(search, 'missing')
  expect(screen.queryByRole('row', { name: /Restricted group/ })).toBeNull()
  await user.clear(search)
  await user.type(search, 'LATENCY')
  const row = screen.getByRole('row', { name: /Restricted group/ })
  expect(within(row).getByText('Low latency <b>Asia</b>')).toBeVisible()
  await user.click(within(row).getByRole('button', { name: 'Edit' }))
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Edit self-operated group' })
  )
  expect(dialog.getByLabelText('Description')).toHaveValue(
    'Low latency <b>Asia</b>'
  )
})

it('requires verification to lift the platform restriction without changing the owner settings', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  const get = renderSupply(true)
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        proof_token: 'status-proof',
        method: '2fa',
        scope: 'subsite.action',
        expires_at: Math.floor(Date.now() / 1000) + 60,
      },
    },
  })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const row = await screen.findByRole('row', { name: /Restricted group/ })
  expect(get).toHaveBeenCalledWith(
    '/api/admin/subsites/7/supply',
    expect.anything()
  )
  expect(within(row).getByText('Disabled by platform')).toBeVisible()
  expect(within(row).queryByRole('button', { name: 'Edit' })).toBeNull()
  expect(within(row).queryByRole('button', { name: 'Delete' })).toBeNull()
  await user.click(
    within(row).getByRole('button', { name: 'Lift platform restriction' })
  )
  expect(put).not.toHaveBeenCalled()
  await user.type(
    await screen.findByLabelText(/Authenticator code/, { selector: 'input' }),
    '123456'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith(
      '/api/admin/subsites/7/supply/groups/2/status',
      JSON.stringify({ enabled: true, version: 3 }),
      expect.objectContaining({
        headers: expect.objectContaining({
          'X-Security-Proof': 'status-proof',
        }),
      })
    )
  )
})

it('keeps moderated resources read-only for owners and requires a new key when editing the upstream address', async () => {
  const user = userEvent.setup()
  renderSupply()
  const row = await screen.findByRole('row', { name: /Restricted group/ })
  expect(within(row).getByRole('button', { name: 'Edit' })).toBeDisabled()
  expect(within(row).getByRole('button', { name: 'Delete' })).toBeDisabled()
  await user.click(screen.getByRole('tab', { name: 'Upstream accounts' }))
  const accountRow = within(screen.getByRole('row', { name: /Account A/ }))
  expect(accountRow.getByRole('button', { name: 'Delete' })).toBeDisabled()
  await user.click(accountRow.getByRole('button', { name: 'Edit' }))
  const form = within(
    await screen.findByRole('dialog', { name: 'Edit upstream account' })
  )
  const key = form.getByLabelText('API Key')
  expect(form.getByLabelText('Platform')).toBeDisabled()
  expect(
    form.getByText('Restricted group · Disabled by platform')
  ).toBeVisible()
  expect(key).toHaveValue('')
  expect(key).not.toBeRequired()
  const url = form.getByLabelText('API Base URL')
  await user.clear(url)
  await user.type(url, 'https://another.example.com')
  expect(key).toBeRequired()
})

it.each([true, false])(
  'hides all changes on a read-only subsite (admin=%s)',
  async (admin) => {
    renderSupply(admin, true)
    const row = await screen.findByRole('row', { name: /Restricted group/ })
    expect(within(row).queryByRole('button')).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Create self-operated group' })
    ).toBeNull()
  }
)

it('preserves links to restricted accounts and reloads the selection after a concurrent change', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  const editable = { ...group, name: 'Group A', admin_disabled: false }
  const locked = { ...account, id: 4, name: 'Locked', admin_disabled: true }
  const other: SupplyAccount = {
    ...account,
    id: 5,
    name: 'Other platform',
    platform: 'gemini',
    group_ids: [],
  }
  let version = 3
  const list = () => ({
    groups: [{ ...editable, version }],
    accounts: [
      account,
      { ...locked, group_ids: version === 3 ? [2] : [] },
      other,
    ],
  })
  renderSupply(false, false, list)
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        proof_token: 'links-proof',
        method: '2fa',
        scope: 'subsite.action',
        expires_at: Math.floor(Date.now() / 1000) + 60,
      },
    },
  })
  const put = vi.spyOn(api, 'put').mockImplementation(async () => {
    version++
    throw Object.assign(new Error('Conflict'), {
      response: {
        status: 409,
        data: {
          message: 'The data has changed. Please refresh and try again.',
        },
      },
    })
  })
  const manage = await screen.findByRole('button', {
    name: 'Manage linked accounts',
  })
  expect(screen.getByText('1 enabled / 2 linked')).toBeVisible()
  await user.click(manage)
  const dialog = within(
    await screen.findByRole('dialog', { name: 'Manage linked accounts' })
  )
  expect(dialog.queryByText('Other platform')).toBeNull()
  expect(dialog.getByRole('checkbox', { name: 'Locked' })).toBeChecked()
  expect(dialog.getByRole('checkbox', { name: 'Locked' })).toBeDisabled()
  expect(dialog.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  await user.click(dialog.getByRole('checkbox', { name: 'Account A' }))
  await user.click(dialog.getByRole('button', { name: 'Save changes' }))
  expect(put).not.toHaveBeenCalled()
  await user.type(
    await screen.findByLabelText(/Authenticator code/, { selector: 'input' }),
    '123456'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() => {
    expect(put).toHaveBeenCalledWith(
      '/api/subsites/7/owner/supply/groups/2/accounts',
      JSON.stringify({
        version: 3,
        previous_account_ids: [3, 4],
        account_ids: [4],
      }),
      expect.objectContaining({
        headers: expect.objectContaining({ 'X-Security-Proof': 'links-proof' }),
      })
    )
    expect(manage).toBeEnabled()
    expect(screen.queryByRole('dialog')).toBeNull()
  })
  await user.click(manage)
  expect(
    await screen.findByRole('checkbox', { name: 'Locked' })
  ).not.toBeChecked()
  expect(screen.getByRole('checkbox', { name: 'Account A' })).toBeChecked()
})
