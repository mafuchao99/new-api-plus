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
  Layers,
  Pencil,
  Radio,
  RotateCcw,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'

import {
  PROXY_HEALTH_CONFIG,
  PROXY_STATUS,
  getStrategyLabelKey,
} from '../constants'
import type { ProxyPool } from '../types'
import type { BoundChannelsTarget } from './proxy-bound-channels-dialog'

interface ProxyPoolsPanelProps {
  pools: ProxyPool[]
  loading: boolean
  togglingId: number | null
  onEdit: (pool: ProxyPool) => void
  onDelete: (pool: ProxyPool) => void
  onToggleStatus: (pool: ProxyPool, enabled: boolean) => void
  onResetCooldowns: (pool: ProxyPool) => void
  onShowChannels: (target: BoundChannelsTarget) => void
}

const POOL_SKELETONS = ['pool-sk-1', 'pool-sk-2']

export function ProxyPoolsPanel(props: ProxyPoolsPanelProps) {
  const { t } = useTranslation()

  if (props.loading) {
    return (
      <div className='grid grid-cols-1 gap-4 lg:grid-cols-2'>
        {POOL_SKELETONS.map((key) => (
          <Skeleton key={key} className='h-56 w-full rounded-xl' />
        ))}
      </div>
    )
  }

  if (props.pools.length === 0) {
    return (
      <div className='bg-card flex flex-col items-center justify-center rounded-xl border border-dashed px-6 py-16 text-center'>
        <div className='bg-primary/10 text-primary mb-3 flex size-11 items-center justify-center rounded-full'>
          <Layers className='size-5' />
        </div>
        <div className='text-sm font-medium'>{t('No proxy pools yet')}</div>
        <p className='text-muted-foreground mt-1 max-w-md text-xs'>
          {t(
            'Create a proxy pool to combine multiple proxy nodes with round-robin, weighted, or priority failover routing and automatic retry on 403/429.'
          )}
        </p>
      </div>
    )
  }

  return (
    <div className='grid grid-cols-1 gap-4 lg:grid-cols-2'>
      {props.pools.map((pool) => {
        const isEnabled = pool.status === PROXY_STATUS.ENABLED
        const total = pool.summary.total_count
        const healthy = pool.summary.healthy_count
        const cooling = pool.summary.cooling_count
        const healthPercent = total > 0 ? Math.round((healthy / total) * 100) : 0
        let healthBarClass = 'bg-rose-500'
        if (healthPercent >= 70) {
          healthBarClass = 'bg-emerald-500'
        } else if (healthPercent >= 35) {
          healthBarClass = 'bg-amber-500'
        }

        return (
          <div
            key={pool.id}
            className={cn(
              'bg-card flex flex-col justify-between gap-4 rounded-xl border p-4 shadow-xs transition-shadow hover:shadow-sm',
              !isEnabled && 'opacity-70'
            )}
          >
            <div className='space-y-3.5'>
              <div className='flex items-start justify-between gap-3'>
                <div className='min-w-0 flex-1 space-y-1'>
                  <div className='flex flex-wrap items-center gap-2'>
                    <h3 className='truncate text-sm font-semibold'>
                      {pool.name}
                    </h3>
                    <Badge variant='secondary' className='text-[11px]'>
                      {t(getStrategyLabelKey(pool.strategy))}
                    </Badge>
                    {cooling > 0 && (
                      <Badge
                        variant='outline'
                        className='border-orange-500/30 bg-orange-500/10 text-[11px] text-orange-700 dark:text-orange-300'
                      >
                        {t('{{count}} cooling', { count: cooling })}
                      </Badge>
                    )}
                  </div>
                  {pool.remark && (
                    <p className='text-muted-foreground truncate text-xs'>
                      {pool.remark}
                    </p>
                  )}
                </div>

                <div className='flex shrink-0 items-center gap-1'>
                  <Switch
                    size='sm'
                    checked={isEnabled}
                    disabled={props.togglingId === pool.id}
                    onCheckedChange={(checked) =>
                      props.onToggleStatus(pool, Boolean(checked))
                    }
                  />
                  {cooling > 0 && (
                    <Button
                      type='button'
                      variant='ghost'
                      size='icon-sm'
                      title={t('Reset pool cooldowns')}
                      onClick={() => props.onResetCooldowns(pool)}
                    >
                      <RotateCcw className='size-3.5' />
                    </Button>
                  )}
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    onClick={() => props.onEdit(pool)}
                  >
                    <Pencil className='size-3.5' />
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    className='text-destructive hover:text-destructive'
                    onClick={() => props.onDelete(pool)}
                  >
                    <Trash2 className='size-3.5' />
                  </Button>
                </div>
              </div>

              <div className='space-y-1.5'>
                <div className='flex items-center justify-between text-xs'>
                  <span className='text-muted-foreground'>
                    {t('Healthy Nodes')}
                  </span>
                  <span className='font-mono font-medium'>
                    {healthy} / {total} ({healthPercent}%)
                  </span>
                </div>
                <div className='bg-muted h-1.5 w-full overflow-hidden rounded-full'>
                  <div
                    className={cn(
                      'h-full rounded-full transition-all',
                      healthBarClass
                    )}
                    style={{ width: `${healthPercent}%` }}
                  />
                </div>
              </div>

              <div className='flex flex-wrap gap-1.5 text-[11px]'>
                <Badge
                  variant='outline'
                  className={cn(
                    'gap-1 font-normal',
                    pool.failover_enabled
                      ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                      : 'text-muted-foreground'
                  )}
                >
                  <ShieldCheck className='size-3' />
                  {pool.failover_enabled
                    ? t('Failover On · Max {{count}} retries', {
                        count: pool.max_retries,
                      })
                    : t('Failover Off')}
                </Badge>

                {pool.failover_enabled && pool.failover_status_codes && (
                  <Badge variant='outline' className='font-mono font-normal'>
                    HTTP {pool.failover_status_codes}
                  </Badge>
                )}

                {pool.failover_enabled && (
                  <Badge variant='outline' className='font-normal'>
                    {t('Cooldown {{sec}}s / {{threshold}} fails', {
                      sec: pool.cooldown_seconds,
                      threshold: pool.failure_threshold,
                    })}
                  </Badge>
                )}
              </div>

              <div className='flex flex-wrap gap-1.5'>
                {pool.items.length === 0 ? (
                  <span className='text-muted-foreground text-xs'>
                    {t('No member proxies')}
                  </span>
                ) : (
                  pool.items.map((item) => {
                    const healthCfg =
                      PROXY_HEALTH_CONFIG[item.health_status] ??
                      PROXY_HEALTH_CONFIG.unknown
                    const inactive =
                      !item.enabled ||
                      item.proxy_status !== PROXY_STATUS.ENABLED ||
                      item.is_expired
                    return (
                      <div
                        key={item.proxy_id}
                        className={cn(
                          'bg-muted/45 flex items-center gap-1.5 rounded-md border px-2 py-1 text-xs',
                          inactive && 'opacity-50',
                          item.runtime?.cooling_down &&
                            'border-orange-500/40 bg-orange-500/10'
                        )}
                      >
                        <span
                          className={cn(
                            'size-1.5 shrink-0 rounded-full',
                            item.runtime?.cooling_down
                              ? 'bg-orange-500'
                              : healthCfg.dotClass
                          )}
                        />
                        <span className='max-w-[120px] truncate font-medium'>
                          {item.proxy_name || `#${item.proxy_id}`}
                        </span>
                        {item.country_code && (
                          <span className='text-muted-foreground font-mono text-[10px]'>
                            {item.country_code}
                          </span>
                        )}
                        {item.latency_ms > 0 && (
                          <span className='text-muted-foreground font-mono text-[10px]'>
                            {item.latency_ms}ms
                          </span>
                        )}
                      </div>
                    )
                  })
                )}
              </div>
            </div>

            <div className='flex items-center justify-between border-t pt-3 text-xs'>
              <button
                type='button'
                className='text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 transition-colors'
                onClick={() =>
                  props.onShowChannels({
                    kind: 'pool',
                    id: pool.id,
                    name: pool.name,
                  })
                }
              >
                <Radio className='size-3.5' />
                <span>
                  {t('{{count}} bound channels', { count: pool.channel_count })}
                </span>
              </button>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => props.onEdit(pool)}
              >
                {t('Configure Pool')}
              </Button>
            </div>
          </div>
        )
      })}
    </div>
  )
}
