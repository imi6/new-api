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
import { CirclePause, Play, Plus, Save, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  getAdminWelfareWheelPrizes,
  saveAdminWelfareWheelPrizes,
  setAdminWelfareWheelPaused,
  WELFARE_WHEEL_QUERY_KEY,
  type WelfareEvent,
  type WelfareWheelPrizeAdminConfig,
  type WelfareWheelPrizeSetting,
} from '@/features/welfare/api'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { PrizeCodesDialog } from './components/prize-codes-dialog'
import { SpendTierEditor } from './components/spend-tier-editor'
import { WelfareDrawLedger } from './components/welfare-draw-ledger'
import { WelfareEventEditor } from './components/welfare-events'
import { isValidWelfareEvents } from './event-settings'
import { validSpendTiers, type SpendTierDraft } from './lib/spend-tiers'

const ADMIN_PRIZES_QUERY_KEY = ['welfare', 'admin', 'prizes'] as const
const MAX_REGISTRATION_DAYS = 36500
const MAX_DAILY_DRAWS = 10000
const LOW_STOCK_THRESHOLD = 5
type DraftPrize = WelfareWheelPrizeSetting & { rowKey: string }

export function WelfareWheelPrizeManagementPage() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<DraftPrize[]>([])
  const nextDraftKey = useRef(0)
  const [noPrizePercentage, setNoPrizePercentage] = useState('50')
  const [registrationDays, setRegistrationDays] = useState('')
  const [rechargeUsd, setRechargeUsd] = useState('')
  const [dailyLimits, setDailyLimits] = useState({ free: '', invite: '' })
  const [spendTiers, setSpendTiers] = useState<SpendTierDraft[]>([])
  const [events, setEvents] = useState<WelfareEvent[]>([])
  const [dirty, setDirty] = useState(false)
  const prizes = useQuery({
    queryKey: ADMIN_PRIZES_QUERY_KEY,
    queryFn: ({ signal }) => getAdminWelfareWheelPrizes(signal),
  })
  const paused = prizes.data?.paused === true

  const pause = useMutation({
    mutationFn: setAdminWelfareWheelPaused,
    onSuccess: async (_result, nextPaused) => {
      await queryClient.cancelQueries({ queryKey: ADMIN_PRIZES_QUERY_KEY })
      queryClient.setQueryData<WelfareWheelPrizeAdminConfig>(
        ADMIN_PRIZES_QUERY_KEY,
        (config) => (config ? { ...config, paused: nextPaused } : config)
      )
      await queryClient.invalidateQueries({ queryKey: WELFARE_WHEEL_QUERY_KEY })
      toast.success(t('Saved successfully'))
    },
    onError: (error) =>
      handleServerError(error, t('Could not change wheel availability')),
  })

  useEffect(() => {
    if (prizes.data && !dirty) {
      setDraft(
        prizes.data.prizes.map((prize) => ({
          ...prize,
          rowKey: `saved:${prize.name}`,
        }))
      )
      setNoPrizePercentage(String(prizes.data.no_prize_percentage))
      setRegistrationDays(String(prizes.data.required_registration_days))
      setRechargeUsd(prizes.data.required_recharge_usd)
      setSpendTiers(
        (prizes.data.spend_tiers ?? []).map((tier) => ({
          key: `saved-${tier.threshold_usd}`,
          threshold_usd: tier.threshold_usd,
          draws: String(tier.draws),
        }))
      )
      setEvents(prizes.data.events ?? [])
      setDailyLimits({
        free: String(prizes.data.daily_free_limit ?? 1),
        invite: String(prizes.data.daily_invite_limit ?? 1),
      })
    }
  }, [dirty, prizes.data])

  const save = useMutation({
    mutationFn: () =>
      saveAdminWelfareWheelPrizes({
        no_prize_percentage: Number(noPrizePercentage),
        required_registration_days: Number(registrationDays),
        required_recharge_usd: rechargeUsd.trim(),
        daily_free_limit: Number(dailyLimits.free),
        daily_invite_limit: Number(dailyLimits.invite),
        spend_tiers:
          prizes.data?.spend_tiers === undefined
            ? undefined
            : spendTiers.map((tier) => ({
                threshold_usd: tier.threshold_usd,
                draws: Number(tier.draws),
              })),
        events: prizes.data?.events === undefined ? undefined : events,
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
    onError: (error) =>
      handleServerError(error, t('Failed to save prize settings')),
  })

  function updatePrize(
    index: number,
    changes: Partial<WelfareWheelPrizeSetting>
  ) {
    setDirty(true)
    setDraft((current) =>
      current.map((prize, prizeIndex) =>
        prizeIndex === index ? { ...prize, ...changes } : prize
      )
    )
  }

  function addPrize() {
    const rowKey = `draft:${nextDraftKey.current++}`
    setDirty(true)
    setDraft((current) => [
      ...current,
      { rowKey, name: '', weight: 1, enabled: true, stock_count: 0 },
    ])
  }

  function removePrize(index: number) {
    setDirty(true)
    setDraft((current) =>
      current.filter((_, prizeIndex) => prizeIndex !== index)
    )
  }

  const parsedRegistrationDays = Number(registrationDays)
  const registrationDaysValid =
    registrationDays.trim() !== '' &&
    Number.isInteger(parsedRegistrationDays) &&
    parsedRegistrationDays >= 0 &&
    parsedRegistrationDays <= MAX_REGISTRATION_DAYS
  const rechargeUsdValid = /^\d+(?:\.\d{1,2})?$/.test(rechargeUsd.trim())
  const dailyLimitFields = [
    { name: 'free', label: t('Free draws per user per day') },
    { name: 'invite', label: t('Invitation draws per user per day') },
  ] as const
  const validDailyLimit = (value: string) =>
    /^\d+$/.test(value) && Number(value) <= MAX_DAILY_DRAWS
  const noPrizeRate = Number(noPrizePercentage)
  const noPrizeRateValid =
    noPrizePercentage.trim() !== '' &&
    Number.isInteger(noPrizeRate) &&
    noPrizeRate >= 0 &&
    noPrizeRate <= 100
  const validPrizeWeights = draft.every(
    (prize) =>
      Number.isInteger(prize.weight) &&
      prize.weight >= 1 &&
      prize.weight <= 10000
  )
  const validPrizeNames =
    draft.every((prize) => prize.name.trim()) &&
    new Set(draft.map((prize) => prize.name.trim())).size === draft.length
  const availablePrizes = draft.filter(
    (prize) => prize.enabled && prize.stock_count > 0
  )
  const availableWeight = availablePrizes.reduce(
    (sum, prize) => sum + prize.weight,
    0
  )
  const oddsFormatter = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 2,
  })

  function prizeOdds(prize: DraftPrize) {
    if (
      availableWeight <= 0 ||
      !noPrizeRateValid ||
      !validPrizeWeights ||
      !validPrizeNames
    ) {
      return '—'
    }
    if (!prize.enabled || prize.stock_count <= 0) return oddsFormatter.format(0)
    const odds = ((100 - noPrizeRate) * prize.weight) / (100 * availableWeight)
    if (odds > 0 && odds < 0.0001) {
      return `< ${oddsFormatter.format(0.0001)}`
    }
    return oddsFormatter.format(odds)
  }

  const canSave =
    dirty &&
    !save.isPending &&
    !pause.isPending &&
    registrationDaysValid &&
    rechargeUsdValid &&
    validSpendTiers(spendTiers) &&
    isValidWelfareEvents(events) &&
    dailyLimitFields.every(({ name }) => validDailyLimit(dailyLimits[name])) &&
    noPrizeRateValid &&
    validPrizeWeights &&
    validPrizeNames

  return (
    <SectionPageLayout stackActionsOnMobile>
      <SectionPageLayout.Title>
        {t('Wheel prize settings')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {prizes.isSuccess && (
          <Button
            aria-busy={pause.isPending}
            variant={paused ? 'default' : 'outline'}
            disabled={pause.isPending || save.isPending}
            onClick={() => pause.mutate(!paused)}
          >
            {paused ? (
              <Play aria-hidden='true' />
            ) : (
              <CirclePause aria-hidden='true' />
            )}
            {paused ? t('Resume wheel') : t('Pause wheel')}
          </Button>
        )}
        <Button render={<Link to='/redemption-codes' />} variant='outline'>
          {t('Manage redemption codes')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <Tabs
          className='mx-auto w-full max-w-7xl gap-4'
          defaultValue='settings'
        >
          <TabsList>
            <TabsTrigger value='settings'>
              {t('Wheel prize settings')}
            </TabsTrigger>
            <TabsTrigger value='ledger'>{t('Draw ledger')}</TabsTrigger>
          </TabsList>
          <TabsContent render={<Card />} value='settings'>
            <CardHeader>
              <CardTitle>{t('Configure prizes and weights')}</CardTitle>
              <p className='text-muted-foreground text-sm'>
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
                  {paused && (
                    <Alert>
                      <CirclePause aria-hidden='true' />
                      <AlertDescription>
                        {t('The welfare wheel is paused')}
                      </AlertDescription>
                    </Alert>
                  )}
                  <div className='grid gap-1.5 sm:max-w-xs'>
                    <label
                      className='text-sm font-medium'
                      htmlFor='welfare-wheel-no-prize-percentage'
                    >
                      {t('No-prize probability (%)')}
                    </label>
                    <Input
                      disabled={save.isPending}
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
                    <p className='text-muted-foreground text-xs'>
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
                      className='text-muted-foreground text-xs'
                    >
                      {t('Set either threshold to 0 to disable it.')}{' '}
                      {t(
                        'Invited users must make a paid top-up before spinning the wheel'
                      )}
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
                          className='text-destructive text-xs'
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
                          className='text-destructive text-xs'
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
                  <div className='grid gap-2'>
                    <div className='grid gap-3 sm:grid-cols-2'>
                      {dailyLimitFields.map(({ name, label }) => (
                        <div className='grid gap-1.5' key={name}>
                          <label
                            className='text-sm font-medium'
                            htmlFor={`wheel-limit-${name}`}
                          >
                            {label}
                          </label>
                          <Input
                            id={`wheel-limit-${name}`}
                            type='number'
                            min={0}
                            max={MAX_DAILY_DRAWS}
                            step={1}
                            disabled={save.isPending}
                            aria-invalid={
                              dirty && !validDailyLimit(dailyLimits[name])
                            }
                            aria-describedby={`wheel-limits-hint wheel-limit-${name}-error`}
                            value={dailyLimits[name]}
                            onChange={(event) => {
                              const value = event.target.value
                              setDirty(true)
                              setDailyLimits((current) => ({
                                ...current,
                                [name]: value,
                              }))
                            }}
                          />
                          <div
                            id={`wheel-limit-${name}-error`}
                            className='text-destructive text-xs empty:hidden'
                          >
                            {dirty &&
                              !validDailyLimit(dailyLimits[name]) &&
                              t(
                                'Daily draw limits must be between 0 and 10000'
                              )}
                          </div>
                        </div>
                      ))}
                    </div>
                    <p
                      id='wheel-limits-hint'
                      className='text-muted-foreground text-xs'
                    >
                      {t('Set a limit to 0 to disable that type of draw.')}
                    </p>
                  </div>
                  {prizes.data.spend_tiers !== undefined && (
                    <SpendTierEditor
                      tiers={spendTiers}
                      disabled={save.isPending}
                      onChange={(tiers) => {
                        setDirty(true)
                        setSpendTiers(tiers)
                      }}
                    />
                  )}
                  {prizes.data.events !== undefined && (
                    <WelfareEventEditor
                      events={events}
                      disabled={save.isPending}
                      onChange={(nextEvents) => {
                        setDirty(true)
                        setEvents(nextEvents)
                      }}
                    />
                  )}
                  {draft.length === 0 ? (
                    <p className='text-muted-foreground rounded-lg border border-dashed p-6 text-center text-sm'>
                      {t('No wheel prizes configured')}
                    </p>
                  ) : (
                    <div className='grid gap-3'>
                      <p className='text-muted-foreground text-sm'>
                        {t(
                          'Odds use the available stock shown here. When a prize sells out, its share goes to the other in-stock prizes.'
                        )}
                      </p>
                      {availablePrizes.length === 0 && (
                        <Alert variant='destructive'>
                          <AlertDescription>
                            {t('No enabled prizes in stock.')}
                          </AlertDescription>
                        </Alert>
                      )}
                      {draft.map((prize, index) => (
                        <div
                          aria-label={prize.name || t('Prize name')}
                          className='grid gap-3 rounded-xl border p-3 sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_7rem_auto_auto_auto_auto] lg:items-end'
                          key={prize.rowKey}
                          role='group'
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
                                (prize.legacy_stock_count ??
                                  prize.stock_count) > 0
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
                            <span className='text-muted-foreground text-sm'>
                              {t('Estimated chance per draw')}
                            </span>
                            <span className='text-sm font-medium tabular-nums'>
                              {prizeOdds(prize)}
                            </span>
                          </div>
                          <div className='grid gap-1.5'>
                            <span className='flex flex-wrap items-center gap-2 text-sm font-medium'>
                              {t('Available codes')}
                              <Badge variant='secondary'>
                                {formatNumber(prize.stock_count, locale)}
                              </Badge>
                              {prize.enabled && prize.stock_count === 0 && (
                                <Badge variant='destructive'>
                                  {t('Out of stock')}
                                </Badge>
                              )}
                              {prize.enabled &&
                                prize.stock_count > 0 &&
                                prize.stock_count <= LOW_STOCK_THRESHOLD && (
                                  <Badge variant='warning'>
                                    {t('Low stock')}
                                  </Badge>
                                )}
                            </span>
                            <PrizeCodesDialog
                              prize={prize}
                              disabled={save.isPending}
                              excludedIds={draft.flatMap((other, otherIndex) =>
                                otherIndex === index
                                  ? []
                                  : (other.redemption_ids ?? [])
                              )}
                              onApply={(manualCodes, redemptionIds) =>
                                updatePrize(index, {
                                  manual_codes: manualCodes,
                                  redemption_ids: redemptionIds,
                                  stock_count:
                                    (prize.legacy_stock_count ??
                                      prize.stock_count) +
                                    manualCodes.length +
                                    redemptionIds.length,
                                  legacy_stock_count:
                                    prize.legacy_stock_count ??
                                    prize.stock_count,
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
                              (prize.legacy_stock_count ?? prize.stock_count) >
                                0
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
                    <Button disabled={!canSave} onClick={() => save.mutate()}>
                      <Save aria-hidden='true' />
                      {save.isPending ? t('Saving...') : t('Save changes')}
                    </Button>
                  </div>
                </>
              )}
            </CardContent>
          </TabsContent>
          <TabsContent value='ledger'>
            <WelfareDrawLedger />
          </TabsContent>
        </Tabs>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
