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
import { Plus, Trash2 } from 'lucide-react'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'

import { MAX_SPEND_TIERS, validSpendTiers, type SpendTierDraft } from '../lib/spend-tiers'

interface SpendTierEditorProps {
  tiers: SpendTierDraft[]
  onChange: (tiers: SpendTierDraft[]) => void
  disabled: boolean
}

export function SpendTierEditor(props: SpendTierEditorProps) {
  const { t } = useTranslation()
  const nextId = useRef(0)

  function updateTier(
    key: string,
    changes: Partial<Pick<SpendTierDraft, 'threshold_usd' | 'draws'>>
  ) {
    props.onChange(
      props.tiers.map((tier) =>
        tier.key === key ? { ...tier, ...changes } : tier
      )
    )
  }

  return (
    <fieldset
      disabled={props.disabled}
      className='grid gap-3 rounded-xl border p-4'
    >
      <legend className='px-1 text-sm font-medium'>
        {t('Daily spending challenge')}
      </legend>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Reaching each tier adds its draws for today. Remove all tiers to disable the challenge.'
        )}
      </p>
      <p className='text-muted-foreground text-xs'>
        {t(
          'Progress follows the posting date of paid wallet usage. Gift credits and subscriptions do not count.'
        )}
      </p>
      {props.tiers.map((tier) => (
        <div
          key={tier.key}
          className='grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-end gap-2'
        >
          <Field>
            <FieldLabel htmlFor={`wheel-spend-${tier.key}`}>
              {t('Spend threshold (USD)')}
            </FieldLabel>
            <Input
              id={`wheel-spend-${tier.key}`}
              inputMode='decimal'
              maxLength={32}
              value={tier.threshold_usd}
              onChange={(e) =>
                updateTier(tier.key, { threshold_usd: e.target.value })
              }
            />
          </Field>
          <Field>
            <FieldLabel htmlFor={`wheel-draws-${tier.key}`}>
              {t('Extra draws')}
            </FieldLabel>
            <Input
              id={`wheel-draws-${tier.key}`}
              inputMode='numeric'
              maxLength={5}
              value={tier.draws}
              onChange={(e) => updateTier(tier.key, { draws: e.target.value })}
            />
          </Field>
          <Button
            type='button'
            size='icon'
            variant='ghost'
            aria-label={t('Remove tier')}
            onClick={() =>
              props.onChange(
                props.tiers.filter((entry) => entry.key !== tier.key)
              )
            }
          >
            <Trash2 aria-hidden='true' />
          </Button>
        </div>
      ))}
      {!validSpendTiers(props.tiers) && (
        <p role='alert' className='text-destructive text-xs'>
          {t(
            'Use up to 32 increasing amounts with up to two decimal places and positive whole draw counts totaling at most 10000.'
          )}
        </p>
      )}
      <Button
        type='button'
        variant='outline'
        size='sm'
        className='justify-self-start'
        disabled={props.disabled || props.tiers.length >= MAX_SPEND_TIERS}
        onClick={() =>
          props.onChange([
            ...props.tiers,
            {
              key: `draft-${nextId.current++}`,
              threshold_usd: '',
              draws: '1',
            },
          ])
        }
      >
        <Plus aria-hidden='true' />
        {t('Add tier')}
      </Button>
    </fieldset>
  )
}
