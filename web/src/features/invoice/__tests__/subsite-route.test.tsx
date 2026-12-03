import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { InvoiceCenter } from '..'

it('passes the invoice category to support tickets from a subsite', async () => {
  const client = new QueryClient()
  client.setQueryData(['status'], {
    subsite_id: 7,
    subsite_commerce_enabled: false,
  })
  const get = vi
    .spyOn(api, 'get')
    .mockRejectedValue(new Error('Unexpected API request'))
  const rootRoute = createRootRoute()
  const invoiceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/invoice',
    component: InvoiceCenter,
  })
  const supportRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/support-tickets',
    validateSearch: (search: Record<string, unknown>) => ({
      category: search.category,
    }),
    component: () => <h1>Support tickets</h1>,
  })
  const router = createRouter({
    routeTree: rootRoute.addChildren([invoiceRoute, supportRoute]),
    history: createMemoryHistory({ initialEntries: ['/invoice'] }),
  })
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )

  expect(
    await screen.findByRole('heading', { name: 'Support tickets' })
  ).toBeVisible()
  expect(router.state.location.search).toEqual({ category: 'invoice' })
  expect(get).not.toHaveBeenCalled()
  client.clear()
})
