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

import { AuthenticatedLayout } from '@/components/layout'
import {
  isSubsiteAfterSalesOnly,
  isSubsiteAfterSalesPage,
} from '@/features/auth/lib/auth-redirect'
import { resolveAuthentication } from '@/lib/auth-session'
import { statusQueryOptions } from '@/lib/status-query'
import { useAuthStore } from '@/stores/auth-store'

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ context, location }) => {
    // The root guard may have skipped its refresh because no session hint was
    // present. That skip is an optimization for public pages and must not
    // decide a protected route, so resolve against the server before
    // redirecting. An in-memory session returns without a request.
    await resolveAuthentication()

    const { auth } = useAuthStore.getState()

    if (!auth.user || !auth.accessToken) {
      throw redirect({
        to: '/sign-in',
        search: { redirect: location.href },
      })
    }
    if (
      (auth.user.home_site_id || auth.user.subsite_after_sales_only) &&
      !isSubsiteAfterSalesPage(location.pathname)
    ) {
      const status = await context.queryClient
        .fetchQuery(statusQueryOptions)
        .catch(() => null)
      const path = location.pathname.replace(/\/+$/, '')
      if (!status || isSubsiteAfterSalesOnly(auth.user, status)) {
        if (path === '/usage-logs/task' || path === '/usage-logs/drawing') {
          throw redirect({
            to: '/usage-logs/$section',
            params: { section: 'common' },
            replace: true,
          })
        }
        throw redirect({ to: '/profile', replace: true })
      }
      if (status?.subsite_id && path === '/playground') {
        throw redirect({ to: '/keys', replace: true })
      }
    }
  },
  component: AuthenticatedLayout,
})
