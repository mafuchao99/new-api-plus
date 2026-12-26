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
import { ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { MiniUptimeBars } from '@/features/performance-metrics/components/mini-uptime-bars'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type { RoutePerfModelSummary } from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import { getHealthTier, inferModelFamily } from '../lib/health-status'
import {
  diagnoseLatencyDistribution,
  formatPercentileValue,
  getLatencyStatLabelKey,
  resolveLatencyValue,
} from '../lib/percentiles'
import type {
  LatencyStatMode,
  ModelHealthFilter,
  ModelSortMode,
} from '../types'

const PAGE_SIZE = 12

type ModelHealthTableProps = {
  models: RoutePerfModelSummary[]
  showRouteColumn: boolean
  statMode: LatencyStatMode
  healthFilter: ModelHealthFilter
  sortMode: ModelSortMode
  onHealthFilterChange: (filter: ModelHealthFilter) => void
  onSortModeChange: (mode: ModelSortMode) => void
  onSelectModel: (model: RoutePerfModelSummary) => void
  onSelectRoute: (routeId: string) => void
}

function compareOptionalDesc(a: number | null, b: number | null): number {
  const aHas = a !== null ? 1 : 0
  const bHas = b !== null ? 1 : 0
  if (aHas !== bHas) return bHas - aHas
  if (a !== null && b !== null && b !== a) {
    return b - a
  }
  return 0
}

function compareModels(
  a: RoutePerfModelSummary,
  b: RoutePerfModelSummary,
  sortMode: ModelSortMode,
  statMode: LatencyStatMode
): number {
  const aActive = a.has_data ? 1 : 0
  const bActive = b.has_data ? 1 : 0
  if (aActive !== bActive) return bActive - aActive

  const aTtft = resolveLatencyValue(a.avg_ttft_ms, a.ttft_percentiles, statMode).ms
  const bTtft = resolveLatencyValue(b.avg_ttft_ms, b.ttft_percentiles, statMode).ms
  const aLat = resolveLatencyValue(
    a.avg_latency_ms,
    a.latency_percentiles,
    statMode
  ).ms
  const bLat = resolveLatencyValue(
    b.avg_latency_ms,
    b.latency_percentiles,
    statMode
  ).ms

  if (sortMode === 'success_asc') {
    if (a.success_rate !== b.success_rate) {
      return a.success_rate - b.success_rate
    }
    const latCmp = compareOptionalDesc(aLat, bLat)
    if (latCmp !== 0) return latCmp
    return b.avg_latency_ms - a.avg_latency_ms
  }
  if (sortMode === 'ttft_desc') {
    const ttftCmp = compareOptionalDesc(aTtft, bTtft)
    if (ttftCmp !== 0) return ttftCmp
    const latCmp = compareOptionalDesc(aLat, bLat)
    if (latCmp !== 0) return latCmp
    return b.avg_ttft_ms - a.avg_ttft_ms
  }
  if (sortMode === 'tps_desc') {
    if (b.avg_tps !== a.avg_tps) {
      return b.avg_tps - a.avg_tps
    }
    return a.model_name.localeCompare(b.model_name)
  }

  return a.model_name.localeCompare(b.model_name)
}

export function ModelHealthTable(props: ModelHealthTableProps) {
  const { t } = useTranslation()
  const [searchQuery, setSearchQuery] = useState('')
  const [familyFilter, setFamilyFilter] = useState('all')
  const [hideIdle, setHideIdle] = useState(true)
  const [page, setPage] = useState(1)

  const counts = useMemo(() => {
    let down = 0
    let degraded = 0
    let healthy = 0
    let idle = 0
    const families = new Set<string>()

    for (const model of props.models) {
      families.add(inferModelFamily(model.model_name))
      const tier = getHealthTier(model.has_data, model.success_rate)
      if (tier === 'down') down += 1
      else if (tier === 'degraded') degraded += 1
      else if (tier === 'healthy') healthy += 1
      else idle += 1
    }

    return {
      total: props.models.length,
      down,
      degraded,
      healthy,
      idle,
      families: [...families].sort((a, b) => a.localeCompare(b)),
    }
  }, [props.models])

  const effectiveFamilyFilter =
    familyFilter === 'all' || counts.families.includes(familyFilter)
      ? familyFilter
      : 'all'
  const hasActiveModels = counts.idle < counts.total
  const effectiveHideIdle = hideIdle && hasActiveModels

  const filteredModels = useMemo(() => {
    const keyword = searchQuery.trim().toLowerCase()
    const filtered = props.models.filter((model) => {
      const tier = getHealthTier(model.has_data, model.success_rate)
      if (effectiveHideIdle && tier === 'idle' && props.healthFilter === 'all') {
        return false
      }
      if (props.healthFilter === 'down' && tier !== 'down') return false
      if (props.healthFilter === 'degraded' && tier !== 'degraded') return false
      if (props.healthFilter === 'healthy' && tier !== 'healthy') return false
      if (
        effectiveFamilyFilter !== 'all' &&
        inferModelFamily(model.model_name) !== effectiveFamilyFilter
      ) {
        return false
      }
      if (
        keyword &&
        !model.model_name.toLowerCase().includes(keyword) &&
        !model.route_line_name.toLowerCase().includes(keyword)
      ) {
        return false
      }
      return true
    })

    return [...filtered].sort((a, b) =>
      compareModels(a, b, props.sortMode, props.statMode)
    )
  }, [
    props.models,
    props.healthFilter,
    props.sortMode,
    props.statMode,
    searchQuery,
    effectiveFamilyFilter,
    effectiveHideIdle,
  ])

  const maxTtftScaleMs = useMemo(() => {
    let maxVal = 30_000
    for (const m of filteredModels) {
      const p99 = m.ttft_percentiles?.p99_ms ?? m.avg_ttft_ms
      if (p99 > maxVal) maxVal = p99
    }
    return maxVal
  }, [filteredModels])

  const statTag = t(getLatencyStatLabelKey(props.statMode))

  const totalPages = Math.max(1, Math.ceil(filteredModels.length / PAGE_SIZE))
  const safePage = Math.min(page, totalPages)
  const pageModels = useMemo(() => {
    const start = (safePage - 1) * PAGE_SIZE
    return filteredModels.slice(start, start + PAGE_SIZE)
  }, [filteredModels, safePage])

  const familyItems = useMemo(
    () => [
      { value: 'all', label: t('All families') },
      ...counts.families.map((family) => ({ value: family, label: family })),
    ],
    [counts.families, t]
  )

  const sortItems = useMemo(
    () => [
      { value: 'success_asc', label: t('Sort: Lowest availability') },
      { value: 'tps_desc', label: t('Sort: Highest TPS') },
      { value: 'ttft_desc', label: t('Sort: Highest TTFT') },
      { value: 'name_asc', label: t('Sort: Name (A-Z)') },
    ],
    [t]
  )

  const handleHealthFilterClick = (next: ModelHealthFilter) => {
    props.onHealthFilterChange(next)
    setPage(1)
  }

  return (
    <div className='bg-card flex flex-col overflow-hidden rounded-xl border shadow-xs'>
      <div className='space-y-2.5 border-b p-3.5 sm:px-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex flex-wrap items-center gap-2'>
            <h4 className='text-sm font-semibold'>
              {t('Model Health Breakdown')}
            </h4>
            <span className='text-muted-foreground font-mono text-xs tabular-nums'>
              {t('{{shown}} / {{total}} items', {
                shown: filteredModels.length,
                total: counts.total,
              })}
            </span>
          </div>

          <div className='flex flex-wrap items-center gap-1.5'>
            <div className='bg-muted/60 inline-flex rounded-lg p-0.5 text-xs'>
              <button
                type='button'
                onClick={() => handleHealthFilterClick('all')}
                className={cn(
                  'rounded-md px-2.5 py-1 font-medium transition-colors',
                  props.healthFilter === 'all'
                    ? 'bg-background text-foreground shadow-2xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                {t('All')}
              </button>
              <button
                type='button'
                onClick={() => handleHealthFilterClick('down')}
                className={cn(
                  'inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition-colors',
                  props.healthFilter === 'down'
                    ? 'bg-background text-foreground shadow-2xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                <span>{t('Unhealthy')}</span>
                {counts.down > 0 && (
                  <span className='font-mono text-[11px] text-red-600 dark:text-red-400'>
                    {counts.down}
                  </span>
                )}
              </button>
              <button
                type='button'
                onClick={() => handleHealthFilterClick('degraded')}
                className={cn(
                  'inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition-colors',
                  props.healthFilter === 'degraded'
                    ? 'bg-background text-foreground shadow-2xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                <span>{t('Degraded')}</span>
                {counts.degraded > 0 && (
                  <span className='font-mono text-[11px] text-amber-600 dark:text-amber-400'>
                    {counts.degraded}
                  </span>
                )}
              </button>
              <button
                type='button'
                onClick={() => handleHealthFilterClick('healthy')}
                className={cn(
                  'inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition-colors',
                  props.healthFilter === 'healthy'
                    ? 'bg-background text-foreground shadow-2xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                <span>{t('Healthy')}</span>
                <span className='text-muted-foreground font-mono text-[11px]'>
                  {counts.healthy}
                </span>
              </button>
            </div>
          </div>
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <div className='relative min-w-48 flex-1'>
            <Search
              className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
              aria-hidden='true'
            />
            <Input
              value={searchQuery}
              onChange={(e) => {
                setSearchQuery(e.target.value)
                setPage(1)
              }}
              placeholder={t('Search models or routes...')}
              className='h-8 pl-8 text-xs'
            />
          </div>

          <Select
            items={familyItems}
            value={effectiveFamilyFilter}
            onValueChange={(value) => {
              if (value) {
                setFamilyFilter(value)
                setPage(1)
              }
            }}
          >
            <SelectTrigger size='sm' className='h-8 min-w-28 text-xs'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {familyItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>

          <Select
            items={sortItems}
            value={props.sortMode}
            onValueChange={(value) => {
              if (value) {
                props.onSortModeChange(value as ModelSortMode)
                setPage(1)
              }
            }}
          >
            <SelectTrigger size='sm' className='h-8 min-w-36 text-xs'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {sortItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>

          {counts.idle > 0 && hasActiveModels && props.healthFilter === 'all' && (
            <Button
              variant={hideIdle ? 'secondary' : 'outline'}
              size='sm'
              onClick={() => {
                setHideIdle((prev) => !prev)
                setPage(1)
              }}
              className='h-8 px-2.5 text-xs'
            >
              {hideIdle
                ? t('Show {{count}} idle', { count: counts.idle })
                : t('Hide idle')}
            </Button>
          )}
        </div>
      </div>

      <div className='overflow-x-auto'>
        <table className='w-full text-xs'>
          <thead>
            <tr className='bg-muted/40 text-muted-foreground border-b text-left text-[11px]'>
              <th className='px-4 py-2.5 font-medium'>{t('Model')}</th>
              {props.showRouteColumn && (
                <th className='px-2.5 py-2.5 font-medium'>{t('Route')}</th>
              )}
              <th className='hidden px-2.5 py-2.5 font-medium md:table-cell'>
                {t('Availability')}
              </th>
              <th className='px-2.5 py-2.5 text-right font-medium'>
                {t('Success rate')}
              </th>
              <th className='px-2.5 py-2.5 text-right font-medium'>
                {t('TTFT')} ({statTag})
              </th>
              <th className='hidden px-2.5 py-2.5 text-right font-medium sm:table-cell'>
                {t('End-to-End')} ({statTag})
              </th>
              <th className='px-2.5 py-2.5 text-right font-medium'>
                {t('TPS')}
              </th>
              <th className='w-8 py-2.5 pr-3' aria-label={t('Details')} />
            </tr>
          </thead>
          <tbody className='divide-y'>
            {pageModels.length === 0 ? (
              <tr>
                <td
                  colSpan={props.showRouteColumn ? 8 : 7}
                  className='text-muted-foreground px-4 py-12 text-center text-xs'
                >
                  {t('No models match the current filter')}
                </td>
              </tr>
            ) : (
              pageModels.map((model) => {
                const tier = getHealthTier(model.has_data, model.success_rate)
                const isIdle = tier === 'idle'
                const ttftPct = model.ttft_percentiles
                const latPct = model.latency_percentiles
                const displayTtft = resolveLatencyValue(
                  model.avg_ttft_ms,
                  ttftPct,
                  props.statMode
                )
                const displayLat = resolveLatencyValue(
                  model.avg_latency_ms,
                  latPct,
                  props.statMode
                )
                const diagnosis = diagnoseLatencyDistribution(ttftPct)
                const matchedTtftMeanMs = ttftPct?.mean_ms ?? model.avg_ttft_ms
                const p50LeftPct = ttftPct
                  ? Math.min(100, (ttftPct.p50_ms / maxTtftScaleMs) * 100)
                  : 0
                const p90LeftPct = ttftPct
                  ? Math.min(100, (ttftPct.p90_ms / maxTtftScaleMs) * 100)
                  : 0
                const p99LeftPct = ttftPct
                  ? Math.min(100, (ttftPct.p99_ms / maxTtftScaleMs) * 100)
                  : 0
                const avgLeftPct = ttftPct
                  ? Math.min(99, (matchedTtftMeanMs / maxTtftScaleMs) * 100)
                  : 0

                return (
                  <tr
                    key={`${model.route_line_id}:${model.model_name}`}
                    onClick={() => props.onSelectModel(model)}
                    className='hover:bg-muted/35 group cursor-pointer transition-colors'
                  >
                    <td className='px-4 py-2.5'>
                      <div className='flex flex-wrap items-center gap-1.5'>
                        <span className='font-mono text-[12px] font-medium whitespace-nowrap'>
                          {model.model_name}
                        </span>
                        {!isIdle && diagnosis?.kind === 'tail_skew' && (
                          <Badge
                            variant='outline'
                            className='h-4 border-amber-500/30 bg-amber-500/10 px-1.5 font-mono text-[10px] font-medium text-amber-700 dark:text-amber-300'
                          >
                            {t('Tail skew {{ratio}}x', {
                              ratio: diagnosis.meanToMedianRatio.toFixed(1),
                            })}
                          </Badge>
                        )}
                        {!isIdle && diagnosis?.kind === 'consistently_slow' && (
                          <Badge
                            variant='outline'
                            className='h-4 border-blue-500/30 bg-blue-500/10 px-1.5 text-[10px] font-medium text-blue-700 dark:text-blue-300'
                          >
                            {t('Consistently slow')}
                          </Badge>
                        )}
                      </div>
                    </td>

                    {props.showRouteColumn && (
                      <td className='px-2.5 py-2.5 whitespace-nowrap'>
                        <button
                          type='button'
                          onClick={(event) => {
                            event.stopPropagation()
                            props.onSelectRoute(model.route_line_id)
                          }}
                          className='hover:opacity-80'
                        >
                          <Badge
                            variant='secondary'
                            className='h-5 px-2 text-[10.5px] font-normal'
                          >
                            {model.route_line_name}
                          </Badge>
                        </button>
                      </td>
                    )}

                    <td className='hidden px-2.5 py-2.5 md:table-cell'>
                      {isIdle ? (
                        <span className='text-muted-foreground text-[11px]'>
                          {t('No traffic')}
                        </span>
                      ) : (
                        <MiniUptimeBars rates={model.recent_success_rates} />
                      )}
                    </td>

                    <td className='px-2.5 py-2.5 text-right whitespace-nowrap'>
                      {isIdle ? (
                        <span className='text-muted-foreground text-[11px]'>
                          —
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
                              getSuccessRateTextClass(model.success_rate)
                            )}
                          >
                            {formatUptimePct(model.success_rate)}
                          </span>
                        </span>
                      )}
                    </td>

                    <td className='px-2.5 py-2.5 text-right whitespace-nowrap'>
                      {isIdle ? (
                        <span className='text-muted-foreground font-mono'>
                          —
                        </span>
                      ) : (
                        <div className='inline-flex flex-col items-end gap-0.5'>
                          <span className='font-mono font-semibold tabular-nums'>
                            {formatPercentileValue(
                              displayTtft.ms,
                              displayTtft.overflow
                            )}
                          </span>
                          {ttftPct ? (
                            <>
                              <div
                                className='bg-muted relative h-1.5 w-24 overflow-hidden rounded-full'
                                title={`P50 ${formatPercentileValue(ttftPct.p50_ms, ttftPct.p50_overflow)} · ${t('Avg')} ${formatLatency(matchedTtftMeanMs)} · P90 ${formatPercentileValue(ttftPct.p90_ms, ttftPct.p90_overflow)} · P99 ${formatPercentileValue(ttftPct.p99_ms, ttftPct.p99_overflow)}`}
                              >
                                <div
                                  className='absolute top-0 bottom-0 rounded-full bg-blue-500/75'
                                  style={{
                                    left: `${p50LeftPct}%`,
                                    width: `${Math.max(2, p90LeftPct - p50LeftPct)}%`,
                                  }}
                                />
                                <div
                                  className='absolute top-0 bottom-0 bg-amber-500/80'
                                  style={{
                                    left: `${p90LeftPct}%`,
                                    width: `${Math.max(2, p99LeftPct - p90LeftPct)}%`,
                                  }}
                                />
                                <div
                                  className='absolute top-0 bottom-0 w-0.5 bg-red-500'
                                  style={{ left: `${avgLeftPct}%` }}
                                />
                              </div>
                              <span className='text-muted-foreground font-mono text-[10px] tabular-nums'>
                                {props.statMode === 'avg'
                                  ? `P50 ${formatPercentileValue(ttftPct.p50_ms, ttftPct.p50_overflow)} · P99 ${formatPercentileValue(ttftPct.p99_ms, ttftPct.p99_overflow)}`
                                  : `P90 ${formatPercentileValue(ttftPct.p90_ms, ttftPct.p90_overflow)} · ${t('Avg')} ${formatLatency(model.avg_ttft_ms)}`}
                              </span>
                            </>
                          ) : (
                            props.statMode !== 'avg' &&
                            model.avg_ttft_ms > 0 && (
                              <span className='text-muted-foreground font-mono text-[10px] tabular-nums'>
                                {t('Avg')} {formatLatency(model.avg_ttft_ms)}
                              </span>
                            )
                          )}
                        </div>
                      )}
                    </td>

                    <td className='text-muted-foreground hidden px-2.5 py-2.5 text-right whitespace-nowrap sm:table-cell'>
                      {isIdle ? (
                        <span className='font-mono'>—</span>
                      ) : (
                        <div className='inline-flex flex-col items-end gap-0.5'>
                          <span className='text-foreground font-mono font-medium tabular-nums'>
                            {formatPercentileValue(
                              displayLat.ms,
                              displayLat.overflow
                            )}
                          </span>
                          {latPct ? (
                            <span className='text-muted-foreground font-mono text-[10px] tabular-nums'>
                              {props.statMode === 'avg'
                                ? `P50 ${formatPercentileValue(latPct.p50_ms, latPct.p50_overflow)} · P99 ${formatPercentileValue(latPct.p99_ms, latPct.p99_overflow)}`
                                : `P90 ${formatPercentileValue(latPct.p90_ms, latPct.p90_overflow)} · ${t('Avg')} ${formatLatency(model.avg_latency_ms)}`}
                            </span>
                          ) : (
                            props.statMode !== 'avg' &&
                            model.avg_latency_ms > 0 && (
                              <span className='text-muted-foreground font-mono text-[10px] tabular-nums'>
                                {t('Avg')} {formatLatency(model.avg_latency_ms)}
                              </span>
                            )
                          )}
                        </div>
                      )}
                    </td>

                    <td className='px-2.5 py-2.5 text-right font-mono whitespace-nowrap tabular-nums'>
                      {formatThroughput(model.avg_tps)}
                    </td>

                    <td className='py-2.5 pr-3 text-right'>
                      <ChevronRight
                        className='text-muted-foreground/40 group-hover:text-foreground inline size-4 transition-colors'
                        aria-hidden='true'
                      />
                    </td>
                  </tr>
                )
              })
            )}
          </tbody>
        </table>
      </div>

      {filteredModels.length > PAGE_SIZE && (
        <div className='flex items-center justify-between border-t px-4 py-2.5 text-xs'>
          <span className='text-muted-foreground tabular-nums'>
            {t('Page {{page}} of {{total}}', {
              page: safePage,
              total: totalPages,
            })}
          </span>
          <div className='flex items-center gap-1.5'>
            <Button
              variant='outline'
              size='xs'
              disabled={safePage <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className='h-7 gap-1 px-2'
            >
              <ChevronLeft className='size-3.5' aria-hidden='true' />
              {t('Previous')}
            </Button>
            <Button
              variant='outline'
              size='xs'
              disabled={safePage >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              className='h-7 gap-1 px-2'
            >
              {t('Next')}
              <ChevronRight className='size-3.5' aria-hidden='true' />
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}
