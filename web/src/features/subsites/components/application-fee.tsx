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
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import {
  subsiteKeys,
  subsites,
  type SubsiteApplicationFee,
  type SubsiteApplicationFeePolicy,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

const quota = z.number().int().min(0).max(Number.MAX_SAFE_INTEGER)
const schema = z
  .object({
    application_enabled: z.boolean(),
    version: z.number().int().nonnegative(),
    enabled: z.boolean(),
    minimum_paid_quota: quota,
    fee_quota: quota,
  })
  .refine(
    (value) =>
      !value.enabled || value.minimum_paid_quota > 0 || value.fee_quota > 0,
    {
      path: ['fee_quota'],
      message:
        'Enter an application fee or a free application threshold greater than zero.',
    }
  )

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
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(schema),
    values: props.settings,
  })
  const [applicationsEnabled, feeEnabled, feeQuota, minimumPaidQuota] =
    useWatch({
      control: form.control,
      name: [
        'application_enabled',
        'enabled',
        'fee_quota',
        'minimum_paid_quota',
      ],
    })
  const paidApplicationsPaused =
    props.settings.platform_funding_enabled === false &&
    applicationsEnabled &&
    feeEnabled &&
    feeQuota > 0
  const save = useMutation({
    mutationFn: async (input: SubsiteApplicationFee) => {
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
          <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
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
                  name='minimum_paid_quota'
                  label={t('Free application threshold (quota units)')}
                  type='number'
                  required
                />
                <TextField
                  control={form.control}
                  name='fee_quota'
                  label={t('Application fee (quota units)')}
                  type='number'
                  required
                />
              </div>
              {paidApplicationsPaused && (
                <Alert>
                  <AlertDescription>
                    <p>
                      {t(
                        'You can save these settings. Paid applications will resume when the main site wallet can process payments.'
                      )}
                    </p>
                    {minimumPaidQuota > 0 && (
                      <p>
                        {t(
                          'Users who meet the free application threshold can still apply.'
                        )}
                      </p>
                    )}
                  </AlertDescription>
                </Alert>
              )}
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
