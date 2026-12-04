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
import { getRouteApi } from '@tanstack/react-router'
import { useEffect, useState } from 'react'

import { ApiKeyCreateDialog } from './api-key-create-dialog'
import { ApiKeysDeleteDialog } from './api-keys-delete-dialog'
import { useApiKeys } from './api-keys-provider'
import { CCSwitchDialog } from './dialogs/cc-switch-dialog'
import { CopyConnectionDialog } from './dialogs/copy-connection-dialog'
import { MagpieImportDialog } from './dialogs/magpie-import-dialog'

const route = getRouteApi('/_authenticated/keys/')

export function ApiKeysDialogs() {
  const { open, setOpen, currentRow, resolvedKey } = useApiKeys()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  // A channel status card links here with ?create=<group>: open the create
  // dialog with that group chosen, once.
  const [initialGroup, setInitialGroup] = useState<string | undefined>()
  useEffect(() => {
    if (!search.create) return
    setInitialGroup(search.create)
    setOpen('create')
    void navigate({
      search: (prev) => ({ ...prev, create: undefined }),
      replace: true,
    })
  }, [search.create, setOpen, navigate])

  return (
    <>
      <ApiKeyCreateDialog
        open={open === 'create' || open === 'update'}
        onOpenChange={(isOpen) => {
          if (isOpen) return
          setOpen(null)
          setInitialGroup(undefined)
        }}
        currentRow={open === 'update' ? currentRow || undefined : undefined}
        initialGroup={open === 'create' ? initialGroup : undefined}
      />
      <ApiKeysDeleteDialog />
      {open === 'copy-connection' && (
        <CopyConnectionDialog
          open
          onOpenChange={(isOpen) => !isOpen && setOpen(null)}
          tokenKey={resolvedKey}
        />
      )}
      <CCSwitchDialog
        open={open === 'cc-switch'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        tokenKey={resolvedKey}
      />
      {open === 'magpie-import' && currentRow && (
        <MagpieImportDialog
          key={currentRow.id}
          tokenId={currentRow.id}
          tokenName={currentRow.name}
          tokenKey={resolvedKey}
          onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        />
      )}
    </>
  )
}
