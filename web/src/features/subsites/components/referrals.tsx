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
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatBillingCurrencyFromUSD,
  formatQuotaWithCurrency,
} from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import {
  subsites,
  type Subsite,
  type SubsiteReferralMember,
  type SubsiteReferralSettings,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteTable } from './subsite-table'

const referralKey = (siteId: number) =>
  ['subsites', 'owner-referrals', siteId] as const

export function SubsiteReferrals({
  site,
  readOnly,
}: {
  site: Subsite
  readOnly: boolean
}) {
  const settings = useQuery({
    queryKey: referralKey(site.id),
    queryFn: ({ signal }) => subsites.referrals(site.id, signal),
  })
  if (settings.isPending) {
    return <LoadingState />
  }
  if (settings.isError) {
    return <ErrorState onRetry={() => void settings.refetch()} />
  }
  return (
    <ReferralSettings
      key={`${site.id}:${settings.data.version}`}
      siteId={site.id}
      settings={settings.data}
      readOnly={readOnly}
    />
  )
}

function ReferralSettings({
  siteId,
  settings,
  readOnly,
}: {
  siteId: number
  settings: SubsiteReferralSettings
  readOnly: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [enabled, setEnabled] = useState(settings.enabled)
  const [siteRate, setSiteRate] = useState(
    settings.rate_bps == null
      ? ''
      : String(Math.min(settings.rate_bps, settings.max_rate_bps) / 100)
  )
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const [search, setSearch] = useState('')
  const [username, setUsername] = useState('')
  const [member, setMember] = useState<SubsiteReferralMember | null>(null)
  const [memberRate, setMemberRate] = useState('')
  const params = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    username,
  }

  const members = useQuery({
    queryKey: [...referralKey(siteId), 'members', params],
    queryFn: ({ signal }) => subsites.referralMembers(siteId, params, signal),
    enabled: settings.authorized,
    placeholderData: keepPreviousData,
  })
  const save = useMutation({
    mutationFn: async (input: { rate: string; userId?: number }) => {
      const rate_bps =
        input.rate === '' ? null : Math.round(Number(input.rate) * 100)
      const action = input.userId
        ? `referral_user_rate/${input.userId}`
        : 'referral_policy'
      const body = input.userId
        ? { rate_bps, version: settings.version }
        : { enabled, rate_bps, version: settings.version }
      const proof = await verification.authorize(siteId, action, body)
      if (!proof) return false
      if (input.userId) {
        await subsites.saveReferralRate(siteId, input.userId, proof)
      } else {
        await subsites.saveReferrals(siteId, proof)
      }
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setMember(null)
      await client.invalidateQueries({ queryKey: referralKey(siteId) })
      toast.success(t('Saved successfully'))
    },
  })
  const locked =
    readOnly || !settings.authorized || save.isPending || verification.isActive
  const baseRate = settings.base_rate_bps
  const defaultRate = settings.rate_bps ?? baseRate
  const previewSiteRate =
    siteRate === '' ? baseRate : Math.round(Number(siteRate) * 100)
  const previewMemberRate =
    memberRate === '' ? defaultRate : Math.round(Number(memberRate) * 100)

  return (
    <div className='grid gap-4'>
      <Card>
        <CardHeader>
          <CardTitle>{t('Referral rebate')}</CardTitle>
        </CardHeader>
        <CardContent>
          {!settings.authorized ? (
            <p className='text-muted-foreground text-sm'>
              {t(
                'The platform must enable referral rebates and set a budget for this subsite.'
              )}
            </p>
          ) : (
            <form
              className='grid max-w-sm gap-4'
              onSubmit={(event) => {
                event.preventDefault()
                save.mutate({ rate: siteRate })
              }}
            >
              <div className='flex items-center gap-3'>
                <Switch
                  id='subsite-referral-enabled'
                  checked={enabled}
                  onCheckedChange={setEnabled}
                  disabled={locked}
                />
                <Label htmlFor='subsite-referral-enabled'>
                  {t('Enable referral rebates')}
                </Label>
              </div>
              <div className='grid gap-2'>
                <Label htmlFor='subsite-referral-rate'>
                  {t('Subsite rebate rate (%)')}
                </Label>
                <Input
                  id='subsite-referral-rate'
                  type='number'
                  min='0'
                  max={settings.max_rate_bps / 100}
                  step='0.01'
                  value={siteRate}
                  placeholder={String(baseRate / 100)}
                  disabled={locked}
                  aria-describedby='subsite-referral-rate-help'
                  onChange={(event) => setSiteRate(event.currentTarget.value)}
                />
                <p
                  id='subsite-referral-rate-help'
                  className='text-muted-foreground text-xs'
                >
                  {t(
                    'Leave blank to inherit the main site rebate rate of {{rate}}%.',
                    {
                      rate: formatNumber(baseRate / 100, locale),
                    }
                  )}
                </p>
              </div>
              <ReferralFunding
                rate={previewSiteRate}
                baseRate={baseRate}
                maxRate={settings.max_rate_bps}
              />
              {(settings.available_commission_units != null ||
                settings.owner_available_quota != null) && (
                <dl className='grid grid-cols-2 gap-3 text-sm'>
                  {settings.available_commission_units != null && (
                    <div>
                      <dt className='text-muted-foreground'>
                        {t('Available commission')}
                      </dt>
                      <dd className='font-medium tabular-nums'>
                        {formatBillingCurrencyFromUSD(
                          settings.available_commission_units / 1_000_000,
                          { locale, digitsLarge: 6, digitsSmall: 6 }
                        )}
                      </dd>
                    </div>
                  )}
                  {settings.owner_available_quota != null && (
                    <div>
                      <dt className='text-muted-foreground'>
                        {t('Platform balance')}
                      </dt>
                      <dd className='font-medium tabular-nums'>
                        {formatQuotaWithCurrency(
                          settings.owner_available_quota,
                          {
                            locale,
                            abbreviate: false,
                          }
                        )}
                      </dd>
                    </div>
                  )}
                </dl>
              )}
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Your share comes from available commission first, then from your main site balance. If these funds cannot cover your full share or you have outstanding refund debt, the rebate falls back to the platform share.'
                )}
              </p>
              {!readOnly && (
                <Button
                  type='submit'
                  disabled={locked}
                  className='justify-self-start'
                >
                  {t('Save changes')}
                </Button>
              )}
            </form>
          )}
        </CardContent>
      </Card>
      {settings.authorized && (
        <Card>
          <CardHeader>
            <CardTitle>{t('Individual rebate rates')}</CardTitle>
          </CardHeader>
          <CardContent className='grid gap-4'>
            <form
              className='flex max-w-sm gap-2'
              onSubmit={(event) => {
                event.preventDefault()
                setUsername(search.trim())
                setPagination((current) => ({ ...current, pageIndex: 0 }))
              }}
            >
              <Input
                value={search}
                onChange={(event) => setSearch(event.currentTarget.value)}
                maxLength={128}
                placeholder={t('Username')}
                aria-label={t('Username')}
              />
              <Button type='submit' variant='outline'>
                {t('Search')}
              </Button>
            </form>
            {members.isPending && <LoadingState />}
            {members.isError && (
              <ErrorState onRetry={() => void members.refetch()} />
            )}
            {members.isSuccess && (
              <SubsiteTable
                page={members.data}
                pagination={pagination}
                onPaginationChange={setPagination}
                busy={members.isFetching}
                columns={[
                  {
                    id: 'username',
                    header: t('Username'),
                    cell: (row) => row.username,
                  },
                  {
                    id: 'rate',
                    header: t('Rebate rate'),
                    cell: (row) =>
                      row.rate_bps == null
                        ? t('Use default')
                        : `${formatNumber(row.rate_bps / 100, locale)}%`,
                  },
                  {
                    id: 'effective',
                    header: t('Effective rebate rate'),
                    cell: (row) => {
                      const rate = settings.enabled
                        ? Math.min(
                            row.rate_bps ?? defaultRate,
                            settings.max_rate_bps
                          )
                        : 0
                      return `${formatNumber(rate / 100, locale)}%`
                    },
                  },
                  {
                    id: 'actions',
                    header: t('Actions'),
                    cell: (row) => (
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={locked || members.isPlaceholderData}
                        onClick={() => {
                          setMember(row)
                          setMemberRate(
                            row.rate_bps == null
                              ? ''
                              : String(
                                  Math.min(
                                    row.rate_bps,
                                    settings.max_rate_bps
                                  ) / 100
                                )
                          )
                        }}
                      >
                        {t('Edit')}
                      </Button>
                    ),
                  },
                ]}
              />
            )}
          </CardContent>
        </Card>
      )}
      <Dialog
        open={member !== null}
        onOpenChange={(open) => {
          if (!open && !save.isPending) setMember(null)
        }}
        title={t('Individual rebate rates')}
      >
        {member && (
          <form
            className='grid gap-4'
            onSubmit={(event) => {
              event.preventDefault()
              save.mutate({ rate: memberRate, userId: member.id })
            }}
          >
            <p className='font-medium'>{member.username}</p>
            <div className='grid gap-2'>
              <Label htmlFor='subsite-referral-member-rate'>
                {t('Rebate rate (%)')}
              </Label>
              <Input
                id='subsite-referral-member-rate'
                type='number'
                step='0.01'
                min='0'
                max={settings.max_rate_bps / 100}
                value={memberRate}
                disabled={locked}
                aria-describedby='subsite-referral-member-rate-help'
                onChange={(event) => setMemberRate(event.currentTarget.value)}
              />
              <p
                id='subsite-referral-member-rate-help'
                className='text-muted-foreground text-xs'
              >
                {t('Leave blank to use the subsite rate.')}
              </p>
            </div>
            <ReferralFunding
              rate={previewMemberRate}
              baseRate={baseRate}
              maxRate={settings.max_rate_bps}
            />
            <Button
              type='submit'
              disabled={locked}
              className='justify-self-end'
            >
              {t('Save changes')}
            </Button>
          </form>
        )}
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}

function ReferralFunding(props: {
  rate: number
  baseRate: number
  maxRate: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  if (
    !Number.isFinite(props.rate) ||
    props.rate < 0 ||
    props.rate > props.maxRate
  ) {
    return null
  }
  const platformShare = Math.min(props.rate, props.baseRate)
  const ownerShare = props.rate - platformShare

  return (
    <div className='bg-muted/50 rounded-lg px-3 py-2 text-sm' role='status'>
      {t('Platform share {{platform}}% · Your share {{owner}}%', {
        platform: formatNumber(platformShare / 100, locale),
        owner: formatNumber(ownerShare / 100, locale),
      })}
    </div>
  )
}
