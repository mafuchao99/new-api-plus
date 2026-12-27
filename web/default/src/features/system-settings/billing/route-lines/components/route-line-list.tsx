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
  AlertCircle,
  ChevronDown,
  ChevronRight,
  EyeOff,
  Link2,
  MoreHorizontal,
  Pencil,
  Plus,
  Route,
  ShieldCheck,
  SlidersHorizontal,
  Star,
  Tags,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
  formatDefaultRatio,
  splitChannelModels,
  type DetailSheetTab,
  type LineViewMode,
  type RouteLine,
  type RouteSlot,
  type SlotFilterValue,
} from '../types'

type RouteLineListProps = {
  slots: RouteSlot[]
  allLines: RouteLine[]
  filteredLines: RouteLine[]
  lineById: Map<number, RouteLine>
  slotById: Map<number, RouteSlot>
  selectedSlot: SlotFilterValue
  viewMode: LineViewMode
  isLoading: boolean
  hasActiveFilters: boolean
  onResetFilters: () => void
  onCreateSlot: () => void
  onCreateLineInSlot: (slotId?: number) => void
  onEditSlot: (slot: RouteSlot) => void
  onEditLine: (line: RouteLine) => void
  onOpenLineDetail: (line: RouteLine, tab: DetailSheetTab) => void
  onSetSlotDefault: (slot: RouteSlot, line: RouteLine) => void
  onQuickToggleEnabled: (line: RouteLine) => void
  isUpdatingDefault: boolean
  isTogglingLine: boolean
}

function LineStatusDot(props: {
  enabled: boolean
  visible: boolean
  accessMode: RouteLine['accessMode']
  allowedUserCount: number
  deniedUserCount: number
}) {
  const { t } = useTranslation()

  return (
    <div className='flex flex-wrap items-center gap-1.5'>
      <span className='inline-flex items-center gap-1.5 text-xs font-medium whitespace-nowrap'>
        <span
          className={cn(
            'size-1.5 rounded-full',
            props.enabled ? 'bg-emerald-500' : 'bg-muted-foreground/45'
          )}
          aria-hidden='true'
        />
        <span
          className={
            props.enabled ? 'text-foreground' : 'text-muted-foreground'
          }
        >
          {props.enabled ? t('Enabled') : t('Disabled')}
        </span>
      </span>
      {!props.visible && (
        <Badge
          variant='outline'
          className='text-muted-foreground h-5 gap-1 px-1.5 text-[11px] font-normal'
        >
          <EyeOff className='size-3' aria-hidden='true' />
          {t('Hidden')}
        </Badge>
      )}
      {props.accessMode === 'exclusive' && (
        <Badge
          variant='secondary'
          className='h-5 gap-1 bg-violet-500/12 px-1.5 text-[11px] font-medium text-violet-700 dark:text-violet-300'
        >
          <ShieldCheck className='size-3' aria-hidden='true' />
          {t('Exclusive ({{count}})', { count: props.allowedUserCount })}
        </Badge>
      )}
      {props.accessMode === 'public' && props.deniedUserCount > 0 && (
        <Badge
          variant='outline'
          className='h-5 gap-1 border-amber-500/35 px-1.5 text-[11px] font-normal text-amber-700 dark:text-amber-300'
        >
          <EyeOff className='size-3' aria-hidden='true' />
          {t('Hidden for {{count}}', { count: props.deniedUserCount })}
        </Badge>
      )}
    </div>
  )
}

function getTotalModelCount(line: RouteLine): number {
  const uniqueModels = new Set<string>()
  for (const binding of line.bindings) {
    for (const model of splitChannelModels(binding.channelModels)) {
      uniqueModels.add(model)
    }
  }
  return uniqueModels.size
}

