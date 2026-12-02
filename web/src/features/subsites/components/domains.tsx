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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Globe } from 'lucide-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import type { DomainTicket } from '@/features/support-tickets/types'
import { useAuthStore } from '@/stores/auth-store'

import {
  subsites,
  subsiteKeys,
  type Subsite,
  type SubsiteDetail,
  type SubsiteDomain,
  type SubsiteDomainReadiness,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { DomainBindingWizard } from './domain-binding-wizard'
import {
  DnsProviderPicker,
  DomainDnsFaq,
  DomainDnsGuide,
  type DnsProvider,
} from './domain-dns-guide'
import { SubsiteStatusBadge } from './status-badge'

type DomainPageProps = {
  site: Subsite
  domains: SubsiteDomain[]
  cnameTarget?: string
  cnameClaimEnabled?: boolean
  admin?: boolean
  readOnly?: boolean
}

export function SubsiteDomains(props: DomainPageProps) {
  const userId = useAuthStore((state) => state.auth.user?.id)
  return (
    <DomainPage
      key={`${userId}:${props.site.id}:${!!props.admin}:${!!props.readOnly}`}
      {...props}
      domains={props.domains.filter((domain) => domain.status !== 'retired')}
      userId={userId}
    />
  )
}

function DomainPage(props: DomainPageProps & { userId?: number }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const wizardRef = useRef<HTMLDivElement>(null)
  const [removing, setRemoving] = useState<SubsiteDomain | null>(null)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [defaultHost, setDefaultHost] = useState('')
  const [provider, setProvider] = useState<DnsProvider>('cloudflare')
  const [wantsPrimary, setWantsPrimary] = useState(false)
  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
    toast.success(t('Saved successfully'))
  }
  const ownerKey = subsiteKeys.owner(props.userId)
  const add = useMutation({
    mutationFn: (host: string) => subsites.addDomain(props.site.id, host),
    onSuccess: async (created) => {
      queryClient.setQueryData<SubsiteDetail>(ownerKey, (detail) => {
        if (detail?.site?.id !== props.site.id) return detail
        const domains = detail.domains ?? []
        if (domains.some((domain) => domain.id === created.id)) return detail
        return { ...detail, domains: [...domains, created] }
      })
      setSelectedId(created.id)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
    },
  })
  const dns = useMutation({
    mutationFn: async (domain: SubsiteDomain) => ({
      domain,
      readiness: await subsites.verifyDomain(props.site.id, domain.id, 'dns'),
    }),
  })
  const verify = useMutation({
    mutationFn: async (id: number) => {
      const readiness = await subsites.verifyDomain(props.site.id, id)
      await queryClient.invalidateQueries(
        { queryKey: ownerKey, exact: true },
        { throwOnError: true }
      )
      const detail = queryClient.getQueryData<SubsiteDetail>(ownerKey)
      const checkedDomain = (detail?.domains ?? props.domains).find(
        (domain) => domain.id === id
      )
      return { readiness, checkedDomain }
    },
    onSuccess: () => dns.reset(),
  })
  const changeStatus = useMutation({
    mutationFn: async (domain: SubsiteDomain) => {
      const status = domain.status === 'active' ? 'disabled' : 'active'
      const proof = await verification.authorize(
        props.site.id,
        `domain_status/${domain.id}`,
        { status }
      )
      if (!proof) return false
      await subsites.adminDomain(props.site.id, domain.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (saved) await refresh()
    },
  })
  const remove = useMutation({
    mutationFn: async (id: number) => {
      const proof = await verification.authorize(
        props.site.id,
        `domain_delete/${id}`,
        {}
      )
      if (!proof) return false
      await subsites.removeDomain(
        props.site.id,
        id,
        Boolean(props.admin),
        proof
      )
      return true
    },
    onSuccess: async (saved, id) => {
      setRemoving(null)
      if (!saved) return
      for (const key of [ownerKey, subsiteKeys.adminSite(props.site.id)]) {
        queryClient.setQueryData<SubsiteDetail>(key, (detail) => {
          if (detail?.site?.id !== props.site.id || !detail.domains) {
            return detail
          }
          return {
            ...detail,
            domains: detail.domains.filter((domain) => domain.id !== id),
          }
        })
      }
      if (selectedId === id) enterDomain('')
      await refresh()
    },
  })
  const setPrimary = useMutation({
    mutationFn: async (id: number) => {
      const proof = await verification.authorize(
        props.site.id,
        `domain_primary/${id}`,
        {}
      )
      if (!proof) return false
      await subsites.setPrimaryDomain(
        props.site.id,
        id,
        Boolean(props.admin),
        proof
      )
      return true
    },
    onSuccess: async (saved) => {
      if (saved) await refresh()
    },
  })
  const activeDomains = props.domains.filter(
    (domain) => domain.status === 'active'
  )
  const primary =
    activeDomains.find(
      (domain) => domain.id === props.site.primary_domain_id
    ) ??
    activeDomains.find((domain) => domain.platform) ??
    activeDomains[0]
  const writable = !props.admin && !props.readOnly
  const inspectableDomains = writable
    ? []
    : props.domains.filter(
        (domain) =>
          !domain.platform &&
          (domain.status === 'pending' || domain.status === 'disabled')
      )
  const busy =
    add.isPending ||
    dns.isPending ||
    verify.isPending ||
    remove.isPending ||
    setPrimary.isPending ||
    changeStatus.isPending
  const selected = props.domains.find(
    (domain) =>
      domain.id === selectedId &&
      !domain.platform &&
      (domain.status === 'pending' ||
        domain.status === 'active' ||
        domain.status === 'disabled')
  )
  const check =
    selected && verify.data?.checkedDomain === selected
      ? verify.data.readiness
      : undefined
  const dnsCheck =
    selected && dns.data?.domain === selected ? dns.data.readiness : undefined
  const cnameTarget = props.cnameTarget ?? verify.data?.readiness.cname_target
  function enterDomain(host: string) {
    setSelectedId(null)
    setWantsPrimary(false)
    setDefaultHost(host)
    add.reset()
    dns.reset()
    verify.reset()
  }
  function resume(domain: SubsiteDomain) {
    dns.reset()
    verify.reset()
    setSelectedId(domain.id)
    setWantsPrimary(false)
    wizardRef.current?.focus()
  }
  const columns: StaticDataTableColumn<SubsiteDomain>[] = [
    {
      id: 'domain',
      header: t('Domain'),
      cell: (domain) => (
        <div
          id={`subsite-domain-${domain.id}`}
          tabIndex={-1}
          className='flex min-w-32 flex-wrap items-center gap-2'
        >
          <span className='font-medium break-all whitespace-normal'>
            {domain.host}
          </span>
          {primary?.id === domain.id && (
            <Badge variant='outline'>{t('Primary domain')}</Badge>
          )}
          {Boolean(domain.failed_since) && (
            <DomainCheckHint
              domain={domain}
              reportSiteId={
                props.admin || domain.platform ? undefined : props.site.id
              }
            />
          )}
        </div>
      ),
    },
    {
      id: 'dns',
      header: t('DNS configuration'),
      cell: (domain) => {
        if (domain.platform || domain.failed_since) return '—'
        return domain.verified_at > 0 && domain.cname_ready_at > 0
          ? t('Verified')
          : t('Pending')
      },
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (d) => <SubsiteStatusBadge status={domainStatus(d)} />,
    },
    {
      id: 'https',
      header: t('HTTPS'),
      cell: (domain) => {
        if (domain.platform || domain.failed_since) return '—'
        return domain.https_ready_at > 0 ? t('Verified') : t('Not checked')
      },
    },
  ]
  if (!props.readOnly)
    columns.push({
      id: 'actions',
      header: t('Actions'),
      cell: (domain) => (
        <div className='flex flex-wrap gap-1.5'>
          {writable && !domain.platform && domain.status !== 'active' && (
            <Button
              variant='outline'
              size='sm'
              disabled={busy}
              onClick={() => resume(domain)}
            >
              {t('Continue setup')}
            </Button>
          )}
          {domain.status === 'active' && primary?.id !== domain.id && (
            <Button
              variant='outline'
              size='sm'
              disabled={busy}
              onClick={() => setPrimary.mutate(domain.id)}
            >
              {t('Set as primary domain')}
            </Button>
          )}
          {props.admin &&
            (domain.status === 'active' ||
              domain.platform ||
              (domain.verified_at > 0 && domain.cname_ready_at > 0) ||
              domain.https_ready_at > 0) && (
              <Button
                variant='outline'
                size='sm'
                disabled={
                  busy ||
                  (domain.status === 'active' && primary?.id === domain.id)
                }
                onClick={() => changeStatus.mutate(domain)}
              >
                {domain.status === 'active'
                  ? t('Disable')
                  : t('Activate domain')}
              </Button>
            )}
          {!domain.platform &&
            props.site.primary_domain_id !== domain.id &&
            primary?.id !== domain.id &&
            (props.admin || domain.status !== 'active') && (
              <Button
                variant='ghost'
                size='sm'
                disabled={busy}
                onClick={() => setRemoving(domain)}
              >
                {t('Delete')}
              </Button>
            )}
        </div>
      ),
    })

  return (
    <div className='grid min-w-0 gap-4'>
      {writable && (
        <div ref={wizardRef} tabIndex={-1} className='min-w-0 scroll-mt-4'>
          <DomainBindingWizard
            key={selected?.id ?? `input:${defaultHost}`}
            site={props.site}
            domain={selected}
            check={check}
            dnsCheck={dnsCheck}
            defaultHost={defaultHost}
            provider={provider}
            onProviderChange={setProvider}
            cnameTarget={cnameTarget}
            claimEnabled={props.cnameClaimEnabled}
            wantsPrimary={wantsPrimary}
            onWantsPrimaryChange={setWantsPrimary}
            onEnter={enterDomain}
            onAdd={(host) => {
              const existing = props.domains.find(
                (d) =>
                  d.host === host.toLowerCase().replace(/\.$/, '') &&
                  !d.platform
              )
              if (existing) setSelectedId(existing.id)
              else add.mutate(host)
            }}
            onVerifyDNS={(domain, onReady) =>
              dns.mutate(domain, {
                onSuccess: ({ readiness }) => {
                  if (
                    (readiness.dns_verified ?? readiness.txt_verified) &&
                    readiness.cname_ready
                  ) {
                    onReady()
                    verify.mutate(domain.id)
                  }
                },
              })
            }
            onVerify={(id) => verify.mutate(id)}
            onPrimary={(id) => setPrimary.mutate(id)}
            busy={busy}
            error={selected ? (dns.error ?? verify.error) : add.error}
            hint={
              selected &&
              !selected.failed_since && (
                <DomainCheckHint
                  domain={selected}
                  check={check}
                  dnsCheck={dnsCheck}
                  previouslyChecked={
                    selected.status === 'pending' &&
                    verify.data?.checkedDomain?.id === selected.id
                  }
                  reportSiteId={props.site.id}
                />
              )
            }
          />
        </div>
      )}
      <Card className='min-w-0'>
        <CardHeader>
          <CardTitle>{t('Bound domains')}</CardTitle>
        </CardHeader>
        <CardContent>
          <StaticDataTable
            columns={columns}
            data={props.domains}
            getRowKey={(domain) => domain.id}
            emptyContent={
              <EmptyState
                icon={Globe}
                title={t('No domains configured')}
                className='min-h-28'
              />
            }
          />
          {inspectableDomains.length > 0 && (
            <Accordion>
              {inspectableDomains.map((domain) => (
                <AccordionItem key={domain.id} value={String(domain.id)}>
                  <AccordionTrigger>
                    {domain.host} · {t('DNS configuration')}
                  </AccordionTrigger>
                  <AccordionContent className='grid gap-3'>
                    {!domain.failed_since && (
                      <ul className='text-muted-foreground grid gap-1 text-sm'>
                        <li>
                          {t('Domain ownership')} ·{' '}
                          {domain.verified_at > 0
                            ? t('Verified')
                            : t('Pending')}
                        </li>
                        <li>
                          {t('DNS routing')} ·{' '}
                          {domain.cname_ready_at > 0
                            ? t('Verified')
                            : t('Pending')}
                        </li>
                        <li>
                          {t('HTTPS')} ·{' '}
                          {domain.https_ready_at > 0
                            ? t('Verified')
                            : t('Not checked')}
                        </li>
                        <li>
                          {t('Domain routing')} · {t('Not checked')}
                        </li>
                      </ul>
                    )}
                    {!props.admin && (
                      <>
                        <DnsProviderPicker
                          value={provider}
                          onChange={setProvider}
                        />
                        <DomainDnsGuide
                          domain={domain}
                          provider={provider}
                          cnameTarget={cnameTarget}
                          claimEnabled={props.cnameClaimEnabled}
                        />
                      </>
                    )}
                    {!domain.failed_since && (
                      <DomainCheckHint
                        domain={domain}
                        reportSiteId={props.admin ? undefined : props.site.id}
                      />
                    )}
                  </AccordionContent>
                </AccordionItem>
              ))}
            </Accordion>
          )}
        </CardContent>
      </Card>
      {!props.admin && <DomainDnsFaq claimEnabled={props.cnameClaimEnabled} />}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setRemoving(null)
        }}
        title={t('Delete domain')}
        desc={t('Remove {{domain}} from this subsite?', {
          domain: removing?.host,
        })}
        confirmText={t('Delete')}
        destructive
        isLoading={remove.isPending}
        handleConfirm={() => {
          if (removing) {
            remove.mutate(removing.id)
            setRemoving(null)
          }
        }}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}

