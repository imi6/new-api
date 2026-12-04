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
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  subsiteKeys,
  subsites,
  type Subsite,
  type SubsiteRewardPolicy,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

const integer = z.number().int().min(0).max(Number.MAX_SAFE_INTEGER)
const rule = z
  .object({
    enabled: z.boolean(),
    quota: integer,
    daily_limit: integer,
    total_limit: integer,
  })
  .superRefine((values, context) => {
    if (!values.enabled) return
    if (values.quota === 0) {
      context.addIssue({
        code: 'custom',
        path: ['quota'],
        message: 'Enter an amount greater than zero',
      })
    }
    for (const field of ['daily_limit', 'total_limit'] as const) {
      if (values[field] < values.quota) {
        context.addIssue({
          code: 'custom',
          path: [field],
          message: 'The budget must cover at least one reward.',
        })
      }
    }
  })
const schema = z
  .object({
    telegram_notifications: z.boolean(),
    checkin: rule,
    telegram_trial: rule,
    consume_rebate_daily_limit: integer,
    consume_rebate_total_limit: integer,
  })
  .superRefine((values, context) => {
    if (values.consume_rebate_total_limit < values.consume_rebate_daily_limit) {
      context.addIssue({
        code: 'custom',
        path: ['consume_rebate_total_limit'],
        message: 'The total budget must be at least the daily budget.',
      })
    }
  })

export function SubsiteRewardPanel({ site }: { site: Subsite }) {
  const query = useQuery({
    queryKey: subsiteKeys.adminRewards(site.id),
    queryFn: ({ signal }) => subsites.adminRewards(site.id, signal),
  })
  if (query.isPending) return <LoadingState />
  if (query.isError) return <ErrorState onRetry={() => void query.refetch()} />
  return (
    <RewardForm
      key={`${site.id}:${query.data.version}`}
      site={site}
      settings={query.data}
    />
  )
}

function RewardForm({
  site,
  settings,
}: {
  site: Subsite
  settings: SubsiteRewardPolicy
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: {
      telegram_notifications: settings.telegram_notifications,
      checkin: settings.checkin,
      telegram_trial: settings.telegram_trial,
      consume_rebate_daily_limit: settings.consume_rebate_daily_limit,
      consume_rebate_total_limit: settings.consume_rebate_total_limit,
    },
  })
  const save = useMutation({
    mutationFn: async (values: z.infer<typeof schema>) => {
      const proof = await verification.authorize(site.id, 'reward_policy', {
        ...values,
        site_id: site.id,
        version: settings.version,
      })
      if (!proof) return false
      await subsites.saveRewards(site.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      await client.invalidateQueries({
        queryKey: subsiteKeys.adminRewards(site.id),
      })
      toast.success(t('Saved successfully'))
    },
  })
  const readOnly = site.status === 'closed' || save.isPending
  const toggles = [
    {
      name: 'telegram_notifications',
      label: t('Telegram notifications'),
      rule: null,
    },
    { name: 'checkin.enabled', label: t('Check-in rewards'), rule: 'checkin' },
    {
      name: 'telegram_trial.enabled',
      label: t('Telegram trial rewards'),
      rule: 'telegram_trial',
    },
  ] as const
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite rewards')}</CardTitle>
      </CardHeader>
      <CardContent>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
            <fieldset className='grid gap-4' disabled={readOnly}>
              {toggles.map(({ name, label, rule }) => (
                <div className='grid gap-3 rounded-lg border p-3' key={name}>
                  <FormField
                    control={form.control}
                    name={name}
                    render={({ field }) => (
                      <FormItem className='flex items-center gap-2'>
                        <FormControl>
                          <Switch
                            checked={field.value}
                            onCheckedChange={field.onChange}
                            disabled={readOnly}
                          />
                        </FormControl>
                        <FormLabel>{label}</FormLabel>
                      </FormItem>
                    )}
                  />
                  {rule && (
                    <div className='grid gap-3 sm:grid-cols-3'>
                      <TextField
                        control={form.control}
                        name={`${rule}.quota`}
                        label={t('Reward quota units')}
                        type='number'
                      />
                      <TextField
                        control={form.control}
                        name={`${rule}.daily_limit`}
                        label={t('Daily budget (quota units)')}
                        type='number'
                      />
                      <TextField
                        control={form.control}
                        name={`${rule}.total_limit`}
                        label={t('Total budget (quota units)')}
                        type='number'
                      />
                    </div>
                  )}
                </div>
              ))}
              <div className='grid gap-3 rounded-lg border p-3'>
                <p className='text-sm font-medium'>{t('Consumption rebate')}</p>
                <p className='text-muted-foreground text-sm'>
                  {t('Inherits the main site rebate rate of {{rate}}%.', {
                    rate: formatNumber(settings.base_rate_bps / 100, locale),
                  })}
                </p>
                {!site.mixed_rebates && (
                  <p className='text-muted-foreground text-sm'>
                    {t(
                      'Enable combined rebates and commission in the subsite policy to apply this rebate.'
                    )}
                  </p>
                )}
                <p className='text-muted-foreground text-sm'>
                  {t(
                    'The subsite rebate budget is optional. Set both limits to 0 to remove the additional subsite cap.'
                  )}
                </p>
                <div className='grid gap-3 sm:grid-cols-2'>
                  <TextField
                    control={form.control}
                    name='consume_rebate_daily_limit'
                    label={t('Daily budget (quota units)')}
                    type='number'
                  />
                  <TextField
                    control={form.control}
                    name='consume_rebate_total_limit'
                    label={t('Total budget (quota units)')}
                    type='number'
                  />
                </div>
              </div>
              {site.status !== 'closed' && (
                <div>
                  <Button type='submit' disabled={!form.formState.isDirty}>
                    {t('Save changes')}
                  </Button>
                </div>
              )}
            </fieldset>
          </form>
        </Form>
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
