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
  EyeOff,
  Loader2,
  Plus,
  RotateCcw,
  Search,
  ShieldCheck,
  UserMinus,
  Users,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { GroupBadge } from '@/components/group-badge'
import { Badge } from '@/components/ui/badge'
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
import { searchUsers } from '@/features/users/api'
import { isUserDeleted, USER_ROLE } from '@/features/users/constants'
import { cn } from '@/lib/utils'

import {
  fetchRouteLineAccess,
  getApiErrorMessage,
  updateRouteLineAccess,
} from '../api'
import type {
  RouteLine,
  RouteLineAccessMode,
  RouteLineAccessUser,
} from '../types'

type RouteLineAccessPanelProps = {
  line: RouteLine
}

function serializeAccessDraft(
  mode: RouteLineAccessMode,
  users: RouteLineAccessUser[]
): string {
  const ids = [...new Set(users.map((user) => user.id))].sort((a, b) => a - b)
  return JSON.stringify({ mode, ids })
}

export function RouteLineAccessPanel(props: RouteLineAccessPanelProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const lineId = props.line.id

  const [draftMode, setDraftMode] = useState<RouteLineAccessMode>(
    props.line.accessMode
  )
  const [draftUsers, setDraftUsers] = useState<RouteLineAccessUser[]>([])
  const [searchKeyword, setSearchKeyword] = useState('')
  const [debouncedKeyword, setDebouncedKeyword] = useState('')
  const syncedLineIdRef = useRef<number | null>(null)
  const syncedStampRef = useRef<number>(0)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedKeyword(searchKeyword.trim())
    }, 250)
    return () => window.clearTimeout(timer)
  }, [searchKeyword])

  const accessQuery = useQuery({
    queryKey: ['route-line-access', lineId],
    queryFn: ({ signal }) => fetchRouteLineAccess(lineId, signal),
  })

  const isDirty = useMemo(() => {
    if (!accessQuery.data) return false
    return (
      serializeAccessDraft(draftMode, draftUsers) !==
      serializeAccessDraft(accessQuery.data.accessMode, accessQuery.data.users)
    )
  }, [accessQuery.data, draftMode, draftUsers])

  useEffect(() => {
    if (!accessQuery.data) return
    const switchedLine = syncedLineIdRef.current !== lineId
    const hasNewServerData = accessQuery.dataUpdatedAt !== syncedStampRef.current
    if (switchedLine || (hasNewServerData && !isDirty)) {
      setDraftMode(accessQuery.data.accessMode)
      setDraftUsers(accessQuery.data.users)
      syncedLineIdRef.current = lineId
      syncedStampRef.current = accessQuery.dataUpdatedAt
      if (switchedLine) {
        setSearchKeyword('')
        setDebouncedKeyword('')
      }
    }
  }, [accessQuery.data, accessQuery.dataUpdatedAt, isDirty, lineId])

  const userSearchQuery = useQuery({
    queryKey: ['route-line-access-user-search', debouncedKeyword],
    queryFn: async () => {
      const res = await searchUsers({
        keyword: debouncedKeyword,
        p: 1,
        page_size: 20,
      })
      if (!res.success) {
        throw new Error(res.message || 'Request failed')
      }
      const items = (res.data?.items ?? []).filter(
        (candidate) => !isUserDeleted(candidate)
      )
      return {
        items,
        total: res.data?.total ?? items.length,
      }
    },
    enabled: debouncedKeyword.length > 0,
  })

  const saveMutation = useMutation({
    mutationFn: (variables: {
      targetLineId: number
      accessMode: RouteLineAccessMode
      userIds: number[]
    }) =>
      updateRouteLineAccess(variables.targetLineId, {
        access_mode: variables.accessMode,
        user_ids: variables.userIds,
      }),
    onSuccess: async (saved, variables) => {
      toast.success(t('Route line access updated successfully'))
      queryClient.setQueryData(
        ['route-line-access', variables.targetLineId],
        saved
      )
      if (variables.targetLineId === lineId) {
        setDraftMode(saved.accessMode)
        setDraftUsers(saved.users)
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['route-lines'] }),
        queryClient.invalidateQueries({ queryKey: ['user-route-access'] }),
      ])
    },
    onError: (err: unknown) => {
      toast.error(
        getApiErrorMessage(err, t('Failed to update route line access'))
      )
    },
  })

  const selectedIds = useMemo(
    () => new Set(draftUsers.map((user) => user.id)),
    [draftUsers]
  )

  const isExclusive = draftMode === 'exclusive'

  const handleModeChange = (nextMode: RouteLineAccessMode) => {
    if (nextMode === draftMode) return
    setDraftMode(nextMode)
    setDraftUsers([])
  }

  const handleAddUser = (candidate: {
    id: number
    username: string
    display_name: string
    role: number
    status: number
    group: string
  }) => {
    if (selectedIds.has(candidate.id)) return
    if (!isExclusive && candidate.role >= USER_ROLE.ADMIN) {
      toast.error(t('Admin users cannot be hidden from route lines'))
      return
    }
    setDraftUsers((prev) =>
      [
        ...prev,
        {
          id: candidate.id,
          username: candidate.username,
          display_name: candidate.display_name,
          role: candidate.role,
          status: candidate.status,
          group: candidate.group,
        },
      ].sort((a, b) => a.id - b.id)
    )
  }

  const handleRemoveUser = (userId: number) => {
    setDraftUsers((prev) => prev.filter((item) => item.id !== userId))
  }

  const handleReset = () => {
    if (!accessQuery.data) return
    setDraftMode(accessQuery.data.accessMode)
    setDraftUsers(accessQuery.data.users)
  }

  if (accessQuery.isLoading) {
    return (
      <div className='text-muted-foreground flex items-center justify-center gap-2 py-12 text-xs'>
        <Loader2 className='size-4 animate-spin' aria-hidden='true' />
        <span>{t('Loading')}</span>
      </div>
    )
  }

  if (accessQuery.error) {
    return (
      <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border px-3 py-2 text-xs'>
        {getApiErrorMessage(accessQuery.error, t('Request failed'))}
      </div>
    )
  }

  const searchResults = userSearchQuery.data?.items ?? []
  const searchTotal = userSearchQuery.data?.total ?? 0

  return (
    <div className='flex flex-col gap-4'>
      <div className='bg-muted/40 border-border/60 flex flex-col gap-3 rounded-lg border p-3.5'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='min-w-0'>
            <div className='text-xs font-medium'>{t('Access scope')}</div>
            <p className='text-muted-foreground mt-0.5 text-xs'>
              {isExclusive
                ? t(
                    'Only admins and allowlisted users below can see and use this route line.'
                  )
                : t(
                    'All users can see and use this route line, except users added to the hidden list below.'
                  )}
            </p>
          </div>
          <Select
            value={draftMode}
            onValueChange={(value) => {
              if (value === 'public' || value === 'exclusive') {
                handleModeChange(value)
              }
            }}
          >
            <SelectTrigger className='h-8 w-40 text-xs'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                <SelectItem value='public'>{t('Public line')}</SelectItem>
                <SelectItem value='exclusive'>
                  {t('Exclusive line')}
                </SelectItem>
              </SelectGroup>
            </SelectContent>
          </Select>
        </div>

        <div className='text-muted-foreground flex items-center gap-1.5 text-[11px]'>
          <ShieldCheck className='size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400' />
          <span>
            {t(
              'Administrators are exempt from exclusive and hidden-user restrictions.'
            )}
          </span>
        </div>
      </div>

      {/* User Search Picker */}
      <div className='flex flex-col gap-2'>
        <div className='text-xs font-medium'>
          {isExclusive
            ? t('Add allowed users')
            : t('Add users to hide this line from')}
        </div>
        <div className='relative'>
          <Search
            className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
            aria-hidden='true'
          />
          <Input
            value={searchKeyword}
            onChange={(event) => setSearchKeyword(event.target.value)}
            placeholder={t('Search users by username, display name, or ID...')}
            className='h-8 pl-8 text-xs'
          />
        </div>

        {debouncedKeyword.length > 0 && (
          <div className='border-border/80 bg-card divide-border/60 max-h-52 divide-y overflow-y-auto rounded-lg border'>
            {userSearchQuery.isFetching && (
              <div className='text-muted-foreground flex items-center justify-center gap-2 py-4 text-xs'>
                <Loader2 className='size-3.5 animate-spin' aria-hidden='true' />
                <span>{t('Loading')}</span>
              </div>
            )}
            {!userSearchQuery.isFetching && Boolean(userSearchQuery.error) && (
              <div className='text-destructive px-3 py-4 text-center text-xs'>
                {getApiErrorMessage(userSearchQuery.error, t('Request failed'))}
              </div>
            )}
            {!userSearchQuery.isFetching &&
              !userSearchQuery.error &&
              searchResults.length === 0 && (
                <div className='text-muted-foreground px-3 py-4 text-center text-xs'>
                  {t('No matching users found')}
                </div>
              )}
            {!userSearchQuery.isFetching &&
              !userSearchQuery.error &&
              searchResults.map((candidate) => {
                const alreadyAdded = selectedIds.has(candidate.id)
                const isCandidateAdmin = candidate.role >= USER_ROLE.ADMIN
                const cannotAdd =
                  alreadyAdded || (!isExclusive && isCandidateAdmin)
                return (
                  <div
                    key={candidate.id}
                    className='flex items-center justify-between gap-2 px-3 py-2'
                  >
                    <div className='min-w-0 flex-1'>
                      <div className='flex flex-wrap items-center gap-1.5'>
                        <span className='truncate text-xs font-medium'>
                          {candidate.username}
                        </span>
                        <span className='text-muted-foreground font-mono text-[11px]'>
                          #{candidate.id}
                        </span>
                        {candidate.display_name &&
                          candidate.display_name !== candidate.username && (
                            <span className='text-muted-foreground truncate text-[11px]'>
                              ({candidate.display_name})
                            </span>
                          )}
                        {isCandidateAdmin && (
                          <Badge
                            variant='secondary'
                            className='h-4.5 px-1.5 text-[10px]'
                          >
                            {t('Admin')}
                          </Badge>
                        )}
                        {candidate.group && (
                          <GroupBadge group={candidate.group} />
                        )}
                      </div>
                    </div>
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      className='h-7 shrink-0 gap-1 px-2 text-xs'
                      disabled={cannotAdd}
                      onClick={() => handleAddUser(candidate)}
                    >
                      <Plus className='size-3' />
                      {alreadyAdded ? t('Added') : t('Add')}
                    </Button>
                  </div>
                )
              })}
            {!userSearchQuery.isFetching &&
              !userSearchQuery.error &&
              searchTotal > searchResults.length && (
                <div className='text-muted-foreground bg-muted/30 px-3 py-1.5 text-center text-[11px]'>
                  {t(
                    'Showing first {{shown}} of {{total}} matches. Refine search to narrow results.',
                    {
                      shown: searchResults.length,
                      total: searchTotal,
                    }
                  )}
                </div>
              )}
          </div>
        )}
      </div>

      {/* Selected Users List */}
      <div className='flex flex-col gap-2'>
        <div className='flex items-center justify-between gap-2'>
          <div className='flex items-center gap-1.5 text-xs font-medium'>
            {isExclusive ? (
              <Users className='size-3.5 text-violet-600 dark:text-violet-400' />
            ) : (
              <EyeOff className='size-3.5 text-amber-600 dark:text-amber-400' />
            )}
            <span>
              {isExclusive
                ? t('Allowed users ({{count}})', { count: draftUsers.length })
                : t('Hidden for users ({{count}})', {
                    count: draftUsers.length,
                  })}
            </span>
          </div>
        </div>

        {draftUsers.length === 0 ? (
          <div className='border-border/70 text-muted-foreground rounded-lg border border-dashed px-4 py-6 text-center text-xs'>
            {isExclusive
              ? t(
                  'No non-admin users allowlisted yet. Only administrators can see and use this line.'
                )
              : t(
                  'No users are hidden from this line. All users can see and use it.'
                )}
          </div>
        ) : (
          <div className='border-border/80 divide-border/60 divide-y overflow-hidden rounded-lg border'>
            {draftUsers.map((user) => (
              <div
                key={user.id}
                className='flex items-center justify-between gap-2 px-3 py-2'
              >
                <div className='min-w-0 flex-1'>
                  <div className='flex flex-wrap items-center gap-1.5'>
                    <span className='truncate text-xs font-medium'>
                      {user.username}
                    </span>
                    <span className='text-muted-foreground font-mono text-[11px]'>
                      #{user.id}
                    </span>
                    {user.display_name &&
                      user.display_name !== user.username && (
                        <span className='text-muted-foreground truncate text-[11px]'>
                          ({user.display_name})
                        </span>
                      )}
                    {user.group && <GroupBadge group={user.group} />}
                  </div>
                </div>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  className='text-muted-foreground hover:text-destructive size-7 shrink-0'
                  onClick={() => handleRemoveUser(user.id)}
                  aria-label={t('Remove user')}
                >
                  <UserMinus className='size-3.5' />
                </Button>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Action bar */}
      <div
        className={cn(
          'border-border/70 flex items-center justify-end gap-2 border-t pt-3'
        )}
      >
        <Button
          type='button'
          variant='outline'
          size='sm'
          className='h-8 gap-1.5 text-xs'
          disabled={!isDirty || saveMutation.isPending}
          onClick={handleReset}
        >
          <RotateCcw className='size-3.5' />
          {t('Reset')}
        </Button>
        <Button
          type='button'
          size='sm'
          className='h-8 text-xs'
          disabled={!isDirty || saveMutation.isPending}
          onClick={() =>
            saveMutation.mutate({
              targetLineId: lineId,
              accessMode: draftMode,
              userIds: draftUsers.map((user) => user.id),
            })
          }
        >
          {saveMutation.isPending ? t('Saving...') : t('Save access rules')}
        </Button>
      </div>
    </div>
  )
}
