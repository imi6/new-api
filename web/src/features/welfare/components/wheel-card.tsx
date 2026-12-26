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
import { Link } from '@tanstack/react-router'
import { Gift, LoaderCircle, Ticket } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import type {
  WelfareDrawType,
  WelfareWheelStatus,
} from '@/features/welfare/api'
import { WheelGraphic } from '@/features/welfare/components/wheel-graphic'
import { WheelResultDialog } from '@/features/welfare/components/wheel-result-dialog'
import {
  useWheelDraw,
  wheelSegmentWeights,
} from '@/features/welfare/use-wheel-draw'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'

interface WheelCardProps {
  status: WelfareWheelStatus
  userId?: number
}

export function WheelCard(props: WheelCardProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const draw = useWheelDraw(props.userId)
  const [choosingChance, setChoosingChance] = useState(false)
  const noPrizePercentage = props.status.no_prize_percentage ?? 50
  const { wheel_segments, prize_labels, segment_weights } = props.status
  let segments = wheel_segments
  if (!segments?.length) {
    segments = prize_labels.length
      ? [...prize_labels.map(() => 'No prize'), ...prize_labels]
      : ['No prize', t('Prize pool is being prepared')]
  }
  const visibleSegments = draw.layout?.segments ?? segments
  const visibleWeights =
    draw.layout?.weights ?? wheelSegmentWeights(segments, segment_weights)
  const freeRemaining =
    props.status.free_draw_remaining ??
    (props.status.free_draw_available ? 1 : 0)
  const canDraw =
    props.status.enabled &&
    props.status.eligible &&
    props.status.ip_draws_remaining > 0 &&
    draw.activeChance === null &&
    !draw.pendingChance &&
    draw.result === null
  const chances: {
    type: WelfareDrawType
    label: string
    remaining: number
    variant: 'default' | 'outline'
  }[] = [
    {
      type: 'daily',
      label: t('Use daily chance'),
      remaining: freeRemaining,
      variant: 'default',
    },
    {
      type: 'invite',
      label: t('Use invitation chance'),
      remaining: props.status.invite_draw_count,
      variant: 'outline',
    },
  ]
  if (props.status.spend_tiers?.length) {
    chances.push({
      type: 'task',
      label: t('Use task chance'),
      remaining: props.status.task_draw_remaining ?? 0,
      variant: 'outline',
    })
  }
  const today = props.status.business_date
  const hasSeasonalDraws =
    today &&
    props.status.events?.some(
      (event) =>
        event.daily_draws > 0 &&
        event.start_date <= today &&
        today <= event.end_date
    )
  if (hasSeasonalDraws || (props.status.seasonal_draw_remaining ?? 0) > 0) {
    chances.push({
      type: 'seasonal',
      label: t('Use seasonal chance'),
      remaining: props.status.seasonal_draw_remaining ?? 0,
      variant: 'outline',
    })
  }
  let choiceDescription: string | undefined
  if (props.status.reason) {
    choiceDescription = t(props.status.reason)
  } else if (!chances.some((chance) => chance.remaining > 0)) {
    choiceDescription = t('No draw chances available')
  }

  function startDraw(chance: (typeof chances)[number]) {
    if (!canDraw || chance.remaining <= 0) return
    setChoosingChance(false)
    void draw.spin(chance.type)
  }

  return (
    <Card className='border-primary/15 from-primary/5 via-background overflow-hidden bg-gradient-to-br to-amber-500/5'>
      <CardHeader>
        <div className='flex items-center justify-between gap-3'>
          <div>
            <CardTitle className='flex items-center gap-2'>
              <Gift className='text-primary size-5' aria-hidden='true' />
              {t('Lucky wheel')}
            </CardTitle>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t(
                'Spin for a redemption code. Each winning code can be redeemed once.'
              )}
            </p>
          </div>
          {props.status.enabled && (
            <Badge variant='secondary'>
              {t('Win chance {{percent}}%', {
                percent: 100 - noPrizePercentage,
              })}
            </Badge>
          )}
        </div>
      </CardHeader>
      <CardContent className='grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(18rem,0.8fr)] lg:items-center'>
        <div className='relative mx-auto w-full max-w-[25rem]'>
          <WheelGraphic
            ref={draw.wheelRef}
            segments={visibleSegments.map((label) =>
              label === 'No prize' ? t('No prize') : label
            )}
            weights={visibleWeights}
          />
          <Dialog
            open={choosingChance}
            onOpenChange={setChoosingChance}
            title={t('Choose a chance to spin')}
            description={choiceDescription}
            contentClassName='sm:max-w-sm'
            trigger={
              <Button
                type='button'
                variant='ghost'
                aria-label={t('Choose a chance to spin')}
                title={t('Choose a chance to spin')}
                disabled={
                  draw.activeChance !== null ||
                  !!draw.pendingChance ||
                  draw.result !== null
                }
                className='absolute inset-0 z-30 h-full w-full cursor-pointer rounded-[1.75rem] p-0 hover:bg-transparent aria-expanded:bg-transparent dark:hover:bg-transparent'
              />
            }
          >
            <div className='grid gap-2'>
              {chances.map((chance) => (
                <Button
                  key={chance.type}
                  variant={chance.variant}
                  disabled={!canDraw || chance.remaining <= 0}
                  className='h-auto min-h-11 flex-wrap justify-between gap-x-3 px-4 py-2'
                  onClick={() => startDraw(chance)}
                >
                  {chance.label}
                  <span className='text-xs font-normal'>
                    {t('Remaining chances: {{count}}', {
                      count: chance.remaining,
                    })}
                  </span>
                </Button>
              ))}
            </div>
          </Dialog>
        </div>

        <div className='grid gap-4'>
          {props.status.daily_free_limit !== undefined &&
            props.status.daily_invite_limit !== undefined &&
            props.status.ip_daily_limit !== undefined && (
              <div className='text-muted-foreground grid gap-1 text-sm leading-6'>
                <p>
                  {t(
                    'Daily limits are {{daily}} free draws per account or email, {{invite}} invitation draws per user, and {{ip}} total draws per IP.',
                    {
                      daily: formatNumber(
                        props.status.daily_free_limit,
                        locale
                      ),
                      invite: formatNumber(
                        props.status.daily_invite_limit,
                        locale
                      ),
                      ip: formatNumber(props.status.ip_daily_limit, locale),
                    }
                  )}
                </p>
                <p>
                  {t(
                    'Invited users must make a paid top-up before spinning the wheel'
                  )}
                </p>
                <p>
                  {t(
                    'An invited main-site account older than 7 days earns its inviter one chance after making a paid top-up and using paid quota.'
                  )}
                </p>
              </div>
            )}
          <div className='grid gap-3 sm:grid-cols-3 lg:grid-cols-1'>
            <ChanceSummary
              label={t('Daily free chance')}
              value={formatNumber(freeRemaining, locale)}
            />
            <ChanceSummary
              label={t('Invitation chances')}
              value={formatNumber(props.status.invite_draw_count, locale)}
            />
            {!!props.status.spend_tiers?.length && (
              <ChanceSummary
                label={t('Task draws remaining today')}
                value={formatNumber(
                  props.status.task_draw_remaining ?? 0,
                  locale
                )}
              />
            )}
            {hasSeasonalDraws && (
              <ChanceSummary
                label={t('Seasonal chances')}
                value={formatNumber(
                  props.status.seasonal_draw_remaining ?? 0,
                  locale
                )}
              />
            )}
            <ChanceSummary
              label={t('Remaining chances from this IP today')}
              value={formatNumber(props.status.ip_draws_remaining, locale)}
            />
          </div>
          {!!props.status.next_reset_at && (
            <p className='text-muted-foreground text-sm'>
              {t('Daily limits reset at {{time}} (your local time)', {
                time: formatTimestampToDate(props.status.next_reset_at),
              })}
            </p>
          )}

          {props.status.reason && (
            <p className='border-border/70 bg-background/80 text-muted-foreground rounded-lg border p-3 text-sm'>
              {t(props.status.reason)}
            </p>
          )}

          {props.status.is_admin && (
            <div className='text-muted-foreground rounded-lg border border-dashed p-3 text-sm'>
              <div className='text-foreground flex items-center gap-2 font-medium'>
                <Ticket className='size-4' aria-hidden='true' />
                {t('Configure wheel prizes')}
              </div>
              <p className='mt-1'>
                {t(
                  'Set prize names and weights on the prize settings page, then create enabled redemption codes with matching names.'
                )}
              </p>
              <div className='mt-3 flex flex-wrap gap-2'>
                <Button size='sm' render={<Link to='/welfare-prizes' />}>
                  {t('Configure wheel prizes')}
                </Button>
                <Button
                  size='sm'
                  variant='outline'
                  render={<Link to='/redemption-codes' />}
                >
                  {t('Manage redemption codes')}
                </Button>
              </div>
            </div>
          )}

          <div className='grid gap-2 sm:grid-cols-2'>
            {chances.map((chance) => (
              <Button
                key={chance.type}
                variant={chance.variant}
                disabled={!canDraw || chance.remaining <= 0}
                onClick={() => startDraw(chance)}
              >
                {draw.activeChance === chance.type ? (
                  <LoaderCircle
                    className='motion-safe:animate-spin'
                    aria-hidden='true'
                  />
                ) : (
                  <Gift aria-hidden='true' />
                )}
                {draw.activeChance === chance.type
                  ? t('Spinning…')
                  : chance.label}
              </Button>
            ))}
          </div>

          {draw.pendingChance && !draw.activeChance && !draw.result && (
            <div
              className='space-y-2 rounded-lg border p-3 text-sm'
              role='status'
            >
              <p>
                {draw.checkingResult
                  ? t('Checking your last draw')
                  : t(
                      'The last result is unconfirmed. Retry to resume the same draw.'
                    )}
              </p>
              {!draw.checkingResult && (
                <Button
                  variant='outline'
                  size='sm'
                  onClick={() => {
                    if (draw.pendingChance) void draw.spin(draw.pendingChance)
                  }}
                >
                  {t('Retry this draw')}
                </Button>
              )}
            </div>
          )}

          {draw.result && (
            <WheelResultDialog
              result={draw.result}
              onClose={draw.closeResult}
            />
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function ChanceSummary(props: { label: string; value: string }) {
  return (
    <div className='bg-background/80 rounded-lg border p-3'>
      <div className='text-muted-foreground text-xs'>{props.label}</div>
      <div className='mt-1 font-semibold tabular-nums'>{props.value}</div>
    </div>
  )
}
