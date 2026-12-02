import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import type { z } from 'zod'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { toIntlLocale } from '@/i18n/languages'

import type { SubsiteGroup } from '../api'
import {
  clampGroupRatio,
  displayRetailRatio,
  formatGroupRatio,
  formatGroupSpread,
  groupRatioCeiling,
} from '../lib/group-pricing'
import { ownerGroupSchema } from '../lib/schemas'
import { TextField } from './text-field'

export function OwnerGroupDialog(props: {
  group: SubsiteGroup
  maxMarkup: number
  busy: boolean
  focusName?: boolean
  onClose: () => void
  onSave: (group: SubsiteGroup) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const formId = useId()
  const group = props.group
  const floor = group.base_ratio
  const ceiling = groupRatioCeiling(floor, props.maxMarkup)
  const form = useForm<z.infer<typeof ownerGroupSchema>>({
    resolver: zodResolver(ownerGroupSchema),
    defaultValues: {
      enabled: group.enabled,
      display_name: group.display_name,
      description: group.description,
      retail_ratio: displayRetailRatio(
        group.retail_ratio,
        floor,
        props.maxMarkup
      ),
      sort_order: group.sort_order ?? 0,
    },
  })
  const retail = useWatch({ control: form.control, name: 'retail_ratio' })
  const range = t('Allowed range: {{min}} to {{max}}', {
    min: formatGroupRatio(floor, locale),
    max: formatGroupRatio(ceiling, locale),
  })
  const percent = new Intl.NumberFormat(locale, {
    style: 'percent',
    minimumFractionDigits: 1,
    maximumFractionDigits: 2,
    signDisplay: 'exceptZero',
  })

  return (
    <Dialog
      open
      title={t('Edit group: {{name}}', { name: group.group_name })}
      titleClassName='break-words'
      contentClassName='sm:max-w-md'
      onOpenChange={(open) => {
        if (!open && !props.busy) props.onClose()
      }}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            disabled={props.busy}
            onClick={props.onClose}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form={formId}
            disabled={props.busy || !form.formState.isDirty}
          >
            {t('Save changes')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form
          id={formId}
          noValidate
          onSubmit={form.handleSubmit((values) => {
            if (props.busy || !group.authorized) return
            const priceChanged = values.retail_ratio !== group.retail_ratio
            let retailRatio = values.retail_ratio
            // 管理员调整底价后，仍可隐藏旧报价；修改价格或上架时才要求其处于现行区间。
            if (priceChanged || values.enabled) {
              const serverCeiling = Math.min(100000, floor * props.maxMarkup)
              const acceptedCeiling = Math.max(ceiling, serverCeiling)
              if (
                values.retail_ratio < floor ||
                values.retail_ratio > acceptedCeiling
              ) {
                form.setError(
                  'retail_ratio',
                  { message: range },
                  { shouldFocus: true }
                )
                return
              }
              if (priceChanged || retailRatio > serverCeiling) {
                retailRatio = clampGroupRatio(
                  retailRatio,
                  floor,
                  props.maxMarkup
                )
              }
            }
            props.onSave({
              ...group,
              ...values,
              retail_ratio: retailRatio,
              sort_order: values.sort_order ?? 0,
            })
          })}
        >
          <fieldset disabled={props.busy} className='grid gap-4'>
            <FormField
              control={form.control}
              name='enabled'
              render={({ field }) => (
                <FormItem className='flex items-center justify-between gap-3 rounded-lg border px-3 py-2.5'>
                  <FormLabel>{t('Show this group to subsite users')}</FormLabel>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='display_name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Display name')}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      autoFocus={props.focusName}
                      placeholder={group.group_name}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Leave blank to use the platform group name.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='description'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Group description')}</FormLabel>
                  <FormControl>
                    <Textarea {...field} rows={2} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className='grid gap-3 sm:grid-cols-[2fr_1fr]'>
              <FormField
                control={form.control}
                name='retail_ratio'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Retail multiplier')}</FormLabel>
                    <FormControl>
                      <Input
                        {...field}
                        type='number'
                        step='any'
                        required
                        value={Number.isFinite(field.value) ? field.value : ''}
                        onChange={(event) =>
                          field.onChange(event.currentTarget.valueAsNumber)
                        }
                      />
                    </FormControl>
                    <FormDescription>{range}</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <TextField
                control={form.control}
                name='sort_order'
                label={t('Sort order')}
                type='number'
                step='1'
              />
            </div>
            {Number.isFinite(retail) && floor > 0 && (
              <p
                role='status'
                className={
                  retail >= floor
                    ? 'text-success text-sm font-medium'
                    : 'text-destructive text-sm font-medium'
                }
              >
                {t('Estimated markup: {{spread}} ({{percent}})', {
                  spread: formatGroupSpread(retail, floor, locale),
                  percent: percent.format((retail - floor) / floor),
                })}
              </p>
            )}
          </fieldset>
        </form>
      </Form>
    </Dialog>
  )
}
