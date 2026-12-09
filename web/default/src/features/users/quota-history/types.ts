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

export type QuotaHistoryScope = 'admin' | 'self'

export type QuotaAdjustmentAction =
  | 'user.quota_add'
  | 'user.quota_subtract'
  | 'user.quota_override'

export type QuotaHistoryRangePreset = 'all' | '7d' | '30d' | '90d'

export interface QuotaAdjustmentUserContext {
  id: number
  username: string
  group?: string
  quota: number
  used_quota: number
}

export interface QuotaAdjustmentRecord {
  id: number
  created_at: number
  user_id: number
  username: string
  action: QuotaAdjustmentAction
  /** Signed quota delta in internal quota units (500,000 units = $1). */
  delta_quota: number
  /** Only populated for `user.quota_override`. */
  from_quota?: number
  /** Only populated for `user.quota_override`. */
  to_quota?: number
  admin_id?: number
  admin_username?: string
  admin_role?: number
  auth_method?: string
  ip?: string
  raw_content: string
}

export interface QuotaAdjustmentSummary {
  total_added_quota: number
  add_count: number
  total_subtracted_quota: number
  subtract_count: number
  override_net_quota: number
  override_count: number
  net_quota: number
  total_count: number
  operator_count?: number
}

export interface QuotaAdjustmentResult {
  items: QuotaAdjustmentRecord[]
  summary: QuotaAdjustmentSummary
  operators?: string[]
}

export interface QuotaAdjustmentQueryParams {
  userId?: number
  username?: string
  startTimestamp?: number
  endTimestamp?: number
  action?: '' | QuotaAdjustmentAction
  adminUsername?: string
}

export interface QuotaHistoryFilterState {
  action: 'all' | QuotaAdjustmentAction
  range: QuotaHistoryRangePreset
  operator: string
  username: string
}
