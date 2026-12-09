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
import { Link } from '@tanstack/react-router'
import { Gift, LoaderCircle, Ticket } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { drawWelfareWheel, WELFARE_WHEEL_QUERY_KEY } from '@/features/welfare/api'
import type {
  WelfareWheelDrawResult,
  WelfareWheelStatus,
} from '@/features/welfare/api'
import { handleServerError } from '@/lib/handle-server-error'
import { formatQuota } from '@/lib/format'

const WHEEL_COLORS = [
  'var(--primary)',
  'var(--chart-2)',
  'var(--chart-3)',
  'var(--chart-4)',
  'var(--chart-5)',
  'var(--accent)',
]

interface WheelCardProps {
  status: WelfareWheelStatus
}

export function WheelCard(props: WheelCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [segments, setSegments] = useState<string[]>([])
  const [rotation, setRotation] = useState(0)
  const [isSpinning, setIsSpinning] = useState(false)
  const [result, setResult] = useState<WelfareWheelDrawResult | null>(null)
  const spinTimeout = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (spinTimeout.current !== null) {
        window.clearTimeout(spinTimeout.current)
      }
    }
  }, [])

  const drawMutation = useMutation({
    mutationFn: drawWelfareWheel,
    onSuccess: (drawResult) => {
      setIsSpinning(true)
      if (spinTimeout.current !== null) {
        window.clearTimeout(spinTimeout.current)
      }
      spinTimeout.current = window.setTimeout(
        () => {
          setIsSpinning(false)
          spinTimeout.current = null
        },
        window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 6500
      )

      const nextSegments = drawResult.segments.length
        ? drawResult.segments.map((segment) =>
            segment === 'No prize' ? t('No prize') : segment
          )
        : [t('No prize')]
      setSegments(nextSegments)
      setResult(drawResult)

      const segmentAngle = 360 / nextSegments.length
      const targetAngle =
        360 - ((drawResult.segment_index + 0.5) * segmentAngle) % 360
      setRotation((currentRotation) => {
        const currentAngle = ((currentRotation % 360) + 360) % 360
        const alignment = (targetAngle - currentAngle + 360) % 360
        return currentRotation + 6 * 360 + alignment
      })

      void queryClient.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY })
    },
    onError: (error) => {
      void queryClient.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY })
      handleServerError(error, t('Failed to spin the wheel'))
    },
  })

  const visibleSegments = useMemo(() => {
    if (segments.length > 0) return segments
    if (props.status.prize_labels.length > 0) {
      return [
        ...props.status.prize_labels.map(() => t('No prize')),
        ...props.status.prize_labels,
      ]
    }
    return [t('No prize'), t('Prize pool is being prepared')]
  }, [props.status.prize_labels, segments, t])
  const sectorAngle = 360 / visibleSegments.length
  const gradient = visibleSegments
    .map((_, index) => {
      const start = index * sectorAngle
      const end = (index + 1) * sectorAngle
      return `${WHEEL_COLORS[index % WHEEL_COLORS.length]} ${start}deg ${end}deg`
    })
    .join(', ')
  const canDraw =
    props.status.enabled &&
    props.status.eligible &&
    props.status.ip_draws_remaining > 0

  function handleDraw(type: WelfareWheelDrawResult['draw_type']) {
    setResult(null)
    drawMutation.mutate(type)
  }

  return (
    <Card className='overflow-hidden border-primary/15 bg-gradient-to-br from-primary/5 via-background to-amber-500/5'>
      <CardHeader>
        <div className='flex items-center justify-between gap-3'>
          <div>
            <CardTitle className='flex items-center gap-2'>
              <Gift className='size-5 text-primary' aria-hidden='true' />
              {t('Lucky wheel')}
            </CardTitle>
            <p className='mt-1 text-sm text-muted-foreground'>
              {t('Spin for a redemption code. Each winning code can be redeemed once.')}
            </p>
          </div>
          <Badge variant='secondary'>{t('50% chance to win')}</Badge>
        </div>
      </CardHeader>
      <CardContent className='grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(18rem,0.8fr)] lg:items-center'>
        <div className='mx-auto w-full max-w-[23rem]'>
          <div className='relative mx-auto aspect-square w-full rounded-full border-[10px] border-amber-400/70 bg-background p-2 shadow-[0_16px_48px_-20px_rgba(245,158,11,0.55)]'>
            <div
              aria-label={t('Lucky wheel with {{count}} prize sections', {
                count: visibleSegments.length,
              })}
              className='relative size-full rounded-full border border-black/10 transition-transform duration-[6500ms] ease-[cubic-bezier(0.12,0.72,0.08,1)] motion-reduce:transition-none'
              role='img'
              style={{
                background: `conic-gradient(${gradient})`,
                transform: `rotate(${rotation}deg)`,
              }}
            >
              {visibleSegments.map((label, index) => {
                const centerAngle = (index + 0.5) * sectorAngle
                return (
                  <span
                    aria-hidden='true'
                    className='absolute left-1/2 top-1/2 w-[38%] -translate-x-1/2 -translate-y-1/2 text-center text-[10px] font-semibold leading-tight text-white drop-shadow sm:text-xs'
                    key={`${index}-${label}`}
                    style={{
                      transform: `translate(-50%, -50%) rotate(${centerAngle}deg) translateY(-${visibleSegments.length > 8 ? '6.3rem' : '6.7rem'}) rotate(-${centerAngle}deg)`,
                    }}
                  >
                    {label}
                  </span>
                )
              })}
              <div className='absolute left-1/2 top-1/2 z-10 grid size-16 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full border-4 border-background bg-amber-400 text-amber-950 shadow-md'>
                <Gift className='size-7' aria-hidden='true' />
              </div>
            </div>
            <div className='absolute -top-2 left-1/2 z-20 -translate-x-1/2 border-x-[13px] border-t-[24px] border-x-transparent border-t-rose-500 drop-shadow' />
          </div>
        </div>

        <div className='grid gap-4'>
          <p className='text-sm leading-6 text-muted-foreground'>
            {t(
            'One free chance per account or email each day. An invited main-site account older than 7 days that has used paid quota adds one chance. Each IP can draw up to two times a day.'
            )}
          </p>
          <div className='grid gap-3 sm:grid-cols-3 lg:grid-cols-1'>
            <ChanceSummary
              label={t('Daily free chance')}
              value={
                props.status.free_draw_available
                  ? t('Available')
                  : t('Used today')
              }
            />
            <ChanceSummary
              label={t('Invitation chances')}
              value={String(props.status.invite_draw_count)}
            />
            <ChanceSummary
              label={t('Remaining chances from this IP today')}
              value={String(props.status.ip_draws_remaining)}
            />
          </div>

          {props.status.reason && (
            <p className='rounded-lg border border-border/70 bg-background/80 p-3 text-sm text-muted-foreground'>
              {t(props.status.reason)}
            </p>
          )}

          {props.status.is_admin && (
            <div className='rounded-lg border border-dashed p-3 text-sm text-muted-foreground'>
              <div className='flex items-center gap-2 font-medium text-foreground'>
                <Ticket className='size-4' aria-hidden='true' />
                {t('Prepare wheel prizes')}
              </div>
              <p className='mt-1'>
                {t(
                  'Create enabled redemption codes with the name prefix {{prefix}}. The text after the prefix is the prize name. Each code is assigned to one winner.',
                  { prefix: '转盘奖品:' }
                )}
              </p>
              <Button asChild className='mt-3' size='sm' variant='outline'>
                <Link to='/redemption-codes'>{t('Manage redemption codes')}</Link>
              </Button>
            </div>
          )}

          <div className='grid gap-2 sm:grid-cols-2'>
            <Button
              disabled={
                !canDraw ||
                !props.status.free_draw_available ||
                isSpinning ||
                drawMutation.isPending
              }
              onClick={() => handleDraw('daily')}
            >
              {drawMutation.isPending ? (
                <LoaderCircle className='animate-spin' aria-hidden='true' />
              ) : (
                <Gift aria-hidden='true' />
              )}
              {t('Use daily chance')}
            </Button>
            <Button
              disabled={
                !canDraw ||
                props.status.invite_draw_count <= 0 ||
                isSpinning ||
                drawMutation.isPending
              }
              onClick={() => handleDraw('invite')}
              variant='outline'
            >
              {drawMutation.isPending ? (
                <LoaderCircle className='animate-spin' aria-hidden='true' />
              ) : (
                <Gift aria-hidden='true' />
              )}
              {t('Use invitation chance')}
            </Button>
          </div>

          {result && (
            <div
              aria-live='polite'
              className='rounded-xl border border-primary/20 bg-background p-4'
            >
              <div className='font-semibold'>
                {result.won ? t('You won {{prize}}', { prize: result.prize_name }) : t('No prize this time')}
              </div>
              {result.won && (
                <div className='mt-2 flex flex-wrap items-center gap-2'>
                  <code className='rounded bg-muted px-2 py-1 text-sm'>
                    {result.redemption_code}
                  </code>
                  <CopyButton
                    aria-label={t('Copy redemption code')}
                    value={result.redemption_code}
                    variant='outline'
                    size='sm'
                  >
                    {t('Copy code')}
                  </CopyButton>
                  <Button asChild size='sm' variant='ghost'>
                    <Link to='/wallet'>{t('Go to wallet to redeem')}</Link>
                  </Button>
                </div>
              )}
              {result.won && result.prize_quota > 0 && (
                <p className='mt-2 text-xs text-muted-foreground'>
                  {t('Prize value')}: {formatQuota(result.prize_quota)}
                </p>
              )}
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function ChanceSummary(props: { label: string; value: string }) {
  return (
    <div className='rounded-lg border bg-background/80 p-3'>
      <div className='text-xs text-muted-foreground'>{props.label}</div>
      <div className='mt-1 font-semibold tabular-nums'>{props.value}</div>
    </div>
  )
}
