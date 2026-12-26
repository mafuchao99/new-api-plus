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
import { Clock } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import type { UsageLog } from '../data/schema'
import {
  buildTimingStages,
  diagnoseTimingBottleneck,
  formatDurationMs,
  resolveTimingBreakdown,
} from '../lib/timing-waterfall'
import type { LogOtherData } from '../types'

interface RequestTimingProps {
  log: Pick<
    UsageLog,
    'use_time' | 'is_stream' | 'completion_tokens' | 'model_name'
  >
  other: LogOtherData | null | undefined
}

function diagnosisDotClass(tone: 'ok' | 'info' | 'warn' | 'danger'): string {
  switch (tone) {
    case 'danger':
      return 'bg-rose-500'
    case 'warn':
      return 'bg-amber-500'
    case 'info':
      return 'bg-violet-500'
    default:
      return 'bg-emerald-500'
  }
}

function stageAlertTextClass(alert: 'warn' | 'danger' | undefined): string {
  if (alert === 'danger') return 'text-rose-700 dark:text-rose-400 font-semibold'
  if (alert === 'warn') return 'text-amber-700 dark:text-amber-400 font-medium'
  return 'text-foreground'
}

/**
 * Full Chrome DevTools-style waterfall card for the Usage Log details dialog.
 */
export function RequestTimingWaterfall(props: RequestTimingProps) {
  const { t } = useTranslation()
  const breakdown = resolveTimingBreakdown(props.other)
  if (!breakdown) return null

  const { stages, totalMs } = buildTimingStages(breakdown, props.log.is_stream)
  if (stages.length === 0) return null

  const diagnosis = diagnoseTimingBottleneck(
    breakdown,
    totalMs,
    props.log.is_stream
  )

  let tpsBadgeLabel: string | null = null
  let tpsBadgeTitle: string | undefined
  if (props.log.is_stream && props.log.completion_tokens > 0) {
    const hasThinking = Boolean(breakdown.has_thinking)
    const genMs = hasThinking
      ? (breakdown.thinking_ms ?? 0) + (breakdown.output_ms ?? 0)
      : (breakdown.output_ms ?? 0)
    if (genMs >= 200) {
      const tps = (props.log.completion_tokens * 1000) / genMs
      if (hasThinking) {
        tpsBadgeLabel = t('Output {{tps}} t/s', { tps: tps.toFixed(1) })
        tpsBadgeTitle = t(
          'Total output speed (thinking + answer) excluding wait time'
        )
      } else {
        tpsBadgeLabel = t('Gen {{tps}} t/s', { tps: tps.toFixed(1) })
        tpsBadgeTitle = t('Generation speed excluding thinking & wait time')
      }
    }
  }

  return (
    <div className='bg-card/50 space-y-3 rounded-xl border p-3.5'>
      {/* Header */}
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex items-center gap-1.5'>
          <Clock className='text-muted-foreground size-3.5' aria-hidden='true' />
          <span className='text-xs font-semibold'>
            {t('Request Timing Breakdown')}
          </span>
        </div>
        <div className='flex items-center gap-2 font-mono text-[11px] tabular-nums'>
          {tpsBadgeLabel != null && (
            <span
              className='text-emerald-700 dark:text-emerald-400'
              title={tpsBadgeTitle}
            >
              {tpsBadgeLabel}
            </span>
          )}
          <span className='text-muted-foreground'>
            {t('Total')}{' '}
            <strong className='text-foreground'>
              {formatDurationMs(totalMs)}
            </strong>
          </span>
        </div>
      </div>

      {/* Stacked overview bar */}
      <div className='bg-muted/60 flex h-2.5 w-full overflow-hidden rounded-full'>
        {stages.map((stage) => (
          <div
            key={stage.key}
            className={cn(stage.barClass, 'h-full transition-all')}
            style={{ width: `${Math.max(stage.pct, 0.8)}%` }}
            title={`${t(stage.labelKey)}: ${formatDurationMs(stage.ms)} (${Math.round(stage.pct)}%)`}
          />
        ))}
      </div>

      {/* Waterfall rows */}
      <div className='space-y-2 sm:space-y-1.5'>
        {stages.map((stage) => {
          const pctLabel =
            stage.pct > 0 && stage.pct < 1
              ? '<1%'
              : `${Math.round(stage.pct)}%`
          return (
            <div
              key={stage.key}
              className='flex flex-col gap-1 text-xs sm:grid sm:grid-cols-[minmax(120px,1.15fr)_minmax(110px,1.6fr)_96px] sm:items-center sm:gap-2.5'
              title={t(stage.hintKey)}
            >
              <div className='flex min-w-0 items-center justify-between gap-1.5 sm:justify-start'>
                <div className='flex min-w-0 items-center gap-1.5'>
                  <span
                    className={cn('size-2 shrink-0 rounded-full', stage.dotClass)}
                    aria-hidden='true'
                  />
                  <span className='text-muted-foreground truncate text-[11.5px]'>
                    {t(stage.labelKey)}
                  </span>
                </div>
                <div className='flex shrink-0 items-baseline gap-1.5 font-mono text-[11px] tabular-nums sm:hidden'>
                  <span className={stageAlertTextClass(stage.alert)}>
                    {formatDurationMs(stage.ms)}
                  </span>
                  <span className='text-muted-foreground/75 w-7 text-right text-[10px]'>
                    {pctLabel}
                  </span>
                </div>
              </div>

              {/* DevTools waterfall track */}
              <div className='bg-muted/45 relative h-2 overflow-hidden rounded-full'>
                <div
                  className={cn(
                    stage.barClass,
                    'absolute top-0 bottom-0 rounded-full opacity-90'
                  )}
                  style={{
                    left: `${stage.startPct}%`,
                    width: `${Math.max(stage.pct, 1.5)}%`,
                  }}
                />
              </div>

              <div className='hidden items-baseline justify-end gap-1.5 font-mono text-[11px] tabular-nums sm:flex'>
                <span className={stageAlertTextClass(stage.alert)}>
                  {formatDurationMs(stage.ms)}
                </span>
                <span className='text-muted-foreground/75 w-7 text-right text-[10px]'>
                  {pctLabel}
                </span>
              </div>
            </div>
          )
        })}
      </div>

      {/* Key milestones for streaming */}
      {props.log.is_stream &&
        (breakdown.first_reasoning_ms != null ||
          breakdown.first_output_ms != null) && (
          <div className='border-border/60 text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 border-t pt-2 font-mono text-[10.5px] tabular-nums'>
            {breakdown.first_reasoning_ms != null &&
              breakdown.first_reasoning_ms > 0 && (
                <span>
                  {t('First Thought')}:{' '}
                  <strong className='text-violet-700 dark:text-violet-400'>
                    {formatDurationMs(breakdown.first_reasoning_ms)}
                  </strong>
                </span>
              )}
            {breakdown.first_output_ms != null &&
              breakdown.first_output_ms > 0 && (
                <span>
                  {t('First Visible Output')}:{' '}
                  <strong className='text-foreground'>
                    {formatDurationMs(breakdown.first_output_ms)}
                  </strong>
                </span>
              )}
          </div>
        )}

      {/* One-line bottleneck diagnosis */}
      <div className='bg-muted/40 flex items-start gap-2 rounded-lg border px-2.5 py-2 text-[11px] leading-relaxed'>
        <span
          className={cn(
            'mt-1.5 size-1.5 shrink-0 rounded-full',
            diagnosisDotClass(diagnosis.tone)
          )}
          aria-hidden='true'
        />
        <span className='text-muted-foreground'>
          {t(diagnosis.messageKey, diagnosis.params)}
        </span>
      </div>
    </div>
  )
}

