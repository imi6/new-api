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
import { Loader2, Wallet } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { RiskAcknowledgementDialog } from '@/components/risk-acknowledgement-dialog'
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
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { getPaymentIcon, submitPaymentForm } from '@/features/wallet/lib'
import { getCurrencyDisplay } from '@/lib/currency'
import { formatQuota } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { createServerError } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { createInvoice } from '../api'
import { useInvoiceWalletQuota } from '../hooks/use-invoice'
import {
  BALANCE_PAY_KEY,
  formatCents,
  INVOICE_BANK_ACCOUNT_MAX,
  INVOICE_BANK_NAME_MAX,
  INVOICE_EMAIL_MAX,
  INVOICE_REG_ADDRESS_MAX,
  INVOICE_REG_PHONE_MAX,
  INVOICE_TAX_NO_MAX,
  INVOICE_TITLE_MAX,
  invoiceFormSchema,
  type InvoiceFormValues,
  payMethodKey,
  previewInvoiceAmounts,
  taxCentsToQuota,
  toOrderRef,
} from '../lib/invoice'
import type {
  InvoiceConfig,
  InvoiceOrder,
  InvoiceOrderRef,
  InvoiceTitleType,
  InvoiceType,
} from '../types'

interface InvoiceFormProps {
  config: InvoiceConfig
  orders: InvoiceOrder[]
  defaultEmail: string
  onSubmitted: () => void
}

interface PendingInvoiceApplication {
  values: InvoiceFormValues
  orders: InvoiceOrderRef[]
  paymentMethod: string
  gateway: string
  invoiceCents: number
  taxCents: number
  paymentName?: string
}

type TextFieldName =
  | 'title'
  | 'tax_no'
  | 'reg_address'
  | 'reg_phone'
  | 'bank_name'
  | 'bank_account'
  | 'email'

interface SpecialField {
  name: TextFieldName
  labelKey: string
  max: number
}

// Extra fields a special VAT invoice requires.
const SPECIAL_FIELDS: SpecialField[] = [
  {
    name: 'reg_address',
    labelKey: 'Registered address',
    max: INVOICE_REG_ADDRESS_MAX,
  },
  {
    name: 'reg_phone',
    labelKey: 'Registered phone',
    max: INVOICE_REG_PHONE_MAX,
  },
  { name: 'bank_name', labelKey: 'Bank name', max: INVOICE_BANK_NAME_MAX },
  {
    name: 'bank_account',
    labelKey: 'Bank account',
    max: INVOICE_BANK_ACCOUNT_MAX,
  },
]

