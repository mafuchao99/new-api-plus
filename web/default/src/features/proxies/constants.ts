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
import type {
  ProxyFallbackMode,
  ProxyHealthStatus,
  ProxyPoolStrategy,
  ProxyProtocol,
} from './types'

export const PROXY_STATUS = {
  ENABLED: 1,
  DISABLED: 2,
} as const

export const PROXY_QUERY_KEYS = {
  proxies: ['proxies'] as const,
  pools: ['proxy-pools'] as const,
  options: ['proxy-options'] as const,
} as const

export const PROXY_PROTOCOL_OPTIONS: Array<{
  value: ProxyProtocol
  label: string
}> = [
  { value: 'http', label: 'HTTP' },
  { value: 'https', label: 'HTTPS' },
  { value: 'socks5', label: 'SOCKS5' },
  { value: 'socks5h', label: 'SOCKS5H' },
]

export const PROXY_FALLBACK_OPTIONS: Array<{
  value: ProxyFallbackMode
  labelKey: string
}> = [
  { value: 'none', labelKey: 'No fallback (fail if expired)' },
  { value: 'proxy', labelKey: 'Switch to backup proxy' },
  { value: 'direct', labelKey: 'Fallback to direct connection' },
]

export const PROXY_POOL_STRATEGY_OPTIONS: Array<{
  value: ProxyPoolStrategy
  labelKey: string
  descriptionKey: string
}> = [
  {
    value: 'round_robin',
    labelKey: 'Round Robin',
    descriptionKey: 'Distribute requests evenly across healthy proxies in order',
  },
  {
    value: 'weighted',
    labelKey: 'Weighted',
    descriptionKey: 'Select proxies probabilistically based on member weight',
  },
  {
    value: 'random',
    labelKey: 'Random',
    descriptionKey: 'Pick a random healthy proxy for each request',
  },
  {
    value: 'failover',
    labelKey: 'Priority Failover',
    descriptionKey:
      'Always use the highest-priority proxy and switch only on failure',
  },
  {
    value: 'least_latency',
    labelKey: 'Least Latency',
    descriptionKey: 'Prefer the healthy proxy with the lowest measured latency',
  },
]

export const PRESET_FAILOVER_STATUS_CODES = [
  { code: '403', labelKey: '403 Forbidden / Geo Block' },
  { code: '429', labelKey: '429 Rate Limit' },
  { code: '502', labelKey: '502 Bad Gateway' },
  { code: '503', labelKey: '503 Service Unavailable' },
  { code: '504', labelKey: '504 Gateway Timeout' },
] as const

export const PROXY_HEALTH_CONFIG: Record<
  ProxyHealthStatus,
  { labelKey: string; badgeClass: string; dotClass: string }
> = {
  healthy: {
    labelKey: 'Healthy',
    badgeClass:
      'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
    dotClass: 'bg-emerald-500',
  },
  degraded: {
    labelKey: 'Degraded',
    badgeClass:
      'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300',
    dotClass: 'bg-amber-500',
  },
  unhealthy: {
    labelKey: 'Unhealthy',
    badgeClass:
      'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300',
    dotClass: 'bg-rose-500',
  },
  unknown: {
    labelKey: 'Untested',
    badgeClass: 'border-border bg-muted/60 text-muted-foreground',
    dotClass: 'bg-muted-foreground/50',
  },
}

export function getQualityGradeClass(grade: string): string {
  switch (grade.toUpperCase()) {
    case 'A':
      return 'border-emerald-500/30 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
    case 'B':
      return 'border-sky-500/30 bg-sky-500/15 text-sky-700 dark:text-sky-300'
    case 'C':
      return 'border-amber-500/30 bg-amber-500/15 text-amber-700 dark:text-amber-300'
    case 'D':
    case 'F':
      return 'border-rose-500/30 bg-rose-500/15 text-rose-700 dark:text-rose-300'
    default:
      return 'border-border bg-muted/50 text-muted-foreground'
  }
}

export function getLatencyColorClass(latencyMs: number): string {
  if (latencyMs <= 0) return 'text-muted-foreground'
  if (latencyMs < 350) return 'text-emerald-600 dark:text-emerald-400'
  if (latencyMs < 900) return 'text-amber-600 dark:text-amber-400'
  return 'text-rose-600 dark:text-rose-400'
}

export function getStrategyLabelKey(strategy: ProxyPoolStrategy): string {
  const found = PROXY_POOL_STRATEGY_OPTIONS.find((o) => o.value === strategy)
  return found ? found.labelKey : strategy
}
