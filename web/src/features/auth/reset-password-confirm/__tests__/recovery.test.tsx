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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ComponentProps } from 'react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ResetPasswordConfirm } from '..'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function renderResetPassword(props: ComponentProps<typeof ResetPasswordConfirm>) {
  const root = createRootRoute({ component: Outlet })
  const reset = createRoute({
    getParentRoute: () => root,
    path: '/reset',
    component: () => <ResetPasswordConfirm {...props} />,
  })
  const router = createRouter({
    routeTree: root.addChildren([reset]),
    history: createMemoryHistory({ initialEntries: ['/reset'] }),
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

it('submits the recovery code without an email and shows the new password', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: 'replacement-password' },
  })
  const user = userEvent.setup()
  renderResetPassword({ recoveryCode: 'recovery-code' })

  await user.click(
    await screen.findByRole('button', {
      name: /confirm reset password|auth\.resetPasswordConfirm\.confirm/i,
    })
  )

  expect(post).toHaveBeenCalledWith(
    '/api/user/reset',
    { recovery_code: 'recovery-code' },
    expect.objectContaining({ skipAuthRefresh: true })
  )
  expect(await screen.findByDisplayValue('replacement-password')).toBeVisible()
  expect(screen.queryByRole('textbox', { name: 'Email' })).toBeNull()
})

it.each(['123456', 'ABCD-EFGH'])(
  'requires and submits the verifier code %s when the reset link asks for two-factor verification',
  async (code) => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: true, data: 'replacement-password' },
    })
    const user = userEvent.setup()
    renderResetPassword({
      email: 'member@example.com',
      token: 'reset-token',
      requiresTwoFactor: true,
    })

    const submit = await screen.findByRole('button', {
      name: /confirm reset password|auth\.resetPasswordConfirm\.confirm/i,
    })
    const input = screen.getByLabelText('Authenticator code or backup code')
    expect(submit).toBeDisabled()

    await user.type(input, code)
    await user.keyboard('{Enter}')

    expect(post).toHaveBeenCalledWith(
      '/api/user/reset',
      {
        email: 'member@example.com',
        token: 'reset-token',
        two_factor_code: code,
      },
      expect.objectContaining({ skipAuthRefresh: true })
    )
    expect(await screen.findByDisplayValue('replacement-password')).toBeVisible()
    expect(screen.queryByLabelText('Authenticator code or backup code')).toBeNull()
  }
)
