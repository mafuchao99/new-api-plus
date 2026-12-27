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
import axios from 'axios'

import { api } from '@/lib/api'

import type {
  ApiRouteLine,
  ApiRouteSlot,
  ChannelOption,
  RouteLine,
  RouteLineAccessConfig,
  RouteLineAccessMode,
  RouteLineAccessUser,
  RouteLinePayload,
  RouteSlot,
  RouteSlotPayload,
  SaveBindingPayload,
  SaveModelPricePayload,
  SaveRouteLineAccessPayload,
} from './types'

type RouteLinesResponse = {
  success: boolean
  message?: string
  data?: {
    items?: ApiRouteLine[]
    total?: number
  }
}

type RouteSlotsResponse = {
  success: boolean
  message?: string
  data?: {
    items?: ApiRouteSlot[]
    total?: number
  }
}

type RouteLineResponse = {
  success: boolean
  message?: string
  data?: ApiRouteLine
}

type RouteSlotResponse = {
  success: boolean
  message?: string
  data?: ApiRouteSlot
}

type ChannelsResponse = {
  success: boolean
  message?: string
  data?: {
    items?: ChannelOption[]
  }
}

type RouteLineAccessResponse = {
  success: boolean
  message?: string
  data?: {
    route_line_id: number
    access_mode: RouteLineAccessMode
    access_type: 'allow' | 'deny'
    users?: RouteLineAccessUser[]
  }
}

type ApiMutationResponse = {
  success: boolean
  message?: string
  data?: unknown
}

const silentConfig = {
  skipBusinessError: true,
  skipErrorHandler: true,
} as const

export function getApiErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError<{ message?: string }>(error)) {
    const serverMessage = error.response?.data?.message
    if (typeof serverMessage === 'string' && serverMessage.trim() !== '') {
      return serverMessage
    }
  }
  if (error instanceof Error && error.message.trim() !== '') {
    return error.message
  }
  return fallback
}

function normalizeRouteLine(line: ApiRouteLine): RouteLine {
  return {
    id: line.id,
    slotId: line.slot_id,
    slot: line.slot ?? null,
    code: line.code,
    name: line.name,
    description: line.description,
    defaultRatio: line.default_ratio ?? 1,
    accessMode: line.access_mode === 'exclusive' ? 'exclusive' : 'public',
    allowedUserCount: line.allowed_user_count ?? 0,
    deniedUserCount: line.denied_user_count ?? 0,
    visible: line.visible,
    enabled: line.enabled,
    sort: line.sort,
    remark: line.remark,
    modelPrices: (line.model_prices ?? []).map((price) => ({
      id: price.id,
      modelName: price.model_name,
      billingMode: price.billing_mode,
      ratio: price.ratio,
      perRequestPrice: price.per_request_price,
      priceExpression: price.price_expression,
      description: price.description,
      enabled: price.enabled,
    })),
    bindings: (line.bindings ?? []).map((binding) => ({
      id: binding.id,
      channelId: binding.channel_id,
      channelName: binding.channel?.name || `#${binding.channel_id}`,
      channelType:
        binding.channel?.type_name || String(binding.channel?.type ?? ''),
      channelModels: binding.channel?.models || '',
      description: binding.description,
      isDefault: binding.is_default ?? false,
      enabled: binding.enabled,
      priority: binding.priority,
      nonStreamPriority: binding.non_stream_priority ?? null,
      weight: binding.weight,
    })),
  }
}

function normalizeRouteSlot(slot: ApiRouteSlot): RouteSlot {
  return {
    id: slot.id,
    code: slot.code,
    name: slot.name,
    icon: slot.icon ?? '',
    description: slot.description,
    defaultRouteLineId: slot.default_route_line_id,
    enabled: slot.enabled,
    sort: slot.sort,
    remark: slot.remark,
  }
}

export async function fetchRouteLines(
  signal?: AbortSignal
): Promise<RouteLine[]> {
  const res = await api.get<RouteLinesResponse>('/api/route-lines/', {
    signal,
    ...silentConfig,
  })
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return (res.data.data?.items ?? []).map(normalizeRouteLine)
}

