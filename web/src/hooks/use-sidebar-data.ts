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
import {
  Activity,
  Box,
  ClipboardList,
  CreditCard,
  FileCheck,
  FileText,
  FlaskConical,
  Gift,
  Globe2,
  HandCoins,
  HeartPulse,
  Key,
  LayoutDashboard,
  ListTodo,
  LifeBuoy,
  Megaphone,
  MessageSquare,
  PlugZap,
  Radio,
  Receipt,
  ServerCog,
  Settings,
  Sparkles,
  ShieldCheck,
  Store,
  Ticket,
  User,
  Users,
  Wallet,
  Workflow,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { SidebarBadges, SidebarData } from '@/components/layout/types'
import { useStatus } from '@/hooks/use-status'
import { parseHeaderNavModulesFromStatus } from '@/lib/nav-modules'
import { ROLE } from '@/lib/roles'

/**
 * Root navigation groups for the application sidebar.
 *
 * These are shown when the URL does not match any nested sidebar view
 * registered in `layout/lib/sidebar-view-registry.ts`.
 */
export function useSidebarData(badges: SidebarBadges = {}): SidebarData {
  const { t } = useTranslation()
  const { status } = useStatus()
  const invoiceEnabled = status?.invoice_enabled === true
  const mainSite =
    !!status &&
    !(typeof status.subsite_id === 'number' && status.subsite_id > 0)
  // Follows the "channel status" switch in the top navigation settings.
  const headerNavModules = parseHeaderNavModulesFromStatus(
    status as Record<string, unknown> | null
  )
  const channelStatusEnabled = headerNavModules.groupHealth.enabled
  // Follows the "supplier application" switch in the same settings.
  const partnerEnabled = headerNavModules.partner.enabled

  return {
    navGroups: [
      ...(status?.subsite_id
        ? []
        : [
            {
              id: 'chat',
              title: t('Chat'),
              items: [
                {
                  title: t('Playground'),
                  url: '/playground',
                  icon: FlaskConical,
                },
                {
                  title: t('Chat'),
                  icon: MessageSquare,
                  type: 'chat-presets' as const,
                },
              ],
            },
          ]),
      {
        id: 'general',
        title: t('General'),
        items: [
          {
            title: t('Overview'),
            url: '/dashboard/overview',
            icon: Activity,
          },
          {
            title: t('Dashboard'),
            url: '/dashboard/models',
            icon: LayoutDashboard,
          },
          {
            title: t('API Keys'),
            url: '/keys',
            icon: Key,
          },
          ...(status?.subsite_id && status.subsite_commerce_enabled
            ? [{ title: t('Teams'), url: '/teams', icon: Users }]
            : []),
          {
            title: t('Usage Logs'),
            url: '/usage-logs/common',
            icon: FileText,
          },
          {
            title: t('Audit Logs'),
            url: '/usage-logs/audit',
            icon: ClipboardList,
          },
          ...(channelStatusEnabled
            ? [
                {
                  title: t('Channel Status'),
                  url: '/channel-status',
                  icon: HeartPulse,
                },
              ]
            : []),
          {
            title: t('Task Logs'),
            url: '/usage-logs/task',
            ...(status?.subsite_id
              ? {}
              : {
                  activeUrls: ['/usage-logs/drawing'],
                  configUrls: ['/usage-logs/drawing', '/usage-logs/task'],
                }),
            icon: ListTodo,
          },
          {
            title: t('System Announcements'),
            url: '/system-announcements',
            icon: Megaphone,
          },
        ],
      },
      {
        id: 'personal',
        title: t('Personal'),
        items: [
          {
            title: t('Wallet'),
            url: '/wallet',
            icon: Wallet,
          },
          {
            title: t('Welfare center'),
            url: '/welfare',
            icon: Sparkles,
          },
          {
            title: t('Referral rebate'),
            url: '/referral',
            icon: Gift,
          },
          ...(invoiceEnabled
            ? [
                {
                  title: t('Invoice center'),
                  url: '/invoice',
                  icon: Receipt,
                },
              ]
            : []),
          ...(partnerEnabled
            ? [
                {
                  title: t('Supplier application'),
                  url: '/partner-apply',
                  icon: Store,
                },
              ]
            : []),
          ...(mainSite
            ? [{ title: t('My subsite'), url: '/my-subsite', icon: Globe2 }]
            : []),
          {
            title: t('My support tickets'),
            url: '/support-tickets',
            icon: LifeBuoy,
          },
          {
            title: t('Profile'),
            url: '/profile',
            icon: User,
          },
          {
            title: t('Security & Access'),
            url: '/security',
            icon: ShieldCheck,
          },
        ],
      },
      {
        id: 'admin',
        title: t('Admin'),
        items: [
          {
            title: t('Channels'),
            url: '/channels',
            icon: Radio,
          },
          {
            title: t('Models'),
            url: '/models/metadata',
            icon: Box,
          },
          {
            title: t('Users'),
            url: '/users',
            icon: Users,
          },
          {
            title: t('Referral rewards'),
            url: '/affiliate-rewards',
            icon: HandCoins,
          },
          {
            title: t('Redemption Codes'),
            url: '/redemption-codes',
            icon: Ticket,
          },
          {
            title: t('Wheel prize settings'),
            url: '/welfare-prizes',
            icon: Gift,
          },
          {
            title: t('Subscriptions'),
            url: '/subscriptions',
            icon: CreditCard,
          },
          {
            title: t('Invoice management'),
            url: '/invoice-management',
            icon: FileCheck,
          },
          {
            title: t('Support ticket management'),
            url: '/support-ticket-management',
            icon: LifeBuoy,
          },
          {
            title: t('Supplier quotes'),
            url: '/partner-offers',
            icon: Store,
          },
          ...(mainSite
            ? [
                {
                  title: t('Subsite management'),
                  url: '/subsite-management',
                  icon: Globe2,
                  requiredRole: ROLE.SUPER_ADMIN,
                },
              ]
            : []),
          {
            title: t('Announcement management'),
            url: '/announcement-management',
            icon: Megaphone,
          },
          {
            title: t('System Info'),
            url: '/system-info',
            icon: ServerCog,
            requiredRole: ROLE.SUPER_ADMIN,
          },
          {
            title: t('Plugins'),
            url: '/task-plugins',
            icon: PlugZap,
            requiredRole: ROLE.SUPER_ADMIN,
          },
          {
            title: t('Request processing'),
            url: '/request-processing',
            icon: Workflow,
            requiredRole: ROLE.SUPER_ADMIN,
          },
          {
            title: t('System Settings'),
            url: '/system-settings/site',
            activeUrls: ['/system-settings'],
            icon: Settings,
            requiredRole: ROLE.SUPER_ADMIN,
            // Model pricing lives in System Settings.
            badge: badges.modelPricing,
          },
        ],
      },
    ],
  }
}
