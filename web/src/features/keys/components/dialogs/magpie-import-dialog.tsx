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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { useApiKeyEndpoints } from '../../hooks/use-api-key-endpoints'
import { ApiEndpointSelect } from '../api-endpoint-select'

function isMagpieLocalHost(hostname: string): boolean {
  if (hostname === 'localhost' || hostname.endsWith('.local')) return true
  if (hostname === '[::1]' || /^\[f[cd][0-9a-f]{2}:/.test(hostname)) return true

  const mappedIPv4 =
    /^\[::ffff:([0-9a-f]{1,4}):[0-9a-f]{1,4}\]$/.exec(hostname)
  if (!mappedIPv4 && !/^\d+(?:\.\d+){3}$/.test(hostname)) return false
  const ipv4Prefix = mappedIPv4 ? Number.parseInt(mappedIPv4[1], 16) : null
  const [first, second] =
    ipv4Prefix === null
      ? hostname.split('.').map(Number)
      : [ipv4Prefix >>> 8, ipv4Prefix & 255]
  return (
    first === 10 ||
    first === 127 ||
    (first === 172 && second >= 16 && second <= 31) ||
    (first === 192 && second === 168)
  )
}

function getMagpieBaseURL(address: string): string | null {
  let url: URL
  try {
    url = new URL(address)
  } catch {
    return null
  }
  if (url.username || url.password || url.search || url.hash) {
    return null
  }
  if (
    url.protocol !== 'https:' &&
    !(url.protocol === 'http:' && isMagpieLocalHost(url.hostname))
  ) {
    return null
  }

  // 保留反代路径，按各协议补回所需的版本前缀。
  const path = url.pathname.replace(/\/+$/, '').replace(/\/v1(?:beta)?$/, '')
  return url.origin + path
}

export function MagpieImportDialog(props: {
  tokenKey: string
  tokenId: number
  tokenName: string
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const { endpoints, loading } = useApiKeyEndpoints()
  const [name, setName] = useState(
    () => props.tokenName.trim() || window.location.hostname
  )
  const [selectedUrl, setSelectedUrl] = useState('')
  const selected =
    endpoints.find((endpoint) => endpoint.url === selectedUrl) ?? endpoints[0]
  const baseURL = selected ? getMagpieBaseURL(selected.url) : null
  const key = props.tokenKey.trim()
  const providerName = name.trim()
  const canImport = !loading && !!baseURL && !!key && !!providerName

  const handleImport = () => {
    if (!canImport || !baseURL) return

    const params = new URLSearchParams({
      name: providerName,
      id: `new-api-${window.location.host}-${props.tokenId}`,
      key: key.startsWith('sk-') ? key : `sk-${key}`,
      chat: `${baseURL}/v1`,
      responses: `${baseURL}/v1`,
      anthropic: baseURL,
      gemini: `${baseURL}/v1beta`,
    })
    window.open(`magpie://import?${params.toString()}`, '_self')
    props.onOpenChange(false)
  }

  return (
    <Dialog
      open
      onOpenChange={props.onOpenChange}
      title={t('Import to Magpie')}
      contentClassName='sm:max-w-md'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={handleImport} disabled={!canImport}>
            {t('Open Magpie')}
          </Button>
        </>
      }
    >
      <ApiEndpointSelect
        id='magpie-import-endpoint'
        endpoints={endpoints}
        value={selected?.url ?? ''}
        onValueChange={setSelectedUrl}
        disabled={loading}
      />
      {!loading && selected && !baseURL && (
        <p className='text-destructive text-sm' role='alert'>
          {t(
            'Use an HTTPS API node or a local HTTP node without credentials, query parameters, or fragments.'
          )}
        </p>
      )}
      <div className='space-y-2'>
        <Label htmlFor='magpie-provider-name'>{t('Provider Name')}</Label>
        <Input
          id='magpie-provider-name'
          value={name}
          onChange={(event) => setName(event.currentTarget.value)}
        />
      </div>
    </Dialog>
  )
}
