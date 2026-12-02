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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { useAuthStore } from '@/stores/auth-store'

import { subsiteKeys, subsites } from '../api'
import { useSubsiteVerification } from '../lib/use-subsite-verification'

export function SubsiteTakeoverCard({
  userId,
  onAccepted,
}: {
  userId: number
  onAccepted: () => void
}) {
  const { t, i18n } = useTranslation()
  const client = useQueryClient()
  const verification = useSubsiteVerification()
  const [confirm, setConfirm] = useState(false)
  const queryKey = subsiteKeys.takeover(userId)
  const query = useQuery({
    queryKey,
    queryFn: ({ signal }) => subsites.takeover(signal),
  })
  const accept = useMutation({
    mutationFn: async () => {
      const proof = await verification.authorize(0, 'takeover_accept', {})
      return proof ? await subsites.acceptTakeover(proof) : null
    },
    onSuccess: (result) => {
      if (!result) return
      client.setQueryData(queryKey, result)
      const auth = useAuthStore.getState().auth
      if (
        result.accepted_at > 0 &&
        auth.user?.id === userId &&
        auth.user.subsite_after_sales_only
      ) {
        auth.setUser({ ...auth.user, subsite_after_sales_only: false })
      }
      setConfirm(false)
      onAccepted()
      toast.success(t('Platform takeover confirmed'))
    },
    onSettled: () => void client.invalidateQueries({ queryKey }),
  })
  if (query.isError) return <ErrorState onRetry={() => void query.refetch()} />
  const data = query.data
  if (!data?.allowed && !data?.accepted_at && !data?.disputed) return null
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Platform takeover')}</CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        {data.accepted_at > 0 ? (
          <p className='text-muted-foreground text-sm'>
            {t('Platform takeover confirmed')}
          </p>
        ) : (
          <>
            <p className='text-muted-foreground text-sm'>
              {t(
                'Continue using the service on the platform. New API usage follows platform prices.'
              )}
            </p>
            <dl className='grid grid-cols-2 gap-3'>
              <div>
                <dt className='text-muted-foreground text-sm'>
                  {t('Available paid balance')}
                </dt>
                <dd className='font-medium tabular-nums'>
                  {formatQuotaWithCurrency(data.available, { locale })}
                </dd>
              </div>
              <div>
                <dt className='text-muted-foreground text-sm'>
                  {t('Held paid balance')}
                </dt>
                <dd className='font-medium tabular-nums'>
                  {formatQuotaWithCurrency(data.held, { locale })}
                </dd>
              </div>
            </dl>
            {data.disputed !== undefined && data.disputed > 0 && (
              <p className='text-muted-foreground text-sm'>
                {t('Frozen by payment disputes')}{' '}
                {formatQuotaWithCurrency(data.disputed, { locale })}
              </p>
            )}
            {data.allowed && (
              <div>
                <Button
                  disabled={accept.isPending || query.isFetching}
                  onClick={() => setConfirm(true)}
                >
                  {t('Confirm platform takeover')}
                </Button>
              </div>
            )}
          </>
        )}
      </CardContent>
      <ConfirmDialog
        open={confirm && !verification.isActive}
        title={t('Confirm platform takeover')}
        desc={t(
          'Transfer eligible paid balance and use platform pricing for new requests. Existing refunds and held funds follow the original orders.'
        )}
        isLoading={accept.isPending}
        onOpenChange={(open) => {
          if (!accept.isPending) setConfirm(open)
        }}
        handleConfirm={() => accept.mutate()}
      />
      <SecureVerificationDialog {...verification.dialogProps} />
    </Card>
  )
}
