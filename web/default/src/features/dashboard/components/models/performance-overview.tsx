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
import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity, Gauge, HeartPulse, Timer, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Skeleton } from '@/components/ui/skeleton'
import { getRoutePerfMetricsSummary } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import {
  aggregateRouteModels,
  formatRequestCount,
} from '@/features/performance-metrics/lib/route-perf-utils'
import type {
  RoutePerfModelSummary,
  RoutePerfSummary,
} from '@/features/performance-metrics/types'

const PERFORMANCE_WINDOW_HOURS = 24
const ALL_ROUTES_ID = 'all'
const DEFAULT_CHIP_LIMIT = 6

export function PerformanceOverview() {
  const { t } = useTranslation()
  const [selectedRouteId, setSelectedRouteId] = useState<string>(ALL_ROUTES_ID)
  const [expanded, setExpanded] = useState(false)

  const metricsQuery = useQuery({
    queryKey: ['route-perf-metrics-summary', PERFORMANCE_WINDOW_HOURS],
    queryFn: () => getRoutePerfMetricsSummary(PERFORMANCE_WINDOW_HOURS),
    staleTime: 60 * 1000,
    retry: false,
  })

  const routes = useMemo<RoutePerfSummary[]>(
    () => metricsQuery.data?.data?.routes ?? [],
    [metricsQuery.data]
  )

  const getRouteLabel = (
    route: Pick<RoutePerfSummary, 'route_line_name' | 'is_unbound'>
  ) => {
    if (route.is_unbound || !route.route_line_name) {
      return t('Unbound / legacy group')
    }
    return route.route_line_name
  }

  const allModels = useMemo<RoutePerfModelSummary[]>(() => {
    const flattened = routes.flatMap((route) =>
      route.models.map((model) => ({
        ...model,
        route_line_name:
          route.is_unbound || !route.route_line_name
            ? t('Unbound / legacy group')
            : route.route_line_name,
      }))
    )
    flattened.sort((a, b) => {
      const aActive = a.has_data && a.request_count > 0
      const bActive = b.has_data && b.request_count > 0
      if (aActive !== bActive) return aActive ? -1 : 1
      if (a.request_count !== b.request_count) {
        return b.request_count - a.request_count
      }
      return a.model_name.localeCompare(b.model_name)
    })
    return flattened
  }, [routes, t])

  const overallSummary = useMemo(
    () => aggregateRouteModels(allModels),
    [allModels]
  )

  const selectedRoute = useMemo(
    () => routes.find((route) => route.route_line_id === selectedRouteId),
    [routes, selectedRouteId]
  )

  const effectiveRouteId = selectedRoute
    ? selectedRoute.route_line_id
    : ALL_ROUTES_ID

  const activeModels = useMemo(() => {
    if (!selectedRoute) return allModels
    return selectedRoute.models
      .map((model) => ({
        ...model,
        route_line_name:
          selectedRoute.is_unbound || !selectedRoute.route_line_name
            ? t('Unbound / legacy group')
            : selectedRoute.route_line_name,
      }))
      .sort((a, b) => {
        const aActive = a.has_data && a.request_count > 0
        const bActive = b.has_data && b.request_count > 0
        if (aActive !== bActive) return aActive ? -1 : 1
        if (a.request_count !== b.request_count) {
          return b.request_count - a.request_count
        }
        return a.model_name.localeCompare(b.model_name)
      })
  }, [allModels, selectedRoute, t])

  const summary = useMemo(
    () => aggregateRouteModels(activeModels),
    [activeModels]
  )

  const visibleModels = useMemo(() => {
    if (expanded) return activeModels
    return activeModels.slice(0, DEFAULT_CHIP_LIMIT)
  }, [activeModels, expanded])

  const hiddenCount = Math.max(0, activeModels.length - visibleModels.length)
  const loading = metricsQuery.isLoading

  const handleSelectRoute = (routeId: string) => {
    setSelectedRouteId(routeId)
    setExpanded(false)
  }

  if (!loading && routes.length === 0) {
    return (
      <div className='text-muted-foreground overflow-hidden rounded-lg border px-4 py-3 text-center text-xs'>
        {t('No performance data available')}
      </div>
    )
  }

  return (
    <div className='bg-card overflow-hidden rounded-lg border'>
      {/* Top row: Title + weighted inline KPIs */}
      <div className='flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5 sm:px-5 sm:py-3'>
        <div className='flex items-center gap-1.5'>
          <HeartPulse
            className='text-muted-foreground/60 size-3.5 shrink-0'
            aria-hidden='true'
          />
          <span className='text-xs font-semibold whitespace-nowrap'>
            {t('Performance health')}
          </span>
        </div>

        <div className='bg-border hidden h-4 w-px sm:block' />

        {loading ? (
          <div className='flex flex-wrap items-center gap-x-4 gap-y-1.5'>
            <Skeleton className='h-4 w-20' />
            <Skeleton className='h-4 w-20' />
            <Skeleton className='h-4 w-20' />
            <Skeleton className='h-4 w-20' />
          </div>
        ) : (
          <div className='flex flex-wrap items-center gap-x-4 gap-y-1.5'>
            <InlineMetric
              icon={HeartPulse}
              label={t('Success rate')}
              value={formatUptimePct(summary.successRate)}
              valueClassName={getSuccessRateTextClass(summary.successRate)}
            />
            <InlineMetric
              icon={Zap}
              label={t('Average TTFT')}
              value={formatLatency(summary.avgTtftMs)}
            />
            <InlineMetric
              icon={Timer}
              label={t('Average latency')}
              value={formatLatency(summary.avgLatencyMs)}
            />
            <InlineMetric
              icon={Gauge}
              label={t('Throughput')}
              value={formatThroughput(summary.avgTps)}
            />
            <InlineMetric
              icon={Activity}
              label={t('Requests')}
              value={formatRequestCount(summary.requestCount)}
            />
          </div>
        )}

        <span className='text-muted-foreground ml-auto hidden text-[11px] lg:inline'>
          {t('Performance metrics for the last 24 hours')}
        </span>
      </div>

      {/* Middle row: Route selector pills */}
      {!loading && (
        <div
          className='bg-muted/25 flex flex-wrap items-center gap-1.5 border-t px-4 py-2 sm:px-5'
          role='tablist'
          aria-label={t('Filter by route')}
        >
          <span className='text-muted-foreground mr-1 text-[11px] font-medium'>
            {t('Route')}:
          </span>
          <CompactRoutePill
            active={effectiveRouteId === ALL_ROUTES_ID}
            label={t('All routes')}
            hasData={overallSummary.requestCount > 0}
            successRate={overallSummary.successRate}
            onClick={() => handleSelectRoute(ALL_ROUTES_ID)}
          />
          {routes.map((route) => (
            <CompactRoutePill
              key={route.route_line_id}
              active={effectiveRouteId === route.route_line_id}
              label={getRouteLabel(route)}
              hasData={route.has_data && route.request_count > 0}
              successRate={route.success_rate}
              onClick={() => handleSelectRoute(route.route_line_id)}
            />
          ))}
        </div>
      )}

      {/* Bottom row: Route-filtered model chips with expand toggle */}
      {!loading && (
        <div className='flex flex-wrap items-center gap-1.5 border-t px-4 py-2.5 sm:px-5'>
          {summary.requestCount === 0 && (
            <span className='text-muted-foreground mr-1 text-[11px]'>
              {t('No calls in last 24h')}
              {visibleModels.length > 0 ? ':' : ''}
            </span>
          )}
          {visibleModels.map((model) => (
            <ModelBadge
              key={`${model.route_line_id}-${model.model_name}`}
              model={model}
              showRouteName={!selectedRoute}
            />
          ))}
          {activeModels.length > DEFAULT_CHIP_LIMIT && (
            <button
              type='button'
              onClick={() => setExpanded((current) => !current)}
              className='border-border bg-background text-muted-foreground hover:text-foreground hover:bg-muted/50 inline-flex items-center rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors'
            >
              {expanded
                ? t('Collapse')
                : t('+{{count}} more models', { count: hiddenCount })}
            </button>
          )}
        </div>
      )}
    </div>
  )
}

