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
import { Calculator, Plus, Ticket } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import { Label } from '@/components/ui/label'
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
  formatNumber,
  formatTimestamp,
  getEditableQuotaStep,
  parseQuotaFromDollars,
} from '@/lib/format'

import { adminOperatingReports } from '../admin-operating-api'
import {
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteCodeKind,
  type SubsiteRedeemCode,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { RedeemCodeDetails } from './redeem-code-details'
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
  admin = false,
}: {
  site: Subsite
  kind?: SubsiteCodeKind
  platformFundingEnabled?: boolean
  admin?: boolean
}) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [revoking, setRevoking] = useState<SubsiteRedeemCode | null>(null)
  const [creating, setCreating] = useState(false)
  const [selectedIds, setSelectedIds] = useState<Set<number>>(() => new Set())
  const [detailId, setDetailId] = useState<number | null>(null)
  const ownerCodes = !admin && kind === 'standard'
  const canCreateStandard = ownerCodes && site.status === 'active'
  const params = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    kind,
  }
  const list = useQuery({
    queryKey: admin
      ? adminOperatingReports.key(site.id, 'redeem-codes', params)
      : subsiteKeys.redeemCodes(site.id, params),
    queryFn: ({ signal }) =>
      admin
        ? adminOperatingReports.codes(site.id, params, signal)
        : subsites.redeemCodes(site.id, params, signal),
    placeholderData: !admin && kind === 'bonus' ? keepPreviousData : undefined,
  })
  const rows = ownerCodes && list.isSuccess ? list.data.items : []
  const copyable = rows.filter((row) => row.code)
  const selected = copyable.filter((row) => selectedIds.has(row.id))
  const detail = rows.find((row) => row.id === detailId)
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
  const fundingSources: Record<string, string> = {
    commission: t('Commission'),
    platform: t('Platform balance'),
    bonus: t('Bonus codes'),
  }
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <div
      className={
        canCreateStandard
          ? 'grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]'
          : 'grid gap-4'
      }
    >
      {canCreateStandard && (
        <CreditForm
          siteId={site.id}
          mode='transfer'
          platformFundingEnabled={platformFundingEnabled}
        />
      )}
      {!admin && site.status === 'active' && kind === 'bonus' && (
        <CreditForm siteId={site.id} mode='bonus' />
      )}
      <Card className='min-w-0'>
        <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
          <CardTitle>
            {kind === 'bonus' ? t('Bonus codes') : t('Redemption Codes')}
          </CardTitle>
          {ownerCodes && (
            <CardAction className='flex flex-wrap gap-2'>
              {rows.length > 0 && (
                <CopyButton
                  aria-label={t('Copy selected codes')}
                  disabled={selected.length === 0}
                  notify
                  size='sm'
                  value={selected.map((row) => row.code).join('\n')}
                  variant='outline'
                >
                  {t('Copy selected codes')}
                  {selected.length > 0 && (
                    <span className='tabular-nums'>
                      ({formatNumber(selected.length, locale)})
                    </span>
                  )}
                </CopyButton>
              )}
              {canCreateStandard && (
                <Button
                  type='button'
                  size='sm'
                  onClick={() => setCreating(true)}
                >
                  <Ticket aria-hidden='true' />
                  {t('Create redemption codes')}
                </Button>
              )}
            </CardAction>
          )}
        </CardHeader>
        <CardContent className='min-w-0'>
          {list.isPending && <LoadingState />}
          {list.isError && <ErrorState onRetry={() => void list.refetch()} />}
          {list.isSuccess && (
            <SubsiteTable<SubsiteRedeemCode>
              page={list.data}
              pagination={pagination}
              onPaginationChange={(next) => {
                setSelectedIds(new Set())
                setDetailId(null)
                setPagination(next)
              }}
              busy={list.isFetching}
              emptyContent={
                canCreateStandard ? (
                  <EmptyState
                    icon={Ticket}
                    title={t('No Redemption Codes Found')}
                    className='min-h-56'
                    action={
                      <Button
                        type='button'
                        size='sm'
                        variant='outline'
                        onClick={() => setCreating(true)}
                      >
                        <Plus aria-hidden='true' />
                        {t('Create redemption codes')}
                      </Button>
                    }
                  />
                ) : undefined
              }
              columns={[
                ...(ownerCodes
                  ? [
                      {
                        id: 'selection',
                        className: 'w-9',
                        header: (
                          <Checkbox
                            aria-label={t('Select all')}
                            checked={
                              selected.length > 0 &&
                              selected.length === copyable.length
                            }
                            indeterminate={
                              selected.length > 0 &&
                              selected.length < copyable.length
                            }
                            disabled={copyable.length === 0}
                            onCheckedChange={(checked) =>
                              setSelectedIds(
                                new Set(
                                  checked ? copyable.map((row) => row.id) : []
                                )
                              )
                            }
                          />
                        ),
                        cell: (row: SubsiteRedeemCode) => (
                          <Checkbox
                            aria-label={t('Select row {{number}}', {
                              number: row.id,
                            })}
                            checked={!!row.code && selectedIds.has(row.id)}
                            disabled={!row.code}
                            onCheckedChange={(checked) => {
                              setSelectedIds((previous) => {
                                const next = new Set(previous)
                                if (checked) next.add(row.id)
                                else next.delete(row.id)
                                return next
                              })
                            }}
                          />
                        ),
                      },
                    ]
                  : []),
                { id: 'id', header: 'ID', cell: (row) => row.id },
                ...(admin
                  ? [
                      {
                        id: 'owner',
                        header: t('Owner user ID'),
                        cell: (row: SubsiteRedeemCode) => row.owner_id || '—',
                      },
                      {
                        id: 'created',
                        header: t('Created At'),
                        cell: (row: SubsiteRedeemCode) =>
                          row.created_at
                            ? formatTimestamp(row.created_at)
                            : '—',
                      },
                      {
                        id: 'source',
                        header: t('Source'),
                        cell: (row: SubsiteRedeemCode) =>
                          fundingSources[row.source ?? ''] ?? '—',
                      },
                    ]
                  : []),
                {
                  id: 'quota',
                  header: t('Amount'),
                  cell: (row) => formatQuotaWithCurrency(row.quota, { locale }),
                },
                ...(ownerCodes
                  ? [
                      {
                        id: 'code',
                        header: t('Redemption code'),
                        cell: (row: SubsiteRedeemCode) =>
                          row.code ? (
                            <span className='flex min-w-32 items-center'>
                              <code className='max-w-40 font-mono text-xs break-all whitespace-normal select-all'>
                                {row.code}
                              </code>
                            </span>
                          ) : (
                            t('Unavailable')
                          ),
                      },
                    ]
                  : []),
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
                ...(kind === 'bonus' || admin
                  ? [
                      {
                        id: 'used_at',
                        header: t('Redeemed at'),
                        cell: (row: SubsiteRedeemCode) =>
                          row.used_at ? formatTimestamp(row.used_at) : '—',
                      },
                    ]
                  : []),
                ...(!ownerCodes
                  ? [
                      {
                        id: 'remark',
                        header: t('Remark'),
                        cell: (row: SubsiteRedeemCode) => row.remark || '—',
                      },
                    ]
                  : []),
                ...(!admin
                  ? [
                      {
                        id: 'actions',
                        header: t('Actions'),
                        cell: (row: SubsiteRedeemCode) => (
                          <div className='flex items-center gap-1.5'>
                            {ownerCodes && (
                              <Button
                                type='button'
                                size='sm'
                                variant='outline'
                                onClick={() => setDetailId(row.id)}
                              >
                                {t('Details')}
                              </Button>
                            )}
                            {row.status === 'unused' && (
                              <Button
                                size='sm'
                                variant='outline'
                                disabled={
                                  list.isPlaceholderData || revoke.isPending
                                }
                                onClick={() => setRevoking(row)}
                              >
                                {t('Revoke')}
                              </Button>
                            )}
                          </div>
                        ),
                      },
                    ]
                  : []),
              ]}
            />
          )}
        </CardContent>
      </Card>
      {detail && (
        <RedeemCodeDetails
          row={detail}
          locale={locale}
          source={fundingSources[detail.source ?? ''] ?? '—'}
          status={labels[detail.status] ?? detail.status}
          onClose={() => setDetailId(null)}
        />
      )}
      {canCreateStandard && (
        <CreditForm
          siteId={site.id}
          mode='redeem'
          platformFundingEnabled={platformFundingEnabled}
          redeemDialog={{ open: creating, onClose: () => setCreating(false) }}
        />
      )}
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
  redeemDialog,
}: {
  siteId: number
  mode: 'transfer' | 'redeem' | 'bonus'
  platformFundingEnabled?: boolean
  redeemDialog?: { open: boolean; onClose: () => void }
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
  const formId = useId()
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
  const [amount, count] = useWatch({
    control: form.control,
    name: ['amount', 'count'],
    disabled: !redeemDialog?.open,
  })
  const validCount = creditSchema.shape.count.safeParse(count)
  const quota = parseQuotaFromDollars(amount)
  const estimatedQuota = validCount.success ? quota * validCount.data : 0
  const estimate =
    estimatedQuota > 0 && Number.isSafeInteger(estimatedQuota)
      ? formatQuotaWithCurrency(estimatedQuota, { locale, abbreviate: false })
      : '—'

  const fields = (
    <Form {...form}>
      <form
        id={formId}
        onSubmit={form.handleSubmit((values) => {
          if (!submit.isPending) submit.mutate(values)
        })}
      >
        <fieldset
          className={
            redeemDialog ? 'grid min-w-0 gap-3 sm:grid-cols-2' : 'grid gap-3'
          }
          disabled={submit.isPending}
        >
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
          {!isBonus && platformFundingEnabled && (
            <FormField
              control={form.control}
              name='source'
              render={({ field }) => (
                <FormItem
                  className={redeemDialog ? 'sm:col-span-2' : undefined}
                >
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
                      <SelectTrigger className='w-full'>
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
            <p className='text-muted-foreground text-sm sm:col-span-full'>
              {t('Funds come from available commission.')}
            </p>
          )}
          {redeemDialog && (
            <div className='bg-muted/60 flex items-center justify-between gap-3 rounded-lg px-3 py-2.5 text-sm sm:col-span-2'>
              <span className='text-muted-foreground flex items-center gap-2'>
                <Calculator className='size-4 shrink-0' aria-hidden='true' />
                {t('Estimated cost')}
              </span>
              <output className='text-end font-semibold break-all tabular-nums'>
                {estimate}
              </output>
            </div>
          )}
          {!redeemDialog && (
            <div>
              <Button
                type='submit'
                className={isTransfer ? 'w-full' : undefined}
              >
                {isTransfer ? t('Transfer') : t('Generate')}
              </Button>
            </div>
          )}
        </fieldset>
      </form>
    </Form>
  )

  const result =
    generated !== null &&
    (generated.length > 0 ? (
      <GeneratedRedemptionCodes codes={generated} bonus={isBonus} />
    ) : (
      <p className='text-muted-foreground text-sm'>
        {t(
          'This batch already exists. Its codes are no longer available to copy.'
        )}
      </p>
    ))

  if (redeemDialog) {
    const close = () => {
      if (submit.isPending || verification.isActive) return
      setGenerated(null)
      redeemDialog.onClose()
    }

    return (
      <>
        <Dialog
          open={redeemDialog.open && !verification.isActive}
          onOpenChange={(open) => {
            if (!open) close()
          }}
          title={createTitle}
          showCloseButton={!submit.isPending}
          footer={
            generated === null ? (
              <>
                <Button
                  type='button'
                  variant='outline'
                  disabled={submit.isPending}
                  onClick={close}
                >
                  {t('Cancel')}
                </Button>
                <Button type='submit' form={formId} disabled={submit.isPending}>
                  {t('Generate')}
                </Button>
              </>
            ) : (
              <Button type='button' disabled={submit.isPending} onClick={close}>
                {t('Done')}
              </Button>
            )
          }
        >
          {generated === null ? fields : result}
        </Dialog>
        <SecureVerificationDialog {...verification.dialogProps} />
      </>
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          {isTransfer ? t('Transfer to subsite user') : createTitle}
        </CardTitle>
        {isBonus && (
          <CardDescription>
            {t(
              'Bonus balance can only be spent in self-operated groups that use bonus balance.'
            )}
          </CardDescription>
        )}
      </CardHeader>
      <CardContent className='grid gap-4'>
        {fields}
        {result}
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}

function GeneratedRedemptionCodes({
  codes,
  bonus,
}: {
  codes: string[]
  bonus: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const selectedCodes = codes.filter((code) => selected.has(code))

  return (
    <div className='grid min-w-0 gap-3 rounded-lg border p-3'>
      {bonus ? (
        <>
          <p className='text-muted-foreground text-sm'>
            {t('Copy these codes now. They are shown only once.')}
          </p>
          <pre className='bg-muted max-h-48 overflow-auto rounded-md p-2 text-sm'>
            {codes.join('\n')}
          </pre>
        </>
      ) : (
        <>
          <Label>
            <Checkbox
              aria-label={t('Select all')}
              checked={selectedCodes.length === codes.length}
              indeterminate={
                selectedCodes.length > 0 && selectedCodes.length < codes.length
              }
              onCheckedChange={(checked) =>
                setSelected(new Set(checked ? codes : []))
              }
            />
            {t('Select all')}
          </Label>
          <div className='bg-muted max-h-60 overflow-y-auto rounded-md p-2'>
            {codes.map((code) => (
              <Label key={code} className='gap-3 py-1.5'>
                <Checkbox
                  aria-label={code}
                  checked={selected.has(code)}
                  onCheckedChange={(checked) => {
                    setSelected((previous) => {
                      const next = new Set(previous)
                      if (checked) next.add(code)
                      else next.delete(code)
                      return next
                    })
                  }}
                />
                <code className='text-sm font-normal break-all select-all'>
                  {code}
                </code>
              </Label>
            ))}
          </div>
        </>
      )}
      <div className='flex flex-wrap gap-2'>
        {!bonus && (
          <CopyButton
            value={selectedCodes.join('\n')}
            size='sm'
            variant='outline'
            disabled={selectedCodes.length === 0}
            aria-label={t('Copy selected codes')}
            notify
          >
            {t('Copy selected codes')} (
            {formatNumber(selectedCodes.length, locale)})
          </CopyButton>
        )}
        <CopyButton
          value={codes.join('\n')}
          size='sm'
          variant='outline'
          aria-label={t('Copy all redemption codes')}
          notify
        >
          {t('Copy all redemption codes')}
        </CopyButton>
      </div>
    </div>
  )
}
