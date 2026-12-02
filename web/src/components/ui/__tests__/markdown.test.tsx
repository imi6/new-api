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
import { render, screen } from '@testing-library/react'
import { expect, test } from 'vitest'

import { Markdown } from '../markdown'

test('shows only standard formatting and safe links for a subsite description', () => {
  const source = [
    '## Pricing guide',
    '**Standard** [Documentation](https://example.com/docs)',
    '[Invalid link](javascript:alert%281%29)',
    '![Hidden media](https://example.com/hidden.png)',
    '<div style="background-image:url(https://example.com/hidden.png)">Raw HTML</div>',
  ].join('\n\n')
  const { container } = render(<Markdown textOnly>{source}</Markdown>)
  expect(screen.getByRole('heading', { name: 'Pricing guide' })).toBeVisible()
  expect(container.querySelector('strong')).toHaveTextContent('Standard')
  expect(screen.getByRole('link', { name: 'Documentation' })).toHaveAttribute(
    'rel',
    'noopener noreferrer'
  )
  expect(screen.queryByRole('link', { name: 'Invalid link' })).toBeNull()
  expect(screen.getByText('Hidden media')).toBeVisible()
  expect(container.querySelector('img, [style]')).toBeNull()
  expect(screen.queryByText('Raw HTML')).toBeNull()
})

test.each([
  ['inline', 'Formula: $$\\frac{1}{2}$$.'],
  ['display', '$$\n\\frac{1}{2}\n$$'],
  ['fenced', '```math\n\\frac{1}{2}\n```'],
])('preserves MathML and visual output when rendering %s math', (_, source) => {
  const view = render(<Markdown>{source}</Markdown>)
  const math = view.getByRole('math', { hidden: true })

  expect(math.querySelector('mfrac')).not.toBeNull()
  expect(math.querySelector('annotation')).toHaveTextContent('\\frac{1}{2}')
  expect(view.container.querySelector('.katex-html')).toHaveAttribute(
    'aria-hidden',
    'true'
  )
})

test('does not load math resources when trust is inherited from a polluted prototype', () => {
  const originalTrust = Object.getOwnPropertyDescriptor(
    Object.prototype,
    'trust'
  )

  try {
    Object.defineProperty(Object.prototype, 'trust', {
      configurable: true,
      value: true,
      writable: true,
    })

    const view = render(
      <Markdown>
        {'$$\\includegraphics{https://example.com/untrusted.png}$$'}
      </Markdown>
    )

    expect(view.container.querySelector('img')).toBeNull()
    expect(view.container).toHaveTextContent('\\includegraphics')
  } finally {
    if (originalTrust) {
      Object.defineProperty(Object.prototype, 'trust', originalTrust)
    } else {
      Reflect.deleteProperty(Object.prototype, 'trust')
    }
  }
})
