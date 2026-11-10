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
import { describe, expect, test } from 'vitest'

import {
  modelGroupSelectorLayoutClasses,
  scrollSelectedOptionIntoView,
} from '../layout'

describe('model group selector layout', () => {
  test('the scrollbar and selected model marker use the theme corners', () => {
    expect(modelGroupSelectorLayoutClasses.modelList).toContain(
      '[&::-webkit-scrollbar-thumb]:rounded-sm'
    )
    expect(modelGroupSelectorLayoutClasses.modelItem).toContain(
      'before:rounded-xs'
    )
  })

  test('keeps group options at least 2rem tall and aligned to the top', () => {
    const groupScrollClasses =
      modelGroupSelectorLayoutClasses.groupScroll.split(' ')

    expect(groupScrollClasses.includes('auto-rows-[minmax(2rem,auto)]')).toBeTruthy()
    expect(groupScrollClasses.includes('content-start')).toBeTruthy()
  })

  test.each([
    { height: 32, top: 76 },
    { height: 80, top: 100 },
  ])(
    'centers a selected group of height $height inside its own scroll container',
    ({ height, top }) => {
      const scrollCalls: ScrollToOptions[] = []
      const selectedOption = {
        offsetHeight: height,
        offsetTop: 160,
        scrollIntoView() {},
      }
      const scrollContainer = {
        clientHeight: 200,
        scrollTop: 0,
        scrollTo(options: ScrollToOptions) {
          scrollCalls.push(options)
        },
      }

      scrollSelectedOptionIntoView(selectedOption, scrollContainer)

      expect(scrollCalls).toEqual([{ top, behavior: 'auto' }])
    }
  )

  test('falls back to scrollIntoView when no group container is provided', () => {
    const scrollCalls: ScrollIntoViewOptions[] = []
    const selectedOption = {
      scrollIntoView(options?: ScrollIntoViewOptions) {
        scrollCalls.push(options ?? {})
      },
    }

    scrollSelectedOptionIntoView(selectedOption)

    expect(scrollCalls).toEqual([{ block: 'center', inline: 'nearest' }])
  })
})
