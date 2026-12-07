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
import { Link } from '@tanstack/react-router'
import { ArrowRight, Layers3, Sparkles } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  formatRatioCompact,
  getEffectivePriceItem,
  getOfficialPriceItem,
  pickFeaturedLine,
} from '@/features/pricing-route-preview/lib/model-route-utils'
import { formatPriceAmount } from '@/features/pricing-route-preview/lib/price-format'
import type {
  RoutePricingData,
  RoutePricingModel,
} from '@/features/pricing-route-preview/types'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

interface ModelShowcaseProps {
  pricingData?: RoutePricingData
  isLoading?: boolean
}

function selectFeaturedModels(
  models: RoutePricingModel[],
  limit: number
): RoutePricingModel[] {
  if (models.length <= limit) return models

  // Prefer spreading across vendors first, prioritizing default-route models
  const sorted = [...models].sort((a, b) => {
    const aDef = a.lines.some((l) => l.is_default) ? 0 : 1
    const bDef = b.lines.some((l) => l.is_default) ? 0 : 1
    if (aDef !== bDef) return aDef - bDef
    return b.lines.length - a.lines.length || a.id.localeCompare(b.id)
  })

  const picked: RoutePricingModel[] = []
  const usedIds = new Set<string>()
  const usedVendors = new Set<string>()

  for (const model of sorted) {
    if (picked.length >= limit) break
    const vendorKey = (model.vendor || 'other').toLowerCase()
    if (!usedVendors.has(vendorKey)) {
      usedVendors.add(vendorKey)
      usedIds.add(model.id)
      picked.push(model)
    }
  }
  for (const model of sorted) {
    if (picked.length >= limit) break
    if (!usedIds.has(model.id)) {
      usedIds.add(model.id)
      picked.push(model)
    }
  }
  return picked
}

function ShowcaseModelCard(props: { model: RoutePricingModel }) {
  const { t } = useTranslation()
  const model = props.model
  const featured = pickFeaturedLine(model, 'all')

  const officialInput = getOfficialPriceItem(model, 'input')
  const officialOutput = getOfficialPriceItem(model, 'output')
  const effectiveInput = getEffectivePriceItem(featured, 'input')
  const effectiveOutput = getEffectivePriceItem(featured, 'output')
  const effectivePerReq = getEffectivePriceItem(featured, 'per_request')
  const isDiscounted = Boolean(featured?.is_user_discounted)

  const hasTokens = Boolean(effectiveInput || effectiveOutput)

  return (
    <Link
      to='/pricing'
      className={cn(
        'group bg-card hover:border-foreground/25 flex flex-col gap-3 rounded-2xl border p-4 transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md',
        isDiscounted &&
          'border-emerald-500/30 hover:border-emerald-500/50 dark:border-emerald-500/25'
      )}
    >
      <div className='flex items-center justify-between gap-2'>
        <div className='flex min-w-0 items-center gap-2'>
          {model.icon ? (
            <span
              className='bg-muted/70 flex size-7 shrink-0 items-center justify-center rounded-lg'
              aria-hidden='true'
            >
              {getLobeIcon(model.icon, 16)}
            </span>
          ) : (
            <span
              className='bg-muted text-muted-foreground flex size-7 shrink-0 items-center justify-center rounded-lg text-xs font-semibold'
              aria-hidden='true'
            >
              {(model.vendor || model.id).slice(0, 1).toUpperCase()}
            </span>
          )}
          <span className='text-muted-foreground truncate text-xs'>
            {model.vendor || t('Custom')}
          </span>
        </div>

        <div className='flex shrink-0 items-center gap-1.5'>
          {isDiscounted && featured?.user_ratio != null && (
            <Badge
              variant='secondary'
              className='h-5 gap-1 bg-emerald-500/12 px-1.5 font-mono text-[11px] font-medium text-emerald-700 tabular-nums dark:text-emerald-300'
            >
              <Sparkles className='size-2.5' aria-hidden='true' />
              {t('Exclusive {{ratio}}', {
                ratio: formatRatioCompact(featured.user_ratio),
              })}
            </Badge>
          )}
          <Badge
            variant='outline'
            className='text-muted-foreground h-5 px-1.5 text-[11px] tabular-nums'
          >
            {t('{{count}} routes', { count: model.lines.length })}
          </Badge>
        </div>
      </div>

      <div className='min-w-0'>
        <h3 className='truncate font-mono text-sm font-semibold tracking-tight'>
          {model.id}
        </h3>
        {model.description && (
          <p className='text-muted-foreground mt-1 line-clamp-1 text-xs'>
            {model.description}
          </p>
        )}
      </div>

      {hasTokens && (
        <div className='grid grid-cols-2 gap-2'>
          <div className='bg-muted/45 border-border/50 rounded-xl border px-3 py-2'>
            <div className='text-muted-foreground text-[11px]'>
              {t('Input')} / 1M
            </div>
            <div className='mt-0.5 flex items-baseline gap-1.5 font-mono text-sm font-semibold tabular-nums'>
              <span
                className={cn(
                  isDiscounted && 'text-emerald-600 dark:text-emerald-400'
                )}
              >
                {effectiveInput?.amount != null
                  ? formatPriceAmount(effectiveInput.amount)
                  : '-'}
              </span>
              {effectiveInput?.amount != null &&
                officialInput?.amount != null &&
                effectiveInput.amount < officialInput.amount && (
                  <span className='text-muted-foreground/55 text-[11px] font-normal line-through'>
                    {formatPriceAmount(officialInput.amount)}
                  </span>
                )}
            </div>
          </div>

          <div className='bg-muted/45 border-border/50 rounded-xl border px-3 py-2'>
            <div className='text-muted-foreground text-[11px]'>
              {t('Output')} / 1M
            </div>
            <div className='mt-0.5 flex items-baseline gap-1.5 font-mono text-sm font-semibold tabular-nums'>
              <span
                className={cn(
                  isDiscounted && 'text-emerald-600 dark:text-emerald-400'
                )}
              >
                {effectiveOutput?.amount != null
                  ? formatPriceAmount(effectiveOutput.amount)
                  : '-'}
              </span>
              {effectiveOutput?.amount != null &&
                officialOutput?.amount != null &&
                effectiveOutput.amount < officialOutput.amount && (
                  <span className='text-muted-foreground/55 text-[11px] font-normal line-through'>
                    {formatPriceAmount(officialOutput.amount)}
                  </span>
                )}
            </div>
          </div>
        </div>
      )}

      {!hasTokens && effectivePerReq?.amount != null && (
        <div className='bg-muted/45 border-border/50 rounded-xl border px-3 py-2'>
          <div className='text-muted-foreground text-[11px]'>
            {t('Per request')}
          </div>
          <div
            className={cn(
              'mt-0.5 font-mono text-sm font-semibold tabular-nums',
              isDiscounted && 'text-emerald-600 dark:text-emerald-400'
            )}
          >
            {formatPriceAmount(effectivePerReq.amount)} / {t('request')}
          </div>
        </div>
      )}

      <div className='border-border/50 mt-auto flex flex-wrap items-center gap-1.5 border-t pt-2.5'>
        {model.lines.slice(0, 2).map((line) => (
          <Badge
            key={line.id}
            variant='secondary'
            className='h-5 max-w-full px-2 font-mono text-[11px] font-normal tabular-nums'
          >
            <span className='truncate'>
              {line.name}
              {line.billing_mode === 'ratio' &&
                line.ratio != null &&
                ` · ${formatRatioCompact(line.ratio)}`}
            </span>
          </Badge>
        ))}
      </div>
    </Link>
  )
}

