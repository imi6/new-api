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

import type { AuthUser } from '@/stores/auth-store'

import {
  getSavedLanguage,
  isSubsiteAfterSalesOnly,
  isSubsiteAfterSalesPage,
  sanitizeAuthRedirect,
} from './auth-redirect'

const origin = 'https://dashboard.example.com'

test('applies after-sales mode on the main site and on a non-commercial subsite', () => {
  const user: AuthUser = { id: 1, username: 'user', role: 1, home_site_id: 7 }
  expect(isSubsiteAfterSalesOnly(user, {})).toBe(false)
  expect(
    isSubsiteAfterSalesOnly({ ...user, subsite_after_sales_only: true }, {})
  ).toBe(true)
  expect(
    isSubsiteAfterSalesOnly(user, {
      subsite_id: 7,
      subsite_commerce_enabled: true,
    })
  ).toBe(false)
  expect(
    isSubsiteAfterSalesOnly(user, {
      subsite_id: 7,
      subsite_commerce_enabled: false,
    })
  ).toBe(true)
})

test('limits main-site after-sales navigation to supported pages', () => {
  for (const path of [
    '/profile/',
    '/security',
    '/support-tickets',
    '/usage-logs/common',
    '/usage-logs/audit',
  ]) {
    expect(isSubsiteAfterSalesPage(path)).toBe(true)
  }
  for (const path of ['/dashboard', '/keys', '/partner-apply', '/users']) {
    expect(isSubsiteAfterSalesPage(path)).toBe(false)
  }
})

describe('authentication redirect validation', () => {
  test('preserves safe internal paths, search parameters, and fragments', () => {
    expect(sanitizeAuthRedirect('/console?tab=usage#recent', origin)).toBe(
      '/console?tab=usage#recent'
    )
    expect(
      sanitizeAuthRedirect(
        'https://dashboard.example.com/dashboard?tab=quota#daily',
        origin
      )
    ).toBe('/dashboard?tab=quota#daily')
  })

  test('rejects external and ambiguously parsed redirect targets', () => {
    const unsafeTargets: unknown[] = [
      undefined,
      '',
      'dashboard',
      '//attacker.example/path',
      'https://attacker.example/path',
      'javascript:alert(1)',
      '/\\attacker.example/path',
      'https:\\attacker.example/path',
    ]

    for (const target of unsafeTargets) {
      expect(sanitizeAuthRedirect(target, origin)).toBe(null)
    }
  })

  test('rejects invalid or non-HTTP application origins', () => {
    expect(sanitizeAuthRedirect('/dashboard', 'not-an-origin')).toBe(null)
    expect(sanitizeAuthRedirect('/dashboard', 'file:///tmp/app')).toBe(null)
  })
})

describe('saved authentication language', () => {
  const user: AuthUser = { id: 1, username: 'user', role: 1 }

  test('prefers the explicit user language', () => {
    expect(
      getSavedLanguage({
        ...user,
        language: 'ja',
        setting: { language: 'fr' },
      })
    ).toBe('ja')
  })

  test('reads object and JSON string settings', () => {
    expect(getSavedLanguage({ ...user, setting: { language: 'fr' } })).toBe(
      'fr'
    )
    expect(getSavedLanguage({ ...user, setting: '{"language":"ru"}' })).toBe(
      'ru'
    )
  })

  test('ignores malformed and non-string setting languages', () => {
    expect(getSavedLanguage({ ...user, setting: '{' })).toBe(undefined)
    expect(getSavedLanguage({ ...user, setting: { language: 123 } })).toBe(
      undefined
    )
  })
})
