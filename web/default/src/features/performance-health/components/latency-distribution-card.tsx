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
import { useTranslation } from 'react-i18next'
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ReferenceLine,
  XAxis,
  YAxis,
} from 'recharts'

import {
  ChartContainer,
  ChartTooltip,
  type ChartConfig,
} from '@/components/ui/chart'
import { Skeleton } from '@/components/ui/skeleton'
import { formatLatency } from '@/features/performance-metrics/lib/format'
import type {
  LatencyHistogramBucket,
  LatencyPercentiles,
} from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import {
  diagnoseLatencyDistribution,
  formatPercentileValue,
} from '../lib/percentiles'

export type DetailLatencyMetric = 'ttft' | 'latency'

type LatencyDistributionCardProps = {
  metric: DetailLatencyMetric
  onMetricChange: (metric: DetailLatencyMetric) => void
  avgMs: number
  percentiles: LatencyPercentiles | undefined
  histogram: LatencyHistogramBucket[] | undefined
  isLoading?: boolean
}

type HistogramPoint = {
  label: string
  max_ms: number
  pct: number
  cumPct: number
  fill: string
}

function findQuantileBucketLabel(
  histogram: LatencyHistogramBucket[],
  targetMs: number,
  overflow?: boolean
): string | null {
  if (histogram.length === 0 || targetMs <= 0) return null
  if (overflow) {
    return histogram.at(-1)?.label ?? null
  }
  for (const bucket of histogram) {
    if (bucket.max_ms <= 0 || targetMs <= bucket.max_ms) {
      return bucket.label
    }
  }
  return histogram.at(-1)?.label ?? null
}

