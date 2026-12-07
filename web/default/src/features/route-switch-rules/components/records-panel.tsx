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
  ArrowRight,
  ChevronLeft,
  ChevronRight,
  Info,
  KeyRound,
  Loader2,
  RotateCcw,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import {
  DEFAULT_RECORDS_PAGE_SIZE,
  RECORD_STATUS_FILTER_OPTIONS,
  RECORD_STATUS_LABEL_KEYS,
  getReasonCodeLabelKey,
  getRequestTypeShortLabelKey,
} from '../constants'
import { formatUnixSeconds, getRemainingMinutes } from '../lib/rule-form'
import type {
  RouteSwitchRecord,
  RouteSwitchRecordFilter,
  RouteSwitchRecordStatus,
} from '../types'

const SKELETON_ROWS = ['row-1', 'row-2', 'row-3']

type RecordsPanelProps = {
  items: RouteSwitchRecord[]
  total: number
  page: number
  pageSize: number
  statusFilter: RouteSwitchRecordFilter
  isLoading: boolean
  isFetching: boolean
  isError: boolean
  restoringRecordId: number | null
  onStatusFilterChange: (nextFilter: RouteSwitchRecordFilter) => void
  onPageChange: (nextPage: number) => void
  onRetry: () => void
  onRestore: (record: RouteSwitchRecord) => void
}

function getStatusBadgeClassName(status: RouteSwitchRecordStatus): string {
  if (status === 'active') {
    return 'border-success/30 bg-success/10 text-success'
  }
  if (status === 'observed') {
    return 'border-warning/30 bg-warning/10 text-warning'
  }
  return 'border-border bg-muted text-muted-foreground'
}

