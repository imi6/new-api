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

import { maxSubsiteGroupRatio } from './group-pricing'

const siteName = z.string().trim().min(1, 'Required').max(128)
const siteSlug = z
  .string()
  .trim()
  .toLowerCase()
  .regex(
    /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/,
    'Use lowercase letters, numbers, and hyphens.'
  )
const contact = z.string().trim().max(256)

export const applicationSchema = z.object({
  name: siteName,
  slug: siteSlug,
  contact,
  reason: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 1000, {
      message: 'Application reason must be at most 1000 characters.',
    })
    .optional(),
})
export const createSubsiteSchema = z.object({
  name: siteName,
  slug: siteSlug,
  owner_id: z.number().int().positive(),
})

export const siteBrandSchema = z.object({
  name: siteName,
  tagline: z.string().trim().max(256),
  contact,
  logo_url: z
    .string()
    .trim()
    .max(512)
    .refine(
      (url) => url === '' || validLogoURL(url),
      'Enter a valid HTTPS URL.'
    ),
  footer: z.string().trim().max(512),
  model_plaza_description: z
    .string()
    .trim()
    .refine((value) => [...value].length <= 10000 && !value.includes('\0'), {
      message: 'Enter a pricing description of at most 10,000 characters.',
    })
    .optional(),
  show_main_announcements: z.boolean(),
})

function validLogoURL(value: string) {
  try {
    const url = new URL(value)
    return url.protocol === 'https:' && !url.username && !url.password
  } catch {
    return false
  }
}

export const subsitePolicySchema = z.object({
  settlement_days: z.number().int().min(0).max(365),
  commission_percent: z.number().min(0).max(100).multipleOf(0.01),
  withdrawals_enabled: z.boolean(),
  invoice_enabled: z.boolean(),
  mixed_rebates: z.boolean(),
  daily_operating_limit_units: z
    .number()
    .int()
    .min(0)
    .max(Number.MAX_SAFE_INTEGER),
  max_redeem_quota: z.number().int().min(0).max(Number.MAX_SAFE_INTEGER),
})

export const domainSchema = z.object({
  host: z.string().trim().min(1, 'Required').max(253),
})

const utf8 = new TextEncoder()

export const ownerGroupSchema = z.object({
  display_name: z
    .string()
    .trim()
    .refine(
      (value) => utf8.encode(value).length <= 128,
      'Display names can use up to 128 UTF-8 bytes.'
    ),
  description: z
    .string()
    .trim()
    .refine(
      (value) => utf8.encode(value).length <= 512,
      'Group descriptions can use up to 512 UTF-8 bytes.'
    ),
  enabled: z.boolean(),
  retail_ratio: z.number().positive().max(maxSubsiteGroupRatio),
  sort_order: z.number().int().optional(),
})

export const reviewSchema = z.object({
  review_note: z.string().trim().max(512),
})
