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
import { useTranslation } from 'react-i18next'

import { Main } from '@/components/layout'
import {
  CardStaggerContainer,
  CardStaggerItem,
} from '@/components/page-transition'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { SubsiteTakeoverCard } from '@/features/subsites/components/takeover'
import { useStatus } from '@/hooks/use-status'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { CheckinCalendarCard } from './components/checkin-calendar-card'
import { LanguagePreferencesCard } from './components/language-preferences-card'
import { ProfileHeader } from './components/profile-header'
import { ProfileSettingsCard } from './components/profile-settings-card'
import { SidebarModulesCard } from './components/sidebar-modules-card'
import { useProfile } from './hooks'

export function Profile() {
  const { t } = useTranslation()
  const { profile, loading, refreshProfile } = useProfile()
  const { status, isPlaceholderData, error } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const afterSalesOnly = user?.subsite_after_sales_only === true
  const siteStatus = isPlaceholderData || error ? null : status
  const platformSettingsAvailable = Boolean(siteStatus && !siteStatus.subsite_id)

  const checkinEnabled =
    siteStatus?.checkin_enabled === true &&
    (!siteStatus.subsite_id || siteStatus.subsite_commerce_enabled === true)
  const turnstileEnabled = !!(
    status?.turnstile_check && status?.turnstile_site_key
  )
  const turnstileSiteKey = status?.turnstile_site_key || ''
  const canConfigureSidebar = user?.permissions?.sidebar_settings !== false
  // Older cached status payloads lack these fields; the site default is on.
  const quotaRemindEnabled = status?.quota_remind_enabled !== false
  const quotaRemindThreshold = status?.quota_remind_threshold ?? 0

  return (
    <Main>
      <div className='min-h-0 flex-1 overflow-auto px-3 py-3 sm:px-4 sm:py-6'>
        <CardStaggerContainer className='mx-auto flex w-full max-w-7xl flex-col gap-4 sm:gap-6'>
          <CardStaggerItem>
            <ProfileHeader profile={profile} loading={loading} />
          </CardStaggerItem>

          <CardStaggerItem>
            <div
              className={cn(
                'grid gap-4 sm:gap-5 xl:items-start',
                !afterSalesOnly &&
                  'xl:grid-cols-[minmax(0,1fr)_minmax(360px,0.46fr)]'
              )}
            >
              <div className='space-y-4 sm:space-y-6'>
                {afterSalesOnly && (
                  <Alert role='note'>
                    <AlertDescription>
                      {t(
                        'On the main site, you can view orders and usage, contact support, and manage account security. To top up or manage API keys, visit the subsite where you registered.'
                      )}
                    </AlertDescription>
                  </Alert>
                )}
                {platformSettingsAvailable &&
                  profile &&
                  (profile.home_site_id ?? 0) > 0 && (
                    <SubsiteTakeoverCard
                      userId={profile.id}
                      onAccepted={() => void refreshProfile()}
                    />
                  )}
                {!afterSalesOnly && platformSettingsAvailable && (
                  <ProfileSettingsCard
                    profile={profile}
                    loading={loading}
                    onProfileUpdate={refreshProfile}
                    quotaRemindEnabled={quotaRemindEnabled}
                    quotaRemindThreshold={quotaRemindThreshold}
                  />
                )}
                <LanguagePreferencesCard
                  profile={profile}
                  onProfileUpdate={refreshProfile}
                />
              </div>

              {!afterSalesOnly && (
                <div className='space-y-4 sm:space-y-6 xl:sticky xl:top-6'>
                  {checkinEnabled && (
                    <CheckinCalendarCard
                      checkinEnabled={checkinEnabled}
                      turnstileEnabled={turnstileEnabled}
                      turnstileSiteKey={turnstileSiteKey}
                    />
                  )}
                  {canConfigureSidebar && <SidebarModulesCard />}
                </div>
              )}
            </div>
          </CardStaggerItem>
        </CardStaggerContainer>
      </div>
    </Main>
  )
}
