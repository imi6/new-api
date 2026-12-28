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
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY, type StatusData } from '@/lib/status-query'

import { submitPartnerSite } from '../api'
import { PartnerForm } from '../components/partner-form'

vi.mock('../api', () => ({ submitPartnerSite: vi.fn() }))

const scripts = {
  tencent: 'https://turing.captcha.qcloud.com/TJCaptcha.js',
  aliyun:
    'https://o.alicdn.com/captcha-frontend/aliyunCaptcha/AliyunCaptcha.js',
}

afterEach(() => {
  vi.clearAllMocks()
  delete window.TencentCaptcha
  delete window.initAliyunCaptcha
  delete window.AliyunCaptchaConfig
  for (const src of Object.values(scripts)) {
    document.querySelector(`script[src="${src}"]`)?.remove()
  }
})

it('submits a valid quote after confirming when human verification is disabled', async () => {
  vi.mocked(submitPartnerSite).mockResolvedValue({ id: 1 })
  const user = userEvent.setup()
  const queryClient = new QueryClient()
  queryClient.setQueryData<StatusData>(STATUS_QUERY_KEY, {
    turnstile_check: false,
  })
  const view = render(
    <QueryClientProvider client={queryClient}>
      <PartnerForm maxOffers={3} signedIn />
    </QueryClientProvider>
  )
  try {
    await user.type(screen.getByLabelText('Site name *'), 'Example site')
    await user.type(screen.getByLabelText('Contact *'), 'example-contact')
    await user.type(screen.getByLabelText('Group name *'), 'Main group')
    const platform = screen.getByRole('combobox', { name: 'Platform' })
    await user.click(platform)
    await user.click(await screen.findByRole('option', { name: 'OpenAI' }))

    await user.click(screen.getByRole('button', { name: 'Submit' }))
    const confirmation = await screen.findByRole('alertdialog')
    await user.click(
      within(confirmation).getByRole('button', { name: 'Submit' })
    )

    await waitFor(() =>
      expect(submitPartnerSite).toHaveBeenCalledWith(
        {
          site_name: 'Example site',
          site_url: '',
          contact_type: 'wechat',
          contact: 'example-contact',
          remark: '',
          offers: [
            {
              group_name: 'Main group',
              channel_type: expect.any(Number),
              ratio: 1,
              models: [],
              description: '',
            },
          ],
        },
        ''
      )
    )
  } finally {
    view.unmount()
    queryClient.clear()
  }
})

it.each(['tencent', 'aliyun'] as const)(
  'submits the quote after completing the %s challenge',
  async (provider) => {
    vi.mocked(submitPartnerSite).mockResolvedValue({ id: 2 })
    const user = userEvent.setup()
    let receivedSiteKey = ''
    window.TencentCaptcha = class {
      constructor(
        appId: string,
        private readonly onVerify: (result: {
          ret: number
          ticket?: string
          randstr?: string
        }) => void
      ) {
        receivedSiteKey = appId
      }

      show() {
        this.onVerify({ ret: 0, ticket: 'ticket', randstr: 'seed' })
      }
    }
    window.initAliyunCaptcha = (options) => {
      receivedSiteKey = options.SceneId
      const button = document.querySelector(options.button)
      const verify = () => options.captchaVerifyCallback('cloud-proof')
      button?.addEventListener('click', verify)
      options.getInstance({
        destroy: () => button?.removeEventListener('click', verify),
      })
    }
    const queryClient = new QueryClient()
    queryClient.setQueryData<StatusData>(STATUS_QUERY_KEY, {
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
      await user.type(screen.getByLabelText('Site name *'), 'Example site')
      await user.type(screen.getByLabelText('Contact *'), 'example-contact')
      await user.type(screen.getByLabelText('Group name *'), 'Main group')
      const platform = screen.getByRole('combobox', { name: 'Platform' })
      await user.click(platform)
      await user.click(await screen.findByRole('option', { name: 'OpenAI' }))
      const submit = screen.getByRole('button', { name: 'Submit' })
      expect(submit).toBeDisabled()
      const script = document.querySelector(`script[src="${scripts[provider]}"]`)
      expect(script).toBeInTheDocument()
      if (script) fireEvent.load(script)
      const challenge = screen.getByRole('button', { name: 'Human verification' })
      await waitFor(() => expect(challenge).toBeEnabled())
      await user.click(challenge)
      expect(submit).toBeEnabled()
      expect(receivedSiteKey).toBe('public-id')
      await user.click(submit)
      const confirmation = await screen.findByRole('alertdialog')
      await user.click(
        within(confirmation).getByRole('button', { name: 'Submit' })
      )
      await waitFor(() =>
        expect(submitPartnerSite).toHaveBeenCalledWith(
          {
            site_name: 'Example site',
            site_url: '',
            contact_type: 'wechat',
            contact: 'example-contact',
            remark: '',
            offers: [
              {
                group_name: 'Main group',
                channel_type: expect.any(Number),
                ratio: 1,
                models: [],
                description: '',
              },
            ],
          },
          provider === 'tencent'
            ? '{"ticket":"ticket","randstr":"seed"}'
            : 'cloud-proof'
        )
      )
    } finally {
      view.unmount()
      queryClient.clear()
    }
  }
)
