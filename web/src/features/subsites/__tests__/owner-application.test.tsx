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
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import type { SubsiteApplication, SubsiteApplicationOffer } from '../api'
import { MySubsite } from '../owner-page'
import { SubsiteSetupGuide } from '../setup-guide'

const applicationPath = '/api/user/self/subsite-application'
const offerPath = `${applicationPath}/fee`
const thresholdLabel = 'Free application by recharge'
const feeLabel = 'Paid application from balance'
const userId = 29
const submittedAt = 1_800_000_000
const pendingApplication: SubsiteApplication = {
  id: 5,
  name: 'Example subsite',
  slug: 'example',
  contact: '',
  status: 'pending',
  review_note: '',
  created_at: submittedAt,
}

const paidOffer: SubsiteApplicationOffer = {
  application_enabled: true,
  enabled: true,
  minimum_paid_quota: 300_000_000,
  verified_paid_quota: 0,
  fee_quota: 94_000_000,
  charge_quota: 94_000_000,
  can_apply: true,
  version: 1,
}

function renderApplication(
  offer: SubsiteApplicationOffer,
  options: {
    application?: SubsiteApplication
    balanceQuota?: number
    ownsSite?: boolean
  } = {}
) {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
  useAuthStore
    .getState()
    .auth.setUser({ id: userId, username: 'tester', role: 1 })
  const get = vi.spyOn(api, 'get').mockImplementation(async (path) => {
    let data: unknown
    switch (path) {
      case '/api/subsites/owner':
        data = {
          site: options.ownsSite
            ? { id: 7, name: 'Example subsite', status: 'pending' }
            : null,
        }
        break
      case '/api/subsites/7/owner/overview':
        data = null
        break
      case applicationPath:
        data = options.application ?? null
        break
      case offerPath:
        data = offer
        break
      case '/api/user/self':
        data = { id: userId, quota: options.balanceQuota ?? 100_000_000 }
        break
      case '/api/user/self/subsite-notices':
        data = { items: [], total: 0 }
        break
      default:
        throw new Error(`Unexpected request: ${path}`)
    }
    return { data: { success: true, data } }
  })

  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const root = createRootRoute()
  const routeTree = root.addChildren([
    createRoute({
      getParentRoute: () => root,
      path: '/my-subsite',
      component: MySubsite,
    }),
    createRoute({
      getParentRoute: () => root,
      path: '/my-subsite/guide',
      component: SubsiteSetupGuide,
    }),
    createRoute({ getParentRoute: () => root, path: '/wallet' }),
  ])
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/my-subsite'] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return get
}

afterEach(() => {
  useAuthStore.getState().auth.setUser(null)
})

it('opens a separate setup guide from My subsite and returns to the application', async () => {
  const user = userEvent.setup()
  renderApplication(paidOffer)

  await user.click(
    await screen.findByRole('link', { name: 'Subsite setup guide' })
  )
  expect(
    await screen.findByRole('heading', { name: 'Subsite setup guide' })
  ).toBeVisible()
  expect(screen.getByRole('heading', { name: 'Bind a domain' })).toBeVisible()

  await user.click(screen.getByRole('link', { name: 'Back to My subsite' }))
  expect(
    await screen.findByRole('heading', { name: 'My subsite' })
  ).toBeVisible()
})

it('uses the standard console content width on the My subsite page', async () => {
  renderApplication(paidOffer, { application: pendingApplication })

  const application = await screen.findByText(
    'Subsite application under review'
  )
  expect(application.closest('.max-w-7xl')).toHaveClass('mx-auto', 'w-full')
})

it('lets the owner navigation wrap to its full height without an internal scrollbar', async () => {
  renderApplication(paidOffer, { ownsSite: true })

  const navigation = await screen.findByRole('tablist')
  expect(navigation).toHaveClass(
    'w-full',
    'flex-wrap',
    'group-data-horizontal/tabs:h-auto'
  )
  expect(navigation).not.toHaveClass('overflow-x-auto')
  for (const tab of within(navigation).getAllByRole('tab')) {
    expect(tab).toHaveClass('h-8', 'flex-none')
  }
})

