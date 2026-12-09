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
import { api } from '@/lib/api'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatTimestampToDate } from '@/lib/format'

import type {
  QuotaAdjustmentAction,
  QuotaAdjustmentQueryParams,
  QuotaAdjustmentRecord,
  QuotaAdjustmentResult,
  QuotaHistoryRangePreset,
  QuotaHistoryScope,
} from './types'

const SECONDS_PER_DAY = 86_400

interface ApiEnvelope<T> {
  success: boolean
  message?: string
  data?: T
}

export const EMPTY_QUOTA_ADJUSTMENT_RESULT: QuotaAdjustmentResult = {
  items: [],
  summary: {
    total_added_quota: 0,
    add_count: 0,
    total_subtracted_quota: 0,
    subtract_count: 0,
    override_net_quota: 0,
    override_count: 0,
    net_quota: 0,
    total_count: 0,
    operator_count: 0,
  },
  operators: [],
}

export function rangePresetToStartTimestamp(
  range: QuotaHistoryRangePreset,
  nowSeconds = Math.floor(Date.now() / 1000)
): number | undefined {
  if (range === '7d') return nowSeconds - 7 * SECONDS_PER_DAY
  if (range === '30d') return nowSeconds - 30 * SECONDS_PER_DAY
  if (range === '90d') return nowSeconds - 90 * SECONDS_PER_DAY
  return undefined
}

export async function fetchQuotaAdjustments(
  scope: QuotaHistoryScope,
  params: QuotaAdjustmentQueryParams,
  signal?: AbortSignal
): Promise<QuotaAdjustmentResult> {
  const endpoint =
    scope === 'admin'
      ? '/api/log/quota-adjustments'
      : '/api/log/self/quota-adjustments'

  const queryParams: Record<string, string | number> = {}
  if (scope === 'admin') {
    if (params.userId && params.userId > 0) {
      queryParams.user_id = params.userId
    } else if (params.username && params.username.trim() !== '') {
      queryParams.username = params.username.trim()
    }
    if (params.adminUsername && params.adminUsername.trim() !== '') {
      queryParams.admin_username = params.adminUsername.trim()
    }
  }
  if (params.startTimestamp && params.startTimestamp > 0) {
    queryParams.start_timestamp = params.startTimestamp
  }
  if (params.endTimestamp && params.endTimestamp > 0) {
    queryParams.end_timestamp = params.endTimestamp
  }
  if (params.action) {
    queryParams.action = params.action
  }

  const response = await api.get<ApiEnvelope<QuotaAdjustmentResult>>(endpoint, {
    params: queryParams,
    signal,
  })
  const payload = response.data
  if (!payload?.success) {
    throw new Error(payload?.message || 'Failed to load quota history')
  }
  return payload.data ?? EMPTY_QUOTA_ADJUSTMENT_RESULT
}

export function formatExactQuota(quota: number): string {
  return formatQuotaWithCurrency(quota, {
    digitsLarge: 2,
    digitsSmall: 4,
    abbreviate: false,
  })
}

export function formatSignedQuota(deltaQuota: number): string {
  if (deltaQuota === 0) return formatExactQuota(0)
  const prefix = deltaQuota > 0 ? '+' : '-'
  return `${prefix}${formatExactQuota(Math.abs(deltaQuota))}`
}

function escapeCsvCell(value: string): string {
  if (/[",\r\n]/.test(value)) {
    return `"${value.replaceAll('"', '""')}"`
  }
  return value
}

export function downloadQuotaHistoryCsv(
  records: readonly QuotaAdjustmentRecord[],
  options: {
    filenameSubject: string
    includeAdminColumns: boolean
    headers: readonly string[]
    actionLabels: Record<QuotaAdjustmentAction, string>
  }
): void {
  const rows = [
    options.headers.map(escapeCsvCell).join(','),
    ...records.map((record) => {
      const cells = [
        String(record.id),
        formatTimestampToDate(record.created_at),
        record.username,
        options.actionLabels[record.action],
        formatSignedQuota(record.delta_quota),
        record.from_quota !== undefined
          ? formatExactQuota(record.from_quota)
          : '',
        record.to_quota !== undefined ? formatExactQuota(record.to_quota) : '',
      ]
      if (options.includeAdminColumns) {
        cells.push(record.admin_username ?? '', record.ip ?? '')
      }
      cells.push(record.raw_content)
      return cells.map(escapeCsvCell).join(',')
    }),
  ]

  const blob = new Blob([`\uFEFF${rows.join('\n')}`], {
    type: 'text/csv;charset=utf-8;',
  })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  const datePart = new Date().toISOString().slice(0, 10)
  anchor.href = url
  const safeSubject = options.filenameSubject
    .trim()
    .replaceAll(/[\\/:*?"<>|\s]+/g, '_')
  anchor.download = `quota-history-${safeSubject || 'records'}-${datePart}.csv`
  anchor.click()
  URL.revokeObjectURL(url)
}
