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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import type { Subsite, SubsiteDomain } from '../api'
import { SubsiteDomains } from '../components/domains'

const site: Subsite = {
  id: 7,
  owner_id: 11,
  slug: 'example',
  status: 'pending',
  name: 'Example',
  tagline: '',
  contact: '',
  logo_url: '',
  footer: '',
  show_main_announcements: true,
  settlement_days: 7,
  commission_bps: 0,
  max_markup: 3,
  withdrawals_enabled: false,
  mixed_rebates: false,
  takeover_enabled: false,
  daily_operating_limit_units: 0,
  max_redeem_quota: 0,
}

const domain: SubsiteDomain = {
  id: 3,
  host: 'portal.example.com',
  status: 'pending',
  txt_name: '_newapi-subsite.portal.example.com',
  txt_value: 'newapi-test-proof',
  verified_at: 0,
  cname_ready_at: 0,
  https_ready_at: 0,
  platform: false,
}

function renderDomains(cnameTarget = '', entry = domain) {
  const client = new QueryClient()
  return render(
    <QueryClientProvider client={client}>
      <SubsiteDomains site={site} domains={[entry]} cnameTarget={cnameTarget} />
    </QueryClientProvider>
  )
}

it('shows both copyable DNS records before verification', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post')
  renderDomains('edge.example.net')

  expect(screen.getByText('DNS configuration')).toBeVisible()
  expect(
    screen.getByText('In Cloudflare, set the CNAME record to DNS only.')
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Copy TXT record name' }))
  await expect(navigator.clipboard.readText()).resolves.toBe(domain.txt_name)
  await user.click(
    screen.getByRole('button', { name: 'Copy TXT record value' })
  )
  await expect(navigator.clipboard.readText()).resolves.toBe(domain.txt_value)
  await user.click(
    screen.getByRole('button', { name: 'Copy CNAME record name' })
  )
  await expect(navigator.clipboard.readText()).resolves.toBe(domain.host)
  await user.click(screen.getByRole('button', { name: 'Copy CNAME target' }))
  await expect(navigator.clipboard.readText()).resolves.toBe('edge.example.net')
  expect(post).not.toHaveBeenCalled()
})

it.each(['', domain.host])(
  'keeps the TXT record when CNAME target %j is unusable',
  (target) => {
    renderDomains(target)

    expect(
      screen.getByRole('button', { name: 'Copy TXT record name' })
    ).toBeVisible()
    expect(
      screen.getByText(
        'The platform has not configured a CNAME target. Contact the site administrator.'
      )
    ).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Copy CNAME target' })
    ).not.toBeInTheDocument()
  }
)

it('shows the latest routing result independently of the HTTPS status', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        txt_verified: true,
        cname_ready: true,
        https_ready: true,
        routing_ready: false,
        cname_target: 'edge.example.net',
      },
    },
  })
  renderDomains('edge.example.net', {
    ...domain,
    verified_at: 1,
    cname_ready_at: 1,
    https_ready_at: 1,
  })

  expect(screen.getByText('Domain routing · Not checked')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Verify DNS' }))
  expect(await screen.findByText('Domain routing · Pending')).toBeVisible()
  expect(screen.getByText('HTTPS · Verified')).toBeVisible()
})
