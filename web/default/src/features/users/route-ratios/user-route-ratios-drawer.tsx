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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertCircle,
  ArrowRight,
  Globe,
  Info,
  Loader2,
  RotateCcw,
  Route,
  Search,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  sideDrawerContentClassName,
  sideDrawerFooterClassName,
  sideDrawerHeaderClassName,
} from '@/components/drawer-layout'
import { GroupBadge } from '@/components/group-badge'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import {
  fetchRouteLines,
  fetchRouteSlots,
  getApiErrorMessage,
} from '@/features/system-settings/billing/route-lines/api'
import type {
  RouteLine,
  RouteSlot,
} from '@/features/system-settings/billing/route-lines/types'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { useUsers } from '../components/users-provider'
import type { User } from '../types'
import { getUserRouteRatios, updateUserRouteRatios } from './api'
import {
  computeEffectiveLineRatio,
  createEmptyUserRouteRatioConfig,
  formatRatioNumber,
  RATIO_PRESETS,
  type UserRouteRatioConfig,
} from './types'

type UserRouteRatiosDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: User | null
}

type OverrideFilter = 'all' | 'overridden' | 'inherited'

type DraftState = {
  globalEnabled: boolean
  globalRatioInput: string
  overrideInputs: Record<number, string>
  remark: string
}

function parseNonNegativeRatio(raw: string): number | null {
  const trimmed = raw.trim()
  if (trimmed === '') return null
  const num = Number(trimmed)
  if (!Number.isFinite(num) || num < 0) return null
  return num
}

function isValidRatioInput(raw: string): boolean {
  const trimmed = raw.trim()
  if (trimmed === '') return true
  const num = Number(trimmed)
  return Number.isFinite(num) && num >= 0
}

function configToDraft(config: UserRouteRatioConfig): DraftState {
  const overrideInputs: Record<number, string> = {}
  for (const [lineIdStr, ratio] of Object.entries(config.lineOverrides)) {
    overrideInputs[Number(lineIdStr)] = formatRatioNumber(ratio)
  }
  return {
    globalEnabled: config.globalRatio !== null,
    globalRatioInput:
      config.globalRatio !== null ? formatRatioNumber(config.globalRatio) : '1',
    overrideInputs,
    remark: config.remark,
  }
}

function draftToConfig(draft: DraftState): UserRouteRatioConfig {
  const globalRatio = draft.globalEnabled
    ? parseNonNegativeRatio(draft.globalRatioInput)
    : null
  const lineOverrides: Record<number, number> = {}
  for (const [lineIdStr, raw] of Object.entries(draft.overrideInputs)) {
    const parsed = parseNonNegativeRatio(raw)
    if (parsed !== null) {
      lineOverrides[Number(lineIdStr)] = parsed
    }
  }
  return {
    globalRatio,
    lineOverrides,
    remark: draft.remark.trim(),
  }
}

function serializeConfig(config: UserRouteRatioConfig): string {
  const sortedOverrides = Object.entries(config.lineOverrides)
    .map(([id, val]) => [Number(id), val] as const)
    .sort(([a], [b]) => a - b)
  return JSON.stringify({
    globalRatio: config.globalRatio,
    lineOverrides: sortedOverrides,
    remark: config.remark,
  })
}

