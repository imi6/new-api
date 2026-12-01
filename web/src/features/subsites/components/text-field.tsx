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
import type { Control, FieldPath, FieldValues } from 'react-hook-form'

import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

export function TextField<TFields extends FieldValues>(props: {
  control: Control<TFields>
  name: FieldPath<TFields>
  label: string
  type?: 'number' | 'text' | 'url' | 'datetime-local' | 'password'
  step?: string
  required?: boolean
  disabled?: boolean
  placeholder?: string
}) {
  return (
    <FormField
      control={props.control}
      name={props.name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{props.label}</FormLabel>
          <FormControl>
            <Input
              {...field}
              type={props.type}
              step={props.step}
              required={props.required}
              disabled={props.disabled}
              placeholder={props.placeholder}
              autoComplete={
                props.type === 'password' ? 'new-password' : undefined
              }
              value={
                field.value === 0 && props.name === 'owner_id'
                  ? ''
                  : (field.value ?? '')
              }
              onChange={(event) => {
                const input = event.currentTarget
                if (props.type !== 'number') {
                  field.onChange(input.value)
                  return
                }
                if (input.value === '') {
                  field.onChange(props.required ? null : undefined)
                  return
                }
                field.onChange(input.valueAsNumber)
              }}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}
