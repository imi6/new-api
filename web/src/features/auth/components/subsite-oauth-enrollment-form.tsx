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
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useCountdown } from '@/hooks/use-countdown'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'

import { AuthLayout } from '../auth-layout'
import { useTurnstile } from '../hooks/use-turnstile'
import type { LoginResult } from '../secure-verification/types'
import type { LoginResponse } from '../types'
import { AuthCaptcha } from './auth-captcha'

export interface SubsiteOAuthEnrollment {
  require_verified_email: true
  flow_token: string
  expires_at: number
}

interface Props {
  enrollment: SubsiteOAuthEnrollment
  onLogin: (result: LoginResult) => Promise<void>
}

export function SubsiteOAuthEnrollmentForm(props: Props) {
  const { t } = useTranslation()
  const humanCheck = useTurnstile()
  const countdown = useCountdown({ initialSeconds: 30 })
  const [email, setEmail] = useState('')
  const [sentEmail, setSentEmail] = useState('')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [widgetKey, setWidgetKey] = useState(0)
  const confirmedEmail = sentEmail !== '' && sentEmail === email.trim()

  const request = async (complete: boolean) => {
    if (!complete && !humanCheck.validateTurnstile()) return
    setBusy(true)
    try {
      const { data } = await api.post<LoginResponse>(
        `/api/oauth/subsite/enrollment/${complete ? 'complete' : 'email'}`,
        {
          flow_token: props.enrollment.flow_token,
          email: email.trim(),
          ...(complete
            ? { verification_code: code.trim() }
            : { turnstile: humanCheck.turnstileToken }),
        },
        {
          skipBusinessError: true,
          skipAuthRefresh: true,
          skipErrorHandler: true,
        }
      )
      if (!data.success) {
        handleServerError(data)
        return
      }
      if (!complete) {
        setSentEmail(email.trim())
        countdown.start()
        toast.success(t('Verification code sent! Please check your email.'))
      } else if (data.data) {
        await props.onLogin(data.data)
      }
    } catch (error: unknown) {
      handleServerError(error)
    } finally {
      if (!complete) {
        humanCheck.setTurnstileToken('')
        setWidgetKey((key) => key + 1)
      }
      setBusy(false)
    }
  }

  return (
    <AuthLayout>
      <h2 className='text-2xl font-semibold'>{t('Bind Email')}</h2>
      <form
        className='mt-4 space-y-4'
        onSubmit={(event) => {
          event.preventDefault()
          if (!busy && confirmedEmail && code.trim().length === 6) {
            void request(true)
          }
        }}
      >
        <div className='space-y-2'>
          <Label htmlFor='oauth-enrollment-email'>{t('Email')}</Label>
          <Input
            id='oauth-enrollment-email'
            type='email'
            autoComplete='email'
            maxLength={254}
            required
            disabled={busy}
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='oauth-enrollment-code'>
            {t('Verification code')}
          </Label>
          <div className='flex gap-2'>
            <Input
              id='oauth-enrollment-code'
              autoComplete='one-time-code'
              required
              maxLength={6}
              value={code}
              disabled={busy}
              onChange={(event) => setCode(event.target.value)}
            />
            <Button
              type='button'
              variant='outline'
              disabled={busy || !email.trim() || countdown.isActive}
              onClick={() => void request(false)}
            >
              {countdown.isActive
                ? t('Resend ({{seconds}}s)', { seconds: countdown.secondsLeft })
                : t('Send code')}
            </Button>
          </div>
        </div>
        {humanCheck.isTurnstileEnabled && (
          <AuthCaptcha
            key={widgetKey}
            siteKey={humanCheck.turnstileSiteKey}
            onVerify={humanCheck.setTurnstileToken}
          />
        )}
        <Button
          className='w-full'
          type='submit'
          disabled={busy || !confirmedEmail || code.trim().length !== 6}
        >
          {t('Continue')}
        </Button>
        <Link
          to='/sign-in'
          className='text-muted-foreground text-sm hover:underline'
        >
          {t('Back to login')}
        </Link>
      </form>
    </AuthLayout>
  )
}
