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
import { useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import type { StaticDataTableColumn } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota, formatTimestampToDate } from '@/lib/format'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  getWelfareDrawLedger,
  WELFARE_DRAW_LEDGER_QUERY_KEY,
  type WelfareDrawLedgerFilters,
  type WelfareDrawLedgerRow,
} from '../records-api'
import { DrawChanceLabel } from './draw-chance-label'
import { WelfarePrizeStatus, WelfareRecordTable } from './welfare-record-table'

const defaultFilters = {
  start_date: '',
  end_date: '',
  user_id: '',
  draw_type: 'all',
  prize_name: '',
} as const

const ledgerFilterSchema = z.object({
  start_date: z.string(),
  end_date: z.string(),
  user_id: z.string(),
  draw_type: z.enum(['all', 'daily', 'invite', 'task', 'seasonal']),
  prize_name: z.string(),
})

type LedgerFilters = z.infer<typeof ledgerFilterSchema>

export function WelfareDrawLedger() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [filters, setFilters] = useState<WelfareDrawLedgerFilters>({})
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 10 })
  const ledger = useQuery({
    queryKey: [...WELFARE_DRAW_LEDGER_QUERY_KEY, filters, pagination],
    queryFn: ({ signal }) =>
      getWelfareDrawLedger(
        pagination.pageIndex + 1,
        pagination.pageSize,
        filters,
        signal
      ),
    meta: { errorToast: false },
  })
  const report = ledger.data
  const columns: StaticDataTableColumn<WelfareDrawLedgerRow>[] = [
    {
      id: 'id',
      header: t('Draw ID'),
      cell: (row) => row.id,
    },
    {
      id: 'user',
      header: t('User ID'),
      cell: (row) => row.user_id,
    },
    {
      id: 'chance',
      header: t('Type'),
      cell: (row) => <DrawChanceLabel type={row.draw_type} />,
    },
    {
      id: 'prize',
      header: t('Prize name'),
      cell: (row) => (row.won ? row.prize_name : t('No prize')),
    },
    {
      id: 'value',
      header: t('Prize value'),
      cell: (row) => (row.prize_quota > 0 ? formatQuota(row.prize_quota) : '—'),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (row) => <WelfarePrizeStatus status={row.redemption_status} />,
    },
    {
      id: 'time',
      header: t('Time'),
      cell: (row) => formatTimestampToDate(row.created_at),
    },
  ]

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Draw ledger')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-4'>
        <WelfareDrawLedgerForm
          onApply={(nextFilters) => {
            setPagination((current) => ({ ...current, pageIndex: 0 }))
            setFilters(nextFilters)
          }}
        />
        {ledger.isError && (
          <ErrorState
            className='min-h-32'
            description={getServerErrorMessage(ledger.error)}
            onRetry={() => void ledger.refetch()}
          />
        )}
        {!ledger.isError && report && (
          <>
            <dl className='grid grid-cols-2 gap-3 lg:grid-cols-4'>
              {[
                {
                  key: 'participants',
                  label: t('Participants'),
                  value: report.participants,
                },
                { key: 'draws', label: t('Total draws'), value: report.draws },
                {
                  key: 'awarded',
                  label: t('Prizes awarded'),
                  value: report.awarded,
                },
                {
                  key: 'redeemed',
                  label: t('Redeemed'),
                  value: report.redeemed,
                },
              ].map((metric) => (
                <div key={metric.key} className='min-w-0 rounded-lg border p-3'>
                  <dt className='text-muted-foreground text-sm'>
                    {metric.label}
                  </dt>
                  <dd className='text-lg font-semibold tabular-nums'>
                    {formatNumber(metric.value, locale)}
                  </dd>
                </div>
              ))}
            </dl>
            <WelfareRecordTable
              columns={columns}
              page={report.records}
              pagination={pagination}
              onPaginationChange={setPagination}
              busy={ledger.isFetching}
              emptyTitle={t('No draw records yet')}
              label={t('Draw ledger')}
            />
          </>
        )}
        {ledger.isPending && <LoadingState className='min-h-32' />}
      </CardContent>
    </Card>
  )
}

