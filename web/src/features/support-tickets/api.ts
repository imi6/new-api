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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  SupportTicket,
  TicketDetail,
  TicketFilters,
  TicketMessage,
  TicketPage,
  TicketReminders,
  TicketStatus,
  TicketSubmission,
} from './types'

interface TicketResponse<T> {
  success: boolean
  data: T
  message?: string
}

export const ticketBase = (admin: boolean, siteId?: number) => {
  if (siteId !== undefined) return `/api/subsites/${siteId}/owner/tickets`
  return admin ? '/api/support/admin/tickets' : '/api/support/tickets'
}

export const ticketQueryKey = (
  userId: number,
  admin: boolean,
  siteId?: number
) =>
  siteId === undefined
    ? (['support-tickets', userId, admin] as const)
    : (['support-tickets', userId, admin, 'subsite', siteId] as const)

export async function getTicketReminders(
  signal?: AbortSignal,
  admin = true,
  siteId?: number
): Promise<TicketReminders> {
  const response = await api.get<TicketResponse<TicketReminders>>(
    `${ticketBase(admin, siteId)}/reminders`,
    { signal, disableDuplicate: true }
  )
  return requireServerSuccess(response.data).data
}

export async function markTicketRead(
  ticketId: number,
  messageId: number,
  signal?: AbortSignal,
  admin = true,
  siteId?: number
): Promise<void> {
  const response = await api.post<TicketResponse<unknown>>(
    `${ticketBase(admin, siteId)}/${ticketId}/read`,
    { message_id: messageId },
    { signal }
  )
  requireServerSuccess(response.data)
}

export interface BatchDeleteTicketsResult {
  deleted_ids: number[]
  file_cleanup_pending: boolean
}

export async function deleteAdminTickets(
  ids: number[]
): Promise<BatchDeleteTicketsResult> {
  const response = await api.post<TicketResponse<BatchDeleteTicketsResult>>(
    `${ticketBase(true)}/batch-delete`,
    { ids }
  )
  const result = requireServerSuccess(response.data).data
  if (
    !Array.isArray(result?.deleted_ids) ||
    !ids.every((id) => result.deleted_ids.includes(id))
  ) {
    throw new Error('Failed to delete tickets')
  }
  return result
}

export type BatchTicketStatus = Extract<TicketStatus, 'open' | 'closed'>

export async function updateAdminTicketStatuses(
  ids: number[],
  status: BatchTicketStatus
): Promise<{ requested: number; updated: number }> {
  const response = await api.post<
    TicketResponse<{ requested: number; updated: number }>
  >(`${ticketBase(true)}/batch-status`, { ids, status })
  return requireServerSuccess(response.data).data
}

export async function getTickets(
  admin: boolean,
  filters: TicketFilters,
  signal?: AbortSignal,
  siteId?: number
): Promise<TicketPage> {
  const response = await api.get<TicketResponse<TicketPage>>(
    ticketBase(admin, siteId),
    {
      signal,
      disableDuplicate: true,
      params: {
        p: filters.page,
        page_size: filters.pageSize,
        status: filters.status || undefined,
        category: admin ? filters.category || undefined : undefined,
        user_id: admin ? filters.userId || undefined : undefined,
        site_id:
          admin && siteId === undefined
            ? filters.siteId || undefined
            : undefined,
      },
    }
  )
  return requireServerSuccess(response.data).data
}

export async function getTicket(
  admin: boolean,
  id: number,
  signal?: AbortSignal,
  siteId?: number
): Promise<TicketDetail> {
  const response = await api.get<TicketResponse<TicketDetail>>(
    `${ticketBase(admin, siteId)}/${id}`,
    { signal, disableDuplicate: true }
  )
  return requireServerSuccess(response.data).data
}

export async function submitTicket(
  payload: TicketSubmission,
  platformSiteId?: number
): Promise<SupportTicket> {
  const form = new FormData()
  form.append('request_id', payload.requestId)
  form.append('category', payload.category ?? 'other')
  form.append('content', payload.content)
  for (const image of payload.images) form.append('images', image)
  const response = await api.post<TicketResponse<SupportTicket>>(
    platformSiteId === undefined
      ? ticketBase(false)
      : `/api/subsites/${platformSiteId}/owner/platform-tickets`,
    form
  )
  return requireServerSuccess(response.data).data
}

export async function replyToTicket(
  admin: boolean,
  id: number,
  payload: TicketSubmission,
  siteId?: number
): Promise<TicketMessage> {
  const form = new FormData()
  form.append('request_id', payload.requestId)
  form.append('content', payload.content)
  for (const image of payload.images) form.append('images', image)
  const response = await api.post<TicketResponse<TicketMessage>>(
    `${ticketBase(admin, siteId)}/${id}/messages`,
    form
  )
  return requireServerSuccess(response.data).data
}

export async function setTicketStatus(
  admin: boolean,
  id: number,
  status: TicketStatus,
  siteId?: number
): Promise<SupportTicket> {
  const response = await api.post<TicketResponse<SupportTicket>>(
    `${ticketBase(admin, siteId)}/${id}/${admin ? 'status' : 'close'}`,
    admin ? { status } : {}
  )
  return requireServerSuccess(response.data).data
}

export async function escalateSubsiteTicket(
  siteId: number,
  id: number
): Promise<void> {
  const response = await api.post<TicketResponse<unknown>>(
    `${ticketBase(true, siteId)}/${id}/escalate`,
    {}
  )
  requireServerSuccess(response.data)
}

export async function getTicketScreenshot(
  admin: boolean,
  ticketId: number,
  attachmentId: number,
  signal?: AbortSignal,
  siteId?: number
): Promise<Blob> {
  const response = await api.get<Blob>(
    `${ticketBase(admin, siteId)}/${ticketId}/attachments/${attachmentId}`,
    {
      signal,
      responseType: 'blob',
      disableDuplicate: true,
      skipBusinessError: true,
    }
  )
  if (!['image/png', 'image/jpeg'].includes(response.data.type)) {
    throw new Error('Failed to load screenshot')
  }
  return response.data
}
