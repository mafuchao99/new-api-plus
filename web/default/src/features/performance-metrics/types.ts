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
export type LatencyPercentiles = {
  p30_ms: number
  p50_ms: number
  p90_ms: number
  p95_ms: number
  p99_ms: number
  mean_ms?: number
  p30_overflow?: boolean
  p50_overflow?: boolean
  p90_overflow?: boolean
  p95_overflow?: boolean
  p99_overflow?: boolean
}

export type LatencyHistogramBucket = {
  label: string
  max_ms: number
  share_pct: number
  cum_pct: number
}

export type PerformanceSeriesPoint = {
  ts: number
  avg_ttft_ms: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
  ttft_percentiles?: LatencyPercentiles
  latency_percentiles?: LatencyPercentiles
}

export type PerformanceGroup = {
  group: string
  avg_ttft_ms: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
  series: PerformanceSeriesPoint[]
}

export type PerformanceMetricsData = {
  success: boolean
  message?: string
  data: {
    model_name: string
    series_schema?: string
    groups: PerformanceGroup[]
  }
}

export type PerfModelSummary = {
  model_name: string
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
  recent_success_rates?: number[]
  request_count?: number
}

export type PerfSummaryAllData = {
  success: boolean
  message?: string
  data: {
    models: PerfModelSummary[]
  }
}

export type RoutePerfModelSummary = {
  route_line_id: string
  route_line_name: string
  model_name: string
  has_data: boolean
  success_rate: number
  avg_ttft_ms: number
  avg_latency_ms: number
  avg_tps: number
  recent_success_rates: number[]
  ttft_percentiles?: LatencyPercentiles
  latency_percentiles?: LatencyPercentiles
}

export type RoutePerfSummary = {
  route_line_id: string
  route_line_name: string
  is_default?: boolean
  has_data: boolean
  success_rate: number
  avg_ttft_ms: number
  avg_latency_ms: number
  avg_tps: number
  recent_success_rates: number[]
  series: PerformanceSeriesPoint[]
  models: RoutePerfModelSummary[]
  ttft_percentiles?: LatencyPercentiles
  latency_percentiles?: LatencyPercentiles
}

export type RoutePerfOverviewSummary = {
  has_data: boolean
  success_rate: number
  avg_ttft_ms: number
  avg_latency_ms: number
  avg_tps: number
  series: PerformanceSeriesPoint[]
  ttft_percentiles?: LatencyPercentiles
  latency_percentiles?: LatencyPercentiles
}

export type RoutePerfSummaryData = {
  success: boolean
  message?: string
  data: {
    summary: RoutePerfOverviewSummary
    routes: RoutePerfSummary[]
  }
}

export type RouteModelPerfLine = {
  route_line_id: string
  route_line_name: string
  is_default?: boolean
  has_data: boolean
  avg_ttft_ms: number
  avg_latency_ms: number
  success_rate: number
  avg_tps: number
  series: PerformanceSeriesPoint[]
  ttft_percentiles?: LatencyPercentiles
  latency_percentiles?: LatencyPercentiles
  ttft_histogram?: LatencyHistogramBucket[]
  latency_histogram?: LatencyHistogramBucket[]
}

export type ModelRoutePerfData = {
  success: boolean
  message?: string
  data: {
    model_name: string
    series_schema?: string
    routes: RouteModelPerfLine[]
  }
}
