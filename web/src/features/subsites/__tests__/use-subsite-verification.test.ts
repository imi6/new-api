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
import { createHash, webcrypto } from 'node:crypto'

import { renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { subsites } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'

const { requestVerification } = vi.hoisted(() => ({
  requestVerification: vi.fn(),
}))

vi.mock('@/features/auth/secure-verification', () => ({
  useSecureVerification: () => ({ requestVerification }),
}))

beforeEach(() => {
  vi.stubGlobal('crypto', webcrypto)
  requestVerification.mockReset()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('requests application fee verification and saves the exact authorized settings', async () => {
  const settings = {
    enabled: true,
    minimum_paid_quota: 1000,
    fee_quota: 500,
    application_enabled: true,
    version: 3,
  }
  const body = JSON.stringify(settings)
  requestVerification.mockResolvedValue({
    proof_token: 'application-fee-proof',
  })
  const send = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const { result } = renderHook(useSubsiteVerification)

  const proof = await result.current.authorize(0, 'application_fee', settings)

  expect(requestVerification).toHaveBeenCalledWith({
    scope: 'subsite.application_fee',
    context: {
      site_id: 0,
      action: 'application_fee',
      digest: createHash('sha256').update(body).digest('hex'),
    },
  })
  if (!proof) throw new Error('Expected a proof')
  await subsites.saveApplicationFee(proof)
  expect(send).toHaveBeenCalledWith(
    '/api/admin/subsites/application-fee',
    body,
    {
      headers: {
        'Content-Type': 'application/json',
        'X-Security-Proof': 'application-fee-proof',
      },
    }
  )
})

it.each(['approved', 'rejected', 'closed'])(
  'uses application review verification for %s and submits the authorized decision',
  async (status) => {
    const body = `{"status":"${status}","review_note":"审核备注"}`
    const digest = createHash('sha256').update(body).digest('hex')
    requestVerification.mockResolvedValue({ proof_token: 'test-one-use-proof' })
    const send = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { success: true } })
    const { result } = renderHook(useSubsiteVerification)

    const proof = await result.current.authorize(0, 'application_review/17', {
      status,
      review_note: '审核备注',
    })

    expect(requestVerification).toHaveBeenCalledWith({
      scope: 'subsite.application_review',
      context: { site_id: 0, action: 'application_review/17', digest },
    })
    if (!proof) throw new Error('Expected a proof')
    await subsites.reviewApplication(17, proof)
    expect(send).toHaveBeenCalledWith(
      '/api/admin/subsites/applications/17',
      body,
      {
        headers: {
          'Content-Type': 'application/json',
          'X-Security-Proof': 'test-one-use-proof',
        },
      }
    )
  }
)

it('returns no authorization when the user cancels verification', async () => {
  requestVerification.mockResolvedValue(null)
  const { result } = renderHook(useSubsiteVerification)

  await expect(
    result.current.authorize(9, 'commission_transfer', { amount_units: 100 })
  ).resolves.toBeNull()
})

it.each([
  { admin: true, path: '/api/admin/subsites/17/domains/19' },
  { admin: false, path: '/api/subsites/17/owner/domains/19' },
])('sends the domain deletion proof to $path', async ({ admin, path }) => {
  requestVerification.mockResolvedValue({ proof_token: 'domain-proof' })
  const send = vi
    .spyOn(api, 'delete')
    .mockResolvedValue({ data: { success: true } })
  const { result } = renderHook(useSubsiteVerification)
  const proof = await result.current.authorize(17, 'domain_delete/19', {})

  expect(requestVerification).toHaveBeenCalledWith({
    scope: 'subsite.domain_delete',
    context: {
      site_id: 17,
      action: 'domain_delete/19',
      digest: createHash('sha256').update('{}').digest('hex'),
    },
  })
  if (!proof) throw new Error('Expected a proof')
  await subsites.removeDomain(17, 19, admin, proof)
  expect(send).toHaveBeenCalledWith(path, {
    data: '{}',
    headers: {
      'Content-Type': 'application/json',
      'X-Security-Proof': 'domain-proof',
    },
  })
})

it('uses the main-site proof context for a personal takeover', async () => {
  const response = {
    site_id: 17,
    allowed: false,
    accepted_at: 1800000000,
    available: 0,
    held: 0,
  }
  const body = '{}'
  const digest = createHash('sha256').update(body).digest('hex')
  requestVerification.mockResolvedValue({ proof_token: 'takeover-proof' })
  const send = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: response } })
  const { result } = renderHook(useSubsiteVerification)

  const proof = await result.current.authorize(0, 'takeover_accept', {})

  expect(requestVerification).toHaveBeenCalledWith({
    scope: 'subsite.action',
    context: { site_id: 0, action: 'takeover_accept', digest },
  })
  if (!proof) throw new Error('Expected a proof')
  await expect(subsites.acceptTakeover(proof)).resolves.toEqual(response)
  expect(send).toHaveBeenCalledWith('/api/user/self/subsite-takeover', body, {
    headers: {
      'Content-Type': 'application/json',
      'X-Security-Proof': 'takeover-proof',
    },
  })
})

