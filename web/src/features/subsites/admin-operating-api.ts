import { api } from '@/lib/api'

import {
  read,
  type PageParams,
  type SubsiteCodeKind,
  type SubsiteCommission,
  type SubsiteOverview,
  type SubsitePage,
  type SubsiteRedeemCode,
  type subsites,
} from './api'

type CodeCount = { kind: string; status: string; total: number }
type Transfer = {
  id: number
  owner_id: number
  user_id: number
  quota: number
  source: string
  created_at: number
}
export type CommissionEntry = Awaited<
  ReturnType<typeof subsites.commissionEntries>
>['items'][number] & { owner_id?: number }

function report<T>(
  siteID: number,
  path: string,
  signal: AbortSignal,
  params?: PageParams & { kind?: SubsiteCodeKind }
) {
  return read<T>(
    api.get(`/api/admin/subsites/${siteID}/${path}`, { params, signal })
  )
}

export const adminOperatingReports = {
  key: (
    id: number,
    path: string,
    params?: PageParams & { kind?: SubsiteCodeKind }
  ) => ['subsites', 'admin', id, path, params] as const,
  overview: (id: number, signal: AbortSignal) =>
    report<SubsiteOverview>(id, 'overview', signal),
  commission: (id: number, signal: AbortSignal) =>
    report<SubsiteCommission>(id, 'commission', signal),
  commissionEntries: (id: number, params: PageParams, signal: AbortSignal) =>
    report<SubsitePage<CommissionEntry>>(
      id,
      'commission/entries',
      signal,
      params
    ),
  codeCounts: (id: number, signal: AbortSignal) =>
    report<CodeCount[]>(id, 'redeem-codes/summary', signal),
  codes: (
    id: number,
    params: PageParams & { kind: SubsiteCodeKind },
    signal: AbortSignal
  ) =>
    report<SubsitePage<SubsiteRedeemCode>>(id, 'redeem-codes', signal, params),
  transfers: (id: number, params: PageParams, signal: AbortSignal) =>
    report<SubsitePage<Transfer>>(id, 'transfers', signal, params),
}
