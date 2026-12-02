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

export function SubsiteStatusBadge(props: { status: string }) {
  const { t } = useTranslation()

  switch (props.status) {
    case 'active':
      return <Badge>{t('Active')}</Badge>
    case 'approved':
      return <Badge>{t('Approved')}</Badge>
    case 'revoked':
      return <Badge variant='outline'>{t('Revoked')}</Badge>
    case 'closed':
      return <Badge variant='outline'>{t('Closed')}</Badge>
    case 'retired':
      return <Badge variant='outline'>{t('Retired')}</Badge>
    case 'withdrawn':
      return <Badge variant='outline'>{t('Withdrawn application')}</Badge>
    case 'suspended':
      return <Badge variant='secondary'>{t('Suspended')}</Badge>
    case 'disabled':
      return <Badge variant='secondary'>{t('Disabled')}</Badge>
    case 'pending':
      return <Badge variant='secondary'>{t('Pending')}</Badge>
    case 'refund-queued':
      return <Badge variant='secondary'>{t('Awaiting refund')}</Badge>
    case 'refund-processing':
      return <Badge variant='secondary'>{t('Processing refund')}</Badge>
    case 'refund-legacy-pending':
      return <Badge variant='secondary'>{t('Verify existing refund')}</Badge>
    case 'open':
      return <Badge variant='secondary'>{t('Pending review')}</Badge>
    case 'cleared':
      return <Badge variant='outline'>{t('Dispute cleared')}</Badge>
    case 'loss_review':
      return <Badge variant='destructive'>{t('Pending loss write-off')}</Badge>
    case 'applied':
      return <Badge variant='outline'>{t('Loss written off')}</Badge>
    case 'invited':
      return <Badge variant='secondary'>{t('Invited')}</Badge>
    case 'pending_dns':
      return <Badge variant='secondary'>{t('Awaiting DNS verification')}</Badge>
    case 'dns_verified':
    case 'verified':
      return <Badge variant='outline'>{t('DNS verified')}</Badge>
    case 'rejected':
      return <Badge variant='destructive'>{t('Rejected')}</Badge>
    case 'refunded':
      return <Badge variant='outline'>{t('Refunded')}</Badge>
    case 'failed':
      return <Badge variant='destructive'>{t('Failed')}</Badge>
    default:
      return <Badge variant='outline'>{props.status}</Badge>
  }
}
