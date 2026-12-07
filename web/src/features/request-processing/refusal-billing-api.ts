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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { RefusalConfig } from './lib/refusal-billing'

export const refusalBillingQueryKey = [
  'request-processing',
  'claude-refusal',
] as const
const endpoint = '/api/request_plugin/claude_refusal'

type Response = { success: boolean; message: string; data: RefusalConfig }

export async function getRefusalBilling(signal: AbortSignal) {
  const { data } = await api.get<Response>(endpoint, { signal })
  return requireServerSuccess(data).data
}

export async function saveRefusalBilling(config: RefusalConfig) {
  const { data } = await api.put<Response>(endpoint, config)
  return requireServerSuccess(data).data
}
