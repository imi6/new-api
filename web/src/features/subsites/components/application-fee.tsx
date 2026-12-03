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
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { getCurrencyLabel, isCurrencyDisplayEnabled } from '@/lib/currency'
import { parseQuotaFromDollars, quotaUnitsToDollars } from '@/lib/format'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  subsiteKeys,
  subsites,
  type SubsiteApplicationFee,
  type SubsiteApplicationFeePolicy,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

const amount = z
  .number({ error: 'Invalid amount' })
  .nonnegative('Invalid amount')
const formSchema = z.object({
  application_enabled: z.boolean(),
  automatic_approval: z.boolean(),
  default_mixed_rebates: z.boolean(),
  version: z.number().int().nonnegative(),
  enabled: z.boolean(),
  minimum_paid_amount: amount,
  fee_amount: amount,
})

function toApplicationQuota(amount: number, originalQuota: number): number {
  // 未改动的金额沿用原额度，避免各币种换算时的浮点精度损失。
  return amount === quotaUnitsToDollars(originalQuota)
    ? originalQuota
    : parseQuotaFromDollars(amount)
}

export function ApplicationFeePolicy() {
  const settings = useQuery({
    queryKey: subsiteKeys.applicationFee,
    queryFn: ({ signal }) => subsites.applicationFee(signal),
  })
  if (settings.isPending) return <LoadingState />
  if (settings.isError) {
    return <ErrorState onRetry={() => void settings.refetch()} />
  }
  return <ApplicationFeeForm settings={settings.data} />
}

