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
import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Turnstile } from '@/components/turnstile'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'

type CaptchaProps = {
  siteKey: string
  onVerify: (token: string) => void
  onExpire?: () => void
}

type CaptchaInstance = {
  show?: () => void
  destroy?: () => void
}

declare global {
  interface Window {
    TencentCaptcha?: new (
      appId: string,
      callback: (result: {
        ret: number
        ticket?: string
        randstr?: string
      }) => void
    ) => CaptchaInstance
    AliyunCaptchaConfig?: { region: string; prefix: string }
    initAliyunCaptcha?: (options: {
      SceneId: string
      prefix: string
      mode: 'popup'
      element: string
      button: string
      captchaVerifyCallback: (proof: string) => { captchaResult: boolean }
      onBizResultCallback: () => void
      getInstance: (instance: CaptchaInstance) => void
    }) => void
  }
}

const captchaScripts = {
  tencent: 'https://turing.captcha.qcloud.com/TJCaptcha.js',
  aliyun:
    'https://o.alicdn.com/captcha-frontend/aliyunCaptcha/AliyunCaptcha.js',
} as const

type CloudProvider = keyof typeof captchaScripts
const pendingScripts = new Map<CloudProvider, Promise<void>>()

function loadCaptchaScript(provider: CloudProvider): Promise<void> {
  const cached = pendingScripts.get(provider)
  if (cached) return cached
  const request = new Promise<void>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = captchaScripts[provider]
    script.referrerPolicy = 'no-referrer'
    script.async = true
    script.addEventListener('load', () => resolve(), { once: true })
    script.addEventListener(
      'error',
      () => {
        script.remove()
        reject(new Error('Captcha script failed to load'))
      },
      { once: true }
    )
    document.head.appendChild(script)
  }).catch((error: unknown) => {
    pendingScripts.delete(provider)
    throw error
  })
  pendingScripts.set(provider, request)
  return request
}

export function AuthCaptcha(props: CaptchaProps) {
  const { status } = useStatus()
  const provider = status?.captcha_provider
  if (provider !== 'tencent' && provider !== 'aliyun') {
    return <Turnstile {...props} />
  }
  return (
    <CloudCaptcha
      {...props}
      provider={provider}
      prefix={status?.captcha_prefix ?? ''}
    />
  )
}

function CloudCaptcha(
  props: CaptchaProps & { provider: CloudProvider; prefix: string }
) {
  const { t } = useTranslation()
  const id = useId().replaceAll(/[^a-zA-Z0-9_-]/g, '')
  const container = `cloud-captcha-${id}`
  const button = `${container}-button`
  const [attempt, setAttempt] = useState(0)
  const [phase, setPhase] = useState<
    'loading' | 'ready' | 'verified' | 'error'
  >('loading')
  const callbacks = useRef({
    onVerify: props.onVerify,
    onExpire: props.onExpire,
  })
  const instance = useRef<CaptchaInstance | undefined>(undefined)

  useEffect(() => {
    callbacks.current = { onVerify: props.onVerify, onExpire: props.onExpire }
  }, [props.onVerify, props.onExpire])

  useEffect(() => {
    let active = true
    const verify = (proof: string) => {
      if (!active || !proof) return
      callbacks.current.onVerify(proof)
      setPhase('verified')
    }
    if (props.provider === 'aliyun') {
      window.AliyunCaptchaConfig = { region: 'cn', prefix: props.prefix }
    }
    void loadCaptchaScript(props.provider)
      .then(() => {
        if (!active) return
        if (props.provider === 'tencent' && window.TencentCaptcha) {
          instance.current = new window.TencentCaptcha(
            props.siteKey,
            (result) => {
              if (result.ret === 0 && result.ticket && result.randstr) {
                verify(
                  JSON.stringify({
                    ticket: result.ticket,
                    randstr: result.randstr,
                  })
                )
              }
            }
          )
          setPhase('ready')
        } else if (props.provider === 'aliyun' && window.initAliyunCaptcha) {
          window.initAliyunCaptcha({
            SceneId: props.siteKey,
            prefix: props.prefix,
            mode: 'popup',
            element: `#${container}`,
            button: `#${button}`,
            captchaVerifyCallback: (proof) => {
              verify(proof)
              return { captchaResult: true }
            },
            onBizResultCallback: () => undefined,
            getInstance: (captcha) => {
              if (!active) {
                captcha.destroy?.()
                return
              }
              instance.current = captcha
              setPhase('ready')
            },
          })
        } else {
          setPhase('error')
        }
      })
      .catch(() => {
        if (active) setPhase('error')
      })
    return () => {
      active = false
      instance.current?.destroy?.()
      instance.current = undefined
    }
  }, [attempt, button, container, props.prefix, props.provider, props.siteKey])

  return (
    <div id={container}>
      <Button
        id={button}
        type='button'
        variant='outline'
        disabled={phase === 'loading' || phase === 'verified'}
        onClick={() => {
          if (phase === 'error') {
            setPhase('loading')
            setAttempt((current) => current + 1)
          } else if (props.provider === 'tencent') {
            instance.current?.show?.()
          }
        }}
      >
        {phase === 'verified' ? t('Verified') : t('Human verification')}
      </Button>
    </div>
  )
}
