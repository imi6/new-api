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
import { useSecureVerification } from '@/features/auth/secure-verification'
import type {
  RequestVerificationOptions,
  SubsiteProofScope,
} from '@/features/auth/secure-verification/types'

import type { SubsiteProof } from '../api'

export function useSubsiteVerification() {
  const verification = useSecureVerification()

  async function authorize(
    siteId: number,
    action: string,
    input: object,
    prompt?: Pick<RequestVerificationOptions, 'title' | 'description'>
  ): Promise<SubsiteProof | null> {
    const body = JSON.stringify(input)
    const bytes = await crypto.subtle.digest(
      'SHA-256',
      new TextEncoder().encode(body)
    )
    const digest = Array.from(new Uint8Array(bytes), (byte) =>
      byte.toString(16).padStart(2, '0')
    ).join('')
    let scope: SubsiteProofScope = 'subsite.action'
    if (action === 'application_fee') {
      scope = 'subsite.application_fee'
    } else if (action.startsWith('application_review/')) {
      scope = 'subsite.application_review'
    } else if (action.startsWith('domain_delete/')) {
      scope = 'subsite.domain_delete'
    }
    const result = await verification.requestVerification({
      ...prompt,
      scope,
      context: { site_id: siteId, action, digest },
    })
    return result ? { body, token: result.proof_token } : null
  }

  return {
    authorize,
    dialogProps: verification.dialogProps,
    isActive: verification.isActive,
  }
}
