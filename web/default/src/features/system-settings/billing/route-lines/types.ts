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
import * as z from 'zod'

export type RouteLineSlot = {
  id: number
  code: string
  name: string
  icon?: string
}

export type RouteSlot = {
  id: number
  code: string
  name: string
  icon: string
  description: string
  defaultRouteLineId?: number | null
  enabled: boolean
  sort: number
  remark: string
}

export type RouteLineModelPrice = {
  id: number
  modelName: string
  billingMode: string
  ratio?: number
  perRequestPrice?: number
  priceExpression?: string
  description: string
  enabled: boolean
}

export type RouteLineBinding = {
  id: number
  channelId: number
  channelName: string
  channelType: string
  channelModels: string
  description: string
  isDefault: boolean
  enabled: boolean
  priority: number
  nonStreamPriority: number | null
  weight: number
}

export type RouteLineAccessMode = 'public' | 'exclusive'

export type RouteLineAccessUser = {
  id: number
  username: string
  display_name: string
  role: number
  status: number
  group: string
}

export type RouteLineAccessConfig = {
  routeLineId: number
  accessMode: RouteLineAccessMode
  accessType: 'allow' | 'deny'
  users: RouteLineAccessUser[]
}

export type RouteLine = {
  id: number
  slotId?: number | null
  slot?: RouteLineSlot | null
  code: string
  name: string
  description: string
  defaultRatio?: number | null
  accessMode: RouteLineAccessMode
  allowedUserCount: number
  deniedUserCount: number
  visible: boolean
  enabled: boolean
  sort: number
  remark: string
  modelPrices: RouteLineModelPrice[]
  bindings: RouteLineBinding[]
}

export type ApiRouteLineModelPrice = {
  id: number
  model_name: string
  billing_mode: string
  ratio?: number
  per_request_price?: number
  price_expression?: string
  description: string
  enabled: boolean
}

export type ApiRouteLineBinding = {
  id: number
  channel_id: number
  is_default: boolean
  enabled: boolean
  priority: number
  non_stream_priority?: number | null
  weight: number
  description: string
  channel?: {
    id: number
    name: string
    type: number
    type_name: string
    models: string
    status: number
  }
}

export type ApiRouteLine = {
  id: number
  slot_id?: number | null
  slot?: RouteLineSlot | null
  code: string
  name: string
  description: string
  default_ratio?: number | null
  access_mode?: RouteLineAccessMode
  allowed_user_count?: number
  denied_user_count?: number
  visible: boolean
  enabled: boolean
  sort: number
  remark: string
  model_prices?: ApiRouteLineModelPrice[]
  bindings?: ApiRouteLineBinding[]
}

export type ApiRouteSlot = {
  id: number
  code: string
  name: string
  icon?: string
  description: string
  default_route_line_id?: number | null
  enabled: boolean
  sort: number
  remark: string
}

export type RouteLinePayload = {
  slot_id?: number | null
  code: string
  name: string
  description: string
  default_ratio?: number | null
  access_mode: RouteLineAccessMode
  visible: boolean
  enabled: boolean
  sort: number
  remark: string
}

export type SaveRouteLineAccessPayload = {
  access_mode?: RouteLineAccessMode
  user_ids: number[]
}

export type RouteSlotPayload = {
  code: string
  name: string
  icon: string
  description: string
  default_route_line_id?: number | null
  enabled: boolean
  sort: number
  remark: string
}

export type SaveModelPricePayload = {
  model_name: string
  billing_mode: string
  ratio?: number
  per_request_price?: number
  price_expression?: string
  description: string
  enabled: boolean
}

export type SaveBindingPayload = {
  channel_id: number
  is_default: boolean
  enabled: boolean
  priority: number
  non_stream_priority: number | null
  weight: number
  description: string
}

export type ChannelOption = {
  id: number
  name: string
  type: number
  models: string
  status: number
}

export type DeleteTarget =
  | {
      type: 'model-price'
      line: RouteLine
      price: RouteLineModelPrice
    }
  | {
      type: 'binding'
      line: RouteLine
      binding: RouteLineBinding
    }

export type SlotFilterValue = 'all' | 'unassigned' | number
export type LineStatusFilter =
  | 'all'
  | 'enabled'
  | 'disabled'
  | 'hidden'
  | 'exclusive'
export type LineViewMode = 'grouped' | 'table'
export type DetailSheetTab = 'prices' | 'bindings' | 'access'