export function ModelShowcase(props: ModelShowcaseProps) {
  const { t } = useTranslation()

  const featuredModels = useMemo(
    () => selectFeaturedModels(props.pricingData?.models ?? [], 6),
    [props.pricingData?.models]
  )
  const hasUserDiscount = Boolean(props.pricingData?.user_discount_summary)

  if (!props.isLoading && featuredModels.length === 0) {
    return null
  }

  return (
    <section className='relative z-10 px-4 py-16 sm:px-6 md:py-20'>
      <div className='mx-auto max-w-7xl'>
        <AnimateInView className='mb-8 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between'>
          <div>
            <div className='text-primary mb-2 inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase'>
              <Layers3 className='size-3.5' aria-hidden='true' />
              <span>{t('Live Model Catalog')}</span>
            </div>
            <h2 className='text-2xl font-bold tracking-tight sm:text-3xl'>
              {t('Transparent pricing across flagship models')}
            </h2>
            <p className='text-muted-foreground mt-1.5 max-w-2xl text-sm'>
              {hasUserDiscount
                ? t(
                    'All prices below are synced live and already reflect your exclusive route discounts.'
                  )
                : t(
                    'Real-time rates synced directly from active route lines. Compare economy and enterprise dedicated pools at a glance.'
                  )}
            </p>
          </div>

          <Button
            variant='outline'
            size='sm'
            className='group shrink-0 gap-1.5 rounded-xl'
            render={<Link to='/pricing' />}
          >
            <span>{t('Explore all models')}</span>
            <ArrowRight className='size-3.5 transition-transform duration-200 group-hover:translate-x-0.5' />
          </Button>
        </AnimateInView>

        {props.isLoading ? (
          <div className='grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3'>
            {['s1', 's2', 's3', 's4', 's5', 's6'].map((id) => (
              <div
                key={id}
                className='bg-muted/40 h-44 animate-pulse rounded-2xl border'
              />
            ))}
          </div>
        ) : (
          <div className='grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3'>
            {featuredModels.map((model) => (
              <ShowcaseModelCard key={model.id} model={model} />
            ))}
          </div>
        )}
      </div>
    </section>
  )
}