export function RecordsPanel(props: RecordsPanelProps) {
  const { t } = useTranslation()
  const pageSize = props.pageSize || DEFAULT_RECORDS_PAGE_SIZE
  const totalPages = Math.max(1, Math.ceil(props.total / pageSize))

  return (
    <div className='flex flex-col gap-3'>
      <div className='flex flex-wrap items-center justify-between gap-2.5'>
        <div
          role='group'
          aria-label={t('Filter switch records by status')}
          className='flex flex-wrap items-center gap-1.5'
        >
          {RECORD_STATUS_FILTER_OPTIONS.map((option) => (
            <Button
              key={option.value}
              type='button'
              size='xs'
              variant={
                props.statusFilter === option.value ? 'default' : 'outline'
              }
              className='rounded-full'
              onClick={() => props.onStatusFilterChange(option.value)}
            >
              {t(option.labelKey)}
            </Button>
          ))}
        </div>
        <span className='text-muted-foreground text-xs'>
          {t(
            'Click "Restore original route" to immediately revert an active override to the original manual configuration.'
          )}
        </span>
      </div>

      {props.isError && (
        <div
          role='alert'
          className='border-destructive/30 bg-destructive/5 text-destructive flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4 text-sm'
        >
          <span>{t('Failed to load switch records.')}</span>
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={props.onRetry}
          >
            {t('Retry')}
          </Button>
        </div>
      )}

      {props.isLoading && !props.isError && (
        <div className='flex flex-col gap-2.5'>
          {SKELETON_ROWS.map((key) => (
            <div
              key={key}
              className='bg-card flex flex-col gap-2.5 rounded-xl border p-3.5'
            >
              <div className='flex items-center justify-between gap-3'>
                <Skeleton className='h-4 w-56' />
                <Skeleton className='h-5 w-24 rounded-full' />
              </div>
              <Skeleton className='h-9 w-full rounded-md' />
              <div className='flex items-center justify-between gap-3'>
                <Skeleton className='h-3.5 w-64' />
                <Skeleton className='h-7 w-28' />
              </div>
            </div>
          ))}
        </div>
      )}

      {!props.isLoading && !props.isError && props.items.length === 0 && (
        <div className='text-muted-foreground rounded-xl border border-dashed px-4 py-10 text-center text-sm'>
          {t('No switch records match the current filter.')}
        </div>
      )}

      {!props.isLoading && !props.isError && props.items.length > 0 && (
        <div
          className={cn(
            'flex flex-col gap-2.5 transition-opacity',
            props.isFetching && 'opacity-70'
          )}
        >
          {props.items.map((record) => {
            const createdFormatted = formatUnixSeconds(record.created_at)
            const expiresFormatted = formatUnixSeconds(record.expires_at)
            const restoredFormatted = formatUnixSeconds(record.restored_at)
            const remainingMin =
              record.status === 'active'
                ? getRemainingMinutes(record.expires_at)
                : null
            const reasonKey = getReasonCodeLabelKey(record.reason)
            const reasonText = reasonKey ? t(reasonKey) : record.reason
            const isRestoringThis = props.restoringRecordId === record.id
            const requestTypeLabel = t(
              getRequestTypeShortLabelKey(record.request_type)
            )

            let statusTimingText = ''
            if (record.status === 'active') {
              if (record.expires_at === 0) {
                statusTimingText = t('No automatic restore')
              } else if (remainingMin !== null && remainingMin > 0) {
                statusTimingText = t(
                  'New requests use target line · Auto-restores in ~{{minutes}} min ({{time}})',
                  {
                    minutes: remainingMin,
                    time: expiresFormatted ?? '',
                  }
                )
              } else if (expiresFormatted) {
                statusTimingText = t(
                  'Auto-restore pending (scheduled {{time}})',
                  { time: expiresFormatted }
                )
              } else {
                statusTimingText = t('Active override on target route slot')
              }
            } else if (record.status === 'observed') {
              statusTimingText = t(
                'Observed match recorded; token kept its original route'
              )
            } else if (record.status === 'auto_restored') {
              statusTimingText = restoredFormatted
                ? t('Auto-restored at {{time}}', { time: restoredFormatted })
                : t('Automatically restored to original manual route')
            } else if (record.status === 'manual_restored') {
              statusTimingText = restoredFormatted
                ? t('Manually restored at {{time}}', {
                    time: restoredFormatted,
                  })
                : t('Manually restored by administrator')
            } else {
              statusTimingText = t('Switch skipped; token route unchanged')
            }

            return (
              <article
                key={record.id}
                className={cn(
                  'bg-card flex flex-col gap-2.5 rounded-xl border p-3.5',
                  record.status === 'active' && 'border-success/40'
                )}
              >
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <div className='flex min-w-0 flex-wrap items-center gap-2'>
                    <span className='text-muted-foreground text-xs tabular-nums'>
                      {createdFormatted ?? '—'}
                    </span>
                    <span className='bg-muted text-foreground inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-medium'>
                      <KeyRound
                        className='text-muted-foreground size-3 shrink-0'
                        aria-hidden='true'
                      />
                      <span className='truncate'>
                        {record.token_name || `#${record.token_id}`}
                      </span>
                      <span className='text-muted-foreground font-mono text-[11px]'>
                        #{record.token_id}
                      </span>
                    </span>
                    {record.rule_name && (
                      <Badge variant='outline' className='max-w-56 truncate'>
                        {record.rule_name}
                      </Badge>
                    )}
                  </div>

                  <Badge
                    variant='outline'
                    className={getStatusBadgeClassName(record.status)}
                  >
                    {t(RECORD_STATUS_LABEL_KEYS[record.status])}
                  </Badge>
                  {record.status === 'active' && record.lock_on_switch && (
                    <Badge variant='outline'>{t('Route locked')}</Badge>
                  )}
                </div>

                <div className='bg-muted/50 flex flex-wrap items-center gap-2 rounded-lg px-3 py-2 text-xs'>
                  <span className='bg-background text-foreground rounded border px-1.5 py-0.5 text-[11px] font-semibold'>
                    {record.slot_name || '—'}
                  </span>
                  <span className='text-foreground'>
                    {record.from_line_name || t('Default route')}{' '}
                    <span className='text-muted-foreground'>
                      ({t('original')})
                    </span>
                  </span>
                  <ArrowRight
                    className='text-muted-foreground size-3.5 shrink-0'
                    aria-hidden='true'
                  />
                  <span className='text-foreground font-semibold'>
                    {record.to_line_name || '—'}
                  </span>
                  {(record.status === 'observed' ||
                    record.status === 'skipped') && (
                    <span className='text-muted-foreground'>
                      ({t('target not applied')})
                    </span>
                  )}
                </div>

                {reasonText && (
                  <div className='text-muted-foreground flex items-center gap-1.5 text-xs'>
                    <Info className='size-3.5 shrink-0' aria-hidden='true' />
                    <span>
                      {t('Reason')}: {reasonText}
                    </span>
                  </div>
                )}

                <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 text-xs'>
                  <div className='flex flex-wrap items-center gap-x-4 gap-y-1 tabular-nums'>
                    <span>
                      {t('Source')}: {record.channel_name || '—'}
                    </span>
                    <span>
                      {t('Count')}:{' '}
                      <strong className='text-foreground font-semibold'>
                        {record.observed_count} / {record.threshold}
                      </strong>{' '}
                      ({record.window_seconds}s · {requestTypeLabel})
                    </span>
                  </div>

                  <div className='flex flex-wrap items-center gap-2.5'>
                    <span className='tabular-nums'>{statusTimingText}</span>
                    {record.status === 'active' && (
                      <Button
                        type='button'
                        variant='outline'
                        size='xs'
                        disabled={props.restoringRecordId !== null}
                        onClick={() => props.onRestore(record)}
                      >
                        {isRestoringThis ? (
                          <Loader2
                            className='size-3 animate-spin'
                            aria-hidden='true'
                          />
                        ) : (
                          <RotateCcw className='size-3' aria-hidden='true' />
                        )}
                        {t('Restore original route')}
                      </Button>
                    )}
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      )}

      {/* Server-side Pagination */}
      {!props.isError && props.total > 0 && (
        <div className='flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-xs'>
          <span className='text-muted-foreground tabular-nums'>
            {t('Total {{total}} records · Page {{page}} of {{totalPages}}', {
              total: props.total,
              page: props.page,
              totalPages,
            })}
          </span>
          <div className='flex items-center gap-1.5'>
            <Button
              type='button'
              variant='outline'
              size='xs'
              disabled={props.page <= 1 || props.isFetching}
              onClick={() => props.onPageChange(props.page - 1)}
            >
              <ChevronLeft className='size-3.5' aria-hidden='true' />
              {t('Previous')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='xs'
              disabled={props.page >= totalPages || props.isFetching}
              onClick={() => props.onPageChange(props.page + 1)}
            >
              {t('Next')}
              <ChevronRight className='size-3.5' aria-hidden='true' />
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}
