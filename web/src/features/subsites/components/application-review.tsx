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
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import {
  subsites,
  subsiteKeys,
  type ReviewInput,
  type SubsiteApplication,
} from '../api'
import { reviewSchema } from '../lib/schemas'
import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { SubsiteStatusBadge } from './status-badge'
import { TextField } from './text-field'

export function ApplicationReview(props: {
  application: SubsiteApplication
  onComplete: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const verification = useSubsiteVerification()
  const form = useForm({
    resolver: zodResolver(reviewSchema),
    defaultValues: { review_note: '' },
  })
  const review = useMutation({
    mutationFn: async (input: ReviewInput) => {
      const proof = await verification.authorize(
        0,
        `application_review/${props.application.id}`,
        input
      )
      if (!proof) return false
      await subsites.reviewApplication(props.application.id, proof)
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      await queryClient.invalidateQueries({ queryKey: subsiteKeys.all })
      props.onComplete()
      toast.success(t('Saved successfully'))
    },
  })

  return (
    <div className='grid gap-4'>
      <dl className='grid gap-3 sm:grid-cols-2'>
        <div>
          <dt className='text-muted-foreground text-sm'>
            {t('Subdomain prefix')}
          </dt>
          <dd className='break-all'>{props.application.slug}</dd>
        </div>
        <div>
          <dt className='text-muted-foreground text-sm'>{t('Contact')}</dt>
          <dd className='break-words'>{props.application.contact || '—'}</dd>
        </div>
        {props.application.reason && (
          <div className='sm:col-span-2'>
            <dt className='text-muted-foreground text-sm'>
              {t('Application reason')}
            </dt>
            <dd className='break-words whitespace-pre-wrap'>
              {props.application.reason}
            </dd>
          </div>
        )}
      </dl>
      <div>
        <SubsiteStatusBadge status={props.application.status} />
      </div>
      {props.application.status === 'pending' ? (
        <Form {...form}>
          <form
            className='grid gap-4'
            onSubmit={(event) => event.preventDefault()}
          >
            <TextField
              control={form.control}
              name='review_note'
              label={t('Review note')}
            />
            <div className='flex flex-wrap justify-end gap-2'>
              <Button
                type='button'
                variant='ghost'
                disabled={review.isPending}
                onClick={() =>
                  void form.handleSubmit((values) =>
                    review.mutate({ status: 'closed', ...values })
                  )()
                }
              >
                {t('Close')}
              </Button>
              <Button
                type='button'
                variant='outline'
                disabled={review.isPending}
                onClick={() =>
                  void form.handleSubmit((values) =>
                    review.mutate({ status: 'rejected', ...values })
                  )()
                }
              >
                {t('Reject')}
              </Button>
              <Button
                type='button'
                disabled={review.isPending}
                onClick={() =>
                  void form.handleSubmit((values) =>
                    review.mutate({ status: 'approved', ...values })
                  )()
                }
              >
                {t('Approve')}
              </Button>
            </div>
          </form>
        </Form>
      ) : (
        props.application.review_note && (
          <p className='text-muted-foreground text-sm break-words'>
            {props.application.review_note}
          </p>
        )
      )}
      <SecureVerificationDialog {...verification.dialogProps} />
    </div>
  )
}
