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

import type { WelfareDrawHistoryItem, WelfareDrawType } from './api'

export const WELFARE_PRIZES_QUERY_KEY = ['welfare', 'prizes'] as const
export const WELFARE_DRAW_LEDGER_QUERY_KEY = ['welfare', 'draw-ledger'] as const

export type WelfareRedemptionStatus =
  | ''
  | 'available'
  | 'redeemed'
  | 'external'
  | 'unavailable'

export interface WelfarePrizeRecord extends WelfareDrawHistoryItem {
  id: number
  redemption_status: Exclude<WelfareRedemptionStatus, ''>
}

export interface WelfareDrawLedgerRow extends Omit<
  WelfarePrizeRecord,
  'redemption_code' | 'redemption_status'
> {
  user_id: number
  redemption_status: WelfareRedemptionStatus
}

export interface WelfareRecordsPage<T> {
  items: T[]
  page: number
  page_size: number
  total: number
}

export interface WelfareDrawLedgerFilters {
  start_date?: string
  end_date?: string
  user_id?: string
  draw_type?: WelfareDrawType
  prize_name?: string
}

interface WelfareDrawLedgerPage {
  records: WelfareRecordsPage<WelfareDrawLedgerRow>
  participants: number
  draws: number
  awarded: number
  redeemed: number
}

export async function getWelfarePrizes(
  page: number,
  pageSize: number,
  signal: AbortSignal
): Promise<WelfareRecordsPage<WelfarePrizeRecord>> {
  const response = await api.get('/api/user/welfare/wheel/prizes', {
    params: { p: page, page_size: pageSize },
    signal,
  })
  return requireServerSuccess(response.data).data
}

export async function redeemWelfarePrize(
  prizeId: number
): Promise<{ quota: number }> {
  const response = await api.post(
    `/api/user/welfare/wheel/prizes/${prizeId}/redeem`
  )
  return requireServerSuccess(response.data).data
}

export async function getWelfareDrawLedger(
  page: number,
  pageSize: number,
  filters: WelfareDrawLedgerFilters,
  signal: AbortSignal
): Promise<WelfareDrawLedgerPage> {
  const response = await api.get('/api/welfare/admin/prizes/draws', {
    params: { p: page, page_size: pageSize, ...filters },
    signal,
  })
  return requireServerSuccess(response.data).data
}
