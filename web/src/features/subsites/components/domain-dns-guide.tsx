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
import { useQuery } from '@tanstack/react-query'
import { Cloud, Globe, Network, Server } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { useAuthStore } from '@/stores/auth-store'

import { subsites, type SubsiteDomain } from '../api'

export type DnsProvider = 'cloudflare' | 'aliyun' | 'dnspod' | 'other'
type RecordMethod = 'claim' | 'shared' | 'address'

export function DnsProviderPicker(props: {
  value: DnsProvider
  onChange: (provider: DnsProvider) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const id = useId()
  const providers = [
    { value: 'cloudflare', label: 'Cloudflare', icon: Cloud },
    { value: 'aliyun', label: t('Alibaba Cloud DNS'), icon: Server },
    { value: 'dnspod', label: t('Tencent Cloud DNSPod'), icon: Network },
    { value: 'other', label: t('Other DNS provider'), icon: Globe },
  ] as const
  return (
    <div className='grid gap-2'>
      <span className='text-sm font-medium' id={id}>
        {t('DNS provider')}
      </span>
      <RadioGroup
        aria-labelledby={id}
        value={props.value}
        disabled={props.disabled}
        onValueChange={(value) => {
          const provider = providers.find((item) => item.value === value)
          if (provider) props.onChange(provider.value)
        }}
        className='grid-cols-2 sm:grid-cols-4'
      >
        {providers.map(({ value, label, icon: Icon }) => (
          <Label
            key={value}
            htmlFor={id + '-' + value}
            className='border-input hover:bg-muted/40 has-[[data-checked]]:border-primary has-[[data-checked]]:bg-muted/50 flex cursor-pointer gap-2 rounded-lg border px-3 py-3'
          >
            <RadioGroupItem value={value} id={id + '-' + value} />
            <Icon
              className='text-muted-foreground hidden size-4 shrink-0 lg:block'
              aria-hidden
            />
            <span className='min-w-0 leading-snug'>{label}</span>
          </Label>
        ))}
      </RadioGroup>
    </div>
  )
}

function DnsRecord(props: {
  type: 'A' | 'AAAA' | 'CNAME' | 'TXT'
  name: string
  value: string
}) {
  const { t } = useTranslation()
  const nameLabels = {
    TXT: t('TXT record name'),
    CNAME: t('CNAME record name'),
    A: t('Record name'),
    AAAA: t('Record name'),
  }
  const valueLabels = {
    TXT: t('TXT record value'),
    CNAME: t('CNAME target'),
    A: t('Record value'),
    AAAA: t('Record value'),
  }
  const fields = [
    { label: t('Type'), value: props.type, field: t('Type') },
    {
      label: t('Name'),
      value: props.name,
      field: nameLabels[props.type],
    },
    {
      label: t('Value'),
      value: props.value,
      field: valueLabels[props.type],
    },
  ]
  return (
    <dl className='bg-muted/25 grid gap-x-4 gap-y-1 rounded-lg border px-3 py-2 sm:grid-cols-[6rem_1fr_1.5fr]'>
      {fields.map((field) => (
        <div
          key={field.label}
          className='grid min-w-0 grid-cols-[4rem_1fr] items-center gap-x-2 sm:block'
        >
          <dt className='text-muted-foreground text-xs'>{field.label}</dt>
          <dd className='flex min-w-0 items-center gap-1'>
            <code className='min-w-0 text-sm break-all'>{field.value}</code>
            <CopyButton
              value={field.value}
              aria-label={t('Copy {{field}}', { field: field.field })}
            />
          </dd>
        </div>
      ))}
    </dl>
  )
}

export function DomainDnsGuide(props: {
  domain: SubsiteDomain
  provider: DnsProvider
  cnameTarget?: string
  claimEnabled?: boolean
  suggestSubdomain?: () => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const userId = useAuthStore((state) => state.auth.user?.id)
  const [zoneInput, setZoneInput] = useState<string>()
  const [relativeFormat, setRelativeFormat] = useState(false)
  const [chosenMethod, setChosenMethod] = useState<RecordMethod>()
  const {
    host,
    txt_name: txtName,
    txt_value: txtValue,
    dns_zone_hint: zoneHint,
  } = props.domain
  const zone = (zoneInput ?? zoneHint ?? '')
    .trim()
    .toLowerCase()
    .replace(/\.$/, '')
  const zoneMatchesHost =
    zone.length > 0 && (zone === host || host.endsWith('.' + zone))
  const zoneValid =
    zoneMatchesHost &&
    (zoneHint
      ? zone === zoneHint || zone.endsWith('.' + zoneHint)
      : zone.includes('.'))
  const relative =
    props.provider === 'aliyun' ||
    props.provider === 'dnspod' ||
    (props.provider === 'other' && relativeFormat)
  const target = props.cnameTarget !== host ? props.cnameTarget : undefined
  const canClaim =
    props.claimEnabled &&
    target &&
    txtValue &&
    /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(txtValue) &&
    txtValue.length + 1 + target.length <= 253
  const claimTarget = canClaim ? txtValue + '.' + target : undefined
  const isApex = zoneValid && zone === host
  let method: RecordMethod = chosenMethod ?? (claimTarget ? 'claim' : 'shared')
  if (isApex) method = 'address'
  else if (method === 'claim' && !claimTarget) method = 'shared'
  const entry = useQuery({
    queryKey: ['subsites', 'owner-dns-entry', userId, target],
    queryFn: ({ signal }) => subsites.ownerDnsEntry(signal),
    enabled: Boolean(userId && target && method === 'address'),
    staleTime: 60_000,
    retry: false,
    meta: { errorToast: false, errorRedirect: false },
  })
  const addresses =
    target && entry.data?.cname_target === target
      ? (entry.data.entry_addresses ?? [])
      : []
  function recordName(fullName: string) {
    if (!relative) return fullName
    if (fullName === zone) return '@'
    return fullName.slice(0, -(zone.length + 1))
  }
  const showRecords = !relative || zoneValid
  return (
    <div className='grid gap-3 text-sm'>
      <div className='grid items-end gap-3 sm:grid-cols-2'>
        {props.provider === 'other' && (
          <div className='grid gap-1.5'>
            <Label htmlFor={id + '-format'}>{t('DNS record format')}</Label>
            <NativeSelect
              id={id + '-format'}
              value={relativeFormat ? 'relative' : 'full'}
              onChange={(event) =>
                setRelativeFormat(event.target.value === 'relative')
              }
            >
              <NativeSelectOption value='full'>
                {t('Full name')}
              </NativeSelectOption>
              <NativeSelectOption value='relative'>
                {t('Host prefix')}
              </NativeSelectOption>
            </NativeSelect>
          </div>
        )}
        {relative && (
          <div className='grid gap-1.5'>
            <Label htmlFor={id + '-zone'}>{t('DNS zone')}</Label>
            <Input
              id={id + '-zone'}
              value={zoneInput ?? zoneHint ?? ''}
              placeholder='example.com'
              aria-invalid={Boolean(zoneInput) && !zoneValid}
              aria-describedby={id + '-zone-hint'}
              onChange={(event) => setZoneInput(event.target.value)}
            />
            <p className='text-muted-foreground text-xs' id={id + '-zone-hint'}>
              {zoneInput && !zoneValid
                ? t('Enter the domain or one of its parent zones.')
                : t('Enter the zone shown in your DNS dashboard.')}
            </p>
          </div>
        )}
        {target && (
          <div className='grid gap-1.5'>
            <Label htmlFor={id + '-method'}>{t('DNS setup method')}</Label>
            <NativeSelect
              id={id + '-method'}
              value={method}
              onChange={(event) =>
                setChosenMethod(event.target.value as RecordMethod)
              }
            >
              {claimTarget && !isApex && (
                <NativeSelectOption value='claim'>
                  {t('Dedicated CNAME')}
                </NativeSelectOption>
              )}
              {!isApex && (
                <NativeSelectOption value='shared'>
                  {t('TXT + CNAME')}
                </NativeSelectOption>
              )}
              <NativeSelectOption value='address'>
                {t('TXT + A/AAAA')}
              </NativeSelectOption>
            </NativeSelect>
          </div>
        )}
      </div>
      {props.provider === 'cloudflare' && (
        <p className='text-muted-foreground'>
          {method === 'address'
            ? t(
                'The proxy returns Cloudflare addresses. Select DNS only so the platform can verify the target.'
              )
            : t(
                'Cloudflare: open your domain, select DNS, then Records and Add record. Choose DNS only for the CNAME.'
              )}
        </p>
      )}
      {(props.provider === 'aliyun' || props.provider === 'dnspod') && (
        <p className='text-muted-foreground'>
          {t(
            'Alibaba Cloud DNS or Tencent Cloud DNSPod: open the DNS records for your domain and select Add record. If the editor adds your domain automatically, enter only the relative record name.'
          )}
        </p>
      )}
      {showRecords && method !== 'claim' && txtName && txtValue && (
        <DnsRecord type='TXT' name={recordName(txtName)} value={txtValue} />
      )}
      {showRecords && target && method !== 'address' && (
        <DnsRecord
          type='CNAME'
          name={recordName(host)}
          value={method === 'claim' && claimTarget ? claimTarget : target}
        />
      )}
      {showRecords && target && method === 'address' && (
        <div className='grid gap-2'>
          {addresses.map((ip) => (
            <DnsRecord
              key={ip}
              type={ip.includes(':') ? 'AAAA' : 'A'}
              name={recordName(host)}
              value={ip}
            />
          ))}
          {addresses.length > 0 ? (
            <p className='text-muted-foreground'>
              {t('Add one record for each address listed.')}
            </p>
          ) : (
            <div className='flex flex-wrap items-center gap-2' role='status'>
              {entry.isFetching
                ? t('Loading...')
                : t(
                    'Check the public A and AAAA records for {{target}} with your platform administrator.',
                    { target }
                  )}
              {userId && !entry.isFetching && (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => void entry.refetch()}
                >
                  {t('Retry')}
                </Button>
              )}
            </div>
          )}
        </div>
      )}
      {!target && (
        <p className='text-muted-foreground'>
          {t(
            'The platform has not configured a CNAME target. Contact the site administrator.'
          )}
        </p>
      )}
      {isApex && props.suggestSubdomain && (
        <Button
          type='button'
          variant='outline'
          size='sm'
          className='w-fit'
          onClick={props.suggestSubdomain}
        >
          {t('Use {{host}}', { host: 'api.' + host })}
        </Button>
      )}
    </div>
  )
}

export function DomainDnsFaq(props: { claimEnabled?: boolean }) {
  const { t } = useTranslation()
  const questions = [
    {
      id: 'propagation',
      title: t('Why are my DNS records still pending?'),
      answer: t(
        'Check the name and value in the authoritative DNS zone, then retry after the DNS TTL expires.'
      ),
    },
    {
      id: 'cloudflare',
      title: t('Why does Cloudflare need DNS only?'),
      answer: t(
        'The proxy returns Cloudflare addresses. Select DNS only so the platform can verify the target.'
      ),
    },
    {
      id: 'apex',
      title: t('How do I connect a root domain?'),
      answer: t(
        'For a root domain, keep the TXT record and use the public A or AAAA addresses of the CNAME target.'
      ),
    },
    {
      id: 'https',
      title: t('Why is HTTPS still pending?'),
      answer: t(
        'Allow time for certificate issuance. If HTTPS stays pending, ask the platform to check the certificate and proxy for your domain.'
      ),
    },
    {
      id: 'proof',
      title: t('Do I need a TXT record or manual approval?'),
      answer: [
        props.claimEnabled
          ? t(
              'Use the dedicated CNAME to verify ownership. The shared target and direct IP records require TXT.'
            )
          : t('Add the TXT record shown to verify ownership.'),
        t(
          'New custom domains go live on active or pending subsites after all four checks pass. A pending subsite opens automatically at the same time.'
        ),
      ].join(' '),
    },
  ]
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('DNS troubleshooting')}</CardTitle>
      </CardHeader>
      <CardContent>
        <Accordion>
          {questions.map((question) => (
            <AccordionItem key={question.id} value={question.id}>
              <AccordionTrigger>{question.title}</AccordionTrigger>
              <AccordionContent className='text-muted-foreground'>
                {question.answer}
              </AccordionContent>
            </AccordionItem>
          ))}
        </Accordion>
      </CardContent>
    </Card>
  )
}
