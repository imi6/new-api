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

import type {
  GroupHealthRange,
  GroupHealthResponse,
  IntelligenceCheckResponse,
  UserGroupHealthResponse,
} from './types'

export async function getGroupHealth(
  range: GroupHealthRange
): Promise<GroupHealthResponse> {
  const res = await api.get('/api/group-health', { params: { range } })
  return res.data
}

export async function getGroupHealthModels(
  group: string,
  signal?: AbortSignal
): Promise<string[]> {
  const res = await api.get<{ success: boolean; data: string[] }>(
    '/api/group-health/models',
    { params: { group }, signal, disableDuplicate: true }
  )
  return requireServerSuccess(res.data).data
}

export async function getUserGroupHealth(): Promise<UserGroupHealthResponse> {
  const res = await api.get('/api/user/self/group-health')
  return res.data
}

export async function getIntelligenceChecks(
  group: string
): Promise<IntelligenceCheckResponse> {
  const res = await api.get('/api/group-health/intelligence', {
    params: { group },
  })
  return res.data
}
