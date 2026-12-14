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
export const MAX_SPEND_TIERS = 32

export interface SpendTierDraft {
  key: string
  threshold_usd: string
  draws: string
}

export function validSpendTiers(tiers: SpendTierDraft[]) {
  let previous = 0
  let rewards = 0
  if (tiers.length > MAX_SPEND_TIERS) return false
  for (const tier of tiers) {
    const threshold = Number(tier.threshold_usd)
    const draws = Number(tier.draws)
    if (
      !/^\d+(?:\.\d{1,2})?$/.test(tier.threshold_usd) ||
      !Number.isFinite(threshold) ||
      threshold <= previous ||
      !/^\d+$/.test(tier.draws) ||
      !Number.isSafeInteger(draws) ||
      draws <= 0
    ) {
      return false
    }
    rewards += draws
    previous = threshold
  }
  return rewards <= 10000
}
