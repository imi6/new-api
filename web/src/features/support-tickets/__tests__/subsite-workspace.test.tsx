import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterContextProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { SubsiteTicketManagement } from '..'

const ticketPath = '/api/subsites/7/owner/tickets'
const client = new QueryClient()

function renderWorkspace(active: boolean, inspection = false) {
  useAuthStore
    .getState()
    .auth.setUser({ id: 11, username: 'viewer', role: inspection ? 100 : 1 })
  const root = createRootRoute()
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({ getParentRoute: () => root, path: '/support-tickets' }),
    ]),
    history: createMemoryHistory(),
  })
  return render(
    <QueryClientProvider client={client}>
      <RouterContextProvider router={router}>
        <SubsiteTicketManagement
          siteId={7}
          active={active}
          inspection={inspection}
        />
      </RouterContextProvider>
    </QueryClientProvider>
  )
}

afterEach(() => {
  cleanup()
  client.clear()
  useAuthStore.getState().auth.setUser(null)
})

it('未运营时只提供平台客服和个人工单入口，不查询客户工单和提醒', async () => {
  const get = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: {} },
  })
  renderWorkspace(false)
  expect(
    screen.getByText(
      'Customer tickets are available while your subsite is active.'
    )
  ).toBeInTheDocument()
  expect(
    screen.getByRole('link', { name: 'My support tickets' })
  ).toHaveAttribute('href', '/support-tickets')
  await userEvent.click(
    screen.getByRole('button', { name: 'Contact platform support' })
  )
  expect(await screen.findByRole('dialog')).toBeInTheDocument()
  expect(get.mock.calls.map(([url]) => url)).not.toContain(ticketPath)
  expect(get.mock.calls.map(([url]) => url)).not.toContain(
    `${ticketPath}/reminders`
  )
})

it('工单接口返回 404 时立即显示原因，再次获取成功时显示空列表', async () => {
  let allowed = false
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === ticketPath && !allowed) {
      throw { response: { status: 404, data: { message_key: 'Not found' } } }
    }
    return { data: { success: true, data: { items: [], total: 0 } } }
  })
  renderWorkspace(true)
  expect(await screen.findByText('Not found')).toBeInTheDocument()
  expect(get.mock.calls.filter(([url]) => url === ticketPath)).toHaveLength(1)
  allowed = true
  await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No support tickets yet')).toBeInTheDocument()
})

it('总管理员在分站详情中只读查看该站工单和消息', async () => {
  const ticket = {
    id: 3,
    site_id: 7,
    user_id: 21,
    status: 'open',
    category: 'other',
    created_at: 1700000000,
  }
  const base = '/api/support/admin/tickets'
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    const data =
      url === `${base}/3`
        ? {
            ticket,
            messages: [
              {
                id: 4,
                author_id: 21,
                content: 'Site-specific message',
                created_at: 1700000000,
                attachments: [],
              },
            ],
          }
        : { items: [ticket], total: 1 }
    return { data: { success: true, data } }
  })
  const post = vi.spyOn(api, 'post')
  renderWorkspace(true, true)
  await userEvent.click(await screen.findByRole('button', { name: 'View' }))
  expect(await screen.findByText('Site-specific message')).toBeVisible()
  expect(get).toHaveBeenCalledWith(
    base,
    expect.objectContaining({
      params: expect.objectContaining({ site_id: '7' }),
    })
  )
  expect(
    screen.queryByRole('button', { name: 'Close ticket' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Contact platform support' })
  ).not.toBeInTheDocument()
  expect(post).not.toHaveBeenCalled()
  post.mockRestore()
})
