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
import { useQuery } from '@tanstack/react-query'
import { HeartPulse, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  sideDrawerContentClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Badge } from '@/components/ui/badge'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getModelRoutePerfMetrics } from '@/features/performance-metrics/api'
import { getSuccessRateDotClass } from '@/features/performance-metrics/lib/format'
import type { RouteModelPerfLine } from '@/features/performance-metrics/types'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { RoutePricingModel } from '../types'
import { CopyableModelName } from './copyable-model-name'
import { RouteDetailsPerformance } from './route-details-performance'
import { OfficialPricePanel, RouteLineRow } from './route-price-display'

const PERFORMANCE_WINDOW_HOURS = 24

export function RoutePricingDetailsDrawer(props: {
  model: RoutePricingModel
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const hasAnyDiscount = props.model.lines.some((line) =>
    Boolean(line.is_user_discounted)
  )

  const perfQuery = useQuery({
    queryKey: [
      'model-route-perf-metrics',
      props.model.id,
      PERFORMANCE_WINDOW_HOURS,
    ],
    queryFn: () =>
      getModelRoutePerfMetrics(props.model.id, PERFORMANCE_WINDOW_HOURS),
    enabled: props.open && Boolean(props.model.id),
    staleTime: 60 * 1000,
    retry: false,
  })

  const routePerfs = useMemo<RouteModelPerfLine[]>(() => {
    const apiRoutes = perfQuery.data?.data?.routes ?? []
    const apiById = new Map<string, RouteModelPerfLine>()
    for (const item of apiRoutes) {
      apiById.set(item.route_line_id, item)
    }
    return props.model.lines.map((line) => {
      const matched = apiById.get(line.id)
      if (matched) return matched
      return {
        route_line_id: line.id,
        route_line_name: line.name,
        is_default: line.is_default,
        has_data: false,
        avg_ttft_ms: 0,
        avg_latency_ms: 0,
        success_rate: 0,
        avg_tps: 0,
        series: [],
      }
    })
  }, [perfQuery.data, props.model.lines])

  const perfByLineId = useMemo(() => {
    const map = new Map<string, RouteModelPerfLine>()
    for (const item of routePerfs) {
      map.set(item.route_line_id, item)
    }
    return map
  }, [routePerfs])

  const activeRoutePerfs = useMemo(
    () => routePerfs.filter((item) => item.has_data),
    [routePerfs]
  )

  const hasAnyPerfData = activeRoutePerfs.length > 0

  const overallSuccessRate = useMemo(() => {
    if (activeRoutePerfs.length === 0) return Number.NaN
    return (
      activeRoutePerfs.reduce((sum, item) => sum + item.success_rate, 0) /
      activeRoutePerfs.length
    )
  }, [activeRoutePerfs])

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-2xl lg:max-w-3xl')}
      >
        <SheetHeader className={sideDrawerHeaderClassName('pr-12')}>
          <div className='flex items-start gap-3'>
            {props.model.icon && (
              <span
                className='bg-muted/70 mt-0.5 flex size-10 shrink-0 items-center justify-center rounded-xl'
                aria-hidden='true'
              >
                {getLobeIcon(props.model.icon, 22)}
              </span>
            )}
            <div className='min-w-0 flex-1'>
              <div className='flex flex-wrap items-center gap-2'>
                <SheetTitle className='min-w-0 text-lg font-bold tracking-tight'>
                  <CopyableModelName
                    value={props.model.id}
                    className='font-mono text-lg font-bold tracking-tight'
                  />
                </SheetTitle>
                {hasAnyDiscount && (
                  <Badge
                    variant='secondary'
                    className='h-5 gap-1 bg-emerald-500/12 px-2 text-[11px] font-medium text-emerald-700 dark:text-emerald-300'
                  >
                    <Sparkles className='size-3' aria-hidden='true' />
                    {t('Exclusive discount applied')}
                  </Badge>
                )}
              </div>
              <SheetDescription className='mt-1 flex flex-wrap items-center gap-2 text-xs'>
                {props.model.vendor && <span>{props.model.vendor}</span>}
                {props.model.vendor && <span aria-hidden='true'>·</span>}
                <span>
                  {t('{{count}} routes', { count: props.model.lines.length })}
                </span>
              </SheetDescription>
              {props.model.description && (
                <p className='text-muted-foreground mt-2 text-xs leading-relaxed'>
                  {props.model.description}
                </p>
              )}
            </div>
          </div>
        </SheetHeader>

        <div className='flex-1 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5'>
          <Tabs
            key={props.model.id}
            defaultValue='routes'
            className='flex flex-col gap-4'
          >
            <div className='border-b pb-1'>
              <TabsList variant='line'>
                <TabsTrigger value='routes'>
                  {t('Pricing & routes')}
                </TabsTrigger>
                <TabsTrigger value='performance' className='gap-1.5'>
                  <HeartPulse className='size-3.5' aria-hidden='true' />
                  <span>{t('Performance (24h)')}</span>
                  {Number.isFinite(overallSuccessRate) && (
                    <span
                      className={cn(
                        'size-1.5 rounded-full',
                        getSuccessRateDotClass(overallSuccessRate)
                      )}
                      aria-hidden='true'
                    />
                  )}
                </TabsTrigger>
              </TabsList>
            </div>

            <TabsContent value='routes' className='outline-none'>
              <div className='flex flex-col gap-5'>
                <section>
                  <OfficialPricePanel
                    items={props.model.official_price_items}
                    billingExpr={props.model.billing_expr}
                  />
                </section>

                <section>
                  <div className='mb-2.5 flex items-center justify-between gap-2'>
                    <h3 className='text-muted-foreground text-xs font-semibold tracking-wider uppercase'>
                      {t('Available routes')}
                    </h3>
                    <span className='text-muted-foreground text-xs tabular-nums'>
                      {t('{{count}} routes', {
                        count: props.model.lines.length,
                      })}
                    </span>
                  </div>
                  <div className='border-border/80 bg-card overflow-hidden rounded-xl border'>
                    {props.model.lines.map((line) => (
                      <RouteLineRow
                        key={line.id}
                        line={line}
                        perf={
                          hasAnyPerfData ? perfByLineId.get(line.id) : undefined
                        }
                      />
                    ))}
                  </div>
                </section>
              </div>
            </TabsContent>

            <TabsContent value='performance' className='outline-none'>
              <RouteDetailsPerformance
                lines={routePerfs}
                loading={perfQuery.isLoading}
              />
            </TabsContent>
          </Tabs>
        </div>
      </SheetContent>
    </Sheet>
  )
}
