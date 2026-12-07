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
import { ChevronRight, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import {
  formatRatioCompact,
  getEffectivePriceItem,
  getOfficialPriceItem,
  pickFeaturedLine,
} from '../lib/model-route-utils'
import { formatPriceAmount } from '../lib/price-format'
import type { RoutePricingModel } from '../types'
import { CopyableModelName } from './copyable-model-name'

export function ModelRouteTable(props: {
  models: RoutePricingModel[]
  activeRouteId: string
  onSelectModel: (modelId: string) => void
}) {
  const { t } = useTranslation()

  return (
    <div className='bg-card border-border/80 overflow-hidden rounded-2xl border'>
      <div className='overflow-x-auto'>
        <Table>
          <TableHeader>
            <TableRow className='bg-muted/30 hover:bg-muted/30'>
              <TableHead className='min-w-52'>{t('Model')}</TableHead>
              <TableHead className='text-right'>{t('Input')} (/1M)</TableHead>
              <TableHead className='text-right'>{t('Output')} (/1M)</TableHead>
              <TableHead className='text-right'>{t('Cache read')}</TableHead>
              <TableHead className='min-w-48'>
                {t('Available routes')}
              </TableHead>
              <TableHead className='w-10' />
            </TableRow>
          </TableHeader>
          <TableBody>
            {props.models.map((model) => {
              const featured = pickFeaturedLine(model, props.activeRouteId)
              const officialInput = getOfficialPriceItem(model, 'input')
              const officialOutput = getOfficialPriceItem(model, 'output')
              const effectiveInput = getEffectivePriceItem(featured, 'input')
              const effectiveOutput = getEffectivePriceItem(featured, 'output')
              const effectiveCache = getEffectivePriceItem(
                featured,
                'cache_read'
              )
              const effectivePerRequest = getEffectivePriceItem(
                featured,
                'per_request'
              )
              const isDiscounted = Boolean(featured?.is_user_discounted)

              return (
                <TableRow
                  key={model.id}
                  onClick={() => props.onSelectModel(model.id)}
                  className='cursor-pointer'
                >
                  <TableCell>
                    <div className='flex items-center gap-2.5'>
                      {model.icon ? (
                        <span
                          className='bg-muted/65 flex size-7 shrink-0 items-center justify-center rounded-lg'
                          aria-hidden='true'
                        >
                          {getLobeIcon(model.icon, 15)}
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
                        <div className='flex items-center gap-1.5'>
                          <CopyableModelName
                            value={model.id}
                            className='font-mono text-xs font-semibold'
                          />
                          {isDiscounted && featured?.user_ratio != null && (
                            <Badge
                              variant='secondary'
                              className='h-4.5 gap-0.5 bg-emerald-500/12 px-1.5 font-mono text-[10px] text-emerald-700 dark:text-emerald-300'
                            >
                              <Sparkles
                                className='size-2.5'
                                aria-hidden='true'
                              />
                              {formatRatioCompact(featured.user_ratio)}
                            </Badge>
                          )}
                        </div>
                        <div className='text-muted-foreground truncate text-[11px]'>
                          {model.vendor || t('Custom')}
                        </div>
                      </div>
                    </div>
                  </TableCell>

                  {effectivePerRequest ? (
                    <TableCell colSpan={2} className='text-right'>
                      <div className='inline-flex items-baseline gap-1.5 font-mono text-xs tabular-nums'>
                        <span
                          className={cn(
                            'font-semibold',
                            isDiscounted &&
                              'text-emerald-600 dark:text-emerald-400'
                          )}
                        >
                          {formatPriceAmount(effectivePerRequest.amount)}
                        </span>
                        <span className='text-muted-foreground text-[11px]'>
                          / {t('request')}
                        </span>
                      </div>
                    </TableCell>
                  ) : (
                    <>
                      <TableCell className='text-right font-mono text-xs tabular-nums'>
                        {effectiveInput?.amount != null ? (
                          <div className='flex flex-col items-end'>
                            <span
                              className={cn(
                                'font-semibold',
                                isDiscounted &&
                                  'text-emerald-600 dark:text-emerald-400'
                              )}
                            >
                              {formatPriceAmount(effectiveInput.amount)}
                            </span>
                            {officialInput?.amount != null &&
                              effectiveInput.amount < officialInput.amount && (
                                <span className='text-muted-foreground/55 text-[10px] line-through'>
                                  {formatPriceAmount(officialInput.amount)}
                                </span>
                              )}
                          </div>
                        ) : (
                          <span className='text-muted-foreground'>-</span>
                        )}
                      </TableCell>
                      <TableCell className='text-right font-mono text-xs tabular-nums'>
                        {effectiveOutput?.amount != null ? (
                          <div className='flex flex-col items-end'>
                            <span
                              className={cn(
                                'font-semibold',
                                isDiscounted &&
                                  'text-emerald-600 dark:text-emerald-400'
                              )}
                            >
                              {formatPriceAmount(effectiveOutput.amount)}
                            </span>
                            {officialOutput?.amount != null &&
                              effectiveOutput.amount <
                                officialOutput.amount && (
                                <span className='text-muted-foreground/55 text-[10px] line-through'>
                                  {formatPriceAmount(officialOutput.amount)}
                                </span>
                              )}
                          </div>
                        ) : (
                          <span className='text-muted-foreground'>-</span>
                        )}
                      </TableCell>
                    </>
                  )}

                  <TableCell className='text-muted-foreground text-right font-mono text-xs tabular-nums'>
                    {effectiveCache?.amount != null
                      ? formatPriceAmount(effectiveCache.amount)
                      : '-'}
                  </TableCell>

                  <TableCell>
                    <div className='flex flex-wrap items-center gap-1'>
                      {model.lines.slice(0, 2).map((line) => (
                        <Badge
                          key={line.id}
                          variant='outline'
                          className='h-5 font-mono text-[11px] font-normal tabular-nums'
                        >
                          {line.name}
                          {line.billing_mode === 'ratio' &&
                            line.ratio != null &&
                            ` · ${formatRatioCompact(line.ratio)}`}
                        </Badge>
                      ))}
                      {model.lines.length > 2 && (
                        <Badge
                          variant='secondary'
                          className='h-5 px-1.5 text-[11px]'
                        >
                          +{model.lines.length - 2}
                        </Badge>
                      )}
                    </div>
                  </TableCell>

                  <TableCell className='text-right'>
                    <ChevronRight
                      className='text-muted-foreground/50 inline size-4'
                      aria-hidden='true'
                    />
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