export const routeLineSchema = z.object({
  slotId: z.string().trim(),
  code: z
    .string()
    .trim()
    .min(1, 'Route line code is required')
    .max(64, 'Route line code must be less than 64 characters')
    .regex(
      /^[A-Za-z0-9_.-]+$/,
      'Route line code can only contain letters, numbers, dots, underscores, and hyphens'
    ),
  name: z
    .string()
    .trim()
    .min(1, 'Route line name is required')
    .max(128, 'Route line name must be less than 128 characters'),
  description: z
    .string()
    .trim()
    .max(500, 'Description must be less than 500 characters'),
  remark: z.string().trim().max(255, 'Remark must be less than 255 characters'),
  sort: z.number().int('Sort must be an integer'),
  accessMode: z.enum(['public', 'exclusive']),
  visible: z.boolean(),
  enabled: z.boolean(),
  defaultRatio: z
    .string()
    .trim()
    .refine((value) => {
      if (value === '') return true
      const ratio = Number(value)
      return Number.isFinite(ratio) && ratio >= 0
    }, 'Default ratio must be greater than or equal to 0'),
})

export const modelPriceSchema = z
  .object({
    modelName: z
      .string()
      .trim()
      .min(1, 'Model name is required')
      .max(191, 'Model name must be less than 191 characters'),
    billingMode: z.enum(['ratio', 'per_request', 'expression']),
    ratio: z.number().min(0, 'Ratio must be greater than or equal to 0'),
    perRequestPrice: z
      .number()
      .min(0, 'Per-request price must be greater than or equal to 0'),
    priceExpression: z.string().trim(),
    description: z
      .string()
      .trim()
      .max(500, 'Description must be less than 500 characters'),
    enabled: z.boolean(),
  })
  .superRefine((values, ctx) => {
    if (
      values.billingMode === 'expression' &&
      values.priceExpression.trim() === ''
    ) {
      ctx.addIssue({
        code: 'custom',
        path: ['priceExpression'],
        message: 'Price expression is required',
      })
    }
  })

export const bindingSchema = z.object({
  channelId: z.number().int().min(1, 'Channel is required'),
  priority: z.number().int('Priority must be an integer'),
  nonStreamPriority: z
    .string()
    .trim()
    .refine((value) => {
      if (value === '') return true
      return /^-?\d+$/.test(value) && Number.isSafeInteger(Number(value))
    }, 'Priority must be an integer'),
  weight: z.number().int('Weight must be an integer'),
  description: z
    .string()
    .trim()
    .max(500, 'Description must be less than 500 characters'),
  isDefault: z.boolean(),
  enabled: z.boolean(),
})

export const routeSlotSchema = z.object({
  code: z
    .string()
    .trim()
    .min(1, 'Route slot code is required')
    .max(64, 'Route slot code must be less than 64 characters')
    .regex(
      /^[A-Za-z0-9_.-]+$/,
      'Route slot code can only contain letters, numbers, dots, underscores, and hyphens'
    ),
  name: z
    .string()
    .trim()
    .min(1, 'Route slot name is required')
    .max(128, 'Route slot name must be less than 128 characters'),
  icon: z.string().trim().max(128, 'Icon must be less than 128 characters'),
  description: z
    .string()
    .trim()
    .max(500, 'Description must be less than 500 characters'),
  defaultRouteLineId: z.string().trim(),
  remark: z.string().trim().max(255, 'Remark must be less than 255 characters'),
  sort: z.number().int('Sort must be an integer'),
  enabled: z.boolean(),
})

export type RouteLineFormValues = z.infer<typeof routeLineSchema>
export type RouteSlotFormValues = z.infer<typeof routeSlotSchema>
export type ModelPriceFormValues = z.infer<typeof modelPriceSchema>
export type BindingFormValues = z.infer<typeof bindingSchema>

export function parseDefaultRatio(value: string): number {
  const trimmed = value.trim()
  return trimmed === '' ? 1 : Number(trimmed)
}

export function parseNullableId(value: string): number | null {
  const id = Number(value)
  return Number.isFinite(id) && id > 0 ? id : null
}

export function formatDefaultRatio(value?: number | null): string {
  return typeof value === 'number' ? `${value}x` : '-'
}

export function billingModeLabel(mode: string): string {
  switch (mode) {
    case 'ratio':
      return 'Official price ratio'
    case 'per_request':
      return 'Per request'
    case 'expression':
      return 'Expression'
    default:
      return mode || 'Custom'
  }
}

export function formatModelPriceValue(price: RouteLineModelPrice): string {
  if (price.billingMode === 'ratio') return `${price.ratio ?? '-'}x`
  if (price.billingMode === 'per_request') {
    return price.perRequestPrice !== undefined
      ? String(price.perRequestPrice)
      : '-'
  }
  if (price.billingMode === 'expression') return price.priceExpression || '-'
  return '-'
}

export function splitChannelModels(models: string): string[] {
  return models
    .split(/[\s,;]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

export function getRouteLineModelSuggestions(line: RouteLine | null): string[] {
  if (!line) return []

  const seen = new Set<string>()
  for (const binding of line.bindings) {
    for (const model of splitChannelModels(binding.channelModels)) {
      seen.add(model)
    }
  }

  return [...seen].sort((a, b) => a.localeCompare(b))
}