function RouteLineRowItem(props: {
  line: RouteLine
  slot?: RouteSlot | null
  isSlotDefault: boolean
  showSlotBadge: boolean
  onOpenDetail: (line: RouteLine, tab: DetailSheetTab) => void
  onEditLine: (line: RouteLine) => void
  onSetSlotDefault: (slot: RouteSlot, line: RouteLine) => void
  onQuickToggleEnabled: (line: RouteLine) => void
  isUpdatingDefault: boolean
  isTogglingLine: boolean
}) {
  const { t } = useTranslation()
  const modelCount = getTotalModelCount(props.line)
  const priceCount = props.line.modelPrices.length
  const bindingCount = props.line.bindings.length
  const firstBinding = props.line.bindings[0]
  const canSetDefault =
    Boolean(props.slot) && !props.isSlotDefault && props.line.enabled

  return (
    <div
      role='button'
      tabIndex={0}
      onClick={() => props.onOpenDetail(props.line, 'prices')}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault()
          props.onOpenDetail(props.line, 'prices')
        }
      }}
      className={cn(
        'group/row border-border/60 hover:bg-muted/40 focus-visible:ring-ring/50 grid cursor-pointer grid-cols-1 gap-3 border-b px-4 py-3 transition-colors last:border-b-0 focus-visible:ring-2 focus-visible:outline-none md:grid-cols-[minmax(0,1.4fr)_minmax(0,0.9fr)_minmax(0,1.1fr)_auto_auto] md:items-center',
        !props.line.enabled && 'bg-muted/15 opacity-70 hover:opacity-95'
      )}
    >
      {/* Column 1: Line identity */}
      <div className='min-w-0'>
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='truncate text-sm font-medium'>
            {props.line.name}
          </span>
          {props.isSlotDefault && (
            <Badge
              variant='secondary'
              className='h-5 gap-1 bg-amber-500/12 px-1.5 text-[11px] font-medium text-amber-700 dark:text-amber-300'
            >
              <Star className='size-3 fill-current' aria-hidden='true' />
              {t('Default')}
            </Badge>
          )}
          {props.showSlotBadge && props.line.slot && (
            <Badge variant='outline' className='h-5 px-1.5 text-[11px]'>
              {props.line.slot.name}
            </Badge>
          )}
        </div>
        <div className='text-muted-foreground mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs'>
          <span className='font-mono'>{props.line.code}</span>
          {props.line.description && (
            <>
              <span aria-hidden='true'>·</span>
              <span className='line-clamp-1'>{props.line.description}</span>
            </>
          )}
          {props.line.remark && (
            <>
              <span aria-hidden='true'>·</span>
              <span className='line-clamp-1 italic'>{props.line.remark}</span>
            </>
          )}
        </div>
      </div>

      {/* Column 2: Pricing */}
      <div className='flex flex-wrap items-center gap-2 md:flex-col md:items-start md:gap-1'>
        <div className='flex items-center gap-1.5'>
          <span className='bg-muted/80 rounded px-1.5 py-0.5 font-mono text-xs font-semibold tabular-nums'>
            {formatDefaultRatio(props.line.defaultRatio)}
          </span>
          <span className='text-muted-foreground text-[11px]'>
            {t('Default ratio')}
          </span>
        </div>
        <button
          type='button'
          onClick={(event) => {
            event.stopPropagation()
            props.onOpenDetail(props.line, 'prices')
          }}
          className={cn(
            'inline-flex items-center gap-1 text-xs transition-colors',
            priceCount > 0
              ? 'text-primary hover:underline'
              : 'text-muted-foreground hover:text-foreground'
          )}
        >
          <Tags className='size-3 shrink-0' aria-hidden='true' />
          <span>
            {priceCount > 0
              ? t('{{count}} custom price overrides', { count: priceCount })
              : t('Uses default ratio')}
          </span>
        </button>
      </div>

      {/* Column 3: Bound channels */}
      <div className='min-w-0'>
        {bindingCount === 0 ? (
          <button
            type='button'
            onClick={(event) => {
              event.stopPropagation()
              props.onOpenDetail(props.line, 'bindings')
            }}
            className='inline-flex items-center gap-1 text-xs text-amber-600 hover:underline dark:text-amber-400'
          >
            <AlertCircle className='size-3 shrink-0' aria-hidden='true' />
            <span>{t('No channels bound')}</span>
          </button>
        ) : (
          <button
            type='button'
            onClick={(event) => {
              event.stopPropagation()
              props.onOpenDetail(props.line, 'bindings')
            }}
            className='group/ch flex max-w-full flex-col items-start gap-1 text-left'
          >
            <div className='flex max-w-full items-center gap-1.5'>
              <Badge
                variant='outline'
                className='group-hover/ch:border-primary/40 max-w-full min-w-0 gap-1 font-mono text-xs font-normal'
              >
                {firstBinding.isDefault && (
                  <Star
                    className='size-3 shrink-0 text-amber-500'
                    aria-hidden='true'
                  />
                )}
                <span className='truncate'>{firstBinding.channelName}</span>
              </Badge>
              {bindingCount > 1 && (
                <Badge variant='secondary' className='h-5 px-1.5 text-[11px]'>
                  +{bindingCount - 1}
                </Badge>
              )}
            </div>
            <span className='text-muted-foreground text-[11px] tabular-nums'>
              {firstBinding.channelType}
              {modelCount > 0
                ? ` · ${t('{{count}} models', { count: modelCount })}`
                : ''}
            </span>
          </button>
        )}
      </div>

      {/* Column 4: Status & visibility */}
      <div className='flex items-center justify-between gap-2 md:justify-start'>
        <LineStatusDot
          enabled={props.line.enabled}
          visible={props.line.visible}
          accessMode={props.line.accessMode}
          allowedUserCount={props.line.allowedUserCount}
          deniedUserCount={props.line.deniedUserCount}
        />
      </div>

      {/* Column 5: Actions */}
      <div
        className='flex items-center justify-end gap-1'
        onClick={(event) => event.stopPropagation()}
      >
        <Button
          type='button'
          variant='outline'
          size='sm'
          className='h-7 gap-1 px-2.5 text-xs'
          onClick={() => props.onOpenDetail(props.line, 'prices')}
        >
          <SlidersHorizontal className='size-3' aria-hidden='true' />
          {t('Configure')}
        </Button>

        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                type='button'
                variant='ghost'
                size='icon-sm'
                className='size-7'
                aria-label={t('More actions')}
              />
            }
          >
            <MoreHorizontal className='size-4' />
          </DropdownMenuTrigger>
          <DropdownMenuContent align='end' className='w-44'>
            <DropdownMenuItem onClick={() => props.onEditLine(props.line)}>
              <Pencil className='size-3.5' />
              {t('Edit route line')}
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() => props.onOpenDetail(props.line, 'prices')}
            >
              <Tags className='size-3.5' />
              {t('Manage prices')}
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() => props.onOpenDetail(props.line, 'bindings')}
            >
              <Link2 className='size-3.5' />
              {t('Manage bindings')}
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() => props.onOpenDetail(props.line, 'access')}
            >
              <ShieldCheck className='size-3.5' />
              {t('Access control')}
            </DropdownMenuItem>
            {canSetDefault && props.slot && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  disabled={props.isUpdatingDefault}
                  onClick={() => {
                    if (props.slot) {
                      props.onSetSlotDefault(props.slot, props.line)
                    }
                  }}
                >
                  <Star className='size-3.5' />
                  {t('Set as slot default')}
                </DropdownMenuItem>
              </>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem
              disabled={props.isTogglingLine}
              onClick={() => props.onQuickToggleEnabled(props.line)}
            >
              {props.line.enabled ? t('Disable line') : t('Enable line')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  )
}

