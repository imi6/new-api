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
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Markdown } from '@/components/ui/markdown'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'

import { subsites, subsiteKeys, type Subsite, type SubsiteBrand } from '../api'
import { siteBrandSchema } from '../lib/schemas'
import { TextField } from './text-field'

export function SubsiteBrandForm(props: { site: Subsite; readOnly: boolean }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const form = useForm<SubsiteBrand>({
    resolver: zodResolver(siteBrandSchema),
    defaultValues: {
      name: props.site.name,
      tagline: props.site.tagline || '',
      contact: props.site.contact || '',
      logo_url: props.site.logo_url || '',
      footer: props.site.footer || '',
      model_plaza_description: props.site.model_plaza_description || '',
      show_main_announcements: props.site.show_main_announcements,
    },
  })
  const update = useMutation({
    mutationFn: (body: SubsiteBrand) => subsites.saveBrand(props.site.id, body),
    onSuccess: async (_result, body) => {
      form.reset(body)
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subsiteKeys.all }),
        queryClient.invalidateQueries({ queryKey: ['pricing'] }),
      ])
      toast.success(t('Saved successfully'))
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Branding')}</CardTitle>
      </CardHeader>
      <CardContent>
        <Form {...form}>
          <form
            className='grid gap-4'
            onSubmit={form.handleSubmit((input) => {
              if (!props.readOnly) update.mutate(input)
            })}
          >
            <fieldset
              disabled={props.readOnly || update.isPending}
              className='grid gap-4'
            >
              <div className='grid gap-4 sm:grid-cols-2'>
                <TextField
                  control={form.control}
                  name='name'
                  label={t('Site Name')}
                  required
                />
                <TextField
                  control={form.control}
                  name='tagline'
                  label={t('Site subtitle')}
                />
                <TextField
                  control={form.control}
                  name='contact'
                  label={t('Contact')}
                />
                <TextField
                  control={form.control}
                  name='logo_url'
                  label={t('Logo URL')}
                  type='url'
                />
              </div>
              <TextField
                control={form.control}
                name='footer'
                label={t('Footer')}
              />
              <FormField
                control={form.control}
                name='model_plaza_description'
                render={({ field }) => (
                  <FormItem>
                    <Tabs defaultValue={props.readOnly ? 'preview' : 'edit'}>
                      <FormLabel>
                        {t('Model Square pricing description')}
                      </FormLabel>
                      {!props.readOnly && (
                        <TabsList>
                          <TabsTrigger value='edit'>{t('Edit')}</TabsTrigger>
                          <TabsTrigger value='preview'>
                            {t('Preview')}
                          </TabsTrigger>
                        </TabsList>
                      )}
                      <TabsContent value='edit'>
                        <FormControl>
                          <Textarea
                            {...field}
                            value={field.value ?? ''}
                            rows={5}
                          />
                        </FormControl>
                      </TabsContent>
                      <TabsContent
                        value='preview'
                        className='max-h-80 overflow-y-auto rounded-md border p-3'
                      >
                        <Markdown textOnly>
                          {field.value?.trim() || '—'}
                        </Markdown>
                      </TabsContent>
                    </Tabs>
                    <FormDescription>
                      {t(
                        'Shown on this subsite’s Model Square. Supports Markdown text and links.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='show_main_announcements'
                render={({ field }) => (
                  <FormItem className='flex items-center gap-3'>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={props.readOnly || update.isPending}
                      />
                    </FormControl>
                    <FormLabel>{t('Show platform announcements')}</FormLabel>
                  </FormItem>
                )}
              />
              {!props.readOnly && (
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
    </Card>
  )
}
