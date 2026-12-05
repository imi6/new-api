import { webcrypto } from 'node:crypto'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { AdminSiteDetail } from '../components/admin-site-detail'

afterEach(() => {
  vi.unstubAllGlobals()
})

async function renderSitePolicy() {
  vi.stubGlobal('crypto', webcrypto)
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const site = {
    id: 7,
    name: 'Example',
    status: 'active',
    settlement_days: 7,
    commission_bps: 10000,
    withdrawals_enabled: true,
    invoice_enabled: false,
    mixed_rebates: false,
    daily_operating_limit_units: 0,
    max_redeem_quota: 0,
  }
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/admin/subsites/7') {
      return { data: { success: true, data: { site } } }
    }
    if (url === '/api/verify/methods') {
      return {
        data: {
          success: true,
          data: {
            scope: 'subsite.action',
            methods: [{ method: 'password', available: true }],
            oauth_providers: [],
            password_encryption_enabled: false,
          },
        },
      }
    }
    throw new Error('Section data unavailable')
  })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        proof_token: 'invoice-proof',
        method: 'password',
        scope: 'subsite.action',
        expires_at: Math.floor(Date.now() / 1000) + 300,
      },
    },
  })
  const save = vi
    .spyOn(api, 'patch')
    .mockResolvedValue({ data: { success: true } })
  render(
    <QueryClientProvider client={client}>
      <AdminSiteDetail id={7} onRemoved={vi.fn()} />
    </QueryClientProvider>
  )
  const invoice = await screen.findByRole('switch', {
    name: 'Allow invoice applications',
  })
  const form = invoice.closest('form')
  if (!form) throw new Error('Missing policy form')
  return { client, form, invoice, save, user }
}

it('saves the invoice switch independently of commission withdrawals', async () => {
  const { client, form, invoice, save, user } = await renderSitePolicy()
  expect(invoice).not.toBeChecked()
  await user.click(invoice)
  expect(
    within(form).getByRole('switch', { name: 'Allow commission withdrawals' })
  ).toBeChecked()
  await user.click(within(form).getByRole('button', { name: 'Save changes' }))
  await user.type(
    await screen.findByLabelText('Password', { selector: 'input' }),
    'test-password'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() => expect(save).toHaveBeenCalledOnce())
  const [url, body, options] = save.mock.calls[0]
  expect(url).toBe('/api/admin/subsites/7')
  expect(JSON.parse(String(body))).toMatchObject({
    invoice_enabled: true,
    withdrawals_enabled: true,
    commission_bps: 10000,
  })
  expect(options?.headers?.['X-Security-Proof']).toBe('invoice-proof')
  client.clear()
})

it('displays the stored commission as a percentage and submits changes as basis points', async () => {
  const { client, form, save, user } = await renderSitePolicy()
  const commission = within(form).getByRole('spinbutton', {
    name: 'Commission rate (%)',
  })
  expect(commission).toHaveValue(100)
  await user.clear(commission)
  await user.type(commission, '96.03')
  await user.click(within(form).getByRole('button', { name: 'Save changes' }))
  await user.type(
    await screen.findByLabelText('Password', { selector: 'input' }),
    'test-password'
  )
  await user.click(screen.getByRole('button', { name: 'Verify' }))
  await waitFor(() => expect(save).toHaveBeenCalledOnce())

  const body = JSON.parse(String(save.mock.calls[0][1]))
  expect(body).toMatchObject({ commission_bps: 9603 })
  expect(body).not.toHaveProperty('commission_percent')
  expect(commission).toHaveValue(96.03)
  client.clear()
})