function SlotGroupCard(props: {
  slot: RouteSlot | null
  lines: RouteLine[]
  defaultLine?: RouteLine | null
  onEditSlot?: (slot: RouteSlot) => void
  onCreateLineInSlot: (slotId?: number) => void
  onEditLine: (line: RouteLine) => void
  onOpenLineDetail: (line: RouteLine, tab: DetailSheetTab) => void
  onSetSlotDefault: (slot: RouteSlot, line: RouteLine) => void
  onQuickToggleEnabled: (line: RouteLine) => void
  isUpdatingDefault: boolean
  isTogglingLine: boolean
}) {
  const { t } = useTranslation()
  const [collapsed, setCollapsed] = useState(false)

  const enabledCount = props.lines.filter((line) => line.enabled).length

  return (
    <div className='bg-card border-border/80 overflow-hidden rounded-xl border'>
      <div className='bg-muted/30 border-border/60 flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2.5'>
        <button
          type='button'
          onClick={() => setCollapsed((prev) => !prev)}
          className='flex min-w-0 flex-1 items-center gap-2.5 text-left'
        >
          {collapsed ? (
            <ChevronRight
              className='text-muted-foreground size-4 shrink-0'
              aria-hidden='true'
            />
          ) : (
            <ChevronDown
              className='text-muted-foreground size-4 shrink-0'
              aria-hidden='true'
            />
          )}

          {props.slot?.icon ? (
            <span
              className='bg-background border-border/60 flex size-7 shrink-0 items-center justify-center rounded-md border'
              aria-hidden='true'
            >
              {getLobeIcon(props.slot.icon, 16)}
            </span>
          ) : (
            <span
              className='bg-background border-border/60 text-muted-foreground flex size-7 shrink-0 items-center justify-center rounded-md border text-xs font-semibold'
              aria-hidden='true'
            >
              {props.slot ? (
                props.slot.name.trim().slice(0, 1).toUpperCase()
              ) : (
                <Route className='size-3.5' />
              )}
            </span>
          )}

          <div className='min-w-0'>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='truncate text-sm font-semibold'>
                {props.slot ? props.slot.name : t('Unassigned slot')}
              </span>
              {props.slot && (
                <span className='text-muted-foreground font-mono text-xs'>
                  {props.slot.code}
                </span>
              )}
              <Badge
                variant='secondary'
                className='h-5 px-1.5 text-[11px] tabular-nums'
              >
                {enabledCount}/{props.lines.length}
              </Badge>
              {props.slot && !props.slot.enabled && (
                <Badge variant='outline' className='h-5 px-1.5 text-[11px]'>
                  {t('Disabled')}
                </Badge>
              )}
            </div>
            {props.slot && (
              <div className='text-muted-foreground mt-0.5 flex flex-wrap items-center gap-x-2 text-xs'>
                {props.defaultLine ? (
                  <span className='inline-flex items-center gap-1'>
                    <Star
                      className='size-3 text-amber-500'
                      aria-hidden='true'
                    />
                    <span>
                      {t('Default')}: {props.defaultLine.name}
                    </span>
                  </span>
                ) : (
                  <span className='inline-flex items-center gap-1 text-amber-600 dark:text-amber-400'>
                    <AlertCircle className='size-3' aria-hidden='true' />
                    <span>{t('No default line')}</span>
                  </span>
                )}
                {props.slot.description && (
                  <>
                    <span aria-hidden='true'>·</span>
                    <span className='truncate'>{props.slot.description}</span>
                  </>
                )}
              </div>
            )}
          </div>
        </button>

        <div className='flex items-center gap-1.5'>
          {props.slot && props.onEditSlot && (
            <Button
              type='button'
              variant='ghost'
              size='sm'
              className='h-7 gap-1 px-2 text-xs'
              onClick={() => {
                if (props.slot) props.onEditSlot?.(props.slot)
              }}
            >
              <Pencil className='size-3' aria-hidden='true' />
              <span className='hidden sm:inline'>{t('Edit slot')}</span>
            </Button>
          )}
          <Button
            type='button'
            variant='outline'
            size='sm'
            className='h-7 gap-1 px-2 text-xs'
            onClick={() => props.onCreateLineInSlot(props.slot?.id)}
          >
            <Plus className='size-3' aria-hidden='true' />
            <span className='hidden sm:inline'>{t('Add line')}</span>
          </Button>
        </div>
      </div>

      {!collapsed && (
        <div>
          {props.lines.length === 0 ? (
            <div className='text-muted-foreground flex items-center justify-between gap-3 px-4 py-6 text-xs'>
              <span>{t('No route lines in this slot yet')}</span>
              <Button
                type='button'
                variant='outline'
                size='sm'
                className='h-7 text-xs'
                onClick={() => props.onCreateLineInSlot(props.slot?.id)}
              >
                <Plus className='size-3' />
                {t('Add line')}
              </Button>
            </div>
          ) : (
            props.lines.map((line) => (
              <RouteLineRowItem
                key={line.id}
                line={line}
                slot={props.slot}
                isSlotDefault={props.slot?.defaultRouteLineId === line.id}
                showSlotBadge={false}
                onOpenDetail={props.onOpenLineDetail}
                onEditLine={props.onEditLine}
                onSetSlotDefault={props.onSetSlotDefault}
                onQuickToggleEnabled={props.onQuickToggleEnabled}
                isUpdatingDefault={props.isUpdatingDefault}
                isTogglingLine={props.isTogglingLine}
              />
            ))
          )}
        </div>
      )}
    </div>
  )
}

