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
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY, type StatusData } from '@/lib/status-query'

import { AuthCaptcha } from '../auth-captcha'

afterEach(() => {
  cleanup()
  delete window.TencentCaptcha
})

it('submits both Tencent challenge fields after a successful verification', async () => {
  const verification = vi.fn()
  const destroy = vi.fn()
  window.TencentCaptcha = class {
    readonly show: () => void
    readonly destroy = destroy

    constructor(
      _appId: string,
      done: (result: { ret: number; ticket?: string; randstr?: string }) => void
    ) {
      this.show = () =>
        done({ ret: 0, ticket: 'captcha-ticket', randstr: 'widget-seed' })
    }
  }
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: Infinity } },
  })
  client.setQueryData<StatusData>(STATUS_QUERY_KEY, {
    captcha_provider: 'tencent',
  })
  const view = render(
    <QueryClientProvider client={client}>
      <AuthCaptcha siteKey='12345' onVerify={verification} />
    </QueryClientProvider>
  )
  const script = document.querySelector(
    'script[src="https://turing.captcha.qcloud.com/TJCaptcha.js"]'
  )
  expect(script).toBeTruthy()
  script?.dispatchEvent(new Event('load'))
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole('button', { name: 'Human verification' })
  )
  expect(verification).toHaveBeenCalledWith(
    '{"ticket":"captcha-ticket","randstr":"widget-seed"}'
  )
  expect(screen.getByRole('button', { name: 'Verified' })).toBeDisabled()
  view.unmount()
  expect(destroy).toHaveBeenCalled()
  script?.remove()
})
