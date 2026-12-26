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
import { AlertCircle, RefreshCw } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { FadeIn } from '@/components/page-transition'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { getRoutePerfMetricsSummary } from '@/features/performance-metrics/api'
import type { RoutePerfModelSummary } from '@/features/performance-metrics/types'
import { cn } from '@/lib/utils'

import { KpiSummaryStrip } from './components/kpi-summary-strip'
import { ModelDetailSheet } from './components/model-detail-sheet'
import { ModelHealthTable } from './components/model-health-table'
import { RouteAvailabilityStrip } from './components/route-availability-strip'
import { RouteNavigatorRail } from './components/route-navigator-rail'
import { getHealthTier } from './lib/health-status'
import { getLatencyStatLabelKey } from './lib/percentiles'
import {
  TIME_WINDOW_HOURS,
  type LatencyStatMode,
  type ModelHealthFilter,
  type ModelSortMode,
  type RouteFilterStatus,
  type RouteSortMode,
  type TimeWindow,
} from './types'

const TIME_WINDOWS: TimeWindow[] = ['6h', '24h', '3d', '7d']
const LATENCY_STAT_MODES: LatencyStatMode[] = ['p50', 'p90', 'p99', 'avg']
const KPI_SKELETON_KEYS = ['kpi-1', 'kpi-2', 'kpi-3', 'kpi-4']
const ROW_SKELETON_KEYS = ['row-1', 'row-2', 'row-3', 'row-4', 'row-5', 'row-6']

function PerformanceHealthSkeleton() {
  return (
    <div className='space-y-4'>
      <div className='bg-card overflow-hidden rounded-xl border'>
        <div className='divide-border/60 grid grid-cols-2 divide-y sm:divide-x sm:divide-y-0 lg:grid-cols-4'>
          {KPI_SKELETON_KEYS.map((key) => (
            <div key={key} className='space-y-2 px-4 py-3.5'>
              <Skeleton className='h-3.5 w-24' />
              <Skeleton className='h-7 w-28' />
              <Skeleton className='h-3 w-36' />
            </div>
          ))}
        </div>
      </div>

      <div className='flex flex-col gap-4 lg:flex-row'>
        <div className='bg-card space-y-2 rounded-xl border p-3 lg:w-72 lg:shrink-0 xl:w-80'>
          <Skeleton className='h-8 w-full' />
          {ROW_SKELETON_KEYS.map((key) => (
            <Skeleton key={key} className='h-12 w-full rounded-lg' />
          ))}
        </div>
        <div className='min-w-0 flex-1 space-y-4'>
          <Skeleton className='h-36 w-full rounded-xl' />
          <Skeleton className='h-80 w-full rounded-xl' />
        </div>
      </div>
    </div>
  )
}

