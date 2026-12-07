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
import dayjs from 'dayjs'
import { z } from 'zod'

import {
  RESTORE_MINUTES_DEFAULT,
  RESTORE_MINUTES_MAX,
  RESTORE_MINUTES_MIN,
  THRESHOLD_DEFAULT,
  THRESHOLD_MAX,
  THRESHOLD_MIN,
  WINDOW_SECONDS_DEFAULT,
  WINDOW_SECONDS_MAX,
  WINDOW_SECONDS_MIN,
} from '../constants'
import type {
  RouteSwitchLineOption,
  RouteSwitchOptions,
  RouteSwitchRule,
  RouteSwitchRuleInput,
} from '../types'

export const routeSwitchRuleFormSchema = z
  .object({
    name: z
      .string()
      .trim()
      .min(1, 'Rule name is required')
      .max(64, 'Rule name must be 64 characters or less'),
    channel_id: z.number().int().nonnegative(),
    source_line_id: z.number().int().nonnegative(),
    request_type: z.enum(['non_stream', 'stream', 'all']),
    window_seconds: z
      .number()
      .int()
      .min(WINDOW_SECONDS_MIN, 'Window must be between 10 and 600 seconds')
      .max(WINDOW_SECONDS_MAX, 'Window must be between 10 and 600 seconds'),
    threshold: z
      .number()
      .int()
      .min(THRESHOLD_MIN, 'Threshold must be between 1 and 500 requests')
      .max(THRESHOLD_MAX, 'Threshold must be between 1 and 500 requests'),
    route_slot_id: z
      .number()
      .int()
      .positive('Please select a target route slot'),
    target_line_id: z
      .number()
      .int()
      .positive('Please select a target route line'),
    mode: z.enum(['observe', 'auto']),
    restore_minutes: z
      .number()
      .int()
      .min(
        RESTORE_MINUTES_MIN,
        'Enter 0 for no automatic restore, or 1 to 1440 minutes'
      )
      .max(
        RESTORE_MINUTES_MAX,
        'Enter 0 for no automatic restore, or 1 to 1440 minutes'
      ),
    lock_on_switch: z.boolean(),
    enabled: z.boolean(),
  })
  .refine((rule) => rule.source_line_id > 0 || rule.channel_id > 0, {
    path: ['source_line_id'],
    message: 'Select source route line',
  })
  .refine(
    (rule) =>
      rule.source_line_id !== rule.target_line_id || rule.target_line_id === 0,
    {
      path: ['target_line_id'],
      message: 'Choose different source and target lines',
    }
  )

export type RouteSwitchRuleFormValues = z.infer<
  typeof routeSwitchRuleFormSchema
>

export function getLinesForSlot(
  lines: RouteSwitchLineOption[],
  slotId: number
): RouteSwitchLineOption[] {
  if (!Number.isFinite(slotId) || slotId <= 0) return []
  return lines.filter((line) => line.slot_id === slotId)
}

export function createDefaultRuleFormValues(
  options?: RouteSwitchOptions
): RouteSwitchRuleFormValues {
  const firstSlotId = options?.slots[0]?.id ?? 0
  const matchingLines = options
    ? getLinesForSlot(options.lines, firstSlotId)
    : []
  return {
    name: '',
    channel_id: 0,
    source_line_id: matchingLines[0]?.id ?? 0,
    request_type: 'non_stream',
    window_seconds: WINDOW_SECONDS_DEFAULT,
    threshold: THRESHOLD_DEFAULT,
    route_slot_id: firstSlotId,
    target_line_id: matchingLines[1]?.id ?? 0,
    mode: 'observe',
    restore_minutes: RESTORE_MINUTES_DEFAULT,
    lock_on_switch: false,
    enabled: false,
  }
}

export function ruleToFormValues(
  rule: RouteSwitchRule
): RouteSwitchRuleFormValues {
  return {
    name: rule.name,
    channel_id: rule.channel_id,
    source_line_id: rule.source_line_id ?? 0,
    request_type: rule.request_type,
    window_seconds: rule.window_seconds,
    threshold: rule.threshold,
    route_slot_id: rule.route_slot_id,
    target_line_id: rule.target_line_id,
    mode: rule.mode,
    restore_minutes: rule.restore_minutes,
    lock_on_switch: rule.lock_on_switch ?? false,
    enabled: rule.enabled,
  }
}

export function formValuesToRuleInput(
  values: RouteSwitchRuleFormValues
): RouteSwitchRuleInput {
  return {
    name: values.name.trim(),
    channel_id: values.channel_id,
    source_line_id: values.source_line_id,
    request_type: values.request_type,
    window_seconds: values.window_seconds,
    threshold: values.threshold,
    route_slot_id: values.route_slot_id,
    target_line_id: values.target_line_id,
    mode: values.mode,
    restore_minutes: values.restore_minutes,
    lock_on_switch: values.mode === 'auto' && values.lock_on_switch,
    enabled: values.enabled,
  }
}

export function formatUnixSeconds(unixSec: number): string | null {
  if (!Number.isFinite(unixSec) || unixSec <= 0) return null
  return dayjs.unix(unixSec).format('YYYY-MM-DD HH:mm:ss')
}

export function getRemainingMinutes(
  expiresAtUnixSec: number,
  nowMs: number = Date.now()
): number | null {
  if (!Number.isFinite(expiresAtUnixSec) || expiresAtUnixSec <= 0) return null
  const remainingSeconds = expiresAtUnixSec - Math.floor(nowMs / 1000)
  if (remainingSeconds <= 0) return 0
  return Math.ceil(remainingSeconds / 60)
}

export function getSimulationMaxRange(threshold: number): number {
  const safeThreshold = Math.max(
    THRESHOLD_MIN,
    Math.min(THRESHOLD_MAX, Number.isFinite(threshold) ? threshold : 20)
  )
  return Math.max(40, Math.min(THRESHOLD_MAX * 2, safeThreshold * 2))
}

export function clampNumber(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) return min
  return Math.max(min, Math.min(max, value))
}
