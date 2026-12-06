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

import type { SubsiteSecurity } from '../api'
import { SubsiteSecurityPanel } from '../components/subsite-security'

const config: SubsiteSecurity = {
  turnstile_mode: 'off',
  turnstile_site_key: '',
  turnstile_secret_configured: false,
  github_mode: 'off',
  mail_mode: 'inherit',
  mail_host: '',
  mail_port: 587,
  mail_address: '',
  mail_account: '',
  mail_password_configured: false,
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it.each([false, true])('shows the security settings with admin view %s', async (admin) => {
  const request = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: config },
  })

  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteSecurityPanel siteId={7} readOnly={false} admin={admin} />
    </QueryClientProvider>
  )

  const captcha = await screen.findByRole('region', {
    name: 'Human verification settings',
  })
  const signIn = screen.getByRole('region', {
    name: 'Third-party sign-in settings',
  })
  const smtp = screen.getByRole('region', { name: 'Custom SMTP' })

  expect(
    within(captcha).getByRole('combobox', { name: 'Human verification' })
  ).toHaveTextContent('Disabled')
  expect(
    within(signIn).getByRole('combobox', { name: 'GitHub OAuth' })
  ).toHaveTextContent('Disabled')
  expect(
    within(smtp).getByRole('combobox', { name: 'SMTP' })
  ).toHaveTextContent('Inherit platform settings')
  if (admin) {
    expect(request).toHaveBeenCalledWith('/api/admin/subsites/7/security', expect.anything())
    expect(within(smtp).getByRole('combobox', { name: 'SMTP' })).toBeDisabled()
    expect(screen.queryByRole('button', { name: 'Send test email' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Save changes' })).toBeNull()
  } else {
    expect(request).toHaveBeenCalledWith('/api/subsites/7/owner/security', expect.anything())
    expect(within(smtp).getByRole('button', { name: 'Send test email' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  }
})

it('shows the failure reason in the SMTP section after a rejected test email', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const message =
    'SMTP authentication failed. Check the account and password or API token.'
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          ...config,
          mail_mode: 'custom',
          mail_host: 'smtp.example.com',
          mail_port: 465,
          mail_address: 'sender@example.com',
          mail_account: 'sender',
          mail_password_configured: true,
        },
      },
    })
    .mockResolvedValueOnce({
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
  vi.spyOn(api, 'post')
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          proof_token: 'mail-test-proof',
          method: 'password',
          scope: 'subsite.action',
          expires_at: Math.floor(Date.now() / 1000) + 300,
        },
      },
    })
    .mockRejectedValueOnce({
      response: {
        status: 422,
        data: { success: false, message_key: message },
      },
    })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SubsiteSecurityPanel siteId={7} readOnly={false} />
    </QueryClientProvider>
  )

  const smtp = await screen.findByRole('region', { name: 'Custom SMTP' })
  await user.click(within(smtp).getByRole('button', { name: 'Send test email' }))
  await user.type(
    await screen.findByLabelText('Password', { selector: 'input' }),
    'example-password'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))

  expect(await within(smtp).findByRole('alert')).toHaveTextContent(message)
})
