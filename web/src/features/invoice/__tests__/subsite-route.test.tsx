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

import { InvoiceCenter } from '..'
import type { InvoiceOrder } from '../types'

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
})

async function renderInvoiceCenter({
  siteId,
  enabled,
  afterSales,
  orders = [],
}: {
  siteId: number
  enabled: boolean
  afterSales: boolean
  orders?: InvoiceOrder[]
}) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(['status'], {
    subsite_id: siteId,
    subsite_commerce_enabled: true,
    invoice_enabled: enabled,
  })
  useAuthStore.getState().auth.setUser({
    id: 21,
    username: 'member',
    email: 'member@example.com',
    role: 1,
    home_site_id: 7,
    subsite_after_sales_only: afterSales,
  })
  const pending = {
    id: 10,
    site_id: 7,
    status: 'pending_payment',
    title: 'Subsite application',
    invoice_amount: '10.00',
    tax_amount: '0.60',
    create_time: 1794121200,
  }
  const items = siteId
    ? [pending]
    : [
        pending,
        {
          ...pending,
          id: 11,
          site_id: undefined,
          title: 'Legacy platform application',
        },
      ]
  const responses: Record<string, unknown> = {
    '/api/invoice/config': {
      enabled,
      normal_enabled: true,
      tax_rate: 6,
      order_days: 90,
      categories: ['Service'],
      pay_methods: [],
      max_orders: 8,
    },
    '/api/invoice/summary': {},
    '/api/invoice/orders': orders,
    '/api/user/self': { quota: 1_000_000 },
    '/api/invoice/self': {
      total: items.length,
      items,
    },
  }
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (!(url in responses)) throw new Error('Unexpected API request')
    return { data: { success: true, data: responses[url] } }
  })
  const rootRoute = createRootRoute()
  const invoiceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/invoice',
    component: InvoiceCenter,
  })
  const dashboardRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/dashboard',
    component: () => <h1>Dashboard</h1>,
  })
  const router = createRouter({
    routeTree: rootRoute.addChildren([invoiceRoute, dashboardRoute]),
    history: createMemoryHistory({ initialEntries: ['/invoice'] }),
  })
  await router.load()
  const { unmount } = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return {
    get,
    items,
    user: userEvent.setup(),
    cleanup() {
      unmount()
      client.clear()
    },
  }
}

it.each([
  { siteId: 7, enabled: true, afterSales: false },
  { siteId: 7, enabled: false, afterSales: false },
  { siteId: 0, enabled: true, afterSales: false },
  { siteId: 0, enabled: true, afterSales: true },
])(
  'applies invoice permissions for $siteId (enabled: $enabled, after sales: $afterSales)',
  async ({ siteId, enabled, afterSales }) => {
    const { get, items, user, cleanup } = await renderInvoiceCenter({
      siteId,
      enabled,
      afterSales,
    })
    if (enabled && !afterSales) {
      const notice = await screen.findByRole('alertdialog', {
        name: 'Invoicing notice',
      })
      const [transaction, details] = within(notice).getAllByRole('checkbox')
      const proceed = within(notice).getByRole('button', { name: 'Continue' })
      expect(proceed).toBeDisabled()
      await user.click(transaction)
      expect(proceed).toBeDisabled()
      await user.click(details)
      expect(proceed).toBeEnabled()
      await user.click(proceed)
    }
    await screen.findByText('Subsite application')
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    for (const item of items) {
      const row = screen.getByText(item.title).closest('li')
      if (!row) throw new Error('Missing invoice row')
      expect(
        within(row).getByRole('button', { name: 'Cancel application' })
      ).toBeVisible()
      const payTax = within(row).queryByRole('button', { name: 'Pay tax' })
      if (enabled && !afterSales && (item.site_id ?? 0) === siteId) {
        expect(payTax).toBeVisible()
      } else {
        expect(payTax).toBeNull()
      }
    }
    if (enabled && !afterSales) {
      expect(
        screen.getByRole('button', { name: 'Submit application' })
      ).toBeVisible()
    } else {
      expect(
        screen.queryByRole('button', { name: 'Submit application' })
      ).toBeNull()
      expect(get.mock.calls.map(([url]) => url)).toEqual(['/api/invoice/self'])
    }
    cleanup()
  }
)

