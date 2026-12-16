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
import { ArrowRight, Sparkles, Star } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { MiniUptimeBars } from '@/features/performance-metrics/components/mini-uptime-bars'
import {
  formatLatency,
  formatThroughput,
  formatUptimePct,
  getSuccessRateDotClass,
  getSuccessRateTextClass,
} from '@/features/performance-metrics/lib/format'
import type { RouteModelPerfLine } from '@/features/performance-metrics/types'
import { DynamicPricingBreakdown } from '@/features/pricing/components/dynamic-pricing-breakdown'
import { cn } from '@/lib/utils'

import { formatRatioCompact } from '../lib/model-route-utils'
import { formatPriceAmount, formatPriceItemValue } from '../lib/price-format'
import type { RoutePricingLine, RoutePricingPriceItem } from '../types'

function PriceGrid(props: {
  items: RoutePricingPriceItem[]
  highlighted?: boolean
}) {
  const { t } = useTranslation()

  let gridColsClass = 'grid-cols-2 sm:grid-cols-4'
  if (props.items.length === 1) {
    gridColsClass = 'grid-cols-1'
  } else if (props.items.length === 2) {
    gridColsClass = 'grid-cols-2'
  }

  return (
    <div className={cn('grid gap-2', gridColsClass)}>
      {props.items.map((item) => {
        const unit = item.unit === 'request' ? t('request') : item.unit
        return (
          <div
            key={`${item.type}-${item.label_key}-${item.text || item.amount || 0}`}
            className={cn(
              'min-w-0 rounded-lg border px-3 py-2',
              props.highlighted
                ? 'border-emerald-500/25 bg-emerald-500/[0.06]'
                : 'border-border/50 bg-background/80'
            )}
          >
            <div className='flex items-center justify-between gap-1'>
              <span className='text-muted-foreground truncate text-[11px]'>
                {t(item.label_key)}
              </span>
              {item.amount != null && unit && (
                <span className='text-muted-foreground/65 shrink-0 text-[10px]'>
                  / {unit}
                </span>
              )}
            </div>
            <div
              className={cn(
                'mt-0.5 truncate font-mono text-sm font-semibold tabular-nums',
                props.highlighted && 'text-emerald-600 dark:text-emerald-400'
              )}
            >
              {item.amount != null
                ? formatPriceAmount(item.amount)
                : formatPriceItemValue(item, t)}
            </div>
          </div>
        )
      })}
    </div>
  )
}

export function OfficialPricePanel(props: {
  items: RoutePricingPriceItem[]
  billingExpr?: string
}) {
  const { t } = useTranslation()

  return (
    <div className='bg-muted/35 border-border/70 rounded-xl border p-3.5'>
      <div className='mb-2.5 flex flex-wrap items-baseline justify-between gap-2'>
        <div className='text-xs font-semibold'>{t('Official base price')}</div>
        <p className='text-muted-foreground text-[11px]'>
          {t('Reference price before route multipliers are applied.')}
        </p>
      </div>
      {props.billingExpr ? (
        <DynamicPricingBreakdown
          billingExpr={props.billingExpr}
          showHeader={false}
        />
      ) : (
        <PriceGrid items={props.items} />
      )}
    </div>
  )
}

function getBillingModeLabelKey(mode: RoutePricingLine['billing_mode']) {
  if (mode === 'per_request') return 'Per request'
  if (mode === 'expression') return 'Expression'
  return 'Ratio'
}

