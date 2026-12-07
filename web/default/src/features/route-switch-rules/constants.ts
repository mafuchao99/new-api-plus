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
import type {
  RouteSwitchMode,
  RouteSwitchRecordFilter,
  RouteSwitchRecordStatus,
  RouteSwitchRequestType,
  RouteSwitchSimulateRequestType,
} from './types'

export const WINDOW_SECONDS_MIN = 10
export const WINDOW_SECONDS_MAX = 600
export const WINDOW_SECONDS_DEFAULT = 60

export const THRESHOLD_MIN = 1
export const THRESHOLD_MAX = 500
export const THRESHOLD_DEFAULT = 20

export const RESTORE_MINUTES_MIN = 0
export const RESTORE_MINUTES_MAX = 1440
export const RESTORE_MINUTES_DEFAULT = 15

export const RESTORE_PRESET_MINUTES = [5, 15, 30, 60, 0] as const

export const DEFAULT_RECORDS_PAGE_SIZE = 20

export const ROUTE_SWITCH_QUERY_KEYS = {
  rules: ['route-switch-rules'] as const,
  options: ['route-switch-rules-options'] as const,
  records: ['route-switch-rules-records'] as const,
} as const

export const REQUEST_TYPE_OPTIONS: {
  value: RouteSwitchRequestType
  labelKey: string
  shortLabelKey: string
}[] = [
  {
    value: 'non_stream',
    labelKey: 'Non-streaming (default)',
    shortLabelKey: 'Non-streaming',
  },
  {
    value: 'all',
    labelKey: 'All requests (streaming + non-streaming)',
    shortLabelKey: 'All requests',
  },
  {
    value: 'stream',
    labelKey: 'Streaming only',
    shortLabelKey: 'Streaming',
  },
]

export const SIMULATE_REQUEST_TYPE_OPTIONS: {
  value: RouteSwitchSimulateRequestType
  labelKey: string
}[] = [
  { value: 'non_stream', labelKey: 'Non-streaming' },
  { value: 'stream', labelKey: 'Streaming' },
]

export const MODE_OPTIONS: {
  value: RouteSwitchMode
  labelKey: string
  descKey: string
}[] = [
  {
    value: 'observe',
    labelKey: 'Observe only',
    descKey:
      'Record matched hits to validate thresholds without switching routes (recommended initially)',
  },
  {
    value: 'auto',
    labelKey: 'Auto switch',
    descKey:
      'Override the target route slot immediately on match so new requests use the target line',
  },
]

export const RECORD_STATUS_FILTER_OPTIONS: {
  value: RouteSwitchRecordFilter
  labelKey: string
}[] = [
  { value: 'all', labelKey: 'All' },
  { value: 'active', labelKey: 'Active override' },
  { value: 'observed', labelKey: 'Observed' },
  { value: 'auto_restored', labelKey: 'Auto restored' },
  { value: 'manual_restored', labelKey: 'Manual restored' },
  { value: 'skipped', labelKey: 'Skipped' },
]

export const RECORD_STATUS_LABEL_KEYS: Record<RouteSwitchRecordStatus, string> =
  {
    active: 'Active override',
    observed: 'Observed · Not switched',
    auto_restored: 'Auto restored',
    manual_restored: 'Manual restored',
    skipped: 'Skipped',
  }

export const REASON_CODE_LABEL_KEYS: Record<string, string> = {
  disabled: 'Rule is currently disabled',
  request_type_mismatch: 'Request type does not match this rule',
  below_threshold: 'Request count has not reached the threshold',
  route_unavailable: 'Target route slot or route line is unavailable',
  locked: 'Token route is locked by an administrator',
  already_target: 'Token is already using the target route line',
}

export function getRequestTypeShortLabelKey(
  requestType: RouteSwitchRequestType
): string {
  const matched = REQUEST_TYPE_OPTIONS.find(
    (option) => option.value === requestType
  )
  return matched ? matched.shortLabelKey : requestType
}

export function getReasonCodeLabelKey(reason: string): string | null {
  if (!reason) return null
  return REASON_CODE_LABEL_KEYS[reason] ?? null
}
