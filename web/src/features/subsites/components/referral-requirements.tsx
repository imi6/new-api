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

import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatQuota } from '@/lib/format'

import type { SubsiteReferralRequirements } from '../api'

export function SubsiteReferralRequirementsCard({
  requirements,
}: {
  requirements: SubsiteReferralRequirements
}) {
  const { t } = useTranslation()
  const groups = requirements.rebate_groups ?? []

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('Rebate rules')}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className='grid gap-4'>
        <dl className='grid gap-3 sm:grid-cols-2'>
          <div className='bg-muted/40 grid gap-1 rounded-lg p-3'>
            <dt className='text-muted-foreground text-sm'>
              {t('Invitee paid-usage threshold')}
            </dt>
            <dd className='font-semibold tabular-nums'>
              {formatQuota(requirements.downstream_minimum)}
            </dd>
          </div>
          <div className='bg-muted/40 grid gap-1 rounded-lg p-3'>
            <dt className='text-muted-foreground text-sm'>
              {t('Inviter paid-usage threshold')}
            </dt>
            <dd className='font-semibold tabular-nums'>
              {formatQuota(requirements.upstream_minimum)}
            </dd>
          </div>
        </dl>
        <div className='grid gap-2'>
          <h3 className='text-sm font-medium'>
            {t('Main site rebate groups')}
          </h3>
          {groups.length > 0 ? (
            <ul className='flex flex-wrap gap-1.5'>
              {groups.map((group) => (
                <li key={group}>
                  <Badge variant='secondary'>{group}</Badge>
                </li>
              ))}
            </ul>
          ) : (
            <p className='text-muted-foreground text-sm'>
              {t('New subsite rebates are paused until a group qualifies.')}
            </p>
          )}
          <p className='text-muted-foreground text-xs'>
            {t(
              'All paid consumption counts toward both thresholds. To earn rebates, consumption must be in a listed group authorized for resale on this subsite.'
            )}
          </p>
        </div>
      </CardContent>
    </Card>
  )
}
