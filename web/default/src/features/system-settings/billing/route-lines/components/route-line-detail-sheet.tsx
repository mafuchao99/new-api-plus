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
import {
  ChevronDown,
  ChevronUp,
  EyeOff,
  Link2,
  Pencil,
  Plus,
  Search,
  ShieldCheck,
  Star,
  Tags,
  Trash2,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  sideDrawerContentClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { RouteLineAccessPanel } from './route-line-access-panel'
import {
  billingModeLabel,
  formatDefaultRatio,
  formatModelPriceValue,
  getRouteLineModelSuggestions,
  splitChannelModels,
  type DetailSheetTab,
  type RouteLine,
  type RouteLineBinding,
  type RouteLineModelPrice,
  type RouteSlot,
} from '../types'

type RouteLineDetailSheetProps = {
  line: RouteLine | null
  slot: RouteSlot | null
  open: boolean
  activeTab: DetailSheetTab
  onTabChange: (tab: DetailSheetTab) => void
  onOpenChange: (open: boolean) => void
  onEditLine: (line: RouteLine) => void
  onSetSlotDefault: (slot: RouteSlot, line: RouteLine) => void
  onAddModelPrice: (line: RouteLine, presetModelName?: string) => void
  onEditModelPrice: (line: RouteLine, price: RouteLineModelPrice) => void
  onDeleteModelPrice: (line: RouteLine, price: RouteLineModelPrice) => void
  onAddBinding: (line: RouteLine) => void
  onEditBinding: (line: RouteLine, binding: RouteLineBinding) => void
  onDeleteBinding: (line: RouteLine, binding: RouteLineBinding) => void
  deletingPriceId: number | null
  deletingBindingId: number | null
  isUpdatingDefault: boolean
}

const COLLAPSED_MODELS_LIMIT = 6

function BindingCard(props: {
  binding: RouteLineBinding
  deleting: boolean
  onEdit: () => void
  onDelete: () => void
}) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  const models = useMemo(
    () => splitChannelModels(props.binding.channelModels),
    [props.binding.channelModels]
  )
  const visibleModels = expanded
    ? models
    : models.slice(0, COLLAPSED_MODELS_LIMIT)
  const hiddenCount = Math.max(0, models.length - COLLAPSED_MODELS_LIMIT)

  return (
    <div
      className={cn(
        'border-border/80 bg-card rounded-lg border p-3.5',
        !props.binding.enabled && 'opacity-65'
      )}
    >
      <div className='flex items-start justify-between gap-2'>
        <div className='min-w-0 flex-1'>
          <div className='flex flex-wrap items-center gap-1.5'>
            <span className='truncate font-mono text-sm font-semibold'>
              {props.binding.channelName}
            </span>
            {props.binding.isDefault && (
              <Badge
                variant='secondary'
                className='h-5 gap-1 bg-amber-500/12 px-1.5 text-[11px] text-amber-700 dark:text-amber-300'
              >
                <Star className='size-3 fill-current' aria-hidden='true' />
                {t('Default')}
              </Badge>
            )}
            <Badge variant='outline' className='h-5 px-1.5 text-[11px]'>
              {props.binding.channelType}
            </Badge>
            {!props.binding.enabled && (
              <Badge variant='outline' className='h-5 px-1.5 text-[11px]'>
                {t('Disabled')}
              </Badge>
            )}
            {props.binding.nonStreamPriority !== null && (
              <Badge variant='outline' className='h-5 px-1.5 text-[11px]'>
                {t('Non-streaming priority')} {props.binding.nonStreamPriority}
              </Badge>
            )}
          </div>
          {props.binding.description && (
            <p className='text-muted-foreground mt-1 text-xs'>
              {props.binding.description}
            </p>
          )}
        </div>

        <div className='flex shrink-0 items-center gap-1'>
          <Badge variant='outline' className='h-5 font-mono text-[11px]'>
            P{props.binding.priority}
          </Badge>
          <Badge variant='outline' className='h-5 font-mono text-[11px]'>
            W{props.binding.weight}
          </Badge>
          <Button
            type='button'
            variant='ghost'
            size='icon-sm'
            className='size-7'
            onClick={props.onEdit}
            aria-label={t('Edit channel binding')}
          >
            <Pencil className='size-3.5' />
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='icon-sm'
            className='text-muted-foreground hover:text-destructive size-7'
            onClick={props.onDelete}
            disabled={props.deleting}
            aria-label={t('Delete channel binding')}
          >
            <Trash2 className='size-3.5' />
          </Button>
        </div>
      </div>

      {models.length > 0 && (
        <div className='border-border/50 mt-3 border-t pt-2.5'>
          <div className='text-muted-foreground mb-1.5 flex items-center justify-between text-[11px]'>
            <span>
              {t('Supported models ({{count}})', { count: models.length })}
            </span>
            {hiddenCount > 0 && (
              <button
                type='button'
                onClick={() => setExpanded((prev) => !prev)}
                className='text-primary inline-flex items-center gap-0.5 font-medium hover:underline'
              >
                {expanded ? (
                  <>
                    <span>{t('Show less')}</span>
                    <ChevronUp className='size-3' aria-hidden='true' />
                  </>
                ) : (
                  <>
                    <span>
                      {t('Show all (+{{count}})', { count: hiddenCount })}
                    </span>
                    <ChevronDown className='size-3' aria-hidden='true' />
                  </>
                )}
              </button>
            )}
          </div>
          <div className='flex flex-wrap gap-1'>
            {visibleModels.map((model) => (
              <span
                key={model}
                className='bg-muted/70 text-foreground/85 rounded px-1.5 py-0.5 font-mono text-[11px]'
              >
                {model}
              </span>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

export function RouteLineDetailSheet(props: RouteLineDetailSheetProps) {
  const { t } = useTranslation()
  const [priceSearch, setPriceSearch] = useState('')
  const [showUncoveredModels, setShowUncoveredModels] = useState(false)

  const lineId = props.line?.id ?? null
  useEffect(() => {
    setPriceSearch('')
    setShowUncoveredModels(false)
  }, [lineId])

  const line = props.line
  const isSlotDefault = Boolean(
    line && props.slot && props.slot.defaultRouteLineId === line.id
  )
  const canSetDefault = Boolean(
    line && props.slot && !isSlotDefault && line.enabled
  )

  const filteredPrices = useMemo(() => {
    if (!line) return []
    const term = priceSearch.trim().toLowerCase()
    if (!term) return line.modelPrices
    return line.modelPrices.filter(
      (price) =>
        price.modelName.toLowerCase().includes(term) ||
        price.description.toLowerCase().includes(term)
    )
  }, [line, priceSearch])

  const uncoveredModels = useMemo(() => {
    if (!line) return []
    const pricedSet = new Set(line.modelPrices.map((price) => price.modelName))
    return getRouteLineModelSuggestions(line).filter(
      (model) => !pricedSet.has(model)
    )
  }, [line])

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-xl lg:max-w-2xl')}
      >
        {line && (
          <>
            <SheetHeader className={sideDrawerHeaderClassName('pr-12')}>
              <div className='flex items-start gap-3'>
                {line.slot?.icon && (
                  <span
                    className='bg-muted/70 mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-lg'
                    aria-hidden='true'
                  >
                    {getLobeIcon(line.slot.icon, 20)}
                  </span>
                )}
                <div className='min-w-0 flex-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <SheetTitle className='truncate text-base font-semibold'>
                      {line.name}
                    </SheetTitle>
                    {isSlotDefault && (
                      <Badge
                        variant='secondary'
                        className='h-5 gap-1 bg-amber-500/12 px-1.5 text-[11px] text-amber-700 dark:text-amber-300'
                      >
                        <Star
                          className='size-3 fill-current'
                          aria-hidden='true'
                        />
                        {t('Default')}
                      </Badge>
                    )}
                    <span className='inline-flex items-center gap-1 text-xs font-medium'>
                      <span
                        className={cn(
                          'size-1.5 rounded-full',
                          line.enabled
                            ? 'bg-emerald-500'
                            : 'bg-muted-foreground/50'
                        )}
                        aria-hidden='true'
                      />
                      {line.enabled ? t('Enabled') : t('Disabled')}
                    </span>
                    {!line.visible && (
                      <Badge
                        variant='outline'
                        className='text-muted-foreground h-5 gap-1 px-1.5 text-[11px]'
                      >
                        <EyeOff className='size-3' aria-hidden='true' />
                        {t('Hidden')}
                      </Badge>
                    )}
                    {line.accessMode === 'exclusive' && (
                      <Badge
                        variant='secondary'
                        className='h-5 gap-1 bg-violet-500/12 px-1.5 text-[11px] text-violet-700 dark:text-violet-300'
                      >
                        <ShieldCheck className='size-3' aria-hidden='true' />
                        {t('Exclusive')}
                      </Badge>
                    )}
                  </div>
                  <SheetDescription className='mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs'>
                    <span className='font-mono'>{line.code}</span>
                    <span aria-hidden='true'>·</span>
                    <span>
                      {t('Slot')}: {line.slot?.name || t('No slot')}
                    </span>
                    <span aria-hidden='true'>·</span>
                    <span>
                      {t('Default ratio')}:{' '}
                      <strong className='text-foreground font-mono font-semibold'>
                        {formatDefaultRatio(line.defaultRatio)}
                      </strong>
                    </span>
                    <span aria-hidden='true'>·</span>
                    <span className='font-mono'>#{line.sort}</span>
                  </SheetDescription>
                  {line.description && (
                    <p className='text-muted-foreground mt-1.5 text-xs'>
                      {line.description}
                    </p>
                  )}
                </div>
              </div>

              <div className='mt-3 flex flex-wrap items-center gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  className='h-7 gap-1.5 text-xs'
                  onClick={() => props.onEditLine(line)}
                >
                  <Pencil className='size-3' />
                  {t('Edit route line')}
                </Button>
                {canSetDefault && props.slot && (
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    className='h-7 gap-1.5 text-xs'
                    disabled={props.isUpdatingDefault}
                    onClick={() => {
                      if (props.slot) {
                        props.onSetSlotDefault(props.slot, line)
                      }
                    }}
                  >
                    <Star className='size-3 text-amber-500' />
                    {t('Set as slot default')}
                  </Button>
                )}
              </div>
            </SheetHeader>

            <div className='flex min-h-0 flex-1 flex-col overflow-hidden'>
              <Tabs
                value={props.activeTab}
                onValueChange={(value) =>
                  props.onTabChange(value as DetailSheetTab)
                }
                className='flex min-h-0 flex-1 flex-col gap-0'
              >
                <div className='border-border/70 border-b px-4 py-2.5 sm:px-6'>
                  <TabsList className='w-full sm:w-auto'>
                    <TabsTrigger value='prices' className='gap-1.5 px-3'>
                      <Tags className='size-3.5' aria-hidden='true' />
                      <span>{t('Model prices')}</span>
                      <Badge
                        variant='secondary'
                        className='h-4.5 px-1.5 text-[11px] tabular-nums'
                      >
                        {line.modelPrices.length}
                      </Badge>
                    </TabsTrigger>
                    <TabsTrigger value='bindings' className='gap-1.5 px-3'>
                      <Link2 className='size-3.5' aria-hidden='true' />
                      <span>{t('Channel bindings')}</span>
                      <Badge
                        variant='secondary'
                        className='h-4.5 px-1.5 text-[11px] tabular-nums'
                      >
                        {line.bindings.length}
                      </Badge>
                    </TabsTrigger>
                    <TabsTrigger value='access' className='gap-1.5 px-3'>
                      <ShieldCheck className='size-3.5' aria-hidden='true' />
                      <span>{t('Access control')}</span>
                      <Badge
                        variant='secondary'
                        className='h-4.5 px-1.5 text-[11px] tabular-nums'
                      >
                        {line.accessMode === 'exclusive'
                          ? line.allowedUserCount
                          : line.deniedUserCount}
                      </Badge>
                    </TabsTrigger>
                  </TabsList>
                </div>

                {/* Model Prices Tab */}
                <TabsContent
                  value='prices'
                  className='flex min-h-0 flex-1 flex-col overflow-y-auto px-4 py-4 sm:px-6'
                >
                  <div className='bg-muted/40 border-border/60 text-muted-foreground mb-4 rounded-lg border px-3 py-2 text-xs'>
                    {t(
                      'Models without custom overrides automatically bill at the default ratio ({{ratio}}).',
                      { ratio: formatDefaultRatio(line.defaultRatio) }
                    )}
                  </div>

                  <div className='mb-3 flex flex-wrap items-center justify-between gap-2'>
                    {line.modelPrices.length > 4 ? (
                      <div className='relative min-w-44 flex-1'>
                        <Search
                          className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
                          aria-hidden='true'
                        />
                        <Input
                          value={priceSearch}
                          onChange={(event) =>
                            setPriceSearch(event.target.value)
                          }
                          placeholder={t('Filter model prices...')}
                          className='h-8 pl-8 text-xs'
                        />
                      </div>
                    ) : (
                      <div className='text-xs font-medium'>
                        {t('Custom model overrides')}
                      </div>
                    )}
                    <Button
                      type='button'
                      size='sm'
                      className='h-8 gap-1.5 text-xs'
                      onClick={() => props.onAddModelPrice(line)}
                    >
                      <Plus className='size-3.5' />
                      {t('Add model price')}
                    </Button>
                  </div>

                  {line.modelPrices.length === 0 && (
                    <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed px-4 py-8 text-center text-xs'>
                      {t(
                        'No custom model prices yet. All bound models use {{ratio}}.',
                        {
                          ratio: formatDefaultRatio(line.defaultRatio),
                        }
                      )}
                    </div>
                  )}

                  {line.modelPrices.length > 0 &&
                    filteredPrices.length === 0 && (
                      <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed px-4 py-8 text-center text-xs'>
                        {t('No matching model prices')}
                      </div>
                    )}

                  {filteredPrices.length > 0 && (
                    <div className='border-border/80 divide-border/60 divide-y overflow-hidden rounded-lg border'>
                      {filteredPrices.map((price) => (
                        <div
                          key={price.id}
                          className={cn(
                            'flex items-center justify-between gap-3 px-3.5 py-2.5',
                            !price.enabled && 'opacity-60'
                          )}
                        >
                          <div className='min-w-0 flex-1'>
                            <div className='flex flex-wrap items-center gap-1.5'>
                              <span className='truncate font-mono text-xs font-medium'>
                                {price.modelName}
                              </span>
                              <Badge
                                variant='outline'
                                className='h-5 px-1.5 text-[11px] font-normal'
                              >
                                {t(billingModeLabel(price.billingMode))}
                              </Badge>
                              {!price.enabled && (
                                <Badge
                                  variant='secondary'
                                  className='h-5 px-1.5 text-[11px]'
                                >
                                  {t('Disabled')}
                                </Badge>
                              )}
                            </div>
                            {price.description && (
                              <div className='text-muted-foreground mt-0.5 text-xs'>
                                {price.description}
                              </div>
                            )}
                          </div>

                          <div className='flex shrink-0 items-center gap-1'>
                            <Badge
                              variant='secondary'
                              className='font-mono text-xs font-semibold tabular-nums'
                            >
                              {price.billingMode === 'per_request'
                                ? t('{{price}} / request', {
                                    price: formatModelPriceValue(price),
                                  })
                                : formatModelPriceValue(price)}
                            </Badge>
                            <Button
                              type='button'
                              variant='ghost'
                              size='icon-sm'
                              className='size-7'
                              onClick={() =>
                                props.onEditModelPrice(line, price)
                              }
                              aria-label={t('Edit model price')}
                            >
                              <Pencil className='size-3.5' />
                            </Button>
                            <Button
                              type='button'
                              variant='ghost'
                              size='icon-sm'
                              className='text-muted-foreground hover:text-destructive size-7'
                              onClick={() =>
                                props.onDeleteModelPrice(line, price)
                              }
                              disabled={props.deletingPriceId === price.id}
                              aria-label={t('Delete model price')}
                            >
                              <Trash2 className='size-3.5' />
                            </Button>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}

                  {uncoveredModels.length > 0 && (
                    <div className='border-border/70 mt-5 rounded-lg border p-3'>
                      <button
                        type='button'
                        onClick={() => setShowUncoveredModels((prev) => !prev)}
                        className='flex w-full items-center justify-between text-left'
                      >
                        <div className='text-xs font-medium'>
                          {t('Models using default ratio ({{count}})', {
                            count: uncoveredModels.length,
                          })}
                        </div>
                        <span className='text-muted-foreground inline-flex items-center gap-1 text-xs'>
                          {showUncoveredModels ? t('Collapse') : t('Expand')}
                          {showUncoveredModels ? (
                            <ChevronUp
                              className='size-3.5'
                              aria-hidden='true'
                            />
                          ) : (
                            <ChevronDown
                              className='size-3.5'
                              aria-hidden='true'
                            />
                          )}
                        </span>
                      </button>
                      {showUncoveredModels && (
                        <div className='mt-2.5 flex flex-wrap gap-1.5'>
                          {uncoveredModels.map((model) => (
                            <button
                              key={model}
                              type='button'
                              onClick={() => props.onAddModelPrice(line, model)}
                              title={t('Add custom price for {{model}}', {
                                model,
                              })}
                              className='border-border/80 bg-muted/40 hover:border-primary/50 hover:bg-primary/5 inline-flex items-center gap-1 rounded-md border px-2 py-1 font-mono text-[11px] transition-colors'
                            >
                              <span>{model}</span>
                              <Plus
                                className='text-muted-foreground size-3'
                                aria-hidden='true'
                              />
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  )}
                </TabsContent>

                {/* Channel Bindings Tab */}
                <TabsContent
                  value='bindings'
                  className='flex min-h-0 flex-1 flex-col overflow-y-auto px-4 py-4 sm:px-6'
                >
                  <div className='mb-3 flex items-center justify-between gap-2'>
                    <div className='text-muted-foreground text-xs'>
                      {t(
                        'Channel bindings determine which upstreams can carry requests for this line.'
                      )}
                    </div>
                    <Button
                      type='button'
                      size='sm'
                      className='h-8 shrink-0 gap-1.5 text-xs'
                      onClick={() => props.onAddBinding(line)}
                    >
                      <Plus className='size-3.5' />
                      {t('Bind channel')}
                    </Button>
                  </div>

                  {line.bindings.length === 0 ? (
                    <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed px-4 py-8 text-center text-xs'>
                      {t('No channels bound')}
                    </div>
                  ) : (
                    <div className='flex flex-col gap-2.5'>
                      {line.bindings.map((binding) => (
                        <BindingCard
                          key={binding.id}
                          binding={binding}
                          deleting={props.deletingBindingId === binding.id}
                          onEdit={() => props.onEditBinding(line, binding)}
                          onDelete={() => props.onDeleteBinding(line, binding)}
                        />
                      ))}
                    </div>
                  )}
                </TabsContent>

                {/* Access Control Tab */}
                <TabsContent
                  value='access'
                  className='flex min-h-0 flex-1 flex-col overflow-y-auto px-4 py-4 sm:px-6'
                >
                  <RouteLineAccessPanel line={line} />
                </TabsContent>
              </Tabs>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}