it('uses verified recharge for an older offer and displays the configured fee when it is waived', async () => {
  renderApplication({
    ...paidOffer,
    verified_paid_quota: 350_000_000,
    charge_quota: 0,
  })

  const free = await screen.findByRole('region', { name: thresholdLabel })
  expect(within(free).getByText('Qualifying recharge total')).toBeVisible()
  expect(
    within(free).getByText('Recharge threshold for a free application')
  ).toBeVisible()
  expect(within(free).getByText('$700')).toBeVisible()
  expect(within(free).getByText('$600')).toBeVisible()
  expect(within(free).getByText('Free application available')).toBeVisible()

  const eligibility = screen.getByRole('region', {
    name: 'Application eligibility and fees (either option)',
  })
  const recharge = within(eligibility).getByText('Online recharge total')
  expect(recharge.nextElementSibling).toHaveTextContent('$700')
  expect(
    within(eligibility).queryByText('Redemption code top-up')
  ).not.toBeInTheDocument()

  const paid = within(eligibility).getByRole('region', { name: feeLabel })
  expect(within(paid).getByText('Subsite application fee')).toBeVisible()
  expect(within(paid).getByText('$188')).toBeVisible()
  expect(
    within(paid).queryByText('Qualifying recharge total')
  ).not.toBeInTheDocument()
})

it('applies the waiver when wallet recharges and redeemed credits together meet the threshold', async () => {
  renderApplication({
    ...paidOffer,
    total_paid_quota: 150_000_000,
    redeemed_quota: 200_000_000,
    eligible_recharge_quota: 350_000_000,
    charge_quota: 0,
  })

  const free = await screen.findByRole('region', { name: thresholdLabel })
  expect(within(free).getByText('$700')).toBeVisible()
  expect(within(free).getByText('Free application available')).toBeVisible()
  expect(screen.getByText('Online recharge total')).toBeVisible()
  expect(screen.getByText('$300')).toBeVisible()
  expect(screen.getByText('Redemption code top-up')).toBeVisible()
  expect(screen.getByText('$400')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Submit application' })
  ).toBeVisible()
})

it('shows the recharge and redemption amounts when the application has no fee policy', async () => {
  renderApplication({
    ...paidOffer,
    enabled: false,
    minimum_paid_quota: 0,
    total_paid_quota: 350_000_000,
    redeemed_quota: 5_000_000,
    fee_quota: 0,
    charge_quota: 0,
  })

  expect(await screen.findByText('Online recharge total')).toBeVisible()
  expect(screen.getByText('$700')).toBeVisible()
  expect(screen.getByText('Redemption code top-up')).toBeVisible()
  expect(screen.getByText('$10')).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Submit application' })
  ).toBeVisible()
})

it('shows the payment pause and hides the application form when there is no free threshold', async () => {
  renderApplication({
    ...paidOffer,
    minimum_paid_quota: 0,
    total_paid_quota: 350_000_000,
    redeemed_quota: 5_000_000,
    can_apply: false,
  })

  const paid = await screen.findByRole('region', { name: feeLabel })
  expect(screen.getByText('$700')).toBeVisible()
  expect(screen.getByText('Redemption code top-up')).toBeVisible()
  expect(screen.getByText('$10')).toBeVisible()
  expect(
    within(paid).getByText('Paid applications are temporarily unavailable')
  ).toBeVisible()
  expect(
    screen.queryByRole('region', { name: thresholdLabel })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('textbox', { name: 'Site Name' })
  ).not.toBeInTheDocument()
})

it('asks the user to confirm the quoted deduction before submitting a paid application', async () => {
  const user = userEvent.setup()
  renderApplication(paidOffer)
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: pendingApplication },
  })

  await user.type(
    await screen.findByRole('textbox', { name: 'Site Name' }),
    'Example'
  )
  await user.type(
    screen.getByRole('textbox', { name: 'Subdomain prefix' }),
    'example'
  )
  await user.type(
    screen.getByRole('textbox', { name: 'Application reason' }),
    '  Serving our project members  '
  )
  await user.click(screen.getByRole('button', { name: 'Pay $188 and submit' }))

  const dialog = await screen.findByRole('alertdialog', {
    name: 'Confirm application fee',
  })
  expect(dialog).toHaveTextContent('deducts $188 from your platform balance')
  expect(dialog).toHaveTextContent(
    'If an administrator deletes the subsite or revokes its opening, the application fee is refunded to your platform balance.'
  )
  expect(post).not.toHaveBeenCalled()
  await user.click(within(dialog).getByRole('button', { name: 'Continue' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(applicationPath, {
      name: 'Example',
      slug: 'example',
      contact: '',
      reason: 'Serving our project members',
      accept_fee: true,
      fee_quota: 94_000_000,
      request_id: expect.any(String),
    })
  )
})

