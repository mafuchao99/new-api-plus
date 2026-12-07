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
import { AlertCircle, Layers, Pencil, Plus, Route, Star } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { RouteLine, RouteSlot, SlotFilterValue } from '../types'

type SlotSidebarProps = {
  slots: RouteSlot[]
  lines: RouteLine[]
  lineById: Map<number, RouteLine>
  selectedSlot: SlotFilterValue
  onSelectSlot: (slot: SlotFilterValue) => void
  onCreateSlot: () => void
  onEditSlot: (slot: RouteSlot) => void
}

function SlotIconAvatar(props: { icon: string; name: string }) {
  if (props.icon) {
    return (
      <span
        className='bg-muted/70 flex size-7 shrink-0 items-center justify-center rounded-md'
        aria-hidden='true'
      >
        {getLobeIcon(props.icon, 16)}
      </span>
    )
  }

  const initial = props.name.trim().slice(0, 1).toUpperCase() || '#'
  return (
    <span
      className='bg-muted text-muted-foreground flex size-7 shrink-0 items-center justify-center rounded-md text-xs font-semibold'
      aria-hidden='true'
    >
      {initial}
    </span>
  )
}

export function SlotSidebar(props: SlotSidebarProps) {
  const { t } = useTranslation()

  const lineCountBySlot = new Map<number, { total: number; enabled: number }>()
  let unassignedCount = 0
  let totalEnabled = 0

  for (const line of props.lines) {
    if (line.enabled) totalEnabled += 1
    if (!line.slotId) {
      unassignedCount += 1
      continue
    }
    const existing = lineCountBySlot.get(line.slotId) ?? {
      total: 0,
      enabled: 0,
    }
    existing.total += 1
    if (line.enabled) existing.enabled += 1
    lineCountBySlot.set(line.slotId, existing)
  }

  return (
    <>
      {/* Mobile / Tablet horizontal slot strip */}
      <div className='flex items-center gap-1.5 overflow-x-auto pb-1 lg:hidden'>
        <button
          type='button'
          onClick={() => props.onSelectSlot('all')}
          className={cn(
            'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors',
            props.selectedSlot === 'all'
              ? 'border-primary/40 bg-primary/10 text-primary'
              : 'border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground'
          )}
        >
          <Layers className='size-3.5' aria-hidden='true' />
          <span>{t('All routes')}</span>
          <span className='tabular-nums opacity-70'>{props.lines.length}</span>
        </button>

        {props.slots.map((slot) => {
          const counts = lineCountBySlot.get(slot.id) ?? {
            total: 0,
            enabled: 0,
          }
          const isSelected = props.selectedSlot === slot.id
          return (
            <button
              key={slot.id}
              type='button'
              onClick={() => props.onSelectSlot(slot.id)}
              className={cn(
                'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors',
                isSelected
                  ? 'border-primary/40 bg-primary/10 text-primary'
                  : 'border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground',
                !slot.enabled && 'opacity-60'
              )}
            >
              {slot.icon ? (
                <span className='flex size-4 items-center justify-center'>
                  {getLobeIcon(slot.icon, 14)}
                </span>
              ) : null}
              <span className='max-w-28 truncate'>{slot.name}</span>
              <span className='tabular-nums opacity-70'>{counts.total}</span>
            </button>
          )
        })}

        {unassignedCount > 0 && (
          <button
            type='button'
            onClick={() => props.onSelectSlot('unassigned')}
            className={cn(
              'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors',
              props.selectedSlot === 'unassigned'
                ? 'border-primary/40 bg-primary/10 text-primary'
                : 'border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground'
            )}
          >
            <span>{t('Unassigned')}</span>
            <span className='tabular-nums opacity-70'>{unassignedCount}</span>
          </button>
        )}
      </div>

      {/* Desktop left slot rail */}
      <aside className='bg-card/60 border-border/80 hidden w-64 shrink-0 flex-col rounded-xl border lg:flex xl:w-72'>
        <div className='border-border/70 flex items-center justify-between border-b px-3 py-2.5'>
          <div className='flex items-center gap-1.5'>
            <span className='text-xs font-semibold tracking-wide'>
              {t('Route slots')}
            </span>
            <Badge
              variant='secondary'
              className='h-4.5 px-1.5 text-[11px] tabular-nums'
            >
              {props.slots.length}
            </Badge>
          </div>
          <Button
            type='button'
            variant='ghost'
            size='icon-sm'
            className='size-7'
            onClick={props.onCreateSlot}
            aria-label={t('Create slot')}
            title={t('Create slot')}
          >
            <Plus className='size-3.5' />
          </Button>
        </div>

        <div className='flex flex-col gap-1 p-2'>
          <button
            type='button'
            onClick={() => props.onSelectSlot('all')}
            className={cn(
              'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors',
              props.selectedSlot === 'all'
                ? 'bg-accent text-accent-foreground'
                : 'hover:bg-muted/70 text-foreground'
            )}
          >
            <span
              className={cn(
                'flex size-7 shrink-0 items-center justify-center rounded-md',
                props.selectedSlot === 'all'
                  ? 'bg-primary/12 text-primary'
                  : 'bg-muted text-muted-foreground'
              )}
              aria-hidden='true'
            >
              <Layers className='size-4' />
            </span>
            <div className='min-w-0 flex-1'>
              <div className='flex items-center justify-between gap-2'>
                <span className='truncate text-sm font-medium'>
                  {t('All routes')}
                </span>
                <span className='text-muted-foreground text-xs font-medium tabular-nums'>
                  {props.lines.length}
                </span>
              </div>
              <div className='text-muted-foreground mt-0.5 text-[11px] tabular-nums'>
                {t('{{enabled}} active / {{total}} total', {
                  enabled: totalEnabled,
                  total: props.lines.length,
                })}
              </div>
            </div>
          </button>

          <div className='bg-border/70 mx-1 my-1 h-px' />

          <div className='flex max-h-[calc(100vh-19rem)] flex-col gap-0.5 overflow-y-auto pr-0.5'>
            {props.slots.length === 0 ? (
              <div className='text-muted-foreground px-2.5 py-6 text-center text-xs'>
                {t('No route slots yet')}
              </div>
            ) : (
              props.slots.map((slot) => {
                const counts = lineCountBySlot.get(slot.id) ?? {
                  total: 0,
                  enabled: 0,
                }
                const defaultLine = slot.defaultRouteLineId
                  ? props.lineById.get(slot.defaultRouteLineId)
                  : null
                const isSelected = props.selectedSlot === slot.id

                return (
                  <div
                    key={slot.id}
                    className={cn(
                      'group/slot relative flex items-center rounded-lg transition-colors',
                      isSelected
                        ? 'bg-accent text-accent-foreground'
                        : 'hover:bg-muted/70 text-foreground',
                      !slot.enabled && 'opacity-65'
                    )}
                  >
                    <button
                      type='button'
                      onClick={() => props.onSelectSlot(slot.id)}
                      className='flex min-w-0 flex-1 items-center gap-2.5 px-2.5 py-2 pr-8 text-left'
                    >
                      <SlotIconAvatar icon={slot.icon} name={slot.name} />
                      <div className='min-w-0 flex-1'>
                        <div className='flex items-center justify-between gap-1.5'>
                          <span className='truncate text-sm font-medium'>
                            {slot.name}
                          </span>
                          <span className='text-muted-foreground shrink-0 text-xs tabular-nums'>
                            {counts.total}
                          </span>
                        </div>
                        <div className='mt-0.5 flex items-center gap-1 text-[11px]'>
                          {defaultLine ? (
                            <span className='text-muted-foreground inline-flex min-w-0 items-center gap-1 truncate'>
                              <Star
                                className='size-2.5 shrink-0 text-amber-500'
                                aria-hidden='true'
                              />
                              <span className='truncate'>
                                {defaultLine.name}
                              </span>
                            </span>
                          ) : (
                            <span className='inline-flex items-center gap-1 text-amber-600 dark:text-amber-400'>
                              <AlertCircle
                                className='size-2.5 shrink-0'
                                aria-hidden='true'
                              />
                              <span className='truncate'>
                                {t('No default line')}
                              </span>
                            </span>
                          )}
                        </div>
                      </div>
                    </button>

                    <Button
                      type='button'
                      variant='ghost'
                      size='icon-sm'
                      className='absolute right-1 size-6 opacity-0 transition-opacity group-hover/slot:opacity-100 focus-visible:opacity-100'
                      onClick={(event) => {
                        event.stopPropagation()
                        props.onEditSlot(slot)
                      }}
                      aria-label={t('Edit route slot')}
                      title={t('Edit route slot')}
                    >
                      <Pencil className='size-3' />
                    </Button>
                  </div>
                )
              })
            )}

            {unassignedCount > 0 && (
              <>
                <div className='bg-border/70 mx-1 my-1 h-px' />
                <button
                  type='button'
                  onClick={() => props.onSelectSlot('unassigned')}
                  className={cn(
                    'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors',
                    props.selectedSlot === 'unassigned'
                      ? 'bg-accent text-accent-foreground'
                      : 'hover:bg-muted/70 text-foreground'
                  )}
                >
                  <span
                    className='bg-muted text-muted-foreground flex size-7 shrink-0 items-center justify-center rounded-md'
                    aria-hidden='true'
                  >
                    <Route className='size-3.5' />
                  </span>
                  <div className='flex min-w-0 flex-1 items-center justify-between gap-2'>
                    <span className='truncate text-sm font-medium'>
                      {t('Unassigned')}
                    </span>
                    <span className='text-muted-foreground text-xs tabular-nums'>
                      {unassignedCount}
                    </span>
                  </div>
                </button>
              </>
            )}
          </div>
        </div>
      </aside>
    </>
  )
}
