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

import {
  CheckmarkCircle02Icon,
  Clock01Icon,
  Wallet01Icon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Link } from '@tanstack/react-router'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Progress } from '@/components/ui/progress'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { SubsiteApplication, SubsiteApplicationOffer } from '../api'
import { SubsiteStatusBadge } from './status-badge'

export function SubsiteApplicationFunds(props: {
  offer: SubsiteApplicationOffer
  balance?: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const offer = props.offer
  const verifiedFallback = offer.enabled ? offer.verified_paid_quota : undefined
  const rechargeTotal = offer.total_paid_quota ?? verifiedFallback
  const redeemedQuota = offer.redeemed_quota ?? 0
  if (
    rechargeTotal === undefined &&
    redeemedQuota <= 0 &&
    props.balance === undefined
  ) {
    return null
  }

  const amounts = [
    { label: t('Online recharge total'), quota: rechargeTotal },
    {
      label: t('Redemption code top-up'),
      quota: redeemedQuota > 0 ? redeemedQuota : undefined,
    },
    { label: t('Available balance'), quota: props.balance },
  ]

  return (
    <dl className='flex flex-wrap gap-2'>
      {amounts.map(
        ({ label, quota }) =>
          quota !== undefined && (
            <div
              key={label}
              className='bg-muted/45 flex flex-wrap items-baseline gap-x-2 gap-y-1 rounded-lg px-3 py-2'
            >
              <dt className='text-muted-foreground text-xs'>{label}</dt>
              <dd className='font-semibold tabular-nums'>
                {formatQuotaWithCurrency(quota, { locale, abbreviate: false })}
              </dd>
            </div>
          )
      )}
    </dl>
  )
}

export function SubsiteApplicationEligibility(props: {
  offer: SubsiteApplicationOffer
  balance?: number
  insufficientBalance: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const headingId = useId()
  const thresholdId = useId()
  const feeId = useId()
  const offer = props.offer
  const threshold = offer.minimum_paid_quota
  const eligibleRecharge =
    offer.eligible_recharge_quota ?? offer.verified_paid_quota
  const hasBothOptions = threshold > 0 && offer.fee_quota > 0
  const feeWaived = threshold > 0 && eligibleRecharge >= threshold
  const paidUnavailable = !feeWaived && !offer.can_apply
  let paidDescription = t(
    'Application fee is deducted from your platform balance when you submit.'
  )
  if (feeWaived) {
    paidDescription = t('Application fee is not required for your account')
  } else if (paidUnavailable) {
    paidDescription = t('Paid applications are temporarily unavailable')
  }
  const amount = (quota: number) =>
    formatQuotaWithCurrency(quota, { locale, abbreviate: false })

  return (
    <Card>
      <section aria-labelledby={headingId} className='grid gap-4'>
        <CardHeader className='gap-3 px-4 sm:px-6'>
          <div className='flex flex-wrap items-start justify-between gap-3'>
            <div>
              <h2 id={headingId} className='text-lg font-semibold'>
                {t(
                  hasBothOptions
                    ? 'Application eligibility and fees (either option)'
                    : 'Application eligibility and fees'
                )}
              </h2>
              {threshold > 0 && (
                <p className='text-muted-foreground mt-1 text-sm'>
                  {t(
                    'Only principal from successful main-site recharges and redemption code credits count toward the threshold.'
                  )}
                </p>
              )}
            </div>
            <SubsiteApplicationFunds offer={offer} balance={props.balance} />
          </div>
        </CardHeader>
        <CardContent className='grid gap-4 px-4 sm:px-6'>
          <div className={cn('grid gap-3', hasBothOptions && 'md:grid-cols-2')}>
            {threshold > 0 && (
              <section
                aria-labelledby={thresholdId}
                className={cn(
                  'grid min-w-0 content-start gap-4 rounded-xl border p-4',
                  feeWaived ? 'border-success/30 bg-success/5' : 'bg-muted/25'
                )}
              >
                <div className='flex items-start gap-3'>
                  <IconBadge tone='success'>
                    <HugeiconsIcon icon={CheckmarkCircle02Icon} />
                  </IconBadge>
                  <div className='min-w-0'>
                    <h3 id={thresholdId} className='font-semibold'>
                      {t('Free application by recharge')}
                    </h3>
                    <p
                      className={cn(
                        'mt-0.5 text-xs',
                        feeWaived ? 'text-success' : 'text-muted-foreground'
                      )}
                    >
                      {t(
                        feeWaived
                          ? 'Free application available'
                          : 'Recharge threshold not met'
                      )}
                    </p>
                  </div>
                </div>
                <dl className='grid gap-2 text-sm'>
                  <div className='flex flex-wrap items-baseline justify-between gap-x-3'>
                    <dt className='text-muted-foreground'>
                      {t('Recharge threshold for a free application')}
                    </dt>
                    <dd className='font-semibold tabular-nums'>
                      {amount(threshold)}
                    </dd>
                  </div>
                  <div className='flex flex-wrap items-baseline justify-between gap-x-3'>
                    <dt className='text-muted-foreground'>
                      {t('Qualifying recharge total')}
                    </dt>
                    <dd className='font-semibold tabular-nums'>
                      {amount(eligibleRecharge)}
                    </dd>
                  </div>
                </dl>
                <Progress
                  aria-label={t('Qualifying recharge total')}
                  value={Math.min(100, (eligibleRecharge / threshold) * 100)}
                  className='[&_[data-slot=progress-indicator]]:bg-success'
                />
              </section>
            )}
            {offer.fee_quota > 0 && (
              <section
                aria-labelledby={feeId}
                className={cn(
                  'grid min-w-0 content-start gap-4 rounded-xl border p-4',
                  !feeWaived && !paidUnavailable
                    ? 'border-primary/30 bg-primary/5'
                    : 'bg-muted/25'
                )}
              >
                <div className='flex items-start gap-3'>
                  <IconBadge tone='primary'>
                    <HugeiconsIcon icon={Wallet01Icon} />
                  </IconBadge>
                  <div className='min-w-0'>
                    <h3 id={feeId} className='font-semibold'>
                      {t('Paid application from balance')}
                    </h3>
                    <p className='text-muted-foreground mt-0.5 text-xs'>
                      {paidDescription}
                    </p>
                  </div>
                </div>
                <dl className='bg-background/80 flex flex-wrap items-baseline justify-between gap-x-3 rounded-lg px-3 py-2'>
                  <dt className='text-muted-foreground'>
                    {t('Subsite application fee')}
                  </dt>
                  <dd className='text-base font-semibold tabular-nums'>
                    {amount(offer.fee_quota)}
                  </dd>
                </dl>
              </section>
            )}
          </div>
          {props.insufficientBalance && props.balance !== undefined && (
            <Alert className='border-warning/30 bg-warning/5 p-3'>
              <AlertDescription className='flex flex-wrap items-center justify-between gap-3'>
                <span>
                  {t(
                    'Your balance of {{balance}} is too low to pay the {{fee}} application fee.',
                    {
                      balance: amount(props.balance),
                      fee: amount(offer.charge_quota),
                    }
                  )}
                </span>
                <Link
                  to='/wallet'
                  className={buttonVariants({ variant: 'outline', size: 'sm' })}
                >
                  {t('Recharge')}
                </Link>
              </AlertDescription>
            </Alert>
          )}
        </CardContent>
      </section>
    </Card>
  )
}

export function SubsiteApplicationSummary(props: {
  application: SubsiteApplication
  onWithdraw: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const application = props.application
  const pending = application.status === 'pending'
  const fee = application.fee
  const paid = fee && fee.charged_quota > 0
  let feeStatus = t('Paid')
  if (fee?.status === 'refunded') {
    feeStatus = t('Refunded')
  } else if (fee?.status === 'held') {
    feeStatus = t('Application fee reserved')
  }

  return (
    <Card className='gap-0 py-0'>
      <CardHeader className='border-b px-4 py-4 sm:px-6 sm:py-5'>
        <div className='flex flex-wrap items-start justify-between gap-3'>
          <div className='flex min-w-0 items-start gap-3'>
            <IconBadge tone={pending ? 'warning' : 'neutral'} size='lg'>
              <HugeiconsIcon icon={Clock01Icon} />
            </IconBadge>
            <div className='min-w-0'>
              <div className='flex flex-wrap items-center gap-2'>
                <h2 className='text-lg font-semibold'>
                  {pending
                    ? t('Subsite application under review')
                    : t('Subsite application details')}
                </h2>
                {pending ? (
                  <Badge variant='warning'>{t('Pending review')}</Badge>
                ) : (
                  <SubsiteStatusBadge status={application.status} />
                )}
              </div>
              {pending && (
                <p className='text-muted-foreground mt-1'>
                  {t('Application submitted for review')}
                </p>
              )}
            </div>
          </div>
          {!!application.created_at && (
            <p className='text-muted-foreground text-xs tabular-nums'>
              {t('Submitted at')}{' '}
              <time
                dateTime={new Date(application.created_at * 1000).toISOString()}
              >
                {formatTimestampToDate(application.created_at)}
              </time>
            </p>
          )}
        </div>
      </CardHeader>
      <CardContent className='grid gap-4 px-4 py-4 sm:px-6 sm:py-5'>
        <dl className='grid gap-3 sm:grid-cols-2'>
          <div
            className={cn(
              'bg-muted/40 rounded-lg p-3',
              !fee && 'sm:col-span-2'
            )}
          >
            <dt className='text-muted-foreground text-xs'>{t('Site name')}</dt>
            <dd className='mt-1 font-semibold break-words'>
              {application.name}
            </dd>
          </div>
          {fee && (
            <div className='bg-muted/40 rounded-lg p-3'>
              <dt className='text-muted-foreground text-xs'>
                {t('Application method')}
              </dt>
              <dd className='mt-1 flex flex-wrap items-baseline gap-x-2 gap-y-1 font-semibold'>
                {paid ? (
                  <>
                    <span>{t('Paid application from balance')}</span>
                    <span className='tabular-nums'>
                      {formatQuotaWithCurrency(fee.charged_quota, {
                        locale,
                        abbreviate: false,
                      })}
                    </span>
                    <span className='text-muted-foreground text-xs font-normal'>
                      {feeStatus}
                    </span>
                  </>
                ) : (
                  <span className='text-success'>
                    {t('Application fee waived')}
                  </span>
                )}
              </dd>
            </div>
          )}
          {application.reason && (
            <div className='bg-muted/40 rounded-lg p-3 sm:col-span-2'>
              <dt className='text-muted-foreground text-xs'>
                {t('Application reason')}
              </dt>
              <dd className='mt-1 break-words whitespace-pre-wrap'>
                {application.reason}
              </dd>
            </div>
          )}
          {application.review_note && (
            <div className='bg-muted/40 rounded-lg p-3 sm:col-span-2'>
              <dt className='text-muted-foreground text-xs'>
                {t('Review note')}
              </dt>
              <dd className='mt-1 break-words whitespace-pre-wrap'>
                {application.review_note}
              </dd>
            </div>
          )}
        </dl>
        {pending && (
          <div className='flex justify-end'>
            <Button variant='outline' size='sm' onClick={props.onWithdraw}>
              {t('Withdraw application')}
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
