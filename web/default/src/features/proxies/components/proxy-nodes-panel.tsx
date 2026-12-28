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
import dayjs from 'dayjs'
import {
  Activity,
  Clock,
  Globe,
  Lock,
  Pencil,
  RotateCcw,
  Search,
  ShieldCheck,
  Trash2,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import {
  PROXY_HEALTH_CONFIG,
  PROXY_PROTOCOL_OPTIONS,
  PROXY_STATUS,
  getLatencyColorClass,
  getQualityGradeClass,
} from '../constants'
import type { ProxyNode } from '../types'
import type { BoundChannelsTarget } from './proxy-bound-channels-dialog'

interface ProxyNodesPanelProps {
  proxies: ProxyNode[]
  loading: boolean
  testingId: number | null
  qualityCheckingId: number | null
  togglingId: number | null
  onEdit: (proxy: ProxyNode) => void
  onDelete: (proxy: ProxyNode) => void
  onToggleStatus: (proxy: ProxyNode, enabled: boolean) => void
  onTest: (proxy: ProxyNode) => void
  onQualityCheck: (proxy: ProxyNode) => void
  onOpenQualityDetail: (proxy: ProxyNode) => void
  onResetCooldown: (proxy: ProxyNode) => void
  onShowChannels: (target: BoundChannelsTarget) => void
}

const SKELETON_ROWS = ['p-sk-1', 'p-sk-2', 'p-sk-3', 'p-sk-4']

export function ProxyNodesPanel(props: ProxyNodesPanelProps) {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [protocolFilter, setProtocolFilter] = useState('all')
  const [healthFilter, setHealthFilter] = useState('all')

  const filteredProxies = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return props.proxies.filter((p) => {
      if (protocolFilter !== 'all' && p.protocol !== protocolFilter) {
        return false
      }
      if (healthFilter !== 'all' && p.health_status !== healthFilter) {
        return false
      }
      if (!q) return true
      const haystack = [
        p.name,
        p.host,
        String(p.port),
        p.exit_ip,
        p.country,
        p.country_code,
        p.city,
        p.tags,
        p.remark,
      ]
        .join(' ')
        .toLowerCase()
      return haystack.includes(q)
    })
  }, [props.proxies, keyword, protocolFilter, healthFilter])

  const hasCoolingNodes = useMemo(
    () => props.proxies.some((p) => p.runtime?.cooling_down),
    [props.proxies]
  )
  const [nowUnix, setNowUnix] = useState(() => Math.floor(Date.now() / 1000))

  useEffect(() => {
    if (!hasCoolingNodes) return
    setNowUnix(Math.floor(Date.now() / 1000))
    const timer = window.setInterval(() => {
      setNowUnix(Math.floor(Date.now() / 1000))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [hasCoolingNodes])

  return (
    <div className='space-y-4'>
      <div className='flex flex-wrap items-center gap-2.5'>
        <div className='relative min-w-[220px] flex-1'>
          <Search className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2' />
          <Input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder={t(
              'Search by name, host, exit IP, country code, or tag...'
            )}
            className='pl-8'
          />
        </div>

        <Select
          value={protocolFilter}
          onValueChange={(val) => {
            if (val) setProtocolFilter(val)
          }}
        >
          <SelectTrigger className='w-36'>
            <span className='truncate'>
              {protocolFilter === 'all'
                ? t('All Protocols')
                : protocolFilter.toUpperCase()}
            </span>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('All Protocols')}</SelectItem>
            {PROXY_PROTOCOL_OPTIONS.map((opt) => (
              <SelectItem key={opt.value} value={opt.value}>
                {opt.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Select
          value={healthFilter}
          onValueChange={(val) => {
            if (val) setHealthFilter(val)
          }}
        >
          <SelectTrigger className='w-36'>
            <span className='truncate'>
              {healthFilter === 'all'
                ? t('All Health')
                : t(
                    PROXY_HEALTH_CONFIG[
                      healthFilter as keyof typeof PROXY_HEALTH_CONFIG
                    ]?.labelKey ?? healthFilter
                  )}
            </span>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('All Health')}</SelectItem>
            <SelectItem value='healthy'>{t('Healthy')}</SelectItem>
            <SelectItem value='degraded'>{t('Degraded')}</SelectItem>
            <SelectItem value='unhealthy'>{t('Unhealthy')}</SelectItem>
            <SelectItem value='unknown'>{t('Untested')}</SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div className='bg-card overflow-hidden rounded-xl border shadow-xs'>
        <div className='overflow-x-auto'>
          <Table>
            <TableHeader>
              <TableRow className='bg-muted/35 hover:bg-muted/35'>
                <TableHead className='w-14'>{t('On')}</TableHead>
                <TableHead className='min-w-[220px]'>{t('Proxy Node')}</TableHead>
                <TableHead className='min-w-[175px]'>
                  {t('Exit IP / Region')}
                </TableHead>
                <TableHead className='min-w-[165px]'>
                  {t('Health & Quality')}
                </TableHead>
                <TableHead className='w-24'>{t('Latency')}</TableHead>
                <TableHead className='min-w-[120px]'>{t('Usage')}</TableHead>
                <TableHead className='w-40 text-right'>{t('Actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {props.loading &&
                SKELETON_ROWS.map((key) => (
                  <TableRow key={key}>
                    <TableCell colSpan={7}>
                      <Skeleton className='h-10 w-full' />
                    </TableCell>
                  </TableRow>
                ))}
              {!props.loading && filteredProxies.length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={7}
                    className='text-muted-foreground py-12 text-center text-sm'
                  >
                    {props.proxies.length === 0
                      ? t(
                          'No proxy nodes yet. Add a single node or batch import proxy URLs to get started.'
                        )
                      : t('No proxy nodes match the current filters.')}
                  </TableCell>
                </TableRow>
              )}
              {!props.loading &&
                filteredProxies.map((proxy) => {
                  const healthCfg =
                    PROXY_HEALTH_CONFIG[proxy.health_status] ??
                    PROXY_HEALTH_CONFIG.unknown
                  const isEnabled = proxy.status === PROXY_STATUS.ENABLED
                  const isTesting = props.testingId === proxy.id
                  const isCheckingQuality = props.qualityCheckingId === proxy.id
                  const isUS = proxy.country_code?.toUpperCase() === 'US'
                  const cooldownRemain =
                    proxy.runtime?.cooling_down &&
                    proxy.runtime.cooldown_until > nowUnix
                      ? proxy.runtime.cooldown_until - nowUnix
                      : 0
                  const tagList = proxy.tags
                    ? proxy.tags
                        .split(',')
                        .map((item) => item.trim())
                        .filter(Boolean)
                    : []

                  return (
                    <TableRow
                      key={proxy.id}
                      className={cn(!isEnabled && 'opacity-65')}
                    >
                      <TableCell>
                        <Switch
                          size='sm'
                          checked={isEnabled}
                          disabled={props.togglingId === proxy.id}
                          onCheckedChange={(checked) =>
                            props.onToggleStatus(proxy, Boolean(checked))
                          }
                        />
                      </TableCell>

                      <TableCell>
                        <div className='space-y-1'>
                          <div className='flex flex-wrap items-center gap-1.5'>
                            <span className='font-medium'>{proxy.name}</span>
                            <Badge
                              variant='secondary'
                              className='px-1.5 py-0 font-mono text-[10px] uppercase'
                            >
                              {proxy.protocol}
                            </Badge>
                            {proxy.has_password && (
                              <Tooltip>
                                <TooltipTrigger
                                  render={
                                    <span className='text-muted-foreground inline-flex items-center' />
                                  }
                                >
                                  <Lock className='size-3' />
                                </TooltipTrigger>
                                <TooltipContent>
                                  {t('Authenticated proxy')}
                                </TooltipContent>
                              </Tooltip>
                            )}
                            {proxy.is_expired && (
                              <Badge
                                variant='outline'
                                className='border-rose-500/30 bg-rose-500/10 px-1.5 py-0 text-[10px] text-rose-600 dark:text-rose-400'
                              >
                                {t('Expired')}
                              </Badge>
                            )}
                          </div>

                          <div className='text-muted-foreground font-mono text-xs'>
                            {proxy.host}:{proxy.port}
                            {proxy.weight > 1 ? ` · w:${proxy.weight}` : ''}
                          </div>

                          {(tagList.length > 0 || proxy.expires_at > 0) && (
                            <div className='flex flex-wrap items-center gap-1 pt-0.5'>
                              {tagList.map((tag) => (
                                <Badge
                                  key={tag}
                                  variant='outline'
                                  className='px-1.5 py-0 text-[10px]'
                                >
                                  {tag}
                                </Badge>
                              ))}
                              {proxy.expires_at > 0 && !proxy.is_expired && (
                                <span className='text-muted-foreground inline-flex items-center gap-1 text-[11px]'>
                                  <Clock className='size-3' />
                                  {dayjs.unix(proxy.expires_at).format('MM-DD HH:mm')}
                                </span>
                              )}
                            </div>
                          )}
                        </div>
                      </TableCell>

                      <TableCell>
                        {proxy.exit_ip ? (
                          <div className='space-y-0.5'>
                            <div className='flex items-center gap-1.5'>
                              {proxy.country_code && (
                                <Badge
                                  variant='outline'
                                  className={cn(
                                    'px-1.5 py-0 font-mono text-[10px] font-semibold',
                                    isUS
                                      ? 'border-amber-500/40 bg-amber-500/15 text-amber-700 dark:text-amber-300'
                                      : 'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300'
                                  )}
                                >
                                  {proxy.country_code}
                                </Badge>
                              )}
                              <span className='font-mono text-xs'>
                                {proxy.exit_ip}
                              </span>
                            </div>
                            <div className='text-muted-foreground truncate text-xs'>
                              {[proxy.country, proxy.city]
                                .filter(Boolean)
                                .join(' · ') || '-'}
                            </div>
                          </div>
                        ) : (
                          <span className='text-muted-foreground inline-flex items-center gap-1 text-xs'>
                            <Globe className='size-3.5 opacity-60' />
                            {t('Not probed')}
                          </span>
                        )}
                      </TableCell>

                      <TableCell>
                        <div className='space-y-1'>
                          <div className='flex flex-wrap items-center gap-1.5'>
                            <Badge
                              variant='outline'
                              className={cn(
                                'gap-1.5 text-xs font-medium',
                                healthCfg.badgeClass
                              )}
                            >
                              <span
                                className={cn(
                                  'size-1.5 rounded-full',
                                  healthCfg.dotClass
                                )}
                              />
                              {t(healthCfg.labelKey)}
                            </Badge>

                            {proxy.quality_grade && (
                              <button
                                type='button'
                                onClick={() => props.onOpenQualityDetail(proxy)}
                                className='cursor-pointer'
                              >
                                <Badge
                                  variant='outline'
                                  className={cn(
                                    'px-1.5 py-0 font-mono text-[11px] font-semibold transition-opacity hover:opacity-80',
                                    getQualityGradeClass(proxy.quality_grade)
                                  )}
                                >
                                  {proxy.quality_grade} · {proxy.quality_score}
                                </Badge>
                              </button>
                            )}
                          </div>

                          {cooldownRemain > 0 && (
                            <div className='flex items-center gap-1.5'>
                              <Badge
                                variant='outline'
                                className='border-orange-500/30 bg-orange-500/10 px-1.5 py-0 text-[10px] text-orange-700 dark:text-orange-300'
                              >
                                {t('Cooling {{seconds}}s', {
                                  seconds: cooldownRemain,
                                })}
                              </Badge>
                              <Button
                                type='button'
                                variant='ghost'
                                size='icon-xs'
                                onClick={() => props.onResetCooldown(proxy)}
                                title={t('Reset cooldown')}
                              >
                                <RotateCcw className='size-3' />
                              </Button>
                            </div>
                          )}

                          {proxy.last_error && cooldownRemain === 0 && (
                            <Tooltip>
                              <TooltipTrigger
                                render={
                                  <div className='text-destructive max-w-[180px] truncate text-[11px]' />
                                }
                              >
                                {proxy.last_error}
                              </TooltipTrigger>
                              <TooltipContent className='max-w-xs break-all'>
                                {proxy.last_error}
                              </TooltipContent>
                            </Tooltip>
                          )}
                        </div>
                      </TableCell>

                      <TableCell>
                        <span
                          className={cn(
                            'font-mono text-xs font-medium',
                            getLatencyColorClass(proxy.latency_ms)
                          )}
                        >
                          {proxy.latency_ms > 0 ? `${proxy.latency_ms} ms` : '-'}
                        </span>
                      </TableCell>

                      <TableCell>
                        <div className='flex flex-wrap items-center gap-1.5 text-xs'>
                          <button
                            type='button'
                            className='hover:underline'
                            onClick={() =>
                              props.onShowChannels({
                                kind: 'proxy',
                                id: proxy.id,
                                name: proxy.name,
                              })
                            }
                          >
                            <Badge variant='secondary' className='font-normal'>
                              {t('{{count}} ch', { count: proxy.channel_count })}
                            </Badge>
                          </button>
                          <Badge variant='outline' className='font-normal'>
                            {t('{{count}} pools', { count: proxy.pool_count })}
                          </Badge>
                        </div>
                      </TableCell>

                      <TableCell className='text-right'>
                        <div className='flex items-center justify-end gap-1'>
                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  type='button'
                                  variant='ghost'
                                  size='icon-sm'
                                  disabled={isTesting}
                                  onClick={() => props.onTest(proxy)}
                                />
                              }
                            >
                              <Activity
                                className={cn(
                                  'size-4',
                                  isTesting && 'animate-pulse text-sky-500'
                                )}
                              />
                            </TooltipTrigger>
                            <TooltipContent>
                              {t('Test connectivity & exit IP')}
                            </TooltipContent>
                          </Tooltip>

                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  type='button'
                                  variant='ghost'
                                  size='icon-sm'
                                  disabled={isCheckingQuality}
                                  onClick={() => props.onQualityCheck(proxy)}
                                />
                              }
                            >
                              <ShieldCheck
                                className={cn(
                                  'size-4',
                                  isCheckingQuality &&
                                    'animate-pulse text-emerald-500'
                                )}
                              />
                            </TooltipTrigger>
                            <TooltipContent>
                              {t('Run AI upstream quality check')}
                            </TooltipContent>
                          </Tooltip>

                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  type='button'
                                  variant='ghost'
                                  size='icon-sm'
                                  onClick={() => props.onEdit(proxy)}
                                />
                              }
                            >
                              <Pencil className='size-4' />
                            </TooltipTrigger>
                            <TooltipContent>{t('Edit')}</TooltipContent>
                          </Tooltip>

                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  type='button'
                                  variant='ghost'
                                  size='icon-sm'
                                  className='text-destructive hover:text-destructive'
                                  onClick={() => props.onDelete(proxy)}
                                />
                              }
                            >
                              <Trash2 className='size-4' />
                            </TooltipTrigger>
                            <TooltipContent>{t('Delete')}</TooltipContent>
                          </Tooltip>
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
            </TableBody>
          </Table>
        </div>
      </div>
    </div>
  )
}
