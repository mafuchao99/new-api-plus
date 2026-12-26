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

import type { PerformanceSeriesPoint } from '@/features/performance-metrics/types'

import type { HealthTier, TimelineSlot } from '../types'

const HEALTHY_MIN = 98
const DEGRADED_MIN = 85

export function getHealthTier(
  hasData: boolean,
  successRate: number
): HealthTier {
  if (!hasData || !Number.isFinite(successRate)) {
    return 'idle'
  }
  if (successRate >= HEALTHY_MIN) return 'healthy'
  if (successRate >= DEGRADED_MIN) return 'degraded'
  return 'down'
}

export function getHealthTierDotClass(tier: HealthTier): string {
  switch (tier) {
    case 'healthy':
      return 'bg-emerald-500'
    case 'degraded':
      return 'bg-amber-500'
    case 'down':
      return 'bg-red-500'
    case 'idle':
      return 'bg-muted-foreground/40'
  }
}

export function getHealthTierBadgeClass(tier: HealthTier): string {
  switch (tier) {
    case 'healthy':
      return 'border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
    case 'degraded':
      return 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
    case 'down':
      return 'border-red-500/25 bg-red-500/10 text-red-700 dark:text-red-300'
    case 'idle':
      return 'border-border bg-muted/60 text-muted-foreground'
  }
}

export function getHealthTierLabelKey(tier: HealthTier): string {
  switch (tier) {
    case 'healthy':
      return 'Healthy'
    case 'degraded':
      return 'Degraded'
    case 'down':
      return 'Unhealthy'
    case 'idle':
      return 'Idle'
  }
}

export function inferModelFamily(modelName: string): string {
  const lower = modelName.toLowerCase()
  if (
    lower.startsWith('gpt-') ||
    lower.startsWith('o1') ||
    lower.startsWith('o3') ||
    lower.startsWith('o4') ||
    lower.includes('codex')
  ) {
    return 'OpenAI'
  }
  if (lower.includes('claude')) return 'Claude'
  if (lower.includes('deepseek')) return 'DeepSeek'
  if (lower.includes('gemini') || lower.includes('imagen')) return 'Gemini'
  if (lower.includes('grok')) return 'Grok'
  if (lower.includes('kimi') || lower.includes('moonshot')) return 'Kimi'
  if (lower.includes('glm')) return 'GLM'
  if (
    lower.includes('flux') ||
    lower.includes('jimeng') ||
    lower.includes('image') ||
    lower.includes('banana') ||
    lower.includes('midjourney') ||
    lower.includes('seedream')
  ) {
    return 'Image'
  }
  return 'Other'
}

export function getBucketBarColorClass(
  hasData: boolean,
  successRate: number
): string {
  if (!hasData || !Number.isFinite(successRate)) {
    return 'bg-muted-foreground/20'
  }
  if (successRate >= 99.5) return 'bg-emerald-500'
  if (successRate >= 98) return 'bg-emerald-400'
  if (successRate >= 90) return 'bg-amber-400'
  if (successRate >= 70) return 'bg-amber-500'
  return 'bg-red-500'
}

export function formatBucketTimestamp(ts: number, hours: number): string {
  const d = dayjs.unix(ts)
  if (hours > 24) {
    return d.format('MM-DD HH:mm')
  }
  return d.format('HH:mm')
}

function getTimelineSlotCount(hours: number): number {
  if (hours <= 6) return 6
  if (hours <= 24) return 24
  if (hours <= 72) return 24
  return 28
}

export function buildTimelineSlots(
  series: PerformanceSeriesPoint[],
  hours: number
): TimelineSlot[] {
  const slotCount = getTimelineSlotCount(hours)
  const slotSeconds = Math.max(3600, Math.round((hours * 3600) / slotCount))
  const nowSec = Math.floor(Date.now() / 1000)
  const latestDataTs = series.reduce((maxTs, pt) => Math.max(maxTs, pt.ts), 0)
  const anchorSec = Math.max(nowSec, latestDataTs)
  const endSlotStart = anchorSec - (anchorSec % slotSeconds)
  const startSlotStart = endSlotStart - (slotCount - 1) * slotSeconds

  const buckets = new Map<number, PerformanceSeriesPoint[]>()
  for (const pt of series) {
    if (pt.ts < startSlotStart) continue
    const idx = Math.floor((pt.ts - startSlotStart) / slotSeconds)
    if (idx < 0 || idx >= slotCount) continue
    const list = buckets.get(idx) ?? []
    list.push(pt)
    buckets.set(idx, list)
  }

  const slots: TimelineSlot[] = []
  for (let i = 0; i < slotCount; i += 1) {
    const slotTs = startSlotStart + i * slotSeconds
    const label = formatBucketTimestamp(slotTs, hours)
    const points = buckets.get(i)

    if (!points || points.length === 0) {
      slots.push({
        key: `slot-${slotTs}`,
        label,
        hasData: false,
        successRate: Number.NaN,
        avgTtftMs: 0,
        avgLatencyMs: 0,
        avgTps: 0,
      })
      continue
    }

    let rateSum = 0
    let ttftSum = 0
    let ttftCount = 0
    let latencySum = 0
    let latencyCount = 0
    let tpsSum = 0
    let tpsCount = 0

    for (const pt of points) {
      rateSum += pt.success_rate
      if (pt.avg_ttft_ms > 0) {
        ttftSum += pt.avg_ttft_ms
        ttftCount += 1
      }
      if (pt.avg_latency_ms > 0) {
        latencySum += pt.avg_latency_ms
        latencyCount += 1
      }
      if (pt.avg_tps > 0) {
        tpsSum += pt.avg_tps
        tpsCount += 1
      }
    }

    // Percentiles are non-additive across multiple time buckets; only expose
    // slot-level percentiles when a timeline slot maps 1:1 to a backend bucket.
    const singlePoint = points.length === 1 ? points[0] : null

    slots.push({
      key: `slot-${slotTs}`,
      label,
      hasData: true,
      successRate: Number((rateSum / points.length).toFixed(2)),
      avgTtftMs: ttftCount > 0 ? Math.round(ttftSum / ttftCount) : 0,
      avgLatencyMs:
        latencyCount > 0 ? Math.round(latencySum / latencyCount) : 0,
      avgTps: tpsCount > 0 ? Number((tpsSum / tpsCount).toFixed(1)) : 0,
      ttftPercentiles: singlePoint?.ttft_percentiles,
      latencyPercentiles: singlePoint?.latency_percentiles,
    })
  }

  return slots
}
