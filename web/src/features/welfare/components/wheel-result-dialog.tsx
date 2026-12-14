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
import { Ticket, Trophy } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import type { WelfareWheelDrawResult } from '@/features/welfare/api'
import { DrawChanceLabel } from '@/features/welfare/components/draw-chance-label'
import { formatQuota } from '@/lib/format'

export function WheelResultDialog(props: {
  result: WelfareWheelDrawResult
  onClose: () => void
}) {
  const { t } = useTranslation()
  const result = props.result
  const hasQuota = result.won && result.prize_quota > 0
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      contentClassName='sm:max-w-md'
      titleClassName='flex items-center gap-3 pe-6'
      title={
        <>
          {result.won ? (
            <Trophy className='size-6 shrink-0 text-amber-500' aria-hidden='true' />
          ) : (
            <Ticket className='text-muted-foreground size-6 shrink-0' aria-hidden='true' />
          )}
          <span className='min-w-0 wrap-anywhere'>
            {result.won
              ? t('You won {{prize}}', { prize: result.prize_name })
              : t('No prize this time')}
          </span>
        </>
      }
      description={<DrawChanceLabel type={result.draw_type} />}
      footer={
        <>
          {hasQuota && (
            <Button variant='outline' render={<Link to='/wallet' />}>
              {t('Go to wallet to redeem')}
            </Button>
          )}
          <Button onClick={props.onClose}>{t('Got it')}</Button>
        </>
      }
    >
      {result.won && (
        <dl className='grid gap-4'>
          {result.redemption_code && (
            <div className='grid gap-1.5'>
              <dt className='text-muted-foreground text-sm'>{t('Redemption code')}</dt>
              <dd className='bg-muted/60 flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3'>
                <code className='min-w-0 break-all select-all' dir='auto'>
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
              </dd>
            </div>
          )}
          {hasQuota && (
            <div className='flex flex-wrap items-baseline justify-between gap-2'>
              <dt className='text-muted-foreground text-sm'>{t('Prize value')}</dt>
              <dd className='font-medium tabular-nums'>{formatQuota(result.prize_quota)}</dd>
            </div>
          )}
        </dl>
      )}
    </Dialog>
  )
}
