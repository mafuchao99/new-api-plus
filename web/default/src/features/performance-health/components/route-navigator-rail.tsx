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
import { ArrowDownWideNarrow, Layers, Search, Star } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { MiniUptimeBars } from '@/features/performance-metrics/components/mini-uptime-bars'
import {
  formatThroughput,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type {
  RoutePerfOverviewSummary,
  RoutePerfSummary,
} from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import { getHealthTier, getHealthTierDotClass } from '../lib/health-status'
import type { RouteFilterStatus, RouteSortMode } from '../types'

type RouteNavigatorRailProps = {
  overview: RoutePerfOverviewSummary | null
  routes: RoutePerfSummary[]
  selectedRouteId: string | null
  searchQuery: string
  statusFilter: RouteFilterStatus
  hideIdle: boolean
  sortMode: RouteSortMode
  onSelectRoute: (routeId: string | null) => void
  onSearchChange: (value: string) => void
  onStatusFilterChange: (status: RouteFilterStatus) => void
  onHideIdleChange: (hide: boolean) => void
  onSortModeChange: (mode: RouteSortMode) => void
}

function getTierPriority(tier: ReturnType<typeof getHealthTier>): number {
  switch (tier) {
    case 'down':
      return 0
    case 'degraded':
      return 1
    case 'healthy':
      return 2
    case 'idle':
      return 3
  }
}

export function RouteNavigatorRail(props: RouteNavigatorRailProps) {
  const { t } = useTranslation()

  const summary = useMemo(() => {
    let totalModels = 0
    let issueCount = 0
    let healthyCount = 0
    let idleCount = 0

    for (const route of props.routes) {
      totalModels += route.models.length
      const tier = getHealthTier(route.has_data, route.success_rate)
      if (tier === 'down' || tier === 'degraded') issueCount += 1
      else if (tier === 'healthy') healthyCount += 1
      else idleCount += 1
    }

    return {
      totalModels,
      globalRate: props.overview?.has_data
        ? props.overview.success_rate
        : Number.NaN,
      issueCount,
      healthyCount,
      idleCount,
    }
  }, [props.routes, props.overview])

  const hasActiveRoutes = summary.idleCount < props.routes.length
  const effectiveHideIdle = props.hideIdle && hasActiveRoutes

  const visibleRoutes = useMemo(() => {
    const keyword = props.searchQuery.trim().toLowerCase()
    const filtered = props.routes.filter((route) => {
      const tier = getHealthTier(route.has_data, route.success_rate)
      if (
        effectiveHideIdle &&
        tier === 'idle' &&
        props.selectedRouteId !== route.route_line_id
      ) {
        return false
      }
      if (
        props.statusFilter === 'issues' &&
        tier !== 'down' &&
        tier !== 'degraded'
      ) {
        return false
      }
      if (props.statusFilter === 'healthy' && tier !== 'healthy') {
        return false
      }
      if (keyword && !route.route_line_name.toLowerCase().includes(keyword)) {
        return false
      }
      return true
    })

    return [...filtered].sort((a, b) => {
      const tierA = getHealthTier(a.has_data, a.success_rate)
      const tierB = getHealthTier(b.has_data, b.success_rate)
      if (props.sortMode === 'issues') {
        const diff = getTierPriority(tierA) - getTierPriority(tierB)
        if (diff !== 0) return diff
        if (tierA === 'down' || tierA === 'degraded') {
          return a.success_rate - b.success_rate
        }
        return b.avg_tps - a.avg_tps
      }
      return a.route_line_name.localeCompare(b.route_line_name)
    })
  }, [
    props.routes,
    props.searchQuery,
    props.statusFilter,
    effectiveHideIdle,
    props.sortMode,
    props.selectedRouteId,
  ])

  const nextSortMode: RouteSortMode =
    props.sortMode === 'issues' ? 'name' : 'issues'

  return (
    <aside className='bg-card flex flex-col overflow-hidden rounded-xl border shadow-xs lg:w-72 lg:shrink-0 xl:w-80'>
      <div className='space-y-2.5 border-b p-3'>
        <div className='flex items-center justify-between gap-2'>
          <span className='text-xs font-semibold tracking-tight'>
            {t('Routes')} ({props.routes.length})
          </span>
          <Button
            variant='ghost'
            size='xs'
            onClick={() => props.onSortModeChange(nextSortMode)}
            className='text-muted-foreground hover:text-foreground h-6 gap-1 px-1.5 text-[11px]'
          >
            <ArrowDownWideNarrow className='size-3' aria-hidden='true' />
            {props.sortMode === 'issues' ? t('Issues first') : t('By name')}
          </Button>
        </div>

        <div className='relative'>
          <Search
            className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
            aria-hidden='true'
          />
          <Input
            value={props.searchQuery}
            onChange={(e) => props.onSearchChange(e.target.value)}
            placeholder={t('Search routes...')}
            className='h-8 pl-8 text-xs'
          />
        </div>

        <div className='flex items-center justify-between gap-1.5'>
          <div className='bg-muted/60 inline-flex rounded-lg p-0.5 text-[11px]'>
            <button
              type='button'
              onClick={() => props.onStatusFilterChange('all')}
              className={cn(
                'rounded-md px-2 py-0.5 font-medium transition-colors',
                props.statusFilter === 'all'
                  ? 'bg-background text-foreground shadow-2xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t('All')}
            </button>
            <button
              type='button'
              onClick={() => props.onStatusFilterChange('issues')}
              className={cn(
                'inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium transition-colors',
                props.statusFilter === 'issues'
                  ? 'bg-background text-foreground shadow-2xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              <span>{t('Issues')}</span>
              {summary.issueCount > 0 && (
                <span className='font-mono text-[10px] text-red-600 dark:text-red-400'>
                  {summary.issueCount}
                </span>
              )}
            </button>
            <button
              type='button'
              onClick={() => props.onStatusFilterChange('healthy')}
              className={cn(
                'rounded-md px-2 py-0.5 font-medium transition-colors',
                props.statusFilter === 'healthy'
                  ? 'bg-background text-foreground shadow-2xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t('Healthy')}
            </button>
          </div>

          {summary.idleCount > 0 && hasActiveRoutes && (
            <button
              type='button'
              onClick={() => props.onHideIdleChange(!props.hideIdle)}
              className={cn(
                'rounded-md border px-2 py-0.5 text-[11px] font-medium transition-colors',
                props.hideIdle
                  ? 'border-border bg-secondary text-foreground'
                  : 'text-muted-foreground hover:text-foreground border-transparent'
              )}
            >
              {props.hideIdle
                ? t('Hidden {{count}} idle', { count: summary.idleCount })
                : t('Hide idle')}
            </button>
          )}
        </div>
      </div>

      <div className='border-b p-1.5'>
        <button
          type='button'
          onClick={() => props.onSelectRoute(null)}
          className={cn(
            'flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left transition-colors',
            props.selectedRouteId === null
              ? 'bg-accent text-accent-foreground'
              : 'hover:bg-muted/50'
          )}
        >
          <div className='min-w-0 flex-1'>
            <div className='flex items-center gap-1.5 text-xs font-semibold'>
              <Layers
                className='text-muted-foreground size-3.5 shrink-0'
                aria-hidden='true'
              />
              <span className='truncate'>{t('All routes')}</span>
            </div>
            <div className='text-muted-foreground mt-0.5 truncate text-[11px] tabular-nums'>
              {t('{{models}} models', {
                models: summary.totalModels,
              })}
            </div>
          </div>
          <span
            className={cn(
              'shrink-0 font-mono text-xs font-semibold tabular-nums',
              getSuccessRateTextClass(summary.globalRate)
            )}
          >
            {Number.isFinite(summary.globalRate)
              ? `${summary.globalRate.toFixed(1)}%`
              : '—'}
          </span>
        </button>
      </div>

      <div className='max-h-[26rem] flex-1 space-y-0.5 overflow-y-auto p-1.5 lg:max-h-[40rem]'>
        {visibleRoutes.length === 0 ? (
          <div className='text-muted-foreground py-8 text-center text-xs'>
            {t('No matching routes')}
          </div>
        ) : (
          visibleRoutes.map((route) => {
            const tier = getHealthTier(route.has_data, route.success_rate)
            const isSelected = props.selectedRouteId === route.route_line_id

            return (
              <button
                key={route.route_line_id}
                type='button'
                onClick={() => props.onSelectRoute(route.route_line_id)}
                className={cn(
                  'group flex w-full flex-col gap-1 rounded-lg px-2.5 py-2 text-left transition-colors',
                  isSelected
                    ? 'bg-accent text-accent-foreground'
                    : 'hover:bg-muted/50'
                )}
              >
                <div className='flex items-center justify-between gap-2'>
                  <div className='flex min-w-0 items-center gap-1.5'>
                    <span
                      className={cn(
                        'size-1.5 shrink-0 rounded-full',
                        getHealthTierDotClass(tier)
                      )}
                      aria-hidden='true'
                    />
                    <span className='truncate text-xs font-medium'>
                      {route.route_line_name}
                    </span>
                    {route.is_default && (
                      <Star
                        className='size-3 shrink-0 fill-amber-400 text-amber-500'
                        aria-label={t('Default')}
                      />
                    )}
                  </div>
                  <span
                    className={cn(
                      'shrink-0 font-mono text-[11.5px] font-semibold tabular-nums',
                      tier === 'idle'
                        ? 'text-muted-foreground font-normal'
                        : getSuccessRateTextClass(route.success_rate)
                    )}
                  >
                    {tier === 'idle'
                      ? t('No traffic')
                      : `${route.success_rate.toFixed(1)}%`}
                  </span>
                </div>

                <div className='flex items-center justify-between gap-2 pl-3'>
                  <span className='text-muted-foreground truncate text-[11px] tabular-nums'>
                    {route.avg_tps > 0
                      ? t('{{models}} models · {{tps}}', {
                          models: route.models.length,
                          tps: formatThroughput(route.avg_tps),
                        })
                      : t('{{models}} models', {
                          models: route.models.length,
                        })}
                  </span>
                  {route.recent_success_rates.length > 0 && (
                    <MiniUptimeBars
                      rates={route.recent_success_rates.slice(-10)}
                      className='shrink-0'
                    />
                  )}
                </div>
              </button>
            )
          })
        )}
      </div>
    </aside>
  )
}
