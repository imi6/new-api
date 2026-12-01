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
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import { subsites, subsiteKeys, type Subsite, type SubsiteDomain } from '../api'
import { domainSchema } from '../lib/schemas'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { TextField } from './text-field'

export function SubsiteDomains(props: {
  site: Subsite
  domains: SubsiteDomain[]
  cnameTarget?: string
  admin?: boolean
  readOnly?: boolean
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [removing, setRemoving] = useState<SubsiteDomain | null>(null)
  const form = useForm({
    resolver: zodResolver(domainSchema),
    defaultValues: { host: '' },
  })
  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
    toast.success(t('Saved successfully'))
  }
  const add = useMutation({
    mutationFn: (host: string) => subsites.addDomain(props.site.id, host),
    onSuccess: async () => {
      form.reset()
      await refresh()
    },
  })
  const verify = useMutation({
    mutationFn: (id: number) => subsites.verifyDomain(props.site.id, id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
    },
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
    onSuccess: async (saved) => {
      setRemoving(null)
      if (saved) await refresh()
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
  const cnameTarget = props.cnameTarget ?? verify.data?.cname_target
  const routingStatus = verify.data?.routing_ready
    ? t('Verified')
    : t('Pending')

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Domains')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {props.domains.length === 0 && (
          <p className='text-muted-foreground text-sm'>
            {t('No domains configured')}
          </p>
        )}
        {props.domains.map((domain) => (
          <div key={domain.id} className='grid gap-3 rounded-lg border p-4'>
            <div className='flex min-w-0 flex-wrap items-center gap-2'>
              <span className='font-medium break-all'>
                {domain.retired_host || domain.host}
              </span>
              <SubsiteStatusBadge status={domainStatus(domain)} />
              {primary?.id === domain.id && (
                <Badge variant='outline'>{t('Primary domain')}</Badge>
              )}
            </div>
            {!domain.platform &&
              domain.status !== 'active' &&
              domain.status !== 'retired' && (
                <ul className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 text-sm'>
                  <li>
                    {t('TXT record')} ·{' '}
                    {domain.verified_at > 0 ? t('Verified') : t('Pending')}
                  </li>
                  <li>
                    {t('CNAME record')} ·{' '}
                    {domain.cname_ready_at > 0 ? t('Verified') : t('Pending')}
                  </li>
                  <li>
                    {t('HTTPS')} ·{' '}
                    {domain.https_ready_at > 0 ? t('Verified') : t('Pending')}
                  </li>
                  <li>
                    {t('Domain routing')} ·{' '}
                    {verify.variables === domain.id && verify.data
                      ? routingStatus
                      : t('Not checked')}
                  </li>
                </ul>
              )}
            {!props.admin &&
              !domain.platform &&
              domain.txt_name &&
              domain.txt_value &&
              domain.status !== 'active' &&
              domain.status !== 'retired' && (
                <div className='grid min-w-0 gap-2 text-sm'>
                  <div className='font-medium'>{t('DNS configuration')}</div>
                  <dl className='bg-muted/25 grid min-w-0 gap-2 rounded-lg border p-3'>
                    <DnsRow
                      label={t('TXT record name')}
                      value={domain.txt_name}
                    />
                    <DnsRow
                      label={t('TXT record value')}
                      value={domain.txt_value}
                    />
                  </dl>
                  {cnameTarget && cnameTarget !== domain.host ? (
                    <>
                      <dl className='bg-muted/25 grid min-w-0 gap-2 rounded-lg border p-3'>
                        <DnsRow
                          label={t('CNAME record name')}
                          value={domain.host}
                        />
                        <DnsRow label={t('CNAME target')} value={cnameTarget} />
                      </dl>
                      <div className='text-muted-foreground'>
                        <p>
                          {t(
                            'In Cloudflare, set the CNAME record to DNS only.'
                          )}
                        </p>
                        <p>
                          {t('Add both DNS records, then select Verify DNS.')}
                        </p>
                      </div>
                    </>
                  ) : (
                    <p className='text-muted-foreground'>
                      {t(
                        'The platform has not configured a CNAME target. Contact the site administrator.'
                      )}
                    </p>
                  )}
                </div>
              )}
            {!props.readOnly && domain.status !== 'retired' && (
              <div className='flex flex-wrap gap-2'>
                {domain.status === 'active' && primary?.id !== domain.id && (
                  <Button
                    variant='outline'
                    size='sm'
                    disabled={setPrimary.isPending}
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
                        changeStatus.isPending ||
                        (domain.status === 'active' &&
                          primary?.id === domain.id)
                      }
                      onClick={() => changeStatus.mutate(domain)}
                    >
                      {domain.status === 'active'
                        ? t('Disable')
                        : t('Activate domain')}
                    </Button>
                  )}
                {!props.admin &&
                  !domain.platform &&
                  domain.status !== 'active' && (
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={verify.isPending}
                      onClick={() => verify.mutate(domain.id)}
                    >
                      {t('Verify DNS')}
                    </Button>
                  )}
                {!domain.platform &&
                  props.site.primary_domain_id !== domain.id &&
                  primary?.id !== domain.id &&
                  (props.admin || domain.status !== 'active') && (
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => setRemoving(domain)}
                    >
                      {t('Delete')}
                    </Button>
                  )}
              </div>
            )}
          </div>
        ))}
        {!props.admin && !props.readOnly && (
          <Form {...form}>
            <form
              className='flex flex-wrap items-end gap-3'
              onSubmit={form.handleSubmit((input) => add.mutate(input.host))}
            >
              <div className='min-w-0 flex-1'>
                <TextField
                  control={form.control}
                  name='host'
                  label={t('Custom domain')}
                  required
                />
              </div>
              <Button type='submit' disabled={add.isPending}>
                {t('Add domain')}
              </Button>
            </form>
          </Form>
        )}
      </CardContent>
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
    </Card>
  )
}

function domainStatus(domain: SubsiteDomain) {
  if (domain.status !== 'pending' || domain.platform) return domain.status
  return domain.verified_at ? 'dns_verified' : 'pending_dns'
}

function DnsRow(props: { label: string; value: string }) {
  const { t } = useTranslation()
  return (
    <div className='grid gap-1 sm:grid-cols-[10rem_1fr]'>
      <dt className='text-muted-foreground'>{props.label}</dt>
      <dd className='flex min-w-0 items-center gap-2'>
        <code className='min-w-0 break-all'>{props.value}</code>
        <CopyButton
          value={props.value}
          aria-label={t('Copy {{field}}', { field: props.label })}
        />
      </dd>
    </div>
  )
}
