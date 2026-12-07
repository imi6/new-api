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
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { RefusalBillingDialog } from '../components/refusal-billing-dialog'
import {
  parseRefusalMessages,
  type RefusalConfig,
} from '../lib/refusal-billing'

const endpoint = '/api/request_plugin/claude_refusal'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

const platform: RefusalConfig['platform'] = {
  mode: 'upstream',
  billable_categories: ['bio', 'frontier_llm', 'reasoning_extraction'],
  bill_empty_category: false,
  bill_missing_category: true,
  bill_unknown_category: false,
  messages: {},
}

async function renderSettings(rule = platform) {
  const config: RefusalConfig = { revision: '1', platform: rule, groups: {} }
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  const i18n = createInstance()
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: {} } },
    interpolation: { escapeValue: false },
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: config },
  })
  const put = vi.spyOn(api, 'put').mockImplementation(async (_url, next) => ({
    data: { success: true, data: next },
  }))
  const onClose = vi.fn()
  const user = userEvent.setup()
  render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>
        <RefusalBillingDialog groups={['vip']} onClose={onClose} />
      </QueryClientProvider>
    </I18nextProvider>
  )
  await screen.findByRole('combobox', { name: 'Applies to' })
  return { user, put, onClose, config }
}

test('saves a custom group policy without changing the platform policy', async () => {
  const { user, put, onClose, config } = await renderSettings()
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Applies to' }),
    'vip'
  )
  expect(screen.getByRole('combobox', { name: 'Billing mode' })).toHaveValue(
    'inherit'
  )
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Billing mode' }),
    'custom'
  )
  await user.click(screen.getByRole('checkbox', { name: 'general_harms' }))
  expect(screen.getByText('Bill by model usage')).toBeVisible()
  const save = screen.getByRole('button', { name: 'Save changes' })
  await waitFor(() => expect(save).toBeEnabled())
  await user.click(save)
  await waitFor(() => expect(onClose).toHaveBeenCalledOnce())
  expect(put).toHaveBeenCalledWith(endpoint, {
    ...config,
    groups: {
      vip: {
        ...platform,
        mode: 'custom',
        billable_categories: [...platform.billable_categories, 'general_harms'],
      },
    },
  })
})

test('prevents saving when two table rows name the same refusal category', async () => {
  const { user, put } = await renderSettings()
  for (let index = 0; index < 2; index++) {
    await user.click(screen.getByRole('button', { name: 'Add Row' }))
    const category = screen.getAllByRole('textbox', { name: 'Category' })[index]
    await user.type(category, 'default')
  }
  expect(
    screen.getByText(
      'Enter unique category codes and text messages of up to 512 characters.'
    )
  ).toBeVisible()
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  )
  expect(put).not.toHaveBeenCalled()
})

test('validates decoded category uniqueness and plain text in JSON mode', () => {
  expect(
    parseRefusalMessages(String.raw`{"cyber":"first","cy\u0062er":"second"}`)
  ).toBeNull()
  expect(parseRefusalMessages('{"cyber":42}')).toBeNull()
  expect(parseRefusalMessages(String.raw`{"cyber":"line\nbreak"}`)).toBeNull()
  expect(
    parseRefusalMessages(
      String.raw`{"default":"Say \"hello\": briefly.","cyber":"plain text"}`
    )
  ).toEqual({ default: 'Say "hello": briefly.', cyber: 'plain text' })
})

test('previews an extra category using the unknown category rule after removing it', async () => {
  const { user } = await renderSettings({
    ...platform,
    mode: 'custom',
    billable_categories: [...platform.billable_categories, 'new-category'],
    messages: { 'new-category': 'Custom message' },
  })
  await user.selectOptions(
    screen.getByRole('combobox', { name: 'Refusal category' }),
    'new-category'
  )
  expect(screen.getByText('Bill by model usage')).toBeVisible()
  await user.click(screen.getByRole('checkbox', { name: 'new-category' }))
  expect(screen.getByText('Refusal charge waived')).toBeVisible()
  expect(screen.getByText('Custom message')).toBeVisible()
  await user.click(screen.getByRole('checkbox', { name: 'Unknown category' }))
  expect(screen.getByText('Bill by model usage')).toBeVisible()
})
