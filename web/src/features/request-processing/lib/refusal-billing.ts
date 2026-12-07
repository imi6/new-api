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
import { z } from 'zod'

export const MAX_REFUSAL_ENTRIES = 64

export const upstreamBillableCategories = [
  'bio',
  'frontier_llm',
  'reasoning_extraction',
]
export const knownRefusalCategories = [
  ...upstreamBillableCategories,
  'cyber',
  'general_harms',
]

const categoryCode = z.string().regex(/^[a-z][a-z0-9_-]{0,63}$/)
export const billableCategoryCode = categoryCode.refine(
  (code) => code !== 'default'
)
const messagesSchema = z.record(
  categoryCode,
  z
    .string()
    .refine(
      (message) => Array.from(message).length <= 512 && !/\p{Cc}/u.test(message)
    )
)

export function parseRefusalMessages(
  source: string
): Record<string, string> | null {
  if (!source.trim()) return {}
  // JSON.parse 会合并重复键。字符串对象中每个成员恰好有两个字符串。
  try {
    const parsed = messagesSchema.safeParse(JSON.parse(source))
    if (!parsed.success) return null
    const count = Object.keys(parsed.data).length
    const literals = source.match(/"(?:[^"\\]|\\[\s\S])*"/g)?.length ?? 0
    return count <= MAX_REFUSAL_ENTRIES && literals === 2 * count
      ? parsed.data
      : null
  } catch {
    return null
  }
}

const ruleSchema = z.object({
  mode: z.enum(['disabled', 'upstream', 'custom']),
  billable_categories: z.array(billableCategoryCode).max(MAX_REFUSAL_ENTRIES),
  bill_empty_category: z.boolean(),
  bill_missing_category: z.boolean(),
  bill_unknown_category: z.boolean(),
  messagesText: z
    .string()
    .refine((source) => parseRefusalMessages(source) !== null),
})

export const refusalFormSchema = z.object({
  platform: ruleSchema,
  groups: z.record(z.string(), ruleSchema),
})

export type RefusalForm = z.infer<typeof refusalFormSchema>
export type RefusalRuleDraft = z.infer<typeof ruleSchema>
export type RefusalRule = Omit<RefusalRuleDraft, 'messagesText'> & {
  messages: Record<string, string>
}
export type RefusalConfig = {
  revision: string
  platform: RefusalRule
  groups: Record<string, RefusalRule>
}

export function toRefusalDraft(rule: RefusalRule): RefusalRuleDraft {
  const { messages, ...fields } = rule
  return { ...fields, messagesText: JSON.stringify(messages, null, 2) }
}

export function toRefusalRule(rule: RefusalRuleDraft): RefusalRule {
  const { messagesText, ...fields } = rule
  const messages = parseRefusalMessages(messagesText)
  if (messages === null) throw new Error('Invalid parameters')
  return { ...fields, messages }
}