function CompactRoutePill(props: {
  active: boolean
  label: string
  hasData: boolean
  successRate: number
  onClick: () => void
}) {
  const { t } = useTranslation()
  const showRate = props.hasData && Number.isFinite(props.successRate)

  return (
    <button
      type='button'
      role='tab'
      aria-selected={props.active}
      onClick={props.onClick}
      className={cn(
        'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors',
        props.active
          ? 'border-primary bg-primary text-primary-foreground'
          : 'border-border bg-background text-muted-foreground hover:text-foreground hover:border-foreground/25'
      )}
    >
      <span
        className={cn(
          'size-1.5 shrink-0 rounded-full',
          showRate
            ? getSuccessRateDotClass(props.successRate)
            : 'bg-muted-foreground/45',
          props.active && 'ring-primary-foreground/40 ring-1'
        )}
        aria-hidden='true'
      />
      <span>{props.label}</span>
      <span className='font-mono text-[10px] tabular-nums opacity-85'>
        {showRate ? `${props.successRate.toFixed(1)}%` : t('No traffic')}
      </span>
    </button>
  )
}

function InlineMetric(props: {
  icon: React.ComponentType<{ className?: string }>
  label: string
  value: string
  valueClassName?: string
}) {
  const Icon = props.icon

  return (
    <div className='flex items-center gap-1.5'>
      <Icon
        className='text-muted-foreground/50 size-3 shrink-0'
        aria-hidden='true'
      />
      <span className='text-muted-foreground text-[11px]'>{props.label}</span>
      <span
        className={cn(
          'font-mono text-xs font-semibold tabular-nums',
          props.valueClassName
        )}
      >
        {props.value}
      </span>
    </div>
  )
}

function ModelBadge(props: {
  model: RoutePerfModelSummary
  showRouteName: boolean
}) {
  const { t } = useTranslation()
  const model = props.model
  const isIdle = !model.has_data || model.request_count <= 0

  return (
    <span
      className={cn(
        'border-border/50 inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1',
        isIdle ? 'bg-muted/25 text-muted-foreground' : 'bg-muted/50'
      )}
    >
      <span
        className={cn(
          'size-1.5 shrink-0 rounded-full',
          isIdle
            ? 'bg-muted-foreground/45'
            : getSuccessRateDotClass(model.success_rate)
        )}
        aria-hidden='true'
      />
      <span className='max-w-[10rem] truncate font-mono text-[11px] font-medium'>
        {model.model_name}
      </span>
      {props.showRouteName && (
        <span className='text-muted-foreground max-w-[7rem] truncate text-[10px]'>
          {model.route_line_name}
        </span>
      )}
      {isIdle ? (
        <span className='text-muted-foreground text-[10px]'>
          {t('No traffic')}
        </span>
      ) : (
        <>
          <span
            className={cn(
              'font-mono text-[11px] font-semibold tabular-nums',
              getSuccessRateTextClass(model.success_rate)
            )}
          >
            {formatUptimePct(model.success_rate)}
          </span>
          <span className='text-muted-foreground font-mono text-[10px] tabular-nums'>
            {formatLatency(model.avg_ttft_ms)}
          </span>
        </>
      )}
    </span>
  )
}
