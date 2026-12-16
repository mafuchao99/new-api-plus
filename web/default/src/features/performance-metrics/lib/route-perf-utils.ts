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
import type { RoutePerfModelSummary } from '../types'

export type WeightedRoutePerfSummary = {
  requestCount: number
  successCount: number
  successRate: number
  avgTtftMs: number
  avgLatencyMs: number
  avgTps: number
}

export function aggregateRouteModels(
  rows: RoutePerfModelSummary[]
): WeightedRoutePerfSummary {
  let requestCount = 0
  let successCount = 0
  let ttftWeightedSum = 0
  let ttftWeight = 0
  let latencyWeightedSum = 0
  let latencyWeight = 0
  let tpsWeightedSum = 0
  let tpsWeight = 0

  for (const row of rows) {
    if (!row.has_data || row.request_count <= 0) continue
    const req = row.request_count
    requestCount += req
    successCount += Math.max(0, row.success_count)
    if (Number.isFinite(row.avg_ttft_ms) && row.avg_ttft_ms > 0) {
      ttftWeightedSum += row.avg_ttft_ms * req
      ttftWeight += req
    }
    if (Number.isFinite(row.avg_latency_ms) && row.avg_latency_ms > 0) {
      latencyWeightedSum += row.avg_latency_ms * req
      latencyWeight += req
    }
    if (Number.isFinite(row.avg_tps) && row.avg_tps > 0) {
      tpsWeightedSum += row.avg_tps * req
      tpsWeight += req
    }
  }

  return {
    requestCount,
    successCount,
    successRate:
      requestCount > 0 ? (successCount / requestCount) * 100 : Number.NaN,
    avgTtftMs:
      ttftWeight > 0 ? Math.round(ttftWeightedSum / ttftWeight) : Number.NaN,
    avgLatencyMs:
      latencyWeight > 0
        ? Math.round(latencyWeightedSum / latencyWeight)
        : Number.NaN,
    avgTps: tpsWeight > 0 ? tpsWeightedSum / tpsWeight : Number.NaN,
  }
}

export function formatRequestCount(count: number): string {
  if (!Number.isFinite(count) || count <= 0) return '0'
  if (count >= 1_000_000) return `${(count / 1_000_000).toFixed(1)}M`
  if (count >= 10_000) return `${(count / 1_000).toFixed(1)}K`
  return count.toLocaleString()
}
