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
import { ArrowUpRight, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  formatRatioCompact,
  getEffectivePriceItem,
  getOfficialPriceItem,
  pickFeaturedLine,
} from '../lib/model-route-utils'
import { formatPriceAmount } from '../lib/price-format'
import type { RoutePricingLine, RoutePricingModel } from '../types'
import { CopyableModelName } from './copyable-model-name'

function TokenPriceTile(props: {
  label: string
  effectiveAmount?: number | null
  officialAmount?: number | null
  unit?: string
  highlighted?: boolean
}) {
  const { t } = useTranslation()
  const showOriginalStrike =
    props.effectiveAmount != null &&
    props.officialAmount != null &&
    props.effectiveAmount < props.officialAmount
  const unit = props.unit === 'request' ? t('request') : props.unit

  return (
    <div className='bg-muted/45 border-border/50 min-w-0 rounded-xl border px-3 py-2.5'>
      <div className='flex items-center justify-between gap-1'>
        <span className='text-muted-foreground text-[11px]'>{props.label}</span>
        {unit && (
          <span className='text-muted-foreground/65 text-[10px]'>/ {unit}</span>
        )}
      </div>
      {props.effectiveAmount != null ? (
        <div className='mt-1 flex items-baseline gap-1.5'>
          <span
            className={cn(
              'truncate font-mono text-base leading-none font-semibold tabular-nums',
              props.highlighted && 'text-emerald-600 dark:text-emerald-400'
            )}
          >
            {formatPriceAmount(props.effectiveAmount)}
          </span>
          {showOriginalStrike && (
            <span className='text-muted-foreground/60 truncate font-mono text-[11px] tabular-nums line-through'>
              {formatPriceAmount(props.officialAmount)}
            </span>
          )}
        </div>
      ) : (
        <div className='text-muted-foreground/60 mt-1 font-mono text-base leading-none tabular-nums'>
          -
        </div>
      )}
    </div>
  )
}

function getLineTagText(
  line: RoutePricingLine,
  t: (key: string) => string
): string {
  if (line.billing_mode === 'ratio' && line.ratio != null) {
    return `${line.name} · ${formatRatioCompact(line.ratio)}`
  }
  if (line.billing_mode === 'per_request' && line.per_request_price != null) {
    return `${line.name} · ${formatPriceAmount(line.per_request_price)}`
  }
  return `${line.name} · ${t('Expression')}`
}

