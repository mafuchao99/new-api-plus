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
import type { LatencyPercentiles } from '@/features/performance-metrics/types'

export type TimeWindow = '6h' | '24h' | '3d' | '7d'

export const TIME_WINDOW_HOURS: Record<TimeWindow, number> = {
  '6h': 6,
  '24h': 24,
  '3d': 72,
  '7d': 168,
}

export type LatencyStatMode = 'p50' | 'p90' | 'p99' | 'avg'

export type HealthTier = 'healthy' | 'degraded' | 'down' | 'idle'

export type RouteFilterStatus = 'all' | 'issues' | 'healthy'

export type RouteSortMode = 'issues' | 'name'

export type ModelHealthFilter = 'all' | 'down' | 'degraded' | 'healthy'

export type ModelSortMode =
  | 'success_asc'
  | 'tps_desc'
  | 'ttft_desc'
  | 'name_asc'

export type TimelineSlot = {
  key: string
  label: string
  hasData: boolean
  successRate: number
  avgTtftMs: number
  avgLatencyMs: number
  avgTps: number
  ttftPercentiles?: LatencyPercentiles
  latencyPercentiles?: LatencyPercentiles
}
