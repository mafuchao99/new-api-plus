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
import { Layers, Sparkles } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

export type PricingSlotSidebarItem = {
  id: string
  label: string
  icon?: string
  count: number
  hasUserDiscount: boolean
}

type PricingSlotSidebarProps = {
  slots: PricingSlotSidebarItem[]
  totalModelCount: number
  selectedSlot: string | null
  onSelectSlot: (slotId: string | null) => void
}

function SlotAvatar(props: { icon?: string; label: string }) {
  if (props.icon) {
    return (
      <span
        className='bg-muted/70 flex size-7 shrink-0 items-center justify-center rounded-lg'
        aria-hidden='true'
      >
        {getLobeIcon(props.icon, 16)}
      </span>
    )
  }

  const initial = props.label.trim().slice(0, 1).toUpperCase() || '#'
  return (
    <span
      className='bg-muted text-muted-foreground flex size-7 shrink-0 items-center justify-center rounded-lg text-xs font-semibold'
      aria-hidden='true'
    >
      {initial}
    </span>
  )
}

export function PricingSlotSidebar(props: PricingSlotSidebarProps) {
  const { t } = useTranslation()

  return (
    <>
      {/* Mobile / Tablet horizontal slot pills */}
      <div
        className='hover-scrollbar flex items-center gap-1.5 overflow-x-auto pb-1 lg:hidden'
        role='radiogroup'
        aria-label={t('Route slots')}
      >
        <button
          type='button'
          role='radio'
          aria-checked={props.selectedSlot === null}
          onClick={() => props.onSelectSlot(null)}
          className={cn(
            'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors',
            props.selectedSlot === null
              ? 'border-primary/40 bg-primary/10 text-primary'
              : 'border-border bg-card text-muted-foreground hover:text-foreground'
          )}
        >
          <Layers className='size-3.5' aria-hidden='true' />
          <span>{t('All models')}</span>
          <span className='tabular-nums opacity-70'>
            {props.totalModelCount}
          </span>
        </button>

        {props.slots.map((slot) => {
          const active = props.selectedSlot === slot.id
          return (
            <button
              key={slot.id}
              type='button'
              role='radio'
              aria-checked={active}
              onClick={() => props.onSelectSlot(active ? null : slot.id)}
              className={cn(
                'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors',
                active
                  ? 'border-primary/40 bg-primary/10 text-primary'
                  : 'border-border bg-card text-muted-foreground hover:text-foreground'
              )}
            >
              {slot.icon && (
                <span
                  className='flex size-4 items-center justify-center'
                  aria-hidden='true'
                >
                  {getLobeIcon(slot.icon, 14)}
                </span>
              )}
              <span className='max-w-32 truncate'>{slot.label}</span>
              <span className='tabular-nums opacity-70'>{slot.count}</span>
              {slot.hasUserDiscount && (
                <span
                  className='size-1.5 rounded-full bg-emerald-500'
                  aria-hidden='true'
                />
              )}
            </button>
          )
        })}
      </div>

      {/* Desktop sticky sidebar rail */}
      <aside className='bg-card/65 border-border/80 sticky top-20 hidden w-60 shrink-0 flex-col rounded-2xl border p-2.5 backdrop-blur-sm lg:flex xl:w-64'>
        <div className='text-muted-foreground mb-1.5 flex items-center justify-between px-2 py-1 text-[11px] font-semibold tracking-wider uppercase'>
          <span>{t('Route slots')}</span>
          <span className='tabular-nums'>{props.slots.length}</span>
        </div>

        <button
          type='button'
          onClick={() => props.onSelectSlot(null)}
          className={cn(
            'flex w-full items-center gap-2.5 rounded-xl px-2.5 py-2 text-left transition-colors',
            props.selectedSlot === null
              ? 'bg-accent text-accent-foreground font-medium'
              : 'text-foreground hover:bg-muted/70'
          )}
        >
          <span
            className={cn(
              'flex size-7 shrink-0 items-center justify-center rounded-lg',
              props.selectedSlot === null
                ? 'bg-primary/12 text-primary'
                : 'bg-muted text-muted-foreground'
            )}
            aria-hidden='true'
          >
            <Layers className='size-4' />
          </span>
          <span className='min-w-0 flex-1 truncate text-sm'>
            {t('All models')}
          </span>
          <span className='text-muted-foreground text-xs tabular-nums'>
            {props.totalModelCount}
          </span>
        </button>

        <div className='bg-border/60 mx-1 my-2 h-px' />

        <div className='flex max-h-[calc(100vh-14rem)] flex-col gap-0.5 overflow-y-auto pr-0.5'>
          {props.slots.map((slot) => {
            const active = props.selectedSlot === slot.id
            return (
              <button
                key={slot.id}
                type='button'
                onClick={() => props.onSelectSlot(active ? null : slot.id)}
                className={cn(
                  'flex w-full items-center gap-2.5 rounded-xl px-2.5 py-2 text-left transition-colors',
                  active
                    ? 'bg-accent text-accent-foreground font-medium'
                    : 'text-foreground hover:bg-muted/70'
                )}
              >
                <SlotAvatar icon={slot.icon} label={slot.label} />
                <span className='min-w-0 flex-1 truncate text-sm'>
                  {slot.label}
                </span>
                {slot.hasUserDiscount && (
                  <Sparkles
                    className='size-3 shrink-0 text-emerald-500'
                    aria-hidden='true'
                  />
                )}
                <span className='text-muted-foreground shrink-0 text-xs tabular-nums'>
                  {slot.count}
                </span>
              </button>
            )
          })}
        </div>
      </aside>
    </>
  )
}