it('shows the wallet balance and recharge link and prevents submission when the balance is below the fee', async () => {
  renderApplication(paidOffer, { balanceQuota: 2_320_000 })

  const eligibility = await screen.findByRole('region', {
    name: 'Application eligibility and fees (either option)',
  })
  expect(await within(eligibility).findByText('$4.64')).toBeVisible()
  const alert = within(eligibility).getByRole('alert')
  expect(alert).toHaveTextContent(
    'Your balance of $4.64 is too low to pay the $188 application fee.'
  )
  expect(within(alert).getByRole('link', { name: 'Recharge' })).toHaveAttribute(
    'href',
    '/wallet'
  )
  expect(
    screen.getByRole('button', { name: 'Pay $188 and submit' })
  ).toBeDisabled()
})

it('submits a free application without payment confirmation when qualifying recharges equal the threshold', async () => {
  const user = userEvent.setup()
  renderApplication(
    {
      ...paidOffer,
      total_paid_quota: 150_000_000,
      redeemed_quota: 150_000_000,
      eligible_recharge_quota: paidOffer.minimum_paid_quota,
      charge_quota: 0,
    },
    { balanceQuota: 0 }
  )
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: pendingApplication },
  })

  await user.type(
    await screen.findByRole('textbox', { name: 'Site Name' }),
    'Example'
  )
  await user.type(
    screen.getByRole('textbox', { name: 'Subdomain prefix' }),
    'example'
  )
  await user.click(screen.getByRole('button', { name: 'Submit application' }))

  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      applicationPath,
      expect.objectContaining({
        name: 'Example',
        slug: 'example',
        contact: '',
        accept_fee: false,
        fee_quota: 0,
        request_id: expect.any(String),
      })
    )
  )
  expect(
    screen.queryByRole('alertdialog', { name: 'Confirm application fee' })
  ).not.toBeInTheDocument()
})

it('shows the fee from the submitted application while it is under review', async () => {
  const get = renderApplication(paidOffer, {
    application: {
      ...pendingApplication,
      fee: { charged_quota: 12_500_000, status: 'held' },
      reason: 'Serving our project members',
    },
  })

  expect(
    await screen.findByText('Subsite application under review')
  ).toBeVisible()
  expect(screen.getByText('Example subsite')).toBeVisible()
  expect(screen.getByText('Pending review')).toBeVisible()
  expect(screen.getByText('Submitted at')).toBeVisible()
  const time = screen.getByRole('time')
  expect(time).toBeVisible()
  expect(time).toHaveAttribute('datetime', '2027-01-15T08:00:00.000Z')
  expect(screen.getByText('Serving our project members')).toBeVisible()
  expect(screen.getByText('Application fee reserved')).toBeVisible()
  expect(screen.getByText(/\$25/)).toBeVisible()
  expect(
    screen.getByRole('button', { name: 'Withdraw application' })
  ).toBeVisible()
  expect(get).not.toHaveBeenCalledWith(offerPath, expect.anything())
})

it('shows a waived fee only when the submitted record explicitly has a waiver', async () => {
  renderApplication(paidOffer, {
    application: {
      ...pendingApplication,
      fee: { charged_quota: 0, status: 'waived' },
    },
  })

  expect(await screen.findByText('Application fee waived')).toBeVisible()
})

it('omits any fee claim for legacy applications without a fee record', async () => {
  renderApplication(paidOffer, { application: pendingApplication })

  expect(
    await screen.findByText('Subsite application under review')
  ).toBeVisible()
  expect(screen.queryByText('Application fee waived')).not.toBeInTheDocument()
  expect(screen.queryByText('Application fee reserved')).not.toBeInTheDocument()
})

it.each(['revoked', 'approved'])(
  'allows reapplication when there is no owned site and the last application is %s',
  async (status) => {
    renderApplication(paidOffer, {
      application: {
        ...pendingApplication,
        status,
        fee: {
          charged_quota: 12_500_000,
          status: status === 'revoked' ? 'refunded' : 'paid',
        },
      },
    })

    expect(
      await screen.findByRole('textbox', { name: 'Site Name' })
    ).toBeVisible()
    if (status === 'revoked') {
      expect(screen.getByText('Refunded')).toBeVisible()
      expect(screen.getByText('$25')).toBeVisible()
    }
  }
)
