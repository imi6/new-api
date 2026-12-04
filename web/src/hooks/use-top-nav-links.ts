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
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'
import {
  getPublicDocsUrl,
  parseHeaderNavModulesFromStatus,
} from '@/lib/nav-modules'
import { useAuthStore } from '@/stores/auth-store'

export type TopNavLink = {
  title: string
  href: string
  disabled?: boolean
  requiresAuth?: boolean
  external?: boolean
}

/**
 * Generate top navigation links based on HeaderNavModules configuration from backend /api/status
 * Backend format example (stringified JSON):
 * {
 *   home: true,
 *   console: true,
 *   pricing: { enabled: true, requireAuth: false },
 *   rankings: { enabled: true, requireAuth: false },
 *   docs: true,
 *   about: true
 * }
 */
export function useTopNavLinks(): TopNavLink[] {
  const { t } = useTranslation()
  const { status } = useStatus()
  const user = useAuthStore((state) => state.auth.user)

  // Parse HeaderNavModules
  const modules = useMemo(() => {
    return parseHeaderNavModulesFromStatus(
      status as Record<string, unknown> | null
    )
  }, [status])

  const isSubsite = Boolean(status?.subsite_id)
  const afterSalesOnly =
    user?.subsite_after_sales_only ||
    (isSubsite && status?.subsite_commerce_enabled !== true)
  const isAuthed = Boolean(user)

  const links: TopNavLink[] = []

  // Home
  if (modules?.home !== false) {
    links.push({ title: t('Home'), href: '/' })
  }

  if (modules?.console !== false) {
    links.push({
      title: t('Console'),
      href: afterSalesOnly ? '/profile' : '/dashboard',
    })
  }

  // Pricing
  const pricing = modules.pricing
  if (pricing.enabled) {
    const requiresAuth = pricing.requireAuth && !isAuthed
    links.push({ title: t('Model Square'), href: '/pricing', requiresAuth })
  }

  const groupHealth = modules.groupHealth
  if (groupHealth.enabled) {
    const requiresAuth = groupHealth.requireAuth && !isAuthed
    links.push({
      title: t('Channel Status'),
      href: '/health',
      requiresAuth,
    })
  }

  const partner = modules.partner
  if (partner.enabled) {
    const requiresAuth = partner.requireAuth && !isAuthed
    links.push({
      title: t('Supplier application'),
      href: isSubsite ? '/partner-apply' : '/partner',
      requiresAuth,
    })
  }

  if (
    status?.public_key_usage_enabled === true &&
    (!isSubsite || status.subsite_commerce_enabled === true)
  ) {
    links.push({ title: t('Usage lookup'), href: '/key-usage' })
  }

  // Rankings
  const rankings = modules.rankings
  if (rankings.enabled) {
    const requiresAuth = rankings.requireAuth && !isAuthed
    links.push({ title: t('Rankings'), href: '/rankings', requiresAuth })
  }

  // Docs (supports external links)
  const docsUrl = modules.docs ? getPublicDocsUrl(status) : null
  if (docsUrl) {
    links.push({
      title: t('Docs'),
      href: docsUrl,
      external: /^https?:\/\//i.test(docsUrl),
    })
  }

  // About
  if (modules?.about !== false) {
    links.push({ title: t('About'), href: '/about' })
  }

  return links
}