function WelfareDrawLedgerForm(props: {
  onApply: (filters: WelfareDrawLedgerFilters) => void
}) {
  const id = useId()
  const { t } = useTranslation()
  const form = useForm<LedgerFilters>({
    resolver: zodResolver(ledgerFilterSchema),
    defaultValues: defaultFilters,
  })
  const options = [
    { value: 'all', label: t('All Types') },
    { value: 'daily', label: t('Daily free chance') },
    { value: 'invite', label: t('Invitation chance') },
    { value: 'task', label: t('Task chance') },
    { value: 'seasonal', label: t('Seasonal chance') },
  ]

  function apply(values: LedgerFilters) {
    const userID = values.user_id.trim()
    if (userID && !/^[1-9]\d{0,18}$/.test(userID)) {
      form.setError('user_id', { message: t('Invalid user ID') })
      return
    }
    if (
      values.start_date &&
      values.end_date &&
      values.start_date > values.end_date
    ) {
      form.setError('end_date', {
        message: t('End date must be on or after start date.'),
      })
      return
    }
    props.onApply({
      start_date: values.start_date || undefined,
      end_date: values.end_date || undefined,
      user_id: userID || undefined,
      draw_type: values.draw_type === 'all' ? undefined : values.draw_type,
      prize_name: values.prize_name.trim() || undefined,
    })
  }

  const errors = form.formState.errors
  return (
    <form
      className='grid gap-3'
      aria-label={t('Filters')}
      onSubmit={form.handleSubmit(apply)}
    >
      <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5'>
        <div className='grid min-w-0 gap-2'>
          <Label htmlFor={`${id}-start`}>{t('Start date')}</Label>
          <Input
            id={`${id}-start`}
            type='date'
            {...form.register('start_date')}
          />
        </div>
        <div className='grid min-w-0 gap-2'>
          <Label htmlFor={`${id}-end`}>{t('End date')}</Label>
          <Input
            id={`${id}-end`}
            type='date'
            aria-invalid={Boolean(errors.end_date)}
            aria-describedby={errors.end_date ? `${id}-end-error` : undefined}
            {...form.register('end_date')}
          />
          {errors.end_date && (
            <p
              id={`${id}-end-error`}
              role='alert'
              className='text-destructive text-xs'
            >
              {errors.end_date.message}
            </p>
          )}
        </div>
        <div className='grid min-w-0 gap-2'>
          <Label htmlFor={`${id}-user`}>{t('User ID')}</Label>
          <Input
            id={`${id}-user`}
            inputMode='numeric'
            maxLength={19}
            aria-invalid={Boolean(errors.user_id)}
            aria-describedby={errors.user_id ? `${id}-user-error` : undefined}
            {...form.register('user_id')}
          />
          {errors.user_id && (
            <p
              id={`${id}-user-error`}
              role='alert'
              className='text-destructive text-xs'
            >
              {errors.user_id.message}
            </p>
          )}
        </div>
        <div className='grid min-w-0 gap-2'>
          <Label htmlFor={`${id}-chance`}>{t('Type')}</Label>
          <Controller
            control={form.control}
            name='draw_type'
            render={({ field }) => (
              <Select
                items={options}
                value={field.value}
                onValueChange={(value) => {
                  if (value) field.onChange(value)
                }}
              >
                <SelectTrigger id={`${id}-chance`} className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {options.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          />
        </div>
        <div className='grid min-w-0 gap-2'>
          <Label htmlFor={`${id}-prize`}>{t('Prize name')}</Label>
          <Input
            id={`${id}-prize`}
            maxLength={160}
            {...form.register('prize_name')}
          />
        </div>
      </div>
      <div className='flex flex-wrap items-center gap-2'>
        <Button type='submit' size='sm'>
          {t('Apply Filters')}
        </Button>
        <Button
          type='button'
          size='sm'
          variant='outline'
          onClick={() => {
            form.reset()
            props.onApply({})
          }}
        >
          {t('Reset')}
        </Button>
        <p className='text-muted-foreground text-xs'>
          {t('Date filters follow the site time zone.')}
        </p>
      </div>
    </form>
  )
}
