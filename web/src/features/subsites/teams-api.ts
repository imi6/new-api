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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { PageParams, SubsitePage, SubsiteProof } from './api'

export type TeamRole = 'owner' | 'admin' | 'member'
export function teamRoleLabel(role: TeamRole, t: (key: string) => string) {
  switch (role) {
    case 'owner':
      return t('Owner')
    case 'admin':
      return t('Administrator')
    case 'member':
      return t('Member')
  }
}
export type SiteTeam = {
  id: number
  name: string
  owner_id: number
  status: 'active' | 'closed'
  role: TeamRole
  membership: 'active' | 'invited'
}
export type TeamMember = {
  user_id: number
  role: TeamRole
  status: string
  quota_limit: number
}
export type TeamFunding = {
  id: number
  user_id: number
  quota: number
  reference: string
  created_at: number
}
export type TeamUsage = {
  id: number
  user_id: number
  group_name: string
  quota: number
  finished_at: number
}
export type TeamDetail = SiteTeam & {
  available: number
  held: number
  disputed?: number
  used: number
  members: TeamMember[]
  funding: TeamFunding[]
  groups?: Record<string, string>
}
export type TeamMemberInput = {
  user_id: number
  role: 'admin' | 'member' | 'removed'
  quota_limit: number
}

const base = '/api/subsite-teams'
export const teamKeys = {
  account: (userId: number | undefined) => ['subsite-teams', userId] as const,
  list: (userId: number | undefined, params: PageParams) =>
    [...teamKeys.account(userId), 'list', params] as const,
  detail: (userId: number | undefined, id: number) =>
    [...teamKeys.account(userId), 'detail', id] as const,
  usage: (userId: number | undefined, id: number, params: PageParams) =>
    [...teamKeys.account(userId), 'usage', id, params] as const,
  keyOptions: (userId: number | undefined) =>
    [...teamKeys.account(userId), 'key-options'] as const,
}

export const teams = {
  async list(params: PageParams, signal: AbortSignal) {
    const data = requireServerSuccess(
      (
        await api.get<{ success: boolean; data: SubsitePage<SiteTeam> }>(base, {
          params,
          signal,
        })
      ).data
    ).data
    return { ...data, items: data.items ?? [] }
  },
  async keyOptions(signal: AbortSignal) {
    const first = await teams.list({ p: 1, page_size: 100 }, signal)
    const result = [...first.items]
    const pages = Math.ceil(first.total / first.page_size)
    for (let page = 2; page <= pages; page++) {
      const next = await teams.list(
        { p: page, page_size: first.page_size },
        signal
      )
      result.push(...next.items)
    }
    return result.filter(
      (team) => team.status === 'active' && team.membership === 'active'
    )
  },
  async detail(id: number, signal: AbortSignal) {
    return requireServerSuccess(
      (
        await api.get<{ success: boolean; data: TeamDetail }>(`${base}/${id}`, {
          signal,
        })
      ).data
    ).data
  },
  async usage(id: number, params: PageParams, signal: AbortSignal) {
    const data = requireServerSuccess(
      (
        await api.get<{ success: boolean; data: SubsitePage<TeamUsage> }>(
          `${base}/${id}/usage`,
          { params, signal }
        )
      ).data
    ).data
    return { ...data, items: data.items ?? [] }
  },
  async create(name: string) {
    requireServerSuccess((await api.post(base, { name })).data)
  },
  async saveMember(id: number, input: TeamMemberInput) {
    requireServerSuccess((await api.post(`${base}/${id}/members`, input)).data)
  },
  async join(id: number) {
    requireServerSuccess((await api.post(`${base}/${id}/join`, {})).data)
  },
  async operate(
    id: number,
    action: 'fund' | 'close' | 'transfer-owner',
    proof: SubsiteProof
  ) {
    requireServerSuccess(
      (
        await api.post(`${base}/${id}/${action}`, proof.body, {
          headers: {
            'Content-Type': 'application/json',
            'X-Security-Proof': proof.token,
          },
        })
      ).data
    )
  },
}
