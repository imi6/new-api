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
import { Check } from 'lucide-react'
import { useEffect, useId, useState, type ReactNode } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { getServerErrorMessage } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import type { Subsite, SubsiteDomain, SubsiteDomainReadiness } from '../api'
import { domainSchema } from '../lib/schemas'
import {
  DnsProviderPicker,
  DomainDnsGuide,
  type DnsProvider,
} from './domain-dns-guide'
import { SubsiteStatusBadge } from './status-badge'
import { TextField } from './text-field'

type WizardProps = {
  site: Subsite
  domain?: SubsiteDomain
  check?: SubsiteDomainReadiness
  dnsCheck?: SubsiteDomainReadiness
  defaultHost: string
  provider: DnsProvider
  onProviderChange: (provider: DnsProvider) => void
  cnameTarget?: string
  claimEnabled?: boolean
  wantsPrimary: boolean
  onWantsPrimaryChange: (primary: boolean) => void
  onEnter: (host: string) => void
  onAdd: (host: string) => void
  onVerify: (id: number) => void
  onVerifyDNS: (domain: SubsiteDomain, onReady: () => void) => void
  onPrimary: (id: number) => void
  error: unknown
  busy: boolean
  hint?: ReactNode
}

export function DomainBindingWizard(props: WizardProps) {
  const { t } = useTranslation()
  const primaryId = useId()
  const [reviewDNS, setReviewDNS] = useState(false)
  const form = useForm({
    resolver: zodResolver(domainSchema),
    defaultValues: { host: props.defaultHost },
  })
  const { setFocus } = form
  useEffect(() => {
    if (props.defaultHost && !props.domain) setFocus('host')
  }, [setFocus, props.defaultHost, props.domain])
  const domain = props.domain
  const ownership = props.dnsCheck
    ? (props.dnsCheck.dns_verified ?? props.dnsCheck.txt_verified)
    : Boolean(domain && domain.verified_at > 0)
  const routingDNS =
    props.dnsCheck?.cname_ready ?? Boolean(domain && domain.cname_ready_at > 0)
  const dnsReady = ownership && routingDNS
  const active = domain?.status === 'active'
  const failedRecheck = Boolean(domain?.failed_since)
  const primary = domain?.id === props.site.primary_domain_id
  let routingState = t('Not checked')
  if (active || props.check?.routing_ready) routingState = t('Verified')
  else if (props.check) routingState = t('Pending')
  let step = 1
  if (domain) step = active || (dnsReady && !reviewDNS) ? 3 : 2
  const readyForPlatform = Boolean(
    domain &&
    !active &&
    props.check?.routing_ready &&
    domain.https_ready_at > 0 &&
    dnsReady
  )
  const labels = [t('Enter domain'), t('Configure DNS'), t('Verify HTTPS')]
  const verifyLabel = step === 2 ? t('Verify DNS') : t('Verify HTTPS')
  const checks: [string, string][] = []
  if (step === 3 || props.dnsCheck) {
    checks.push(
      [t('Domain ownership'), ownership ? t('Verified') : t('Pending')],
      [t('DNS routing'), routingDNS ? t('Verified') : t('Pending')]
    )
  }
  if (step === 3 && domain) {
    checks.push(
      [t('HTTPS'), domain.https_ready_at > 0 ? t('Verified') : t('Pending')],
      [t('Domain routing'), routingState]
    )
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Bind a domain')}</CardTitle>
      </CardHeader>
      <CardContent className='grid min-w-0 gap-4'>
        <ol
          aria-label={t('Bind a domain')}
          className='grid grid-cols-3 gap-1.5 sm:gap-3'
        >
          {labels.map((label, index) => {
            const number = index + 1
            const current = number === step
            const done = !failedRecheck && (number < step || active)
            return (
              <li
                key={index}
                aria-current={current ? 'step' : undefined}
                className={cn(
                  'flex min-w-0 items-center justify-center gap-1.5 rounded-lg border px-1.5 py-2 text-center text-xs sm:text-sm',
                  current
                    ? 'border-primary/50 bg-primary/5 text-foreground font-medium'
                    : 'bg-muted/25 text-muted-foreground'
                )}
              >
                <span
                  aria-hidden='true'
                  className={cn(
                    'inline-flex size-5 shrink-0 items-center justify-center rounded-full text-xs',
                    current || done
                      ? 'bg-primary text-primary-foreground'
                      : 'bg-muted'
                  )}
                >
                  {done ? <Check className='size-3' /> : number}
                </span>
                {label}
              </li>
            )
          })}
        </ol>
        {!domain ? (
          <Form {...form}>
            <form
              className='grid gap-4'
              onSubmit={form.handleSubmit(({ host }) => props.onAdd(host))}
            >
              <fieldset disabled={props.busy} className='grid min-w-0 gap-4'>
                <div className='grid items-end gap-3 sm:grid-cols-[1fr_auto]'>
                  <TextField
                    control={form.control}
                    name='host'
                    label={t('Custom domain')}
                    required
                    placeholder='api.example.com'
                  />
                  <div className='flex h-9 items-center gap-2'>
                    <Switch
                      id={primaryId}
                      checked={props.wantsPrimary}
                      onCheckedChange={props.onWantsPrimaryChange}
                    />
                    <Label htmlFor={primaryId}>
                      {t('Set as primary domain')}
                    </Label>
                  </div>
                </div>
                <p className='text-muted-foreground text-sm'>
                  {t('Use a subdomain such as api.example.com.')}
                </p>
                <DnsProviderPicker
                  value={props.provider}
                  onChange={props.onProviderChange}
                  disabled={props.busy}
                />
                <Button
                  type='submit'
                  disabled={props.busy}
                  className='justify-self-end'
                >
                  {t('Get DNS records')}
                </Button>
              </fieldset>
            </form>
          </Form>
        ) : (
          <>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='font-semibold break-all'>{domain.host}</span>
              <SubsiteStatusBadge status={domain.status} />
            </div>
            {step === 2 && (
              <>
                <fieldset disabled={props.busy}>
                  <DnsProviderPicker
                    value={props.provider}
                    onChange={props.onProviderChange}
                    disabled={props.busy}
                  />
                </fieldset>
                <DomainDnsGuide
                  key={domain.id}
                  domain={domain}
                  provider={props.provider}
                  cnameTarget={props.cnameTarget}
                  claimEnabled={props.claimEnabled}
                  suggestSubdomain={
                    props.busy || domain.host.length + 4 > 253
                      ? undefined
                      : () => props.onEnter(`api.${domain.host}`)
                  }
                />
              </>
            )}
            {checks.length > 0 && (
              <ul
                className='grid grid-cols-1 gap-2 sm:grid-cols-2'
                aria-live='polite'
              >
                {checks.map(([label, status]) => (
                  <li
                    key={label}
                    className='flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-sm'
                  >
                    <span>{label}</span>
                    <span className='text-muted-foreground'>
                      {failedRecheck && active ? t('Not checked') : status}
                    </span>
                  </li>
                ))}
              </ul>
            )}
            {step === 3 && readyForPlatform && (
              <p className='text-muted-foreground text-sm'>
                {t(
                  'DNS and HTTPS are ready. The platform can now activate this domain.'
                )}
              </p>
            )}
            {props.hint}
            {props.wantsPrimary && !primary && (
              <p className='text-muted-foreground text-sm'>
                {t('Confirm the primary domain after activation.')}
              </p>
            )}
            <div className='flex flex-wrap justify-between gap-2'>
              <div className='flex flex-wrap gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  disabled={props.busy}
                  onClick={() => props.onEnter('')}
                >
                  {active ? t('Done') : t('Change domain')}
                </Button>
                {step === 3 && !active && (
                  <Button
                    type='button'
                    variant='outline'
                    disabled={props.busy}
                    onClick={() => setReviewDNS(true)}
                  >
                    {t('Configure DNS')}
                  </Button>
                )}
              </div>
              {active ? (
                !primary && (
                  <Button
                    variant={props.wantsPrimary ? 'default' : 'outline'}
                    disabled={props.busy}
                    onClick={() => props.onPrimary(domain.id)}
                  >
                    {t('Set as primary domain')}
                  </Button>
                )
              ) : (
                <Button
                  type='button'
                  disabled={props.busy}
                  onClick={() => {
                    if (step === 2)
                      props.onVerifyDNS(domain, () => setReviewDNS(false))
                    else props.onVerify(domain.id)
                  }}
                >
                  {props.busy ? t('Checking...') : verifyLabel}
                </Button>
              )}
            </div>
          </>
        )}
        {Boolean(props.error) && (
          <Alert variant='destructive'>
            <AlertDescription>
              {getServerErrorMessage(props.error, t('Please try again later.'))}
            </AlertDescription>
          </Alert>
        )}
      </CardContent>
    </Card>
  )
}
