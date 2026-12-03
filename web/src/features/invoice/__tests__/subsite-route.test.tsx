import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { InvoiceCenter } from '..'

afterEach(() => useAuthStore.getState().auth.reset())

it.each([
  { siteId: 7, enabled: true, afterSales: false },
  { siteId: 7, enabled: false, afterSales: false },
  { siteId: 0, enabled: true, afterSales: false },
  { siteId: 0, enabled: true, afterSales: true },
])('applies invoice permissions for $siteId (enabled: $enabled, after sales: $afterSales)', async ({ siteId, enabled, afterSales }) => {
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
    : [pending, { ...pending, id: 11, site_id: undefined, title: 'Legacy platform application' }]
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
    '/api/invoice/orders': [],
    '/api/user/self': { quota: 100 },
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
  const router = createRouter({
    routeTree: rootRoute.addChildren([invoiceRoute]),
    history: createMemoryHistory({ initialEntries: ['/invoice'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  await screen.findByText('Subsite application')
  for (const item of items) {
    const row = screen.getByText(item.title).closest('li')
    if (!row) throw new Error('Missing invoice row')
    expect(within(row).getByRole('button', { name: 'Cancel application' })).toBeVisible()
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
  client.clear()
})
