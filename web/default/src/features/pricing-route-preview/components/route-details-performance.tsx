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
import { useMemo } from 'react'
import { AlertTriangle, Gauge, HeartPulse, Star, Timer, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import {
  StaticDataTable,
  staticDataTableClassNames as tableStyles,
} from '@/components/data-table'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type { RouteModelPerfLine } from '@/features/performance-metrics/types'
import {
  type GroupedUptimePoint,
  LatencyTrendChart,
  UptimeTrendChart,
} from '@/features/pricing/components/model-details-charts'
import { UptimeSparkline } from '@/features/pricing/components/model-details-uptime-sparkline'
import type {
  LatencyTimePoint,
  UptimeDayPoint,
} from '@/features/pricing/lib/mock-stats'

function toUptimePct(value: number): number {
  if (!Number.isFinite(value)) return 0
  return Math.round(Math.min(100, Math.max(0, value)) * 100) / 100
}

function toMultiRouteLatencySeries(
  lines: RouteModelPerfLine[]
): LatencyTimePoint[] {
  const points: LatencyTimePoint[] = []
  for (const line of lines) {
    for (const point of line.series) {
      if (point.avg_ttft_ms <= 0) continue
      points.push({
        timestamp: new Date(point.ts * 1000).toISOString(),
        group: line.route_line_name,
        ttft_ms: point.avg_ttft_ms,
      })
    }
  }
  return points.sort((a, b) => a.timestamp.localeCompare(b.timestamp))
}

function toMultiRouteUptimeSeries(
  lines: RouteModelPerfLine[]
): GroupedUptimePoint[] {
  const points: GroupedUptimePoint[] = []
  for (const line of lines) {
    for (const point of line.series) {
      if (!Number.isFinite(point.success_rate)) continue
      const rate = toUptimePct(point.success_rate)
      points.push({
        date: new Date(point.ts * 1000).toISOString(),
        group: line.route_line_name,
        uptime_pct: rate,
        incidents: rate < 99 ? 1 : 0,
        outage_minutes: 0,
      })
    }
  }
  return points.sort((a, b) => a.date.localeCompare(b.date))
}

function toLineUptimeSeries(line: RouteModelPerfLine): UptimeDayPoint[] {
  return line.series.map((point) => {
    const rate = toUptimePct(point.success_rate)
    return {
      date: new Date(point.ts * 1000).toISOString(),
      uptime_pct: rate,
      incidents: rate < 99 ? 1 : 0,
      outage_minutes: 0,
    }
  })
}

export function RouteDetailsPerformance(props: {
  lines: RouteModelPerfLine[]
  loading?: boolean
}) {
  const { t } = useTranslation()
  const lines = props.lines

  const activeLines = useMemo(
    () => lines.filter((line) => line.has_data),
    [lines]
  )

  const latencySeries = useMemo(
    () => toMultiRouteLatencySeries(activeLines),
    [activeLines]
  )
  const uptimeSeries = useMemo(
    () => toMultiRouteUptimeSeries(activeLines),
    [activeLines]
  )
  const uptimeByLine = useMemo<Record<string, UptimeDayPoint[]>>(() => {
    const map: Record<string, UptimeDayPoint[]> = {}
    for (const line of lines) {
      map[line.route_line_id] = line.has_data ? toLineUptimeSeries(line) : []
    }
    return map
  }, [lines])

  if (props.loading) {
    return (
      <div className='flex flex-col gap-4'>
        <div className='grid grid-cols-1 gap-2 sm:grid-cols-3'>
          <Skeleton className='h-20 rounded-lg' />
          <Skeleton className='h-20 rounded-lg' />
          <Skeleton className='h-20 rounded-lg' />
        </div>
        <Skeleton className='h-36 rounded-lg' />
        <Skeleton className='h-56 rounded-lg' />
      </div>
    )
  }

  if (activeLines.length === 0) {
    return (
      <div className='text-muted-foreground rounded-lg border p-6 text-center text-sm'>
        {t('Performance data is not yet available for this model.')}
      </div>
    )
  }

  const tpsLines = activeLines.filter(
    (line) => Number.isFinite(line.avg_tps) && line.avg_tps > 0
  )
  const avgTps =
    tpsLines.length > 0
      ? tpsLines.reduce((sum, line) => sum + line.avg_tps, 0) / tpsLines.length
      : Number.NaN
  const ttftLines = activeLines.filter(
    (line) => Number.isFinite(line.avg_ttft_ms) && line.avg_ttft_ms > 0
  )
  const avgTtft =
    ttftLines.length > 0
      ? Math.round(
          ttftLines.reduce((sum, line) => sum + line.avg_ttft_ms, 0) /
            ttftLines.length
        )
      : Number.NaN
  const latencyLines = activeLines.filter(
    (line) => Number.isFinite(line.avg_latency_ms) && line.avg_latency_ms > 0
  )
  const avgLatency =
    latencyLines.length > 0
      ? Math.round(
          latencyLines.reduce((sum, line) => sum + line.avg_latency_ms, 0) /
            latencyLines.length
        )
      : Number.NaN
  const avgSuccessRate =
    activeLines.reduce((sum, line) => sum + line.success_rate, 0) /
    activeLines.length
  const incidentCount = uptimeSeries.reduce(
    (sum, point) => sum + point.incidents,
    0
  )

  const activeRouteHint =
    activeLines.length < lines.length
      ? t('{{active}} of {{total}} routes have 24h data', {
          active: activeLines.length,
          total: lines.length,
        })
      : t('Across {{count}} routes', { count: lines.length })

  return (
    <div className='flex flex-col gap-5'>
      <div className='grid grid-cols-1 gap-2 sm:grid-cols-3'>
        <StatCard
          icon={Gauge}
          label='TPS'
          value={formatThroughput(avgTps)}
          hint={t('Sustained tokens per second')}
        />
        <StatCard
          icon={Zap}
          label={t('Average TTFT')}
          value={formatLatency(avgTtft)}
          hint={`${t('Average latency')} ${formatLatency(avgLatency)}`}
        />
        <StatCard
          icon={HeartPulse}
          label={t('Success rate')}
          value={formatUptimePct(avgSuccessRate)}
          hint={activeRouteHint}
          valueClassName={getSuccessRateTextClass(avgSuccessRate)}
        />
      </div>

      <section>
        <SectionHeader
          icon={HeartPulse}
          title={t('Per-route performance')}
          description={t('Average latency, TTFT, TPS, and success rate')}
        />
        <StaticDataTable
          className='rounded-lg'
          tableClassName='text-sm'
          headerRowClassName={tableStyles.compactHeaderRow}
          data={lines}
          getRowKey={(line) => line.route_line_id}
          columns={[
            {
              id: 'route',
              header: t('Route'),
              className: tableStyles.compactHeaderCell,
              cellClassName: tableStyles.compactCell,
              cell: (line) => (
                <span className='inline-flex items-center gap-1.5 font-medium whitespace-nowrap'>
                  <span>{line.route_line_name}</span>
                  {line.is_default && (
                    <Badge
                      variant='secondary'
                      className='h-4 gap-0.5 bg-amber-500/12 px-1 text-[10px] text-amber-700 dark:text-amber-300'
                    >
                      <Star
                        className='size-2.5 fill-current'
                        aria-hidden='true'
                      />
                      {t('Default')}
                    </Badge>
                  )}
                </span>
              ),
            },
            {
              id: 'tps',
              header: 'TPS',
              className: tableStyles.compactHeaderCellRight,
              cellClassName: tableStyles.compactNumericCell,
              cell: (line) =>
                line.has_data ? formatThroughput(line.avg_tps) : '—',
            },
            {
              id: 'ttft',
              header: t('Average TTFT'),
              className: tableStyles.compactHeaderCellRight,
              cellClassName: tableStyles.compactNumericCell,
              cell: (line) =>
                line.has_data ? formatLatency(line.avg_ttft_ms) : '—',
            },
            {
              id: 'latency',
              header: t('Average latency'),
              className: tableStyles.compactHeaderCellRight,
              cellClassName: tableStyles.compactMutedNumericCell,
              cell: (line) =>
                line.has_data ? formatLatency(line.avg_latency_ms) : '—',
            },
            {
              id: 'success',
              header: t('Success rate'),
              className: cn(tableStyles.compactHeaderCell, 'min-w-[180px]'),
              cellClassName: tableStyles.compactCell,
              cell: (line) => (
                <UptimeSparkline
                  size='sm'
                  series={uptimeByLine[line.route_line_id] ?? []}
                  emptyLabel={t('No calls in last 24h')}
                />
              ),
            },
          ]}
        />
      </section>

      <section>
        <SectionHeader
          icon={Timer}
          title={t('Latency trend (last 24h)')}
          description={t('TTFT comparison across routes')}
        />
        <LatencyTrendChart series={latencySeries} showLegend />
      </section>

      <section>
        <SectionHeader
          icon={HeartPulse}
          title={t('Availability (last 24h)')}
          description={t('Availability comparison across routes')}
          accent={
            incidentCount > 0 ? (
              <span className='inline-flex items-center gap-1 text-amber-600 dark:text-amber-400'>
                <AlertTriangle className='size-3.5' aria-hidden='true' />
                {t('{{count}} incidents', { count: incidentCount })}
              </span>
            ) : null
          }
        />
        <UptimeTrendChart series={uptimeSeries} showLegend />
      </section>
    </div>
  )
}

function StatCard(props: {
  icon: React.ComponentType<{ className?: string }>
  label: string
  value: React.ReactNode
  hint?: string
  valueClassName?: string
}) {
  const Icon = props.icon
  return (
    <div className='bg-background flex flex-col gap-1 rounded-lg border p-3'>
      <span className='text-muted-foreground inline-flex items-center gap-1.5 text-[10px] font-medium tracking-wider uppercase'>
        <Icon className='size-3' aria-hidden='true' />
        {props.label}
      </span>
      <span
        className={cn(
          'text-foreground font-mono text-lg font-semibold tabular-nums',
          props.valueClassName
        )}
      >
        {props.value}
      </span>
      {props.hint && (
        <span className='text-muted-foreground/70 text-[11px]'>
          {props.hint}
        </span>
      )}
    </div>
  )
}

function SectionHeader(props: {
  icon: React.ComponentType<{ className?: string }>
  title: string
  description?: string
  accent?: React.ReactNode
}) {
  const Icon = props.icon
  return (
    <div className='mb-2 flex flex-wrap items-center justify-between gap-2'>
      <div className='flex min-w-0 items-center gap-2'>
        <Icon
          className='text-muted-foreground/70 size-3.5 shrink-0'
          aria-hidden='true'
        />
        <div className='min-w-0'>
          <div className='text-foreground text-sm font-semibold'>
            {props.title}
          </div>
          {props.description && (
            <p className='text-muted-foreground/80 text-xs'>
              {props.description}
            </p>
          )}
        </div>
      </div>
      {props.accent && (
        <div className='shrink-0 text-xs font-medium'>{props.accent}</div>
      )}
    </div>
  )
}
