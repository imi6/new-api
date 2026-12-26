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

export type WelfareDrawType = 'daily' | 'invite' | 'task' | 'seasonal'

export interface WelfareSpendTier {
  threshold_usd: string
  draws: number
}

export interface WelfareEvent {
  id: string
  title: string
  start_date: string
  end_date: string
  daily_draws: number
}

export interface WelfareDrawHistoryItem {
  id?: number
  draw_type: WelfareDrawType
  prize_name: string
  prize_quota: number
  redemption_code: string
  won: boolean
  created_at: number
}

export interface WelfareWheelStatus {
  enabled: boolean
  paused?: boolean
  eligible: boolean
  reason: string
  registration_days: number
  required_registration_days: number
  paid_recharge_quota: number
  required_recharge_quota: number
  free_draw_available: boolean
  daily_free_limit?: number
  daily_invite_limit?: number
  free_draw_remaining?: number
  invite_draw_count: number
  spend_tiers?: (WelfareSpendTier & { threshold_quota: number })[]
  daily_spend_quota?: number
  task_draw_remaining?: number
  task_draw_earned?: number
  seasonal_draw_remaining?: number
  business_date?: string
  next_reset_at?: number
  events?: WelfareEvent[]
  ip_daily_limit?: number
  ip_draws_remaining: number
  is_admin: boolean
  no_prize_percentage?: number
  prize_labels: string[]
  wheel_segments?: string[]
  segment_weights?: number[]
  history: WelfareDrawHistoryItem[]
}

export interface WelfareWheelDrawResult {
  draw_id?: number
  draw_type: WelfareDrawType
  won: boolean
  prize_name: string
  prize_quota: number
  redemption_code: string
  segment_index: number
  segments: string[]
  segment_weights?: number[]
}

export interface WelfareWheelPrizeSetting extends WelfareWheelPrizeInput {
  stock_count: number
  legacy_stock_count?: number
}

export interface WelfareWheelPrizeInput {
  name: string
  weight: number
  enabled: boolean
  manual_codes?: string[]
  redemption_ids?: number[]
}

interface WelfareWheelPrizeAdminInput {
  no_prize_percentage: number
  required_registration_days: number
  required_recharge_usd: string
  daily_free_limit: number
  daily_invite_limit: number
  spend_tiers?: WelfareSpendTier[]
  events?: WelfareEvent[]
  prizes: WelfareWheelPrizeInput[]
}

export interface WelfareWheelPrizeAdminConfig extends WelfareWheelPrizeAdminInput {
  paused?: boolean
  prizes: WelfareWheelPrizeSetting[]
}

export async function getWelfareWheelStatus(
  signal?: AbortSignal
): Promise<WelfareWheelStatus> {
  const response = await api.get('/api/user/welfare/wheel', { signal })
  return requireServerSuccess(response.data).data
}

export async function drawWelfareWheel(
  type: WelfareDrawType,
  requestId: string
): Promise<WelfareWheelDrawResult> {
  const response = await api.post(
    '/api/user/welfare/wheel',
    { type, request_id: requestId },
    { skipErrorHandler: true, skipBusinessError: true }
  )
  const result = requireServerSuccess(response.data).data
  if (result?.draw_type !== type) throw new Error('Invalid wheel draw response')
  return result
}

export async function getWelfareWheelDrawResult(
  requestId: string,
  signal?: AbortSignal
): Promise<WelfareWheelDrawResult | null> {
  const response = await api.get('/api/user/welfare/wheel/result', {
    params: { request_id: requestId },
    signal,
    skipErrorHandler: true,
    skipBusinessError: true,
  })
  return requireServerSuccess(response.data).data
}

export async function getAdminWelfareWheelPrizes(
  signal?: AbortSignal
): Promise<WelfareWheelPrizeAdminConfig> {
  const response = await api.get('/api/welfare/admin/prizes', { signal })
  return requireServerSuccess(response.data).data
}

export async function saveAdminWelfareWheelPrizes(
  config: WelfareWheelPrizeAdminInput
): Promise<void> {
  const response = await api.put('/api/welfare/admin/prizes', config)
  requireServerSuccess(response.data)
}

export async function setAdminWelfareWheelPaused(
  paused: boolean
): Promise<void> {
  const response = await api.put('/api/welfare/admin/prizes', { paused })
  requireServerSuccess(response.data)
}
