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
import { Minus, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Slider } from '@/components/ui/slider'
import { cn } from '@/lib/utils'

import { getReasonCodeLabelKey } from '../constants'
import { clampNumber } from '../lib/rule-form'
import type { RouteSwitchMode, RouteSwitchSimulateResult } from '../types'

type ThresholdCountControlProps = {
  count: number
  maxRange: number
  onChange: (nextCount: number) => void
  ariaLabel: string
}

export function ThresholdCountControl(props: ThresholdCountControlProps) {
  const { t } = useTranslation()

  const handleSliderChange = (value: number | readonly number[]) => {
    const numericValue =
      typeof value === 'number' ? value : Number(value[0] ?? 0)
    props.onChange(clampNumber(Math.round(numericValue), 0, props.maxRange))
  }

  return (
    <div className='flex flex-wrap items-center gap-3'>
      <div className='bg-background inline-flex items-center overflow-hidden rounded-md border'>
        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          className='rounded-none'
          aria-label={t('Decrease request count')}
          disabled={props.count <= 0}
          onClick={() => props.onChange(Math.max(0, props.count - 1))}
        >
          <Minus className='size-3.5' aria-hidden='true' />
        </Button>
        <span className='min-w-16 border-x px-2.5 text-center text-xs font-semibold tabular-nums'>
          {t('{{count}} reqs', { count: props.count })}
        </span>
        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          className='rounded-none'
          aria-label={t('Increase request count')}
          disabled={props.count >= props.maxRange}
          onClick={() =>
            props.onChange(Math.min(props.maxRange, props.count + 1))
          }
        >
          <Plus className='size-3.5' aria-hidden='true' />
        </Button>
      </div>

      <div className='min-w-36 flex-1'>
        <Slider
          min={0}
          max={props.maxRange}
          step={1}
          value={props.count}
          onValueChange={handleSliderChange}
          aria-label={props.ariaLabel}
        />
      </div>
    </div>
  )
}

type ThresholdProgressBarProps = {
  count: number
  threshold: number
  maxRange: number
  isMatched: boolean
  mode: RouteSwitchMode
}

export function ThresholdProgressBar(props: ThresholdProgressBarProps) {
  const safeMax = Math.max(1, props.maxRange)
  const fillPercent = Math.min(100, (props.count / safeMax) * 100)
  const markerPercent = Math.min(100, (props.threshold / safeMax) * 100)

  let fillColorClass = 'bg-muted-foreground/60'
  if (props.isMatched) {
    fillColorClass = props.mode === 'auto' ? 'bg-success' : 'bg-warning'
  }

  return (
    <div
      className='bg-border relative my-2.5 h-2 rounded-full'
      aria-hidden='true'
    >
      <div
        className={cn(
          'h-full rounded-full transition-[width,background-color] duration-150',
          fillColorClass
        )}
        style={{ width: `${fillPercent}%` }}
      />
      <div
        className='bg-foreground absolute -top-1 -bottom-1 w-0.5 rounded-full'
        style={{ left: `${markerPercent}%` }}
      />
    </div>
  )
}

type BackendSimulateVerdictProps = {
  result: RouteSwitchSimulateResult
  slotName: string
  targetLineName: string
  restoreMinutes: number
}

export function BackendSimulateVerdict(props: BackendSimulateVerdictProps) {
  const { t } = useTranslation()
  const reasonKey = getReasonCodeLabelKey(props.result.reason)
  const reasonText = reasonKey ? t(reasonKey) : props.result.reason

  let containerClass = 'border-border bg-card'
  let badgeClass = 'border-border bg-muted text-muted-foreground'
  let badgeLabel = t('No match')
  let titleText = t('Simulation result: No match')
  let detailText = reasonText
    ? reasonText
    : t('Conditions were not met; token route remains unchanged.')

  if (props.result.outcome === 'would_switch') {
    containerClass = 'border-success/40 bg-success/10'
    badgeClass = 'border-success/30 bg-success/15 text-success'
    badgeLabel = t('Would switch')
    titleText = t('Simulation result: Match · Would switch route')
    detailText =
      props.restoreMinutes === 0
        ? t(
            'New requests on "{{slot}}" would use "{{line}}" until an administrator restores the original route.',
            { slot: props.slotName, line: props.targetLineName }
          )
        : t(
            'New requests on "{{slot}}" would switch to "{{line}}" and auto-restore after {{minutes}} min. No production records were written and no tokens were changed.',
            {
              slot: props.slotName,
              line: props.targetLineName,
              minutes: props.restoreMinutes,
            }
          )
  } else if (props.result.outcome === 'observed') {
    containerClass = 'border-warning/40 bg-warning/10'
    badgeClass = 'border-warning/30 bg-warning/15 text-warning'
    badgeLabel = t('Observed only')
    titleText = t('Simulation result: Match · Observe only')
    detailText = t(
      'Rule matched in observe mode; "{{slot}}" would stay on its original route line. No production records were written and no tokens were changed.',
      { slot: props.slotName }
    )
  }

  return (
    <div
      role='status'
      aria-live='polite'
      className={cn(
        'flex flex-wrap items-start justify-between gap-2.5 rounded-lg border p-3',
        containerClass
      )}
    >
      <div className='min-w-0 flex-1'>
        <div className='text-foreground text-xs font-semibold'>{titleText}</div>
        <p className='text-muted-foreground mt-1 text-xs leading-relaxed'>
          {detailText}
        </p>
        {props.result.matched && reasonText && (
          <p className='text-muted-foreground mt-1 text-xs'>
            {t('Detail')}: {reasonText}
          </p>
        )}
      </div>
      <Badge variant='outline' className={badgeClass}>
        {badgeLabel}
      </Badge>
    </div>
  )
}