export function PerformanceHealthPage() {
  const { t } = useTranslation()
  const [windowRange, setWindowRange] = useState<TimeWindow>('24h')
  const [statMode, setStatMode] = useState<LatencyStatMode>('p50')
  const [selectedRouteId, setSelectedRouteId] = useState<string | null>(null)
  const [routeSearch, setRouteSearch] = useState('')
  const [routeStatusFilter, setRouteStatusFilter] =
    useState<RouteFilterStatus>('all')
  const [hideIdleRoutes, setHideIdleRoutes] = useState(true)
  const [routeSortMode, setRouteSortMode] = useState<RouteSortMode>('issues')
  const [modelHealthFilter, setModelHealthFilter] =
    useState<ModelHealthFilter>('all')
  const [modelSortMode, setModelSortMode] =
    useState<ModelSortMode>('success_asc')
  const [activeModelKey, setActiveModelKey] = useState<{
    routeLineId: string
    modelName: string
  } | null>(null)

  const hours = TIME_WINDOW_HOURS[windowRange]

  const summaryQuery = useQuery({
    queryKey: ['performance-health', 'routes-summary', hours],
    queryFn: () => getRoutePerfMetricsSummary(hours),
    staleTime: 30_000,
    placeholderData: (previous) => previous,
  })

  const overview = summaryQuery.data?.data?.summary ?? null
  const routes = useMemo(
    () => summaryQuery.data?.data?.routes ?? [],
    [summaryQuery.data]
  )

  const allModels = useMemo(
    () => routes.flatMap((route) => route.models),
    [routes]
  )

  const selectedRoute = useMemo(() => {
    if (!selectedRouteId) return null
    return (
      routes.find((route) => route.route_line_id === selectedRouteId) ?? null
    )
  }, [routes, selectedRouteId])

  const activeModel = useMemo(() => {
    if (!activeModelKey) return null
    return (
      allModels.find(
        (m) =>
          m.route_line_id === activeModelKey.routeLineId &&
          m.model_name === activeModelKey.modelName
      ) ?? null
    )
  }, [allModels, activeModelKey])

  const visibleModels = selectedRoute ? selectedRoute.models : allModels

  const handleSelectRoute = (routeId: string | null) => {
    setSelectedRouteId(routeId)
    setModelHealthFilter('all')
  }

  const handleSelectModel = (model: RoutePerfModelSummary) => {
    setActiveModelKey({
      routeLineId: model.route_line_id,
      modelName: model.model_name,
    })
  }

  const handleFocusIssues = () => {
    setSelectedRouteId(null)
    setRouteStatusFilter('issues')
    const hasDown = allModels.some(
      (m) => getHealthTier(m.has_data, m.success_rate) === 'down'
    )
    const hasDegraded = allModels.some(
      (m) => getHealthTier(m.has_data, m.success_rate) === 'degraded'
    )
    if (hasDown) {
      setModelHealthFilter('down')
    } else if (hasDegraded) {
      setModelHealthFilter('degraded')
    } else {
      setModelHealthFilter('all')
    }
    setModelSortMode('success_asc')
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Performance health')}
      </SectionPageLayout.Title>

      <SectionPageLayout.Actions>
        <div
          className='bg-muted/60 inline-flex items-center rounded-lg border p-0.5 text-xs'
          role='group'
          aria-label={t('Latency metric mode')}
        >
          {LATENCY_STAT_MODES.map((mode) => (
            <button
              key={mode}
              type='button'
              onClick={() => setStatMode(mode)}
              className={cn(
                'rounded-md px-2.5 py-1 font-mono text-xs font-medium transition-colors',
                statMode === mode
                  ? 'bg-background text-foreground shadow-2xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {t(getLatencyStatLabelKey(mode))}
            </button>
          ))}
        </div>
        <div className='bg-muted/60 inline-flex items-center rounded-lg border p-0.5 text-xs'>
          {TIME_WINDOWS.map((item) => (
            <button
              key={item}
              type='button'
              onClick={() => setWindowRange(item)}
              className={cn(
                'rounded-md px-2.5 py-1 font-mono text-xs font-medium transition-colors',
                windowRange === item
                  ? 'bg-background text-foreground shadow-2xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
            >
              {item}
            </button>
          ))}
        </div>
        <Button
          variant='outline'
          size='sm'
          disabled={summaryQuery.isFetching}
          onClick={() => void summaryQuery.refetch()}
          className='h-8 gap-1.5 text-xs'
        >
          <RefreshCw
            className={cn('size-3.5', summaryQuery.isFetching && 'animate-spin')}
            aria-hidden='true'
          />
          {t('Refresh')}
        </Button>
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        {summaryQuery.isPending && <PerformanceHealthSkeleton />}

        {!summaryQuery.isPending && summaryQuery.isError && (
          <div className='bg-card flex flex-col items-center justify-center gap-3 rounded-xl border px-4 py-14 text-center'>
            <AlertCircle
              className='text-destructive size-8'
              aria-hidden='true'
            />
            <div className='space-y-1'>
              <div className='text-sm font-medium'>
                {t('Failed to load performance health data')}
              </div>
              <div className='text-muted-foreground text-xs'>
                {t('Please try again later')}
              </div>
            </div>
            <Button
              variant='outline'
              size='sm'
              onClick={() => void summaryQuery.refetch()}
            >
              {t('Retry')}
            </Button>
          </div>
        )}

        {!summaryQuery.isPending && !summaryQuery.isError && (
          <div className='space-y-4'>
            <FadeIn>
              <KpiSummaryStrip
                overview={overview}
                routes={routes}
                statMode={statMode}
                onSelectRoute={(routeId) => handleSelectRoute(routeId)}
                onFocusIssues={handleFocusIssues}
              />
            </FadeIn>

            <FadeIn delay={0.05}>
              <div className='flex flex-col gap-4 lg:flex-row lg:items-start'>
                <RouteNavigatorRail
                  overview={overview}
                  routes={routes}
                  selectedRouteId={selectedRouteId}
                  searchQuery={routeSearch}
                  statusFilter={routeStatusFilter}
                  hideIdle={hideIdleRoutes}
                  sortMode={routeSortMode}
                  onSelectRoute={handleSelectRoute}
                  onSearchChange={setRouteSearch}
                  onStatusFilterChange={setRouteStatusFilter}
                  onHideIdleChange={setHideIdleRoutes}
                  onSortModeChange={setRouteSortMode}
                />

                <div className='min-w-0 flex-1 space-y-4'>
                  <RouteAvailabilityStrip
                    route={selectedRoute}
                    overview={overview}
                    totalModelsCount={allModels.length}
                    window={windowRange}
                    statMode={statMode}
                  />

                  <ModelHealthTable
                    key={selectedRouteId ?? 'all-routes'}
                    models={visibleModels}
                    showRouteColumn={selectedRoute === null}
                    statMode={statMode}
                    healthFilter={modelHealthFilter}
                    sortMode={modelSortMode}
                    onHealthFilterChange={setModelHealthFilter}
                    onSortModeChange={setModelSortMode}
                    onSelectModel={handleSelectModel}
                    onSelectRoute={(routeId) => handleSelectRoute(routeId)}
                  />
                </div>
              </div>
            </FadeIn>
          </div>
        )}

        <ModelDetailSheet
          model={activeModel}
          allRoutes={routes}
          window={windowRange}
          statMode={statMode}
          onOpenChange={(open) => {
            if (!open) setActiveModelKey(null)
          }}
          onSwitchModel={handleSelectModel}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
