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
import { ArrowRight, Pencil, Play, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'

import { getRequestTypeShortLabelKey } from '../constants'
import { formatUnixSeconds } from '../lib/rule-form'
import type { RouteSwitchRule } from '../types'

type RuleCardProps = {
  rule: RouteSwitchRule
  isToggling: boolean
  onToggleEnabled: (rule: RouteSwitchRule, nextEnabled: boolean) => void
  onEdit: (rule: RouteSwitchRule) => void
  onSimulate: (rule: RouteSwitchRule) => void
  onDelete: (rule: RouteSwitchRule) => void
}

export function RuleCard(props: RuleCardProps) {
  const { t } = useTranslation()
  const rule = props.rule
  const lastHitFormatted = formatUnixSeconds(rule.last_hit_at)
  const requestTypeLabel = t(getRequestTypeShortLabelKey(rule.request_type))

  let actionDescription
  if (rule.mode === 'observe') {
    actionDescription = t(
      'Records matched hits without changing the token route line'
    )
  } else if (rule.restore_minutes === 0) {
    actionDescription = t('No automatic restore')
  } else {
    actionDescription = t(
      'Applies to new requests · Auto-restores after {{minutes}} min',
      { minutes: rule.restore_minutes }
    )
  }

  return (
    <article
      aria-label={rule.name}
      className={cn(
        'bg-card hover:border-foreground/20 rounded-xl border p-4 transition-colors',
        !rule.enabled && 'bg-muted/40'
      )}
    >
      <div className='mb-3 flex flex-wrap items-center justify-between gap-2'>
        <div className='flex min-w-0 flex-wrap items-center gap-2'>
          <h3 className='text-foreground truncate text-sm font-semibold'>
            {rule.name}
          </h3>
          {rule.mode === 'auto' ? (
            <Badge
              variant='outline'
              className='border-primary/30 bg-primary/10 text-primary'
            >
              {t('Auto switch')}
            </Badge>
          ) : (
            <Badge
              variant='outline'
              className='border-warning/30 bg-warning/10 text-warning'
            >
              {t('Observe only')}
            </Badge>
          )}
          {rule.enabled ? (
            <Badge
              variant='outline'
              className='border-success/30 bg-success/10 text-success'
            >
              {t('Enabled')}
            </Badge>
          ) : (
            <Badge
              variant='outline'
              className='border-border bg-muted text-muted-foreground'
            >
              {t('Disabled')}
            </Badge>
          )}
          {rule.active_count > 0 && (
            <Badge
              variant='outline'
              className='border-success/30 bg-success/10 text-success tabular-nums'
            >
              {t('{{count}} token(s) active', { count: rule.active_count })}
            </Badge>
          )}
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <Switch
            checked={rule.enabled}
            disabled={props.isToggling}
            aria-label={
              rule.enabled
                ? t('Disable rule {{name}}', { name: rule.name })
                : t('Enable rule {{name}}', { name: rule.name })
            }
            onCheckedChange={(checked) => props.onToggleEnabled(rule, checked)}
          />
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={() => props.onSimulate(rule)}
          >
            <Play className='size-3.5' aria-hidden='true' />
            {t('Simulate')}
          </Button>
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={() => props.onEdit(rule)}
          >
            <Pencil className='size-3.5' aria-hidden='true' />
            {t('Edit')}
          </Button>
        </div>
      </div>

      <div
        className={cn(
          'mb-3 grid grid-cols-1 items-stretch gap-2 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]',
          !rule.enabled && 'opacity-75'
        )}
      >
        <div className='bg-muted/50 min-w-0 rounded-lg border px-3 py-2.5'>
          <div className='text-muted-foreground mb-1 text-xs'>
            {t('Trigger condition (source threshold)')}
          </div>
          <div className='text-foreground text-sm font-medium break-words'>
            {rule.source_line_id > 0
              ? rule.source_line_name || `#${rule.source_line_id}`
              : t('Legacy channel: {{name}}', {
                  name: rule.channel_name || `#${rule.channel_id}`,
                })}
          </div>
          <div className='text-muted-foreground mt-1 text-xs tabular-nums'>
            {t(
              'Per token · {{requestType}} · Last {{seconds}}s ≥ {{threshold}} reqs',
              {
                requestType: requestTypeLabel,
                seconds: rule.window_seconds,
                threshold: rule.threshold,
              }
            )}
          </div>
        </div>

        <div
          className='text-muted-foreground flex items-center justify-start px-1 md:justify-center'
          aria-hidden='true'
        >
          <ArrowRight className='size-4 rotate-90 md:rotate-0' />
        </div>

        <div className='bg-muted/50 min-w-0 rounded-lg border px-3 py-2.5'>
          <div className='text-muted-foreground mb-1 text-xs'>
            {t('Switch action (target route slot)')}
          </div>
          <div className='text-foreground text-sm font-medium break-words'>
            {rule.mode === 'auto'
              ? t('Slot {{slot}} → {{line}}', {
                  slot: rule.slot_name || `#${rule.route_slot_id}`,
                  line: rule.target_line_name || `#${rule.target_line_id}`,
                })
              : t('Slot {{slot}} → {{line}} (record only)', {
                  slot: rule.slot_name || `#${rule.route_slot_id}`,
                  line: rule.target_line_name || `#${rule.target_line_id}`,
                })}
          </div>
          <div className='text-muted-foreground mt-1 text-xs tabular-nums'>
            {actionDescription}
          </div>
          {rule.mode === 'auto' && rule.lock_on_switch && (
            <div className='text-muted-foreground mt-1 text-xs'>
              {t('Lock route after switching')}
            </div>
          )}
        </div>
      </div>

      <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 border-t border-dashed pt-2.5 text-xs'>
        <div className='flex flex-wrap items-center gap-x-4 gap-y-1 tabular-nums'>
          <span>{t('24h hits: {{count}}', { count: rule.hits_24h })}</span>
          <span>
            {t('Last hit')}: {lastHitFormatted ?? t('No hits yet')}
          </span>
        </div>

        <Button
          type='button'
          variant='ghost'
          size='sm'
          className='text-destructive hover:bg-destructive/10 hover:text-destructive'
          onClick={() => props.onDelete(rule)}
        >
          <Trash2 className='size-3.5' aria-hidden='true' />
          {t('Delete')}
        </Button>
      </div>
    </article>
  )
}