export function ModelRouteCard(props: {
  model: RoutePricingModel
  activeRouteId: string
  onOpen: () => void
}) {
  const { t } = useTranslation()
  const model = props.model
  const featuredLine = pickFeaturedLine(model, props.activeRouteId)

  const officialInput = getOfficialPriceItem(model, 'input')
  const officialOutput = getOfficialPriceItem(model, 'output')
  const officialPerRequest = getOfficialPriceItem(model, 'per_request')

  const effectiveInput = getEffectivePriceItem(featuredLine, 'input')
  const effectiveOutput = getEffectivePriceItem(featuredLine, 'output')
  const effectivePerRequest = getEffectivePriceItem(featuredLine, 'per_request')
  const effectiveCacheRead = getEffectivePriceItem(featuredLine, 'cache_read')
  const effectiveCacheWrite = getEffectivePriceItem(featuredLine, 'cache_write')
  const effectiveExpression = getEffectivePriceItem(featuredLine, 'expression')

  const hasTokenPrices = Boolean(effectiveInput || effectiveOutput)
  const hasUserDiscount = Boolean(featuredLine?.is_user_discounted)
  const visibleLines = model.lines.slice(0, 2)
  const hiddenLineCount = Math.max(0, model.lines.length - visibleLines.length)

  return (
    <div
      className={cn(
        'group bg-card hover:border-foreground/25 relative flex flex-col rounded-2xl border transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md',
        hasUserDiscount &&
          'border-emerald-500/30 hover:border-emerald-500/50 dark:border-emerald-500/25'
      )}
    >
      <button
        type='button'
        onClick={props.onOpen}
        aria-label={`${t('Model details')}: ${model.id}`}
        className='focus-visible:ring-ring absolute inset-0 z-10 rounded-2xl outline-none focus-visible:ring-2 focus-visible:ring-offset-2'
      />

      <div className='flex h-full flex-col gap-3 p-4'>
        {/* Top row: Vendor + exclusive discount badge */}
        <div className='flex items-center justify-between gap-2'>
          <div className='flex min-w-0 items-center gap-2'>
            {model.icon ? (
              <span
                className='bg-muted/65 flex size-7 shrink-0 items-center justify-center rounded-lg'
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
            <div className='min-w-0'>
              <div className='text-muted-foreground truncate text-xs'>
                {model.vendor || t('Custom')}
              </div>
            </div>
          </div>

          <div className='flex shrink-0 items-center gap-1.5'>
            {hasUserDiscount && featuredLine?.user_ratio != null && (
              <Badge
                variant='secondary'
                className='h-5 gap-1 bg-emerald-500/12 px-1.5 font-mono text-[11px] font-medium text-emerald-700 tabular-nums dark:text-emerald-300'
              >
                <Sparkles className='size-2.5' aria-hidden='true' />
                {t('Exclusive {{ratio}}', {
                  ratio: formatRatioCompact(featuredLine.user_ratio),
                })}
              </Badge>
            )}
            <ArrowUpRight
              className='text-muted-foreground/45 group-hover:text-foreground size-4 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5'
              aria-hidden='true'
            />
          </div>
        </div>

        {/* Model title + description */}
        <div className='min-w-0'>
          <h3 className='min-w-0'>
            <CopyableModelName
              value={model.id}
              className='relative z-20 font-mono text-[15px] font-semibold tracking-tight'
            />
          </h3>
          {model.description && (
            <p className='text-muted-foreground mt-1 line-clamp-1 text-xs leading-relaxed'>
              {model.description}
            </p>
          )}
        </div>

        {/* Effective payable price tiles */}
        {hasTokenPrices && (
          <div className='grid grid-cols-2 gap-2'>
            <TokenPriceTile
              label={t('Input')}
              effectiveAmount={effectiveInput?.amount}
              officialAmount={officialInput?.amount}
              unit={effectiveInput?.unit ?? '1M'}
              highlighted={hasUserDiscount}
            />
            <TokenPriceTile
              label={t('Output')}
              effectiveAmount={effectiveOutput?.amount}
              officialAmount={officialOutput?.amount}
              unit={effectiveOutput?.unit ?? '1M'}
              highlighted={hasUserDiscount}
            />
          </div>
        )}

        {!hasTokenPrices && effectivePerRequest && (
          <TokenPriceTile
            label={t('Per request')}
            effectiveAmount={effectivePerRequest.amount}
            officialAmount={officialPerRequest?.amount}
            unit={effectivePerRequest.unit ?? 'request'}
            highlighted={hasUserDiscount}
          />
        )}

        {!hasTokenPrices && !effectivePerRequest && effectiveExpression && (
          <div className='bg-muted/45 border-border/50 rounded-xl border px-3 py-2.5'>
            <div className='text-muted-foreground text-[11px]'>
              {t('Expression pricing')}
            </div>
            <div className='mt-1 truncate text-xs font-medium'>
              {effectiveExpression.translate_text && effectiveExpression.text
                ? t(effectiveExpression.text)
                : effectiveExpression.text || t('Dynamic pricing')}
            </div>
          </div>
        )}

        {/* Secondary cache line */}
        {(effectiveCacheRead || effectiveCacheWrite) && (
          <div className='text-muted-foreground -mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 truncate font-mono text-[11px] tabular-nums'>
            {effectiveCacheRead?.amount != null && (
              <span>
                {t('Cache read')} {formatPriceAmount(effectiveCacheRead.amount)}
                /1M
              </span>
            )}
            {effectiveCacheRead && effectiveCacheWrite && (
              <span aria-hidden='true'>·</span>
            )}
            {effectiveCacheWrite?.amount != null && (
              <span>
                {t('Cache write')}{' '}
                {formatPriceAmount(effectiveCacheWrite.amount)}
                /1M
              </span>
            )}
          </div>
        )}

        {/* Footer: Direct route pills showing real line names + effective ratios */}
        <div className='border-border/50 mt-auto flex flex-wrap items-center gap-1.5 border-t pt-2.5'>
          {visibleLines.map((line) => (
            <Badge
              key={line.id}
              variant={featuredLine?.id === line.id ? 'secondary' : 'outline'}
              className={cn(
                'h-5 max-w-full px-2 font-mono text-[11px] font-normal tabular-nums',
                featuredLine?.id === line.id &&
                  line.is_user_discounted &&
                  'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
              )}
            >
              <span className='truncate'>{getLineTagText(line, t)}</span>
            </Badge>
          ))}
          {hiddenLineCount > 0 && (
            <Badge
              variant='outline'
              className='text-muted-foreground h-5 px-1.5 text-[11px] tabular-nums'
            >
              +{hiddenLineCount}
            </Badge>
          )}
        </div>
      </div>
    </div>
  )
}
