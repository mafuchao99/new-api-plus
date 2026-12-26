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
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Gauge,
  Timer,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type {
  RoutePerfOverviewSummary,
  RoutePerfSummary,
} from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import { getHealthTier, getHealthTierDotClass } from '../lib/health-status'
import {
  formatPercentileValue,
  getLatencyStatLabelKey,
  resolveLatencyValue,
} from '../lib/percentiles'
import type { LatencyStatMode } from '../types'

type KpiSummaryStripProps = {
  overview: RoutePerfOverviewSummary | null
  routes: RoutePerfSummary[]
  statMode: LatencyStatMode
  onSelectRoute: (routeId: string) => void
  onFocusIssues: () => void
}

export function KpiSummaryStrip(props: KpiSummaryStripProps) {
  const { t } = useTranslation()

  let totalModels = 0
  let activeRoutes = 0
  let issueModels = 0
  const attentionRoutes: RoutePerfSummary[] = []

  for (const route of props.routes) {
    totalModels += route.models.length
    if (route.has_data) {
      activeRoutes += 1
    }
    const routeTier = getHealthTier(route.has_data, route.success_rate)
    if (routeTier === 'down' || routeTier === 'degraded') {
      attentionRoutes.push(route)
    }

    for (const model of route.models) {
      const modelTier = getHealthTier(model.has_data, model.success_rate)
      if (modelTier === 'down' || modelTier === 'degraded') {
        issueModels += 1
      }
    }
  }

  attentionRoutes.sort((a, b) => a.success_rate - b.success_rate)

  const hasOverviewData = Boolean(props.overview?.has_data)
  const globalRate = hasOverviewData
    ? (props.overview?.success_rate ?? Number.NaN)
    : Number.NaN
  const avgTtftMs = hasOverviewData
    ? (props.overview?.avg_ttft_ms ?? 0)
    : 0
  const avgLatencyMs = hasOverviewData
    ? (props.overview?.avg_latency_ms ?? 0)
    : 0
  const ttftPercentiles = hasOverviewData
    ? props.overview?.ttft_percentiles
    : undefined
  const latencyPercentiles = hasOverviewData
    ? props.overview?.latency_percentiles
    : undefined
  const displayTtft = resolveLatencyValue(
    avgTtftMs,
    ttftPercentiles,
    props.statMode
  )
  const displayLatency = resolveLatencyValue(
    avgLatencyMs,
    latencyPercentiles,
    props.statMode
  )
  const statTag = t(getLatencyStatLabelKey(props.statMode))
  const matchedTtftMeanMs = ttftPercentiles?.mean_ms ?? 0
  const tailLiftMs =
    ttftPercentiles &&
    !ttftPercentiles.p50_overflow &&
    ttftPercentiles.p50_ms > 0 &&
    matchedTtftMeanMs > 0
      ? Math.max(0, matchedTtftMeanMs - ttftPercentiles.p50_ms)
      : 0
  const avgTps = hasOverviewData ? (props.overview?.avg_tps ?? 0) : 0
  const hasAlerts = attentionRoutes.length > 0 || issueModels > 0

  return (
    <div className='space-y-2.5'>
      <div className='bg-card overflow-hidden rounded-xl border shadow-xs'>
        <div className='divide-border/60 grid grid-cols-2 divide-y sm:divide-x sm:divide-y-0 lg:grid-cols-4'>
          <div className='px-4 py-3.5'>
            <div className='text-muted-foreground flex items-center gap-1.5 text-xs font-medium'>
              <Activity className='size-3.5 shrink-0' aria-hidden='true' />
              <span>{t('Global Availability')}</span>
            </div>
            <div className='mt-1.5 flex items-baseline gap-2'>
              <span
                className={cn(
                  'size-2 shrink-0 rounded-full',
                  getSuccessRateDotClass(globalRate)
                )}
                aria-hidden='true'
              />
              <span
                className={cn(
                  'font-mono text-2xl font-semibold tracking-tight tabular-nums',
                  getSuccessRateTextClass(globalRate)
                )}
              >
                {formatUptimePct(globalRate)}
              </span>
            </div>
            <div className='text-muted-foreground mt-1 truncate text-xs'>
              {t('Weighted across all active routes')}
            </div>
          </div>

          <button
            type='button'
            onClick={props.onFocusIssues}
            className='hover:bg-muted/40 focus-visible:ring-ring px-4 py-3.5 text-left transition-colors focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset'
          >
            <div className='text-muted-foreground flex items-center gap-1.5 text-xs font-medium'>
              {hasAlerts ? (
                <AlertTriangle
                  className='size-3.5 shrink-0 text-amber-500'
                  aria-hidden='true'
                />
              ) : (
                <CheckCircle2
                  className='size-3.5 shrink-0 text-emerald-500'
                  aria-hidden='true'
                />
              )}
              <span>{t('Health Alerts')}</span>
            </div>
            <div className='mt-1.5 flex items-baseline gap-2'>
              <span
                className={cn(
                  'font-mono text-2xl font-semibold tracking-tight tabular-nums',
                  hasAlerts
                    ? 'text-red-600 dark:text-red-400'
                    : 'text-emerald-600 dark:text-emerald-400'
                )}
              >
                {hasAlerts ? attentionRoutes.length : 0}
              </span>
              <span className='text-muted-foreground text-xs'>
                {t('degraded routes')}
              </span>
            </div>
            <div className='text-muted-foreground mt-1 truncate text-xs tabular-nums'>
              {hasAlerts
                ? t('{{models}} models need attention · Click to inspect', {
                    models: issueModels,
                  })
                : t('All active routes operating normally')}
            </div>
          </button>

          <div className='px-4 py-3.5'>
            <div className='text-muted-foreground flex items-center justify-between gap-1.5 text-xs font-medium'>
              <span className='flex items-center gap-1.5'>
                <Timer className='size-3.5 shrink-0' aria-hidden='true' />
                <span>{t('TTFT / End-to-End Latency')}</span>
              </span>
              <Badge
                variant='secondary'
                className='h-4 px-1.5 font-mono text-[10px]'
              >
                {statTag}
              </Badge>
            </div>
            <div className='mt-1.5 flex items-baseline gap-2'>
              <span className='font-mono text-2xl font-semibold tracking-tight tabular-nums'>
                {formatPercentileValue(displayTtft.ms, displayTtft.overflow)}
              </span>
              <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                /{' '}
                {formatPercentileValue(
                  displayLatency.ms,
                  displayLatency.overflow
                )}
              </span>
            </div>
            <div className='text-muted-foreground mt-1 truncate font-mono text-[11px] tabular-nums'>
              {!ttftPercentiles && (
                <span>
                  {props.statMode !== 'avg' && avgTtftMs > 0
                    ? `${t('Avg')} ${formatLatency(avgTtftMs)} / ${formatLatency(avgLatencyMs)}`
                    : t('Weighted first token & end-to-end latency')}
                </span>
              )}
              {ttftPercentiles &&
                props.statMode === 'avg' &&
                tailLiftMs >= 1_000 && (
                  <>
                    <span className='text-amber-600 dark:text-amber-400'>
                      {t('Tail lift +{{delta}}', {
                        delta: formatLatency(tailLiftMs),
                      })}
                    </span>
                    <span>
                      {' '}
                      · P50{' '}
                      {formatPercentileValue(
                        ttftPercentiles.p50_ms,
                        ttftPercentiles.p50_overflow
                      )}{' '}
                      · P99{' '}
                      {formatPercentileValue(
                        ttftPercentiles.p99_ms,
                        ttftPercentiles.p99_overflow
                      )}
                    </span>
                  </>
                )}
              {ttftPercentiles &&
                !(props.statMode === 'avg' && tailLiftMs >= 1_000) && (
                  <span>
                    P50{' '}
                    {formatPercentileValue(
                      ttftPercentiles.p50_ms,
                      ttftPercentiles.p50_overflow
                    )}{' '}
                    · P90{' '}
                    {formatPercentileValue(
                      ttftPercentiles.p90_ms,
                      ttftPercentiles.p90_overflow
                    )}{' '}
                    · {t('Avg')} {formatLatency(avgTtftMs)}
                  </span>
                )}
            </div>
          </div>

          <div className='px-4 py-3.5'>
            <div className='text-muted-foreground flex items-center gap-1.5 text-xs font-medium'>
              <Gauge className='size-3.5 shrink-0' aria-hidden='true' />
              <span>{t('Throughput & Coverage')}</span>
            </div>
            <div className='mt-1.5 flex items-baseline gap-2'>
              <span className='font-mono text-2xl font-semibold tracking-tight tabular-nums'>
                {formatThroughput(avgTps)}
              </span>
            </div>
            <div className='text-muted-foreground mt-1 truncate text-xs tabular-nums'>
              {t('{{active}}/{{total}} active routes · {{models}} models', {
                active: activeRoutes,
                total: props.routes.length,
                models: totalModels,
              })}
            </div>
          </div>
        </div>
      </div>

      {attentionRoutes.length > 0 && (
        <div className='flex flex-wrap items-center gap-2 rounded-xl border border-amber-500/25 bg-amber-500/[0.06] px-3.5 py-2 text-xs'>
          <span className='inline-flex items-center gap-1.5 font-medium text-amber-700 dark:text-amber-300'>
            <AlertTriangle className='size-3.5 shrink-0' aria-hidden='true' />
            {t('Attention needed')}:
          </span>
          <div className='flex flex-wrap items-center gap-1.5'>
            {attentionRoutes.map((route) => {
              const tier = getHealthTier(route.has_data, route.success_rate)
              return (
                <button
                  key={route.route_line_id}
                  type='button'
                  onClick={() => props.onSelectRoute(route.route_line_id)}
                  className='bg-background/90 hover:bg-background inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium shadow-2xs transition-colors'
                >
                  <span
                    className={cn(
                      'size-1.5 shrink-0 rounded-full',
                      getHealthTierDotClass(tier)
                    )}
                    aria-hidden='true'
                  />
                  <span>{route.route_line_name}</span>
                  <span
                    className={cn(
                      'font-mono text-[11px] font-semibold tabular-nums',
                      getSuccessRateTextClass(route.success_rate)
                    )}
                  >
                    {route.success_rate.toFixed(1)}%
                  </span>
                </button>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}