export function InvoiceForm(props: InvoiceFormProps) {
  const { t } = useTranslation()
  const [submitting, setSubmitting] = useState(false)
  const [pending, setPending] = useState<PendingInvoiceApplication | null>(null)
  // Balance comes first: it has no gateway fee.
  const [payKey, setPayKey] = useState(BALANCE_PAY_KEY)
  const walletQuota = useInvoiceWalletQuota()

  const form = useForm<InvoiceFormValues>({
    resolver: zodResolver(invoiceFormSchema),
    defaultValues: {
      // Start on the general invoice unless only special invoices are open.
      invoice_type: props.config.normal_enabled ? 'normal' : 'special',
      title_type: 'company',
      title: '',
      tax_no: '',
      reg_address: '',
      reg_phone: '',
      bank_name: '',
      bank_account: '',
      category: props.config.categories[0] ?? '',
      email: props.defaultEmail,
    },
  })

  const invoiceType = form.watch('invoice_type')
  const titleType = form.watch('title_type')
  const special = invoiceType === 'special'
  const needsTaxNo = special || titleType === 'company'

  const taxRate = special
    ? props.config.special_tax_rate
    : props.config.tax_rate
  const preview = previewInvoiceAmounts(
    props.orders.map((order) => order.amount),
    taxRate
  )
  const needsTax = preview.taxCents > 0
  const payWithBalance = payKey === BALANCE_PAY_KEY
  const payMethod = props.config.pay_methods.find(
    (method) => payMethodKey(method) === payKey
  )
  const taxQuota = taxCentsToQuota(
    preview.taxCents,
    getCurrencyDisplay().config.quotaPerUnit
  )
  const balanceShort = payWithBalance && (walletQuota.data ?? 0) < taxQuota
  const noPayMethod = needsTax && !payWithBalance && !payMethod
  const canSubmit =
    props.orders.length > 0 &&
    !submitting &&
    !pending &&
    !noPayMethod &&
    !(needsTax && balanceShort)

  let paymentMethodValue = ''
  if (needsTax && payWithBalance) paymentMethodValue = BALANCE_PAY_KEY
  if (needsTax && !payWithBalance) paymentMethodValue = payMethod?.type ?? ''

  const setInvoiceType = (next: InvoiceType) => {
    form.setValue('invoice_type', next, { shouldValidate: false })
    // A special VAT invoice is issued to a company only.
    if (next === 'special') form.setValue('title_type', 'company')
  }

  function onSubmit(values: InvoiceFormValues) {
    if (props.orders.length === 0) {
      toast.error(t('Select at least one order'))
      return
    }
    if (!canSubmit) return
    setPending({
      values,
      orders: props.orders.map(toOrderRef),
      paymentMethod: paymentMethodValue,
      gateway: needsTax && !payWithBalance ? (payMethod?.gateway ?? '') : '',
      invoiceCents: preview.invoiceCents,
      taxCents: preview.taxCents,
      paymentName: payWithBalance ? t('Balance') : payMethod?.name,
    })
  }

  async function submitConfirmed() {
    if (!pending || submitting) return
    setSubmitting(true)
    try {
      const res = await createInvoice({
        ...pending.values,
        orders: pending.orders,
        payment_method: pending.paymentMethod,
        gateway: pending.gateway,
      })
      if (!res.success) {
        handleServerError(
          createServerError(res, t('Failed to submit the application'))
        )
        return
      }
      const url = res.data?.url
      if (url) {
        submitPaymentForm(url, res.data?.params ?? {})
        toast.success(
          t('Application submitted. Pay the tax to send it for review.')
        )
      } else {
        toast.success(t('Application submitted for review'))
      }
      form.reset(pending.values)
      props.onSubmitted()
    } catch (error) {
      handleServerError(error, t('Failed to submit the application'))
    } finally {
      setSubmitting(false)
      setPending(null)
    }
  }

  const renderTextField = (
    name: TextFieldName,
    label: string,
    max: number,
    required: boolean
  ) => (
    <FormField
      key={name}
      control={form.control}
      name={name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>
            {label}
            {required && <span className='text-destructive'>*</span>}
          </FormLabel>
          <FormControl>
            <Input {...field} maxLength={max} autoComplete='off' />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )

  if (!props.config.normal_enabled && !props.config.special_enabled) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>{t('Invoice details')}</CardTitle>
          <CardDescription>
            {t('No invoice type is available. Contact the administrator.')}
          </CardDescription>
        </CardHeader>
      </Card>
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Invoice details')}</CardTitle>
        <CardDescription>
          {t('{{count}} orders selected', { count: props.orders.length })}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit(onSubmit)}
            className='flex flex-col gap-4'
            noValidate
          >
            <FormField
              control={form.control}
              name='invoice_type'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Invoice type')}</FormLabel>
                  <ToggleGroup
                    value={[field.value]}
                    onValueChange={(values) => {
                      const next = values.find((value) => value !== field.value)
                      if (next) setInvoiceType(next as InvoiceType)
                    }}
                    aria-label={t('Invoice type')}
                    variant='outline'
                    size='sm'
                    spacing={2}
                    className='grid w-full grid-cols-2 gap-2'
                  >
                    {props.config.normal_enabled && (
                      <ToggleGroupItem value='normal' className='w-full'>
                        {t('General VAT invoice')}
                      </ToggleGroupItem>
                    )}
                    {props.config.special_enabled && (
                      <ToggleGroupItem value='special' className='w-full'>
                        {t('Special VAT invoice')}
                      </ToggleGroupItem>
                    )}
                  </ToggleGroup>
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='title_type'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Title type')}</FormLabel>
                  <ToggleGroup
                    value={[field.value]}
                    onValueChange={(values) => {
                      const next = values.find((value) => value !== field.value)
                      if (next) field.onChange(next as InvoiceTitleType)
                    }}
                    aria-label={t('Title type')}
                    variant='outline'
                    size='sm'
                    spacing={2}
                    className='grid w-full grid-cols-2 gap-2'
                  >
                    <ToggleGroupItem value='company' className='w-full'>
                      {t('Company')}
                    </ToggleGroupItem>
                    <ToggleGroupItem
                      value='personal'
                      className='w-full'
                      disabled={special}
                    >
                      {t('Individual')}
                    </ToggleGroupItem>
                  </ToggleGroup>
                </FormItem>
              )}
            />

            {renderTextField(
              'title',
              t('Invoice title'),
              INVOICE_TITLE_MAX,
              true
            )}
            {needsTaxNo &&
              renderTextField(
                'tax_no',
                t('Taxpayer identification number'),
                INVOICE_TAX_NO_MAX,
                true
              )}
            {special &&
              SPECIAL_FIELDS.map((item) =>
                renderTextField(item.name, t(item.labelKey), item.max, true)
              )}

            <FormField
              control={form.control}
              name='category'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>
                    {t('Product category')}
                    <span className='text-destructive'>*</span>
                  </FormLabel>
                  <Select
                    items={props.config.categories.map((category) => ({
                      value: category,
                      label: category,
                    }))}
                    value={field.value}
                    onValueChange={(value) =>
                      value !== null && field.onChange(value)
                    }
                  >
                    <FormControl>
                      <SelectTrigger
                        className='w-full'
                        aria-label={t('Product category')}
                      >
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        {props.config.categories.map((category) => (
                          <SelectItem key={category} value={category}>
                            {category}
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )}
            />

            {renderTextField(
              'email',
              t('Email for the invoice'),
              INVOICE_EMAIL_MAX,
              true
            )}

            <Separator />

            <dl className='flex flex-col gap-1.5 text-sm'>
              <div className='flex justify-between'>
                <dt className='text-muted-foreground'>{t('Invoice amount')}</dt>
                <dd className='tabular-nums'>
                  ¥{formatCents(preview.invoiceCents)}
                </dd>
              </div>
              <div className='flex justify-between'>
                <dt className='text-muted-foreground'>
                  {t('Tax ({{rate}}%)', { rate: taxRate })}
                </dt>
                <dd className='tabular-nums'>
                  ¥{formatCents(preview.taxCents)}
                </dd>
              </div>
              <div className='flex justify-between font-semibold'>
                <dt>{t('Amount to pay')}</dt>
                <dd className='tabular-nums'>
                  ¥{formatCents(preview.taxCents)}
                </dd>
              </div>
            </dl>

            {needsTax && (
              <div className='flex flex-col gap-2'>
                <span className='text-sm font-medium'>
                  {t('Pay the tax with')}
                </span>
                <ToggleGroup
                  value={[payKey]}
                  onValueChange={(values) => {
                    const next = values.find((value) => value !== payKey)
                    if (next) setPayKey(next)
                  }}
                  aria-label={t('Pay the tax with')}
                  variant='outline'
                  size='sm'
                  spacing={2}
                  className='grid w-full grid-cols-2 gap-2'
                >
                  <ToggleGroupItem value={BALANCE_PAY_KEY} className='w-full'>
                    <Wallet aria-hidden='true' />
                    <span className='truncate'>{t('Balance')}</span>
                  </ToggleGroupItem>
                  {props.config.pay_methods.map((method) => (
                    <ToggleGroupItem
                      key={payMethodKey(method)}
                      value={payMethodKey(method)}
                      className='w-full'
                    >
                      {getPaymentIcon(
                        method.type,
                        'h-4 w-4',
                        undefined,
                        method.name
                      )}
                      <span className='truncate'>{method.name}</span>
                    </ToggleGroupItem>
                  ))}
                </ToggleGroup>
                {payWithBalance && (
                  <p
                    className={cn(
                      'text-xs',
                      balanceShort
                        ? 'text-destructive'
                        : 'text-muted-foreground'
                    )}
                  >
                    {t('Deducts {{quota}} from your balance of {{balance}}.', {
                      quota: formatQuota(taxQuota),
                      balance: formatQuota(walletQuota.data ?? 0),
                    })}
                    {balanceShort && ` ${t('Insufficient balance')}`}
                  </p>
                )}
                {!payWithBalance && (
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'The application goes to review after the tax is paid. Unpaid applications are cancelled after {{minutes}} minutes.',
                      { minutes: props.config.payment_timeout }
                    )}
                  </p>
                )}
              </div>
            )}

            <Button type='submit' disabled={!canSubmit}>
              {submitting && <Loader2 className='animate-spin' />}
              {needsTax ? t('Submit and pay tax') : t('Submit application')}
            </Button>
          </form>
        </Form>
      </CardContent>
      {pending && (
        <RiskAcknowledgementDialog
          open
          onOpenChange={(open) => {
            if (!open && !submitting) setPending(null)
          }}
          title={t('Confirm invoice application')}
          description={
            <div className='space-y-2'>
              <p>{t('Review your invoice details before submitting.')}</p>
              <dl className='grid grid-cols-[minmax(0,0.75fr)_minmax(0,1fr)] gap-x-4 gap-y-1 rounded-lg border p-3'>
                <dt>{t('Invoice title')}</dt>
                <dd className='text-foreground wrap-anywhere'>
                  {pending.values.title}
                </dd>
                {(pending.values.title_type === 'company' ||
                  pending.values.invoice_type === 'special') && (
                  <>
                    <dt>{t('Taxpayer identification number')}</dt>
                    <dd className='text-foreground wrap-anywhere'>
                      {pending.values.tax_no}
                    </dd>
                  </>
                )}
                <dt>{t('Email for the invoice')}</dt>
                <dd className='text-foreground wrap-anywhere'>
                  {pending.values.email}
                </dd>
                <dt>{t('Invoice amount')}</dt>
                <dd className='text-foreground tabular-nums'>
                  ¥{formatCents(pending.invoiceCents)}
                </dd>
                <dt>{t('Estimated tax')}</dt>
                <dd className='text-foreground tabular-nums'>
                  ¥{formatCents(pending.taxCents)}
                </dd>
                {pending.taxCents > 0 && (
                  <>
                    <dt>{t('Pay the tax with')}</dt>
                    <dd className='text-foreground wrap-anywhere'>
                      {pending.paymentName}
                    </dd>
                  </>
                )}
              </dl>
              <p>
                {t('{{count}} orders selected', {
                  count: pending.orders.length,
                })}
              </p>
            </div>
          }
          checklist={[
            t(
              'I confirm that the invoice title, applicable tax information, and recipient email are correct.'
            ),
            t(
              'I confirm the selected orders and the invoice and tax amounts shown above.'
            ),
          ]}
          confirmText={t('Confirm and submit')}
          destructive={false}
          isLoading={submitting}
          onConfirm={() => void submitConfirmed()}
        />
      )}
    </Card>
  )
}