function RouteLineRatioRow(props: {
  line: RouteLine
  draftConfig: UserRouteRatioConfig
  rawValue: string
  onChangeValue: (value: string) => void
  onResetLine: () => void
}) {
  const { t } = useTranslation()
  const invalid = !isValidRatioInput(props.rawValue)
  const hasOverride = props.rawValue.trim() !== ''
  const effective = computeEffectiveLineRatio(
    props.line.defaultRatio ?? 1,
    props.draftConfig,
    props.line.id
  )

  let sourceBadgeLabel = t('System default')
  let sourceBadgeClassName = 'text-muted-foreground'
  if (effective.source === 'line') {
    sourceBadgeLabel = t('Line override')
    sourceBadgeClassName =
      'border-primary/35 bg-primary/10 text-primary font-medium'
  } else if (effective.source === 'global') {
    sourceBadgeLabel = t('Follows global')
    sourceBadgeClassName =
      'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300'
  }

  let effectiveClassName = 'text-foreground'
  if (effective.deltaPercent < 0) {
    effectiveClassName = 'text-emerald-600 dark:text-emerald-400'
  } else if (effective.deltaPercent > 0) {
    effectiveClassName = 'text-amber-600 dark:text-amber-400'
  }

  const inputPlaceholder =
    props.draftConfig.globalRatio !== null
      ? formatRatioNumber(props.draftConfig.globalRatio)
      : '1'

  return (
    <div
      className={cn(
        'border-border/60 flex flex-col gap-2.5 border-b px-3.5 py-3 transition-colors last:border-b-0 sm:flex-row sm:items-center sm:justify-between',
        hasOverride && 'bg-primary/[0.03]',
        !props.line.enabled && 'opacity-65'
      )}
    >
      {/* Left: Line identity + source */}
      <div className='min-w-0 flex-1'>
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='truncate text-sm font-medium'>
            {props.line.name}
          </span>
          <Badge
            variant='outline'
            className={cn('h-5 px-1.5 text-[11px]', sourceBadgeClassName)}
          >
            {sourceBadgeLabel}
          </Badge>
          {!props.line.enabled && (
            <Badge variant='secondary' className='h-5 px-1.5 text-[11px]'>
              {t('Disabled')}
            </Badge>
          )}
        </div>
        <div className='text-muted-foreground mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs'>
          <span className='font-mono'>{props.line.code}</span>
          <span aria-hidden='true'>·</span>
          <span className='inline-flex items-center gap-1 font-mono tabular-nums'>
            <span>
              {t('Base')} {formatRatioNumber(effective.baseRatio)}x
            </span>
            <ArrowRight className='size-3 opacity-60' aria-hidden='true' />
            <strong className={cn('font-semibold', effectiveClassName)}>
              {formatRatioNumber(effective.effectiveRatio)}x
            </strong>
            {effective.deltaPercent !== 0 && (
              <span className={cn('text-[11px]', effectiveClassName)}>
                ({effective.deltaPercent > 0 ? '+' : ''}
                {effective.deltaPercent}%)
              </span>
            )}
          </span>
        </div>
      </div>

      {/* Right: Inline ratio input + reset */}
      <div className='flex shrink-0 items-center justify-end gap-1.5'>
        <div className='relative w-28'>
          <Input
            type='number'
            inputMode='decimal'
            step='0.05'
            min='0'
            value={props.rawValue}
            placeholder={inputPlaceholder}
            onChange={(event) => props.onChangeValue(event.target.value)}
            aria-label={t('Custom ratio for {{line}}', {
              line: props.line.name,
            })}
            className={cn(
              'h-8 pr-6 text-right font-mono text-xs tabular-nums',
              hasOverride && !invalid && 'border-primary/50 bg-background',
              invalid && 'border-destructive focus-visible:ring-destructive/40'
            )}
          />
          <span
            className='text-muted-foreground pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 font-mono text-xs'
            aria-hidden='true'
          >
            x
          </span>
        </div>

        <Button
          type='button'
          variant='ghost'
          size='icon-sm'
          className={cn(
            'size-8 transition-opacity',
            hasOverride
              ? 'text-muted-foreground hover:text-foreground opacity-100'
              : 'pointer-events-none opacity-0'
          )}
          onClick={props.onResetLine}
          disabled={!hasOverride}
          aria-label={t('Clear line override')}
          title={t('Clear line override')}
        >
          <RotateCcw className='size-3.5' />
        </Button>
      </div>
    </div>
  )
}

