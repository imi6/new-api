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
import { Link } from '@tanstack/react-router'
import { Plus, Save, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  getAdminWelfareWheelPrizes,
  saveAdminWelfareWheelPrizes,
  WELFARE_WHEEL_QUERY_KEY,
  type WelfareWheelPrizeSetting,
} from '@/features/welfare/api'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { PrizeCodesDialog } from './components/prize-codes-dialog'

const ADMIN_PRIZES_QUERY_KEY = ['welfare', 'admin', 'prizes'] as const
const MAX_REGISTRATION_DAYS = 36500

export function WelfareWheelPrizeManagementPage() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<WelfareWheelPrizeSetting[]>([])
  const [noPrizePercentage, setNoPrizePercentage] = useState('50')
  const [registrationDays, setRegistrationDays] = useState('')
  const [rechargeUsd, setRechargeUsd] = useState('')
  const [dirty, setDirty] = useState(false)
  const prizes = useQuery({
    queryKey: ADMIN_PRIZES_QUERY_KEY,
    queryFn: ({ signal }) => getAdminWelfareWheelPrizes(signal),
  })

  useEffect(() => {
    if (prizes.data && !dirty) {
      setDraft(prizes.data.prizes)
      setNoPrizePercentage(String(prizes.data.no_prize_percentage))
      setRegistrationDays(String(prizes.data.required_registration_days))
      setRechargeUsd(prizes.data.required_recharge_usd)
    }
  }, [dirty, prizes.data])

  const save = useMutation({
    mutationFn: () =>
      saveAdminWelfareWheelPrizes({
        no_prize_percentage: Number(noPrizePercentage),
        required_registration_days: Number(registrationDays),
        required_recharge_usd: rechargeUsd.trim(),
        prizes: draft.map((prize) => ({
          name: prize.name.trim(),
          weight: prize.weight,
          enabled: prize.enabled,
          manual_codes: prize.manual_codes ?? [],
          redemption_ids: prize.redemption_ids ?? [],
        })),
      }),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ADMIN_PRIZES_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY }),
      ])
      setDirty(false)
      toast.success(t('Saved successfully'))
    },
    onError: (error) => handleServerError(error, t('Failed to save prize settings')),
  })

  function updatePrize(index: number, changes: Partial<WelfareWheelPrizeSetting>) {
    setDirty(true)
    setDraft((current) =>
      current.map((prize, prizeIndex) =>
        prizeIndex === index ? { ...prize, ...changes } : prize
      )
    )
  }

  function addPrize() {
    setDirty(true)
    setDraft((current) => [
      ...current,
      { name: '', weight: 1, enabled: true, stock_count: 0 },
    ])
  }

  function removePrize(index: number) {
    setDirty(true)
    setDraft((current) => current.filter((_, prizeIndex) => prizeIndex !== index))
  }

  const parsedRegistrationDays = Number(registrationDays)
  const registrationDaysValid =
    registrationDays.trim() !== '' &&
    Number.isInteger(parsedRegistrationDays) &&
    parsedRegistrationDays >= 0 &&
    parsedRegistrationDays <= MAX_REGISTRATION_DAYS
  const rechargeUsdValid = /^\d+(?:\.\d{1,2})?$/.test(rechargeUsd.trim())
  const canSave =
    dirty &&
    !save.isPending &&
    registrationDaysValid &&
    rechargeUsdValid &&
    noPrizePercentage.trim() !== '' &&
    Number.isInteger(Number(noPrizePercentage)) &&
    Number(noPrizePercentage) >= 0 &&
    Number(noPrizePercentage) <= 100 &&
    draft.every(
      (prize) =>
        prize.name.trim() &&
        Number.isInteger(prize.weight) &&
        prize.weight >= 1 &&
        prize.weight <= 10000
    )

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Wheel prize settings')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button asChild variant='outline'>
          <Link to='/redemption-codes'>{t('Manage redemption codes')}</Link>
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto grid w-full max-w-7xl gap-4'>
          <Card>
            <CardHeader>
              <CardTitle>{t('Configure prizes and weights')}</CardTitle>
              <p className='text-sm text-muted-foreground'>
                {t('Only enabled prizes with available codes can be won.')}
              </p>
            </CardHeader>
            <CardContent className='grid gap-4'>
              {prizes.isPending && <LoadingState />}
              {prizes.isError && (
                <ErrorState onRetry={() => void prizes.refetch()} />
              )}
              {prizes.isSuccess && (
                <>
                  <div className='grid gap-1.5 sm:max-w-xs'>
                    <label
                      className='text-sm font-medium'
                      htmlFor='welfare-wheel-no-prize-percentage'
                    >
                      {t('No-prize probability (%)')}
                    </label>
                    <Input
                      id='welfare-wheel-no-prize-percentage'
                      max={100}
                      min={0}
                      onChange={(event) => {
                        setDirty(true)
                        setNoPrizePercentage(event.target.value)
                      }}
                      step={1}
                      type='number'
                      value={noPrizePercentage}
                    />
                    <p className='text-xs text-muted-foreground'>
                      {t(
                        'The remaining probability is distributed among enabled prizes according to their relative weights.'
                      )}
                    </p>
                  </div>
                  <fieldset className='grid gap-3'>
                    <legend className='text-sm font-medium'>
                      {t('Draw eligibility')}
                    </legend>
                    <p
                      id='welfare-wheel-threshold-hint'
                      className='text-xs text-muted-foreground'
                    >
                      {t('Set either threshold to 0 to disable it.')}
                    </p>
                    <div className='grid gap-3 sm:grid-cols-2'>
                      <div className='grid gap-1.5'>
                        <label
                          className='text-sm font-medium'
                          htmlFor='welfare-wheel-registration-days'
                        >
                          {t('Registration age threshold (days)')}
                        </label>
                        <Input
                          aria-describedby='welfare-wheel-threshold-hint welfare-wheel-registration-error'
                          aria-invalid={dirty && !registrationDaysValid}
                          disabled={save.isPending}
                          id='welfare-wheel-registration-days'
                          max={MAX_REGISTRATION_DAYS}
                          min={0}
                          onChange={(event) => {
                            setDirty(true)
                            setRegistrationDays(event.target.value)
                          }}
                          step={1}
                          type='number'
                          value={registrationDays}
                        />
                        <p
                          id='welfare-wheel-registration-error'
                          className='text-xs text-destructive'
                        >
                          {dirty &&
                            !registrationDaysValid &&
                            t('Registration days must be between 0 and 36500')}
                        </p>
                      </div>
                      <div className='grid gap-1.5'>
                        <label
                          className='text-sm font-medium'
                          htmlFor='welfare-wheel-recharge-usd'
                        >
                          {t('Cumulative paid top-up threshold (USD)')}
                        </label>
                        <Input
                          aria-describedby='welfare-wheel-threshold-hint welfare-wheel-recharge-error'
                          aria-invalid={dirty && !rechargeUsdValid}
                          disabled={save.isPending}
                          id='welfare-wheel-recharge-usd'
                          inputMode='decimal'
                          maxLength={32}
                          onChange={(event) => {
                            setDirty(true)
                            setRechargeUsd(event.target.value)
                          }}
                          value={rechargeUsd}
                        />
                        <p
                          id='welfare-wheel-recharge-error'
                          className='text-xs text-destructive'
                        >
                          {dirty &&
                            !rechargeUsdValid &&
                            t(
                              'Enter a non-negative USD amount with up to two decimal places'
                            )}
                        </p>
                      </div>
                    </div>
                  </fieldset>
                  {draft.length === 0 ? (
                    <p className='rounded-lg border border-dashed p-6 text-center text-sm text-muted-foreground'>
                      {t('No wheel prizes configured')}
                    </p>
                  ) : (
                    <div className='grid gap-3'>
                      {draft.map((prize, index) => (
                        <div
                          className='grid gap-3 rounded-xl border p-3 sm:grid-cols-[minmax(0,1fr)_7rem_auto_auto_auto] sm:items-end'
                          key={index}
                        >
                          <div className='grid gap-1.5'>
                            <label
                              className='text-sm font-medium'
                              htmlFor={`wheel-prize-name-${index}`}
                            >
                              {t('Prize name')}
                            </label>
                            <Input
                              disabled={
                                save.isPending ||
                                (prize.legacy_stock_count ?? prize.stock_count) > 0
                              }
                              id={`wheel-prize-name-${index}`}
                              maxLength={80}
                              onChange={(event) =>
                                updatePrize(index, { name: event.target.value })
                              }
                              placeholder={t('For example: 10 USD credit')}
                              value={prize.name}
                            />
                          </div>
                          <div className='grid gap-1.5'>
                            <label
                              className='text-sm font-medium'
                              htmlFor={`wheel-prize-weight-${index}`}
                            >
                              {t('Weight')}
                            </label>
                            <Input
                              disabled={save.isPending}
                              id={`wheel-prize-weight-${index}`}
                              max={10000}
                              min={1}
                              onChange={(event) =>
                                updatePrize(index, {
                                  weight: Number(event.target.value),
                                })
                              }
                              step={1}
                              type='number'
                              value={prize.weight}
                            />
                          </div>
                          <div className='grid gap-1.5'>
                            <span className='flex items-center gap-2 text-sm font-medium'>
                              {t('Available codes')}
                              <Badge variant='secondary'>
                                {formatNumber(prize.stock_count, locale)}
                              </Badge>
                            </span>
                            <PrizeCodesDialog
                              prize={prize}
                              disabled={save.isPending}
                              excludedIds={draft.flatMap((other, otherIndex) =>
                                otherIndex === index ? [] : (other.redemption_ids ?? [])
                              )}
                              onApply={(manualCodes, redemptionIds) =>
                                updatePrize(index, {
                                  manual_codes: manualCodes,
                                  redemption_ids: redemptionIds,
                                  stock_count:
                                    (prize.legacy_stock_count ?? prize.stock_count) +
                                    manualCodes.length +
                                    redemptionIds.length,
                                  legacy_stock_count:
                                    prize.legacy_stock_count ?? prize.stock_count,
                                })
                              }
                            />
                          </div>
                          <label className='flex items-center gap-2 text-sm'>
                            <Switch
                              checked={prize.enabled}
                              disabled={save.isPending}
                              onCheckedChange={(enabled) =>
                                updatePrize(index, { enabled })
                              }
                            />
                            {t('Enabled')}
                          </label>
                          <Button
                            aria-label={t('Remove prize {{name}}', {
                              name: prize.name || index + 1,
                            })}
                            disabled={
                              save.isPending ||
                              (prize.legacy_stock_count ?? prize.stock_count) > 0
                            }
                            onClick={() => removePrize(index)}
                            size='icon'
                            variant='ghost'
                          >
                            <Trash2 aria-hidden='true' />
                          </Button>
                        </div>
                      ))}
                    </div>
                  )}

                  <div className='flex flex-wrap justify-between gap-2'>
                    <Button
                      disabled={draft.length >= 100 || save.isPending}
                      onClick={addPrize}
                      variant='outline'
                    >
                      <Plus aria-hidden='true' />
                      {t('Add prize')}
                    </Button>
                    <Button
                      disabled={!canSave}
                      onClick={() => save.mutate()}
                    >
                      <Save aria-hidden='true' />
                      {save.isPending ? t('Saving...') : t('Save changes')}
                    </Button>
                  </div>
                </>
              )}
            </CardContent>
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
