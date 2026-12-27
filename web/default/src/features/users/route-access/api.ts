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
  SaveUserRouteAccessPayload,
  UserRouteAccessConfig,
  UserRouteAccessConfigDTO,
} from './types'

type UserRouteAccessResponse = {
  success: boolean
  message?: string
  data?: UserRouteAccessConfigDTO
}

const silentConfig = {
  skipBusinessError: true,
  skipErrorHandler: true,
} as const

function normalizeConfig(
  dto?: UserRouteAccessConfigDTO
): UserRouteAccessConfig {
  return {
    userId: dto?.user_id ?? 0,
    isAdmin: Boolean(dto?.is_admin),
    allowedRouteLineIds: [...new Set(dto?.allowed_route_line_ids ?? [])].sort(
      (a, b) => a - b
    ),
    deniedRouteLineIds: [...new Set(dto?.denied_route_line_ids ?? [])].sort(
      (a, b) => a - b
    ),
  }
}

export async function getUserRouteAccess(
  userId: number,
  signal?: AbortSignal
): Promise<UserRouteAccessConfig> {
  const res = await api.get<UserRouteAccessResponse>(
    `/api/user/${userId}/route-access`,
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

export async function updateUserRouteAccess(
  userId: number,
  payload: SaveUserRouteAccessPayload
): Promise<UserRouteAccessConfig> {
  const res = await api.put<UserRouteAccessResponse>(
    `/api/user/${userId}/route-access`,
    payload,
    silentConfig
  )
  if (!res.data?.success) {
    throw new Error(res.data?.message || 'Request failed')
  }
  return normalizeConfig(res.data.data)
}
