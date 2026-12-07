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
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { JsonEditor } from '@/components/json-editor'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Separator } from '@/components/ui/separator'

import {
  billableCategoryCode,
  knownRefusalCategories,
  MAX_REFUSAL_ENTRIES,
  parseRefusalMessages,
  upstreamBillableCategories,
  type RefusalRuleDraft,
} from '../lib/refusal-billing'

type Props = {
  rule: RefusalRuleDraft
  disabled: boolean
  onChange: (rule: RefusalRuleDraft) => void
}

const fallbackFields = [
  'bill_empty_category',
  'bill_missing_category',
  'bill_unknown_category',
] as const

function RefusalCategories(props: Props) {
  const { t } = useTranslation()
  const id = useId()
  const [newCode, setNewCode] = useState('')
  const following = props.rule.mode === 'upstream'
  const selected = following
    ? upstreamBillableCategories
    : props.rule.billable_categories
  const categories = following
    ? knownRefusalCategories
    : [...new Set([...knownRefusalCategories, ...selected])]
  const code = newCode.trim()
  const canAdd =
    billableCategoryCode.safeParse(code).success &&
    !categories.includes(code) &&
    selected.length < MAX_REFUSAL_ENTRIES
  const fallbackLabels = {
    bill_empty_category: t('Uncategorized refusal'),
    bill_missing_category: t('Category missing'),
    bill_unknown_category: t('Unknown category'),
  }

  return (
    <FieldSet>
      <FieldLegend>{t('Billable Claude refusal categories')}</FieldLegend>
      <FieldDescription>
        {t('These rules apply to refusals before any billable output.')}
      </FieldDescription>
      <FieldGroup className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
        {categories.map((category) => (
          <Field orientation='horizontal' key={category}>
            <Checkbox
              id={`${id}-${category}`}
              checked={selected.includes(category)}
              disabled={
                props.disabled ||
                following ||
                (!selected.includes(category) &&
                  selected.length >= MAX_REFUSAL_ENTRIES)
              }
              onCheckedChange={(checked) =>
                props.onChange({
                  ...props.rule,
                  billable_categories: checked
                    ? [...selected, category]
                    : selected.filter((item) => item !== category),
                })
              }
            />
            <FieldLabel
              htmlFor={`${id}-${category}`}
              className='min-w-0 font-mono text-xs break-all'
            >
              {category}
            </FieldLabel>
          </Field>
        ))}
      </FieldGroup>
      {!following && (
        <Field>
          <FieldLabel htmlFor={`${id}-new`}>{t('Category code')}</FieldLabel>
          <FieldDescription>
            {t(
              'Extra categories are billed when selected and follow the unknown category rule when removed.'
            )}
          </FieldDescription>
          <div className='flex flex-wrap items-center gap-2'>
            <Input
              id={`${id}-new`}
              className='min-w-36 flex-1'
              disabled={props.disabled}
              value={newCode}
              maxLength={64}
              onChange={(event) => setNewCode(event.target.value)}
            />
            <Button
              type='button'
              variant='outline'
              disabled={props.disabled || !canAdd}
              onClick={() => {
                props.onChange({
                  ...props.rule,
                  billable_categories: [...selected, code],
                })
                setNewCode('')
              }}
            >
              {t('Add category')}
            </Button>
          </div>
        </Field>
      )}
      <FieldGroup className='gap-3'>
        {fallbackFields.map((field) => (
          <Field orientation='horizontal' key={field}>
            <Checkbox
              id={`${id}-${field}`}
              checked={
                following
                  ? field === 'bill_missing_category'
                  : props.rule[field]
              }
              disabled={props.disabled || following}
              onCheckedChange={(checked) =>
                props.onChange({ ...props.rule, [field]: checked === true })
              }
            />
            <FieldLabel htmlFor={`${id}-${field}`}>
              {fallbackLabels[field]}
            </FieldLabel>
          </Field>
        ))}
      </FieldGroup>
    </FieldSet>
  )
}

function RefusalPreview(props: Pick<Props, 'rule'>) {
  const { t } = useTranslation()
  const id = useId()
  const [selection, setSelection] = useState('general_harms')
  const messages = parseRefusalMessages(props.rule.messagesText)
  const categories = [
    ...new Set([
      ...knownRefusalCategories,
      ...props.rule.billable_categories,
      ...Object.keys(messages ?? {}),
    ]),
  ].filter((code) => code !== 'default')
  const category =
    categories.includes(selection) || selection.startsWith('#')
      ? selection
      : 'general_harms'
  const rule = props.rule
  const following = rule.mode === 'upstream'
  const billable = following
    ? upstreamBillableCategories
    : rule.billable_categories
  let charges = billable.includes(category)
  if (category === '#empty') charges = !following && rule.bill_empty_category
  else if (category === '#missing')
    charges = following || rule.bill_missing_category
  else if (!charges && !knownRefusalCategories.includes(category)) {
    charges = !following && rule.bill_unknown_category
  }

  return (
    <FieldSet>
      <FieldLegend>{t('Preview')}</FieldLegend>
      <Field>
        <FieldLabel htmlFor={id}>{t('Refusal category')}</FieldLabel>
        <NativeSelect
          id={id}
          value={category}
          onChange={(event) => setSelection(event.target.value)}
        >
          {categories.map((code) => (
            <NativeSelectOption key={code} value={code}>
              {code}
            </NativeSelectOption>
          ))}
          <NativeSelectOption value='#empty'>
            {t('Uncategorized refusal')}
          </NativeSelectOption>
          <NativeSelectOption value='#missing'>
            {t('Category missing')}
          </NativeSelectOption>
          <NativeSelectOption value='#unknown'>
            {t('Unknown category')}
          </NativeSelectOption>
        </NativeSelect>
      </Field>
      <Alert>
        <AlertDescription className='break-words'>
          <p>
            {charges ? t('Bill by model usage') : t('Refusal charge waived')}
          </p>
          <p>
            {messages?.[category]?.trim() ||
              messages?.default?.trim() ||
              t('The model refused to answer this request.')}
          </p>
        </AlertDescription>
      </Alert>
    </FieldSet>
  )
}

const validateMessages = (value: string) => parseRefusalMessages(value) !== null

export function RefusalRuleFields(props: Props) {
  const { t } = useTranslation()
  if (props.rule.mode === 'disabled') {
    return (
      <Alert>
        <AlertDescription>
          {t('Claude refusals use the existing billing behavior.')}
        </AlertDescription>
      </Alert>
    )
  }

  const messagesValid = validateMessages(props.rule.messagesText)
  return (
    <FieldGroup>
      <RefusalCategories {...props} />
      <Separator />
      <FieldSet>
        <FieldLegend>{t('Refusal messages')}</FieldLegend>
        <FieldDescription>
          {t(
            'The default key is used when there is no message for the refusal category.'
          )}
        </FieldDescription>
        <JsonEditor
          value={props.rule.messagesText}
          onChange={(messagesText) =>
            props.onChange({ ...props.rule, messagesText })
          }
          disabled={props.disabled}
          keyLabel={t('Category')}
          valueLabel={t('Client message')}
          keyPlaceholder='default'
          valuePlaceholder={t('Client message')}
          maxRows={MAX_REFUSAL_ENTRIES}
          validate={validateMessages}
        />
        {!messagesValid && (
          <FieldError>
            {t(
              'Enter unique category codes and text messages of up to 512 characters.'
            )}
          </FieldError>
        )}
      </FieldSet>
      <Separator />
      <RefusalPreview rule={props.rule} />
    </FieldGroup>
  )
}
