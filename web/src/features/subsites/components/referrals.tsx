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
import { InformationCircleIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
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
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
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
import { SubsiteReferralRequirementsCard } from './referral-requirements'
import { SubsiteTable } from './subsite-table'

const referralKey = (siteId: number, admin = false) =>
  ['subsites', admin ? 'admin-referrals' : 'owner-referrals', siteId] as const

export function SubsiteReferrals({
  site,
  readOnly,
  admin = false,
}: {
  site: Subsite
  readOnly: boolean
  admin?: boolean
}) {
  const settings = useQuery({
    queryKey: referralKey(site.id, admin),
    queryFn: ({ signal }) => subsites.referrals(site.id, signal, admin),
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
      settlementDays={site.settlement_days}
      settings={settings.data}
      readOnly={admin || readOnly}
      admin={admin}
    />
  )
}

function ReferralSettings({
  siteId,
  settlementDays,
  settings,
  readOnly,
  admin,
}: {
  siteId: number
  settlementDays: number
  settings: SubsiteReferralSettings
  readOnly: boolean
  admin: boolean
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
    queryKey: [...referralKey(siteId, admin), 'members', params],
    queryFn: ({ signal }) => subsites.referralMembers(siteId, params, signal, admin),
    enabled: settings.authorized,
    placeholderData: admin ? undefined : keepPreviousData,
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
      <div
        className={
          settings.authorized
            ? 'grid gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]'
            : 'grid gap-4'
        }
      >
        <Card
          className='min-w-0'
          role='region'
          aria-labelledby='subsite-referral-settings-title'
        >
          <CardHeader>
            <CardTitle id='subsite-referral-settings-title'>
              <h2>{t('Subsite referral rebate settings')}</h2>
            </CardTitle>
            <CardDescription>
              {t(
                'Set the default referral rebate rate for this subsite and override it for individual users.'
              )}
            </CardDescription>
          </CardHeader>
          <CardContent className='flex grow flex-col'>
            {!settings.authorized ? (
              <p className='text-muted-foreground text-sm'>
                {t(
                  'Referral rebates are disabled for this subsite. Contact the platform administrator to enable them.'
                )}
              </p>
            ) : (
              <form
                className='flex grow flex-col gap-4'
                onSubmit={(event) => {
                  event.preventDefault()
                  save.mutate({ rate: siteRate })
                }}
              >
                <div className='bg-muted/25 flex items-start justify-between gap-4 rounded-lg border p-3'>
                  <div className='grid min-w-0 gap-1.5'>
                    <Label htmlFor='subsite-referral-enabled'>
                      {t('Enable subsite referral rebates')}
                    </Label>
                    <p
                      id='subsite-referral-enabled-help'
                      className='text-muted-foreground text-sm'
                    >
                      {t(
                        'When enabled, the registration page shows an invitation code field and users can access the referral page. Turning this off hides both and stops new rebates.'
                      )}
                    </p>
                  </div>
                  <Switch
                    id='subsite-referral-enabled'
                    checked={enabled}
                    onCheckedChange={setEnabled}
                    disabled={locked}
                    aria-describedby='subsite-referral-enabled-help'
                  />
                </div>
                <div className='grid gap-2'>
                  <Label htmlFor='subsite-referral-rate'>
                    {t('Default subsite rebate rate (%)')}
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
                      { rate: formatNumber(baseRate / 100, locale) }
                    )}
                  </p>
                  <ReferralFunding
                    rate={previewSiteRate}
                    baseRate={baseRate}
                    maxRate={settings.max_rate_bps}
                  />
                </div>
                {!readOnly && (
                  <Button
                    type='submit'
                    disabled={locked}
                    className='mt-auto self-end'
                  >
                    {t('Save changes')}
                  </Button>
                )}
              </form>
            )}
          </CardContent>
        </Card>
        {settings.authorized && (
          <ReferralSubsidyFunds
            settings={settings}
            settlementDays={settlementDays}
          />
        )}
      </div>
      {settings.authorized && settings.requirements && (
        <SubsiteReferralRequirementsCard requirements={settings.requirements} />
      )}
      {settings.authorized && (
        <Card
          className='min-w-0'
          role='region'
          aria-labelledby='subsite-referral-overrides-title'
        >
          <CardHeader className='flex flex-wrap items-center justify-between gap-3'>
            <div className='grid gap-1'>
              <CardTitle id='subsite-referral-overrides-title'>
                <h2>{t('Individual rebate rates')}</h2>
              </CardTitle>
              <CardDescription>
                {t(
                  'Review effective rates and set or clear an individual override.'
                )}
              </CardDescription>
            </div>
            <form
              className='flex w-full max-w-sm gap-2'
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
          </CardHeader>
          <CardContent className='grid min-w-0 gap-4'>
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

function ReferralSubsidyFunds(props: {
  settings: SubsiteReferralSettings
  settlementDays: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { available_commission_units, owner_available_quota, base_rate_bps } =
    props.settings

  return (
    <Card
      className='min-w-0'
      role='region'
      aria-labelledby='subsite-referral-funds-title'
    >
      <CardHeader className='flex flex-wrap items-center justify-between gap-2'>
        <CardTitle id='subsite-referral-funds-title'>
          <h2>{t('Owner subsidy funds')}</h2>
        </CardTitle>
        <Badge variant='secondary' className='h-auto whitespace-normal'>
          {t('Commission settlement period: {{days}} days', {
            days: formatNumber(props.settlementDays, locale),
          })}
        </Badge>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {(available_commission_units != null ||
          owner_available_quota != null) && (
          <dl className='grid grid-cols-2 gap-3'>
            {available_commission_units != null && (
              <div className='bg-muted/25 min-w-0 rounded-lg border p-3'>
                <dt className='text-muted-foreground text-sm'>
                  {t('Available subsite commission')}
                </dt>
                <dd className='text-lg font-semibold break-all tabular-nums'>
                  {formatBillingCurrencyFromUSD(
                    available_commission_units / 1_000_000,
                    { locale, digitsLarge: 6, digitsSmall: 6 }
                  )}
                </dd>
              </div>
            )}
            {owner_available_quota != null && (
              <div className='bg-muted/25 min-w-0 rounded-lg border p-3'>
                <dt className='text-muted-foreground text-sm'>
                  {t("Owner's available balance")}
                </dt>
                <dd className='text-lg font-semibold break-all tabular-nums'>
                  {formatQuotaWithCurrency(owner_available_quota, {
                    locale,
                    abbreviate: false,
                  })}
                </dd>
              </div>
            )}
          </dl>
        )}
        <Alert
          role='note'
          className='border-info/30 bg-info/10 text-info gap-y-2 p-3'
        >
          <HugeiconsIcon icon={InformationCircleIcon} aria-hidden='true' />
          <AlertTitle>{t('Funding and fallback rules')}</AlertTitle>
          <AlertDescription>
            <ol className='marker:text-info grid list-decimal gap-1.5 ps-4'>
              <li>
                {t(
                  'The platform covers eligible rebates up to {{rate}}%. A 0% rate generates no rebate and keeps invitations available.',
                  { rate: formatNumber(base_rate_bps / 100, locale) }
                )}
              </li>
              <li>
                {t(
                  'The owner covers the excess from available commission first, then from available main site balance.'
                )}
              </li>
              <li>
                {t(
                  'If the owner has refund debt or cannot cover the full subsidy, the rebate falls back to the platform rate and the fallback is recorded in the audit log.'
                )}
              </li>
              <li>
                {t(
                  'Refunds return the corresponding share of the owner subsidy. Bonus credits and owner transfers do not earn referral rebates.'
                )}
              </li>
            </ol>
          </AlertDescription>
        </Alert>
      </CardContent>
    </Card>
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
    <div role='status'>
      <Badge variant='secondary' className='h-auto whitespace-normal'>
        {t('Platform share {{platform}}% · Your share {{owner}}%', {
          platform: formatNumber(platformShare / 100, locale),
          owner: formatNumber(ownerShare / 100, locale),
        })}
      </Badge>
    </div>
  )
}