it.each(['site_delete', 'opening_revoke'] as const)(
  'submits %s with a proof for the selected subsite and exact request body',
  async (action) => {
    const response = {
      data: { success: true, data: { refunded_quota: 12_500_000 } },
    }
    const headers = {
      'Content-Type': 'application/json',
      'X-Security-Proof': 'removal-proof',
    }
    const { result } = renderHook(useSubsiteVerification)
    requestVerification.mockResolvedValue({ proof_token: 'removal-proof' })
    const proof = await result.current.authorize(17, action, {})
    expect(requestVerification).toHaveBeenCalledWith({
      scope: 'subsite.action',
      context: {
        site_id: 17,
        action,
        digest: createHash('sha256').update('{}').digest('hex'),
      },
    })
    if (!proof) throw new Error('Expected a proof')
    if (action === 'site_delete') {
      const send = vi.spyOn(api, 'delete').mockResolvedValue(response)
      await expect(subsites.deleteSubsite(17, proof)).resolves.toEqual(
        response.data.data
      )
      expect(send).toHaveBeenCalledWith('/api/admin/subsites/17', {
        data: '{}',
        headers,
      })
    } else {
      const send = vi.spyOn(api, 'post').mockResolvedValue(response)
      await expect(subsites.revokeOpening(17, proof)).resolves.toEqual(
        response.data.data
      )
      expect(send).toHaveBeenCalledWith(
        '/api/admin/subsites/17/revoke-opening',
        '{}',
        { headers }
      )
    }
  }
)

it('binds a recovery email proof to the intended site and user', async () => {
  const body = '{"verification_reference":"ticket-42"}'
  const digest = createHash('sha256').update(body).digest('hex')
  const response = {
    expires_at: 1800000000,
  }
  requestVerification.mockResolvedValue({ proof_token: 'recovery-proof' })
  const send = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: response } })
  const { result } = renderHook(useSubsiteVerification)

  const proof = await result.current.authorize(9, 'user_recovery/17', {
    verification_reference: 'ticket-42',
  })

  expect(requestVerification).toHaveBeenCalledWith({
    scope: 'subsite.action',
    context: { site_id: 9, action: 'user_recovery/17', digest },
  })
  if (!proof) throw new Error('Expected a proof')
  await expect(subsites.sendRecoveryEmail(9, 17, proof)).resolves.toEqual(
    response
  )
  expect(send).toHaveBeenCalledWith(
    '/api/admin/subsites/9/users/17/recovery',
    body,
    {
      headers: {
        'Content-Type': 'application/json',
        'X-Security-Proof': 'recovery-proof',
      },
    }
  )
})