export async function fetchRouteSlots(
  signal?: AbortSignal
): Promise<RouteSlot[]> {
  const res = await api.get<RouteSlotsResponse>('/api/route-lines/slots', {
    signal,
    ...silentConfig,
  })
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return (res.data.data?.items ?? []).map(normalizeRouteSlot)
}

export async function createRouteSlot(payload: RouteSlotPayload) {
  const res = await api.post<RouteSlotResponse>(
    '/api/route-lines/slots',
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function updateRouteSlot(id: number, payload: RouteSlotPayload) {
  const res = await api.put<RouteSlotResponse>(
    `/api/route-lines/slots/${id}`,
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function setRouteSlotDefaultLine(
  slotId: number,
  defaultRouteLineId: number | null
) {
  const res = await api.patch<RouteSlotResponse>(
    `/api/route-lines/slots/${slotId}/default-route-line`,
    { default_route_line_id: defaultRouteLineId },
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function createRouteLine(payload: RouteLinePayload) {
  const res = await api.post<RouteLineResponse>(
    '/api/route-lines/',
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function updateRouteLine(id: number, payload: RouteLinePayload) {
  const res = await api.put<RouteLineResponse>(
    `/api/route-lines/${id}`,
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function setRouteLineEnabled(id: number, enabled: boolean) {
  const res = await api.patch<RouteLineResponse>(
    `/api/route-lines/${id}/enabled`,
    { enabled },
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function saveModelPrice(
  routeLineId: number,
  payload: SaveModelPricePayload
) {
  const res = await api.post<ApiMutationResponse>(
    `/api/route-lines/${routeLineId}/model-prices`,
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function deleteModelPrice(routeLineId: number, priceId: number) {
  const res = await api.delete<ApiMutationResponse>(
    `/api/route-lines/${routeLineId}/model-prices/${priceId}`,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function saveBinding(
  routeLineId: number,
  payload: SaveBindingPayload
) {
  const res = await api.post<ApiMutationResponse>(
    `/api/route-lines/${routeLineId}/bindings`,
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function deleteBinding(routeLineId: number, bindingId: number) {
  const res = await api.delete<ApiMutationResponse>(
    `/api/route-lines/${routeLineId}/bindings/${bindingId}`,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data
}

export async function fetchChannels(
  signal?: AbortSignal
): Promise<ChannelOption[]> {
  const res = await api.get<ChannelsResponse>('/api/channel/', {
    params: { p: 1, page_size: 1000, status: -1 },
    signal,
    ...silentConfig,
  })
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return res.data.data?.items ?? []
}

export async function fetchRouteLineAccess(
  routeLineId: number,
  signal?: AbortSignal
): Promise<RouteLineAccessConfig> {
  const res = await api.get<RouteLineAccessResponse>(
    `/api/route-lines/${routeLineId}/access`,
    {
      signal,
      ...silentConfig,
    }
  )
  if (!res.data?.success || !res.data.data) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return {
    routeLineId: res.data.data.route_line_id,
    accessMode:
      res.data.data.access_mode === 'exclusive' ? 'exclusive' : 'public',
    accessType: res.data.data.access_type === 'allow' ? 'allow' : 'deny',
    users: res.data.data.users ?? [],
  }
}

export async function updateRouteLineAccess(
  routeLineId: number,
  payload: SaveRouteLineAccessPayload
): Promise<RouteLineAccessConfig> {
  const res = await api.put<RouteLineAccessResponse>(
    `/api/route-lines/${routeLineId}/access`,
    payload,
    silentConfig
  )
  if (!res.data?.success || !res.data.data) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return {
    routeLineId: res.data.data.route_line_id,
    accessMode:
      res.data.data.access_mode === 'exclusive' ? 'exclusive' : 'public',
    accessType: res.data.data.access_type === 'allow' ? 'allow' : 'deny',
    users: res.data.data.users ?? [],
  }
}
