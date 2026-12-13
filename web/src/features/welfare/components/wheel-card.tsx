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
import { WheelGraphic } from '@/features/welfare/components/wheel-graphic'
import { handleServerError } from '@/lib/handle-server-error'
import { formatQuota } from '@/lib/format'

interface WheelCardProps {
  status: WelfareWheelStatus
}

export function WheelCard(props: WheelCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const noPrizePercentage = props.status.no_prize_percentage ?? 50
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

      const nextSegments = drawResult.segments?.length
        ? drawResult.segments.map((segment) =>
            segment === 'No prize' ? t('No prize') : segment
          )
        : [t('No prize')]
      const nextWeights =
        drawResult.segment_weights?.length === nextSegments.length
          ? drawResult.segment_weights
          : nextSegments.map(() => 1)
      const normalizedResult = {
        ...drawResult,
        segment_weights: nextWeights,
      }
      setSegments(nextSegments)
      setResult(normalizedResult)

      const totalWeight = nextWeights.reduce(
        (total, weight) => total + weight,
        0
      )
      const weightBefore = nextWeights
        .slice(0, drawResult.segment_index)
        .reduce((total, weight) => total + weight, 0)
      const selectedWeight = nextWeights[drawResult.segment_index]
      const targetAngle =
        360 - ((weightBefore + selectedWeight / 2) * 360) / totalWeight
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
    if (props.status.wheel_segments?.length > 0) {
      return props.status.wheel_segments.map((segment) =>
        segment === 'No prize' ? t('No prize') : segment
      )
    }
    if (props.status.prize_labels.length > 0) {
      return [
        ...props.status.prize_labels.map(() => t('No prize')),
        ...props.status.prize_labels,
      ]
    }
    return [t('No prize'), t('Prize pool is being prepared')]
  }, [props.status.wheel_segments, segments, t])
  const visibleWeights = useMemo(() => {
    if (segments.length > 0 && result) return result.segment_weights
    if (props.status.segment_weights?.length === visibleSegments.length) {
      return props.status.segment_weights
    }
    return visibleSegments.map(() => 1)
  }, [props.status.segment_weights, result, segments.length, visibleSegments])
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
          <Badge variant='secondary'>
            {t('Win chance {{percent}}%', {
              percent: 100 - noPrizePercentage,
            })}
          </Badge>
        </div>
      </CardHeader>
      <CardContent className='grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(18rem,0.8fr)] lg:items-center'>
        <div className='mx-auto w-full max-w-[25rem]'>
          <WheelGraphic
            segments={visibleSegments}
            weights={visibleWeights}
            rotation={rotation}
          />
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
                {t('Configure wheel prizes')}
              </div>
              <p className='mt-1'>
                {t(
                  'Set prize names and weights on the prize settings page, then create enabled redemption codes with matching names.'
                )}
              </p>
              <div className='mt-3 flex flex-wrap gap-2'>
                <Button asChild size='sm'>
                  <Link to='/welfare-prizes'>{t('Configure wheel prizes')}</Link>
                </Button>
                <Button asChild size='sm' variant='outline'>
                  <Link to='/redemption-codes'>{t('Manage redemption codes')}</Link>
                </Button>
              </div>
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
                  <code className='min-w-0 max-w-full break-all rounded bg-muted px-2 py-1 text-sm'>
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
                  {result.prize_quota > 0 && (
                    <Button asChild size='sm' variant='ghost'>
                      <Link to='/wallet'>{t('Go to wallet to redeem')}</Link>
                    </Button>
                  )}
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