export function RouteLineRow(props: {
  line: RoutePricingLine
  perf?: RouteModelPerfLine
}) {
  const { t } = useTranslation()
  const line = props.line
  const perf = props.perf
  const isDiscounted = Boolean(line.is_user_discounted)
  const hasExpressionBreakdown = Boolean(line.billing_expr)

  const ratioLabel =
    line.billing_mode === 'ratio' ? formatRatioCompact(line.ratio) : null

  return (
    <div
      className={cn(
        'border-border/70 flex flex-col gap-3 border-t p-4 text-sm first:border-t-0',
        isDiscounted && 'bg-emerald-500/[0.025]'
      )}
    >
      {/* Top bar: Line title & badges on left, effective multiplier on right */}
      <div className='flex flex-wrap items-start justify-between gap-x-4 gap-y-2'>
        <div className='min-w-0 flex-1'>
          <div className='flex flex-wrap items-center gap-1.5'>
            <span className='font-semibold'>{line.name}</span>
            {line.is_default && (
              <Badge
                variant='secondary'
                className='h-5 gap-1 bg-amber-500/12 px-1.5 text-[11px] text-amber-700 dark:text-amber-300'
              >
                <Star className='size-3 fill-current' aria-hidden='true' />
                {t('Default')}
              </Badge>
            )}
            {line.is_model_override && (
              <Badge variant='outline' className='h-5 px-1.5 text-[11px]'>
                {t('Model override')}
              </Badge>
            )}
            {isDiscounted && line.user_ratio != null && (
              <Badge
                variant='secondary'
                className='h-5 gap-1 bg-emerald-500/12 px-1.5 font-mono text-[11px] font-medium text-emerald-700 dark:text-emerald-300'
              >
                <Sparkles className='size-2.5' aria-hidden='true' />
                {t('Exclusive {{ratio}}', {
                  ratio: formatRatioCompact(line.user_ratio),
                })}
              </Badge>
            )}
          </div>
          {line.description && (
            <p className='text-muted-foreground mt-1 text-xs leading-relaxed'>
              {line.description}
            </p>
          )}
        </div>

        <div className='shrink-0'>
          {ratioLabel ? (
            <div className='bg-muted/50 border-border/60 inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs whitespace-nowrap'>
              <span className='text-muted-foreground'>
                {t('Effective multiplier')}
              </span>
              {isDiscounted && line.original_ratio != null ? (
                <span className='inline-flex items-center gap-1 font-mono tabular-nums'>
                  <span className='text-muted-foreground/70 line-through'>
                    {formatRatioCompact(line.original_ratio)}
                  </span>
                  <ArrowRight
                    className='text-muted-foreground/60 size-3'
                    aria-hidden='true'
                  />
                  <strong className='font-semibold text-emerald-600 dark:text-emerald-400'>
                    {ratioLabel}
                  </strong>
                </span>
              ) : (
                <strong className='text-foreground font-mono font-semibold tabular-nums'>
                  {ratioLabel}
                </strong>
              )}
            </div>
          ) : (
            <Badge variant='outline' className='h-6 px-2 text-xs'>
              {t(getBillingModeLabelKey(line.billing_mode))}
            </Badge>
          )}
        </div>
      </div>

      {/* Inline 24h route health strip */}
      {perf &&
        (perf.has_data ? (
          <div className='bg-muted/35 border-border/60 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-lg border px-3 py-2 text-xs'>
            <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
              <span className='inline-flex items-center gap-1.5'>
                <span
                  className={cn(
                    'size-1.5 shrink-0 rounded-full',
                    getSuccessRateDotClass(perf.success_rate)
                  )}
                  aria-hidden='true'
                />
                <span
                  className={cn(
                    'font-mono font-semibold tabular-nums',
                    getSuccessRateTextClass(perf.success_rate)
                  )}
                >
                  {formatUptimePct(perf.success_rate)}
                </span>
                <span className='text-muted-foreground text-[11px]'>
                  {t('Availability')}
                </span>
              </span>
              <span className='text-muted-foreground text-[11px]'>
                {t('Average TTFT')}{' '}
                <strong className='text-foreground font-mono font-semibold tabular-nums'>
                  {formatLatency(perf.avg_ttft_ms)}
                </strong>
              </span>
              <span className='text-muted-foreground text-[11px]'>
                TPS{' '}
                <strong className='text-foreground font-mono font-semibold tabular-nums'>
                  {formatThroughput(perf.avg_tps)}
                </strong>
              </span>
            </div>
            <div className='inline-flex items-center gap-2'>
              <span className='text-muted-foreground text-[10.5px]'>24h</span>
              <MiniUptimeBars
                rates={perf.series
                  .slice(-16)
                  .map((point) => point.success_rate)}
              />
            </div>
          </div>
        ) : (
          <div className='bg-muted/20 border-border/50 text-muted-foreground flex items-center gap-1.5 rounded-lg border border-dashed px-3 py-1.5 text-[11px]'>
            <span
              className='bg-muted-foreground/45 size-1.5 shrink-0 rounded-full'
              aria-hidden='true'
            />
            <span>{t('No calls in last 24h')}</span>
          </div>
        ))}

      {/* Bottom full-width price breakdown aligned with OfficialPricePanel */}
      <div className='bg-muted/30 border-border/50 rounded-xl border p-3'>
        <div className='text-muted-foreground mb-2 text-[11px] font-medium'>
          {isDiscounted
            ? t('Your discounted price')
            : t('Estimated route price')}
        </div>
        {hasExpressionBreakdown ? (
          <DynamicPricingBreakdown
            billingExpr={line.billing_expr}
            priceMultiplier={line.expression_multiplier ?? 1}
            showHeader={false}
          />
        ) : (
          <PriceGrid items={line.price_items} highlighted={isDiscounted} />
        )}
      </div>
    </div>
  )
}
