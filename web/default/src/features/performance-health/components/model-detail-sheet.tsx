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
import { useQuery } from '@tanstack/react-query'
import { AlertCircle, ArrowUpRight, Route as RouteIcon } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Line,
  LineChart,
  XAxis,
  YAxis,
} from 'recharts'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from '@/components/ui/chart'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { getModelRoutePerfMetrics } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateColor,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type {
  RouteModelPerfLine,
  RoutePerfModelSummary,
  RoutePerfSummary,
} from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import {
  formatBucketTimestamp,
  getHealthTier,
  getHealthTierBadgeClass,
  getHealthTierLabelKey,
} from '../lib/health-status'
import {
  formatPercentileValue,
  getLatencyStatLabelKey,
  resolveLatencyValue,
} from '../lib/percentiles'
import {
  TIME_WINDOW_HOURS,
  type LatencyStatMode,
  type TimeWindow,
} from '../types'
import {
  LatencyDistributionCard,
  type DetailLatencyMetric,
} from './latency-distribution-card'

type ModelDetailSheetProps = {
  model: RoutePerfModelSummary | null
  allRoutes: RoutePerfSummary[]
  window: TimeWindow
  statMode: LatencyStatMode
  onOpenChange: (open: boolean) => void
  onSwitchModel: (model: RoutePerfModelSummary) => void
}

type DetailChartTab = 'availability' | 'latency'

