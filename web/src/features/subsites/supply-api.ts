import { api } from '@/lib/api'

import { ownerPath, proofConfig, read, type SubsiteProof } from './api'

export type SupplyPlatform = 'openai' | 'anthropic' | 'gemini'

export type SupplyGroupInput = {
  name: string
  description?: string
  platform: SupplyPlatform
  billing_mode: 'balance_only' | 'bonus_only'
  ratio: number
  enabled: boolean
  version: number
}

export type SupplyGroup = SupplyGroupInput & {
  id: number
  admin_disabled: boolean
}

export type SupplyAccountInput = {
  name: string
  platform: SupplyPlatform
  base_url: string
  api_key: string
  group_ids: number[]
  enabled: boolean
  version: number
}

export type SupplyAccount = Omit<SupplyAccountInput, 'api_key'> & {
  id: number
  has_api_key: boolean
  admin_disabled: boolean
}

export const supplyKey = (id: number, admin = false) =>
  ['subsites', 'supply', id, admin] as const

function saveResource(
  path: string,
  id: number | undefined,
  proof: SubsiteProof
) {
  return read(
    id === undefined
      ? api.post(path, proof.body, proofConfig(proof))
      : api.put(`${path}/${id}`, proof.body, proofConfig(proof))
  )
}

function removeResource(path: string, proof: SubsiteProof) {
  return read(api.delete(path, { ...proofConfig(proof), data: proof.body }))
}

export const supply = {
  list: (id: number, signal: AbortSignal, admin = false) =>
    read<{ groups: SupplyGroup[]; accounts: SupplyAccount[] }>(
      api.get(`${admin ? '/api/admin/subsites/' + id : ownerPath(id)}/supply`, {
        signal,
      })
    ),
  saveGroup: (site: number, id: number | undefined, proof: SubsiteProof) =>
    saveResource(`${ownerPath(site)}/supply/groups`, id, proof),
  setGroupAccounts: (site: number, id: number, proof: SubsiteProof) =>
    read(
      api.put(
        `${ownerPath(site)}/supply/groups/${id}/accounts`,
        proof.body,
        proofConfig(proof)
      )
    ),
  saveAccount: (site: number, id: number | undefined, proof: SubsiteProof) =>
    saveResource(`${ownerPath(site)}/supply/accounts`, id, proof),
  removeGroup: (site: number, id: number, proof: SubsiteProof) =>
    removeResource(`${ownerPath(site)}/supply/groups/${id}`, proof),
  removeAccount: (site: number, id: number, proof: SubsiteProof) =>
    removeResource(`${ownerPath(site)}/supply/accounts/${id}`, proof),
  setStatus: (
    site: number,
    kind: 'group' | 'account',
    id: number,
    proof: SubsiteProof
  ) =>
    read(
      api.put(
        `/api/admin/subsites/${site}/supply/${kind}s/${id}/status`,
        proof.body,
        proofConfig(proof)
      )
    ),
}