/**
 * Compact waterfall summary for hovering over the Timing cell in the Usage Logs table.
 */
export function RequestTimingHoverSummary(props: RequestTimingProps) {
  const { t } = useTranslation()
  const breakdown = resolveTimingBreakdown(props.other)
  if (!breakdown) return null

  const { stages, totalMs } = buildTimingStages(breakdown, props.log.is_stream)
  if (stages.length === 0) return null

  const diagnosis = diagnoseTimingBottleneck(
    breakdown,
    totalMs,
    props.log.is_stream
  )

  return (
    <div className='space-y-2 text-xs'>
      <div className='flex items-center justify-between gap-2'>
        <span className='font-semibold text-[11.5px]'>
          {t('Timing Breakdown')}
        </span>
        <span className='font-mono text-[11px] font-semibold tabular-nums'>
          {formatDurationMs(totalMs)}
        </span>
      </div>

      {/* Mini stacked bar */}
      <div className='bg-muted/60 flex h-1.5 w-full overflow-hidden rounded-full'>
        {stages.map((stage) => (
          <div
            key={stage.key}
            className={cn(stage.barClass, 'h-full')}
            style={{ width: `${Math.max(stage.pct, 1)}%` }}
          />
        ))}
      </div>

      {/* Compact stage rows */}
      <div className='space-y-1'>
        {stages.map((stage) => (
          <div
            key={stage.key}
            className='flex items-center justify-between gap-2 text-[11px]'
          >
            <span className='text-muted-foreground flex min-w-0 items-center gap-1.5 truncate'>
              <span
                className={cn('size-1.5 shrink-0 rounded-full', stage.dotClass)}
                aria-hidden='true'
              />
              <span className='truncate'>{t(stage.labelKey)}</span>
            </span>
            <span
              className={cn(
                'shrink-0 font-mono tabular-nums',
                stageAlertTextClass(stage.alert)
              )}
            >
              {formatDurationMs(stage.ms)}
            </span>
          </div>
        ))}
      </div>

      {/* Compact diagnosis footer */}
      <div className='border-border/60 flex items-start gap-1.5 border-t pt-1.5 text-[10.5px] leading-snug'>
        <span
          className={cn(
            'mt-1 size-1.5 shrink-0 rounded-full',
            diagnosisDotClass(diagnosis.tone)
          )}
          aria-hidden='true'
        />
        <span className='text-muted-foreground'>
          {t(diagnosis.messageKey, diagnosis.params)}
        </span>
      </div>
    </div>
  )
}