export function RouteLineList(props: RouteLineListProps) {
  const { t } = useTranslation()

  if (props.isLoading) {
    return (
      <div className='bg-card border-border/80 text-muted-foreground flex min-h-48 items-center justify-center rounded-xl border text-sm'>
        {t('Loading...')}
      </div>
    )
  }

  const activeSlot =
    typeof props.selectedSlot === 'number'
      ? (props.slotById.get(props.selectedSlot) ?? null)
      : null

  // Flat Table View
  if (props.viewMode === 'table') {
    return (
      <div className='bg-card border-border/80 overflow-hidden rounded-xl border'>
        <div className='overflow-x-auto'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('Line')}</TableHead>
                <TableHead>{t('Slot')}</TableHead>
                <TableHead>{t('Default ratio')}</TableHead>
                <TableHead>{t('Model prices')}</TableHead>
                <TableHead>{t('Bound channels')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead className='text-right'>{t('Actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {props.filteredLines.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={7}
                    className='text-muted-foreground h-32 text-center'
                  >
                    <div className='flex flex-col items-center gap-2'>
                      <span>
                        {props.hasActiveFilters
                          ? t('No matching route lines')
                          : t('No route lines yet')}
                      </span>
                      {props.hasActiveFilters ? (
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          onClick={props.onResetFilters}
                        >
                          {t('Reset filters')}
                        </Button>
                      ) : (
                        <div className='flex flex-wrap items-center justify-center gap-2'>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            onClick={props.onCreateSlot}
                          >
                            <Plus className='size-3.5' />
                            {t('Create slot')}
                          </Button>
                          <Button
                            type='button'
                            size='sm'
                            onClick={() => props.onCreateLineInSlot()}
                          >
                            <Plus className='size-3.5' />
                            {t('Create line')}
                          </Button>
                        </div>
                      )}
                    </div>
                  </TableCell>
                </TableRow>
              ) : (
                props.filteredLines.map((line) => {
                  const slot = line.slotId
                    ? (props.slotById.get(line.slotId) ?? null)
                    : null
                  const isSlotDefault = slot?.defaultRouteLineId === line.id
                  const firstBinding = line.bindings[0]
                  const modelCount = getTotalModelCount(line)

                  return (
                    <TableRow
                      key={line.id}
                      className={cn(
                        'cursor-pointer',
                        !line.enabled && 'opacity-65'
                      )}
                      onClick={() => props.onOpenLineDetail(line, 'prices')}
                    >
                      <TableCell>
                        <div className='min-w-44'>
                          <div className='flex items-center gap-1.5'>
                            <span className='font-medium'>{line.name}</span>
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
                          </div>
                          <div className='text-muted-foreground mt-0.5 flex items-center gap-1.5 text-xs'>
                            <span className='font-mono'>{line.code}</span>
                            {line.description && (
                              <>
                                <span aria-hidden='true'>·</span>
                                <span className='max-w-52 truncate'>
                                  {line.description}
                                </span>
                              </>
                            )}
                          </div>
                        </div>
                      </TableCell>
                      <TableCell>
                        {line.slot ? (
                          <Badge variant='outline' className='gap-1.5'>
                            {line.slot.icon && (
                              <span
                                className='flex size-3.5 items-center justify-center'
                                aria-hidden='true'
                              >
                                {getLobeIcon(line.slot.icon, 13)}
                              </span>
                            )}
                            <span>{line.slot.name}</span>
                          </Badge>
                        ) : (
                          <span className='text-muted-foreground text-xs'>
                            {t('Unassigned')}
                          </span>
                        )}
                      </TableCell>
                      <TableCell className='font-mono font-medium tabular-nums'>
                        {formatDefaultRatio(line.defaultRatio)}
                      </TableCell>
                      <TableCell>
                        <button
                          type='button'
                          onClick={(event) => {
                            event.stopPropagation()
                            props.onOpenLineDetail(line, 'prices')
                          }}
                          className={cn(
                            'text-xs hover:underline',
                            line.modelPrices.length > 0
                              ? 'text-primary font-medium'
                              : 'text-muted-foreground'
                          )}
                        >
                          {line.modelPrices.length > 0
                            ? t('{{count}} rules', {
                                count: line.modelPrices.length,
                              })
                            : t('Default ratio')}
                        </button>
                      </TableCell>
                      <TableCell>
                        {firstBinding ? (
                          <button
                            type='button'
                            onClick={(event) => {
                              event.stopPropagation()
                              props.onOpenLineDetail(line, 'bindings')
                            }}
                            className='flex items-center gap-1.5 hover:underline'
                          >
                            <Badge
                              variant='outline'
                              className='max-w-44 gap-1 font-mono text-xs font-normal'
                            >
                              {firstBinding.isDefault && (
                                <Star
                                  className='size-3 shrink-0 text-amber-500'
                                  aria-hidden='true'
                                />
                              )}
                              <span className='truncate'>
                                {firstBinding.channelName}
                              </span>
                            </Badge>
                            {line.bindings.length > 1 && (
                              <Badge
                                variant='secondary'
                                className='h-5 px-1.5 text-[11px]'
                              >
                                +{line.bindings.length - 1}
                              </Badge>
                            )}
                            {modelCount > 0 && (
                              <span className='text-muted-foreground text-xs tabular-nums'>
                                ({modelCount})
                              </span>
                            )}
                          </button>
                        ) : (
                          <span className='text-xs text-amber-600 dark:text-amber-400'>
                            {t('No channels bound')}
                          </span>
                        )}
                      </TableCell>
                      <TableCell>
                        <LineStatusDot
                          enabled={line.enabled}
                          visible={line.visible}
                          accessMode={line.accessMode}
                          allowedUserCount={line.allowedUserCount}
                          deniedUserCount={line.deniedUserCount}
                        />
                      </TableCell>
                      <TableCell
                        className='text-right'
                        onClick={(event) => event.stopPropagation()}
                      >
                        <div className='flex items-center justify-end gap-1'>
                          <Button
                            type='button'
                            variant='outline'
                            size='sm'
                            className='h-7 px-2.5 text-xs'
                            onClick={() =>
                              props.onOpenLineDetail(line, 'prices')
                            }
                          >
                            {t('Configure')}
                          </Button>
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon-sm'
                            className='size-7'
                            onClick={() => props.onEditLine(line)}
                            aria-label={t('Edit route line')}
                          >
                            <Pencil className='size-3.5' />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })
              )}
            </TableBody>
          </Table>
        </div>
      </div>
    )
  }

  // Single Slot Focused View
  if (activeSlot) {
    const defaultLine = activeSlot.defaultRouteLineId
      ? (props.lineById.get(activeSlot.defaultRouteLineId) ?? null)
      : null

    return (
      <div className='flex flex-col gap-3'>
        <div className='bg-card border-border/80 flex flex-wrap items-center justify-between gap-3 rounded-xl border p-4'>
          <div className='flex min-w-0 items-center gap-3'>
            {activeSlot.icon ? (
              <span
                className='bg-muted/70 flex size-10 shrink-0 items-center justify-center rounded-lg'
                aria-hidden='true'
              >
                {getLobeIcon(activeSlot.icon, 22)}
              </span>
            ) : (
              <span
                className='bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-lg text-sm font-semibold'
                aria-hidden='true'
              >
                {activeSlot.name.trim().slice(0, 1).toUpperCase()}
              </span>
            )}
            <div className='min-w-0'>
              <div className='flex flex-wrap items-center gap-2'>
                <h3 className='truncate text-base font-semibold'>
                  {activeSlot.name}
                </h3>
                <Badge variant='outline' className='font-mono text-xs'>
                  {activeSlot.code}
                </Badge>
                <span className='text-muted-foreground font-mono text-xs'>
                  #{activeSlot.sort}
                </span>
                {!activeSlot.enabled && (
                  <Badge variant='secondary'>{t('Disabled')}</Badge>
                )}
              </div>
              <div className='text-muted-foreground mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs'>
                {defaultLine ? (
                  <span className='inline-flex items-center gap-1'>
                    <Star
                      className='size-3.5 text-amber-500'
                      aria-hidden='true'
                    />
                    <span>
                      {t('Default route line')}:{' '}
                      <strong className='text-foreground font-medium'>
                        {defaultLine.name}
                      </strong>
                    </span>
                  </span>
                ) : (
                  <span className='inline-flex items-center gap-1 text-amber-600 dark:text-amber-400'>
                    <AlertCircle className='size-3.5' aria-hidden='true' />
                    <span>{t('No default line')}</span>
                  </span>
                )}
                {activeSlot.description && (
                  <span>{activeSlot.description}</span>
                )}
              </div>
            </div>
          </div>

          <div className='flex flex-wrap items-center gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => props.onEditSlot(activeSlot)}
            >
              <Pencil className='size-3.5' />
              {t('Edit slot')}
            </Button>
            <Button
              type='button'
              size='sm'
              onClick={() => props.onCreateLineInSlot(activeSlot.id)}
            >
              <Plus className='size-3.5' />
              {t('Add line')}
            </Button>
          </div>
        </div>

        <div className='bg-card border-border/80 overflow-hidden rounded-xl border'>
          {props.filteredLines.length === 0 ? (
            <div className='text-muted-foreground flex flex-col items-center justify-center gap-2 px-4 py-12 text-sm'>
              <span>
                {props.hasActiveFilters
                  ? t('No matching route lines')
                  : t('No route lines in this slot yet')}
              </span>
              {props.hasActiveFilters ? (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={props.onResetFilters}
                >
                  {t('Reset filters')}
                </Button>
              ) : (
                <Button
                  type='button'
                  size='sm'
                  onClick={() => props.onCreateLineInSlot(activeSlot.id)}
                >
                  <Plus className='size-3.5' />
                  {t('Add line')}
                </Button>
              )}
            </div>
          ) : (
            props.filteredLines.map((line) => (
              <RouteLineRowItem
                key={line.id}
                line={line}
                slot={activeSlot}
                isSlotDefault={activeSlot.defaultRouteLineId === line.id}
                showSlotBadge={false}
                onOpenDetail={props.onOpenLineDetail}
                onEditLine={props.onEditLine}
                onSetSlotDefault={props.onSetSlotDefault}
                onQuickToggleEnabled={props.onQuickToggleEnabled}
                isUpdatingDefault={props.isUpdatingDefault}
                isTogglingLine={props.isTogglingLine}
              />
            ))
          )}
        </div>
      </div>
    )
  }

  // Unassigned Slot View
  if (props.selectedSlot === 'unassigned') {
    return (
      <SlotGroupCard
        slot={null}
        lines={props.filteredLines}
        onCreateLineInSlot={props.onCreateLineInSlot}
        onEditLine={props.onEditLine}
        onOpenLineDetail={props.onOpenLineDetail}
        onSetSlotDefault={props.onSetSlotDefault}
        onQuickToggleEnabled={props.onQuickToggleEnabled}
        isUpdatingDefault={props.isUpdatingDefault}
        isTogglingLine={props.isTogglingLine}
      />
    )
  }

  // All Routes — Grouped by Slot
  const linesBySlot = new Map<number, RouteLine[]>()
  const unassignedLines: RouteLine[] = []

  for (const line of props.filteredLines) {
    if (!line.slotId) {
      unassignedLines.push(line)
      continue
    }
    const existing = linesBySlot.get(line.slotId) ?? []
    existing.push(line)
    linesBySlot.set(line.slotId, existing)
  }

  const visibleSlots = props.hasActiveFilters
    ? props.slots.filter((slot) => (linesBySlot.get(slot.id)?.length ?? 0) > 0)
    : props.slots

  if (visibleSlots.length === 0 && unassignedLines.length === 0) {
    return (
      <div className='bg-card border-border/80 text-muted-foreground flex flex-col items-center justify-center gap-3 rounded-xl border px-4 py-14 text-sm'>
        <span>
          {props.hasActiveFilters
            ? t('No matching route lines')
            : t('No route lines yet')}
        </span>
        {props.hasActiveFilters ? (
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={props.onResetFilters}
          >
            {t('Reset filters')}
          </Button>
        ) : (
          <div className='flex flex-wrap items-center justify-center gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={props.onCreateSlot}
            >
              <Plus className='size-3.5' />
              {t('Create slot')}
            </Button>
            <Button
              type='button'
              size='sm'
              onClick={() => props.onCreateLineInSlot()}
            >
              <Plus className='size-3.5' />
              {t('Create line')}
            </Button>
          </div>
        )}
      </div>
    )
  }

  return (
    <div className='flex flex-col gap-3'>
      {visibleSlots.map((slot) => {
        const slotLines = linesBySlot.get(slot.id) ?? []
        const defaultLine = slot.defaultRouteLineId
          ? (props.lineById.get(slot.defaultRouteLineId) ?? null)
          : null

        return (
          <SlotGroupCard
            key={slot.id}
            slot={slot}
            lines={slotLines}
            defaultLine={defaultLine}
            onEditSlot={props.onEditSlot}
            onCreateLineInSlot={props.onCreateLineInSlot}
            onEditLine={props.onEditLine}
            onOpenLineDetail={props.onOpenLineDetail}
            onSetSlotDefault={props.onSetSlotDefault}
            onQuickToggleEnabled={props.onQuickToggleEnabled}
            isUpdatingDefault={props.isUpdatingDefault}
            isTogglingLine={props.isTogglingLine}
          />
        )
      })}

      {unassignedLines.length > 0 && (
        <SlotGroupCard
          slot={null}
          lines={unassignedLines}
          onCreateLineInSlot={props.onCreateLineInSlot}
          onEditLine={props.onEditLine}
          onOpenLineDetail={props.onOpenLineDetail}
          onSetSlotDefault={props.onSetSlotDefault}
          onQuickToggleEnabled={props.onQuickToggleEnabled}
          isUpdatingDefault={props.isUpdatingDefault}
          isTogglingLine={props.isTogglingLine}
        />
      )}
    </div>
  )
}
