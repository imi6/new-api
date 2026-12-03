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
  RouterContextProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import {
  domainActivationPollInterval,
  type Subsite,
  type SubsiteDomain,
} from '../api'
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

function renderDomains(
  cnameTarget = '',
  entry = domain,
  cnameClaimEnabled = false
) {
  const client = new QueryClient()
  const root = createRootRoute()
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({ getParentRoute: () => root, path: '/support-tickets' }),
    ]),
    history: createMemoryHistory(),
  })
  const component = (current: SubsiteDomain) => (
    <QueryClientProvider client={client}>
      <RouterContextProvider router={router}>
        <SubsiteDomains
          site={site}
          domains={[current]}
          cnameTarget={cnameTarget}
          cnameClaimEnabled={cnameClaimEnabled}
        />
      </RouterContextProvider>
    </QueryClientProvider>
  )
  const view = render(component(entry))
  return {
    updateDomain: (updated: SubsiteDomain) => view.rerender(component(updated)),
  }
}

it('shows the empty list and leaves the setup wizard when the last domain is retired', async () => {
  const user = userEvent.setup()
  const { updateDomain } = renderDomains('edge.example.net')
  await user.click(screen.getByRole('button', { name: 'Continue setup' }))
  expect(screen.getByRole('button', { name: 'Verify DNS' })).toBeVisible()

  updateDomain({ ...domain, status: 'retired', retired_host: domain.host })

  expect(
    within(screen.getByRole('table')).getByText('No domains configured')
  ).toBeVisible()
  expect(screen.queryByText(domain.host)).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Verify DNS' })
  ).not.toBeInTheDocument()
  expect(screen.getByRole('textbox', { name: 'Custom domain' })).toBeVisible()
})

it('offers a domain-specific CNAME with TXT available as an alternative', async () => {
  const user = userEvent.setup()
  renderDomains('edge.example.net', domain, true)

  await user.click(screen.getByRole('button', { name: 'Continue setup' }))
  await user.click(screen.getByRole('button', { name: 'Copy CNAME target' }))
  await expect(navigator.clipboard.readText()).resolves.toBe(
    'newapi-test-proof.edge.example.net'
  )
  expect(
    screen.queryByRole('button', { name: 'Copy TXT record name' })
  ).not.toBeInTheDocument()
  const method = screen.getByRole('combobox', { name: 'DNS setup method' })
  expect(within(method).getAllByRole('option')).toHaveLength(2)
  expect(
    within(method).getByRole('option', { name: 'Dedicated CNAME' })
  ).toBeVisible()
  expect(
    within(method).getByRole('option', { name: 'TXT + CNAME' })
  ).toBeVisible()
  await user.selectOptions(method, 'shared')
  expect(
    screen.getByRole('button', { name: 'Copy TXT record name' })
  ).toBeVisible()
  expect(screen.getByText('edge.example.net')).toBeVisible()
})

it('prefills the editable subdomain without submitting it', async () => {
  const post = vi.spyOn(api, 'post')
  const user = userEvent.setup()
  renderDomains('edge.example.net', {
    ...domain,
    host: 'example.co.uk',
    dns_zone_hint: 'example.co.uk',
  })
  await user.click(screen.getByRole('button', { name: 'Continue setup' }))
  expect(screen.queryByRole('combobox', { name: 'DNS setup method' })).toBeNull()
  expect(
    screen.getByRole('button', { name: 'Copy CNAME target' })
  ).toBeVisible()
  expect(
    screen.getByText(/If your provider cannot publish a CNAME at the root/)
  ).toBeVisible()
  await user.click(
    screen.getByRole('button', { name: 'Use api.example.co.uk' })
  )
  const input = screen.getByRole('textbox', { name: 'Custom domain' })
  expect(input).toHaveValue('api.example.co.uk')
  expect(input).toHaveFocus()
  expect(post).not.toHaveBeenCalled()
})

