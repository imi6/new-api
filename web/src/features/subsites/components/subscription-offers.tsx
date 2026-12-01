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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import {
  subsiteKeys,
  subsites,
  type Subsite,
  type SubsiteSubscriptionOffers,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'

export function SubsiteSubscriptionOfferPanel({ site }: { site: Subsite }) {
  const query = useQuery({
    queryKey: subsiteKeys.adminSubscriptionOffers(site.id),
    queryFn: ({ signal }) => subsites.adminSubscriptionOffers(site.id, signal),
  })
  if (query.isPending) return <LoadingState />
  if (query.isError) return <ErrorState onRetry={() => void query.refetch()} />
  return (
    <SubscriptionOfferForm
      key={JSON.stringify(query.data.offers)}
      site={site}
      config={query.data}
    />
  )
}

function SubscriptionOfferForm({
  site,
  config,
}: {
  site: Subsite
  config: SubsiteSubscriptionOffers
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [offers, setOffers] = useState(() =>
    (config.offers ?? []).map((offer) => ({
      planId: offer.plan_id,
      price: String(offer.price_minor),
    }))
  )
  const save = useMutation({
    mutationFn: async () => {
      const input = {
        offers: offers.map(({ planId, price }) => ({
          plan_id: planId,
          price_minor: Number(price),
        })),
      }
      const proof = await verification.authorize(
        site.id,
        'subscription_offers',
        input
      )
      if (!proof) return false
      await subsites.saveSubscriptionOffers(site.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      await client.invalidateQueries({
        queryKey: subsiteKeys.adminSubscriptionOffers(site.id),
      })
      toast.success(t('Saved successfully'))
    },
  })
  const readOnly = site.status === 'closed' || save.isPending
  const plans = new Map((config.plans ?? []).map((plan) => [plan.id, plan]))
  const assigned = new Set(offers.map((offer) => offer.planId))
  const available = (config.plans ?? [])
    .filter((plan) => plan.enabled && !assigned.has(plan.id))
    .map((plan) => ({ value: String(plan.id), label: plan.title }))
  const valid =
    offers.length <= 100 &&
    offers.every(({ planId, price }) => {
      const minor = Number(price)
      return (
        plans.has(planId) &&
        Number.isInteger(minor) &&
        minor > 0 &&
        minor <= 999900
      )
    })
  const savedOffers = config.offers ?? []
  const dirty =
    offers.length !== savedOffers.length ||
    offers.some(
      (offer, index) =>
        offer.planId !== savedOffers[index]?.plan_id ||
        Number(offer.price) !== savedOffers[index]?.price_minor
    )
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite subscription offers')}</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (!readOnly && valid && dirty) save.mutate()
          }}
        >
          <fieldset className='grid gap-3' disabled={readOnly}>
            {!config.sales_enabled && (
              <p className='text-muted-foreground text-sm'>
                {t('New subscription sales are unavailable for this subsite.')}
              </p>
            )}
            {!offers.length && (
              <p className='text-muted-foreground text-sm'>
                {t('No subscription offers')}
              </p>
            )}
            {offers.map((offer) => (
              <div
                className='grid items-end gap-3 rounded-lg border p-3 sm:grid-cols-[minmax(0,1fr)_12rem_auto]'
                key={offer.planId}
              >
                <div className='flex flex-wrap items-center gap-2'>
                  <span className='break-all'>
                    {plans.get(offer.planId)?.title ?? `#${offer.planId}`}
                  </span>
                  {!plans.get(offer.planId)?.enabled && (
                    <Badge variant='secondary'>{t('Unavailable')}</Badge>
                  )}
                </div>
                <div className='grid gap-2'>
                  <Label
                    htmlFor={`subsite-plan-price-${site.id}-${offer.planId}`}
                  >
                    {t('Price (CNY cents)')}
                  </Label>
                  <Input
                    id={`subsite-plan-price-${site.id}-${offer.planId}`}
                    type='number'
                    min={1}
                    max={999900}
                    step={1}
                    required
                    value={offer.price}
                    onChange={(event) => {
                      const price = event.currentTarget.value
                      setOffers((current) =>
                        current.map((row) =>
                          row.planId === offer.planId ? { ...row, price } : row
                        )
                      )
                    }}
                  />
                </div>
                {site.status !== 'closed' && (
                  <Button
                    type='button'
                    variant='outline'
                    onClick={() =>
                      setOffers((current) =>
                        current.filter((row) => row.planId !== offer.planId)
                      )
                    }
                  >
                    {t('Remove')}
                  </Button>
                )}
              </div>
            ))}
            {site.status !== 'closed' && (
              <div className='flex flex-wrap items-center gap-3'>
                <Combobox
                  options={available}
                  disabled={save.isPending || offers.length >= 100}
                  aria-label={t('Add subscription plan')}
                  placeholder={t('Add subscription plan')}
                  onValueChange={(value: string | null) => {
                    const plan = value ? plans.get(Number(value)) : null
                    if (!plan) return
                    setOffers((current) => [
                      ...current,
                      {
                        planId: plan.id,
                        price: String(Math.round(plan.price_amount * 100)),
                      },
                    ])
                  }}
                />
                <Button type='submit' disabled={!dirty || !valid}>
                  {t('Save changes')}
                </Button>
              </div>
            )}
          </fieldset>
        </form>
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
