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

export const WELFARE_WHEEL_QUERY_KEY = ['welfare', 'wheel'] as const

export interface WelfareDrawHistoryItem {
  draw_type: 'daily' | 'invite'
  prize_name: string
  prize_quota: number
  redemption_code: string
  won: boolean
  created_at: number
}

export interface WelfareWheelStatus {
  enabled: boolean
  eligible: boolean
  reason: string
  registration_days: number
  required_registration_days: number
  paid_recharge_quota: number
  required_recharge_quota: number
  free_draw_available: boolean
  invite_draw_count: number
  ip_draws_remaining: number
  is_admin: boolean
  prize_labels: string[]
  history: WelfareDrawHistoryItem[]
}

export interface WelfareWheelDrawResult {
  draw_type: 'daily' | 'invite'
  won: boolean
  prize_name: string
  prize_quota: number
  redemption_code: string
  segment_index: number
  segments: string[]
}

export async function getWelfareWheelStatus(
  signal?: AbortSignal
): Promise<WelfareWheelStatus> {
  const response = await api.get('/api/user/welfare/wheel', { signal })
  return requireServerSuccess(response.data).data
}

export async function drawWelfareWheel(
  type: WelfareWheelDrawResult['draw_type']
): Promise<WelfareWheelDrawResult> {
  const response = await api.post('/api/user/welfare/wheel', { type })
  return requireServerSuccess(response.data).data
}
