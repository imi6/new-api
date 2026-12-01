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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import {
  subsiteKeys,
  subsites,
  type SubsiteSecurity,
  type SubsiteSecurityMode,
} from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { TextField } from './text-field'

const modes = ['inherit', 'off', 'custom'] as const
const schema = z.object({
  turnstile_mode: z.enum(modes),
  turnstile_site_key: z.string().trim().max(128),
  turnstile_secret: z.string().max(1024),
  captcha_provider: z.enum(['turnstile', 'tencent', 'aliyun']),
  captcha_prefix: z.string().trim().max(128),
  captcha_cloud_id: z.string().trim().max(128),
  captcha_cloud_key: z.string().max(1024),
  mail_mode: z.enum(modes),
  mail_host: z.string().trim().max(253),
  mail_port: z.number().int().min(0).max(65535),
  mail_address: z.string().trim().max(254),
  mail_account: z.string().trim().max(254),
  mail_password: z.string().max(1024),
  github_mode: z.enum(modes),
  github_client_id: z.string().trim().max(128),
  github_client_secret: z.string().max(1024),
  google_mode: z.enum(modes),
  google_client_id: z.string().trim().max(128),
  google_client_secret: z.string().max(1024),
  oidc_mode: z.enum(modes),
  oidc_client_id: z.string().trim().max(128),
  oidc_client_secret: z.string().max(1024),
  linuxdo_mode: z.enum(modes),
  linuxdo_client_id: z.string().trim().max(128),
  linuxdo_client_secret: z.string().max(1024),
  wechat_mode: z.enum(modes),
  wechat_client_id: z.string().trim().max(128),
  wechat_client_secret: z.string().max(1024),
  dingtalk_mode: z.enum(modes),
  dingtalk_client_id: z.string().trim().max(128),
  dingtalk_client_secret: z.string().max(1024),
})

const oauthFields = {
  github_mode: [
    'github_client_id',
    'github_client_secret',
    'github_client_secret_configured',
  ],
  google_mode: [
    'google_client_id',
    'google_client_secret',
    'google_client_secret_configured',
  ],
  oidc_mode: [
    'oidc_client_id',
    'oidc_client_secret',
    'oidc_client_secret_configured',
  ],
  linuxdo_mode: [
    'linuxdo_client_id',
    'linuxdo_client_secret',
    'linuxdo_client_secret_configured',
  ],
  wechat_mode: [
    'wechat_client_id',
    'wechat_client_secret',
    'wechat_client_secret_configured',
  ],
  dingtalk_mode: [
    'dingtalk_client_id',
    'dingtalk_client_secret',
    'dingtalk_client_secret_configured',
  ],
} as const

export function SubsiteSecurityPanel({
  siteId,
  readOnly,
}: {
  siteId: number
  readOnly: boolean
}) {
  const security = useQuery({
    queryKey: subsiteKeys.security(siteId),
    queryFn: ({ signal }) => subsites.ownerSecurity(siteId, signal),
  })
  if (security.isPending) return <LoadingState />
  if (security.isError) {
    return <ErrorState onRetry={() => void security.refetch()} />
  }
  return (
    <SubsiteSecurityForm
      siteId={siteId}
      readOnly={readOnly}
      config={security.data}
    />
  )
}

