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
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ResetPasswordConfirm } from '..'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('submits the recovery code without an email and shows the new password', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: 'replacement-password' },
  })
  const root = createRootRoute({ component: Outlet })
  const reset = createRoute({
    getParentRoute: () => root,
    path: '/reset',
    component: () => <ResetPasswordConfirm recoveryCode='recovery-code' />,
  })
  const router = createRouter({
    routeTree: root.addChildren([reset]),
    history: createMemoryHistory({ initialEntries: ['/reset'] }),
  })
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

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
