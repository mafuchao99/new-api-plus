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

import { DEFAULT_RECORDS_PAGE_SIZE } from './constants'
import type {
  ApiResponse,
  RouteSwitchOptions,
  RouteSwitchRecordsParams,
  RouteSwitchRecordsResponse,
  RouteSwitchRuleInput,
  RouteSwitchRulesResponse,
  RouteSwitchSimulateRequest,
  RouteSwitchSimulateResult,
} from './types'

export async function getRouteSwitchRules(
  signal?: AbortSignal
): Promise<RouteSwitchRulesResponse> {
  const res = await api.get<ApiResponse<RouteSwitchRulesResponse>>(
    '/api/route-switch-rules/',
    {
      signal,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  if (!res.data?.success || !res.data.data) {
    throw new Error(res.data?.message || 'Failed to load route switch rules')
  }
  return {
    rules: res.data.data.rules ?? [],
    active_count: res.data.data.active_count ?? 0,
  }
}

export async function getRouteSwitchOptions(
  signal?: AbortSignal
): Promise<RouteSwitchOptions> {
  const res = await api.get<ApiResponse<RouteSwitchOptions>>(
    '/api/route-switch-rules/options',
    {
      signal,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  if (!res.data?.success || !res.data.data) {
    throw new Error(res.data?.message || 'Failed to load route switch options')
  }
  return {
    channels: res.data.data.channels ?? [],
    slots: res.data.data.slots ?? [],
    lines: res.data.data.lines ?? [],
  }
}

export async function createRouteSwitchRule(
  data: RouteSwitchRuleInput
): Promise<ApiResponse<number>> {
  const res = await api.post<ApiResponse<number>>(
    '/api/route-switch-rules/',
    data
  )
  return res.data
}

export async function updateRouteSwitchRule(
  id: number,
  data: RouteSwitchRuleInput
): Promise<ApiResponse> {
  const res = await api.put<ApiResponse>(`/api/route-switch-rules/${id}`, data)
  return res.data
}

export async function toggleRouteSwitchRule(
  id: number,
  enabled: boolean
): Promise<ApiResponse> {
  const res = await api.patch<ApiResponse>(
    `/api/route-switch-rules/${id}/enabled`,
    { enabled }
  )
  return res.data
}

export async function deleteRouteSwitchRule(id: number): Promise<ApiResponse> {
  const res = await api.delete<ApiResponse>(`/api/route-switch-rules/${id}`)
  return res.data
}

export async function getRouteSwitchRecords(
  params: RouteSwitchRecordsParams = {},
  signal?: AbortSignal
): Promise<RouteSwitchRecordsResponse> {
  const page = params.p ?? 1
  const pageSize = params.page_size ?? DEFAULT_RECORDS_PAGE_SIZE
  const queryParams: Record<string, string | number> = {
    p: page,
    page_size: pageSize,
  }
  if (params.status) {
    queryParams.status = params.status
  }
  const res = await api.get<ApiResponse<RouteSwitchRecordsResponse>>(
    '/api/route-switch-rules/records',
    {
      params: queryParams,
      signal,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  if (!res.data?.success || !res.data.data) {
    throw new Error(res.data?.message || 'Failed to load switch records')
  }
  return {
    items: res.data.data.items ?? [],
    total: res.data.data.total ?? 0,
    page: res.data.data.page ?? page,
    page_size: res.data.data.page_size ?? pageSize,
  }
}

export async function restoreRouteSwitchRecord(
  id: number
): Promise<ApiResponse> {
  const res = await api.post<ApiResponse>(
    `/api/route-switch-rules/records/${id}/restore`
  )
  return res.data
}

export async function simulateRouteSwitchRule(
  payload: RouteSwitchSimulateRequest
): Promise<ApiResponse<RouteSwitchSimulateResult>> {
  const res = await api.post<ApiResponse<RouteSwitchSimulateResult>>(
    '/api/route-switch-rules/simulate',
    payload
  )
  return res.data
}
