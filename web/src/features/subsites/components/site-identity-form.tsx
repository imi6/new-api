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
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import type { z } from 'zod'

import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Textarea } from '@/components/ui/textarea'

import { applicationSchema, createSubsiteSchema } from '../lib/schemas'
import { TextField } from './text-field'

export function SubsiteApplicationForm(props: {
  onSubmit: (input: z.infer<typeof applicationSchema>) => void
  pending: boolean
  disabled: boolean
  amount?: string
}) {
  const { t } = useTranslation()
  const form = useForm({
    resolver: zodResolver(applicationSchema),
    defaultValues: { name: '', slug: '', contact: '', reason: '' },
  })

  return (
    <Form {...form}>
      <form className='grid gap-4' onSubmit={form.handleSubmit(props.onSubmit)}>
        <div className='grid gap-4 sm:grid-cols-2'>
          <TextField
            control={form.control}
            name='name'
            label={t('Site Name')}
            required
          />
          <TextField
            control={form.control}
            name='slug'
            label={t('Subdomain prefix')}
            required
          />
        </div>
        <TextField control={form.control} name='contact' label={t('Contact')} />
        <FormField
          control={form.control}
          name='reason'
          render={({ field }) => (
            <FormItem>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <FormLabel>{t('Application reason')}</FormLabel>
                <span
                  className='text-muted-foreground text-xs tabular-nums'
                  aria-hidden='true'
                >
                  {[...(field.value ?? '')].length}/1000
                </span>
              </div>
              <FormControl>
                <Textarea
                  {...field}
                  rows={4}
                  placeholder={t(
                    'Add a short description of how you plan to use your subsite.'
                  )}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <div className='flex flex-wrap items-center justify-end gap-3 border-t pt-4'>
          {props.amount && (
            <p className='text-muted-foreground mr-auto text-xs'>
              {t(
                'The application fee is returned to your balance if the application is rejected or withdrawn.'
              )}
            </p>
          )}
          <Button type='submit' disabled={props.pending || props.disabled}>
            {props.amount
              ? t('Pay {{amount}} and submit', { amount: props.amount })
              : t('Submit application')}
          </Button>
        </div>
      </form>
    </Form>
  )
}

export function CreateSubsiteForm(props: {
  onSubmit: (input: z.infer<typeof createSubsiteSchema>) => void
  pending: boolean
}) {
  const { t } = useTranslation()
  const form = useForm({
    resolver: zodResolver(createSubsiteSchema),
    defaultValues: { owner_id: 0, name: '', slug: '' },
  })

  return (
    <Form {...form}>
      <form className='grid gap-4' onSubmit={form.handleSubmit(props.onSubmit)}>
        <TextField
          control={form.control}
          name='owner_id'
          label={t('Owner user ID')}
          type='number'
          required
        />
        <TextField
          control={form.control}
          name='name'
          label={t('Site Name')}
          required
        />
        <TextField
          control={form.control}
          name='slug'
          label={t('Subdomain prefix')}
          required
        />
        <div className='flex justify-end'>
          <Button type='submit' disabled={props.pending}>
            {t('Create subsite')}
          </Button>
        </div>
      </form>
    </Form>
  )
}
