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
import {
  AlertCircle,
  ChevronDown,
  ChevronRight,
  Download,
  History,
  Info,
  Loader2,
  RefreshCw,
  RotateCcw,
  Search,
} from 'lucide-react'
import { type ReactNode, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { GroupBadge } from '@/components/group-badge'
import { StatusBadge, type StatusBadgeProps } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { formatQuota, formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import { USER_ROLE } from '../constants'
import {
  downloadQuotaHistoryCsv,
  EMPTY_QUOTA_ADJUSTMENT_RESULT,
  fetchQuotaAdjustments,
  formatExactQuota,
  formatSignedQuota,
  rangePresetToStartTimestamp,
} from './api'
import type {
  QuotaAdjustmentAction,
  QuotaAdjustmentRecord,
  QuotaAdjustmentUserContext,
  QuotaHistoryFilterState,
  QuotaHistoryRangePreset,
  QuotaHistoryScope,
} from './types'

interface UserQuotaHistoryDrawerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  scope: QuotaHistoryScope
  user?: QuotaAdjustmentUserContext | null
  initialUsername?: string
}

const RANGE_OPTIONS: readonly {
  value: QuotaHistoryRangePreset
  labelKey: string
}[] = [
  { value: 'all', labelKey: 'All' },
  { value: '7d', labelKey: '7 Days' },
  { value: '30d', labelKey: '30 Days' },
  { value: '90d', labelKey: '90 Days' },
]

const ACTION_META: Record<
  QuotaAdjustmentAction,
  { labelKey: string; variant: StatusBadgeProps['variant'] }
> = {
  'user.quota_add': { labelKey: 'Quota Added', variant: 'success' },
  'user.quota_subtract': { labelKey: 'Quota Subtracted', variant: 'danger' },
  'user.quota_override': { labelKey: 'Quota Overridden', variant: 'warning' },
}

function getRoleLabelKey(role: number): string {
  if (role >= USER_ROLE.ROOT) return 'Root'
  if (role >= USER_ROLE.ADMIN) return 'Admin'
  return 'User'
}

function createInitialFilters(initialUsername?: string): QuotaHistoryFilterState {
  return {
    action: 'all',
    range: 'all',
    operator: 'all',
    username: initialUsername?.trim() ?? '',
  }
}

function SummaryCard(props: {
  label: string
  value: string
  subtext: string
  valueClassName?: string
}) {
  return (
    <div className='border-border/70 bg-card flex flex-col gap-1 rounded-lg border px-3 py-2.5'>
      <span className='text-muted-foreground text-xs'>{props.label}</span>
      <span
        className={cn(
          'font-mono text-base font-semibold tracking-tight tabular-nums',
          props.valueClassName
        )}
      >
        {props.value}
      </span>
      <span className='text-muted-foreground truncate text-[11px]'>
        {props.subtext}
      </span>
    </div>
  )
}

function QuotaRecordItem(props: {
  record: QuotaAdjustmentRecord
  isAdminScope: boolean
  showUser: boolean
  expanded: boolean
  onToggle: () => void
}) {
  const { t } = useTranslation()
  const record = props.record
  const meta = ACTION_META[record.action]

  let amountClass = 'text-foreground'
  if (record.delta_quota > 0) {
    amountClass = 'text-emerald-600 dark:text-emerald-400'
  } else if (record.delta_quota < 0) {
    amountClass = 'text-rose-600 dark:text-rose-400'
  }

  return (
    <div className='border-border/70 bg-card overflow-hidden rounded-lg border'>
      <button
        type='button'
        onClick={props.onToggle}
        aria-expanded={props.expanded}
        className='hover:bg-muted/50 flex w-full items-center gap-3 px-3.5 py-2.5 text-left transition-colors'
      >
        <span className='text-muted-foreground shrink-0'>
          {props.expanded ? (
            <ChevronDown className='size-4' aria-hidden='true' />
          ) : (
            <ChevronRight className='size-4' aria-hidden='true' />
          )}
        </span>

        <div className='min-w-0 flex-1 space-y-1'>
          <div className='flex flex-wrap items-center gap-2'>
            <StatusBadge
              label={t(meta.labelKey)}
              variant={meta.variant}
              size='sm'
              copyable={false}
            />
            {props.showUser && (
              <span className='text-foreground text-xs font-medium'>
                {record.username}{' '}
                <span className='text-muted-foreground font-mono font-normal'>
                  #{record.user_id}
                </span>
              </span>
            )}
            <span className='text-muted-foreground font-mono text-xs tabular-nums'>
              {formatTimestampToDate(record.created_at)}
            </span>
          </div>
          {props.isAdminScope && (record.admin_username || record.ip) && (
            <div className='text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs'>
              {record.admin_username && (
                <span>
                  {t('Operator')}:{' '}
                  <span className='text-foreground font-medium'>
                    {record.admin_username}
                  </span>
                </span>
              )}
              {record.admin_username && record.ip && (
                <span aria-hidden='true'>·</span>
              )}
              {record.ip && <span className='font-mono'>{record.ip}</span>}
            </div>
          )}
        </div>

        <div className='shrink-0 text-right'>
          <div
            className={cn(
              'font-mono text-sm font-semibold tabular-nums',
              amountClass
            )}
          >
            {formatSignedQuota(record.delta_quota)}
          </div>
          {record.action === 'user.quota_override' &&
            record.from_quota !== undefined &&
            record.to_quota !== undefined && (
              <div className='text-muted-foreground font-mono text-[11px] tabular-nums'>
                {formatExactQuota(record.from_quota)} →{' '}
                {formatExactQuota(record.to_quota)}
              </div>
            )}
        </div>
      </button>

      {props.expanded && (
        <div className='border-border/60 bg-muted/35 grid grid-cols-1 gap-2.5 border-t px-4 py-3 text-xs sm:grid-cols-3'>
          <div>
            <div className='text-muted-foreground'>{t('Log ID')}</div>
            <div className='mt-0.5 font-mono'>#{record.id}</div>
          </div>
          <div>
            <div className='text-muted-foreground'>{t('Audit Action')}</div>
            <div className='mt-0.5 font-mono'>{record.action}</div>
          </div>
          {props.isAdminScope && (
            <div>
              <div className='text-muted-foreground'>{t('Operator Role')}</div>
              <div className='mt-0.5'>
                {record.admin_role
                  ? t(getRoleLabelKey(record.admin_role))
                  : '-'}
                {record.auth_method ? ` · ${record.auth_method}` : ''}
              </div>
            </div>
          )}
          <div className='sm:col-span-3'>
            <div className='text-muted-foreground'>{t('Raw Log Content')}</div>
            <div className='mt-0.5 font-mono break-all'>
              {record.raw_content || '-'}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

export function UserQuotaHistoryDrawer(props: UserQuotaHistoryDrawerProps) {
  const { t } = useTranslation()
  const isAdminScope = props.scope === 'admin'
  const user = props.user ?? null
  const showUserSearch = isAdminScope && !user

  const contextKey = `${props.scope}:${user?.id ?? 'all'}:${props.initialUsername ?? ''}:${props.open}`
  const [lastContextKey, setLastContextKey] = useState(contextKey)
  const [filters, setFilters] = useState<QuotaHistoryFilterState>(() =>
    createInitialFilters(props.initialUsername)
  )
  const [usernameDraft, setUsernameDraft] = useState(
    props.initialUsername?.trim() ?? ''
  )
  const [expandedId, setExpandedId] = useState<number | null>(null)

  if (contextKey !== lastContextKey) {
    setLastContextKey(contextKey)
    if (props.open) {
      const next = createInitialFilters(props.initialUsername)
      setFilters(next)
      setUsernameDraft(next.username)
      setExpandedId(null)
    }
  }

  const queryParams = useMemo(
    () => ({
      userId: isAdminScope ? user?.id : undefined,
      username: showUserSearch ? filters.username : undefined,
      startTimestamp: rangePresetToStartTimestamp(filters.range),
      action: filters.action === 'all' ? undefined : filters.action,
      adminUsername:
        isAdminScope && filters.operator !== 'all'
          ? filters.operator
          : undefined,
    }),
    [
      filters.action,
      filters.operator,
      filters.range,
      filters.username,
      isAdminScope,
      showUserSearch,
      user?.id,
    ]
  )

  const recordsQuery = useQuery({
    queryKey: ['user-quota-history', props.scope, queryParams],
    queryFn: ({ signal }) =>
      fetchQuotaAdjustments(props.scope, queryParams, signal),
    enabled: props.open && (!isAdminScope || Boolean(user) || showUserSearch),
    placeholderData: (previous) => previous,
  })

  const data = recordsQuery.data ?? EMPTY_QUOTA_ADJUSTMENT_RESULT
  const records = data.items
  const summary = data.summary
  const operators = useMemo(() => data.operators ?? [], [data.operators])

  const hasActiveFilters =
    filters.action !== 'all' ||
    filters.range !== 'all' ||
    (isAdminScope && filters.operator !== 'all') ||
    (showUserSearch && filters.username !== '')

  const actionSelectItems = useMemo(
    () => [
      { value: 'all', label: t('All Operations') },
      { value: 'user.quota_add', label: t('Quota Added') },
      { value: 'user.quota_subtract', label: t('Quota Subtracted') },
      { value: 'user.quota_override', label: t('Quota Overridden') },
    ],
    [t]
  )

  const operatorSelectItems = useMemo(
    () => [
      { value: 'all', label: t('All Operators') },
      ...operators.map((name) => ({ value: name, label: name })),
    ],
    [operators, t]
  )

  const applyUsernameSearch = () => {
    setFilters((prev) => ({
      ...prev,
      username: usernameDraft.trim(),
    }))
  }

  const handleReset = () => {
    setFilters(createInitialFilters(''))
    setUsernameDraft('')
    setExpandedId(null)
  }

  const handleExport = () => {
    if (records.length === 0) return
    const headers = [
      t('Log ID'),
      t('Time'),
      t('Username'),
      t('Operation'),
      t('Change Amount'),
      t('Before Quota'),
      t('After Quota'),
      ...(isAdminScope ? [t('Operator'), t('IP')] : []),
      t('Raw Log Content'),
    ]
    downloadQuotaHistoryCsv(records, {
      filenameSubject: user?.username || filters.username || props.scope,
      includeAdminColumns: isAdminScope,
      headers,
      actionLabels: {
        'user.quota_add': t('Quota Added'),
        'user.quota_subtract': t('Quota Subtracted'),
        'user.quota_override': t('Quota Overridden'),
      },
    })
  }

  let netClassName = 'text-primary'
  if (summary.net_quota < 0) {
    netClassName = 'text-rose-600 dark:text-rose-400'
  }

  const netSubtext =
    summary.override_count > 0
      ? t('Includes {{count}} override delta ({{delta}})', {
          count: summary.override_count,
          delta: formatSignedQuota(summary.override_net_quota),
        })
      : t('Added minus subtracted')

  const opsSubtext = isAdminScope
    ? t('{{count}} operators', { count: summary.operator_count ?? 0 })
    : t('Management quota records')

  let recordsContent: ReactNode
  if (recordsQuery.isLoading) {
    recordsContent = (
      <div className='flex items-center justify-center py-12'>
        <Loader2 className='text-muted-foreground size-5 animate-spin' />
      </div>
    )
  } else if (recordsQuery.isError) {
    recordsContent = (
      <div className='border-destructive/30 bg-destructive/5 flex flex-col items-center gap-3 rounded-lg border px-4 py-8 text-center text-sm'>
        <AlertCircle
          className='text-destructive size-5'
          aria-hidden='true'
        />
        <p className='text-destructive'>
          {recordsQuery.error instanceof Error
            ? recordsQuery.error.message
            : t('Failed to load quota history')}
        </p>
        <Button
          variant='outline'
          size='sm'
          onClick={() => void recordsQuery.refetch()}
        >
          {t('Retry')}
        </Button>
      </div>
    )
  } else if (records.length === 0) {
    recordsContent = (
      <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed py-12 text-center text-sm'>
        {t('No quota adjustment records match the current filters.')}
      </div>
    )
  } else {
    recordsContent = (
      <div className='space-y-2'>
        {records.map((record) => (
          <QuotaRecordItem
            key={record.id}
            record={record}
            isAdminScope={isAdminScope}
            showUser={showUserSearch}
            expanded={expandedId === record.id}
            onToggle={() =>
              setExpandedId((prev) => (prev === record.id ? null : record.id))
            }
          />
        ))}
      </div>
    )
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent className={sideDrawerContentClassName('sm:max-w-2xl')}>
        <SheetHeader className={sideDrawerHeaderClassName()}>
          <div className='flex flex-wrap items-center justify-between gap-2 pr-8'>
            <SheetTitle className='flex items-center gap-2 text-base'>
              <History className='size-4' aria-hidden='true' />
              {t('Quota History')}
            </SheetTitle>
            <Button
              variant='ghost'
              size='icon-sm'
              onClick={() => void recordsQuery.refetch()}
              disabled={recordsQuery.isFetching}
              aria-label={t('Refresh')}
            >
              <RefreshCw
                className={cn(
                  'size-3.5',
                  recordsQuery.isFetching && 'animate-spin'
                )}
                aria-hidden='true'
              />
            </Button>
          </div>
          <SheetDescription>
            {t(
              'Review admin quota additions, deductions, and overrides recorded in management logs.'
            )}
          </SheetDescription>

          {user && (
            <div className='bg-muted/40 border-border/60 mt-2 flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs'>
              <div className='flex flex-wrap items-center gap-2'>
                <span className='text-foreground font-semibold'>
                  {user.username}
                </span>
                <span className='text-muted-foreground font-mono'>
                  #{user.id}
                </span>
                {user.group && <GroupBadge group={user.group} />}
              </div>
              <div className='text-muted-foreground flex flex-wrap items-center gap-3 font-mono tabular-nums'>
                <span>
                  {t('Remaining:')}{' '}
                  <strong className='text-foreground font-medium'>
                    {formatQuota(user.quota)}
                  </strong>
                </span>
                <span>
                  {t('Used:')}{' '}
                  <strong className='text-foreground font-medium'>
                    {formatQuota(user.used_quota)}
                  </strong>
                </span>
              </div>
            </div>
          )}
        </SheetHeader>

        <div className='flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto overscroll-contain px-4 py-4 sm:px-6'>
          {/* Summary cards */}
          <div className='grid grid-cols-2 gap-2.5 sm:grid-cols-4'>
            <SummaryCard
              label={t('Total Added')}
              value={
                summary.total_added_quota > 0
                  ? formatSignedQuota(summary.total_added_quota)
                  : formatExactQuota(0)
              }
              subtext={t('{{count}} additions', { count: summary.add_count })}
              valueClassName='text-emerald-600 dark:text-emerald-400'
            />
            <SummaryCard
              label={t('Total Subtracted')}
              value={
                summary.total_subtracted_quota > 0
                  ? `-${formatExactQuota(summary.total_subtracted_quota)}`
                  : formatExactQuota(0)
              }
              subtext={t('{{count}} deductions', {
                count: summary.subtract_count,
              })}
              valueClassName='text-rose-600 dark:text-rose-400'
            />
            <SummaryCard
              label={t('Net Adjustment')}
              value={formatSignedQuota(summary.net_quota)}
              subtext={netSubtext}
              valueClassName={netClassName}
            />
            <SummaryCard
              label={t('Total Operations')}
              value={String(summary.total_count)}
              subtext={opsSubtext}
            />
          </div>

          {/* Filters */}
          <div className='flex flex-wrap items-center gap-2'>
            {showUserSearch && (
              <div className='flex items-center gap-1'>
                <Input
                  value={usernameDraft}
                  onChange={(event) => setUsernameDraft(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') applyUsernameSearch()
                  }}
                  placeholder={t('Username')}
                  className='h-8 w-[140px] text-xs'
                />
                <Button
                  type='button'
                  variant='outline'
                  size='icon-sm'
                  onClick={applyUsernameSearch}
                  aria-label={t('Search')}
                >
                  <Search className='size-3.5' aria-hidden='true' />
                </Button>
              </div>
            )}

            <Select
              items={actionSelectItems}
              value={filters.action}
              onValueChange={(value) => {
                setFilters((prev) => ({
                  ...prev,
                  action: (value ?? 'all') as QuotaHistoryFilterState['action'],
                }))
              }}
            >
              <SelectTrigger size='sm' className='w-[140px]'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {actionSelectItems.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>

            {isAdminScope && (
              <Select
                items={operatorSelectItems}
                value={filters.operator}
                onValueChange={(value) => {
                  setFilters((prev) => ({
                    ...prev,
                    operator: value ?? 'all',
                  }))
                }}
              >
                <SelectTrigger size='sm' className='w-[140px]'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {operatorSelectItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            )}

            <div className='border-border inline-flex overflow-hidden rounded-md border'>
              {RANGE_OPTIONS.map((option) => (
                <button
                  key={option.value}
                  type='button'
                  onClick={() =>
                    setFilters((prev) => ({ ...prev, range: option.value }))
                  }
                  className={cn(
                    'border-border h-8 border-r px-2.5 text-xs transition-colors last:border-r-0',
                    filters.range === option.value
                      ? 'bg-primary text-primary-foreground font-medium'
                      : 'bg-background text-muted-foreground hover:bg-muted hover:text-foreground'
                  )}
                >
                  {t(option.labelKey)}
                </button>
              ))}
            </div>

            {hasActiveFilters && (
              <Button
                variant='ghost'
                size='sm'
                onClick={handleReset}
                className='h-8 px-2 text-xs'
              >
                <RotateCcw className='size-3.5' aria-hidden='true' />
                {t('Reset')}
              </Button>
            )}
          </div>

          {/* Records list */}
          {recordsContent}

          {/* Contextual note */}
          <div className='bg-muted/35 border-border/60 text-muted-foreground flex items-start gap-2 rounded-lg border px-3 py-2 text-xs leading-relaxed'>
            <Info className='mt-0.5 size-3.5 shrink-0' aria-hidden='true' />
            <span>
              {t(
                'Non-quota management logs such as user profile updates are automatically excluded.'
              )}
            </span>
          </div>
        </div>

        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            variant='outline'
            size='sm'
            disabled={records.length === 0}
            onClick={handleExport}
          >
            <Download className='size-4' aria-hidden='true' />
            {t('Export CSV')}
          </Button>
          <SheetClose render={<Button variant='default' size='sm' />}>
            {t('Close')}
          </SheetClose>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