function domainStatus(domain: SubsiteDomain) {
  if (domain.status !== 'pending' || domain.platform) return domain.status
  return domain.verified_at > 0 && domain.cname_ready_at > 0
    ? 'dns_verified'
    : 'pending_dns'
}

function DomainCheckHint(props: {
  domain: SubsiteDomain
  check?: SubsiteDomainReadiness
  dnsCheck?: SubsiteDomainReadiness
  previouslyChecked?: boolean
  reportSiteId?: number
}) {
  const { t } = useTranslation()
  let hint: string | undefined
  const checks: DomainTicket['checks'] = []
  const retryUntil = (props.domain.activation_retry_until ?? 0) * 1000
  const retrying = props.domain.status === 'pending' && retryUntil > Date.now()
  if (props.dnsCheck || props.previouslyChecked || retrying) {
    const ownership = props.dnsCheck
      ? (props.dnsCheck.dns_verified ?? props.dnsCheck.txt_verified)
      : props.domain.verified_at > 0
    const routing = props.dnsCheck
      ? props.dnsCheck.cname_ready
      : props.domain.cname_ready_at > 0
    if (!ownership) {
      checks.push('Domain ownership')
    }
    if (!routing) checks.push('DNS routing')
    if (checks.length > 0) {
      hint = t(
        'Check the published DNS records and wait for DNS changes to take effect.'
      )
    } else if (!props.dnsCheck && !props.domain.https_ready_at) {
      checks.push('HTTPS')
      hint = t(
        'DNS is ready. Check whether the edge has issued a certificate for this domain.'
      )
    } else if (props.check?.routing_ready === false) {
      checks.push('Domain routing')
      hint = t(
        'The certificate is valid. Check that the proxy preserves the domain and forwards requests to NewAPI.'
      )
    }
  } else if (props.domain.failed_since) {
    checks.push('Domain recheck failed')
    hint = t(
      'A domain recheck failed. Confirm its DNS records, certificate, and proxy settings.'
    )
  }
  const awaitingActivation = props.domain.activation_recheck_pending || retrying
  return hint || awaitingActivation ? (
    <Alert>
      <AlertDescription>
        {hint}
        {awaitingActivation && (
          <p>
            {t(
              'New custom domains go live on active or pending subsites after all four checks pass. A pending subsite opens automatically at the same time.'
            )}
          </p>
        )}
        {props.reportSiteId && checks.length > 0 && (
          <Link
            to='/support-tickets'
            search={{
              domain: {
                siteId: props.reportSiteId,
                host: props.domain.host,
                checks,
              },
            }}
            className={buttonVariants({
              variant: 'link',
              size: 'sm',
              className: 'w-fit px-0',
            })}
          >
            {t('Contact platform support')}
          </Link>
        )}
      </AlertDescription>
    </Alert>
  ) : null
}
