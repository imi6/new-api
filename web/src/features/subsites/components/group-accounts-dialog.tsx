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
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import type { SupplyAccount, SupplyGroup } from '../supply-api'

export function GroupAccountsDialog(props: {
  group: SupplyGroup
  accounts: SupplyAccount[]
  busy: boolean
  verifying: boolean
  onClose: () => void
  onSave: (previousIds: number[], selectedIds: number[]) => Promise<void>
}) {
  const { t } = useTranslation()
  const id = useId()
  const [search, setSearch] = useState('')
  const previousIds = props.accounts
    .filter((account) => account.group_ids?.includes(props.group.id))
    .map((account) => account.id)
  const [selected, setSelected] = useState(() => new Set(previousIds))
  const changed =
    selected.size !== previousIds.length ||
    previousIds.some((key) => !selected.has(key))
  const needle = search.trim().toLowerCase()
  const visible = props.accounts.filter(
    (account) =>
      account.name.toLowerCase().includes(needle) ||
      account.base_url.toLowerCase().includes(needle)
  )

  return (
    <Dialog
      open={!props.verifying}
      title={t('Manage linked accounts')}
      description={props.group.name}
      onOpenChange={(open) => {
        if (!open && !props.busy) props.onClose()
      }}
      footer={
        <>
          <Button
            variant='outline'
            disabled={props.busy}
            onClick={props.onClose}
          >
            {t('Cancel')}
          </Button>
          <Button
            disabled={props.busy || !changed}
            onClick={() => void props.onSave(previousIds, [...selected])}
          >
            {t('Save changes')}
          </Button>
        </>
      }
    >
      <div className='grid gap-3'>
        {props.accounts.length > 0 && (
          <Input
            type='search'
            aria-label={t('Search')}
            placeholder={t('Search')}
            value={search}
            onChange={(event) => setSearch(event.currentTarget.value)}
          />
        )}
        {visible.length === 0 && (
          <EmptyState
            title={
              needle
                ? t('No matching items')
                : t('No upstream accounts for this platform')
            }
            className='min-h-28'
          />
        )}
        {visible.map((account) => (
          <div key={account.id} className='flex items-center gap-3'>
            <Checkbox
              id={`${id}-${account.id}`}
              checked={selected.has(account.id)}
              disabled={props.busy || account.admin_disabled}
              onCheckedChange={(checked) =>
                setSelected((previous) => {
                  const next = new Set(previous)
                  if (checked) next.add(account.id)
                  else next.delete(account.id)
                  return next
                })
              }
            />
            <div className='grid min-w-0 flex-1 gap-0.5'>
              <Label htmlFor={`${id}-${account.id}`}>{account.name}</Label>
              <span
                className='text-muted-foreground truncate text-xs'
                title={account.base_url}
              >
                {account.base_url}
              </span>
            </div>
            {account.admin_disabled && (
              <Badge variant='outline'>{t('Disabled by platform')}</Badge>
            )}
          </div>
        ))}
      </div>
    </Dialog>
  )
}