export function ModelDetailSheet(props: ModelDetailSheetProps) {
  const { t } = useTranslation()
  const [chartTab, setChartTab] = useState<DetailChartTab>('latency')
  const [distMetric, setDistMetric] = useState<DetailLatencyMetric>('ttft')

  const model = props.model
  const modelName = model?.model_name ?? ''
  const hours = TIME_WINDOW_HOURS[props.window]

  const detailQuery = useQuery({
    queryKey: ['performance-health', 'model-routes', modelName, hours],
    queryFn: () => getModelRoutePerfMetrics(modelName, hours),
    enabled: Boolean(modelName),
    staleTime: 30_000,
  })

  const activeRouteDetail = useMemo<RouteModelPerfLine | null>(() => {
    if (!model) return null
    const routes = detailQuery.data?.data?.routes ?? []
    return (
      routes.find((item) => item.route_line_id === model.route_line_id) ?? null
    )
  }, [detailQuery.data, model])

  const siblingModels = useMemo(() => {
    if (!model) return []
    const matches: RoutePerfModelSummary[] = []
    for (const route of props.allRoutes) {
      for (const candidate of route.models) {
        if (candidate.model_name === model.model_name) {
          matches.push(candidate)
        }
      }
    }
    return matches.sort((a, b) => {
      const aActive = a.has_data ? 1 : 0
      const bActive = b.has_data ? 1 : 0
      if (aActive !== bActive) return bActive - aActive
      if (b.success_rate !== a.success_rate) {
        return b.success_rate - a.success_rate
      }
      return b.avg_tps - a.avg_tps
    })
  }, [model, props.allRoutes])

  const availabilityChartConfig = useMemo<ChartConfig>(
    () => ({
      success_rate: {
        label: t('Success rate'),
        color: '#10b981',
      },
    }),
    [t]
  )

  const latencyChartConfig = useMemo<ChartConfig>(
    () => ({
      p50_s: {
        label: 'P50',
        color: '#2563eb',
      },
      p90_s: {
        label: 'P90',
        color: '#f59e0b',
      },
      p99_s: {
        label: 'P99',
        color: '#a855f7',
      },
      avg_s: {
        label: t('Avg'),
        color: '#ef4444',
      },
      ttft_s: {
        label: t('TTFT'),
        color: 'var(--chart-1)',
      },
      latency_s: {
        label: t('Avg Latency'),
        color: 'var(--chart-2)',
      },
    }),
    [t]
  )

  const chartData = useMemo(() => {
    const series = activeRouteDetail?.series ?? []
    return series.map((point) => {
      const pct =
        distMetric === 'ttft'
          ? point.ttft_percentiles
          : point.latency_percentiles
      const avgMs =
        distMetric === 'ttft' ? point.avg_ttft_ms : point.avg_latency_ms
      return {
        key: `pt-${point.ts}`,
        label: formatBucketTimestamp(point.ts, hours),
        success_rate: Number.isFinite(point.success_rate)
          ? point.success_rate
          : 0,
        ttft_s:
          point.avg_ttft_ms > 0
            ? Number((point.avg_ttft_ms / 1000).toFixed(2))
            : 0,
        latency_s:
          point.avg_latency_ms > 0
            ? Number((point.avg_latency_ms / 1000).toFixed(2))
            : 0,
        p50_s: pct ? Number((pct.p50_ms / 1000).toFixed(2)) : undefined,
        p90_s: pct ? Number((pct.p90_ms / 1000).toFixed(2)) : undefined,
        p99_s: pct ? Number((pct.p99_ms / 1000).toFixed(2)) : undefined,
        avg_s: avgMs > 0 ? Number((avgMs / 1000).toFixed(2)) : 0,
      }
    })
  }, [activeRouteDetail, hours, distMetric])

  const hasPercentileSeries = useMemo(
    () => chartData.some((pt) => pt.p50_s !== undefined && pt.p50_s > 0),
    [chartData]
  )

  const hasData = activeRouteDetail?.has_data ?? model?.has_data ?? false
  const successRate = activeRouteDetail?.has_data
    ? activeRouteDetail.success_rate
    : (model?.success_rate ?? 0)
  const avgTtftMs = activeRouteDetail?.has_data
    ? activeRouteDetail.avg_ttft_ms
    : (model?.avg_ttft_ms ?? 0)
  const avgLatencyMs = activeRouteDetail?.has_data
    ? activeRouteDetail.avg_latency_ms
    : (model?.avg_latency_ms ?? 0)
  const avgTps = activeRouteDetail?.has_data
    ? activeRouteDetail.avg_tps
    : (model?.avg_tps ?? 0)
  const ttftPercentiles =
    activeRouteDetail?.ttft_percentiles ?? model?.ttft_percentiles
  const latencyPercentiles =
    activeRouteDetail?.latency_percentiles ?? model?.latency_percentiles
  const ttftHistogram = activeRouteDetail?.ttft_histogram
  const latencyHistogram = activeRouteDetail?.latency_histogram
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
  const isDetailLoading = detailQuery.isPending
  const isDetailError = detailQuery.isError

  // Auto-select End-to-End when opening a non-streaming model that has latency
  // percentiles/averages but no TTFT percentiles.
  const modelKey = model
    ? `${model.route_line_id}:${model.model_name}`
    : ''
  useEffect(() => {
    if (!modelKey) return
    if (!ttftPercentiles && latencyPercentiles) {
      setDistMetric('latency')
    } else if (ttftPercentiles) {
      setDistMetric('ttft')
    }
  }, [modelKey, ttftPercentiles, latencyPercentiles])

  const tier = model ? getHealthTier(hasData, successRate) : 'idle'

  return (
    <Sheet open={model !== null} onOpenChange={props.onOpenChange}>
      <SheetContent side='right' className='w-full sm:max-w-xl'>
        {model && (
          <div className='flex h-full flex-col overflow-hidden'>
            <SheetHeader className='border-b pr-10'>
              <div className='flex flex-wrap items-center gap-2'>
                <SheetTitle className='font-mono text-base'>
                  {model.model_name}
                </SheetTitle>
                <Badge
                  variant='outline'
                  className={cn(
                    'h-5 px-2 text-[11px]',
                    getHealthTierBadgeClass(tier)
                  )}
                >
                  {t(getHealthTierLabelKey(tier))}
                </Badge>
              </div>
              <SheetDescription className='flex flex-wrap items-center gap-2 text-xs'>
                <span className='inline-flex items-center gap-1'>
                  <RouteIcon className='size-3.5' aria-hidden='true' />
                  {model.route_line_name}
                </span>
                <span>·</span>
                <span>{t('Window: {{window}}', { window: props.window })}</span>
              </SheetDescription>
            </SheetHeader>

            <div className='flex-1 space-y-5 overflow-y-auto p-4'>
              <div className='grid grid-cols-2 gap-2.5'>
                <div className='bg-muted/35 rounded-xl border p-3'>
                  <div className='text-muted-foreground text-[11px]'>
                    {t('Success rate')}
                  </div>
                  <div
                    className={cn(
                      'mt-1 font-mono text-lg font-semibold tabular-nums',
                      tier === 'idle'
                        ? 'text-muted-foreground'
                        : getSuccessRateTextClass(successRate)
                    )}
                  >
                    {tier === 'idle' ? '—' : formatUptimePct(successRate)}
                  </div>
                  <div className='text-muted-foreground mt-0.5 text-[11px]'>
                    {t('Weighted availability in window')}
                  </div>
                </div>

                <div className='bg-muted/35 rounded-xl border p-3'>
                  <div className='text-muted-foreground text-[11px]'>
                    {t('TTFT')} ({statTag})
                  </div>
                  <div className='mt-1 font-mono text-lg font-semibold tabular-nums'>
                    {formatPercentileValue(
                      displayTtft.ms,
                      displayTtft.overflow
                    )}
                  </div>
                  <div className='text-muted-foreground mt-0.5 font-mono text-[11px] tabular-nums'>
                    {ttftPercentiles
                      ? `P50 ${formatPercentileValue(ttftPercentiles.p50_ms, ttftPercentiles.p50_overflow)} · ${t('Avg')} ${formatLatency(avgTtftMs)}`
                      : t('Streaming first token latency')}
                  </div>
                </div>

                <div className='bg-muted/35 rounded-xl border p-3'>
                  <div className='text-muted-foreground text-[11px]'>
                    {t('End-to-End')} ({statTag})
                  </div>
                  <div className='mt-1 font-mono text-lg font-semibold tabular-nums'>
                    {formatPercentileValue(
                      displayLatency.ms,
                      displayLatency.overflow
                    )}
                  </div>
                  <div className='text-muted-foreground mt-0.5 font-mono text-[11px] tabular-nums'>
                    {latencyPercentiles
                      ? `P50 ${formatPercentileValue(latencyPercentiles.p50_ms, latencyPercentiles.p50_overflow)} · ${t('Avg')} ${formatLatency(avgLatencyMs)}`
                      : t('End-to-end duration')}
                  </div>
                </div>

                <div className='bg-muted/35 rounded-xl border p-3'>
                  <div className='text-muted-foreground text-[11px]'>
                    {t('Throughput')}
                  </div>
                  <div className='mt-1 font-mono text-lg font-semibold tabular-nums'>
                    {formatThroughput(avgTps)}
                  </div>
                  <div className='text-muted-foreground mt-0.5 text-[11px]'>
                    {t('Average output tokens per second')}
                  </div>
                </div>
              </div>

              <LatencyDistributionCard
                metric={distMetric}
                onMetricChange={setDistMetric}
                avgMs={distMetric === 'ttft' ? avgTtftMs : avgLatencyMs}
                percentiles={
                  distMetric === 'ttft' ? ttftPercentiles : latencyPercentiles
                }
                histogram={
                  distMetric === 'ttft' ? ttftHistogram : latencyHistogram
                }
                isLoading={isDetailLoading}
              />

              <div className='space-y-3 rounded-xl border p-3.5'>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-xs font-semibold'>
                    {t('Interval Trend')}
                  </span>
                  <div className='bg-muted/60 inline-flex rounded-lg p-0.5 text-[11px]'>
                    <button
                      type='button'
                      onClick={() => setChartTab('latency')}
                      className={cn(
                        'rounded-md px-2 py-0.5 font-medium transition-colors',
                        chartTab === 'latency'
                          ? 'bg-background text-foreground shadow-2xs'
                          : 'text-muted-foreground hover:text-foreground'
                      )}
                    >
                      {hasPercentileSeries
                        ? t('Percentiles (s)')
                        : t('Latency (s)')}
                    </button>
                    <button
                      type='button'
                      onClick={() => setChartTab('availability')}
                      className={cn(
                        'rounded-md px-2 py-0.5 font-medium transition-colors',
                        chartTab === 'availability'
                          ? 'bg-background text-foreground shadow-2xs'
                          : 'text-muted-foreground hover:text-foreground'
                      )}
                    >
                      {t('Availability')}
                    </button>
                  </div>
                </div>

                {isDetailLoading && (
                  <Skeleton className='h-44 w-full rounded-lg' />
                )}

                {!isDetailLoading && isDetailError && (
                  <div className='text-muted-foreground flex h-44 flex-col items-center justify-center gap-2 text-xs'>
                    <AlertCircle
                      className='text-destructive size-5'
                      aria-hidden='true'
                    />
                    <span>{t('Failed to load performance health data')}</span>
                    <Button
                      variant='outline'
                      size='xs'
                      onClick={() => void detailQuery.refetch()}
                    >
                      {t('Retry')}
                    </Button>
                  </div>
                )}

                {!isDetailLoading &&
                  !isDetailError &&
                  chartData.length === 0 && (
                    <div className='text-muted-foreground flex h-44 items-center justify-center text-xs'>
                      {t('No requests recorded in this window')}
                    </div>
                  )}

                {!isDetailLoading &&
                  !isDetailError &&
                  chartData.length > 0 &&
                  chartTab === 'availability' && (
                    <ChartContainer
                      config={availabilityChartConfig}
                      className='h-44 w-full'
                    >
                      <BarChart
                        data={chartData}
                        margin={{ top: 8, right: 6, left: -18, bottom: 0 }}
                      >
                        <CartesianGrid vertical={false} strokeDasharray='3 3' />
                        <XAxis
                          dataKey='label'
                          tickLine={false}
                          axisLine={false}
                          minTickGap={24}
                          fontSize={10}
                        />
                        <YAxis
                          domain={[0, 100]}
                          tickLine={false}
                          axisLine={false}
                          fontSize={10}
                          tickFormatter={(value: number) => `${value}%`}
                        />
                        <ChartTooltip
                          content={
                            <ChartTooltipContent
                              formatter={(value) =>
                                `${Number(value).toFixed(1)}%`
                              }
                            />
                          }
                        />
                        <Bar dataKey='success_rate' radius={[3, 3, 0, 0]}>
                          {chartData.map((entry) => (
                            <Cell
                              key={entry.key}
                              fill={getSuccessRateColor(entry.success_rate)}
                            />
                          ))}
                        </Bar>
                      </BarChart>
                    </ChartContainer>
                  )}

                {!isDetailLoading &&
                  !isDetailError &&
                  chartData.length > 0 &&
                  chartTab === 'latency' &&
                  hasPercentileSeries && (
                    <div className='space-y-1.5'>
                      <div className='text-muted-foreground flex flex-wrap items-center gap-3 font-mono text-[10.5px]'>
                        <span className='inline-flex items-center gap-1'>
                          <span className='inline-block h-0.5 w-3 bg-blue-600' />
                          P50
                        </span>
                        <span className='inline-flex items-center gap-1'>
                          <span className='inline-block h-0.5 w-3 bg-red-500' />
                          {t('Avg')}
                        </span>
                        <span className='inline-flex items-center gap-1'>
                          <span className='inline-block h-0.5 w-3 bg-amber-500' />
                          P90
                        </span>
                        <span className='inline-flex items-center gap-1'>
                          <span className='inline-block h-0.5 w-3 bg-purple-500' />
                          P99
                        </span>
                      </div>
                      <ChartContainer
                        config={latencyChartConfig}
                        className='h-44 w-full'
                      >
                        <LineChart
                          data={chartData}
                          margin={{ top: 8, right: 6, left: -18, bottom: 0 }}
                        >
                          <CartesianGrid
                            vertical={false}
                            strokeDasharray='3 3'
                          />
                          <XAxis
                            dataKey='label'
                            tickLine={false}
                            axisLine={false}
                            minTickGap={24}
                            fontSize={10}
                          />
                          <YAxis
                            tickLine={false}
                            axisLine={false}
                            fontSize={10}
                            tickFormatter={(value: number) => `${value}s`}
                          />
                          <ChartTooltip
                            content={({ active, payload, label }) => {
                              if (!active || !payload || payload.length === 0) {
                                return null
                              }
                              return (
                                <div className='bg-popover text-popover-foreground rounded-lg border px-2.5 py-1.5 font-mono text-[11px] shadow-md'>
                                  <div className='mb-1 font-semibold'>
                                    {String(label ?? '')}
                                  </div>
                                  <div className='space-y-0.5'>
                                    {payload.map((entry) => {
                                      const key = String(entry.dataKey ?? '')
                                      const cfg = latencyChartConfig[key]
                                      const seriesLabel =
                                        cfg?.label ?? String(entry.name ?? key)
                                      return (
                                        <div
                                          key={key}
                                          className='flex items-center justify-between gap-3'
                                        >
                                          <span className='inline-flex items-center gap-1.5'>
                                            <span
                                              className='inline-block size-2 rounded-full'
                                              style={{
                                                backgroundColor:
                                                  entry.color ?? cfg?.color,
                                              }}
                                            />
                                            <span className='text-muted-foreground'>
                                              {seriesLabel}
                                            </span>
                                          </span>
                                          <span className='font-semibold tabular-nums'>
                                            {Number(entry.value).toFixed(2)}s
                                          </span>
                                        </div>
                                      )
                                    })}
                                  </div>
                                </div>
                              )
                            }}
                          />
                          <Line
                            type='monotone'
                            dataKey='p50_s'
                            stroke='var(--color-p50_s)'
                            strokeWidth={2}
                            dot={false}
                          />
                          <Line
                            type='monotone'
                            dataKey='avg_s'
                            stroke='var(--color-avg_s)'
                            strokeWidth={1.5}
                            strokeDasharray='2 2'
                            dot={false}
                          />
                          <Line
                            type='monotone'
                            dataKey='p90_s'
                            stroke='var(--color-p90_s)'
                            strokeWidth={1.6}
                            strokeDasharray='5 3'
                            dot={false}
                          />
                          <Line
                            type='monotone'
                            dataKey='p99_s'
                            stroke='var(--color-p99_s)'
                            strokeWidth={1.5}
                            strokeDasharray='3 3'
                            dot={false}
                          />
                        </LineChart>
                      </ChartContainer>
                    </div>
                  )}

                {!isDetailLoading &&
                  !isDetailError &&
                  chartData.length > 0 &&
                  chartTab === 'latency' &&
                  !hasPercentileSeries && (
                    <ChartContainer
                      config={latencyChartConfig}
                      className='h-44 w-full'
                    >
                      <AreaChart
                        data={chartData}
                        margin={{ top: 8, right: 6, left: -18, bottom: 0 }}
                      >
                        <CartesianGrid vertical={false} strokeDasharray='3 3' />
                        <XAxis
                          dataKey='label'
                          tickLine={false}
                          axisLine={false}
                          minTickGap={24}
                          fontSize={10}
                        />
                        <YAxis
                          tickLine={false}
                          axisLine={false}
                          fontSize={10}
                          tickFormatter={(value: number) => `${value}s`}
                        />
                        <ChartTooltip
                          content={
                            <ChartTooltipContent
                              formatter={(value) =>
                                `${Number(value).toFixed(2)}s`
                              }
                            />
                          }
                        />
                        <Area
                          type='monotone'
                          dataKey='latency_s'
                          stroke='var(--color-latency_s)'
                          fill='var(--color-latency_s)'
                          fillOpacity={0.14}
                          strokeWidth={1.75}
                        />
                        <Area
                          type='monotone'
                          dataKey='ttft_s'
                          stroke='var(--color-ttft_s)'
                          fill='var(--color-ttft_s)'
                          fillOpacity={0.18}
                          strokeWidth={1.75}
                        />
                      </AreaChart>
                    </ChartContainer>
                  )}
              </div>

              {siblingModels.length > 1 && (
                <div className='space-y-2'>
                  <div className='flex items-center justify-between'>
                    <h4 className='text-xs font-semibold'>
                      {t('Same model across routes')} ({siblingModels.length})
                    </h4>
                    <span className='text-muted-foreground text-[11px]'>
                      {t('Click to compare')}
                    </span>
                  </div>
                  <div className='divide-y overflow-hidden rounded-xl border'>
                    {siblingModels.map((item) => {
                      const isCurrent =
                        item.route_line_id === model.route_line_id
                      const itemIdle = !item.has_data

                      return (
                        <button
                          key={item.route_line_id}
                          type='button'
                          onClick={() => props.onSwitchModel(item)}
                          className={cn(
                            'flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left text-xs transition-colors',
                            isCurrent ? 'bg-accent/70' : 'hover:bg-muted/40'
                          )}
                        >
                          <div className='min-w-0 flex-1'>
                            <div className='flex items-center gap-1.5 font-medium'>
                              <span className='truncate'>
                                {item.route_line_name}
                              </span>
                              {isCurrent && (
                                <Badge
                                  variant='secondary'
                                  className='h-4 px-1.5 text-[10px]'
                                >
                                  {t('Current')}
                                </Badge>
                              )}
                            </div>
                            <div className='text-muted-foreground mt-0.5 flex items-center gap-2 font-mono text-[11px] tabular-nums'>
                              <span>TTFT {formatLatency(item.avg_ttft_ms)}</span>
                              <span>·</span>
                              <span>
                                {t('Avg Latency')}{' '}
                                {formatLatency(item.avg_latency_ms)}
                              </span>
                              <span>·</span>
                              <span>{formatThroughput(item.avg_tps)}</span>
                            </div>
                          </div>

                          <div className='flex shrink-0 items-center gap-1.5'>
                            {itemIdle ? (
                              <span className='text-muted-foreground text-[11px]'>
                                {t('No traffic')}
                              </span>
                            ) : (
                              <>
                                <span
                                  className={cn(
                                    'size-1.5 rounded-full',
                                    getSuccessRateDotClass(item.success_rate)
                                  )}
                                  aria-hidden='true'
                                />
                                <span
                                  className={cn(
                                    'font-mono font-semibold tabular-nums',
                                    getSuccessRateTextClass(item.success_rate)
                                  )}
                                >
                                  {formatUptimePct(item.success_rate)}
                                </span>
                              </>
                            )}
                            {!isCurrent && (
                              <ArrowUpRight
                                className='text-muted-foreground size-3.5'
                                aria-hidden='true'
                              />
                            )}
                          </div>
                        </button>
                      )
                    })}
                  </div>
                </div>
              )}
            </div>
          </div>
        )}
      </SheetContent>
    </Sheet>
  )
}
