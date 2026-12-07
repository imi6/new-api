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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/ui/field'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  refusalFormSchema,
  toRefusalDraft,
  toRefusalRule,
  type RefusalConfig,
  type RefusalForm,
  type RefusalRuleDraft,
} from '../lib/refusal-billing'
import {
  getRefusalBilling,
  refusalBillingQueryKey,
  saveRefusalBilling,
} from '../refusal-billing-api'
import { RefusalRuleFields } from './refusal-rule-fields'

type DialogProps = {
  groups: string[]
  onClose: () => void
}

type FormProps = DialogProps & {
  config: RefusalConfig
  onReload: () => void
}

function RefusalBillingForm(props: FormProps) {
  const { t } = useTranslation()
  const formId = useId()
  const client = useQueryClient()
  const [scope, setScope] = useState('')
  const form = useForm<RefusalForm>({
    resolver: zodResolver(refusalFormSchema),
    mode: 'onChange',
    defaultValues: {
      platform: toRefusalDraft(props.config.platform),
      groups: Object.fromEntries(
        Object.entries(props.config.groups).map(([group, rule]) => [
          group,
          toRefusalDraft(rule),
        ])
      ),
    },
  })
  const platform = useWatch({ control: form.control, name: 'platform' })
  const groups = useWatch({ control: form.control, name: 'groups' })
  const hasGroupOverride = Object.hasOwn(groups, scope)
  let selection: RefusalRuleDraft | undefined = platform
  if (scope) selection = hasGroupOverride ? groups[scope] : undefined
  const effective = selection ?? platform
  const mode = selection?.mode ?? 'inherit'
  const groupNames = [...new Set([...props.groups, ...Object.keys(groups)])]
    .filter((group) => group && group !== 'auto')
    .sort()
  const mutation = useMutation({
    mutationFn: saveRefusalBilling,
    onSuccess: (saved) => {
      client.setQueryData(refusalBillingQueryKey, saved)
      toast.success(t('Settings updated successfully'))
      props.onClose()
    },
    meta: { errorToast: false },
  })

  const updateRule = (rule: RefusalRuleDraft) => {
    const updateOptions = { shouldDirty: true, shouldValidate: true }
    if (scope)
      form.setValue('groups', { ...groups, [scope]: rule }, updateOptions)
    else form.setValue('platform', rule, updateOptions)
  }
  const onSubmit = form.handleSubmit((draft) => {
    mutation.mutate({
      revision: props.config.revision,
      platform: toRefusalRule(draft.platform),
      groups: Object.fromEntries(
        Object.entries(draft.groups).map(([group, rule]) => [
          group,
          toRefusalRule(rule),
        ])
      ),
    })
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) props.onClose()
      }}
      title={t('Upstream refusal billing')}
      description={t(
        'Configure how Claude refusals are billed and what users see.'
      )}
      contentClassName='sm:max-w-2xl'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            disabled={mutation.isPending}
            onClick={props.onClose}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form={formId}
            disabled={
              mutation.isPending ||
              !form.formState.isDirty ||
              !form.formState.isValid
            }
          >
            {mutation.isPending ? t('Saving...') : t('Save changes')}
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={onSubmit} noValidate>
        <FieldGroup>
          <div className='grid gap-4 sm:grid-cols-2'>
            <Field>
              <FieldLabel htmlFor={`${formId}-scope`}>
                {t('Applies to')}
              </FieldLabel>
              <NativeSelect
                id={`${formId}-scope`}
                className='w-full'
                value={scope}
                disabled={mutation.isPending}
                onChange={(event) => setScope(event.target.value)}
              >
                <NativeSelectOption value=''>
                  {t('Platform defaults')}
                </NativeSelectOption>
                {groupNames.map((group) => (
                  <NativeSelectOption key={group} value={group}>
                    {group}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </Field>
            <Field>
              <FieldLabel htmlFor={`${formId}-mode`}>
                {t('Billing mode')}
              </FieldLabel>
              <NativeSelect
                id={`${formId}-mode`}
                className='w-full'
                value={mode}
                disabled={mutation.isPending}
                onChange={(event) => {
                  const next = event.target.value
                  if (next === 'inherit' && scope) {
                    const remaining = { ...groups }
                    delete remaining[scope]
                    form.setValue('groups', remaining, {
                      shouldDirty: true,
                      shouldValidate: true,
                    })
                  } else if (
                    next === 'disabled' ||
                    next === 'upstream' ||
                    next === 'custom'
                  ) {
                    updateRule({ ...effective, mode: next })
                  }
                }}
              >
                {scope && (
                  <NativeSelectOption value='inherit'>
                    {t('Inherit platform settings')}
                  </NativeSelectOption>
                )}
                <NativeSelectOption value='disabled'>
                  {t('Disabled')}
                </NativeSelectOption>
                <NativeSelectOption value='upstream'>
                  {t('Follow upstream')}
                </NativeSelectOption>
                <NativeSelectOption value='custom'>
                  {t('Custom')}
                </NativeSelectOption>
              </NativeSelect>
            </Field>
          </div>
          {scope && !selection && (
            <FieldDescription>
              {t('This group inherits the platform refusal policy.')}
            </FieldDescription>
          )}
          <RefusalRuleFields
            key={scope}
            rule={effective}
            disabled={!selection || mutation.isPending}
            onChange={updateRule}
          />
          {form.formState.isDirty && !form.formState.isValid && (
            <FieldError>
              {t('Fix the refusal message configuration before saving.')}
            </FieldError>
          )}
          {mutation.isError && (
            <div className='flex flex-wrap items-center gap-2'>
              <FieldError>{getServerErrorMessage(mutation.error)}</FieldError>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={props.onReload}
              >
                {t('Reload settings')}
              </Button>
            </div>
          )}
        </FieldGroup>
      </form>
    </Dialog>
  )
}

export function RefusalBillingDialog(props: DialogProps) {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: refusalBillingQueryKey,
    queryFn: ({ signal }) => getRefusalBilling(signal),
    meta: { errorToast: false },
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })

  if (query.data && !query.isFetching && !query.isError) {
    return (
      <RefusalBillingForm
        key={query.data.revision}
        config={query.data}
        groups={props.groups}
        onClose={props.onClose}
        onReload={() => void query.refetch()}
      />
    )
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={t('Upstream refusal billing')}
    >
      {query.isError ? (
        <ErrorState
          description={getServerErrorMessage(query.error)}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <LoadingState />
      )}
    </Dialog>
  )
}
