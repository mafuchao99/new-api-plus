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
import { Percent, SlidersHorizontal } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import {
  formatRatioNumber,
  roundRatio,
  type UserRouteRatioSummary,
} from './types'

type UserRouteRatioBadgeProps = {
  summary?: UserRouteRatioSummary | null
  disabled?: boolean
  onOpen: () => void
}

export function UserRouteRatioBadge(props: UserRouteRatioBadgeProps) {
  const { t } = useTranslation()
  const globalRatio =
    typeof props.summary?.global_ratio === 'number' &&
    Number.isFinite(props.summary.global_ratio)
      ? props.summary.global_ratio
      : null
  const remark = props.summary?.remark?.trim() ?? ''

  const overrideDetails = useMemo(() => {
    const rawOverrides = props.summary?.overrides ?? []
    return rawOverrides.map((item) => {
      const baseRatio =
        typeof item.route_line_default_ratio === 'number' &&
        Number.isFinite(item.route_line_default_ratio)
          ? item.route_line_default_ratio
          : 1
      return {
        lineId: item.route_line_id,
        lineName: item.route_line_name || `#${item.route_line_id}`,
        ratio: item.ratio,
        effectiveRatio: roundRatio(baseRatio * item.ratio),
      }
    })
  }, [props.summary?.overrides])

  if (props.disabled) {
    return <span className='text-muted-foreground text-xs'>-</span>
  }

  const overrideCount = overrideDetails.length
  const empty = globalRatio === null && overrideCount === 0

  if (empty) {
    return (
      <button
        type='button'
        onClick={props.onOpen}
        className='text-muted-foreground hover:text-foreground hover:border-border inline-flex items-center gap-1 rounded-md border border-transparent px-1.5 py-0.5 text-xs transition-colors'
      >
        <SlidersHorizontal className='size-3 opacity-60' aria-hidden='true' />
        <span>{t('System default')}</span>
      </button>
    )
  }

  let globalBadgeClassName = 'bg-primary/10 text-primary'
  if (globalRatio !== null && globalRatio < 1) {
    globalBadgeClassName =
      'bg-emerald-500/12 text-emerald-700 dark:text-emerald-300'
  } else if (globalRatio !== null && globalRatio > 1) {
    globalBadgeClassName = 'bg-amber-500/12 text-amber-700 dark:text-amber-300'
  }

  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <button
            type='button'
            onClick={props.onOpen}
            className='inline-flex max-w-[190px] flex-wrap items-center gap-1 text-left transition-opacity hover:opacity-85'
          />
        }
      >
        {globalRatio !== null && (
          <Badge
            variant='secondary'
            className={cn(
              'h-5 gap-1 px-1.5 font-mono text-[11px] font-medium tabular-nums',
              globalBadgeClassName
            )}
          >
            <Percent className='size-2.5' aria-hidden='true' />
            <span>
              {t('All {{ratio}}x', {
                ratio: formatRatioNumber(globalRatio),
              })}
            </span>
          </Badge>
        )}
        {overrideCount > 0 && (
          <Badge
            variant='outline'
            className='border-primary/35 bg-primary/5 text-primary h-5 px-1.5 text-[11px] font-medium tabular-nums'
          >
            {globalRatio !== null
              ? t('+{{count}} custom', { count: overrideCount })
              : t('{{count}} line(s)', { count: overrideCount })}
          </Badge>
        )}
      </TooltipTrigger>
      <TooltipContent align='start' className='max-w-72 space-y-1.5 p-2.5'>
        <div className='flex items-center justify-between gap-3 text-xs font-medium'>
          <span>{t('User route ratios')}</span>
          <span className='text-muted-foreground font-normal'>
            {t('Multiplier')}
          </span>
        </div>
        {globalRatio !== null && (
          <div className='text-xs'>
            <span className='text-muted-foreground'>
              {t('All routes fallback')}:{' '}
            </span>
            <span className='font-mono font-semibold'>
              {formatRatioNumber(globalRatio)}x
            </span>
          </div>
        )}
        {overrideDetails.length > 0 && (
          <div className='space-y-1 border-t pt-1.5 text-xs'>
            {overrideDetails.map((item) => (
              <div
                key={item.lineId}
                className='flex items-center justify-between gap-3'
              >
                <span className='truncate'>{item.lineName}</span>
                <span className='shrink-0 font-mono tabular-nums'>
                  {formatRatioNumber(item.ratio)}x
                  <span className='text-muted-foreground ml-1'>
                    ({formatRatioNumber(item.effectiveRatio)}x)
                  </span>
                </span>
              </div>
            ))}
          </div>
        )}
        {remark && (
          <div className='text-muted-foreground border-t pt-1 text-[11px]'>
            {remark}
          </div>
        )}
      </TooltipContent>
    </Tooltip>
  )
}
