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
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'

import { STATUS_QUERY_KEY, type StatusData } from '@/lib/status-query'

import { PartnerForm } from '../components/partner-form'

const scripts = {
  tencent: 'https://turing.captcha.qcloud.com/TJCaptcha.js',
  aliyun:
    'https://o.alicdn.com/captcha-frontend/aliyunCaptcha/AliyunCaptcha.js',
}

afterEach(() => {
  delete window.TencentCaptcha
  delete window.initAliyunCaptcha
  delete window.AliyunCaptchaConfig
  for (const src of Object.values(scripts)) {
    document.querySelector(`script[src="${src}"]`)?.remove()
  }
})

it.each(['tencent', 'aliyun'] as const)(
  'allows submission after completing the subsite %s challenge',
  async (provider) => {
    window.TencentCaptcha = class {
      constructor(
        _appId: string,
        private readonly onVerify: (result: {
          ret: number
          ticket?: string
          randstr?: string
        }) => void
      ) {}

      show() {
        this.onVerify({ ret: 0, ticket: 'ticket', randstr: 'seed' })
      }
    }
    window.initAliyunCaptcha = (options) => {
      const button = document.querySelector(options.button)
      const verify = () => options.captchaVerifyCallback('cloud-proof')
      button?.addEventListener('click', verify)
      options.getInstance({
        destroy: () => button?.removeEventListener('click', verify),
      })
    }
    const queryClient = new QueryClient()
    queryClient.setQueryData<StatusData>(STATUS_QUERY_KEY, {
      subsite_id: 7,
      turnstile_check: true,
      turnstile_site_key: 'public-id',
      captcha_provider: provider,
      captcha_prefix: 'public-prefix',
    })
    const view = render(
      <QueryClientProvider client={queryClient}>
        <PartnerForm maxOffers={3} signedIn />
      </QueryClientProvider>
    )
    try {
      const submit = screen.getByRole('button', { name: 'Submit' })
      expect(submit).toBeDisabled()
      const script = document.querySelector(`script[src="${scripts[provider]}"]`)
      expect(script).toBeInTheDocument()
      if (script) fireEvent.load(script)
      const challenge = screen.getByRole('button', { name: 'Human verification' })
      await waitFor(() => expect(challenge).toBeEnabled())
      await userEvent.setup().click(challenge)
      expect(submit).toBeEnabled()
    } finally {
      view.unmount()
      queryClient.clear()
    }
  }
)
