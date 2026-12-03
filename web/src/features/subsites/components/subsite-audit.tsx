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
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatTimestamp } from '@/lib/format'

import { subsites, subsiteKeys } from '../api'
import { SubsiteTable } from './subsite-table'

export function SubsiteAuditPanel({
  siteId,
  admin,
}: {
  siteId: number
  admin: boolean
}) {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState({ pageIndex: 0, pageSize: 20 })
  const params = { p: pagination.pageIndex + 1, page_size: pagination.pageSize }
  const audit = useQuery({
    queryKey: subsiteKeys.audit(siteId, admin, params),
    queryFn: ({ signal }) => subsites.audit(siteId, admin, params, signal),
    placeholderData: keepPreviousData,
  })
  const actions: Record<string, string> = {
    application_submit: t('Apply for a subsite'),
    application_approved: t('Approve application'),
    application_rejected: t('Reject application'),
    application_closed: t('Close application'),
    site_create: t('Create subsite'),
    site_auto_active: t('Automatic subsite activation'),
    site_delete: t('Delete subsite'),
    opening_revoke: t('Revoke opening and allow reapplication'),
    brand_update: t('Branding'),
    policy_update: t('Subsite policy'),
    withdrawal_policy: t('Allow commission withdrawals'),
    groups_update: t('Group pricing'),
    supply_group_create: t('Create self-operated group'),
    supply_group_update: t('Edit self-operated group'),
    supply_group_accounts: t('Manage linked accounts'),
    supply_group_delete: t('Delete self-operated group'),
    supply_account_create: t('Add upstream account'),
    supply_account_update: t('Edit upstream account'),
    supply_account_delete: t('Delete upstream account'),
    supply_group_status: t('Moderate self-operated group'),
    supply_account_status: t('Moderate upstream account'),
    domain_add: t('Add domain'),
    domain_verify: t('Verify DNS'),
    domain_delete: t('Delete domain'),
    domain_active: t('Activate domain'),
    domain_disabled: t('Disable domain'),
    commission_transfer: t('Transfer to platform balance'),
    operating_transfer: t('Transfer to subsite user'),
    redeem_create: t('Create redemption codes'),
    redeem_revoke: t('Revoke redemption codes'),
    bonus_create: t('Create bonus codes'),
    bonus_revoke: t('Revoke bonus code'),
    security_update: t('Subsite security'),
    security_reset: t('Reset subsite security'),
    mail_test: t('Send test email'),
    user_group: t('Group pricing'),
    user_status: t('Users'),
    referral_policy: t('Referral rebate'),
    referral_user_rate: t('Individual rebate rates'),
    user_token_disable: t('Disable API key'),
    announcement_save: t('Edit announcement'),
    announcement_delete: t('Delete announcement'),
    payment_dispute_open: t('Record payment dispute'),
    payment_dispute_review: t('Review payment dispute'),
    payment_dispute_apply: t('Write off loss'),
    owner_transfer: t('Change subsite owner'),
    subscription_settlement_retry: t('Retry settlement'),
    subscription_settlement_waive: t('Waive shortfall'),
    subscription_refund_failed: t('Confirm failure and retry'),
    wallet_hold_waive: t('Waive shortfall'),
    usage_correction: t('Correct usage charge'),
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Audit Logs')}</CardTitle>
      </CardHeader>
      <CardContent>
        {audit.isPending && <LoadingState />}
        {audit.isError && <ErrorState onRetry={() => void audit.refetch()} />}
        {audit.isSuccess && (
          <SubsiteTable
            page={audit.data}
            pagination={pagination}
            onPaginationChange={setPagination}
            busy={audit.isFetching}
            columns={[
              {
                id: 'action',
                header: t('Operation'),
                cell: (row) => (
                  <div className='space-y-1'>
                    <div>{actions[row.action] ?? row.action}</div>
                    {admin && row.payment_evidence && (
                      <div className='text-muted-foreground text-xs break-all'>
                        {t('Payment evidence')} · {row.payment_evidence}
                      </div>
                    )}
                  </div>
                ),
              },
              {
                id: 'actor',
                header: t('Operator ID'),
                cell: (row) =>
                  row.actor_id === 0 ? t('System') : row.actor_id,
              },
              {
                id: 'subject',
                header: t('Subject ID'),
                cell: (row) => row.subject_id,
              },
              {
                id: 'time',
                header: t('Time'),
                cell: (row) => formatTimestamp(row.created_at),
              },
            ]}
          />
        )}
      </CardContent>
    </Card>
  )
}
