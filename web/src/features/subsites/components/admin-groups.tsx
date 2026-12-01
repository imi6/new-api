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
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { getGroupRatios } from '@/features/channels/api'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import {
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteGroup,
  type SubsiteGroupImpact,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { TextField } from './text-field'

const policySchema = z.object({
  base_ratio: z.number().positive().max(100000),
  procurement_rate: z
    .string()
    .trim()
    .refine(
      (value) => value === '' || (Number(value) > 0 && Number(value) <= 100000),
      'Enter a multiplier greater than zero and no more than 100000.'
    ),
  authorized: z.boolean(),
})

export function AdminSubsiteGroups({
  site,
  groups,
}: {
  site: Subsite
  groups: SubsiteGroup[]
}) {
  const { t } = useTranslation()
  const [selected, setSelected] = useState<string | null>(null)
  const readOnly = site.status === 'closed'
  const available = useQuery({
    queryKey: ['group-ratios'],
    queryFn: getGroupRatios,
    staleTime: 60_000,
    enabled: !readOnly,
  })
  const configured = new Set(groups.map((group) => group.group_name))
  const options = Object.keys(available.data ?? {})
    .filter((name) => name !== 'auto' && !configured.has(name))
    .sort()
    .map((name) => ({ value: name, label: name }))
  const initialRatio = selected ? available.data?.[selected] : undefined

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Group authorization')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {groups.length === 0 && (
          <EmptyState
            title={t('No groups assigned to this subsite')}
            className='min-h-24'
          />
        )}
        {groups.map((group) => (
          <GroupAuthorizationForm
            key={group.group_name}
            site={site}
            group={group}
            readOnly={readOnly}
          />
        ))}
        {!readOnly && (
          <div className='grid gap-3'>
            <Combobox
              options={options}
              value={selected}
              onValueChange={setSelected}
              disabled={available.isPending}
              placeholder={t('Select a group')}
              aria-label={t('Select a group')}
            />
            {selected && initialRatio !== undefined && (
              <GroupAuthorizationForm
                key={selected}
                site={site}
                group={{
                  group_name: selected,
                  authorized: true,
                  enabled: false,
                  base_ratio: initialRatio,
                  retail_ratio: initialRatio,
                  display_name: '',
                  description: '',
                }}
                readOnly={false}
                onSaved={() => setSelected(null)}
              />
            )}
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function GroupAuthorizationForm({
  site,
  group,
  readOnly,
  onSaved,
}: {
  site: Subsite
  group: SubsiteGroup
  readOnly: boolean
  onSaved?: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [confirmation, setConfirmation] = useState<{
    body: { groups: SubsiteGroup[] }
    impact: SubsiteGroupImpact[]
  } | null>(null)
  const form = useForm({
    resolver: zodResolver(policySchema),
    values: {
      base_ratio: group.base_ratio,
      procurement_rate: group.procurement_rate?.toString() ?? '',
      authorized: group.authorized,
    },
  })
  const preview = useMutation({
    mutationFn: async (values: z.infer<typeof policySchema>) => {
      const retailRatio = onSaved ? values.base_ratio : group.retail_ratio
      const enabled =
        group.enabled &&
        values.authorized &&
        retailRatio >= values.base_ratio &&
        retailRatio <= values.base_ratio * site.max_markup
      const body = {
        groups: [
          {
            ...group,
            ...values,
            procurement_rate: values.procurement_rate
              ? Number(values.procurement_rate)
              : null,
            retail_ratio: retailRatio,
            enabled,
          },
        ],
      }
      const impact = await subsites.adminGroupImpact(site.id, body)
      setConfirmation({ body, impact: impact ?? [] })
    },
  })
  const update = useMutation({
    mutationFn: async (body: { groups: SubsiteGroup[] }) => {
      const proof = await verification.authorize(site.id, 'groups_update', body)
      if (!proof) return false
      await subsites.adminGroups(site.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setConfirmation(null)
      onSaved?.()
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <div className='grid gap-3 rounded-lg border p-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <span className='font-medium break-all'>{group.group_name}</span>
        <SubsiteStatusBadge status={group.enabled ? 'active' : 'disabled'} />
      </div>
      <Form {...form}>
        <form onSubmit={form.handleSubmit((input) => preview.mutate(input))}>
          <fieldset
            className='flex flex-wrap items-end gap-4'
            disabled={
              readOnly ||
              preview.isPending ||
              update.isPending ||
              confirmation !== null
            }
          >
            <TextField
              control={form.control}
              name='base_ratio'
              label={t('Base multiplier')}
              type='number'
              step='any'
              required
            />
            <TextField
              control={form.control}
              name='procurement_rate'
              label={t('Procurement multiplier')}
            />
            <FormField
              control={form.control}
              name='authorized'
              render={({ field }) => (
                <FormItem className='flex h-8 items-center gap-2'>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                      disabled={readOnly || update.isPending}
                    />
                  </FormControl>
                  <FormLabel>{t('Authorized')}</FormLabel>
                </FormItem>
              )}
            />
            {!readOnly && (
              <Button
                type='submit'
                disabled={!onSaved && !form.formState.isDirty}
              >
                {t('Save changes')}
              </Button>
            )}
          </fieldset>
        </form>
      </Form>
      <GroupPricingImpactDialog
        open={confirmation !== null && !verification.isActive}
        impact={confirmation?.impact ?? []}
        isLoading={update.isPending}
        onOpenChange={(open) => {
          if (!open && !update.isPending) setConfirmation(null)
        }}
        handleConfirm={() => {
          if (confirmation) update.mutate(confirmation.body)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}

export function GroupPricingImpactDialog(props: {
  open: boolean
  impact: SubsiteGroupImpact[]
  isLoading: boolean
  onOpenChange: (open: boolean) => void
  handleConfirm: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const ratio = new Intl.NumberFormat(locale, { maximumFractionDigits: 20 })
  const { impact, ...dialog } = props
  return (
    <ConfirmDialog
      {...dialog}
      title={t('Group pricing impact')}
      desc={t(
        'Review the subsite groups and user prices affected by this change.'
      )}
      confirmText={t('Save changes')}
    >
      <div className='max-h-72 space-y-2 overflow-auto text-sm'>
        {impact.length === 0 && (
          <p className='text-muted-foreground'>
            {t('No existing quotes are affected.')}
          </p>
        )}
        {impact.map((item) => (
          <div
            className='grid gap-1 rounded-md border px-3 py-2'
            key={`${item.site_id}:${item.group_id}`}
          >
            <div className='flex flex-wrap items-center gap-2'>
              <span className='font-medium break-all'>{item.group_name}</span>
              <span className='text-muted-foreground'>#{item.site_id}</span>
              {item.will_disable && <SubsiteStatusBadge status='disabled' />}
            </div>
            <div>
              {t('Base multiplier')} {ratio.format(item.current_base_ratio)} →{' '}
              {ratio.format(item.next_base_ratio)}
            </div>
            <div>
              {t('Retail multiplier')} {ratio.format(item.retail_ratio)}
            </div>
            <div>
              {t('Affected user prices')}{' '}
              {formatNumber(item.affected_user_count, locale)}
            </div>
            {Boolean(item.affected_user_ids?.length) && (
              <p className='text-muted-foreground break-all'>
                {t('User ID')} {item.affected_user_ids?.join(', ')}
              </p>
            )}
          </div>
        ))}
      </div>
    </ConfirmDialog>
  )
}
