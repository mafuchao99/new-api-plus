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
  SaveUserRouteRatiosPayload,
  UserRouteRatioConfig,
  UserRouteRatioConfigDTO,
} from './types'

type UserRouteRatioResponse = {
  success: boolean
  message?: string
  data?: UserRouteRatioConfigDTO
}

const silentConfig = {
  skipBusinessError: true,
  skipErrorHandler: true,
} as const

function normalizeConfig(dto?: UserRouteRatioConfigDTO): UserRouteRatioConfig {
  const lineOverrides: Record<number, number> = {}
  for (const item of dto?.line_overrides ?? []) {
    if (
      typeof item.route_line_id === 'number' &&
      item.route_line_id > 0 &&
      typeof item.ratio === 'number' &&
      Number.isFinite(item.ratio)
    ) {
      lineOverrides[item.route_line_id] = item.ratio
    }
  }
  return {
    globalRatio:
      typeof dto?.global_ratio === 'number' && Number.isFinite(dto.global_ratio)
        ? dto.global_ratio
        : null,
    lineOverrides,
    remark: dto?.remark ?? '',
  }
}

export async function getUserRouteRatios(
  userId: number,
  signal?: AbortSignal
): Promise<UserRouteRatioConfig> {
  const res = await api.get<UserRouteRatioResponse>(
    `/api/user/${userId}/route-ratios`,
    {
      signal,
      ...silentConfig,
    }
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return normalizeConfig(res.data.data)
}

export async function updateUserRouteRatios(
  userId: number,
  config: UserRouteRatioConfig
): Promise<UserRouteRatioConfig> {
  const lineOverrides = Object.entries(config.lineOverrides)
    .map(([lineId, ratio]) => ({
      route_line_id: Number(lineId),
      ratio,
    }))
    .filter((item) => item.route_line_id > 0 && Number.isFinite(item.ratio))
    .sort((a, b) => a.route_line_id - b.route_line_id)

  const payload: SaveUserRouteRatiosPayload = {
    global_ratio: config.globalRatio,
    line_overrides: lineOverrides,
    remark: config.remark.trim(),
  }

  const res = await api.put<UserRouteRatioResponse>(
    `/api/user/${userId}/route-ratios`,
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return normalizeConfig(res.data.data)
}
