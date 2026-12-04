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
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { MagpieImportDialog } from '../magpie-import-dialog'

let queryClient: QueryClient

beforeEach(() => {
  queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  })
})

afterEach(() => {
  queryClient.clear()
  vi.restoreAllMocks()
})

function renderDialog(node: string, tokenKey = 'test-magpie-key') {
  queryClient.setQueryData(STATUS_QUERY_KEY, {
    server_address: 'https://console.example.com',
    api_info: [
      { route: 'Global', url: 'https://global.example.com', description: '' },
      { route: 'Regional', url: node, description: '' },
    ],
  })
  const onOpenChange = vi.fn()
  render(
    <QueryClientProvider client={queryClient}>
      <MagpieImportDialog
        tokenId={42}
        tokenKey={tokenKey}
        tokenName='Development'
        onOpenChange={onOpenChange}
      />
    </QueryClientProvider>
  )
  return onOpenChange
}

it('使用所选节点和编辑后的供应商名称打开 Magpie', async () => {
  const open = vi.spyOn(window, 'open').mockReturnValue(null)
  const user = userEvent.setup()
  const onOpenChange = renderDialog('https://regional.example.com/gateway/v1/')

  const name = screen.getByRole('textbox', { name: 'Provider Name' })
  expect(name).toHaveValue('Development')
  await user.clear(name)
  await user.type(name, '区域 & 开发')
  await user.click(screen.getByRole('combobox', { name: 'API Node' }))
  await user.click(await screen.findByRole('option', { name: /Regional/ }))
  await user.click(screen.getByRole('button', { name: 'Open Magpie' }))

  expect(open).toHaveBeenCalledOnce()
  const [url, target] = open.mock.calls[0]
  const imported = new URL(String(url))
  expect(imported.protocol).toBe('magpie:')
  expect(imported.hostname).toBe('import')
  expect(target).toBe('_self')
  expect(Object.fromEntries(imported.searchParams)).toMatchObject({
    name: '区域 & 开发',
    id: expect.any(String),
    key: 'sk-test-magpie-key',
    chat: 'https://regional.example.com/gateway/v1',
    responses: 'https://regional.example.com/gateway/v1',
    anthropic: 'https://regional.example.com/gateway',
    gemini: 'https://regional.example.com/gateway/v1beta',
  })
  expect(onOpenChange).toHaveBeenCalledWith(false)
})

it('允许回环 HTTP 节点并保留已有的密钥前缀', async () => {
  const open = vi.spyOn(window, 'open').mockReturnValue(null)
  const user = userEvent.setup()
  renderDialog('http://127.0.0.1:8000/gateway/v1beta/', 'sk-test-magpie-key')

  await user.click(screen.getByRole('combobox', { name: 'API Node' }))
  await user.click(await screen.findByRole('option', { name: /Regional/ }))
  await user.click(screen.getByRole('button', { name: 'Open Magpie' }))

  expect(open).toHaveBeenCalledOnce()
  const imported = new URL(String(open.mock.calls[0][0]))
  expect(imported.searchParams.get('key')).toBe('sk-test-magpie-key')
  expect(imported.searchParams.get('gemini')).toBe(
    'http://127.0.0.1:8000/gateway/v1beta'
  )
})

it.each([
  'http://regional.example.com',
  'http://127.example.com',
  'https://user@regional.example.com',
  'https://regional.example.com/?region=1',
  'https://regional.example.com/#fragment',
])('所选节点 %s 不符合 Magpie 协议时禁用导入', async (node) => {
  const open = vi.spyOn(window, 'open').mockReturnValue(null)
  const user = userEvent.setup()
  renderDialog(node)

  await user.click(screen.getByRole('combobox', { name: 'API Node' }))
  await user.click(await screen.findByRole('option', { name: /Regional/ }))
  const submit = screen.getByRole('button', { name: 'Open Magpie' })
  expect(submit).toBeDisabled()
  expect(screen.getByRole('alert')).toBeVisible()
  await user.click(submit)
  expect(open).not.toHaveBeenCalled()
})
