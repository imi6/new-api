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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { handleServerError } from '@/lib/handle-server-error'
import { getServerErrorSources } from '@/lib/server-error-message'

import {
  drawWelfareWheel,
  getWelfareWheelDrawResult,
  WELFARE_WHEEL_QUERY_KEY,
  type WelfareWheelDrawResult,
} from './api'
import {
  WELFARE_DRAW_LEDGER_QUERY_KEY,
  WELFARE_PRIZES_QUERY_KEY,
} from './records-api'

type Chance = WelfareWheelDrawResult['draw_type']
type Layout = { segments: string[]; weights: number[] }
type PendingDraw = { id: string; chance: Chance }

function readPendingDraw(storageKey: string | null): PendingDraw | null {
  if (!storageKey) return null
  try {
    const value = JSON.parse(sessionStorage.getItem(storageKey) ?? 'null')
    if (
      value &&
      typeof value.id === 'string' &&
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(
        value.id
      ) &&
      ['daily', 'invite', 'task', 'seasonal'].includes(value.chance)
    ) {
      return { id: value.id, chance: value.chance }
    }
  } catch {
    // 存储不可用时，在当前页面内仍允许重试同一次抽奖。
  }
  return null
}

function savePendingDraw(storageKey: string | null, draw: PendingDraw | null) {
  if (!storageKey) return
  try {
    if (draw) sessionStorage.setItem(storageKey, JSON.stringify(draw))
    else sessionStorage.removeItem(storageKey)
  } catch {
    // 不在浏览器存储中保存兑换码或开奖结果。
  }
}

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

export function wheelSegmentWeights(
  segments: string[],
  weights?: number[]
): number[] {
  if (
    weights?.length === segments.length &&
    weights.every((weight) => Number.isFinite(weight) && weight >= 0) &&
    weights.some((weight) => weight > 0)
  ) {
    return weights
  }
  return segments.map(() => 1)
}

function wheelLanding(
  draw: WelfareWheelDrawResult
): Layout & { target: number } {
  let segments = draw.segments ?? []
  let weights = wheelSegmentWeights(segments, draw.segment_weights)
  let index = draw.segment_index
  if (!weights[index]) {
    segments = [draw.won ? draw.prize_name : 'No prize']
    weights = [1]
    index = 0
  }
  const total = weights.reduce((sum, weight) => sum + weight, 0)
  const before = weights
    .slice(0, index)
    .reduce((sum, weight) => sum + weight, 0)
  return {
    segments,
    weights,
    target: 360 - ((before + weights[index] / 2) * 360) / total,
  }
}

export function useWheelDraw(userId?: number) {
  const storageKey = userId ? `welfare-wheel-pending:${userId}` : null
  const { t } = useTranslation()
  const client = useQueryClient()
  const mutation = useMutation({
    mutationFn: (draw: PendingDraw) => drawWelfareWheel(draw.chance, draw.id),
    networkMode: 'always',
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
  const [pending, setPending] = useState(() => readPendingDraw(storageKey))

  const recovery = useQuery({
    queryKey: ['welfare', 'draw-result', userId, pending?.id],
    queryFn: ({ signal }) =>
      pending ? getWelfareWheelDrawResult(pending.id, signal) : null,
    enabled: pending !== null && activeChance === null && result === null,
    retry: false,
    gcTime: 0,
    networkMode: 'always',
    meta: { errorToast: false },
  })
  const visibleResult = result ?? recovery.data ?? null
  const restoredLayout =
    !layout && visibleResult ? wheelLanding(visibleResult) : null
  const restoredAngle = restoredLayout?.target

  useEffect(() => () => animation.current?.cancel(), [])
  useEffect(() => {
    if (restoredAngle !== undefined && wheelRef.current) {
      restingAngle.current = restoredAngle
      wheelRef.current.style.transform = `rotate(${restoredAngle}deg)`
    }
  }, [restoredAngle])

  async function spin(chance: Chance) {
    const wheel = wheelRef.current
    if (
      !wheel ||
      locked.current ||
      visibleResult ||
      (pending && pending.chance !== chance)
    ) {
      return
    }
    const drawRequest = pending ?? { id: crypto.randomUUID(), chance }
    locked.current = true
    savePendingDraw(storageKey, drawRequest)
    setPending(drawRequest)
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
      const draw = await mutation.mutateAsync(drawRequest)
      if (wheel !== wheelRef.current) return
      const { segments, weights, target } = wheelLanding(draw)
      setLayout({ segments, weights })

      // 指针朝上，停点按服务端返回的扇区宽度和索引计算。
      const progress =
        animation.current?.effect?.getComputedTiming().progress ?? 0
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
      // 普通业务拒绝也先查询结果。只有服务端明确返回未开奖才释放本次编号。
      if (
        wheel === wheelRef.current &&
        getServerErrorSources(error).some(
          (source) =>
            source.success === false && typeof source.message_key === 'string'
        )
      ) {
        try {
          const settled = await getWelfareWheelDrawResult(drawRequest.id)
          if (wheel === wheelRef.current) {
            if (settled) setResult(settled)
            else if (settled === null) {
              savePendingDraw(storageKey, null)
              setPending(null)
              handleServerError(error, t('Failed to spin the wheel'))
            }
          }
        } catch {
          // 状态仍不明，保留同一个编号供再次查询或重试。
        }
      }
    } finally {
      animation.current?.cancel()
      animation.current = null
      try {
        await Promise.all([
          client.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY }),
          client.invalidateQueries({ queryKey: WELFARE_PRIZES_QUERY_KEY }),
          client.invalidateQueries({ queryKey: WELFARE_DRAW_LEDGER_QUERY_KEY }),
        ])
      } finally {
        locked.current = false
        if (wheel === wheelRef.current) setActiveChance(null)
      }
    }
  }

  return {
    wheelRef,
    activeChance,
    spin,
    layout: layout ?? restoredLayout,
    result: visibleResult,
    pendingChance: pending?.chance,
    checkingResult: recovery.isFetching,
    closeResult: () => {
      savePendingDraw(storageKey, null)
      setPending(null)
      setResult(null)
    },
  }
}