export function UserRouteRatiosDrawer(props: UserRouteRatiosDrawerProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { triggerRefresh } = useUsers()
  const userId = props.user?.id ?? null
  const enabled = props.open && userId !== null

  const userRatioQuery = useQuery({
    queryKey: ['user-route-ratios', userId],
    queryFn: ({ signal }) => getUserRouteRatios(userId as number, signal),
    enabled,
    staleTime: 0,
  })

  const routeLinesQuery = useQuery({
    queryKey: ['route-lines'],
    queryFn: ({ signal }) => fetchRouteLines(signal),
    enabled,
  })

  const routeSlotsQuery = useQuery({
    queryKey: ['route-slots'],
    queryFn: ({ signal }) => fetchRouteSlots(signal),
    enabled,
  })

  const savedConfig = useMemo(
    () => userRatioQuery.data ?? createEmptyUserRouteRatioConfig(),
    [userRatioQuery.data]
  )

  const [draft, setDraft] = useState<DraftState>(() =>
    configToDraft(createEmptyUserRouteRatioConfig())
  )
  const [hasLocalEdits, setHasLocalEdits] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [filter, setFilter] = useState<OverrideFilter>('all')

  // Reset UI state whenever the drawer opens or target user changes
  useEffect(() => {
    if (!props.open || userId === null) return
    setHasLocalEdits(false)
    setSearchQuery('')
    setFilter('all')
    setDraft(configToDraft(createEmptyUserRouteRatioConfig()))
  }, [props.open, userId])

  // Hydrate draft from server data as long as user hasn't started editing
  useEffect(() => {
    if (!props.open || userId === null) return
    if (!userRatioQuery.data || hasLocalEdits) return
    setDraft(configToDraft(userRatioQuery.data))
  }, [hasLocalEdits, props.open, userId, userRatioQuery.data])

  const saveMutation = useMutation({
    mutationFn: (config: UserRouteRatioConfig) =>
      updateUserRouteRatios(userId as number, config),
    onSuccess: (updated) => {
      if (userId !== null) {
        queryClient.setQueryData(['user-route-ratios', userId], updated)
      }
      queryClient.invalidateQueries({ queryKey: ['users'] })
      queryClient.invalidateQueries({ queryKey: ['route-pricing'] })
      triggerRefresh()
      toast.success(t('User route ratios saved'))
      props.onOpenChange(false)
    },
    onError: (error) => {
      toast.error(
        getApiErrorMessage(error, t('Failed to save user route ratios'))
      )
    },
  })

  const routeLines = useMemo(
    () => routeLinesQuery.data ?? [],
    [routeLinesQuery.data]
  )
  const routeSlots = useMemo(
    () =>
      [...(routeSlotsQuery.data ?? [])].sort(
        (a, b) => a.sort - b.sort || a.id - b.id
      ),
    [routeSlotsQuery.data]
  )

  const draftConfig = useMemo(() => draftToConfig(draft), [draft])
  const isDirty = useMemo(
    () => serializeConfig(draftConfig) !== serializeConfig(savedConfig),
    [draftConfig, savedConfig]
  )

  const hasInvalidGlobal =
    draft.globalEnabled &&
    (draft.globalRatioInput.trim() === '' ||
      !isValidRatioInput(draft.globalRatioInput))

  const hasInvalidLine = useMemo(
    () =>
      Object.values(draft.overrideInputs).some(
        (value) => !isValidRatioInput(value)
      ),
    [draft.overrideInputs]
  )

  const validLineIds = useMemo(
    () => new Set(routeLines.map((line) => line.id)),
    [routeLines]
  )

  const overrideCount = useMemo(
    () =>
      Object.keys(draftConfig.lineOverrides).filter((id) =>
        validLineIds.has(Number(id))
      ).length,
    [draftConfig.lineOverrides, validLineIds]
  )
  const totalLinesCount = routeLines.length
  const inheritedCount = Math.max(0, totalLinesCount - overrideCount)

  const slotById = useMemo(() => {
    const map = new Map<number, RouteSlot>()
    for (const slot of routeSlots) {
      map.set(slot.id, slot)
    }
    return map
  }, [routeSlots])

  const filteredLines = useMemo(() => {
    const terms = searchQuery.trim().toLowerCase().split(/\s+/).filter(Boolean)
    return routeLines.filter((line) => {
      const hasOverride = (draft.overrideInputs[line.id] ?? '').trim() !== ''
      if (filter === 'overridden' && !hasOverride) return false
      if (filter === 'inherited' && hasOverride) return false

      if (terms.length === 0) return true
      const slot = line.slotId ? slotById.get(line.slotId) : undefined
      const haystack = [
        line.name,
        line.code,
        line.description,
        slot?.name ?? '',
        slot?.code ?? '',
      ]
        .join(' ')
        .toLowerCase()
      return terms.every((term) => haystack.includes(term))
    })
  }, [draft.overrideInputs, filter, routeLines, searchQuery, slotById])

  const groupedLines = useMemo(() => {
    const bySlot = new Map<number, RouteLine[]>()
    const unassigned: RouteLine[] = []

    for (const line of filteredLines) {
      if (line.slotId == null) {
        unassigned.push(line)
        continue
      }
      const list = bySlot.get(line.slotId) ?? []
      list.push(line)
      bySlot.set(line.slotId, list)
    }

    const groups: {
      slot: RouteSlot | null
      lines: RouteLine[]
    }[] = []
    for (const slot of routeSlots) {
      const lines = bySlot.get(slot.id)
      if (lines && lines.length > 0) {
        groups.push({ slot, lines })
      }
    }
    if (unassigned.length > 0) {
      groups.push({ slot: null, lines: unassigned })
    }
    return groups
  }, [filteredLines, routeSlots])

  const handleToggleGlobal = (checked: boolean) => {
    setHasLocalEdits(true)
    setDraft((prev) => ({
      ...prev,
      globalEnabled: checked,
      globalRatioInput:
        checked && prev.globalRatioInput.trim() === ''
          ? '0.8'
          : prev.globalRatioInput,
    }))
  }

  const handleLineOverrideChange = (lineId: number, value: string) => {
    setHasLocalEdits(true)
    setDraft((prev) => {
      const nextOverrides = { ...prev.overrideInputs }
      if (value === '') {
        delete nextOverrides[lineId]
      } else {
        nextOverrides[lineId] = value
      }
      return { ...prev, overrideInputs: nextOverrides }
    })
  }

  const handleClearAllOverrides = () => {
    setHasLocalEdits(true)
    setDraft((prev) => ({ ...prev, overrideInputs: {} }))
  }

  const handleResetAllToSystemDefault = () => {
    setHasLocalEdits(true)
    setDraft({
      globalEnabled: false,
      globalRatioInput: '1',
      overrideInputs: {},
      remark: '',
    })
  }

  const handleSave = () => {
    if (!props.user || saveMutation.isPending) return
    if (hasInvalidGlobal || hasInvalidLine) {
      toast.error(t('Ratio must be greater than or equal to 0'))
      return
    }
    // Only send overrides for route lines that still exist
    const cleanedOverrides: Record<number, number> = {}
    for (const [idStr, ratio] of Object.entries(draftConfig.lineOverrides)) {
      const lineId = Number(idStr)
      if (validLineIds.has(lineId)) {
        cleanedOverrides[lineId] = ratio
      }
    }
    saveMutation.mutate({
      ...draftConfig,
      lineOverrides: cleanedOverrides,
    })
  }

  const filterOptions: {
    value: OverrideFilter
    label: string
    count: number
  }[] = [
    { value: 'all', label: t('All'), count: totalLinesCount },
    { value: 'overridden', label: t('Custom'), count: overrideCount },
    { value: 'inherited', label: t('Inherited'), count: inheritedCount },
  ]

  const hasAnyCustomConfig =
    draft.globalEnabled || Object.keys(draft.overrideInputs).length > 0

  const isInitialLoading =
    userRatioQuery.isLoading ||
    routeLinesQuery.isLoading ||
    routeSlotsQuery.isLoading
  const loadError =
    userRatioQuery.error || routeLinesQuery.error || routeSlotsQuery.error

  const handleRetry = () => {
    userRatioQuery.refetch()
    routeLinesQuery.refetch()
    routeSlotsQuery.refetch()
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-xl lg:max-w-2xl')}
      >
        {props.user && (
          <>
            <SheetHeader className={sideDrawerHeaderClassName('pr-12')}>
              <div className='flex flex-wrap items-center gap-2'>
                <SheetTitle className='text-base font-semibold'>
                  {t('User route ratios')}
                </SheetTitle>
              </div>
              <SheetDescription className='mt-1 flex flex-wrap items-center gap-2 text-xs'>
                <span className='text-foreground font-medium'>
                  {props.user.display_name || props.user.username}
                </span>
                <span className='font-mono'>@{props.user.username}</span>
                <span aria-hidden='true'>·</span>
                <GroupBadge group={props.user.group} />
              </SheetDescription>

              {/* Precedence & billing rule hint */}
              <div className='bg-muted/50 border-border/70 text-muted-foreground mt-3 space-y-1 rounded-lg border px-3 py-2 text-[11px]'>
                <div className='flex flex-wrap items-center gap-1.5'>
                  <Info className='size-3.5 shrink-0' aria-hidden='true' />
                  <span>{t('Priority')}:</span>
                  <span className='text-primary font-medium'>
                    {t('Per-line override')}
                  </span>
                  <span>&gt;</span>
                  <span className='text-foreground font-medium'>
                    {t('All-routes ratio')}
                  </span>
                  <span>&gt;</span>
                  <span>{t('Route default ratio')}</span>
                </div>
                <p className='pl-5 leading-relaxed'>
                  {t(
                    'Applied as a discount multiplier across ratio, per-request, and expression billing modes (e.g. 1.2x route × 0.8x = 0.96x).'
                  )}
                </p>
              </div>
            </SheetHeader>

            <div className='flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-4 sm:px-6'>
              {isInitialLoading && (
                <div className='text-muted-foreground flex flex-1 flex-col items-center justify-center gap-2 py-16 text-xs'>
                  <Loader2 className='size-5 animate-spin' />
                  <span>{t('Loading...')}</span>
                </div>
              )}

              {!isInitialLoading && loadError && (
                <div className='border-border/70 flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed px-4 py-12 text-center'>
                  <AlertCircle className='text-destructive size-6' />
                  <p className='text-muted-foreground max-w-sm text-xs'>
                    {getApiErrorMessage(
                      loadError,
                      t('Failed to load user route ratios')
                    )}
                  </p>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={handleRetry}
                  >
                    {t('Retry')}
                  </Button>
                </div>
              )}

              {!isInitialLoading && !loadError && (
                <>
                  {/* Layer 1: All-routes global fallback */}
                  <div
                    className={cn(
                      'bg-card rounded-xl border p-4 transition-colors',
                      draft.globalEnabled
                        ? 'border-sky-500/40 bg-sky-500/[0.02]'
                        : 'border-border/80'
                    )}
                  >
                    <div className='flex items-start justify-between gap-3'>
                      <div className='flex items-start gap-2.5'>
                        <span
                          className={cn(
                            'mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg',
                            draft.globalEnabled
                              ? 'bg-sky-500/15 text-sky-600 dark:text-sky-400'
                              : 'bg-muted text-muted-foreground'
                          )}
                          aria-hidden='true'
                        >
                          <Globe className='size-4' />
                        </span>
                        <div>
                          <div className='flex items-center gap-2'>
                            <h4 className='text-sm font-semibold'>
                              {t('All-routes ratio')}
                            </h4>
                            {draft.globalEnabled &&
                              draftConfig.globalRatio !== null && (
                                <Badge
                                  variant='secondary'
                                  className='h-5 bg-sky-500/12 px-1.5 font-mono text-[11px] text-sky-700 dark:text-sky-300'
                                >
                                  {formatRatioNumber(draftConfig.globalRatio)}x
                                </Badge>
                              )}
                          </div>
                          <p className='text-muted-foreground mt-0.5 text-xs'>
                            {t(
                              'Applies to every route line for this user unless overridden on a specific line below.'
                            )}
                          </p>
                        </div>
                      </div>
                      <Switch
                        checked={draft.globalEnabled}
                        onCheckedChange={handleToggleGlobal}
                        aria-label={t('All-routes ratio')}
                      />
                    </div>

                    {draft.globalEnabled && (
                      <div className='border-border/60 mt-3.5 flex flex-col gap-3 border-t pt-3.5'>
                        <div className='flex flex-wrap items-center gap-2'>
                          <div className='relative w-32'>
                            <Input
                              type='number'
                              inputMode='decimal'
                              step='0.05'
                              min='0'
                              value={draft.globalRatioInput}
                              onChange={(event) => {
                                setHasLocalEdits(true)
                                setDraft((prev) => ({
                                  ...prev,
                                  globalRatioInput: event.target.value,
                                }))
                              }}
                              aria-label={t('All-routes ratio value')}
                              className={cn(
                                'h-8 pr-6 text-right font-mono text-sm font-medium tabular-nums',
                                hasInvalidGlobal &&
                                  'border-destructive focus-visible:ring-destructive/40'
                              )}
                            />
                            <span
                              className='text-muted-foreground pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 font-mono text-xs'
                              aria-hidden='true'
                            >
                              x
                            </span>
                          </div>

                          <div className='flex flex-wrap items-center gap-1'>
                            {RATIO_PRESETS.map((preset) => {
                              const isActive =
                                draftConfig.globalRatio === preset
                              return (
                                <button
                                  key={preset}
                                  type='button'
                                  onClick={() => {
                                    setHasLocalEdits(true)
                                    setDraft((prev) => ({
                                      ...prev,
                                      globalRatioInput: String(preset),
                                    }))
                                  }}
                                  className={cn(
                                    'h-7 rounded-md border px-2 font-mono text-xs transition-colors',
                                    isActive
                                      ? 'border-primary bg-primary/10 text-primary font-semibold'
                                      : 'border-border/80 bg-background text-muted-foreground hover:border-foreground/30 hover:text-foreground'
                                  )}
                                >
                                  {preset}x
                                </button>
                              )
                            })}
                          </div>
                        </div>
                        {hasInvalidGlobal && (
                          <p className='text-destructive text-xs'>
                            {t('Ratio must be greater than or equal to 0')}
                          </p>
                        )}
                      </div>
                    )}
                  </div>

                  {/* Layer 2: Per-route-line overrides */}
                  <div className='flex flex-col gap-3'>
                    <div className='flex flex-wrap items-center justify-between gap-2'>
                      <div>
                        <h4 className='text-sm font-semibold'>
                          {t('Per-line overrides')}
                        </h4>
                        <p className='text-muted-foreground text-xs'>
                          {t(
                            'Type a ratio directly on any line to override. Leave blank to inherit.'
                          )}
                        </p>
                      </div>
                      {overrideCount > 0 && (
                        <Button
                          type='button'
                          variant='ghost'
                          size='sm'
                          className='text-muted-foreground hover:text-destructive h-7 gap-1 px-2 text-xs'
                          onClick={handleClearAllOverrides}
                        >
                          <RotateCcw className='size-3' />
                          {t('Clear overrides ({{count}})', {
                            count: overrideCount,
                          })}
                        </Button>
                      )}
                    </div>

                    {/* Search + Filter */}
                    <div className='flex flex-wrap items-center gap-2'>
                      <div className='relative min-w-44 flex-1'>
                        <Search
                          className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
                          aria-hidden='true'
                        />
                        <Input
                          value={searchQuery}
                          onChange={(event) =>
                            setSearchQuery(event.target.value)
                          }
                          placeholder={t('Filter route lines or slots...')}
                          className='h-8 pr-8 pl-8 text-xs'
                        />
                        {searchQuery && (
                          <button
                            type='button'
                            onClick={() => setSearchQuery('')}
                            className='text-muted-foreground hover:text-foreground absolute top-1/2 right-2 -translate-y-1/2'
                            aria-label={t('Clear search')}
                          >
                            <X className='size-3.5' />
                          </button>
                        )}
                      </div>

                      <div className='bg-muted/60 inline-flex items-center rounded-lg p-0.5'>
                        {filterOptions.map((option) => (
                          <button
                            key={option.value}
                            type='button'
                            onClick={() => setFilter(option.value)}
                            className={cn(
                              'inline-flex h-7 items-center gap-1 rounded-md px-2.5 text-xs font-medium transition-colors',
                              filter === option.value
                                ? 'bg-background text-foreground shadow-xs'
                                : 'text-muted-foreground hover:text-foreground'
                            )}
                          >
                            <span>{option.label}</span>
                            <span className='tabular-nums opacity-65'>
                              {option.count}
                            </span>
                          </button>
                        ))}
                      </div>
                    </div>

                    {/* Grouped slot cards */}
                    {groupedLines.length === 0 ? (
                      <div className='border-border/70 text-muted-foreground rounded-xl border border-dashed px-4 py-10 text-center text-xs'>
                        {t('No matching route lines')}
                      </div>
                    ) : (
                      <div className='flex flex-col gap-3'>
                        {groupedLines.map((group) => {
                          const groupOverrideCount = group.lines.filter(
                            (line) =>
                              (draft.overrideInputs[line.id] ?? '').trim() !==
                              ''
                          ).length

                          return (
                            <div
                              key={group.slot?.id ?? 'unassigned'}
                              className='bg-card border-border/80 overflow-hidden rounded-xl border'
                            >
                              <div className='bg-muted/30 border-border/60 flex items-center justify-between gap-2 border-b px-3.5 py-2'>
                                <div className='flex min-w-0 items-center gap-2'>
                                  {group.slot?.icon ? (
                                    <span
                                      className='bg-background border-border/60 flex size-6 shrink-0 items-center justify-center rounded-md border'
                                      aria-hidden='true'
                                    >
                                      {getLobeIcon(group.slot.icon, 14)}
                                    </span>
                                  ) : (
                                    <span
                                      className='bg-background border-border/60 text-muted-foreground flex size-6 shrink-0 items-center justify-center rounded-md border'
                                      aria-hidden='true'
                                    >
                                      <Route className='size-3.5' />
                                    </span>
                                  )}
                                  <span className='truncate text-xs font-semibold'>
                                    {group.slot
                                      ? group.slot.name
                                      : t('Unassigned slot')}
                                  </span>
                                  {group.slot && (
                                    <span className='text-muted-foreground font-mono text-[11px]'>
                                      {group.slot.code}
                                    </span>
                                  )}
                                </div>

                                {groupOverrideCount > 0 && (
                                  <Badge
                                    variant='secondary'
                                    className='bg-primary/10 text-primary h-5 px-1.5 text-[11px] tabular-nums'
                                  >
                                    {t('{{count}} overridden', {
                                      count: groupOverrideCount,
                                    })}
                                  </Badge>
                                )}
                              </div>

                              <div>
                                {group.lines.map((line) => (
                                  <RouteLineRatioRow
                                    key={line.id}
                                    line={line}
                                    draftConfig={draftConfig}
                                    rawValue={
                                      draft.overrideInputs[line.id] ?? ''
                                    }
                                    onChangeValue={(value) =>
                                      handleLineOverrideChange(line.id, value)
                                    }
                                    onResetLine={() =>
                                      handleLineOverrideChange(line.id, '')
                                    }
                                  />
                                ))}
                              </div>
                            </div>
                          )
                        })}
                      </div>
                    )}
                  </div>

                  {/* Optional remark */}
                  <div className='flex flex-col gap-1.5'>
                    <label
                      htmlFor='user-route-ratio-remark'
                      className='text-xs font-medium'
                    >
                      {t('Remark')}
                    </label>
                    <Input
                      id='user-route-ratio-remark'
                      value={draft.remark}
                      maxLength={255}
                      onChange={(event) => {
                        setHasLocalEdits(true)
                        setDraft((prev) => ({
                          ...prev,
                          remark: event.target.value,
                        }))
                      }}
                      placeholder={t(
                        'Optional note, e.g. VIP contract 20% off all routes'
                      )}
                      className='h-8 text-xs'
                    />
                  </div>
                </>
              )}
            </div>

            <SheetFooter
              className={sideDrawerFooterClassName(
                'flex-row items-center justify-between gap-2'
              )}
            >
              <div className='flex items-center gap-2'>
                {!isInitialLoading && !loadError && hasAnyCustomConfig && (
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    className='text-muted-foreground hover:text-destructive h-8 px-2 text-xs'
                    onClick={handleResetAllToSystemDefault}
                    disabled={saveMutation.isPending}
                  >
                    {t('Reset to default')}
                  </Button>
                )}
                {isDirty && (
                  <span className='text-xs text-amber-600 dark:text-amber-400'>
                    {t('Unsaved changes')}
                  </span>
                )}
              </div>

              <div className='flex items-center gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => props.onOpenChange(false)}
                  disabled={saveMutation.isPending}
                >
                  {t('Cancel')}
                </Button>
                <Button
                  type='button'
                  size='sm'
                  onClick={handleSave}
                  disabled={
                    isInitialLoading ||
                    Boolean(loadError) ||
                    !isDirty ||
                    hasInvalidGlobal ||
                    hasInvalidLine ||
                    saveMutation.isPending
                  }
                >
                  {saveMutation.isPending && (
                    <Loader2 className='mr-1.5 size-3.5 animate-spin' />
                  )}
                  {t('Save')}
                </Button>
              </div>
            </SheetFooter>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}
