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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useFieldArray, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { z } from 'zod'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { subsites, subsiteKeys, type Subsite, type SubsiteGroup } from '../api'
import { subsiteGroupsSchema } from '../lib/schemas'
import { TextField } from './text-field'

type GroupValues = z.infer<typeof subsiteGroupsSchema>

export function OwnerGroups(props: {
  site: Subsite
  groups: SubsiteGroup[]
  readOnly: boolean
}) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const form = useForm<GroupValues>({
    resolver: zodResolver(subsiteGroupsSchema),
    defaultValues: { groups: props.groups },
  })
  const { fields } = useFieldArray({ control: form.control, name: 'groups' })
  const drafts = useWatch({ control: form.control, name: 'groups' })
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [bulkMultiplier, setBulkMultiplier] = useState('')
  const multiplierRangeId = useId()
  const update = useMutation({
    mutationFn: (values: GroupValues) =>
      subsites.saveGroups(props.site.id, values.groups),
    onSuccess: async (_result, values) => {
      form.reset(values)
      setSelected(new Set())
      setBulkMultiplier('')
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const ratio = new Intl.NumberFormat(locale, { maximumFractionDigits: 20 })
  const disabled = props.readOnly || update.isPending
  const groupsByName = new Map(
    props.groups.map((group) => [group.group_name, group])
  )
  const selectedRows = fields.flatMap((group, index) => {
    const original = groupsByName.get(group.group_name)
    if (!selected.has(group.group_name) || !original) return []
    return [
      {
        index,
        min: original.base_ratio,
        max: Math.min(100000, original.base_ratio * props.site.max_markup),
      },
    ]
  })
  const selectedCount = selectedRows.length
  const minimum = selectedRows.reduce((min, row) => Math.max(min, row.min), 0)
  const maximum = selectedRows.reduce(
    (max, row) => Math.min(max, row.max),
    100000
  )
  const canEnable = selectedRows.every(({ index, min, max }) => {
    const multiplier = drafts[index]?.retail_ratio
    return multiplier !== undefined && multiplier >= min && multiplier <= max
  })
  const multiplier = Number(bulkMultiplier)
  const canApplyMultiplier =
    bulkMultiplier !== '' && multiplier >= minimum && multiplier <= maximum

  function setSelectedEnabled(enabled: boolean) {
    for (const { index } of selectedRows) {
      form.setValue(`groups.${index}.enabled`, enabled, { shouldDirty: true })
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Group pricing')}</CardTitle>
      </CardHeader>
      <CardContent>
        {fields.length === 0 ? (
          <EmptyState
            title={t('No groups assigned to this subsite')}
            className='min-h-32'
          />
        ) : (
          <Form {...form}>
            <form
              onSubmit={form.handleSubmit((values) => update.mutate(values))}
            >
              <fieldset disabled={disabled} className='grid gap-4'>
                {!props.readOnly && (
                  <div className='bg-muted/40 space-y-2 rounded-lg border p-3'>
                    <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
                      <label className='flex items-center gap-2 text-sm'>
                        <Checkbox
                          checked={selectedCount === fields.length}
                          indeterminate={
                            selectedCount > 0 && selectedCount < fields.length
                          }
                          onCheckedChange={(checked) =>
                            setSelected(
                              checked
                                ? new Set(
                                    fields.map((group) => group.group_name)
                                  )
                                : new Set()
                            )
                          }
                          disabled={disabled}
                        />
                        {t('Select all')}
                      </label>
                      {selectedCount > 0 && (
                        <>
                          <span
                            role='status'
                            className='text-muted-foreground text-sm'
                          >
                            {t('Selected {{count}}', { count: selectedCount })}
                          </span>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            disabled={disabled || !canEnable}
                            onClick={() => setSelectedEnabled(true)}
                          >
                            {t('Enable')}
                          </Button>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            disabled={disabled}
                            onClick={() => setSelectedEnabled(false)}
                          >
                            {t('Disable')}
                          </Button>
                        </>
                      )}
                    </div>
                    {selectedCount > 0 && (
                      <div className='flex flex-wrap items-end gap-2'>
                        <label className='grid w-40 gap-1 text-sm'>
                          {t('Retail multiplier')}
                          <Input
                            type='number'
                            step='any'
                            value={bulkMultiplier}
                            disabled={disabled}
                            aria-describedby={multiplierRangeId}
                            aria-invalid={
                              bulkMultiplier !== '' && !canApplyMultiplier
                            }
                            onChange={(event) =>
                              setBulkMultiplier(event.currentTarget.value)
                            }
                            onKeyDown={(event) => {
                              if (event.key === 'Enter') event.preventDefault()
                            }}
                          />
                        </label>
                        <Button
                          type='button'
                          variant='outline'
                          disabled={disabled || !canApplyMultiplier}
                          onClick={() => {
                            for (const { index } of selectedRows) {
                              const name =
                                `groups.${index}.retail_ratio` as const
                              form.setValue(name, multiplier, {
                                shouldDirty: true,
                              })
                              form.clearErrors(name)
                            }
                          }}
                        >
                          {t('Apply to draft')}
                        </Button>
                        <p
                          id={multiplierRangeId}
                          className='text-muted-foreground w-full text-xs'
                        >
                          {minimum <= maximum
                            ? t('Allowed range: {{min}} to {{max}}', {
                                min: ratio.format(minimum),
                                max: ratio.format(maximum),
                              })
                            : t('Invalid group settings')}
                        </p>
                      </div>
                    )}
                  </div>
                )}
                {fields.map((group, index) => (
                  <div
                    key={group.id}
                    className='grid gap-4 rounded-lg border p-4'
                  >
                    <div className='flex flex-wrap items-center justify-between gap-3'>
                      <div className='flex min-w-0 items-center gap-3'>
                        {!props.readOnly && (
                          <Checkbox
                            aria-label={t('Select {{name}}', {
                              name: group.group_name,
                            })}
                            checked={selected.has(group.group_name)}
                            disabled={disabled}
                            onCheckedChange={(checked) =>
                              setSelected((current) => {
                                const next = new Set(current)
                                if (checked) next.add(group.group_name)
                                else next.delete(group.group_name)
                                return next
                              })
                            }
                          />
                        )}
                        <div className='min-w-0'>
                          <p className='font-medium break-words'>
                            {group.group_name}
                          </p>
                          <p className='text-muted-foreground text-sm'>
                            {t('Base multiplier')}{' '}
                            {formatNumber(
                              groupsByName.get(group.group_name)?.base_ratio ??
                                0,
                              locale
                            )}
                          </p>
                        </div>
                      </div>
                      <FormField
                        control={form.control}
                        name={`groups.${index}.enabled`}
                        render={({ field }) => (
                          <FormItem className='flex items-center gap-2'>
                            <FormControl>
                              <Switch
                                checked={field.value}
                                onCheckedChange={field.onChange}
                                disabled={props.readOnly || update.isPending}
                              />
                            </FormControl>
                            <FormLabel>{t('Enabled')}</FormLabel>
                          </FormItem>
                        )}
                      />
                    </div>
                    <div className='grid gap-4 sm:grid-cols-3'>
                      <TextField
                        control={form.control}
                        name={`groups.${index}.display_name`}
                        label={t('Display name')}
                      />
                      <TextField
                        control={form.control}
                        name={`groups.${index}.retail_ratio`}
                        label={t('Retail multiplier')}
                        type='number'
                        step='any'
                        required
                      />
                      <TextField
                        control={form.control}
                        name={`groups.${index}.sort_order`}
                        label={t('Sort order')}
                        type='number'
                      />
                    </div>
                    <TextField
                      control={form.control}
                      name={`groups.${index}.description`}
                      label={t('Description')}
                    />
                  </div>
                ))}
                <div>
                  <Button type='submit' disabled={!form.formState.isDirty}>
                    {t('Save changes')}
                  </Button>
                </div>
              </fieldset>
            </form>
          </Form>
        )}
      </CardContent>
    </Card>
  )
}
