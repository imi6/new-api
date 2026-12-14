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
import type { WelfareWheelStatus } from '@/features/welfare/api'
import { WheelGraphic } from '@/features/welfare/components/wheel-graphic'
import { WheelResultDialog } from '@/features/welfare/components/wheel-result-dialog'
import { useWheelDraw, wheelSegmentWeights } from '@/features/welfare/use-wheel-draw'

interface WheelCardProps {
  status: WelfareWheelStatus
}

export function WheelCard(props: WheelCardProps) {
  const { t } = useTranslation()
  const draw = useWheelDraw()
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
  const visibleWeights = draw.layout?.weights ?? wheelSegmentWeights(segments, segment_weights)
  const canDraw =
    props.status.enabled &&
    props.status.eligible &&
    props.status.ip_draws_remaining > 0 &&
    draw.activeChance === null &&
    draw.result === null
  const chances = [
    {
      type: 'daily',
      label: t('Use daily chance'),
      remaining: props.status.free_draw_available ? 1 : 0,
      variant: 'default',
    },
    {
      type: 'invite',
      label: t('Use invitation chance'),
      remaining: props.status.invite_draw_count,
      variant: 'outline',
    },
  ] as const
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
                disabled={draw.activeChance !== null || draw.result !== null}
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
                    {t('Remaining chances: {{count}}', { count: chance.remaining })}
                  </span>
                </Button>
              ))}
            </div>
          </Dialog>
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
                <Button size='sm' render={<Link to='/welfare-prizes' />}>
                  {t('Configure wheel prizes')}
                </Button>
                <Button size='sm' variant='outline' render={<Link to='/redemption-codes' />}>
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
                  <LoaderCircle className='motion-safe:animate-spin' aria-hidden='true' />
                ) : (
                  <Gift aria-hidden='true' />
                )}
                {draw.activeChance === chance.type ? t('Spinning…') : chance.label}
              </Button>
            ))}
          </div>

          {draw.result && (
            <WheelResultDialog result={draw.result} onClose={draw.closeResult} />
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
