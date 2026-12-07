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
import {
  LayoutGrid,
  Layers3,
  List,
  RotateCcw,
  Search,
  Sparkles,
  X,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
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
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { getRoutePricing } from './api'
import { ModelRouteCard } from './components/model-route-card'
import { ModelRouteTable } from './components/model-route-table'
import type {
  BillingModeFilter,
  PricingSort,
} from './components/pricing-filter-bar'
import {
  PricingSlotSidebar,
  type PricingSlotSidebarItem,
} from './components/pricing-slot-sidebar'
import { RoutePricingDetailsDrawer } from './components/route-details-drawer'
import {
  formatRatioCompact,
  getEffectivePriceItem,
  pickFeaturedLine,
} from './lib/model-route-utils'
import type { RoutePricingData, RoutePricingModel } from './types'

type PricingViewMode = 'card' | 'table'

const EMPTY_ROUTE_PRICING: RoutePricingData = {
  categories: [],
  routes: [],
  models: [],
  total_routes: 0,
  per_request_routes: 0,
}

const LOADING_CARD_IDS = [
  'loading-1',
  'loading-2',
  'loading-3',
  'loading-4',
  'loading-5',
  'loading-6',
]

function getCategoryLabel(
  category: RoutePricingData['categories'][number],
  translate: (key: string) => string
) {
  if (category.name_key) return translate(category.name_key)
  return category.name || category.code || category.id
}

function getModelSearchText(
  model: RoutePricingModel,
  categoryById: Map<string, string>
) {
  return [
    model.id,
    model.vendor,
    model.description,
    ...model.lines.map((line) => line.name),
    ...model.lines.map((line) => line.description),
    ...model.lines.map((line) => categoryById.get(line.category_id)),
  ]
    .filter(Boolean)
    .join(' ')
    .toLowerCase()
}

function sortModels(
  models: RoutePricingModel[],
  sortBy: PricingSort,
  activeRouteId: string
) {
  const sorted = [...models]
  if (sortBy === 'name') {
    sorted.sort((a, b) => a.id.localeCompare(b.id))
    return sorted
  }
  if (sortBy === 'input_asc' || sortBy === 'output_asc') {
    const priceType = sortBy === 'input_asc' ? 'input' : 'output'
    const getPrice = (model: RoutePricingModel) => {
      const featured = pickFeaturedLine(model, activeRouteId)
      return (
        getEffectivePriceItem(featured, priceType)?.amount ??
        getEffectivePriceItem(featured, 'per_request')?.amount ??
        Number.MAX_VALUE
      )
    }
    sorted.sort((a, b) => getPrice(a) - getPrice(b) || a.id.localeCompare(b.id))
    return sorted
  }
  sorted.sort((a, b) => {
    const aDefault = a.lines.some((line) => line.is_default) ? 0 : 1
    const bDefault = b.lines.some((line) => line.is_default) ? 0 : 1
    return aDefault - bDefault || a.id.localeCompare(b.id)
  })
  return sorted
}

function LoadingCards() {
  return (
    <div className='grid gap-3.5 sm:grid-cols-2 xl:grid-cols-3'>
      {LOADING_CARD_IDS.map((id) => (
        <div
          key={id}
          className='bg-muted/40 h-52 animate-pulse rounded-2xl border'
        />
      ))}
    </div>
  )
}

export function PricingRoutePreview() {
  const { t } = useTranslation()
  const currentUserId = useAuthStore((state) => state.auth.user?.id ?? null)

  const [search, setSearch] = useState('')
  const [selectedSlot, setSelectedSlot] = useState<string | null>(null)
  const [routeLine, setRouteLine] = useState('all')
  const [billingMode, setBillingMode] = useState<BillingModeFilter>('all')
  const [sortBy, setSortBy] = useState<PricingSort>('default')
  const [viewMode, setViewMode] = useState<PricingViewMode>('card')
  const [selectedModelId, setSelectedModelId] = useState<string | null>(null)

  const routePricingQuery = useQuery({
    queryKey: ['route-pricing', currentUserId],
    queryFn: getRoutePricing,
    staleTime: 2 * 60 * 1000,
  })

  const pricingData = routePricingQuery.data ?? EMPTY_ROUTE_PRICING
  const models = pricingData.models

  const modelsById = useMemo(
    () => new Map(models.map((model) => [model.id, model])),
    [models]
  )

  const categoryById = useMemo(
    () =>
      new Map(
        pricingData.categories.map((item) => [
          item.id,
          getCategoryLabel(item, t),
        ])
      ),
    [pricingData.categories, t]
  )

  const vendorCount = useMemo(() => {
    const vendors = new Set<string>()
    for (const model of models) {
      const vendor = model.vendor?.trim()
      if (vendor) vendors.add(vendor)
    }
    return vendors.size
  }, [models])

  const hasAnyUserDiscount = useMemo(() => {
    if (pricingData.user_discount_summary) return true
    return models.some((model) =>
      model.lines.some((line) => Boolean(line.is_user_discounted))
    )
  }, [models, pricingData.user_discount_summary])

  const discountSummaryDetail = useMemo(() => {
    const summary = pricingData.user_discount_summary
    if (!summary) return ''
    const parts: string[] = []
    if (
      typeof summary.global_ratio === 'number' &&
      Number.isFinite(summary.global_ratio)
    ) {
      parts.push(
        t('All routes {{ratio}}', {
          ratio: formatRatioCompact(summary.global_ratio),
        })
      )
    }
    for (const item of summary.line_discounts ?? []) {
      parts.push(`${item.route_name} ${formatRatioCompact(item.ratio)}`)
    }
    return parts.join(' · ')
  }, [pricingData.user_discount_summary, t])

  const slotItems = useMemo<PricingSlotSidebarItem[]>(() => {
    return pricingData.categories
      .filter((item) => item.route_count > 0)
      .map((item) => {
        const slotModels = models.filter((model) =>
          model.lines.some((line) => line.category_id === item.id)
        )
        const slotHasDiscount = slotModels.some((model) =>
          model.lines.some(
            (line) =>
              line.category_id === item.id && Boolean(line.is_user_discounted)
          )
        )
        return {
          id: item.id,
          label: getCategoryLabel(item, t),
          icon: item.icon,
          count: slotModels.length,
          hasUserDiscount: slotHasDiscount,
        }
      })
      .filter((item) => item.count > 0)
  }, [models, pricingData.categories, t])

  const routeItems = useMemo(() => {
    const items = pricingData.routes
      .filter(
        (item) => selectedSlot === null || item.category_id === selectedSlot
      )
      .map((item) => ({ value: item.id, label: item.name }))
    return [{ value: 'all', label: t('All routes') }, ...items]
  }, [pricingData.routes, selectedSlot, t])

  const sortItems = useMemo(
    () => [
      { value: 'default', label: t('Default order') },
      { value: 'input_asc', label: t('Input price: low to high') },
      { value: 'output_asc', label: t('Output price: low to high') },
      { value: 'name', label: t('Model name A-Z') },
    ],
    [t]
  )

  const billingFilterOptions: {
    value: BillingModeFilter
    label: string
  }[] = [
    { value: 'all', label: t('All') },
    { value: 'ratio', label: t('Ratio') },
    { value: 'per_request', label: t('Per request') },
    { value: 'expression', label: t('Expression') },
  ]

  const filteredModels = useMemo(() => {
    const normalizedSearch = search.trim().toLowerCase()
    const filtered: RoutePricingModel[] = []
    for (const model of models) {
      const matchingLines = model.lines.filter((line) => {
        const matchesSlot =
          selectedSlot === null || line.category_id === selectedSlot
        const matchesRoute = routeLine === 'all' || line.id === routeLine
        const matchesBillingMode =
          billingMode === 'all' || line.billing_mode === billingMode
        return matchesSlot && matchesRoute && matchesBillingMode
      })
      if (matchingLines.length === 0) continue

      const scopedModel: RoutePricingModel = {
        ...model,
        lines: matchingLines,
      }
      if (normalizedSearch) {
        const searchText = getModelSearchText(scopedModel, categoryById)
        if (!searchText.includes(normalizedSearch)) continue
      }
      filtered.push(scopedModel)
    }
    return sortModels(filtered, sortBy, routeLine)
  }, [
    models,
    selectedSlot,
    routeLine,
    billingMode,
    search,
    sortBy,
    categoryById,
  ])

  const selectedModel = selectedModelId
    ? (modelsById.get(selectedModelId) ?? null)
    : null

  const hasActiveFilters =
    selectedSlot !== null ||
    routeLine !== 'all' ||
    billingMode !== 'all' ||
    search.trim() !== ''

  const clearFilters = () => {
    setSearch('')
    setSelectedSlot(null)
    setRouteLine('all')
    setBillingMode('all')
  }

  const handleSlotChange = (slot: string | null) => {
    setSelectedSlot(slot)
    if (routeLine === 'all') return

    const selectedRoute = pricingData.routes.find(
      (item) => item.id === routeLine
    )
    if (
      !selectedRoute ||
      (slot !== null && selectedRoute.category_id !== slot)
    ) {
      setRouteLine('all')
    }
  }

  const isLoading = routePricingQuery.isLoading
  const isError = routePricingQuery.isError

  let content: React.ReactNode
  if (isLoading) {
    content = <LoadingCards />
  } else if (isError) {
    const errorMessage =
      routePricingQuery.error instanceof Error
        ? routePricingQuery.error.message
        : t('Request failed')
    content = (
      <div className='flex min-h-72 flex-col items-center justify-center rounded-2xl border border-dashed p-8 text-center'>
        <Layers3 className='text-muted-foreground mb-3 size-10' />
        <h3 className='text-base font-semibold'>
          {t('Unable to load route pricing')}
        </h3>
        <p className='text-muted-foreground mt-2 max-w-sm text-sm'>
          {errorMessage}
        </p>
        <Button
          variant='outline'
          size='sm'
          onClick={() => routePricingQuery.refetch()}
          className='mt-4'
        >
          {t('Retry')}
        </Button>
      </div>
    )
  } else if (filteredModels.length > 0) {
    content =
      viewMode === 'table' ? (
        <ModelRouteTable
          models={filteredModels}
          activeRouteId={routeLine}
          onSelectModel={setSelectedModelId}
        />
      ) : (
        <div className='grid gap-3.5 sm:grid-cols-2 xl:grid-cols-3'>
          {filteredModels.map((model) => (
            <ModelRouteCard
              key={model.id}
              model={model}
              activeRouteId={routeLine}
              onOpen={() => setSelectedModelId(model.id)}
            />
          ))}
        </div>
      )
  } else {
    content = (
      <div className='flex min-h-72 flex-col items-center justify-center rounded-2xl border border-dashed p-8 text-center'>
        <Layers3 className='text-muted-foreground mb-3 size-10' />
        <h3 className='text-base font-semibold'>{t('No matching models')}</h3>
        <p className='text-muted-foreground mt-2 max-w-sm text-sm'>
          {t('Try clearing the search or adjusting the filters.')}
        </p>
        {hasActiveFilters && (
          <Button
            variant='outline'
            size='sm'
            onClick={clearFilters}
            className='mt-4'
          >
            {t('Reset filters')}
          </Button>
        )}
      </div>
    )
  }

  return (
    <PublicLayout showMainContainer={false}>
      <PageTransition className='relative mx-auto w-full max-w-7xl px-3 pt-16 pb-10 sm:px-6 sm:pt-20 sm:pb-12 xl:px-8'>
        {/* Top Hero Header */}
        <header className='mb-5 flex flex-col gap-2'>
          <h1 className='text-2xl font-bold tracking-tight sm:text-3xl'>
            {t('Model Square')}
          </h1>
          <p className='text-muted-foreground text-sm'>
            {t('This site currently has {{count}} models enabled', {
              count: models.length,
            })}
            <span className='text-muted-foreground/65'>
              {' · '}
              {t('{{count}} vendors', { count: vendorCount })}
              {' · '}
              {t('{{count}} routes', { count: pricingData.total_routes })}
            </span>
          </p>
        </header>

        {/* Subtle VIP discount banner (only shown when user has discount < 1, never shown for markup) */}
        {hasAnyUserDiscount && (
          <div className='mb-4 flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-emerald-500/25 bg-emerald-500/[0.06] px-4 py-2.5 text-xs'>
            <div className='flex flex-wrap items-center gap-x-2 gap-y-1 text-emerald-800 dark:text-emerald-200'>
              <Sparkles className='size-4 shrink-0 text-emerald-500' />
              <span className='font-medium'>
                {t('Your exclusive route discounts are applied')}
              </span>
              <span className='text-emerald-700/80 dark:text-emerald-300/80'>
                {t('All prices below already reflect your discounted rate.')}
                {discountSummaryDetail ? ` (${discountSummaryDetail})` : ''}
              </span>
            </div>
          </div>
        )}

        {/* Main Master-Detail Workspace: Left Slot Rail + Right Catalog */}
        <div className='flex flex-col gap-5 lg:flex-row lg:items-start'>
          {!isError && (
            <PricingSlotSidebar
              slots={slotItems}
              totalModelCount={models.length}
              selectedSlot={selectedSlot}
              onSelectSlot={handleSlotChange}
            />
          )}

          <div className='min-w-0 flex-1'>
            {/* Compact single-row filter & view toolbar */}
            {!isError && (
              <div className='bg-card/85 border-border/80 mb-4 flex flex-wrap items-center gap-2 rounded-2xl border p-2.5 backdrop-blur-sm'>
                <div className='relative min-w-48 flex-1'>
                  <Search
                    className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
                    aria-hidden='true'
                  />
                  <Input
                    value={search}
                    onChange={(event) => setSearch(event.target.value)}
                    placeholder={t('Search model, provider, or route...')}
                    aria-label={t('Search model routes')}
                    className='h-8 pr-8 pl-8 text-xs'
                  />
                  {search && (
                    <button
                      type='button'
                      onClick={() => setSearch('')}
                      aria-label={t('Clear search')}
                      className='text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2'
                    >
                      <X className='size-3.5' />
                    </button>
                  )}
                </div>

                <Select
                  items={routeItems}
                  value={routeLine}
                  onValueChange={(value) => {
                    if (value != null) setRouteLine(value)
                  }}
                >
                  <SelectTrigger
                    aria-label={t('Route lines')}
                    className='h-8 w-auto min-w-32 text-xs'
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {routeItems.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>

                <div className='bg-muted/60 hidden items-center rounded-lg p-0.5 sm:inline-flex'>
                  {billingFilterOptions.map((option) => (
                    <button
                      key={option.value}
                      type='button'
                      onClick={() => setBillingMode(option.value)}
                      className={cn(
                        'h-7 rounded-md px-2 text-xs font-medium transition-colors',
                        billingMode === option.value
                          ? 'bg-background text-foreground shadow-xs'
                          : 'text-muted-foreground hover:text-foreground'
                      )}
                    >
                      {option.label}
                    </button>
                  ))}
                </div>

                <Select
                  items={sortItems}
                  value={sortBy}
                  onValueChange={(value) => {
                    if (value != null) setSortBy(value as PricingSort)
                  }}
                >
                  <SelectTrigger
                    aria-label={t('Sort')}
                    className='h-8 w-auto min-w-32 text-xs'
                  >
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

                <div
                  role='group'
                  aria-label={t('View mode')}
                  className='bg-muted/60 inline-flex items-center rounded-lg p-0.5'
                >
                  <button
                    type='button'
                    onClick={() => setViewMode('card')}
                    aria-label={t('Card view')}
                    title={t('Card view')}
                    className={cn(
                      'inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium transition-colors',
                      viewMode === 'card'
                        ? 'bg-background text-foreground shadow-xs'
                        : 'text-muted-foreground hover:text-foreground'
                    )}
                  >
                    <LayoutGrid className='size-3.5' aria-hidden='true' />
                  </button>
                  <button
                    type='button'
                    onClick={() => setViewMode('table')}
                    aria-label={t('Table view')}
                    title={t('Table view')}
                    className={cn(
                      'inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium transition-colors',
                      viewMode === 'table'
                        ? 'bg-background text-foreground shadow-xs'
                        : 'text-muted-foreground hover:text-foreground'
                    )}
                  >
                    <List className='size-3.5' aria-hidden='true' />
                  </button>
                </div>

                {hasActiveFilters && (
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    onClick={clearFilters}
                    className='text-muted-foreground hover:text-foreground h-8 gap-1 px-2 text-xs'
                  >
                    <RotateCcw className='size-3' />
                    {t('Reset')}
                  </Button>
                )}

                <span className='text-muted-foreground ml-auto hidden text-xs tabular-nums xl:inline'>
                  {t('Showing {{shown}} of {{total}} models', {
                    shown: filteredModels.length,
                    total: models.length,
                  })}
                </span>
              </div>
            )}

            <main className='min-w-0'>{content}</main>
          </div>
        </div>
      </PageTransition>

      {selectedModel && (
        <RoutePricingDetailsDrawer
          model={selectedModel}
          open
          onOpenChange={(open) => {
            if (!open) setSelectedModelId(null)
          }}
        />
      )}
    </PublicLayout>
  )
}
