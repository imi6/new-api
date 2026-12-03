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

import type { Subsite } from '../api'
import { SubsiteOperatingCredit } from '../components/operating-credit'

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

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('shows transfer and code history together with a separate create dialog', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        items: [
          {
            id: 1,
            operation_id: 1,
            quota: 1,
            expires_at: 0,
            status: 'used',
            used_by: 2,
          },
        ],
        total: 1,
        page: 1,
        page_size: 20,
      },
    },
  })

  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteOperatingCredit site={site} />
    </QueryClientProvider>
  )

  expect(await screen.findByRole('table')).toBeVisible()
  const createButton = screen.getByRole('button', {
    name: 'Create redemption codes',
  })
  expect(screen.getByRole('button', { name: 'Transfer' })).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Generate' })).toBeNull()

  await user.click(createButton)
  const dialog = await screen.findByRole('dialog', {
    name: 'Create redemption codes',
  })
  expect(within(dialog).getByRole('button', { name: 'Generate' })).toBeVisible()

  await user.keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(createButton).toBeVisible()
  expect(screen.getByRole('table')).toBeVisible()
})

it.each(['standard', 'bonus'] as const)(
  'keeps %s batches separate and preserves the reference on retry',
  async (kind) => {
    vi.stubGlobal('crypto', webcrypto)
    const user = userEvent.setup()
    const queryClient = new QueryClient()
    const bodies: string[] = []
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
      data: {
        success: true,
        data:
          url === '/api/verify/methods'
            ? {
                scope: 'subsite.action',
                methods: [{ method: '2fa', available: true }],
                oauth_providers: [],
                password_encryption_enabled: false,
              }
            : { items: [], total: 0, page: 1, page_size: 20 },
      },
    }))
    vi.spyOn(api, 'post').mockImplementation(async (url, body) => {
      if (url === '/api/verify') {
        return {
          data: {
            success: true,
            data: {
              proof_token: 'one-use-proof',
              method: '2fa',
              scope: 'subsite.action',
              expires_at: Math.floor(Date.now() / 1000) + 60,
            },
          },
        }
      }
      expect(url).toBe('/api/subsites/7/owner/redeem-codes')
      if (typeof body !== 'string') throw new Error('Expected a signed body')
      bodies.push(body)
      if (bodies.length === 1) throw new Error('Connection lost')
      return {
        data: { success: true, data: [{ code: 'code-a' }, { code: 'code-b' }] },
      }
    })

    render(
      <QueryClientProvider client={queryClient}>
        <SubsiteOperatingCredit
          site={site}
          kind={kind}
          platformFundingEnabled
        />
      </QueryClientProvider>
    )

    const title =
      kind === 'bonus' ? 'Create bonus codes' : 'Create redemption codes'
    expect(get).toHaveBeenCalledWith(
      '/api/subsites/7/owner/redeem-codes',
      expect.objectContaining({ params: expect.objectContaining({ kind }) })
    )
    let fields = within(document.body)
    if (kind === 'standard') {
      await user.click(screen.getAllByRole('button', { name: title })[0])
      fields = within(await screen.findByRole('dialog', { name: title }))
      await user.click(fields.getByRole('combobox', { name: 'Source' }))
      await user.click(
        await screen.findByRole('option', { name: 'Platform balance' })
      )
    } else {
      expect(fields.queryByRole('combobox', { name: 'Source' })).toBeNull()
    }
    await user.type(fields.getByRole('spinbutton', { name: /^Amount/ }), '2')
    const count = fields.getByRole('spinbutton', { name: 'Count' })
    await user.clear(count)
    await user.type(count, '2')
    await user.type(fields.getByRole('textbox', { name: 'Remark' }), 'December')

    for (let attempt = 1; attempt <= 2; attempt++) {
      await user.click(screen.getByRole('button', { name: 'Generate' }))
      const dialog = await screen.findByRole('dialog', {
        name: title,
        description:
          kind === 'bonus'
            ? /^Issue 2 bonus codes worth .+ each \(.+ total\)\.$/
            : /^Create 2 codes of .+ each using Platform balance\.$/,
      })
      await user.type(
        await within(dialog).findByLabelText(
          'Authenticator code or backup code'
        ),
        '123456'
      )
      await user.click(within(dialog).getByRole('button', { name: 'Verify' }))
      await waitFor(() => expect(bodies).toHaveLength(attempt))
      if (attempt === 1) {
        await waitFor(() =>
          expect(screen.getByRole('button', { name: 'Generate' })).toBeEnabled()
        )
      }
    }

    expect(bodies[0]).toBe(bodies[1])
    const payload = JSON.parse(bodies[1])
    expect(payload).toMatchObject({
      count: 2,
      ...(kind === 'bonus' ? { kind } : { source: 'platform' }),
      remark: 'December',
      reference: expect.any(String),
    })
    expect(payload).not.toHaveProperty(kind === 'bonus' ? 'source' : 'kind')
    await user.click(
      await screen.findByRole('button', { name: 'Copy all redemption codes' })
    )
    await expect(navigator.clipboard.readText()).resolves.toBe('code-a\ncode-b')
    if (kind === 'standard') {
      const done = screen.getByRole('button', { name: 'Done' })
      await waitFor(() => expect(done).toBeEnabled())
      await user.click(done)
      await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
      expect(screen.getAllByRole('button', { name: title })[0]).toBeVisible()
    }
  }
)
