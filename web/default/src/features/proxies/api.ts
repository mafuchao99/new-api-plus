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

import type {
  ApiResponse,
  ProxyBatchImportInput,
  ProxyBatchImportResult,
  ProxyBatchProbeSummary,
  ProxyBoundChannelSummary,
  ProxyNode,
  ProxyOptionsResponse,
  ProxyPool,
  ProxyPoolUpsertInput,
  ProxyQualityResult,
  ProxyTestResult,
  ProxyUpsertInput,
} from './types'

export async function getProxies(signal?: AbortSignal): Promise<ProxyNode[]> {
  const res = await api.get<ApiResponse<ProxyNode[]>>('/api/proxy/', {
    signal,
    skipBusinessError: true,
    skipErrorHandler: true,
  })
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Failed to load proxies')
  }
  return res.data.data ?? []
}

export async function getProxyOptions(
  signal?: AbortSignal
): Promise<ProxyOptionsResponse> {
  const res = await api.get<ApiResponse<ProxyOptionsResponse>>(
    '/api/proxy/options',
    {
      signal,
      skipBusinessError: true,
      skipErrorHandler: true,
    }
  )
  if (!res.data?.success || !res.data.data) {
    throw new Error(res.data?.message || 'Failed to load proxy options')
  }
  return {
    proxies: res.data.data.proxies ?? [],
    pools: res.data.data.pools ?? [],
  }
}

export async function createProxy(
  data: ProxyUpsertInput
): Promise<ApiResponse<ProxyNode>> {
  const res = await api.post<ApiResponse<ProxyNode>>('/api/proxy/', data)
  return res.data
}

export async function batchImportProxies(
  data: ProxyBatchImportInput
): Promise<ApiResponse<ProxyBatchImportResult>> {
  const res = await api.post<ApiResponse<ProxyBatchImportResult>>(
    '/api/proxy/batch',
    data
  )
  return res.data
}

export async function updateProxy(
  id: number,
  data: ProxyUpsertInput
): Promise<ApiResponse<ProxyNode>> {
  const res = await api.put<ApiResponse<ProxyNode>>(`/api/proxy/${id}`, data)
  return res.data
}

export async function updateProxyStatus(
  id: number,
  status: number
): Promise<ApiResponse> {
  const res = await api.patch<ApiResponse>(`/api/proxy/${id}/status`, {
    status,
  })
  return res.data
}

export async function deleteProxy(id: number): Promise<ApiResponse> {
  const res = await api.delete<ApiResponse>(`/api/proxy/${id}`)
  return res.data
}

export async function testProxy(
  id: number
): Promise<ApiResponse<ProxyTestResult>> {
  const res = await api.post<ApiResponse<ProxyTestResult>>(
    `/api/proxy/${id}/test`
  )
  return res.data
}

export async function checkProxyQuality(
  id: number
): Promise<ApiResponse<ProxyQualityResult>> {
  const res = await api.post<ApiResponse<ProxyQualityResult>>(
    `/api/proxy/${id}/quality-check`
  )
  return res.data
}

export async function batchTestProxies(
  ids?: number[]
): Promise<ApiResponse<ProxyBatchProbeSummary>> {
  const res = await api.post<ApiResponse<ProxyBatchProbeSummary>>(
    '/api/proxy/batch-test',
    { ids: ids ?? [] }
  )
  return res.data
}

export async function resetProxyCooldown(id: number): Promise<ApiResponse> {
  const res = await api.post<ApiResponse>(`/api/proxy/${id}/reset-cooldown`)
  return res.data
}

export async function getProxyBoundChannels(
  id: number,
  signal?: AbortSignal
): Promise<ProxyBoundChannelSummary[]> {
  const res = await api.get<ApiResponse<ProxyBoundChannelSummary[]>>(
    `/api/proxy/${id}/channels`,
    { signal }
  )
  return res.data?.data ?? []
}

export async function getProxyPools(signal?: AbortSignal): Promise<ProxyPool[]> {
  const res = await api.get<ApiResponse<ProxyPool[]>>('/api/proxy-pool/', {
    signal,
    skipBusinessError: true,
    skipErrorHandler: true,
  })
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Failed to load proxy pools')
  }
  return res.data.data ?? []
}

export async function createProxyPool(
  data: ProxyPoolUpsertInput
): Promise<ApiResponse<ProxyPool>> {
  const res = await api.post<ApiResponse<ProxyPool>>('/api/proxy-pool/', data)
  return res.data
}

export async function updateProxyPool(
  id: number,
  data: ProxyPoolUpsertInput
): Promise<ApiResponse<ProxyPool>> {
  const res = await api.put<ApiResponse<ProxyPool>>(
    `/api/proxy-pool/${id}`,
    data
  )
  return res.data
}

export async function updateProxyPoolStatus(
  id: number,
  status: number
): Promise<ApiResponse> {
  const res = await api.patch<ApiResponse>(`/api/proxy-pool/${id}/status`, {
    status,
  })
  return res.data
}

export async function deleteProxyPool(id: number): Promise<ApiResponse> {
  const res = await api.delete<ApiResponse>(`/api/proxy-pool/${id}`)
  return res.data
}

export async function resetProxyPoolCooldowns(id: number): Promise<ApiResponse> {
  const res = await api.post<ApiResponse>(
    `/api/proxy-pool/${id}/reset-cooldown`
  )
  return res.data
}

export async function getProxyPoolBoundChannels(
  id: number,
  signal?: AbortSignal
): Promise<ProxyBoundChannelSummary[]> {
  const res = await api.get<ApiResponse<ProxyBoundChannelSummary[]>>(
    `/api/proxy-pool/${id}/channels`,
    { signal }
  )
  return res.data?.data ?? []
}
