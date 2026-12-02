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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { TicketComposer } from '../ticket-composer'
import { TicketScreenshot } from '../ticket-screenshot'

vi.mock('@/lib/api', () => ({ api: { get: vi.fn() } }))

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false } },
})

afterEach(() => {
  cleanup()
  queryClient.clear()
  vi.restoreAllMocks()
})

test('站长可以修改预填的域名故障说明后再提交', async () => {
  const submit = vi.fn().mockResolvedValue(undefined)
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={queryClient}>
      <TicketComposer
        creating
        platformReport
        initialContent={'portal.example.com\n- HTTPS'}
        submit={submit}
        onSuccess={() => {}}
      />
    </QueryClientProvider>
  )
  const description = screen.getByRole('textbox')
  expect(description).toHaveValue('portal.example.com\n- HTTPS')
  expect(submit).not.toHaveBeenCalled()
  await user.type(description, ' certificate pending')
  await user.click(screen.getByRole('button', { name: 'Submit' }))
  await waitFor(() =>
    expect(submit).toHaveBeenCalledWith(
      expect.objectContaining({
        category: 'other',
        content: 'portal.example.com\n- HTTPS certificate pending',
      }),
      expect.anything()
    )
  )
})

test('站长添加截图后可以不填文字就提交报障或回复', async () => {
  for (const creating of [true, false]) {
    const user = userEvent.setup()
    const submit = vi.fn().mockResolvedValue(undefined)
    const file = new File(['screenshot'], 'screenshot.png', {
      type: 'image/png',
    })
    const { unmount } = render(
      <QueryClientProvider client={queryClient}>
        <TicketComposer
          creating={creating}
          platformReport={creating}
          allowImageOnly={!creating}
          submit={submit}
          onSuccess={() => {}}
        />
      </QueryClientProvider>
    )

    const send = screen.getByRole('button', {
      name: creating ? 'Submit' : 'Send reply',
    })
    expect(send).toBeDisabled()
    await user.upload(screen.getByLabelText('Add screenshots'), file)
    expect(send).toBeEnabled()
    await user.click(send)

    await waitFor(() =>
      expect(submit).toHaveBeenCalledWith(
        expect.objectContaining({
          content: '',
          images: [file],
        }),
        expect.anything()
      )
    )
    unmount()
  }
})

test('截图预览下载使用已鉴权的同一份图片', async () => {
  const blob = new Blob(['screenshot'], { type: 'image/png' })
  vi.mocked(api.get).mockResolvedValue({ data: blob })
  const createObjectURL = vi
    .spyOn(URL, 'createObjectURL')
    .mockReturnValue('blob:ticket-screenshot')
  render(
    <QueryClientProvider client={queryClient}>
      <TicketScreenshot
        userId={8}
        admin
        siteId={3}
        ticketId={5}
        attachment={{
          id: 7,
          mime: 'image/png',
          size: 10,
          width: 10,
          height: 10,
        }}
        number={1}
      />
    </QueryClientProvider>
  )

  const user = userEvent.setup()
  await user.click(await screen.findByRole('button', { name: 'Screenshot 1' }))
  const download = await screen.findByRole('button', { name: 'Download' })

  expect(api.get).toHaveBeenCalledWith(
    '/api/subsites/3/owner/tickets/5/attachments/7',
    expect.anything()
  )
  expect(createObjectURL).toHaveBeenCalledWith(blob)
  expect(download).toHaveAttribute('href', 'blob:ticket-screenshot')
  expect(download).toHaveAttribute('download', 'screenshot-1.png')
})