function ApplicationFeeForm(props: { settings: SubsiteApplicationFeePolicy }) {
  const { t } = useTranslation()
  useSystemConfigStore((state) => state.config.currency)
  const currencyDisplay = isCurrencyDisplayEnabled()
  const currencyLabel = currencyDisplay ? getCurrencyLabel() : t('Tokens')
  const schema = formSchema.superRefine((input, context) => {
    const minimumPaidQuota = toApplicationQuota(
      input.minimum_paid_amount,
      props.settings.minimum_paid_quota
    )
    const feeQuota = toApplicationQuota(
      input.fee_amount,
      props.settings.fee_quota
    )
    for (const [path, value, quota] of [
      ['minimum_paid_amount', input.minimum_paid_amount, minimumPaidQuota],
      ['fee_amount', input.fee_amount, feeQuota],
    ] as const) {
      if (
        !Number.isSafeInteger(quota) ||
        quota < 0 ||
        (value > 0 && quota === 0) ||
        (!currencyDisplay && !Number.isInteger(value))
      ) {
        context.addIssue({
          code: 'custom',
          path: [path],
          message: 'Invalid amount',
        })
      }
    }
    if (input.enabled && minimumPaidQuota === 0 && feeQuota === 0) {
      context.addIssue({
        code: 'custom',
        path: ['fee_amount'],
        message:
          'Enter an application fee or a free application threshold greater than zero.',
      })
    }
  })
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(schema),
    values: {
      application_enabled: props.settings.application_enabled,
      automatic_approval: props.settings.automatic_approval ?? true,
      default_mixed_rebates: props.settings.default_mixed_rebates ?? false,
      version: props.settings.version,
      enabled: props.settings.enabled,
      minimum_paid_amount: quotaUnitsToDollars(
        props.settings.minimum_paid_quota
      ),
      fee_amount: quotaUnitsToDollars(props.settings.fee_quota),
    },
  })
  const [applicationsEnabled, feeEnabled, feeAmount, minimumPaidAmount] =
    useWatch({
      control: form.control,
      name: [
        'application_enabled',
        'enabled',
        'fee_amount',
        'minimum_paid_amount',
      ],
    })
  const paidApplicationsPaused =
    props.settings.platform_funding_enabled === false &&
    applicationsEnabled &&
    feeEnabled &&
    feeAmount > 0
  const save = useMutation({
    mutationFn: async (
      input: SubsiteApplicationFee & {
        automatic_approval: boolean
        default_mixed_rebates: boolean
      }
    ) => {
      const proof = await verification.authorize(0, 'application_fee', input)
      if (!proof) return false
      await subsites.saveApplicationFee(proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite application settings')}</CardTitle>
      </CardHeader>
      <CardContent>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit((input) => {
              save.mutate({
                application_enabled: input.application_enabled,
                automatic_approval: input.automatic_approval,
                version: input.version,
                enabled: input.enabled,
                minimum_paid_quota: toApplicationQuota(
                  input.minimum_paid_amount,
                  props.settings.minimum_paid_quota
                ),
                fee_quota: toApplicationQuota(
                  input.fee_amount,
                  props.settings.fee_quota
                ),
                default_mixed_rebates: input.default_mixed_rebates,
              })
            })}
          >
            <fieldset className='grid gap-4' disabled={save.isPending}>
              <FormField
                control={form.control}
                name='application_enabled'
                render={({ field }) => (
                  <FormItem className='flex items-center gap-2'>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={save.isPending}
                      />
                    </FormControl>
                    <FormLabel>{t('Accept subsite applications')}</FormLabel>
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='automatic_approval'
                render={({ field }) => (
                  <FormItem className='grid grid-cols-[auto_1fr] items-start gap-x-2 gap-y-1'>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={save.isPending}
                      />
                    </FormControl>
                    <FormLabel>
                      {t('Automatically approve subsite applications')}
                    </FormLabel>
                    <FormDescription className='col-start-2'>
                      {t(
                        'Eligible new applications are approved automatically. If approval fails, they stay pending for manual review.'
                      )}
                    </FormDescription>
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='enabled'
                render={({ field }) => (
                  <FormItem className='flex items-center gap-2'>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={save.isPending}
                      />
                    </FormControl>
                    <FormLabel>{t('Charge an application fee')}</FormLabel>
                  </FormItem>
                )}
              />
              <div className='grid gap-4 sm:grid-cols-2'>
                <TextField
                  control={form.control}
                  name='minimum_paid_amount'
                  label={`${t('Recharge threshold for a free application')} (${currencyLabel})`}
                  type='number'
                  step={currencyDisplay ? 'any' : '1'}
                  required
                />
                <TextField
                  control={form.control}
                  name='fee_amount'
                  label={`${t('Subsite application fee')} (${currencyLabel})`}
                  type='number'
                  step={currencyDisplay ? 'any' : '1'}
                  required
                />
              </div>
              {minimumPaidAmount > 0 && (
                <p className='text-muted-foreground text-sm'>
                  {t(
                    'Only principal from successful main-site recharges and redemption code credits count toward the threshold.'
                  )}
                </p>
              )}
              {paidApplicationsPaused && (
                <Alert>
                  <AlertDescription>
                    <p>
                      {t(
                        'You can save these settings. Paid applications will resume when the main site wallet can process payments.'
                      )}
                    </p>
                    {minimumPaidAmount > 0 && (
                      <p>
                        {t(
                          'Users who meet the free application threshold can still apply.'
                        )}
                      </p>
                    )}
                  </AlertDescription>
                </Alert>
              )}
              <FormField
                control={form.control}
                name='default_mixed_rebates'
                render={({ field }) => (
                  <FormItem className='grid grid-cols-[auto_1fr] items-start gap-x-2 gap-y-1 border-t pt-4'>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={save.isPending}
                      />
                    </FormControl>
                    <FormLabel>
                      {t(
                        'Enable combined rebates and commission for new subsites'
                      )}
                    </FormLabel>
                    <FormDescription className='col-start-2'>
                      {t(
                        'This setting applies to subsites created by an administrator or approved after it is saved.'
                      )}
                    </FormDescription>
                  </FormItem>
                )}
              />
              <div>
                <Button type='submit' disabled={!form.formState.isDirty}>
                  {t('Save changes')}
                </Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
