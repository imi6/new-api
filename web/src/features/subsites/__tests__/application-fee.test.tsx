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
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { ApplicationFeePolicy } from '../components/application-fee'

const feePath = '/api/admin/subsites/application-fee'
const feeLabel = (unit = 'USD') => `Subsite application fee (${unit})`
const thresholdLabel = (unit = 'USD') =>
  `Recharge threshold for a free application (${unit})`
const walletNotice =
  'You can save these settings. Paid applications will resume when the main site wallet can process payments.'
const freeApplicationsNotice =
  'Users who meet the free application threshold can still apply.'
const automaticApprovalLabel = 'Automatically approve subsite applications'

function renderPolicy(
  minimumPaidQuota: number,
  fundingEnabled?: boolean,
  defaultMixedRebates?: boolean
) {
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
              default_mixed_rebates: defaultMixedRebates,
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
  useSystemConfigStore
    .getState()
    .setConfig({ currency: DEFAULT_CURRENCY_CONFIG })
})

it.each([
  {
    mode: 'USD',
    unit: 'USD',
    rate: 1,
    enteredFee: '188',
    storedThreshold: 188,
    displayedThreshold: 0.000376,
  },
  {
    mode: 'CNY',
    unit: 'CNY',
    rate: 7,
    enteredFee: '1316',
    storedThreshold: 9007199254740989,
    displayedThreshold: 126100789566.37386,
  },
  {
    mode: 'TOKENS',
    unit: 'Tokens',
    rate: 1,
    enteredFee: '94000000',
    storedThreshold: 188,
    displayedThreshold: 188,
  },
] as const)(
  'saves the fee entered in $unit and preserves the stored threshold when the wallet is unavailable',
  async ({
    mode,
    unit,
    rate,
    enteredFee,
    storedThreshold,
    displayedThreshold,
  }) => {
    vi.stubGlobal('crypto', webcrypto)
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: mode,
        usdExchangeRate: rate,
      },
    })
    const user = userEvent.setup()
    renderPolicy(storedThreshold, false)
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
    expect(
      screen.getByRole('spinbutton', { name: thresholdLabel(unit) })
    ).toHaveValue(displayedThreshold)
    const fee = screen.getByRole('spinbutton', { name: feeLabel(unit) })
    await user.clear(fee)
    await user.type(fee, enteredFee)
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
        `{"application_enabled":true,"automatic_approval":true,"version":0,"enabled":true,"minimum_paid_quota":${storedThreshold},"fee_quota":94000000,"default_mixed_rebates":true}`,
        {
          headers: {
            'Content-Type': 'application/json',
            'X-Security-Proof': 'fee-proof',
          },
        }
      )
    )
  }
)

it('allows administrators to configure approval and combined rebates independently of the application fee', async () => {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  renderPolicy(0, undefined, false)
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        proof_token: 'policy-proof',
        method: 'password',
        scope: 'subsite.application_fee',
        expires_at: Math.floor(Date.now() / 1000) + 300,
      },
    },
  })
  const save = vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: true, data: null },
  })

  const setting = await screen.findByRole('switch', {
    name: 'Enable combined rebates and commission for new subsites',
  })
  expect(setting).not.toBeChecked()
  await user.click(setting)
  expect(setting).toBeChecked()
  const automaticApproval = screen.getByRole('switch', {
    name: automaticApprovalLabel,
  })
  expect(automaticApproval).toBeChecked()
  await user.click(automaticApproval)
  expect(automaticApproval).not.toBeChecked()
  await user.click(screen.getByRole('button', { name: 'Save changes' }))
  await user.type(
    await screen.findByLabelText('Password', { selector: 'input' }),
    'test-password'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      feePath,
      '{"application_enabled":true,"automatic_approval":false,"version":0,"enabled":false,"minimum_paid_quota":0,"fee_quota":0,"default_mixed_rebates":true}',
      {
        headers: {
          'Content-Type': 'application/json',
          'X-Security-Proof': 'policy-proof',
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
  const fee = screen.getByRole('spinbutton', { name: feeLabel() })
  await user.clear(fee)
  await user.type(fee, '0.001')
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
      name: feeLabel(),
      description:
        /Enter an application fee or a free application threshold greater than zero/,
    })
  ).toBeInvalid()
  expect(get).toHaveBeenCalledTimes(1)
})

it.each(['0.0000001', '999999999999', '-1'])(
  'rejects an unsupported fee amount of %s before starting verification',
  async (amount) => {
    const user = userEvent.setup()
    const get = renderPolicy(0)
    await user.click(
      await screen.findByRole('switch', { name: 'Charge an application fee' })
    )
    const fee = screen.getByRole('spinbutton', { name: feeLabel() })
    await user.clear(fee)
    await user.type(fee, amount)
    await user.click(screen.getByRole('button', { name: 'Save changes' }))

    expect(
      await screen.findByRole('spinbutton', {
        name: feeLabel(),
        description: /Invalid amount/,
      })
    ).toBeInvalid()
    expect(get).toHaveBeenCalledTimes(1)
  }
)