function SubsiteSecurityForm({
  siteId,
  readOnly,
  config,
}: {
  siteId: number
  readOnly: boolean
  config: SubsiteSecurity
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const labels = {
    inherit: t('Inherit platform settings'),
    off: t('Disabled'),
    custom: t('Custom'),
  }
  const form = useForm({
    resolver: zodResolver(schema),
    values: {
      turnstile_mode: config.turnstile_mode,
      turnstile_site_key: config.turnstile_site_key,
      turnstile_secret: '',
      captcha_provider: config.captcha_provider ?? 'turnstile',
      captcha_prefix: config.captcha_prefix ?? '',
      captcha_cloud_id: config.captcha_cloud_id ?? '',
      captcha_cloud_key: '',
      mail_mode: config.mail_mode,
      mail_host: config.mail_host,
      mail_port: config.mail_port || 587,
      mail_address: config.mail_address,
      mail_account: config.mail_account,
      mail_password: '',
      github_mode: config.github_mode ?? 'off',
      github_client_id: config.github_client_id ?? '',
      github_client_secret: '',
      google_mode: config.google_mode ?? 'off',
      google_client_id: config.google_client_id ?? '',
      google_client_secret: '',
      oidc_mode: config.oidc_mode ?? 'off',
      oidc_client_id: config.oidc_client_id ?? '',
      oidc_client_secret: '',
      linuxdo_mode: config.linuxdo_mode ?? 'off',
      linuxdo_client_id: config.linuxdo_client_id ?? '',
      linuxdo_client_secret: '',
      wechat_mode: config.wechat_mode ?? 'off',
      wechat_client_id: config.wechat_client_id ?? '',
      wechat_client_secret: '',
      dingtalk_mode: config.dingtalk_mode ?? 'off',
      dingtalk_client_id: config.dingtalk_client_id ?? '',
      dingtalk_client_secret: '',
    },
  })
  const save = useMutation({
    mutationFn: async () => {
      const result = schema.parse(form.getValues())
      const proof = await verification.authorize(
        siteId,
        'security_update',
        result
      )
      if (!proof) return false
      await subsites.saveSecurity(siteId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      form.reset()
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  const test = useMutation({
    mutationFn: async () => {
      const proof = await verification.authorize(siteId, 'mail_test', {})
      if (!proof) return false
      await subsites.testMail(siteId, proof)
      return true
    },
    onSuccess: (sent) => {
      if (sent) toast.success(t('Test email sent'))
    },
  })
  const disabled = readOnly || save.isPending || test.isPending
  const captchaProvider = form.watch('captcha_provider')
  const sameCaptchaProvider =
    captchaProvider === (config.captcha_provider ?? 'turnstile')
  const captchaProviders = [
    { value: 'turnstile', label: t('Turnstile') },
    { value: 'tencent', label: t('Tencent Cloud CAPTCHA') },
    { value: 'aliyun', label: t('Alibaba Cloud CAPTCHA') },
  ] as const
  const captchaPublicIDLabel = {
    turnstile: t('Site Key'),
    tencent: t('App ID'),
    aliyun: t('Scene ID'),
  }[captchaProvider]
  const oauthOptions = (
    provider: string,
    current: SubsiteSecurityMode,
    custom = true
  ) =>
    modes.filter(
      (mode) =>
        mode === 'off' ||
        mode === current ||
        (mode === 'inherit' && config.oauth_inherit_available?.[provider]) ||
        (mode === 'custom' && custom)
    )

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Subsite security')}</CardTitle>
      </CardHeader>
      <CardContent>
        <p className='text-muted-foreground mb-4 text-sm'>
          {t(
            'Check that users have another sign-in method before disabling a provider.'
          )}
        </p>
        <Form {...form}>
          <form onSubmit={form.handleSubmit(() => save.mutate())}>
            <fieldset className='grid gap-4' disabled={disabled}>
              {(
                [
                  {
                    name: 'turnstile_mode',
                    label: t('Human verification'),
                    options: modes,
                  },
                  { name: 'mail_mode', label: t('SMTP'), options: modes },
                  ...(config.github_mode !== undefined
                    ? [
                        {
                          name: 'github_mode' as const,
                          label: t('GitHub OAuth'),
                          options: oauthOptions('github', config.github_mode),
                        },
                      ]
                    : []),
                  ...(config.google_mode !== undefined
                    ? [
                        {
                          name: 'google_mode' as const,
                          label: t('Google OAuth'),
                          options: oauthOptions('google', config.google_mode),
                        },
                      ]
                    : []),
                  ...(config.linuxdo_mode !== undefined
                    ? [
                        {
                          name: 'linuxdo_mode' as const,
                          label: t('LinuxDO'),
                          options: oauthOptions('linuxdo', config.linuxdo_mode),
                        },
                      ]
                    : []),
                  ...(config.wechat_mode !== undefined
                    ? [
                        {
                          name: 'wechat_mode' as const,
                          label: t('WeChat'),
                          options: oauthOptions('wechat', config.wechat_mode),
                        },
                      ]
                    : []),
                  ...(config.dingtalk_mode !== undefined
                    ? [
                        {
                          name: 'dingtalk_mode' as const,
                          label: t('DingTalk'),
                          options: oauthOptions(
                            'dingtalk',
                            config.dingtalk_mode
                          ),
                        },
                      ]
                    : []),
                  ...(config.oidc_mode !== undefined &&
                  (config.oidc_available || config.oidc_mode !== 'off')
                    ? [
                        {
                          name: 'oidc_mode' as const,
                          label: t('OIDC'),
                          options: oauthOptions(
                            'oidc',
                            config.oidc_mode,
                            config.oidc_available
                          ),
                        },
                      ]
                    : []),
                ] as const
              ).map(({ name, label, options }) => (
                <div className='grid gap-3 rounded-lg border p-4' key={name}>
                  <FormField
                    control={form.control}
                    name={name}
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{label}</FormLabel>
                        <Select
                          value={field.value}
                          onValueChange={field.onChange}
                          disabled={disabled}
                          items={options.map((value) => ({
                            value,
                            label: labels[value],
                          }))}
                        >
                          <FormControl>
                            <SelectTrigger>
                              <SelectValue />
                            </SelectTrigger>
                          </FormControl>
                          <SelectContent>
                            {options.map((value) => (
                              <SelectItem key={value} value={value}>
                                {labels[value]}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      </FormItem>
                    )}
                  />
                  {name === 'turnstile_mode' &&
                    form.watch(name) === 'custom' && (
                      <div className='grid gap-3 sm:grid-cols-2'>
                        <FormField
                          control={form.control}
                          name='captcha_provider'
                          render={({ field }) => (
                            <FormItem className='sm:col-span-2'>
                              <FormLabel>{t('Provider')}</FormLabel>
                              <Select
                                value={field.value}
                                onValueChange={field.onChange}
                                disabled={disabled}
                                items={captchaProviders}
                              >
                                <FormControl>
                                  <SelectTrigger>
                                    <SelectValue />
                                  </SelectTrigger>
                                </FormControl>
                                <SelectContent>
                                  {captchaProviders.map(({ value, label }) => (
                                    <SelectItem key={value} value={value}>
                                      {label}
                                    </SelectItem>
                                  ))}
                                </SelectContent>
                              </Select>
                            </FormItem>
                          )}
                        />
                        <TextField
                          control={form.control}
                          name='turnstile_site_key'
                          label={captchaPublicIDLabel}
                          required
                        />
                        {captchaProvider !== 'aliyun' && (
                          <TextField
                            control={form.control}
                            name='turnstile_secret'
                            label={
                              captchaProvider === 'tencent'
                                ? t('App Secret')
                                : t('Secret Key')
                            }
                            type='password'
                            placeholder={
                              sameCaptchaProvider &&
                              config.turnstile_secret_configured
                                ? t('Configured')
                                : undefined
                            }
                            required={
                              !sameCaptchaProvider ||
                              !config.turnstile_secret_configured
                            }
                          />
                        )}
                        {captchaProvider === 'aliyun' && (
                          <TextField
                            control={form.control}
                            name='captcha_prefix'
                            label={t('CAPTCHA prefix')}
                            required
                          />
                        )}
                        {captchaProvider !== 'turnstile' && (
                          <>
                            <TextField
                              control={form.control}
                              name='captcha_cloud_id'
                              label={
                                captchaProvider === 'tencent'
                                  ? t('SecretId')
                                  : t('AccessKey ID')
                              }
                              required
                            />
                            <TextField
                              control={form.control}
                              name='captcha_cloud_key'
                              label={
                                captchaProvider === 'tencent'
                                  ? t('SecretKey')
                                  : t('AccessKey Secret')
                              }
                              type='password'
                              placeholder={
                                sameCaptchaProvider &&
                                config.captcha_cloud_key_configured
                                  ? t('Configured')
                                  : undefined
                              }
                              required={
                                !sameCaptchaProvider ||
                                !config.captcha_cloud_key_configured
                              }
                            />
                          </>
                        )}
                      </div>
                    )}
                  {name === 'mail_mode' && form.watch(name) === 'custom' && (
                    <div className='grid gap-3 sm:grid-cols-2'>
                      <TextField
                        control={form.control}
                        name='mail_host'
                        label={t('SMTP Server')}
                        required
                      />
                      <TextField
                        control={form.control}
                        name='mail_port'
                        label={t('SMTP Port')}
                        type='number'
                        required
                      />
                      <TextField
                        control={form.control}
                        name='mail_address'
                        label={t('Sender Email')}
                        required
                      />
                      <TextField
                        control={form.control}
                        name='mail_account'
                        label={t('SMTP Account')}
                        required
                      />
                      <TextField
                        control={form.control}
                        name='mail_password'
                        label={t('SMTP Password')}
                        type='password'
                        placeholder={
                          config.mail_password_configured
                            ? t('Configured')
                            : undefined
                        }
                        required={!config.mail_password_configured}
                      />
                    </div>
                  )}
                  {name !== 'turnstile_mode' &&
                    name !== 'mail_mode' &&
                    form.watch(name) === 'custom' && (
                      <div className='grid gap-3 sm:grid-cols-2'>
                        <TextField
                          control={form.control}
                          name={oauthFields[name][0]}
                          label={t('Client ID')}
                          required
                        />
                        <TextField
                          control={form.control}
                          name={oauthFields[name][1]}
                          label={t('Client Secret')}
                          type='password'
                          placeholder={
                            config[oauthFields[name][2]]
                              ? t('Configured')
                              : undefined
                          }
                          required={!config[oauthFields[name][2]]}
                        />
                      </div>
                    )}
                </div>
              ))}
              <div className='flex flex-wrap gap-2'>
                <Button type='submit' disabled={!form.formState.isDirty}>
                  {t('Save changes')}
                </Button>
                {config.mail_mode !== 'off' && (
                  <Button
                    type='button'
                    variant='outline'
                    disabled={form.formState.isDirty}
                    onClick={() => test.mutate()}
                  >
                    {t('Send test email')}
                  </Button>
                )}
              </div>
            </fieldset>
          </form>
        </Form>
      </CardContent>
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}

export function ResetSubsiteSecurity({ siteId }: { siteId: number }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const [open, setOpen] = useState(false)
  const reset = useMutation({
    mutationFn: async () => {
      const proof = await verification.authorize(siteId, 'security_reset', {})
      if (!proof) return false
      await subsites.resetSecurity(siteId, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      setOpen(false)
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      toast.success(t('Saved successfully'))
    },
  })
  return (
    <>
      <Button
        size='sm'
        variant='outline'
        disabled={reset.isPending}
        onClick={() => setOpen(true)}
      >
        {t('Reset subsite security')}
      </Button>
      <ConfirmDialog
        open={open && !verification.isActive}
        onOpenChange={(next) => {
          if (!reset.isPending) setOpen(next)
        }}
        title={t('Reset subsite security')}
        desc={t('Reset this subsite’s login and email settings?')}
        destructive
        isLoading={reset.isPending}
        handleConfirm={() => reset.mutate()}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
