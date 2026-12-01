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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { useRef } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
} from '@/components/ui/form'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { SecureVerificationDialog } from '@/features/auth/secure-verification'

import { useSubsiteVerification } from '../lib/use-subsite-verification'
import { teams, type TeamMember } from '../teams-api'
import { TextField } from './text-field'

export type TeamFormMode =
  | { kind: 'fund' }
  | { kind: 'member'; member?: TeamMember }

const integer = z.number().int().min(0).max(Number.MAX_SAFE_INTEGER)
const schema = z.object({
  user_id: integer,
  role: z.enum(['admin', 'member']),
  quota: integer,
})

export function TeamEditForm(props: {
  teamId: number
  mode: TeamFormMode
  onClose: () => void
  onSaved: () => Promise<void>
}) {
  const { t } = useTranslation()
  const { mode } = props
  const verification = useSubsiteVerification()
  const retry = useRef<{ quota: number; reference: string } | null>(null)
  const member = mode.kind === 'member' ? mode.member : undefined
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: {
      user_id: member?.user_id ?? 0,
      role: member?.role === 'admin' ? 'admin' : 'member',
      quota: member?.quota_limit ?? 0,
    },
  })
  const save = useMutation({
    mutationFn: async ({ user_id, role, quota }: z.infer<typeof schema>) => {
      if (mode.kind === 'fund') {
        if (quota === 0) {
          form.setError('quota', {
            message: 'Enter an amount greater than zero',
          })
          return false
        }
        if (retry.current?.quota !== quota) {
          retry.current = { quota, reference: crypto.randomUUID() }
        }
        const proof = await verification.authorize(
          0,
          `team_fund/${props.teamId}`,
          retry.current
        )
        if (!proof) return false
        await teams.operate(props.teamId, 'fund', proof)
      } else {
        if (user_id === 0) {
          form.setError('user_id', { message: 'Required' })
          return false
        }
        await teams.saveMember(props.teamId, {
          user_id,
          role,
          quota_limit: quota,
        })
      }
      return true
    },
    onSuccess: async (saved) => {
      if (!saved) return
      props.onClose()
      await props.onSaved()
    },
  })
  const options = [
    { value: 'member', label: t('Member') },
    { value: 'admin', label: t('Administrator') },
  ]
  let title = t('Fund team')
  if (mode.kind === 'member') {
    title = member ? t('Edit team member') : t('Invite team member')
  }
  return (
    <>
      <Dialog
        open={!verification.isActive}
        title={title}
        onOpenChange={(open) => {
          if (!open && !save.isPending) props.onClose()
        }}
      >
        <Form {...form}>
          <form onSubmit={form.handleSubmit((input) => save.mutate(input))}>
            <fieldset disabled={save.isPending} className='grid gap-3'>
              {mode.kind === 'member' && (
                <>
                  <TextField
                    control={form.control}
                    name='user_id'
                    label={t('User ID')}
                    type='number'
                    disabled={!!member}
                    required
                  />
                  <FormField
                    control={form.control}
                    name='role'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Role')}</FormLabel>
                        <Select
                          items={options}
                          value={field.value}
                          onValueChange={field.onChange}
                          disabled={save.isPending}
                        >
                          <FormControl>
                            <SelectTrigger>
                              <SelectValue />
                            </SelectTrigger>
                          </FormControl>
                          <SelectContent>
                            {options.map((option) => (
                              <SelectItem
                                key={option.value}
                                value={option.value}
                              >
                                {option.label}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      </FormItem>
                    )}
                  />
                </>
              )}
              <TextField
                control={form.control}
                name='quota'
                label={
                  mode.kind === 'fund'
                    ? t('Team contribution (quota units)')
                    : t('Member quota limit (0 for unlimited)')
                }
                type='number'
                required
              />
              <div className='flex justify-end'>
                <Button type='submit'>{title}</Button>
              </div>
            </fieldset>
          </form>
        </Form>
      </Dialog>
      <SecureVerificationDialog {...verification.dialogProps} />
    </>
  )
}
