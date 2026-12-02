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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency, getCurrencyLabel } from '@/lib/currency'
import {
  formatTimestamp,
  getEditableQuotaStep,
  parseQuotaFromDollars,
} from '@/lib/format'

import {
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteCodeKind,
  type SubsiteRedeemCode,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'
import { TextField } from './text-field'

const creditSchema = z.object({
  amount: z.number().positive(),
  target_user_id: z.number().int().positive().optional(),
  count: z.number().int().min(1).max(300),
  expires: z.string(),
  source: z.enum(['commission', 'platform']),
  remark: z.string().trim().max(200),
})

export function SubsiteOperatingCredit({
  site,
  kind = 'standard',
  platformFundingEnabled = false,
}: {
  site: Subsite
  kind?: SubsiteCodeKind
  platformFundingEnabled?: boolean
}) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [revoking, setRevoking] = useState<SubsiteRedeemCode | null>(null)
  const params = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    kind,
  }
  const list = useQuery({
    queryKey: subsiteKeys.redeemCodes(site.id, params),
    queryFn: ({ signal }) => subsites.redeemCodes(site.id, params, signal),
    placeholderData: keepPreviousData,
  })
  const revoke = useMutation({
    mutationFn: async (row: SubsiteRedeemCode) => {
      const proof = await verification.authorize(
        site.id,
        `redeem_revoke/${row.id}`,
        {}
      )
      if (!proof) return false
      await subsites.revokeRedeemCode(site.id, row.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setRevoking(null)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const labels: Record<string, string> = {
    unused: t('Unused'),
    used: t('Used'),
    revoked: t('Revoked'),
    expired: t('Expired'),
  }
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <div className='grid gap-4'>
      {site.status === 'active' && kind === 'standard' && (
        <div className='grid gap-4 lg:grid-cols-2'>
          <CreditForm
            siteId={site.id}
            mode='transfer'
            platformFundingEnabled={platformFundingEnabled}
          />
          <CreditForm
            siteId={site.id}
            mode='redeem'
            platformFundingEnabled={platformFundingEnabled}
          />
        </div>
      )}
      {site.status === 'active' && kind === 'bonus' && (
        <CreditForm siteId={site.id} mode='bonus' />
      )}
      <Card>
        <CardHeader>
          <CardTitle>
            {kind === 'bonus' ? t('Bonus codes') : t('Redemption Codes')}
          </CardTitle>
        </CardHeader>
        <CardContent>
          {list.isPending && <LoadingState />}
          {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
          {list.isSuccess && (
            <SubsiteTable
              page={list.data}
              pagination={pagination}
              onPaginationChange={setPagination}
              busy={list.isFetching}
              columns={[
                { id: 'id', header: 'ID', cell: (row) => row.id },
                {
                  id: 'quota',
                  header: t('Amount'),
                  cell: (row) => formatQuotaWithCurrency(row.quota, { locale }),
                },
                {
                  id: 'status',
                  header: t('Status'),
                  cell: (row) => (
                    <Badge variant='outline'>
                      {labels[row.status] ?? row.status}
                    </Badge>
                  ),
                },
                {
                  id: 'expiration',
                  header: t('Expiration Time'),
                  cell: (row) =>
                    row.expires_at ? formatTimestamp(row.expires_at) : '—',
                },
                {
                  id: 'used_by',
                  header: t('User ID'),
                  cell: (row) => row.used_by || '—',
                },
                ...(kind === 'bonus'
                  ? [
                      {
                        id: 'used_at',
                        header: t('Redeemed at'),
                        cell: (row: SubsiteRedeemCode) =>
                          row.used_at ? formatTimestamp(row.used_at) : '—',
                      },
                    ]
                  : []),
                {
                  id: 'remark',
                  header: t('Remark'),
                  cell: (row) => row.remark || '—',
                },
                {
                  id: 'actions',
                  header: t('Actions'),
                  cell: (row) =>
                    row.status === 'unused' && (
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={list.isPlaceholderData || revoke.isPending}
                        onClick={() => setRevoking(row)}
                      >
                        {t('Revoke')}
                      </Button>
                    ),
                },
              ]}
            />
          )}
        </CardContent>
      </Card>
      <ConfirmDialog
        open={revoking !== null && !verification.isActive}
        onOpenChange={(open) => {
          if (!open && !revoke.isPending) setRevoking(null)
        }}
        title={
          kind === 'bonus'
            ? t('Revoke bonus code')
            : t('Revoke redemption code')
        }
        desc={
          kind === 'bonus'
            ? t('This unused bonus code will no longer be redeemable.')
            : t('Unused credit will be returned to its original source.')
        }
        confirmText={t('Revoke')}
        destructive
        isLoading={revoke.isPending}
        handleConfirm={() => {
          if (revoking) revoke.mutate(revoking)
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}

function CreditForm({
  siteId,
  mode,
  platformFundingEnabled = false,
}: {
  siteId: number
  mode: 'transfer' | 'redeem' | 'bonus'
  platformFundingEnabled?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const isTransfer = mode === 'transfer'
  const isBonus = mode === 'bonus'
  const createTitle = isBonus
    ? t('Create bonus codes')
    : t('Create redemption codes')
  const [generated, setGenerated] = useState<string[] | null>(null)
  const retry = useRef<{ payload: string; reference: string } | null>(null)
  const form = useForm({
    resolver: zodResolver(creditSchema),
    defaultValues: { count: 1, expires: '', source: 'commission', remark: '' },
  })
  const submit = useMutation({
    mutationFn: async (values: z.infer<typeof creditSchema>) => {
      if (isTransfer && !values.target_user_id) {
        form.setError('target_user_id', { message: 'Required' })
        return null
      }
      const quota = parseQuotaFromDollars(values.amount)
      const total = quota * values.count
      if (!Number.isSafeInteger(total) || quota <= 0) {
        form.setError('amount', { message: 'Invalid amount' })
        return null
      }
      const expiresAt = values.expires
        ? Math.floor(new Date(values.expires).getTime() / 1000)
        : 0
      if (
        !isTransfer &&
        values.expires &&
        (!Number.isFinite(expiresAt) || expiresAt <= Date.now() / 1000)
      ) {
        form.setError('expires', {
          message: 'Expiration must be in the future',
        })
        return null
      }
      const source = platformFundingEnabled ? values.source : 'commission'
      const payload = isTransfer
        ? {
            target_user_id: values.target_user_id,
            quota,
            source,
          }
        : {
            quota,
            count: values.count,
            expires_at: expiresAt,
            remark: values.remark,
            ...(isBonus ? { kind: 'bonus' } : { source }),
          }
      const key = JSON.stringify(payload)
      if (retry.current?.payload !== key) {
        retry.current = { payload: key, reference: crypto.randomUUID() }
      }
      const action = isTransfer ? 'operating_transfer' : 'redeem_create'
      const amount = formatQuotaWithCurrency(quota, {
        locale,
        abbreviate: false,
      })
      const sourceName =
        source === 'platform'
          ? t('Platform balance')
          : t('Available commission')
      const prompt = isTransfer
        ? {
            title: t('Confirm transfer'),
            description: t(
              'Transfer {{amount}} from {{source}} to user #{{userId}}.',
              {
                amount,
                source: sourceName,
                userId: values.target_user_id,
              }
            ),
          }
        : {
            title: createTitle,
            description: isBonus
              ? t(
                  'Issue {{count}} bonus codes worth {{amount}} each ({{total}} total).',
                  {
                    count: values.count,
                    amount,
                    total: formatQuotaWithCurrency(total, {
                      locale,
                      abbreviate: false,
                    }),
                  }
                )
              : t(
                  'Create {{count}} codes of {{amount}} each using {{source}}.',
                  {
                    count: values.count,
                    amount,
                    source: sourceName,
                  }
                ),
          }
      const proof = await verification.authorize(
        siteId,
        action,
        { ...payload, reference: retry.current.reference },
        prompt
      )
      if (!proof) return null
      if (!isTransfer) {
        return await subsites.createRedeemCodes(siteId, proof)
      }
      await subsites.operatingTransfer(siteId, proof)
      return []
    },
    onSuccess: async (result) => {
      if (!result) return
      retry.current = null
      if (!isTransfer) {
        setGenerated(result.flatMap((row) => (row.code ? [row.code] : [])))
      }
      form.reset()
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          {isTransfer ? t('Transfer to subsite user') : createTitle}
        </CardTitle>
        {isBonus && (
          <CardDescription>
            {t(
              'Subsite members can redeem these codes for bonus balance. Spending it on self-operated channels is currently unavailable.'
            )}
          </CardDescription>
        )}
      </CardHeader>
      <CardContent className='grid gap-4'>
        <Form {...form}>
          <form onSubmit={form.handleSubmit((values) => submit.mutate(values))}>
            <fieldset className='grid gap-3' disabled={submit.isPending}>
              {platformFundingEnabled && !isBonus && (
                <FormField
                  control={form.control}
                  name='source'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Source')}</FormLabel>
                      <Select
                        value={field.value}
                        onValueChange={(value) => {
                          if (value) field.onChange(value)
                        }}
                        items={[
                          {
                            value: 'commission',
                            label: t('Available commission'),
                          },
                          { value: 'platform', label: t('Platform balance') },
                        ]}
                      >
                        <FormControl>
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                        </FormControl>
                        <SelectContent>
                          <SelectItem value='commission'>
                            {t('Available commission')}
                          </SelectItem>
                          <SelectItem value='platform'>
                            {t('Platform balance')}
                          </SelectItem>
                        </SelectContent>
                      </Select>
                    </FormItem>
                  )}
                />
              )}
              {!isBonus && !platformFundingEnabled && (
                <p className='text-muted-foreground text-sm'>
                  {t('Funds come from available commission.')}
                </p>
              )}
              {isTransfer && (
                <TextField
                  control={form.control}
                  name='target_user_id'
                  label={t('User ID')}
                  type='number'
                  required
                />
              )}
              <TextField
                control={form.control}
                name='amount'
                type='number'
                step={String(getEditableQuotaStep())}
                label={`${t('Amount')} (${getCurrencyLabel()})`}
                required
              />
              {!isTransfer && (
                <>
                  <TextField
                    control={form.control}
                    name='count'
                    label={t('Count')}
                    type='number'
                    required
                  />
                  <TextField
                    control={form.control}
                    name='expires'
                    label={t('Expiration Time')}
                    type='datetime-local'
                  />
                  <TextField
                    control={form.control}
                    name='remark'
                    label={t('Remark')}
                  />
                </>
              )}
              <div>
                <Button type='submit'>
                  {isTransfer ? t('Transfer') : t('Generate')}
                </Button>
              </div>
            </fieldset>
          </form>
        </Form>
        {generated !== null &&
          (generated.length > 0 ? (
            <div className='grid gap-2 rounded-lg border p-3'>
              <p className='text-muted-foreground text-sm'>
                {t('Copy these codes now. They are shown only once.')}
              </p>
              <pre className='bg-muted max-h-48 overflow-auto rounded-md p-2 text-sm'>
                {generated.join('\n')}
              </pre>
              <div>
                <CopyButton
                  value={generated.join('\n')}
                  size='sm'
                  variant='outline'
                  aria-label={t('Copy all redemption codes')}
                  notify
                >
                  {t('Copy all redemption codes')}
                </CopyButton>
              </div>
            </div>
          ) : (
            <p className='text-muted-foreground text-sm'>
              {t(
                'This batch already exists. Its codes are no longer available to copy.'
              )}
            </p>
          ))}
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
