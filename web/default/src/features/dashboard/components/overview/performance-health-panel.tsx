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
import {
  ChevronDown,
  ChevronUp,
  Gauge,
  HeartPulse,
  Star,
  Timer,
  Zap,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getRoutePerfMetricsSummary } from '@/features/performance-metrics/api'
import { MiniUptimeBars } from '@/features/performance-metrics/components/mini-uptime-bars'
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
const DEFAULT_VISIBLE_MODEL_COUNT = 5

type ModelSortMode = 'traffic' | 'rate_asc' | 'ttft_desc'

export function PerformanceHealthPanel() {
  const { t } = useTranslation()
  const [selectedRouteId, setSelectedRouteId] = useState<string>(ALL_ROUTES_ID)
  const [sortMode, setSortMode] = useState<ModelSortMode>('traffic')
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

  const getRouteLabel = (route: Pick<RoutePerfSummary, 'route_line_name' | 'is_unbound'>) => {
    if (route.is_unbound || !route.route_line_name) {
      return t('Unbound / legacy group')
    }
    return route.route_line_name
  }

  const allModels = useMemo<RoutePerfModelSummary[]>(
    () =>
      routes.flatMap((route) =>
        route.models.map((model) => ({
          ...model,
          route_line_name:
            route.is_unbound || !route.route_line_name
              ? t('Unbound / legacy group')
              : route.route_line_name,
        }))
      ),
    [routes, t]
  )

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
    return selectedRoute.models.map((model) => ({
      ...model,
      route_line_name:
        selectedRoute.is_unbound || !selectedRoute.route_line_name
          ? t('Unbound / legacy group')
          : selectedRoute.route_line_name,
    }))
  }, [allModels, selectedRoute, t])

  const activeSummary = useMemo(
    () => aggregateRouteModels(activeModels),
    [activeModels]
  )

  const sortedModels = useMemo(() => {
    const next = [...activeModels]
    next.sort((a, b) => {
      const aActive = a.has_data && a.request_count > 0
      const bActive = b.has_data && b.request_count > 0
      if (aActive !== bActive) return aActive ? -1 : 1
      if (!aActive && !bActive) {
        return a.model_name.localeCompare(b.model_name)
      }
      if (sortMode === 'rate_asc') return a.success_rate - b.success_rate
      if (sortMode === 'ttft_desc') return b.avg_ttft_ms - a.avg_ttft_ms
      return b.request_count - a.request_count
    })
    return next
  }, [activeModels, sortMode])

  const visibleModels = useMemo(() => {
    if (expanded) return sortedModels
    return sortedModels.slice(0, DEFAULT_VISIBLE_MODEL_COUNT)
  }, [expanded, sortedModels])

  const loading = metricsQuery.isLoading
  const hasRoutes = routes.length > 0

  const handleSelectRoute = (routeId: string, expandList = false) => {
    setSelectedRouteId(routeId)
    setExpanded(expandList)
  }

  const renderBody = () => {
    if (loading) {
      return (
        <>
          <div className='flex flex-wrap gap-1.5'>
            <Skeleton className='h-6 w-24 rounded-full' />
            <Skeleton className='h-6 w-28 rounded-full' />
            <Skeleton className='h-6 w-24 rounded-full' />
          </div>
          <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
            <MetricCell
              icon={HeartPulse}
              label={t('Weighted success rate')}
              value='—'
              loading
            />
            <MetricCell icon={Zap} label={t('Average TTFT')} value='—' loading />
            <MetricCell
              icon={Timer}
              label={t('Average latency')}
              value='—'
              loading
            />
            <MetricCell icon={Gauge} label={t('Throughput')} value='—' loading />
          </div>
          <div className='space-y-1.5'>
            <Skeleton className='h-8 w-full rounded-lg' />
            <Skeleton className='h-8 w-full rounded-lg' />
            <Skeleton className='h-8 w-full rounded-lg' />
          </div>
        </>
      )
    }

    if (!hasRoutes) {
      return (
        <div className='text-muted-foreground rounded-xl border border-dashed px-4 py-6 text-center text-xs'>
          {t('No performance data available')}
        </div>
      )
    }

    return (
      <>
            {/* Route selector pills */}
            <div
              className='flex flex-wrap items-center gap-1.5'
              role='tablist'
              aria-label={t('Filter by route')}
            >
              <RouteFilterPill
                active={effectiveRouteId === ALL_ROUTES_ID}
                label={t('All routes')}
                hasData={overallSummary.requestCount > 0}
                successRate={overallSummary.successRate}
                onClick={() => handleSelectRoute(ALL_ROUTES_ID)}
              />
              {routes.map((route) => (
                <RouteFilterPill
                  key={route.route_line_id}
                  active={effectiveRouteId === route.route_line_id}
                  label={getRouteLabel(route)}
                  hasData={route.has_data && route.request_count > 0}
                  successRate={route.success_rate}
                  onClick={() => handleSelectRoute(route.route_line_id)}
                />
              ))}
            </div>

            {/* Weighted 4 KPI cells */}
            <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
              <MetricCell
                icon={HeartPulse}
                label={t('Weighted success rate')}
                value={formatUptimePct(activeSummary.successRate)}
                hint={t('{{count}} requests', {
                  count: activeSummary.requestCount,
                })}
                valueClassName={getSuccessRateTextClass(
                  activeSummary.successRate
                )}
              />
              <MetricCell
                icon={Zap}
                label={t('Average TTFT')}
                value={formatLatency(activeSummary.avgTtftMs)}
                hint={t('First token latency')}
              />
              <MetricCell
                icon={Timer}
                label={t('Average latency')}
                value={formatLatency(activeSummary.avgLatencyMs)}
                hint={t('End-to-end duration')}
              />
              <MetricCell
                icon={Gauge}
                label={t('Throughput')}
                value={formatThroughput(activeSummary.avgTps)}
                hint={t('{{count}} models', { count: activeModels.length })}
              />
            </div>

            {/* Route-level health summary table when viewing all routes */}
            {effectiveRouteId === ALL_ROUTES_ID && (
              <div className='space-y-2'>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-muted-foreground text-[11px] font-semibold'>
                    {t('Route health overview')}
                  </span>
                  <span className='text-muted-foreground text-[11px]'>
                    {t('Click a route to inspect its models')}
                  </span>
                </div>
                <div className='overflow-x-auto rounded-xl border'>
                  <table className='w-full text-xs'>
                    <thead>
                      <tr className='bg-muted/40 text-muted-foreground border-b text-left text-[11px]'>
                        <th className='px-3 py-2 font-medium'>{t('Route')}</th>
                        <th className='px-2.5 py-2 font-medium'>
                          {t('Models')}
                        </th>
                        <th className='px-2.5 py-2 text-right font-medium'>
                          {t('Requests')}
                        </th>
                        <th className='px-2.5 py-2 text-right font-medium'>
                          {t('Average TTFT')}
                        </th>
                        <th className='px-2.5 py-2 text-right font-medium'>
                          TPS
                        </th>
                        <th className='hidden px-2.5 py-2 font-medium sm:table-cell'>
                          {t('24h availability')}
                        </th>
                        <th className='px-3 py-2 text-right font-medium'>
                          {t('Success rate')}
                        </th>
                      </tr>
                    </thead>
                    <tbody className='divide-y'>
                      {routes.map((route) => {
                        const routeActive =
                          route.has_data && route.request_count > 0
                        return (
                          <tr
                            key={route.route_line_id}
                            onClick={() =>
                              handleSelectRoute(route.route_line_id, true)
                            }
                            className='hover:bg-muted/40 cursor-pointer transition-colors'
                          >
                            <td className='px-3 py-2 whitespace-nowrap'>
                              <span className='font-medium'>
                                {getRouteLabel(route)}
                              </span>
                              {route.is_default && (
                                <Badge
                                  variant='secondary'
                                  className='ml-1.5 h-4 gap-0.5 bg-amber-500/12 px-1 text-[10px] text-amber-700 dark:text-amber-300'
                                >
                                  <Star
                                    className='size-2.5 fill-current'
                                    aria-hidden='true'
                                  />
                                  {t('Default')}
                                </Badge>
                              )}
                            </td>
                            <td className='px-2.5 py-2 font-mono tabular-nums'>
                              {route.models.length}
                            </td>
                            <td className='px-2.5 py-2 text-right font-mono tabular-nums'>
                              {formatRequestCount(route.request_count)}
                            </td>
                            <td className='px-2.5 py-2 text-right font-mono tabular-nums'>
                              {routeActive
                                ? formatLatency(route.avg_ttft_ms)
                                : '—'}
                            </td>
                            <td className='px-2.5 py-2 text-right font-mono tabular-nums'>
                              {routeActive
                                ? formatThroughput(route.avg_tps)
                                : '—'}
                            </td>
                            <td className='hidden px-2.5 py-2 sm:table-cell'>
                              {routeActive ? (
                                <MiniUptimeBars
                                  rates={route.recent_success_rates}
                                />
                              ) : (
                                <span className='text-muted-foreground text-[11px]'>
                                  {t('No calls in last 24h')}
                                </span>
                              )}
                            </td>
                            <td className='px-3 py-2 text-right whitespace-nowrap'>
                              {routeActive ? (
                                <span className='inline-flex items-center gap-1.5'>
                                  <span
                                    className={cn(
                                      'size-1.5 rounded-full',
                                      getSuccessRateDotClass(route.success_rate)
                                    )}
                                    aria-hidden='true'
                                  />
                                  <span
                                    className={cn(
                                      'font-mono font-semibold tabular-nums',
                                      getSuccessRateTextClass(
                                        route.success_rate
                                      )
                                    )}
                                  >
                                    {formatUptimePct(route.success_rate)}
                                  </span>
                                </span>
                              ) : (
                                <span className='text-muted-foreground inline-flex items-center gap-1.5 text-[11px]'>
                                  <span
                                    className='bg-muted-foreground/45 size-1.5 rounded-full'
                                    aria-hidden='true'
                                  />
                                  {t('No traffic')}
                                </span>
                              )}
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            {/* Model breakdown table */}
            {sortedModels.length > 0 ? (
              <div className='space-y-2'>
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <span className='text-muted-foreground text-[11px] font-semibold'>
                    {selectedRoute
                      ? t('Models in {{route}} ({{count}})', {
                          route: getRouteLabel(selectedRoute),
                          count: sortedModels.length,
                        })
                      : t('Route model breakdown ({{count}})', {
                          count: sortedModels.length,
                        })}
                  </span>
                  <div className='flex items-center gap-1'>
                    <SortChip
                      active={sortMode === 'traffic'}
                      label={t('By traffic')}
                      onClick={() => setSortMode('traffic')}
                    />
                    <SortChip
                      active={sortMode === 'rate_asc'}
                      label={t('Lowest success rate')}
                      onClick={() => setSortMode('rate_asc')}
                    />
                    <SortChip
                      active={sortMode === 'ttft_desc'}
                      label={t('Highest TTFT')}
                      onClick={() => setSortMode('ttft_desc')}
                    />
                  </div>
                </div>

                <div className='overflow-x-auto rounded-xl border'>
                  <table className='w-full text-xs'>
                    <thead>
                      <tr className='bg-muted/40 text-muted-foreground border-b text-left text-[11px]'>
                        <th className='px-3 py-2 font-medium'>{t('Model')}</th>
                        {!selectedRoute && (
                          <th className='px-2.5 py-2 font-medium'>
                            {t('Route')}
                          </th>
                        )}
                        <th className='px-2.5 py-2 text-right font-medium'>
                          {t('Requests')}
                        </th>
                        <th className='px-2.5 py-2 text-right font-medium'>
                          {t('Average TTFT')}
                        </th>
                        <th className='hidden px-2.5 py-2 text-right font-medium md:table-cell'>
                          {t('Average latency')}
                        </th>
                        <th className='px-2.5 py-2 text-right font-medium'>
                          TPS
                        </th>
                        <th className='px-3 py-2 text-right font-medium'>
                          {t('Success rate')}
                        </th>
                      </tr>
                    </thead>
                    <tbody className='divide-y'>
                      {visibleModels.map((model) => {
                        const isIdle =
                          !model.has_data || model.request_count <= 0
                        return (
                          <tr
                            key={`${model.route_line_id}-${model.model_name}`}
                            className={cn(
                              'hover:bg-muted/25 transition-colors',
                              isIdle && 'text-muted-foreground/80'
                            )}
                          >
                            <td className='px-3 py-2 font-mono text-[11.5px] font-medium whitespace-nowrap'>
                              {model.model_name}
                            </td>
                            {!selectedRoute && (
                              <td className='px-2.5 py-2 whitespace-nowrap'>
                                <Badge
                                  variant='secondary'
                                  className='h-5 px-1.5 text-[10.5px] font-normal'
                                >
                                  {model.route_line_name}
                                </Badge>
                              </td>
                            )}
                            <td className='px-2.5 py-2 text-right font-mono tabular-nums'>
                              {model.request_count.toLocaleString()}
                            </td>
                            <td className='px-2.5 py-2 text-right font-mono tabular-nums'>
                              {isIdle ? '—' : formatLatency(model.avg_ttft_ms)}
                            </td>
                            <td className='text-muted-foreground hidden px-2.5 py-2 text-right font-mono tabular-nums md:table-cell'>
                              {isIdle
                                ? '—'
                                : formatLatency(model.avg_latency_ms)}
                            </td>
                            <td className='px-2.5 py-2 text-right font-mono tabular-nums'>
                              {isIdle ? '—' : formatThroughput(model.avg_tps)}
                            </td>
                            <td className='px-3 py-2 text-right whitespace-nowrap'>
                              {isIdle ? (
                                <span className='text-muted-foreground inline-flex items-center gap-1.5 text-[11px]'>
                                  <span
                                    className='bg-muted-foreground/45 size-1.5 rounded-full'
                                    aria-hidden='true'
                                  />
                                  {t('No traffic')}
                                </span>
                              ) : (
                                <span className='inline-flex items-center gap-1.5'>
                                  <span
                                    className={cn(
                                      'size-1.5 rounded-full',
                                      getSuccessRateDotClass(model.success_rate)
                                    )}
                                    aria-hidden='true'
                                  />
                                  <span
                                    className={cn(
                                      'font-mono font-semibold tabular-nums',
                                      getSuccessRateTextClass(
                                        model.success_rate
                                      )
                                    )}
                                  >
                                    {formatUptimePct(model.success_rate)}
                                  </span>
                                </span>
                              )}
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>

                {sortedModels.length > DEFAULT_VISIBLE_MODEL_COUNT && (
                  <div className='flex justify-center pt-1'>
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={() => setExpanded((current) => !current)}
                      className='h-7 gap-1 rounded-full px-3 text-xs'
                    >
                      {expanded ? (
                        <>
                          <ChevronUp className='size-3.5' aria-hidden='true' />
                          {t('Collapse')}
                        </>
                      ) : (
                        <>
                          <ChevronDown
                            className='size-3.5'
                            aria-hidden='true'
                          />
                          {t('Show all {{count}} models', {
                            count: sortedModels.length,
                          })}
                        </>
                      )}
                    </Button>
                  </div>
                )}
              </div>
            ) : (
              <div className='text-muted-foreground rounded-xl border border-dashed px-4 py-4 text-center text-xs'>
                {t('No calls in last 24h')}
              </div>
            )}
      </>
    )
  }

  return (
    <section className='bg-card h-full overflow-hidden rounded-2xl border shadow-xs'>
      <div className='flex flex-wrap items-center gap-2 border-b px-4 py-3 sm:px-5'>
        <HeartPulse
          className='text-muted-foreground/60 size-4 shrink-0'
          aria-hidden='true'
        />
        <h3 className='text-sm font-semibold'>{t('Performance health')}</h3>
        <span className='text-muted-foreground ml-auto text-xs'>
          {t('Performance metrics for the last 24 hours')}
        </span>
      </div>

      <div className='space-y-4 p-4 sm:p-5'>{renderBody()}</div>
    </section>
  )
}

function RouteFilterPill(props: {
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
        'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium transition-colors',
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
      <span className='font-mono text-[10.5px] tabular-nums opacity-85'>
        {showRate ? `${props.successRate.toFixed(1)}%` : t('No traffic')}
      </span>
    </button>
  )
}

function SortChip(props: {
  active: boolean
  label: string
  onClick: () => void
}) {
  return (
    <button
      type='button'
      onClick={props.onClick}
      className={cn(
        'rounded-md border px-2 py-0.5 text-[11px] transition-colors',
        props.active
          ? 'border-border bg-secondary text-foreground font-medium'
          : 'border-transparent text-muted-foreground hover:text-foreground'
      )}
    >
      {props.label}
    </button>
  )
}

function MetricCell(props: {
  icon: React.ComponentType<{ className?: string }>
  label: string
  value: string
  hint?: string
  loading?: boolean
  valueClassName?: string
}) {
  const Icon = props.icon
  return (
    <div className='bg-muted/40 rounded-xl border border-transparent px-3 py-2.5'>
      <div className='text-muted-foreground flex items-center gap-1.5 text-[11px] font-medium'>
        <Icon className='size-3 shrink-0' aria-hidden='true' />
        <span className='truncate'>{props.label}</span>
      </div>
      {props.loading ? (
        <Skeleton className='mt-1.5 h-5 w-16' />
      ) : (
        <>
          <div
            className={cn(
              'mt-1 font-mono text-sm font-semibold tabular-nums',
              props.valueClassName
            )}
          >
            {props.value}
          </div>
          {props.hint && (
            <div className='text-muted-foreground/80 mt-0.5 truncate text-[10.5px]'>
              {props.hint}
            </div>
          )}
        </>
      )}
    </div>
  )
}
