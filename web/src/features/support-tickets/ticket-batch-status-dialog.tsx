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
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'

import { updateAdminTicketStatuses, type BatchTicketStatus } from './api'

interface TicketBatchStatusDialogProps {
  ids: number[]
  status: BatchTicketStatus
  onOpenChange: (open: boolean) => void
  onUpdated: (updated: number) => void
}

export function TicketBatchStatusDialog(props: TicketBatchStatusDialogProps) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const submitting = useRef(false)
  const closing = props.status === 'closed'
  const count = props.ids.length
  const mutation = useMutation({
    mutationFn: () => updateAdminTicketStatuses(props.ids, props.status),
    onSuccess: async (result) => {
      props.onUpdated(result.updated)
      toast.success(
        t('Updated ticket status ({{count}}/{{total}} changed)', {
          count: result.updated,
          total: result.requested,
        })
      )
      await client.invalidateQueries({ queryKey: ['support-tickets'] })
    },
    onSettled: () => {
      submitting.current = false
    },
  })

  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!submitting.current) props.onOpenChange(open)
      }}
      title={
        closing
          ? t('Close {{count}} selected tickets?', { count })
          : t('Reopen {{count}} selected tickets?', { count })
      }
      desc={
        closing
          ? t('Closed tickets can be reopened by support.')
          : t('Reopened tickets will be marked as waiting for support.')
      }
      confirmText={
        closing ? t('Close selected tickets') : t('Reopen selected tickets')
      }
      isLoading={mutation.isPending}
      handleConfirm={() => {
        if (submitting.current) return
        submitting.current = true
        mutation.mutate()
      }}
    />
  )
}
