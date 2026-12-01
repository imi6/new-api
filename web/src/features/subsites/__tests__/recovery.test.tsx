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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SubsiteRecoveryPanel } from '../components/recovery'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('confirms that the recovery email was sent after verification', async () => {
  vi.stubGlobal('crypto', webcrypto)
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        scope: 'subsite.action',
        methods: [{ method: '2fa', available: true }],
        oauth_providers: [],
        password_encryption_enabled: false,
      },
    },
  })
  vi.spyOn(api, 'post').mockImplementation(async (url) => {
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
    expect(url).toBe('/api/admin/subsites/9/users/17/recovery')
    return { data: { success: true, data: { expires_at: 1800000000 } } }
  })

  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteRecoveryPanel siteId={9} />
    </QueryClientProvider>
  )

  await user.type(screen.getByRole('spinbutton', { name: 'User ID' }), '17')
  await user.type(
    screen.getByRole('textbox', { name: 'Identity verification reference' }),
    'ticket-42'
  )
  await user.click(screen.getByRole('button', { name: 'Send recovery email' }))
  const dialog = await screen.findByRole('dialog')
  await user.type(
    await within(dialog).findByLabelText('Authenticator code or backup code'),
    '123456'
  )
  await user.click(within(dialog).getByRole('button', { name: 'Verify' }))

  expect(await screen.findByText(/^Recovery email sent\./)).toHaveAttribute(
    'role',
    'status'
  )
  expect(screen.queryByRole('button', { name: /copy/i })).toBeNull()
})
