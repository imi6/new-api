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
import type { ApiResponse } from '@/features/auth/types'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { PricingData } from './types'

// ----------------------------------------------------------------------------
// Pricing APIs
// ----------------------------------------------------------------------------

// Get model pricing data
export async function getPricing(): Promise<PricingData> {
  const res = await api.get('/api/pricing')
  return res.data
}

type GroupPriceAlert = {
  id: number
  group_name: string
  display_name: string
  old_ratio: number
  new_ratio: number
  created_at: number
  read: boolean
}

type GroupWatchOverview = {
  groups: string[]
  events: GroupPriceAlert[]
  unread_count: number
}

const groupWatchesPath = '/api/user/self/group-watches'

export async function getGroupWatches(signal: AbortSignal) {
  const res = await api.get<ApiResponse & { data: GroupWatchOverview }>(
    groupWatchesPath,
    {
      signal,
      disableDuplicate: true,
    }
  )
  return requireServerSuccess(res.data).data
}

export async function setGroupWatch(input: {
  group_name: string
  enabled: boolean
}) {
  requireServerSuccess((await api.post(groupWatchesPath, input)).data)
}

export async function markGroupPriceAlertsRead() {
  requireServerSuccess((await api.post(`${groupWatchesPath}/read`, {})).data)
}
