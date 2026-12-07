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
export type ApiResponse<T = unknown> = {
  success: boolean
  message?: string
  data?: T
}

export type RouteSwitchRequestType = 'non_stream' | 'stream' | 'all'

export type RouteSwitchSimulateRequestType = 'non_stream' | 'stream'

export type RouteSwitchMode = 'observe' | 'auto'

export type RouteSwitchRecordStatus =
  | 'active'
  | 'observed'
  | 'auto_restored'
  | 'manual_restored'
  | 'skipped'

export type RouteSwitchRecordFilter = 'all' | RouteSwitchRecordStatus

export type RouteSwitchSimulateOutcome =
  | 'no_match'
  | 'observed'
  | 'would_switch'

export type RouteSwitchRuleInput = {
  name: string
  channel_id: number
  source_line_id: number
  request_type: RouteSwitchRequestType
  window_seconds: number
  threshold: number
  route_slot_id: number
  target_line_id: number
  mode: RouteSwitchMode
  restore_minutes: number
  lock_on_switch: boolean
  enabled: boolean
}

export type RouteSwitchRule = RouteSwitchRuleInput & {
  id: number
  channel_name: string
  source_line_name: string
  slot_name: string
  target_line_name: string
  hits_24h: number
  last_hit_at: number
  active_count: number
}

export type RouteSwitchRulesResponse = {
  rules: RouteSwitchRule[]
  active_count: number
}

export type RouteSwitchChannelOption = {
  id: number
  name: string
}

export type RouteSwitchSlotOption = {
  id: number
  name: string
}

export type RouteSwitchLineOption = {
  id: number
  slot_id: number
  name: string
}

export type RouteSwitchOptions = {
  channels: RouteSwitchChannelOption[]
  slots: RouteSwitchSlotOption[]
  lines: RouteSwitchLineOption[]
}

export type RouteSwitchRecord = {
  id: number
  rule_id: number
  rule_name: string
  token_id: number
  token_name: string
  channel_name: string
  slot_name: string
  from_line_name: string
  to_line_name: string
  observed_count: number
  threshold: number
  window_seconds: number
  request_type: RouteSwitchRequestType
  mode: RouteSwitchMode
  lock_on_switch: boolean
  status: RouteSwitchRecordStatus
  created_at: number
  expires_at: number
  restored_at: number
  reason: string
}

export type RouteSwitchRecordsParams = {
  p?: number
  page_size?: number
  status?: RouteSwitchRecordStatus
}

export type RouteSwitchRecordsResponse = {
  items: RouteSwitchRecord[]
  total: number
  page: number
  page_size: number
}

export type RouteSwitchSimulateRequest = {
  rule_id?: number
  rule?: RouteSwitchRuleInput
  count: number
  request_type: RouteSwitchSimulateRequestType
}

export type RouteSwitchSimulateResult = {
  matched: boolean
  outcome: RouteSwitchSimulateOutcome
  reason: string
}