it('returns to the dashboard when the invoicing notice is declined', async () => {
  const { user, cleanup } = await renderInvoiceCenter({
    siteId: 7,
    enabled: true,
    afterSales: false,
  })
  const notice = await screen.findByRole('alertdialog', {
    name: 'Invoicing notice',
  })
  await user.click(within(notice).getByRole('button', { name: 'Cancel' }))
  expect(
    await screen.findByRole('heading', { name: 'Dashboard' })
  ).toBeVisible()
  cleanup()
})

it('keeps the application draft on cancel and submits only after both checks', async () => {
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: {} },
  })
  const { user, cleanup } = await renderInvoiceCenter({
    siteId: 7,
    enabled: true,
    afterSales: false,
    orders: [
      {
        order_type: 'topup',
        order_id: 40,
        trade_no: 'fixture-order',
        amount: '10.00',
        order_time: 1794121200,
      },
    ],
  })
  const notice = await screen.findByRole('alertdialog', {
    name: 'Invoicing notice',
  })
  for (const check of within(notice).getAllByRole('checkbox')) {
    await user.click(check)
  }
  await user.click(within(notice).getByRole('button', { name: 'Continue' }))
  const order = await screen.findByRole('checkbox', { name: 'fixture-order' })
  await user.click(order)
  const title = screen.getByRole('textbox', { name: /Invoice title/ })
  const taxNo = screen.getByRole('textbox', {
    name: /Taxpayer identification number/,
  })
  const submit = screen.getByRole('button', { name: 'Submit and pay tax' })
  await waitFor(() => expect(submit).toBeEnabled())
  await user.click(submit)
  expect(await screen.findByText('Enter the invoice title')).toBeVisible()
  expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  await user.type(title, 'Fixture Company')
  await user.type(taxNo, 'TAX-123')
  await user.click(submit)
  const firstConfirmation = await screen.findByRole('alertdialog', {
    name: 'Confirm invoice application',
  })
  expect(within(firstConfirmation).getByText('Fixture Company')).toBeVisible()
  expect(within(firstConfirmation).getByText('TAX-123')).toBeVisible()
  expect(
    within(firstConfirmation).getByText('member@example.com')
  ).toBeVisible()
  expect(within(firstConfirmation).getByText('¥10.00')).toBeVisible()
  expect(within(firstConfirmation).getByText('¥0.60')).toBeVisible()
  await user.click(within(firstConfirmation).getAllByRole('checkbox')[0])
  await user.click(
    within(firstConfirmation).getByRole('button', { name: 'Cancel' })
  )
  expect(post).not.toHaveBeenCalled()
  expect(title).toHaveValue('Fixture Company')
  expect(taxNo).toHaveValue('TAX-123')
  expect(order).toBeChecked()

  await user.click(submit)
  const confirmation = await screen.findByRole('alertdialog', {
    name: 'Confirm invoice application',
  })
  const [details, amounts] = within(confirmation).getAllByRole('checkbox')
  const confirm = within(confirmation).getByRole('button', {
    name: 'Confirm and submit',
  })
  expect(details).not.toBeChecked()
  expect(confirm).toBeDisabled()
  await user.click(details)
  expect(confirm).toBeDisabled()
  await user.click(amounts)
  expect(post).not.toHaveBeenCalled()
  await user.click(confirm)
  expect(post).toHaveBeenCalledExactlyOnceWith(
    '/api/invoice',
    expect.objectContaining({
      title: 'Fixture Company',
      tax_no: 'TAX-123',
      email: 'member@example.com',
      orders: [{ order_type: 'topup', order_id: 40 }],
      payment_method: 'balance',
    })
  )
  cleanup()
})
