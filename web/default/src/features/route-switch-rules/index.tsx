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
import { Info, Plus, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SectionPageLayout } from '@/components/layout/components/section-page-layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import {
  createRouteSwitchRule,
  deleteRouteSwitchRule,
  getRouteSwitchOptions,
  getRouteSwitchRecords,
  getRouteSwitchRules,
  restoreRouteSwitchRecord,
  toggleRouteSwitchRule,
  updateRouteSwitchRule,
} from './api'
import { RecordsPanel } from './components/records-panel'
import { RuleCard } from './components/rule-card'
import { RuleEditor } from './components/rule-editor'
import { SimulatePanel } from './components/simulate-panel'
import { DEFAULT_RECORDS_PAGE_SIZE, ROUTE_SWITCH_QUERY_KEYS } from './constants'
import type {
  RouteSwitchRecord,
  RouteSwitchRecordFilter,
  RouteSwitchRule,
  RouteSwitchRuleInput,
  RouteSwitchSimulateRequestType,
} from './types'

type ActiveTab = 'rules' | 'records' | 'simulate'
type EditorState = { mode: 'closed' } | { mode: 'create' } | { mode: 'edit'; rule: RouteSwitchRule }

const RULE_SKELETON_KEYS = ['rule-sk-1', 'rule-sk-2', 'rule-sk-3']

