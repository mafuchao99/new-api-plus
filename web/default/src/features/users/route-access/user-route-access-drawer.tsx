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
  EyeOff,
  Loader2,
  RotateCcw,
  Search,
  ShieldCheck,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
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
import { cn } from '@/lib/utils'

import { USER_ROLE } from '../constants'
import type { User } from '../types'
import { getUserRouteAccess, updateUserRouteAccess } from './api'

type UserRouteAccessDrawerProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: User | null
}

function serializeIds(allowed: Set<number>, denied: Set<number>): string {
  return JSON.stringify({
    allowed: [...allowed].sort((a, b) => a - b),
    denied: [...denied].sort((a, b) => a - b),
  })
}

export function UserRouteAccessDrawer(props: UserRouteAccessDrawerProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const userId = props.user?.id ?? 0
  const isTargetAdmin = (props.user?.role ?? 0) >= USER_ROLE.ADMIN

  const [allowedIds, setAllowedIds] = useState<Set<number>>(() => new Set())
  const [deniedIds, setDeniedIds] = useState<Set<number>>(() => new Set())
  const [searchQuery, setSearchQuery] = useState('')
  const syncedUserIdRef = useRef<number>(0)
  const syncedStampRef = useRef<number>(0)

  const accessQuery = useQuery({
    queryKey: ['user-route-access', userId],
    queryFn: ({ signal }) => getUserRouteAccess(userId, signal),
    enabled: props.open && userId > 0,
  })

  const linesQuery = useQuery({
    queryKey: ['route-lines'],
    queryFn: ({ signal }) => fetchRouteLines(signal),
    enabled: props.open,
  })

  const slotsQuery = useQuery({
    queryKey: ['route-slots'],
    queryFn: ({ signal }) => fetchRouteSlots(signal),
    enabled: props.open,
  })

  const isDirty = useMemo(() => {
    if (!accessQuery.data) return false
    return (
      serializeIds(allowedIds, deniedIds) !==
      serializeIds(
        new Set(accessQuery.data.allowedRouteLineIds),
        new Set(accessQuery.data.deniedRouteLineIds)
      )
    )
  }, [accessQuery.data, allowedIds, deniedIds])

  useEffect(() => {
    if (!props.open) {
      setSearchQuery('')
      syncedUserIdRef.current = 0
      syncedStampRef.current = 0
      return
    }
    if (syncedUserIdRef.current !== userId) {
      setAllowedIds(new Set())
      setDeniedIds(new Set())
      setSearchQuery('')
      syncedUserIdRef.current = userId
      syncedStampRef.current = 0
    }
    if (!accessQuery.data || accessQuery.data.userId !== userId) return
    const hasNewServerData = accessQuery.dataUpdatedAt !== syncedStampRef.current
    if (syncedStampRef.current === 0 || (hasNewServerData && !isDirty)) {
      setAllowedIds(new Set(accessQuery.data.allowedRouteLineIds))
      setDeniedIds(new Set(accessQuery.data.deniedRouteLineIds))
      syncedStampRef.current = accessQuery.dataUpdatedAt
    }
  }, [accessQuery.data, accessQuery.dataUpdatedAt, isDirty, props.open, userId])

  const saveMutation = useMutation({
    mutationFn: (variables: {
      targetUserId: number
      allowedRouteLineIds: number[]
      deniedRouteLineIds: number[]
    }) =>
      updateUserRouteAccess(variables.targetUserId, {
        allowed_route_line_ids: variables.allowedRouteLineIds,
        denied_route_line_ids: variables.deniedRouteLineIds,
      }),
    onSuccess: async (saved, variables) => {
      toast.success(t('User route access updated successfully'))
      queryClient.setQueryData(
        ['user-route-access', variables.targetUserId],
        saved
      )
      if (variables.targetUserId === userId) {
        setAllowedIds(new Set(saved.allowedRouteLineIds))
        setDeniedIds(new Set(saved.deniedRouteLineIds))
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['route-lines'] }),
        queryClient.invalidateQueries({ queryKey: ['route-line-access'] }),
      ])
    },
    onError: (err: unknown) => {
      toast.error(
        getApiErrorMessage(err, t('Failed to update user route access'))
      )
    },
  })

  const slotNameById = useMemo(() => {
    const map = new Map<number, RouteSlot>()
    for (const slot of slotsQuery.data ?? []) {
      map.set(slot.id, slot)
    }
    return map
  }, [slotsQuery.data])

  const filteredLines = useMemo(() => {
    const lines = [...(linesQuery.data ?? [])].sort(
      (a, b) => a.sort - b.sort || a.id - b.id
    )
    const term = searchQuery.trim().toLowerCase()
    if (!term) return lines
    return lines.filter((line) => {
      const slotName = line.slotId
        ? (slotNameById.get(line.slotId)?.name ?? '')
        : ''
      return `${line.name} ${line.code} ${slotName}`
        .toLowerCase()
        .includes(term)
    })
  }, [linesQuery.data, searchQuery, slotNameById])

  const totalExclusiveCount = useMemo(
    () =>
      (linesQuery.data ?? []).filter((line) => line.accessMode === 'exclusive')
        .length,
    [linesQuery.data]
  )
  const exclusiveLines = useMemo(
    () => filteredLines.filter((line) => line.accessMode === 'exclusive'),
    [filteredLines]
  )
  const publicLines = useMemo(
    () => filteredLines.filter((line) => line.accessMode === 'public'),
    [filteredLines]
  )

  const toggleExclusiveAllowed = (lineId: number, checked: boolean) => {
    setAllowedIds((prev) => {
      const next = new Set(prev)
      if (checked) {
        next.add(lineId)
      } else {
        next.delete(lineId)
      }
      return next
    })
  }

  const togglePublicHidden = (lineId: number, hidden: boolean) => {
    setDeniedIds((prev) => {
      const next = new Set(prev)
      if (hidden) {
        next.add(lineId)
      } else {
        next.delete(lineId)
      }
      return next
    })
  }

  const handleReset = () => {
    if (!accessQuery.data) return
    setAllowedIds(new Set(accessQuery.data.allowedRouteLineIds))
    setDeniedIds(new Set(accessQuery.data.deniedRouteLineIds))
  }

  const isLoading =
    accessQuery.isLoading || linesQuery.isLoading || slotsQuery.isLoading
  const loadError = accessQuery.error || linesQuery.error || slotsQuery.error

  const renderLineMeta = (line: RouteLine) => {
    const slot = line.slotId ? slotNameById.get(line.slotId) : null
    return (
      <div className='min-w-0 flex-1'>
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='truncate text-xs font-medium'>{line.name}</span>
          {slot && (
            <Badge variant='outline' className='h-4.5 px-1.5 text-[10px]'>
              {slot.name}
            </Badge>
          )}
          {!line.enabled && (
            <Badge variant='secondary' className='h-4.5 px-1.5 text-[10px]'>
              {t('Disabled')}
            </Badge>
          )}
          {!line.visible && (
            <Badge variant='outline' className='h-4.5 px-1.5 text-[10px]'>
              {t('Hidden')}
            </Badge>
          )}
        </div>
        <div className='text-muted-foreground mt-0.5 truncate font-mono text-[11px]'>
          {line.code}
        </div>
      </div>
    )
  }

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('sm:max-w-lg lg:max-w-xl')}
      >
        <SheetHeader className={sideDrawerHeaderClassName('pr-12')}>
          <SheetTitle className='flex flex-wrap items-center gap-2 text-base font-semibold'>
            <ShieldCheck className='size-4 text-violet-600 dark:text-violet-400' />
            <span>{t('Route Access')}</span>
            {props.user && (
              <span className='text-muted-foreground font-mono text-xs font-normal'>
                {props.user.username} (#{props.user.id})
              </span>
            )}
          </SheetTitle>
          <SheetDescription className='flex flex-wrap items-center gap-2 text-xs'>
            <span>
              {t(
                'Grant access to exclusive route lines or hide public route lines for this user.'
              )}
            </span>
            {props.user?.group && <GroupBadge group={props.user.group} />}
          </SheetDescription>
        </SheetHeader>

        <div className='flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-4 sm:px-6'>
          {isTargetAdmin && (
            <div className='flex items-start gap-2 rounded-lg border border-emerald-500/30 bg-emerald-500/5 px-3 py-2.5 text-xs text-emerald-700 dark:text-emerald-300'>
              <ShieldCheck className='mt-0.5 size-4 shrink-0' />
              <span>
                {t(
                  'This account is an administrator and is exempt from exclusive and hidden-user route restrictions.'
                )}
              </span>
            </div>
          )}

          {Boolean(loadError) && (
            <div className='border-destructive/40 bg-destructive/5 text-destructive flex items-center gap-2 rounded-lg border px-3 py-2 text-xs'>
              <AlertCircle className='size-4 shrink-0' />
              <span>{getApiErrorMessage(loadError, t('Request failed'))}</span>
            </div>
          )}

          {isLoading ? (
            <div className='text-muted-foreground flex items-center justify-center gap-2 py-12 text-xs'>
              <Loader2 className='size-4 animate-spin' />
              <span>{t('Loading')}</span>
            </div>
          ) : (
            <>
              <div className='relative'>
                <Search
                  className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
                  aria-hidden='true'
                />
                <Input
                  value={searchQuery}
                  onChange={(event) => setSearchQuery(event.target.value)}
                  placeholder={t('Search route line or slot...')}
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

              {/* Section 1: Exclusive Lines */}
              <div className='flex flex-col gap-2'>
                <div className='flex items-center justify-between'>
                  <div className='flex items-center gap-1.5 text-xs font-semibold'>
                    <ShieldCheck className='size-3.5 text-violet-600 dark:text-violet-400' />
                    <span>{t('Exclusive route lines')}</span>
                    <Badge variant='secondary' className='h-4.5 px-1.5 text-[11px]'>
                      {allowedIds.size}/{totalExclusiveCount}
                    </Badge>
                  </div>
                  <span className='text-muted-foreground text-[11px]'>
                    {t('Toggle on to grant access')}
                  </span>
                </div>

                {exclusiveLines.length === 0 ? (
                  <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed px-3 py-5 text-center text-xs'>
                    {t('No exclusive route lines configured')}
                  </div>
                ) : (
                  <div className='border-border/80 divide-border/60 divide-y overflow-hidden rounded-lg border'>
                    {exclusiveLines.map((line) => {
                      const granted = isTargetAdmin || allowedIds.has(line.id)
                      return (
                        <div
                          key={line.id}
                          className={cn(
                            'flex items-center justify-between gap-3 px-3 py-2.5',
                            granted && 'bg-violet-500/[0.03]'
                          )}
                        >
                          {renderLineMeta(line)}
                          <div className='flex shrink-0 items-center gap-2'>
                            <span
                              className={cn(
                                'text-[11px]',
                                granted
                                  ? 'font-medium text-violet-700 dark:text-violet-300'
                                  : 'text-muted-foreground'
                              )}
                            >
                              {granted ? t('Allowed') : t('No access')}
                            </span>
                            <Switch
                              checked={granted}
                              disabled={isTargetAdmin || saveMutation.isPending}
                              onCheckedChange={(checked) =>
                                toggleExclusiveAllowed(line.id, checked)
                              }
                            />
                          </div>
                        </div>
                      )
                    })}
                  </div>
                )}
              </div>

              {/* Section 2: Public Lines (Hide/Block) */}
              <div className='flex flex-col gap-2'>
                <div className='flex items-center justify-between'>
                  <div className='flex items-center gap-1.5 text-xs font-semibold'>
                    <EyeOff className='size-3.5 text-amber-600 dark:text-amber-400' />
                    <span>{t('Public route lines')}</span>
                    {deniedIds.size > 0 && (
                      <Badge
                        variant='outline'
                        className='h-4.5 border-amber-500/35 px-1.5 text-[11px] text-amber-700 dark:text-amber-300'
                      >
                        {t('{{count}} hidden', { count: deniedIds.size })}
                      </Badge>
                    )}
                  </div>
                  <span className='text-muted-foreground text-[11px]'>
                    {t('Toggle on to hide and block')}
                  </span>
                </div>

                {publicLines.length === 0 ? (
                  <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed px-3 py-5 text-center text-xs'>
                    {t('No public route lines found')}
                  </div>
                ) : (
                  <div className='border-border/80 divide-border/60 divide-y overflow-hidden rounded-lg border'>
                    {publicLines.map((line) => {
                      const hidden = !isTargetAdmin && deniedIds.has(line.id)
                      return (
                        <div
                          key={line.id}
                          className={cn(
                            'flex items-center justify-between gap-3 px-3 py-2.5',
                            hidden && 'bg-amber-500/[0.04]'
                          )}
                        >
                          {renderLineMeta(line)}
                          <div className='flex shrink-0 items-center gap-2'>
                            <span
                              className={cn(
                                'text-[11px]',
                                hidden
                                  ? 'font-medium text-amber-700 dark:text-amber-300'
                                  : 'text-muted-foreground'
                              )}
                            >
                              {hidden ? t('Hidden') : t('Visible')}
                            </span>
                            <Switch
                              checked={hidden}
                              disabled={isTargetAdmin || saveMutation.isPending}
                              onCheckedChange={(checked) =>
                                togglePublicHidden(line.id, checked)
                              }
                            />
                          </div>
                        </div>
                      )
                    })}
                  </div>
                )}
              </div>
            </>
          )}
        </div>

        <SheetFooter className={sideDrawerFooterClassName()}>
          <Button
            type='button'
            variant='outline'
            size='sm'
            className='gap-1.5'
            disabled={isTargetAdmin || !isDirty || saveMutation.isPending}
            onClick={handleReset}
          >
            <RotateCcw className='size-3.5' />
            {t('Reset')}
          </Button>
          <Button
            type='button'
            size='sm'
            disabled={isTargetAdmin || !isDirty || saveMutation.isPending}
            onClick={() =>
              saveMutation.mutate({
                targetUserId: userId,
                allowedRouteLineIds: [...allowedIds].sort((a, b) => a - b),
                deniedRouteLineIds: [...deniedIds].sort((a, b) => a - b),
              })
            }
          >
            {saveMutation.isPending ? t('Saving...') : t('Save')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}
