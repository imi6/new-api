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
import { render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { SubsiteSecurity } from '../api'
import { SubsiteSecurityPanel } from '../components/subsite-security'

it.each([false, true])('shows the security settings with admin view %s', async (admin) => {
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