export function RouteSwitchRules() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [activeTab, setActiveTab] = useState<ActiveTab>('rules')
  const [editorState, setEditorState] = useState<EditorState>({
    mode: 'closed',
  })
  const [pendingDeleteRule, setPendingDeleteRule] =
    useState<RouteSwitchRule | null>(null)
  const [togglingRuleId, setTogglingRuleId] = useState<number | null>(null)
  const [restoringRecordId, setRestoringRecordId] = useState<number | null>(
    null
  )

  // Records tab query state
  const [recordsFilter, setRecordsFilter] =
    useState<RouteSwitchRecordFilter>('all')
  const [recordsPage, setRecordsPage] = useState<number>(1)

  // Simulate tab pre-selection state
  const [simRuleId, setSimRuleId] = useState<number | null>(null)
  const [simRequestType, setSimRequestType] =
    useState<RouteSwitchSimulateRequestType>('non_stream')
  const [simCount, setSimCount] = useState<number>(20)

  const rulesQuery = useQuery({
    queryKey: ROUTE_SWITCH_QUERY_KEYS.rules,
    queryFn: ({ signal }) => getRouteSwitchRules(signal),
  })

  const optionsQuery = useQuery({
    queryKey: ROUTE_SWITCH_QUERY_KEYS.options,
    queryFn: ({ signal }) => getRouteSwitchOptions(signal),
    staleTime: 5 * 60 * 1000,
  })

  const recordsQuery = useQuery({
    queryKey: [
      ...ROUTE_SWITCH_QUERY_KEYS.records,
      recordsPage,
      DEFAULT_RECORDS_PAGE_SIZE,
      recordsFilter,
    ],
    queryFn: ({ signal }) =>
      getRouteSwitchRecords(
        {
          p: recordsPage,
          page_size: DEFAULT_RECORDS_PAGE_SIZE,
          status: recordsFilter === 'all' ? undefined : recordsFilter,
        },
        signal
      ),
    placeholderData: (previous) => previous,
  })

  const rules = rulesQuery.data?.rules ?? []
  const activeCount = rulesQuery.data?.active_count ?? 0
  const recordsData = recordsQuery.data

  const invalidateAll = async () => {
    await Promise.all([
      queryClient.invalidateQueries({
        queryKey: ROUTE_SWITCH_QUERY_KEYS.rules,
      }),
      queryClient.invalidateQueries({
        queryKey: ROUTE_SWITCH_QUERY_KEYS.records,
      }),
    ])
  }

  const saveRuleMutation = useMutation({
    mutationFn: async (payload: {
      input: RouteSwitchRuleInput
      editingRuleId: number | null
    }) => {
      if (payload.editingRuleId !== null) {
        return updateRouteSwitchRule(payload.editingRuleId, payload.input)
      }
      return createRouteSwitchRule(payload.input)
    },
    onSuccess: async (res, variables) => {
      if (!res.success) return
      toast.success(
        variables.editingRuleId !== null
          ? t('Route switch rule updated successfully')
          : t('Route switch rule created successfully')
      )
      setEditorState({ mode: 'closed' })
      await queryClient.invalidateQueries({
        queryKey: ROUTE_SWITCH_QUERY_KEYS.rules,
      })
    },
  })

  const toggleRuleMutation = useMutation({
    mutationFn: async (payload: { id: number; enabled: boolean }) =>
      toggleRouteSwitchRule(payload.id, payload.enabled),
    onMutate: ({ id }) => {
      setTogglingRuleId(id)
    },
    onSuccess: async (res, variables) => {
      if (!res.success) return
      toast.success(
        variables.enabled
          ? t('Route switch rule enabled')
          : t('Route switch rule disabled')
      )
      await queryClient.invalidateQueries({
        queryKey: ROUTE_SWITCH_QUERY_KEYS.rules,
      })
    },
    onSettled: () => {
      setTogglingRuleId(null)
    },
  })

  const deleteRuleMutation = useMutation({
    mutationFn: (id: number) => deleteRouteSwitchRule(id),
    onSuccess: async (res, deletedId) => {
      if (!res.success) return
      toast.success(t('Route switch rule deleted'))
      setPendingDeleteRule(null)
      if (simRuleId === deletedId) {
        setSimRuleId(null)
      }
      await invalidateAll()
    },
  })

  const restoreRecordMutation = useMutation({
    mutationFn: (id: number) => restoreRouteSwitchRecord(id),
    onMutate: (id) => {
      setRestoringRecordId(id)
    },
    onSuccess: async (res) => {
      if (!res.success) return
      toast.success(t('Restored token to original manual route'))
      await invalidateAll()
    },
    onSettled: () => {
      setRestoringRecordId(null)
    },
  })

  const handleOpenCreate = () => {
    setActiveTab('rules')
    setEditorState({ mode: 'create' })
  }

  const handleOpenEdit = (rule: RouteSwitchRule) => {
    setActiveTab('rules')
    setEditorState({ mode: 'edit', rule })
  }

  const handleJumpToSimulate = (rule: RouteSwitchRule) => {
    setSimRuleId(rule.id)
    setSimRequestType(rule.request_type === 'stream' ? 'stream' : 'non_stream')
    setSimCount(rule.threshold)
    setEditorState({ mode: 'closed' })
    setActiveTab('simulate')
  }

  const handleJumpToActiveRecords = () => {
    setRecordsFilter('active')
    setRecordsPage(1)
    setEditorState({ mode: 'closed' })
    setActiveTab('records')
  }

  const handleTabChange = (nextTab: string) => {
    const typedTab = nextTab as ActiveTab
    setActiveTab(typedTab)
    if (typedTab !== 'rules') {
      setEditorState({ mode: 'closed' })
    }
  }

  const handleRefresh = () => {
    void rulesQuery.refetch()
    void optionsQuery.refetch()
    void recordsQuery.refetch()
  }

  const handleRestoreRecord = (record: RouteSwitchRecord) => {
    restoreRecordMutation.mutate(record.id)
  }

  const isRefreshing = rulesQuery.isFetching || recordsQuery.isFetching

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Route Switch Rules')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={isRefreshing}
          onClick={handleRefresh}
        >
          <RefreshCw
            className={cn('size-4', isRefreshing && 'animate-spin')}
            aria-hidden='true'
          />
          {t('Refresh')}
        </Button>
        <Button type='button' size='sm' onClick={handleOpenCreate}>
          <Plus className='size-4' aria-hidden='true' />
          {t('New Rule')}
        </Button>
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        <div className='flex flex-col gap-4 pb-6'>
          <p className='text-muted-foreground text-sm'>
            {t(
              "When a single token's requests on a source channel reach the threshold within the time window, automatically switch that token's route line for the target route slot."
            )}
          </p>

          <Tabs value={activeTab} onValueChange={handleTabChange}>
            <div className='flex flex-wrap items-center justify-between gap-2 border-b pb-1'>
              <TabsList variant='line'>
                <TabsTrigger value='rules'>
                  <span>{t('Rules')}</span>
                  <Badge variant='secondary' className='h-4.5 px-1.5 tabular-nums'>
                    {rules.length}
                  </Badge>
                </TabsTrigger>
                <TabsTrigger value='records'>
                  <span>{t('Switch Records')}</span>
                  {recordsData !== undefined && (
                    <Badge
                      variant='secondary'
                      className='h-4.5 px-1.5 tabular-nums'
                    >
                      {recordsData.total}
                    </Badge>
                  )}
                </TabsTrigger>
                <TabsTrigger value='simulate'>{t('Simulate Hit')}</TabsTrigger>
              </TabsList>

              <button
                type='button'
                onClick={handleJumpToActiveRecords}
                title={t('View currently active automatic route overrides')}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium tabular-nums transition-colors',
                  activeCount > 0
                    ? 'border-success/35 bg-success/10 text-success hover:bg-success/15'
                    : 'border-border bg-muted/70 text-muted-foreground hover:bg-accent'
                )}
              >
                <span
                  className='size-1.5 rounded-full bg-current'
                  aria-hidden='true'
                />
                <span>
                  {activeCount > 0
                    ? t('Active overrides: {{count}}', { count: activeCount })
                    : t('No active overrides')}
                </span>
              </button>
            </div>

            {/* TAB 1: RULES */}
            <TabsContent value='rules' className='pt-3'>
              {editorState.mode !== 'closed' ? (
                <RuleEditor
                  key={
                    editorState.mode === 'edit'
                      ? `edit-${editorState.rule.id}`
                      : 'create'
                  }
                  editingRule={
                    editorState.mode === 'edit' ? editorState.rule : null
                  }
                  options={optionsQuery.data}
                  optionsLoading={optionsQuery.isLoading}
                  isSubmitting={saveRuleMutation.isPending}
                  onCancel={() => setEditorState({ mode: 'closed' })}
                  onSubmit={(input, editingRuleId) =>
                    saveRuleMutation.mutate({ input, editingRuleId })
                  }
                />
              ) : (
                <div className='flex flex-col gap-3'>
                  <div className='bg-muted/60 text-muted-foreground flex items-start gap-2 rounded-xl border px-3.5 py-2.5 text-xs leading-relaxed'>
                    <Info
                      className='mt-0.5 size-4 shrink-0'
                      aria-hidden='true'
                    />
                    <span>
                      <strong className='text-foreground font-semibold'>
                        {t('Scope note:')}
                      </strong>{' '}
                      {t(
                        'The source channel threshold is only a trigger condition. Automatic overrides apply only to the target route slot so new requests use the target line; the original manual configuration is preserved and restored automatically on expiry or manually anytime.'
                      )}
                    </span>
                  </div>

                  {rulesQuery.isError && (
                    <div
                      role='alert'
                      className='border-destructive/30 bg-destructive/5 text-destructive flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4 text-sm'
                    >
                      <span>{t('Failed to load route switch rules.')}</span>
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={() => void rulesQuery.refetch()}
                      >
                        {t('Retry')}
                      </Button>
                    </div>
                  )}

                  {rulesQuery.isLoading && !rulesQuery.isError && (
                    <div className='flex flex-col gap-3'>
                      {RULE_SKELETON_KEYS.map((key) => (
                        <div
                          key={key}
                          className='bg-card flex flex-col gap-3 rounded-xl border p-4'
                        >
                          <div className='flex items-center justify-between gap-2'>
                            <Skeleton className='h-5 w-48' />
                            <Skeleton className='h-7 w-40' />
                          </div>
                          <div className='grid grid-cols-1 gap-2 md:grid-cols-2'>
                            <Skeleton className='h-16 w-full rounded-lg' />
                            <Skeleton className='h-16 w-full rounded-lg' />
                          </div>
                          <Skeleton className='h-4 w-56' />
                        </div>
                      ))}
                    </div>
                  )}

                  {!rulesQuery.isLoading &&
                    !rulesQuery.isError &&
                    rules.length === 0 && (
                      <div className='text-muted-foreground flex flex-col items-center gap-3 rounded-xl border border-dashed px-4 py-12 text-center text-sm'>
                        <p>
                          {t(
                            'No route switch rules yet. Create a rule to start monitoring per-token traffic thresholds.'
                          )}
                        </p>
                        <Button
                          type='button'
                          size='sm'
                          onClick={handleOpenCreate}
                        >
                          <Plus className='size-4' aria-hidden='true' />
                          {t('New Rule')}
                        </Button>
                      </div>
                    )}

                  {!rulesQuery.isLoading &&
                    !rulesQuery.isError &&
                    rules.length > 0 && (
                      <div className='flex flex-col gap-3'>
                        {rules.map((rule) => (
                          <RuleCard
                            key={rule.id}
                            rule={rule}
                            isToggling={togglingRuleId === rule.id}
                            onToggleEnabled={(target, enabled) =>
                              toggleRuleMutation.mutate({
                                id: target.id,
                                enabled,
                              })
                            }
                            onEdit={handleOpenEdit}
                            onSimulate={handleJumpToSimulate}
                            onDelete={setPendingDeleteRule}
                          />
                        ))}
                      </div>
                    )}
                </div>
              )}
            </TabsContent>

            {/* TAB 2: SWITCH RECORDS */}
            <TabsContent value='records' className='pt-3'>
              <RecordsPanel
                items={recordsData?.items ?? []}
                total={recordsData?.total ?? 0}
                page={recordsData?.page ?? recordsPage}
                pageSize={recordsData?.page_size ?? DEFAULT_RECORDS_PAGE_SIZE}
                statusFilter={recordsFilter}
                isLoading={recordsQuery.isLoading}
                isFetching={recordsQuery.isFetching}
                isError={recordsQuery.isError}
                restoringRecordId={restoringRecordId}
                onStatusFilterChange={(nextFilter) => {
                  setRecordsFilter(nextFilter)
                  setRecordsPage(1)
                }}
                onPageChange={setRecordsPage}
                onRetry={() => void recordsQuery.refetch()}
                onRestore={handleRestoreRecord}
              />
            </TabsContent>

            {/* TAB 3: SIMULATE HIT */}
            <TabsContent value='simulate' className='pt-3'>
              <SimulatePanel
                rules={rules}
                options={optionsQuery.data}
                selectedRuleId={simRuleId}
                initialRequestType={simRequestType}
                initialCount={simCount}
                onSelectRuleId={setSimRuleId}
                onCreateRule={handleOpenCreate}
              />
            </TabsContent>
          </Tabs>
        </div>

        <ConfirmDialog
          open={pendingDeleteRule !== null}
          onOpenChange={(open) => {
            if (!open && !deleteRuleMutation.isPending) {
              setPendingDeleteRule(null)
            }
          }}
          title={t('Delete route switch rule')}
          desc={t(
            'Are you sure you want to delete "{{name}}"? Existing active overrides can still be restored from Switch Records, and this action cannot be undone.',
            { name: pendingDeleteRule?.name ?? '' }
          )}
          confirmText={t('Delete')}
          destructive
          isLoading={deleteRuleMutation.isPending}
          handleConfirm={() => {
            if (pendingDeleteRule) {
              deleteRuleMutation.mutate(pendingDeleteRule.id)
            }
          }}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
