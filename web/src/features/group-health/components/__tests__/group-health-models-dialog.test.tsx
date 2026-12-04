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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { GroupHealthModelsDialog } from '../group-health-models-dialog'

function renderModelsDialog(groupName: string | null) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  })
  const onOpenChange = vi.fn()

  return render(
    <GroupHealthModelsDialog
      groupName={groupName}
      onOpenChange={onOpenChange}
    />,
    {
      wrapper: (props) => (
        <QueryClientProvider client={client}>
          {props.children}
        </QueryClientProvider>
      ),
    }
  )
}

test('关闭时不请求模型，打开后按当前分组加载列表', async () => {
  let reply!: (response: Awaited<ReturnType<typeof api.get>>) => void
  const response = new Promise<Awaited<ReturnType<typeof api.get>>>(
    (resolve) => {
      reply = resolve
    }
  )
  const get = vi.spyOn(api, 'get').mockReturnValue(response)
  const view = renderModelsDialog(null)

  expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  expect(get).not.toHaveBeenCalled()

  view.rerender(
    <GroupHealthModelsDialog groupName='openai' onOpenChange={vi.fn()} />
  )

  const dialog = within(
    screen.getByRole('dialog', {
      name: 'Supported models',
      description: 'openai',
    })
  )
  expect(dialog.getByText('Loading...')).toBeVisible()
  reply({
    data: { success: true, data: ['gpt-5-mini'] },
  } as Awaited<ReturnType<typeof api.get>>)
  expect(await dialog.findByText('gpt-5-mini')).toBeVisible()
  expect(get).toHaveBeenCalledExactlyOnceWith(
    '/api/group-health/models',
    expect.objectContaining({ params: { group: 'openai' } })
  )
})

test('输入模型 ID 可筛选列表并复制选中的完整 ID', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: ['gpt-5-mini', 'claude-sonnet-4-5'] },
  })
  renderModelsDialog('mixed')

  const dialog = within(screen.getByRole('dialog'))
  expect(await dialog.findByText('gpt-5-mini')).toBeVisible()
  expect(dialog.getByText('claude-sonnet-4-5')).toBeVisible()
  expect(dialog.getByText('2 models')).toBeVisible()
  expect(dialog.getByRole('list', { name: 'Supported models' })).toHaveClass(
    'overflow-y-auto'
  )

  const search = dialog.getByLabelText('Search models')
  await user.type(search, 'missing-model')
  expect(dialog.getByText('No models found')).toBeVisible()
  await user.clear(search)
  await user.type(search, 'SONNET')

  expect(dialog.queryByText('gpt-5-mini')).not.toBeInTheDocument()
  expect(dialog.getByText('claude-sonnet-4-5')).toBeVisible()
  await user.click(dialog.getByRole('button', { name: /^Copy/ }))
  await expect(navigator.clipboard.readText()).resolves.toBe(
    'claude-sonnet-4-5'
  )
})

test('接口返回失败时显示重试，重试成功后恢复模型列表', async () => {
  const user = userEvent.setup()
  vi.spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: { success: false, message: 'Failed to load models' },
    })
    .mockResolvedValueOnce({
      data: { success: true, data: ['gpt-5-mini'] },
    })
  renderModelsDialog('openai')

  expect(await screen.findByText('Failed to load models')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Retry' }))

  expect(await screen.findByText('gpt-5-mini')).toBeVisible()
  expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()
})

test('分组没有启用模型时显示空状态', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: [] },
  })
  renderModelsDialog('empty')

  expect(await screen.findByText('No models available')).toBeVisible()
  expect(screen.queryByRole('button', { name: /^Copy/ })).not.toBeInTheDocument()
})