it('shows both copyable DNS records before verification', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post')
  renderDomains('edge.example.net')

  await user.click(screen.getByRole('button', { name: 'Continue setup' }))
  expect(screen.getByText(/Cloudflare: open your domain/)).toBeVisible()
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

it('refreshes more frequently while a pending domain is in its activation retry window', async () => {
  const user = userEvent.setup()
  const until = Math.floor(Date.now() / 1000) + 60
  const queued = {
    ...domain,
    verified_at: 1,
    cname_ready_at: 1,
    activation_retry_until: until,
  }
  const detail = {
    site,
    groups: [],
    domains: [queued],
    platform_funding_enabled: true,
  }
  expect(domainActivationPollInterval(detail)).toBe(15_000)
  expect(
    domainActivationPollInterval({
      ...detail,
      domains: [{ ...queued, status: 'active' }],
    })
  ).toBe(false)
  expect(
    domainActivationPollInterval({
      ...detail,
      domains: [{ ...queued, activation_retry_until: until - 61 }],
    })
  ).toBe(false)
  renderDomains('edge.example.net', queued)
  await user.click(screen.getByRole('button', { name: 'Continue setup' }))
  expect(screen.getByRole('alert')).toHaveTextContent(
    'New custom domains go live on active or pending subsites'
  )
})

it('keeps refreshing while an eligible domain awaits its background check', () => {
  const detail = {
    site,
    groups: [],
    domains: [{ ...domain, status: 'active', activation_recheck_pending: true }],
    platform_funding_enabled: true,
  }
  expect(domainActivationPollInterval(detail)).toBe(60_000)
  expect(
    domainActivationPollInterval({
      ...detail,
      site: { ...site, status: 'active' },
      domains: [{ ...domain, activation_recheck_pending: true }],
    })
  ).toBe(60_000)
  expect(
    domainActivationPollInterval({
      ...detail,
      site: { ...site, status: 'active' },
      domains: [{ ...domain, status: 'active' }],
    })
  ).toBe(false)
})

it.each(['', domain.host, '192.0.2.12', '2001:db8::12'])(
  'keeps the TXT record when CNAME target %j is unusable',
  async (target) => {
    const user = userEvent.setup()
    renderDomains(target)
    await user.click(screen.getByRole('button', { name: 'Continue setup' }))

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
        activation_retry_until: Math.floor(Date.now() / 1000) + 60,
        cname_target: 'edge.example.net',
      },
    },
  })
  const { updateDomain } = renderDomains('edge.example.net', {
    ...domain,
    verified_at: 1,
    cname_ready_at: 1,
    https_ready_at: 1,
    activation_retry_until: Math.floor(Date.now() / 1000) + 60,
  })

  await user.click(screen.getByRole('button', { name: 'Continue setup' }))
  const routing = within(screen.getByText('Domain routing').closest('li')!)
  expect(routing.getByText('Not checked')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Verify HTTPS' }))
  expect(await routing.findByText('Pending')).toBeVisible()
  const https = screen
    .getAllByRole('listitem')
    .find((item) => within(item).queryByText('HTTPS'))
  expect(within(https!).getByText('Verified')).toBeVisible()
  expect(screen.getByRole('alert')).toHaveTextContent(
    'The certificate is valid. Check that the proxy preserves the domain and forwards requests to NewAPI.'
  )
  const link = screen.getByRole<HTMLAnchorElement>('link', {
    name: 'Contact platform support',
  })
  const report = new URL(link.href)
  expect(report.pathname).toBe('/support-tickets')
  expect(JSON.parse(report.searchParams.get('domain') ?? 'null')).toEqual({
    host: domain.host,
    siteId: site.id,
    checks: ['Domain routing'],
  })
  updateDomain(domain)
  expect(screen.getByRole('button', { name: 'Verify DNS' })).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Verify HTTPS' })).toBeNull()
  expect(screen.getByRole('alert')).toHaveTextContent(
    'Check the published DNS records'
  )
  expect(screen.getByRole('alert')).not.toHaveTextContent(
    'New custom domains go live on active or pending subsites'
  )
})

it('automatically checks HTTPS after DNS succeeds and shows all steps complete when the domain goes live', async () => {
  const user = userEvent.setup()
  const post = vi.spyOn(api, 'post')
  const readiness = {
    txt_verified: true,
    cname_ready: true,
    https_ready: false,
    routing_ready: false,
    cname_target: 'edge.example.net',
  }
  post.mockResolvedValueOnce({
    data: { success: true, data: { ...readiness, cname_ready: false } },
  })
  post.mockResolvedValueOnce({ data: { success: true, data: readiness } })
  post.mockResolvedValueOnce({
    data: {
      success: true,
      data: { ...readiness, https_ready: true, routing_ready: true },
    },
  })
  const { updateDomain } = renderDomains('edge.example.net')
  await user.type(
    screen.getByRole('textbox', { name: 'Custom domain' }),
    domain.host
  )
  await user.click(screen.getByRole('button', { name: 'Get DNS records' }))
  expect(post).not.toHaveBeenCalled()

  await user.click(screen.getByRole('button', { name: 'Verify DNS' }))
  const verifyPath = '/api/subsites/7/owner/domains/3/verify-dns'
  expect(post).toHaveBeenNthCalledWith(1, verifyPath + '?stage=dns')
  const dnsRouting = await screen.findByText('DNS routing')
  expect(within(dnsRouting.closest('li')!).getByText('Pending')).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Verify HTTPS' })).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Verify DNS' }))
  expect(post).toHaveBeenNthCalledWith(2, verifyPath + '?stage=dns')
  await waitFor(() => expect(post).toHaveBeenNthCalledWith(3, verifyPath))
  updateDomain({
    ...domain,
    verified_at: 1,
    cname_ready_at: 1,
    https_ready_at: 1,
    status: 'active',
  })
  expect(await screen.findByRole('button', { name: 'Done' })).toBeVisible()
  const steps = screen.getByRole('list', { name: 'Bind a domain' })
  expect(within(steps).queryByRole('listitem', { current: 'step' })).toBeNull()
  expect(within(screen.getByRole('table')).getByText('Active')).toBeVisible()
})
