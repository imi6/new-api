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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { ApplicationFeePolicy } from '../components/application-fee'

const feePath = '/api/admin/subsites/application-fee'
const walletNotice =
  'You can save these settings. Paid applications will resume when the main site wallet can process payments.'
const freeApplicationsNotice =
  'Users who meet the free application threshold can still apply.'

function renderPolicy(minimumPaidQuota: number, fundingEnabled?: boolean) {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
    data: {
      success: true,
      data:
        url === feePath
          ? {
              application_enabled: true,
              enabled: false,
              minimum_paid_quota: minimumPaidQuota,
              fee_quota: 0,
              version: 0,
              platform_funding_enabled: fundingEnabled,
            }
          : {
              scope: 'subsite.application_fee',
              methods: [{ method: 'password', available: true }],
              oauth_providers: [],
              password_encryption_enabled: false,
            },
    },
  }))
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <ApplicationFeePolicy />
    </QueryClientProvider>
  )
  return get
}

afterEach(() => {
  vi.unstubAllGlobals()
})

it('can save a fee while the wallet is unavailable and shows the free application option', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  renderPolicy(1000, false)
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        proof_token: 'fee-proof',
        method: 'password',
        scope: 'subsite.application_fee',
        expires_at: Math.floor(Date.now() / 1000) + 300,
      },
    },
  })
  const save = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: null },
  })

  await user.click(
    await screen.findByRole('switch', { name: 'Charge an application fee' })
  )
  const fee = screen.getByRole('spinbutton', {
    name: 'Application fee (quota units)',
  })
  await user.clear(fee)
  await user.type(fee, '500')
  expect(screen.getByRole('alert')).toHaveTextContent(walletNotice)
  expect(screen.getByRole('alert')).toHaveTextContent(freeApplicationsNotice)

  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await user.type(
    await screen.findByLabelText('Password', { selector: 'input' }),
    'test-password'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      feePath,
      '{"application_enabled":true,"version":0,"enabled":true,"minimum_paid_quota":1000,"fee_quota":500}',
      {
        headers: {
          'Content-Type': 'application/json',
          'X-Security-Proof': 'fee-proof',
        },
      }
    )
  )
})

it('explains the payment pause without offering a free application when the threshold is zero', async () => {
  const user = userEvent.setup()
  renderPolicy(0, false)
  await user.click(
    await screen.findByRole('switch', { name: 'Charge an application fee' })
  )
  const fee = screen.getByRole('spinbutton', {
    name: 'Application fee (quota units)',
  })
  await user.clear(fee)
  await user.type(fee, '500')
  expect(screen.getByRole('alert')).toHaveTextContent(walletNotice)
  expect(screen.queryByText(freeApplicationsNotice)).not.toBeInTheDocument()
})

it('rejects two zero amounts before starting verification', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  const get = renderPolicy(0, false)
  await user.click(
    await screen.findByRole('switch', { name: 'Charge an application fee' })
  )
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  expect(
    await screen.findByRole('spinbutton', {
      name: 'Application fee (quota units)',
      description:
        /Enter an application fee or a free application threshold greater than zero/,
    })
  ).toBeInvalid()
  expect(get).toHaveBeenCalledTimes(1)
})
