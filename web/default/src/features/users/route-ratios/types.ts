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

export type UserRouteRatioFilterValue =
  | 'configured'
  | 'global'
  | 'line_override'
  | 'default'

export type UserRouteRatioOverrideSummary = {
  route_line_id: number
  route_line_name?: string
  route_line_default_ratio?: number
  ratio: number
}

export type UserRouteRatioSummary = {
  global_ratio?: number | null
  overrides?: UserRouteRatioOverrideSummary[]
  remark?: string
}

export type UserRouteRatioOverrideDTO = {
  route_line_id: number
  ratio: number
}

export type UserRouteRatioConfigDTO = {
  user_id: number
  global_ratio?: number | null
  line_overrides?: UserRouteRatioOverrideDTO[]
  remark?: string
}

export type SaveUserRouteRatiosPayload = {
  global_ratio: number | null
  line_overrides: UserRouteRatioOverrideDTO[]
  remark: string
}

export type UserRouteRatioConfig = {
  /** Multiplier applied to all routes unless overridden per line */
  globalRatio: number | null
  /** Per-route-line multipliers keyed by route line ID */
  lineOverrides: Record<number, number>
  /** Optional internal note for billing audit */
  remark: string
}

export type EffectiveLineRatio = {
  source: 'line' | 'global' | 'default'
  appliedFactor: number
  baseRatio: number
  effectiveRatio: number
  deltaPercent: number
}

export const RATIO_PRESETS = [0.5, 0.6, 0.8, 0.9, 1.2, 1.5] as const

export function createEmptyUserRouteRatioConfig(): UserRouteRatioConfig {
  return {
    globalRatio: null,
    lineOverrides: {},
    remark: '',
  }
}

export function roundRatio(value: number): number {
  return Math.round(value * 10000) / 10000
}

export function formatRatioNumber(value: number): string {
  return String(roundRatio(value))
}

export function computeEffectiveLineRatio(
  baseRatio: number,
  config: UserRouteRatioConfig,
  lineId: number
): EffectiveLineRatio {
  const lineValue = config.lineOverrides[lineId]
  const hasLineOverride =
    typeof lineValue === 'number' && Number.isFinite(lineValue)
  const hasGlobal =
    typeof config.globalRatio === 'number' &&
    Number.isFinite(config.globalRatio)

  let source: EffectiveLineRatio['source'] = 'default'
  let appliedFactor = 1

  if (hasLineOverride) {
    source = 'line'
    appliedFactor = lineValue
  } else if (hasGlobal && config.globalRatio !== null) {
    source = 'global'
    appliedFactor = config.globalRatio
  }

  const effectiveRatio = roundRatio(baseRatio * appliedFactor)
  const deltaPercent =
    baseRatio > 0
      ? Math.round(((effectiveRatio - baseRatio) / baseRatio) * 100)
      : 0

  return {
    source,
    appliedFactor,
    baseRatio,
    effectiveRatio,
    deltaPercent,
  }
}
