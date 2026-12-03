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
import { createFileRoute, redirect } from '@tanstack/react-router'

import { SupportTickets } from '@/features/support-tickets'
import {
  domainTicketSchema,
  type DomainTicket,
} from '@/features/support-tickets/types'

export const Route = createFileRoute('/_authenticated/support-tickets/')({
  validateSearch: (
    search: Record<string, unknown>
  ): { category?: 'invoice'; domain?: DomainTicket } => {
    if (search.category === 'invoice') return { category: 'invoice' }
    const domain = domainTicketSchema.safeParse(search.domain)
    return domain.success ? { domain: domain.data } : {}
  },
  beforeLoad: ({ search }) => {
    if (search.category === 'invoice') {
      throw redirect({ to: '/invoice', replace: true })
    }
  },
  component: SupportTicketsPage,
})

function SupportTicketsPage() {
  const { domain } = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <SupportTickets
      domainReport={domain}
      onRequestClose={() => void navigate({ search: {}, replace: true })}
    />
  )
}
