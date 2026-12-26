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
import { formatLatency } from '@/features/performance-metrics/lib/format'
import type { LatencyPercentiles } from '@/features/performance-metrics/types'

import type { LatencyStatMode } from '../types'

export type LatencyDiagnosisKind = 'tail_skew' | 'consistently_slow' | 'healthy'

export type LatencyDiagnosis = {
  kind: LatencyDiagnosisKind
  meanToMedianRatio: number
  matchedMeanMs: number
}

export type ResolvedLatencyValue = {
  ms: number | null
  overflow: boolean
}

export function getLatencyStatLabelKey(mode: LatencyStatMode): string {
  switch (mode) {
    case 'p50':
      return 'P50'
    case 'p90':
      return 'P90'
    case 'p99':
      return 'P99'
    case 'avg':
      return 'Avg'
  }
}

/**
 * Resolves the latency value for the selected statistical mode without silently
 * substituting averages when percentile data is unavailable.
 */
export function resolveLatencyValue(
  avgMs: number,
  percentiles: LatencyPercentiles | undefined,
  mode: LatencyStatMode
): ResolvedLatencyValue {
  if (mode === 'avg') {
    return {
      ms: Number.isFinite(avgMs) && avgMs > 0 ? avgMs : null,
      overflow: false,
    }
  }
  if (!percentiles) {
    return { ms: null, overflow: false }
  }
  switch (mode) {
    case 'p50':
      return {
        ms: percentiles.p50_ms > 0 ? percentiles.p50_ms : null,
        overflow: Boolean(percentiles.p50_overflow),
      }
    case 'p90':
      return {
        ms: percentiles.p90_ms > 0 ? percentiles.p90_ms : null,
        overflow: Boolean(percentiles.p90_overflow),
      }
    case 'p99':
      return {
        ms: percentiles.p99_ms > 0 ? percentiles.p99_ms : null,
        overflow: Boolean(percentiles.p99_overflow),
      }
  }
}

export function formatPercentileValue(
  ms: number | null | undefined,
  overflow?: boolean
): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms) || ms <= 0) {
    return '—'
  }
  if (overflow) {
    return `>${formatLatency(ms)}`
  }
  return formatLatency(ms)
}

/**
 * Compares the matched success-only histogram mean against its median to avoid
 * population mismatch from failed requests or legacy rows without histograms.
 * Suppressed when the median itself is right-censored (>120s).
 */
export function diagnoseLatencyDistribution(
  percentiles: LatencyPercentiles | undefined
): LatencyDiagnosis | null {
  if (
    !percentiles ||
    percentiles.p50_overflow ||
    percentiles.p50_ms <= 0 ||
    !percentiles.mean_ms ||
    percentiles.mean_ms <= 0
  ) {
    return null
  }
  const ratio = Number((percentiles.mean_ms / percentiles.p50_ms).toFixed(2))
  if (ratio >= 1.8) {
    return {
      kind: 'tail_skew',
      meanToMedianRatio: ratio,
      matchedMeanMs: percentiles.mean_ms,
    }
  }
  if (percentiles.p50_ms >= 9_000) {
    return {
      kind: 'consistently_slow',
      meanToMedianRatio: ratio,
      matchedMeanMs: percentiles.mean_ms,
    }
  }
  return {
    kind: 'healthy',
    meanToMedianRatio: ratio,
    matchedMeanMs: percentiles.mean_ms,
  }
}
