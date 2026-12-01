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
import { useMutation } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { formatTimestamp } from '@/lib/format'

import { subsites } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

const recoverySchema = z.object({
  userId: z.number().int().positive().max(Number.MAX_SAFE_INTEGER),
  verification_reference: z.string().trim().min(1, 'Required').max(128),
})

export function SubsiteRecoveryPanel({ siteId }: { siteId: number }) {
  const { t } = useTranslation()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(recoverySchema),
    defaultValues: { verification_reference: '' },
  })
  const send = useMutation({
    mutationFn: async ({
      userId,
      verification_reference,
    }: z.infer<typeof recoverySchema>) => {
      const proof = await verification.authorize(
        siteId,
        `user_recovery/${userId}`,
        { verification_reference }
      )
      if (!proof) return
      return subsites.sendRecoveryEmail(siteId, userId, proof)
    },
    onSuccess: (receipt) => {
      if (receipt) form.reset()
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite account recovery')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        <p className='text-muted-foreground text-sm'>
          {t(
            'Verify the user’s identity before sending a recovery email to their linked address.'
          )}
        </p>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => send.mutate(input))}>
            <fieldset
              disabled={send.isPending}
              className='grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end'
            >
              <TextField
                control={form.control}
                name='userId'
                label={t('User ID')}
                type='number'
                required
              />
              <TextField
                control={form.control}
                name='verification_reference'
                label={t('Identity verification reference')}
                required
              />
              <Button type='submit'>{t('Send recovery email')}</Button>
            </fieldset>
          </form>
        </Form>
        {send.data && (
          <p role='status' className='rounded-lg border p-3 text-sm'>
            {t('Recovery email sent. The link expires at {{time}}.', {
              time: formatTimestamp(send.data.expires_at),
            })}
          </p>
        )}
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
