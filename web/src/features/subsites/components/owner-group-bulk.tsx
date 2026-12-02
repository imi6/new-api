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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { maxSubsiteGroupBatchSize, type SubsiteGroup } from '../api'
import {
  clampGroupRatio,
  groupRatioCeiling,
  markedUpGroupRatio,
} from '../lib/group-pricing'

export type GroupPriceReview = {
  groups: SubsiteGroup[]
  clamped: number
  strategy?: string
}
type PriceMode = 'percent' | 'offset' | 'fixed' | 'base' | 'keep'
type Visibility = 'keep' | 'show' | 'hide'

export function OwnerGroupBulk(props: {
  groups: SubsiteGroup[]
  maxMarkup: number
  busy: boolean
  onReview: (review: GroupPriceReview) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [visibility, setVisibility] = useState<Visibility>('keep')
  const [mode, setMode] = useState<PriceMode>('percent')
  const [input, setInput] = useState('20')
  const needsValue = mode === 'percent' || mode === 'offset' || mode === 'fixed'
  const value = Number(input)
  const valid =
    !needsValue ||
    (input.trim() !== '' &&
      Number.isFinite(value) &&
      (mode === 'fixed' ? value > 0 : value >= 0))
  const priceLabels = {
    percent: t('Markup on platform floor (%)'),
    offset: t('Add to platform floor'),
    fixed: t('Fixed multiplier'),
    base: t('Reset to platform floor'),
    keep: t('Keep current price'),
  }
  const visibilityLabels = {
    keep: t('Keep visibility'),
    show: t('Show groups'),
    hide: t('Hide groups'),
  }
  const changedGroups: SubsiteGroup[] = []
  let clamped = 0
  if (valid) {
    for (const group of props.groups) {
      const floor = group.base_ratio
      const enabled =
        visibility === 'keep' ? group.enabled : visibility === 'show'
      let retail = group.retail_ratio
      let raw = retail
      switch (mode) {
        case 'fixed':
          raw = value
          retail = clampGroupRatio(value, floor, props.maxMarkup)
          break
        case 'base':
          retail = raw = floor
          break
        case 'percent':
          raw = floor * (1 + value / 100)
          retail = markedUpGroupRatio(floor, value, props.maxMarkup)
          break
        case 'offset':
          raw = floor + value
          retail = markedUpGroupRatio(
            floor,
            value,
            props.maxMarkup,
            'difference'
          )
          break
        case 'keep':
          if (!group.enabled && enabled) {
            retail = clampGroupRatio(raw, floor, props.maxMarkup)
          }
          break
      }
      if (retail === group.retail_ratio && enabled === group.enabled) continue
      const ceiling = groupRatioCeiling(floor, props.maxMarkup)
      // 基于浮点数进行百分比运算时，贴着边界的一个舍入误差不应计为超限。
      if (
        retail !== raw &&
        (raw < floor - Math.abs(floor) * Number.EPSILON * 2 ||
          raw > ceiling + Math.abs(ceiling) * Number.EPSILON * 2)
      ) {
        clamped++
      }
      changedGroups.push({ ...group, retail_ratio: retail, enabled })
    }
  }
  const tooLarge = changedGroups.length > maxSubsiteGroupBatchSize
  return (
    <fieldset
      disabled={props.busy}
      aria-label={t('Bulk settings')}
      className='bg-muted/30 grid gap-2 rounded-lg border p-3'
    >
      <div className='flex flex-wrap items-center gap-2'>
        <span className='me-1 text-sm font-medium'>{t('Bulk settings')}</span>
        <NativeSelect
          value={visibility}
          aria-label={t('Group visibility')}
          onChange={(e) => setVisibility(e.currentTarget.value as Visibility)}
        >
          {(['keep', 'show', 'hide'] as const).map((key) => (
            <NativeSelectOption key={key} value={key}>
              {visibilityLabels[key]}
            </NativeSelectOption>
          ))}
        </NativeSelect>
        <NativeSelect
          value={mode}
          aria-label={t('Pricing mode')}
          onChange={(e) => {
            const next = e.currentTarget.value as PriceMode
            setMode(next)
            setInput(next === 'percent' ? '20' : '')
          }}
        >
          {(['percent', 'offset', 'fixed', 'base', 'keep'] as const).map(
            (key) => (
              <NativeSelectOption key={key} value={key}>
                {priceLabels[key]}
              </NativeSelectOption>
            )
          )}
        </NativeSelect>
        {needsValue && (
          <div className='relative w-28'>
            <Input
              type='number'
              min={0}
              step='any'
              value={input}
              aria-label={priceLabels[mode]}
              aria-invalid={input !== '' && !valid}
              className='pe-7'
              onChange={(e) => setInput(e.currentTarget.value)}
            />
            <span
              className='text-muted-foreground pointer-events-none absolute inset-y-0 end-3 grid place-content-center text-xs'
              aria-hidden='true'
            >
              {mode === 'percent' ? '%' : 'x'}
            </span>
          </div>
        )}
        <Button
          type='button'
          size='sm'
          className='sm:ms-auto'
          disabled={!valid || changedGroups.length === 0 || tooLarge}
          onClick={() => {
            let strategy = priceLabels[mode]
            if (needsValue) {
              const formatted = new Intl.NumberFormat(locale, {
                maximumSignificantDigits: 15,
              }).format(value)
              strategy = `${strategy} ${formatted}`
            }
            props.onReview({
              groups: changedGroups,
              clamped,
              strategy: `${visibilityLabels[visibility]} · ${strategy}`,
            })
          }}
        >
          {t('Apply to {{count}} groups', { count: props.groups.length })}
        </Button>
      </div>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Prices are limited to the platform floor through {{max}}× the floor.',
          { max: formatNumber(props.maxMarkup, locale) }
        )}
        {props.groups.some(
          (group) => group.base_ratio * props.maxMarkup > 100000
        ) && (
          <>
            {' '}
            {t('Maximum multiplier')}: {formatNumber(100000, locale)}x
          </>
        )}
      </p>
      {tooLarge && (
        <p role='alert' className='text-destructive text-xs'>
          {t(
            'Narrow the filters to update at most {{count}} groups at a time.',
            { count: maxSubsiteGroupBatchSize }
          )}
        </p>
      )}
    </fieldset>
  )
}
