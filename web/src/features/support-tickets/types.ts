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
import { z } from 'zod'

export const domainTicketSchema = z.object({
  siteId: z.number().int().positive(),
  host: z.hostname().max(253),
  checks: z
    .array(
      z.enum([
        'Domain ownership',
        'DNS routing',
        'HTTPS',
        'Domain routing',
        'Domain recheck failed',
      ])
    )
    .min(1)
    .max(4),
})
export type DomainTicket = z.infer<typeof domainTicketSchema>

export const TICKET_CATEGORIES = [
  'api_error',
  'topup',
  'refund',
  'account',
  'invoice',
  'other',
] as const
export type TicketCategory = (typeof TICKET_CATEGORIES)[number]
export type TicketStatus = 'open' | 'waiting_user' | 'closed'

export interface SupportTicket {
  id: number
  site_id?: number
  user_id: number
  category: TicketCategory
  status: TicketStatus
  created_at: number
  updated_at: number
  last_reply_at: number
  message_count: number
}

export interface TicketAttachment {
  id: number
  mime: string
  size: number
  width: number
  height: number
}

export interface TicketMessage {
  id: number
  ticket_id: number
  author_id: number
  is_admin: boolean
  transferred?: boolean
  content: string
  created_at: number
  attachments: TicketAttachment[]
}

export interface TicketDetail {
  ticket: SupportTicket
  messages: TicketMessage[]
}

export interface TicketPage {
  items: SupportTicket[]
  page: number
  page_size: number
  total: number
}

export interface TicketReminder {
  ticket_id: number
  user_id: number
  category: TicketCategory
  status: TicketStatus
  kind: 'new_ticket' | 'reply' | 'support_reply'
  message_id: number
  created_at: number
  unread_count: number
}

export interface TicketReminders {
  unread_count: number
  latest_message_id: number
  items: TicketReminder[]
}

export interface TicketFilters {
  page: number
  pageSize: number
  status: TicketStatus | ''
  category: TicketCategory | ''
  userId: string
  siteId?: string
}

export interface TicketSubmission {
  requestId: string
  content: string
  category?: TicketCategory
  images: File[]
}
