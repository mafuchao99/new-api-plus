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
import { Star } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type {
  RoutePerfOverviewSummary,
  RoutePerfSummary,
} from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import {
  buildTimelineSlots,
  getBucketBarColorClass,
  getHealthTier,
  getHealthTierBadgeClass,
  getHealthTierLabelKey,
} from '../lib/health-status'
import { TIME_WINDOW_HOURS, type TimeWindow } from '../types'

type RouteAvailabilityStripProps = {
  route: RoutePerfSummary | null
  overview: RoutePerfOverviewSummary | null
  totalModelsCount: number
  window: TimeWindow
}

export function RouteAvailabilityStrip(props: RouteAvailabilityStripProps) {
  const { t } = useTranslation()
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null)

  const hours = TIME_WINDOW_HOURS[props.window]
  const routeSeries = props.route?.series
  const overviewSeries = props.overview?.series

  const slots = useMemo(
    () => buildTimelineSlots(routeSeries ?? overviewSeries ?? [], hours),
    [routeSeries, overviewSeries, hours]
  )

  const hasData = props.route
    ? props.route.has_data
    : Boolean(props.overview?.has_data)
  const successRate = props.route
    ? props.route.success_rate
    : (props.overview?.success_rate ?? Number.NaN)
  const avgTtftMs = props.route
    ? props.route.avg_ttft_ms
    : (props.overview?.avg_ttft_ms ?? 0)
  const avgLatencyMs = props.route
    ? props.route.avg_latency_ms
    : (props.overview?.avg_latency_ms ?? 0)
  const avgTps = props.route
    ? props.route.avg_tps
    : (props.overview?.avg_tps ?? 0)
  const modelCount = props.route
    ? props.route.models.length
    : props.totalModelsCount

  const tier = getHealthTier(hasData, successRate)
  const activeSlot =
    hoveredIdx !== null && slots[hoveredIdx] ? slots[hoveredIdx] : null

  return (
    <div className='bg-card space-y-3 rounded-xl border p-4 shadow-xs'>
      <div className='flex flex-wrap items-start justify-between gap-3'>
        <div className='min-w-0 space-y-1'>
          <div className='flex flex-wrap items-center gap-2'>
            <h3 className='truncate text-base font-semibold tracking-tight'>
              {props.route ? props.route.route_line_name : t('All routes')}
            </h3>
            <Badge
              variant='outline'
              className={cn(
                'h-5 px-2 text-[11px]',
                getHealthTierBadgeClass(tier)
              )}
            >
              {t(getHealthTierLabelKey(tier))}
            </Badge>
            {props.route?.is_default && (
              <Badge
                variant='secondary'
                className='h-5 gap-1 bg-amber-500/12 px-1.5 text-[10.5px] text-amber-700 dark:text-amber-300'
              >
                <Star className='size-2.5 fill-current' aria-hidden='true' />
                {t('Default')}
              </Badge>
            )}
          </div>
          <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums'>
            <span>
              {t('Models')}:{' '}
              <strong className='text-foreground font-mono font-medium'>
                {modelCount}
              </strong>
            </span>
            <span>
              {t('TTFT')}:{' '}
              <strong className='text-foreground font-mono font-medium'>
                {formatLatency(avgTtftMs)}
              </strong>
            </span>
            <span>
              {t('Avg Latency')}:{' '}
              <strong className='text-foreground font-mono font-medium'>
                {formatLatency(avgLatencyMs)}
              </strong>
            </span>
            <span>
              {t('TPS')}:{' '}
              <strong className='text-foreground font-mono font-medium'>
                {formatThroughput(avgTps)}
              </strong>
            </span>
          </div>
        </div>

        <div className='text-right'>
          <div
            className={cn(
              'font-mono text-xl font-semibold tracking-tight tabular-nums',
              tier === 'idle'
                ? 'text-muted-foreground'
                : getSuccessRateTextClass(successRate)
            )}
          >
            {tier === 'idle' ? '—' : formatUptimePct(successRate)}
          </div>
          <div className='text-muted-foreground text-[11px]'>
            {t('Success rate')} ({props.window})
          </div>
        </div>
      </div>

      <div className='space-y-1.5'>
        <div className='flex min-h-4 flex-wrap items-center justify-between gap-2 text-[11px]'>
          <span className='text-muted-foreground font-medium'>
            {t('Availability Timeline')}
          </span>
          {activeSlot ? (
            <span className='text-foreground flex flex-wrap items-center gap-2 font-mono tabular-nums'>
              <span className='text-muted-foreground'>{activeSlot.label}</span>
              <span
                className={cn(
                  'font-semibold',
                  activeSlot.hasData
                    ? getSuccessRateTextClass(activeSlot.successRate)
                    : 'text-muted-foreground'
                )}
              >
                {activeSlot.hasData
                  ? `${activeSlot.successRate.toFixed(1)}%`
                  : t('No traffic')}
              </span>
              {activeSlot.avgTtftMs > 0 && (
                <span>TTFT {formatLatency(activeSlot.avgTtftMs)}</span>
              )}
              {activeSlot.avgLatencyMs > 0 && (
                <span>
                  {t('Avg Latency')} {formatLatency(activeSlot.avgLatencyMs)}
                </span>
              )}
              {activeSlot.avgTps > 0 && (
                <span>{formatThroughput(activeSlot.avgTps)}</span>
              )}
            </span>
          ) : (
            <span className='text-muted-foreground'>
              {t('Hover any bar to inspect interval metrics')}
            </span>
          )}
        </div>

        <div
          className='flex h-7 items-stretch gap-1'
          onMouseLeave={() => setHoveredIdx(null)}
        >
          {slots.map((slot, index) => (
            <button
              key={slot.key}
              type='button'
              aria-label={`${slot.label}: ${
                slot.hasData
                  ? `${slot.successRate.toFixed(1)}%`
                  : t('No traffic')
              }`}
              onMouseEnter={() => setHoveredIdx(index)}
              onFocus={() => setHoveredIdx(index)}
              onBlur={() => setHoveredIdx(null)}
              className={cn(
                'flex-1 rounded-[3px] transition-all outline-none',
                getBucketBarColorClass(slot.hasData, slot.successRate),
                hoveredIdx === index
                  ? 'ring-foreground/30 scale-y-110 opacity-100 ring-2'
                  : 'opacity-85 hover:opacity-100'
              )}
            />
          ))}
        </div>

        <div className='text-muted-foreground/80 flex items-center justify-between font-mono text-[10px]'>
          <span>{slots[0]?.label ?? ''}</span>
          <span>{slots[Math.floor(slots.length / 2)]?.label ?? ''}</span>
          <span>{slots.at(-1)?.label ?? ''}</span>
        </div>
      </div>
    </div>
  )
}
