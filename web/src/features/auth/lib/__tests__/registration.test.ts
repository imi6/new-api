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
import { describe, expect, it } from 'vitest'

import type { SystemStatus } from '../../types'
import { canShowSignUp } from '../registration'

const subsite: SystemStatus = {
  subsite_id: 7,
  subsite_status: 'active',
  register_enabled: false,
  password_register_enabled: false,
  oauth_register_enabled: false,
}

describe('registration entry points', () => {
  it('offers registration when the subsite enables only OAuth', () => {
    expect(canShowSignUp({ ...subsite, oauth_register_enabled: true })).toBe(
      true
    )
  })

  it('offers registration when the subsite enables only passwords', () => {
    expect(canShowSignUp({ ...subsite, password_register_enabled: true })).toBe(
      true
    )
  })

  it('hides registration when no subsite method is enabled or status is unavailable', () => {
    expect(canShowSignUp(subsite)).toBe(false)
    expect(canShowSignUp(null)).toBe(false)
  })

  it.each(['pending', 'suspended', 'closed'] as const)(
    'hides registration on a %s subsite even if a method is configured',
    (subsite_status) => {
      expect(
        canShowSignUp({ ...subsite, subsite_status, oauth_register_enabled: true })
      ).toBe(false)
    }
  )

  it('honors self-use mode and the platform registration switch', () => {
    expect(canShowSignUp({ register_enabled: true })).toBe(true)
    expect(
      canShowSignUp({ register_enabled: false, password_register_enabled: true })
    ).toBe(false)
    expect(
      canShowSignUp({
        ...subsite,
        self_use_mode_enabled: true,
        oauth_register_enabled: true,
      })
    ).toBe(false)
  })
})