export function LatencyDistributionCard(props: LatencyDistributionCardProps) {
  const { t } = useTranslation()

  const percentiles = props.percentiles
  const histogram = props.histogram

  const diagnosis = useMemo(
    () => diagnoseLatencyDistribution(percentiles),
    [percentiles]
  )

  const chartData = useMemo<HistogramPoint[]>(() => {
    if (!histogram || histogram.length === 0) return []
    const p90 = percentiles?.p90_ms ?? Number.POSITIVE_INFINITY
    const p99 = percentiles?.p99_ms ?? Number.POSITIVE_INFINITY
    const p90Overflow = Boolean(percentiles?.p90_overflow)
    const p99Overflow = Boolean(percentiles?.p99_overflow)

    return histogram.map((bucket, idx) => {
      // Classify strictly by bucket lower bound so a bucket straddling P90/P99
      // is never falsely painted as 100% beyond the tail threshold.
      const prevMaxMs = idx === 0 ? 0 : (histogram[idx - 1]?.max_ms ?? 0)
      let fill = '#3b82f6'
      if (!p99Overflow && prevMaxMs >= p99) {
        fill = '#a855f7'
      } else if (!p90Overflow && prevMaxMs >= p90) {
        fill = '#f59e0b'
      }
      return {
        label: bucket.label,
        max_ms: bucket.max_ms,
        pct: bucket.share_pct,
        cumPct: bucket.cum_pct,
        fill,
      }
    })
  }, [histogram, percentiles])

  const chartConfig = useMemo<ChartConfig>(
    () => ({
      pct: {
        label: t('Share (%)'),
        color: 'var(--chart-1)',
      },
    }),
    [t]
  )

  const matchedMeanMs = percentiles?.mean_ms ?? props.avgMs

  const p50Label =
    histogram && percentiles
      ? findQuantileBucketLabel(
          histogram,
          percentiles.p50_ms,
          percentiles.p50_overflow
        )
      : null
  const avgLabel =
    histogram && matchedMeanMs > 0
      ? findQuantileBucketLabel(histogram, matchedMeanMs, false)
      : null
  const p90Label =
    histogram && percentiles
      ? findQuantileBucketLabel(
          histogram,
          percentiles.p90_ms,
          percentiles.p90_overflow
        )
      : null

  const ratioLabel = diagnosis
    ? `${diagnosis.meanToMedianRatio.toFixed(1)}x`
    : '—'

  const tiles = percentiles
    ? [
        {
          key: 'p30',
          label: 'P30',
          value: formatPercentileValue(
            percentiles.p30_ms,
            percentiles.p30_overflow
          ),
          note: t('Fastest 30%'),
          highlight: 'default' as const,
        },
        {
          key: 'p50',
          label: t('P50 Median'),
          value: formatPercentileValue(
            percentiles.p50_ms,
            percentiles.p50_overflow
          ),
          note: t('Typical UX'),
          highlight: 'median' as const,
        },
        {
          key: 'p90',
          label: 'P90',
          value: formatPercentileValue(
            percentiles.p90_ms,
            percentiles.p90_overflow
          ),
          note: t('Heavy load'),
          highlight: 'default' as const,
        },
        {
          key: 'p95',
          label: 'P95',
          value: formatPercentileValue(
            percentiles.p95_ms,
            percentiles.p95_overflow
          ),
          note: t('Slow 5%'),
          highlight: 'default' as const,
        },
        {
          key: 'p99',
          label: 'P99',
          value: formatPercentileValue(
            percentiles.p99_ms,
            percentiles.p99_overflow
          ),
          note: t('Extreme tail'),
          highlight: 'default' as const,
        },
        {
          key: 'avg',
          label: t('Success Avg'),
          value: formatLatency(matchedMeanMs),
          note: diagnosis
            ? t('{{ratio}} of P50', { ratio: ratioLabel })
            : t('Matched sample mean'),
          highlight:
            diagnosis?.kind === 'tail_skew'
              ? ('warn' as const)
              : ('default' as const),
        },
      ]
    : []

  return (
    <div className='space-y-3 rounded-xl border p-3.5'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='text-xs font-semibold'>
          {t('Percentile & Histogram Distribution')}
        </span>

        <div className='bg-muted/60 inline-flex rounded-lg p-0.5 text-[11px]'>
          <button
            type='button'
            onClick={() => props.onMetricChange('ttft')}
            className={cn(
              'rounded-md px-2 py-0.5 font-medium transition-colors',
              props.metric === 'ttft'
                ? 'bg-background text-foreground shadow-2xs'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {t('TTFT')}
          </button>
          <button
            type='button'
            onClick={() => props.onMetricChange('latency')}
            className={cn(
              'rounded-md px-2 py-0.5 font-medium transition-colors',
              props.metric === 'latency'
                ? 'bg-background text-foreground shadow-2xs'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            {t('End-to-End')}
          </button>
        </div>
      </div>

      {!percentiles && props.isLoading && (
        <Skeleton className='h-44 w-full rounded-lg' />
      )}

      {!percentiles && !props.isLoading && (
        <div className='text-muted-foreground py-4 text-center text-xs'>
          {props.metric === 'ttft'
            ? t(
                'No streaming TTFT percentile data in this window. Switch to End-to-End to inspect non-streaming latency.'
              )
            : t(
                'Percentile and histogram data will appear once new successful requests are collected.'
              )}
        </div>
      )}

      {percentiles && (
        <>
          <div className='grid grid-cols-3 gap-2'>
            {tiles.map((tile) => (
              <div
                key={tile.key}
                className={cn(
                  'rounded-lg border px-2.5 py-2',
                  tile.highlight === 'median' &&
                    'border-blue-500/35 bg-blue-500/[0.06]',
                  tile.highlight === 'warn' &&
                    'border-red-500/35 bg-red-500/[0.05]',
                  tile.highlight === 'default' && 'bg-muted/35'
                )}
              >
                <div className='text-muted-foreground text-[10.5px]'>
                  {tile.label}
                </div>
                <div className='mt-0.5 font-mono text-sm font-semibold tabular-nums'>
                  {tile.value}
                </div>
                <div className='text-muted-foreground text-[10px]'>
                  {tile.note}
                </div>
              </div>
            ))}
          </div>

          {diagnosis && (
            <div className='bg-muted/40 flex items-start gap-2 rounded-lg border px-2.5 py-2 text-[11px] leading-relaxed'>
              <span
                className={cn(
                  'mt-1.5 size-1.5 shrink-0 rounded-full',
                  diagnosis.kind === 'tail_skew' && 'bg-amber-500',
                  diagnosis.kind === 'consistently_slow' && 'bg-blue-500',
                  diagnosis.kind === 'healthy' && 'bg-emerald-500'
                )}
                aria-hidden='true'
              />
              <span className='text-muted-foreground'>
                {diagnosis.kind === 'tail_skew' &&
                  t(
                    'Success mean ({{avg}}) is {{ratio}}x of P50 ({{p50}}). Most successful requests finish faster than the average, while a high-latency tail lifts the mean.',
                    {
                      avg: formatLatency(diagnosis.matchedMeanMs),
                      ratio: diagnosis.meanToMedianRatio.toFixed(1),
                      p50: formatPercentileValue(
                        percentiles.p50_ms,
                        percentiles.p50_overflow
                      ),
                    }
                  )}
                {diagnosis.kind === 'consistently_slow' &&
                  t(
                    'P50 ({{p50}}) is close to the success mean ({{avg}}), indicating latency is concentrated in a higher band across typical requests.',
                    {
                      p50: formatPercentileValue(
                        percentiles.p50_ms,
                        percentiles.p50_overflow
                      ),
                      avg: formatLatency(diagnosis.matchedMeanMs),
                    }
                  )}
                {diagnosis.kind === 'healthy' &&
                  t(
                    'Distribution is balanced with P50 at {{p50}} and P90 at {{p90}}, without severe tail skew.',
                    {
                      p50: formatPercentileValue(
                        percentiles.p50_ms,
                        percentiles.p50_overflow
                      ),
                      p90: formatPercentileValue(
                        percentiles.p90_ms,
                        percentiles.p90_overflow
                      ),
                    }
                  )}
              </span>
            </div>
          )}

          {props.isLoading && <Skeleton className='h-44 w-full rounded-lg' />}

          {!props.isLoading && chartData.length > 0 && (
            <div className='space-y-1.5'>
              <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 text-[10.5px]'>
                <span>{t('Latency Histogram (bucket share %)')}</span>
                <span className='flex flex-wrap items-center gap-2.5 font-mono'>
                  <span className='inline-flex items-center gap-1'>
                    <span className='inline-block h-2 w-2 rounded-xs bg-blue-500' />
                    {t('Body')}
                  </span>
                  <span className='inline-flex items-center gap-1'>
                    <span className='inline-block h-2 w-2 rounded-xs bg-amber-500' />
                    &gt;P90
                  </span>
                  <span className='inline-flex items-center gap-1'>
                    <span className='inline-block h-2 w-2 rounded-xs bg-purple-500' />
                    &gt;P99
                  </span>
                </span>
              </div>

              <ChartContainer config={chartConfig} className='h-44 w-full'>
                <BarChart
                  data={chartData}
                  margin={{ top: 16, right: 8, left: -18, bottom: 0 }}
                >
                  <CartesianGrid vertical={false} strokeDasharray='3 3' />
                  <XAxis
                    dataKey='label'
                    tickLine={false}
                    axisLine={false}
                    interval={1}
                    fontSize={10}
                  />
                  <YAxis
                    tickLine={false}
                    axisLine={false}
                    fontSize={10}
                    tickFormatter={(value: number) => `${value}%`}
                  />
                  <ChartTooltip
                    content={({ active, payload }) => {
                      if (!active || !payload || payload.length === 0) {
                        return null
                      }
                      const item = payload[0]?.payload as
                        | HistogramPoint
                        | undefined
                      if (!item) return null
                      return (
                        <div className='bg-popover text-popover-foreground rounded-lg border px-2.5 py-1.5 font-mono text-[11px] shadow-md'>
                          <div className='font-semibold'>{item.label}</div>
                          <div className='text-muted-foreground mt-0.5 space-y-0.5'>
                            <div>
                              {t('Share')}: {item.pct}%
                            </div>
                            <div>
                              {t('Cumulative')}: {item.cumPct}%
                            </div>
                          </div>
                        </div>
                      )
                    }}
                  />
                  {p50Label && (
                    <ReferenceLine
                      x={p50Label}
                      stroke='#2563eb'
                      strokeWidth={1.5}
                      label={{
                        value: 'P50',
                        position: 'top',
                        fill: '#2563eb',
                        fontSize: 10,
                      }}
                    />
                  )}
                  {avgLabel && avgLabel !== p50Label && (
                    <ReferenceLine
                      x={avgLabel}
                      stroke='#ef4444'
                      strokeWidth={1.5}
                      strokeDasharray='3 2'
                      label={{
                        value: t('Avg'),
                        position: 'top',
                        fill: '#ef4444',
                        fontSize: 10,
                      }}
                    />
                  )}
                  {p90Label &&
                    p90Label !== avgLabel &&
                    p90Label !== p50Label && (
                      <ReferenceLine
                        x={p90Label}
                        stroke='#d97706'
                        strokeWidth={1.5}
                        strokeDasharray='3 2'
                        label={{
                          value: 'P90',
                          position: 'top',
                          fill: '#d97706',
                          fontSize: 10,
                        }}
                      />
                    )}
                  <Bar dataKey='pct' radius={[3, 3, 0, 0]}>
                    {chartData.map((entry) => (
                      <Cell
                        key={entry.label}
                        fill={entry.fill}
                        fillOpacity={0.78}
                      />
                    ))}
                  </Bar>
                </BarChart>
              </ChartContainer>
            </div>
          )}
        </>
      )}
    </div>
  )
}
