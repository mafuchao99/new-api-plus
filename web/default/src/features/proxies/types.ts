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
export type ProxyProtocol = 'http' | 'https' | 'socks5' | 'socks5h'

export type ProxyHealthStatus = 'unknown' | 'healthy' | 'degraded' | 'unhealthy'

export type ProxyFallbackMode = 'none' | 'proxy' | 'direct'

export type ProxyPoolStrategy =
  | 'round_robin'
  | 'weighted'
  | 'random'
  | 'failover'
  | 'least_latency'

export type ChannelProxyMode = 'direct' | 'custom' | 'proxy' | 'pool'

export interface ApiResponse<T = unknown> {
  success: boolean
  message: string
  data?: T
}

export interface ProxyRuntimeStatus {
  cooling_down: boolean
  cooldown_until: number
  consecutive_failures: number
  last_failure_at: number
  last_failure_reason: string
  total_failures: number
  total_successes: number
}

export interface ProxyQualityItem {
  target: string
  status: 'pass' | 'warn' | 'challenge' | 'fail'
  http_status: number
  latency_ms: number
  cf_ray?: string
  message: string
}

export interface ProxyBoundChannelSummary {
  id: number
  name: string
  type: number
  status: number
}

export interface ProxyNode {
  id: number
  name: string
  protocol: ProxyProtocol
  host: string
  port: number
  username: string
  has_password: boolean
  masked_url: string
  status: number
  weight: number
  tags: string
  remark: string
  expires_at: number
  is_expired: boolean
  fallback_mode: ProxyFallbackMode
  backup_proxy_id: number
  exit_ip: string
  country: string
  country_code: string
  region: string
  city: string
  latency_ms: number
  health_status: ProxyHealthStatus
  quality_score: number
  quality_grade: string
  quality_summary: string
  quality_detail_list: ProxyQualityItem[]
  last_checked_at: number
  last_error: string
  created_time: number
  updated_time: number
  channel_count: number
  pool_count: number
  runtime: ProxyRuntimeStatus
}

export interface ProxyPoolRuntimeSummary {
  total_count: number
  enabled_count: number
  usable_count: number
  healthy_count: number
  cooling_count: number
  disabled_count: number
  expired_count: number
}

export interface ProxyPoolItemView {
  id: number
  pool_id: number
  proxy_id: number
  weight: number
  priority: number
  enabled: boolean
  proxy_name: string
  protocol: ProxyProtocol
  host: string
  port: number
  proxy_status: number
  is_expired: boolean
  country_code: string
  country: string
  exit_ip: string
  latency_ms: number
  health_status: ProxyHealthStatus
  quality_grade: string
  runtime: ProxyRuntimeStatus
}

export interface ProxyPool {
  id: number
  name: string
  strategy: ProxyPoolStrategy
  status: number
  failover_enabled: boolean
  retry_on_network_error: boolean
  failover_status_codes: string
  max_retries: number
  failure_threshold: number
  cooldown_seconds: number
  remark: string
  created_time: number
  updated_time: number
  items: ProxyPoolItemView[]
  summary: ProxyPoolRuntimeSummary
  channel_count: number
}

export interface ProxyOptionItem {
  id: number
  name: string
  protocol: ProxyProtocol
  host: string
  port: number
  status: number
  is_expired: boolean
  country_code: string
  country: string
  exit_ip: string
  latency_ms: number
  health_status: ProxyHealthStatus
  quality_grade: string
  tags: string
  runtime: ProxyRuntimeStatus
}

export interface ProxyPoolOptionItem {
  id: number
  name: string
  strategy: ProxyPoolStrategy
  status: number
  failover_enabled: boolean
  failover_status_codes: string
  summary: ProxyPoolRuntimeSummary
}

export interface ProxyOptionsResponse {
  proxies: ProxyOptionItem[]
  pools: ProxyPoolOptionItem[]
}

export interface ProxyUpsertInput {
  name: string
  protocol: ProxyProtocol
  host: string
  port: number
  username: string
  password?: string
  clear_password?: boolean
  keep_password?: boolean
  status?: number
  weight: number
  tags: string
  remark: string
  expires_at: number
  fallback_mode: ProxyFallbackMode
  backup_proxy_id: number
}

export interface ProxyBatchImportInput {
  raw_text: string
  tags: string
  weight: number
  remark: string
}

export interface ProxyBatchImportResult {
  created: number
  skipped: number
  invalid: number
  errors?: string[]
}

export interface ProxyPoolItemInput {
  proxy_id: number
  weight: number
  priority: number
  enabled: boolean
}

export interface ProxyPoolUpsertInput {
  name: string
  strategy: ProxyPoolStrategy
  status?: number
  failover_enabled: boolean
  retry_on_network_error: boolean
  failover_status_codes: string
  max_retries: number
  failure_threshold: number
  cooldown_seconds: number
  remark: string
  items: ProxyPoolItemInput[]
}

export interface ProxyTestResult {
  proxy_id: number
  success: boolean
  message: string
  latency_ms: number
  exit_ip: string
  country: string
  country_code: string
  region: string
  city: string
  health_status: ProxyHealthStatus
  checked_at: number
}

export interface ProxyQualityResult {
  proxy_id: number
  success: boolean
  exit_ip: string
  country: string
  country_code: string
  region: string
  city: string
  base_latency_ms: number
  score: number
  grade: string
  health_status: ProxyHealthStatus
  summary: string
  passed_count: number
  warn_count: number
  failed_count: number
  challenge_count: number
  checked_at: number
  items: ProxyQualityItem[]
}

export interface ProxyBatchProbeSummary {
  total: number
  succeeded: number
  failed: number
  results: ProxyTestResult[]
}
