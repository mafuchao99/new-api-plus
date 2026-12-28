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
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ExternalLink, Globe, Layers, Link2, Radio } from 'lucide-react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'
import { getProxyOptions } from '@/features/proxies/api'
import {
  PROXY_QUERY_KEYS,
  PROXY_STATUS,
  getStrategyLabelKey,
} from '@/features/proxies/constants'
import { cn } from '@/lib/utils'

import type { ChannelFormValues } from '../../lib'

interface ChannelProxySelectorProps {
  form: UseFormReturn<ChannelFormValues>
  enabled: boolean
}

const MODE_OPTIONS = [
  { value: 'direct' as const, labelKey: 'Direct', icon: Radio },
  { value: 'custom' as const, labelKey: 'Custom URL', icon: Link2 },
  { value: 'proxy' as const, labelKey: 'Proxy Node', icon: Globe },
  { value: 'pool' as const, labelKey: 'Proxy Pool', icon: Layers },
]

export function ChannelProxySelector(props: ChannelProxySelectorProps) {
  const { t } = useTranslation()
  const proxyMode = props.form.watch('proxy_mode') ?? 'direct'
  const selectedProxyId = props.form.watch('proxy_id') ?? 0
  const selectedPoolId = props.form.watch('proxy_pool_id') ?? 0

  const optionsQuery = useQuery({
    queryKey: PROXY_QUERY_KEYS.options,
    queryFn: ({ signal }) => getProxyOptions(signal),
    enabled: props.enabled,
    staleTime: 30 * 1000,
  })

  const proxies = optionsQuery.data?.proxies ?? []
  const pools = optionsQuery.data?.pools ?? []

  const selectedProxy = proxies.find((p) => p.id === selectedProxyId)
  const selectedPool = pools.find((p) => p.id === selectedPoolId)

  return (
    <div className='bg-muted/25 space-y-3 rounded-lg border p-3.5'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div>
          <div className='text-sm font-medium'>{t('Network Proxy')}</div>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Route upstream requests directly, through a custom URL, a managed proxy node, or a failover proxy pool.'
            )}
          </p>
        </div>
        <Link
          to='/proxies'
          className='text-primary inline-flex items-center gap-1 text-xs hover:underline'
        >
          {t('Manage Proxies')}
          <ExternalLink className='size-3' />
        </Link>
      </div>

      <div className='grid grid-cols-2 gap-1.5 sm:grid-cols-4'>
        {MODE_OPTIONS.map((opt) => {
          const Icon = opt.icon
          const active = proxyMode === opt.value
          return (
            <button
              key={opt.value}
              type='button'
              onClick={() => {
                props.form.setValue('proxy_mode', opt.value, {
                  shouldDirty: true,
                })
                props.form.clearErrors(['proxy', 'proxy_id', 'proxy_pool_id'])
              }}
              className={cn(
                'flex items-center justify-center gap-1.5 rounded-lg border px-2.5 py-2 text-xs font-medium transition-colors',
                active
                  ? 'border-primary bg-primary/10 text-primary'
                  : 'border-border bg-background text-muted-foreground hover:bg-muted'
              )}
            >
              <Icon className='size-3.5 shrink-0' />
              <span className='truncate'>{t(opt.labelKey)}</span>
            </button>
          )
        })}
      </div>

      {proxyMode === 'custom' && (
        <FormField
          control={props.form.control}
          name='proxy'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Proxy Address')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('socks5://user:pass@host:port')}
                  className='font-mono text-xs'
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t('Supports http, https, socks5, and socks5h protocols')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {proxyMode === 'proxy' && (
        <FormField
          control={props.form.control}
          name='proxy_id'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Select Proxy Node')}</FormLabel>
              <FormControl>
                <Select
                  value={field.value && field.value > 0 ? String(field.value) : undefined}
                  onValueChange={(val) => {
                    if (val) field.onChange(Number(val))
                  }}
                >
                  <SelectTrigger className='w-full'>
                    <span className='truncate'>
                      {selectedProxy
                        ? `${selectedProxy.name}${selectedProxy.country_code ? ` [${selectedProxy.country_code}]` : ''}${selectedProxy.latency_ms > 0 ? ` · ${selectedProxy.latency_ms}ms` : ''}`
                        : t('Choose a proxy node...')}
                    </span>
                  </SelectTrigger>
                  <SelectContent>
                    {proxies.length === 0 ? (
                      <div className='text-muted-foreground px-2.5 py-3 text-center text-xs'>
                        {t('No proxy nodes configured yet')}
                      </div>
                    ) : (
                      proxies.map((p) => (
                        <SelectItem key={p.id} value={String(p.id)}>
                          <div className='flex items-center gap-2'>
                            <span>{p.name}</span>
                            {p.country_code && (
                              <Badge
                                variant='secondary'
                                className='px-1 py-0 font-mono text-[10px]'
                              >
                                {p.country_code}
                              </Badge>
                            )}
                            {p.latency_ms > 0 && (
                              <span className='text-muted-foreground font-mono text-[11px]'>
                                {p.latency_ms}ms
                              </span>
                            )}
                            {p.status !== PROXY_STATUS.ENABLED && (
                              <span className='text-destructive text-[10px]'>
                                ({t('Disabled')})
                              </span>
                            )}
                          </div>
                        </SelectItem>
                      ))
                    )}
                  </SelectContent>
                </Select>
              </FormControl>
              {selectedProxy &&
                (selectedProxy.status !== PROXY_STATUS.ENABLED ||
                  selectedProxy.is_expired) && (
                  <p className='text-xs text-amber-600 dark:text-amber-400'>
                    {t(
                      'Warning: selected proxy node is currently disabled or expired.'
                    )}
                  </p>
                )}
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {proxyMode === 'pool' && (
        <FormField
          control={props.form.control}
          name='proxy_pool_id'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Select Proxy Pool')}</FormLabel>
              <FormControl>
                <Select
                  value={field.value && field.value > 0 ? String(field.value) : undefined}
                  onValueChange={(val) => {
                    if (val) field.onChange(Number(val))
                  }}
                >
                  <SelectTrigger className='w-full'>
                    <span className='truncate'>
                      {selectedPool
                        ? `${selectedPool.name} · ${t(getStrategyLabelKey(selectedPool.strategy))} (${selectedPool.summary.healthy_count}/${selectedPool.summary.total_count})`
                        : t('Choose a proxy pool...')}
                    </span>
                  </SelectTrigger>
                  <SelectContent>
                    {pools.length === 0 ? (
                      <div className='text-muted-foreground px-2.5 py-3 text-center text-xs'>
                        {t('No proxy pools configured yet')}
                      </div>
                    ) : (
                      pools.map((pool) => (
                        <SelectItem key={pool.id} value={String(pool.id)}>
                          <div className='flex items-center gap-2'>
                            <span>{pool.name}</span>
                            <Badge
                              variant='secondary'
                              className='px-1.5 py-0 text-[10px]'
                            >
                              {t(getStrategyLabelKey(pool.strategy))}
                            </Badge>
                            <span className='text-muted-foreground font-mono text-[11px]'>
                              {pool.summary.healthy_count}/
                              {pool.summary.total_count}
                            </span>
                            {pool.status !== PROXY_STATUS.ENABLED && (
                              <span className='text-destructive text-[10px]'>
                                ({t('Disabled')})
                              </span>
                            )}
                          </div>
                        </SelectItem>
                      ))
                    )}
                  </SelectContent>
                </Select>
              </FormControl>
              {selectedPool &&
                (selectedPool.status !== PROXY_STATUS.ENABLED ||
                  selectedPool.summary.usable_count === 0) && (
                  <p className='text-xs text-amber-600 dark:text-amber-400'>
                    {t(
                      'Warning: selected proxy pool is disabled or has no usable nodes.'
                    )}
                  </p>
                )}
              <FormMessage />
            </FormItem>
          )}
        />
      )}
    </div>
  )
}
