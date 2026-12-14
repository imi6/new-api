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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { handleServerError } from '@/lib/handle-server-error'

import {
  drawWelfareWheel,
  WELFARE_WHEEL_QUERY_KEY,
  type WelfareWheelDrawResult,
} from './api'

type Chance = WelfareWheelDrawResult['draw_type']
type Layout = { segments: string[]; weights: number[] }

function animateWheel(
  wheel: SVGSVGElement,
  from: number,
  to: number,
  timing: KeyframeAnimationOptions
) {
  try {
    return wheel.animate(
      [{ transform: `rotate(${from}deg)` }, { transform: `rotate(${to}deg)` }],
      timing
    )
  } catch {
    // 不支持动画的浏览器也要正常发送抽奖请求、展示已发放的奖品。
    return null
  }
}

export function wheelSegmentWeights(segments: string[], weights?: number[]): number[] {
  if (
    weights?.length === segments.length &&
    weights.every((weight) => Number.isFinite(weight) && weight >= 0) &&
    weights.some((weight) => weight > 0)
  ) {
    return weights
  }
  return segments.map(() => 1)
}

export function useWheelDraw() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const mutation = useMutation({
    mutationFn: drawWelfareWheel,
    retry: false,
    meta: { errorToast: false },
  })
  const wheelRef = useRef<SVGSVGElement>(null)
  const animation = useRef<Animation | null>(null)
  const restingAngle = useRef(0)
  const locked = useRef(false)
  const [activeChance, setActiveChance] = useState<Chance | null>(null)
  const [layout, setLayout] = useState<Layout | null>(null)
  const [result, setResult] = useState<WelfareWheelDrawResult | null>(null)

  useEffect(() => () => animation.current?.cancel(), [])

  async function spin(chance: Chance) {
    const wheel = wheelRef.current
    if (!wheel || locked.current) return
    locked.current = true
    setActiveChance(chance)
    setLayout(null)
    setResult(null)
    const motion = window.matchMedia?.('(prefers-reduced-motion: reduce)')
    const start = restingAngle.current
    const animate = typeof wheel.animate === 'function' && !motion?.matches
    try {
      if (animate) {
        animation.current = animateWheel(wheel, start, start + 360, {
          duration: 600,
          iterations: Infinity,
        })
      }
      const draw = await mutation.mutateAsync(chance)
      if (wheel !== wheelRef.current) return
      let segments = draw.segments ?? []
      let weights = wheelSegmentWeights(segments, draw.segment_weights)
      let index = draw.segment_index
      if (!weights[index]) {
        segments = [draw.won ? draw.prize_name : 'No prize']
        weights = [1]
        index = 0
      }
      setLayout({ segments, weights })

      // 指针朝上，停点按服务端返回的扇区宽度和索引计算。
      const total = weights.reduce((sum, weight) => sum + weight, 0)
      const before = weights.slice(0, index).reduce((sum, weight) => sum + weight, 0)
      const target = 360 - ((before + weights[index] / 2) * 360) / total
      const progress = animation.current?.effect?.getComputedTiming().progress ?? 0
      const current = start + progress * 360
      animation.current?.cancel()
      restingAngle.current = target
      wheel.style.transform = `rotate(${target}deg)`
      if (animate && !motion?.matches) {
        const distance = 720 + ((target - (current % 360) + 360) % 360)
        const landing = animateWheel(wheel, current, current + distance, {
          duration: 3000,
          easing: 'cubic-bezier(0.18, 0.55, 0.25, 1)',
        })
        animation.current = landing
        // 离开页面时清理动画也会结束等待，开奖结果仍可在历史记录中查看。
        await landing?.finished.catch(() => {})
      }
      if (wheel === wheelRef.current) setResult(draw)
    } catch (error) {
      if (wheel === wheelRef.current) handleServerError(error, t('Failed to spin the wheel'))
    } finally {
      animation.current?.cancel()
      animation.current = null
      try {
        await client.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY })
      } finally {
        locked.current = false
        if (wheel === wheelRef.current) setActiveChance(null)
      }
    }
  }

  return { wheelRef, activeChance, spin, layout, result, closeResult: () => setResult(null) }
}
