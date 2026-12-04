import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatTimestamp } from '@/lib/format'

import type { SubsiteRedeemCode } from '../api'

export function RedeemCodeDetails({
  row,
  source,
  status,
  locale,
  onClose,
}: {
  row: SubsiteRedeemCode
  source: string
  status: string
  locale?: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const fields = [
    { label: 'ID', value: row.id },
    { label: t('Issuance batch ID'), value: row.operation_id },
    {
      label: t('Amount'),
      value: formatQuotaWithCurrency(row.quota, { locale, abbreviate: false }),
    },
    { label: t('Status'), value: status },
    { label: t('Source'), value: source },
    { label: t('Owner user ID'), value: row.owner_id || '—' },
    {
      label: t('Created At'),
      value: row.created_at ? formatTimestamp(row.created_at) : '—',
    },
    {
      label: t('Expiration Time'),
      value: row.expires_at
        ? formatTimestamp(row.expires_at)
        : t('Never expires'),
    },
    { label: t('Redeemed By'), value: row.used_by ? `#${row.used_by}` : '—' },
    {
      label: t('Redeemed at'),
      value: row.used_at ? formatTimestamp(row.used_at) : '—',
    },
  ]
  return (
    <Dialog
      open
      title={t('Details')}
      contentClassName='sm:max-w-lg'
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <dl className='grid grid-cols-2 gap-4 text-sm'>
        <div className='col-span-2 grid gap-1'>
          <dt className='text-muted-foreground'>{t('Redemption code')}</dt>
          <dd className='font-mono break-all select-all'>
            {row.code || t('Unavailable')}
          </dd>
        </div>
        {fields.map(({ label, value }) => (
          <div className='grid gap-1' key={label}>
            <dt className='text-muted-foreground'>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
        <div className='col-span-2 grid gap-1'>
          <dt className='text-muted-foreground'>{t('Remark')}</dt>
          <dd className='break-words whitespace-pre-wrap'>
            {row.remark || '—'}
          </dd>
        </div>
      </dl>
    </Dialog>
  )
}
