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
  Activity,
  AlertTriangle,
  CheckCircle2,
  Globe,
  Layers,
  Plus,
  RefreshCw,
  Upload,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SectionPageLayout } from '@/components/layout/components/section-page-layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import {
  batchImportProxies,
  batchTestProxies,
  checkProxyQuality,
  createProxy,
  createProxyPool,
  deleteProxy,
  deleteProxyPool,
  getProxies,
  getProxyPools,
  resetProxyCooldown,
  resetProxyPoolCooldowns,
  testProxy,
  updateProxy,
  updateProxyPool,
  updateProxyPoolStatus,
  updateProxyStatus,
} from './api'
import { ProxyBatchImportDialog } from './components/proxy-batch-import-dialog'
import {
  ProxyBoundChannelsDialog,
  type BoundChannelsTarget,
} from './components/proxy-bound-channels-dialog'
import { ProxyEditorDialog } from './components/proxy-editor-dialog'
import { ProxyNodesPanel } from './components/proxy-nodes-panel'
import { ProxyPoolEditorDialog } from './components/proxy-pool-editor-dialog'
import { ProxyPoolsPanel } from './components/proxy-pools-panel'
import { ProxyQualityDialog } from './components/proxy-quality-dialog'
import { PROXY_QUERY_KEYS, PROXY_STATUS } from './constants'
import type {
  ProxyBatchImportInput,
  ProxyBatchImportResult,
  ProxyNode,
  ProxyPool,
  ProxyPoolUpsertInput,
  ProxyUpsertInput,
} from './types'

type ActiveTab = 'nodes' | 'pools'

const EMPTY_PROXIES: ProxyNode[] = []
const EMPTY_POOLS: ProxyPool[] = []

export function Proxies() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [activeTab, setActiveTab] = useState<ActiveTab>('nodes')
  const [proxyEditorOpen, setProxyEditorOpen] = useState(false)
  const [editingProxy, setEditingProxy] = useState<ProxyNode | null>(null)
  const [batchImportOpen, setBatchImportOpen] = useState(false)
  const [batchImportResult, setBatchImportResult] =
    useState<ProxyBatchImportResult | null>(null)

  const [poolEditorOpen, setPoolEditorOpen] = useState(false)
  const [editingPool, setEditingPool] = useState<ProxyPool | null>(null)

  const [qualityDialogProxyId, setQualityDialogProxyId] = useState<
    number | null
  >(null)
  const [boundChannelsTarget, setBoundChannelsTarget] =
    useState<BoundChannelsTarget | null>(null)

  const [pendingDeleteProxy, setPendingDeleteProxy] =
    useState<ProxyNode | null>(null)
  const [pendingDeletePool, setPendingDeletePool] = useState<ProxyPool | null>(
    null
  )

  const [testingProxyId, setTestingProxyId] = useState<number | null>(null)
  const [qualityCheckingProxyId, setQualityCheckingProxyId] = useState<
    number | null
  >(null)
  const [togglingProxyId, setTogglingProxyId] = useState<number | null>(null)
  const [togglingPoolId, setTogglingPoolId] = useState<number | null>(null)

  const proxiesQuery = useQuery({
    queryKey: PROXY_QUERY_KEYS.proxies,
    queryFn: ({ signal }) => getProxies(signal),
  })

  const poolsQuery = useQuery({
    queryKey: PROXY_QUERY_KEYS.pools,
    queryFn: ({ signal }) => getProxyPools(signal),
  })

  const proxies = proxiesQuery.data ?? EMPTY_PROXIES
  const pools = poolsQuery.data ?? EMPTY_POOLS

  const qualityDialogProxy = useMemo(
    () => proxies.find((item) => item.id === qualityDialogProxyId) ?? null,
    [proxies, qualityDialogProxyId]
  )

  const stats = useMemo(() => {
    let enabled = 0
    let healthy = 0
    let alerted = 0
    let latencySum = 0
    let latencyCount = 0

    for (const p of proxies) {
      if (p.status === PROXY_STATUS.ENABLED) enabled++
      if (p.health_status === 'healthy' && !p.is_expired) healthy++
      if (
        p.runtime?.cooling_down ||
        p.health_status === 'unhealthy' ||
        p.is_expired
      ) {
        alerted++
      }
      if (p.latency_ms > 0) {
        latencySum += p.latency_ms
        latencyCount++
      }
    }

    const activePools = pools.filter(
      (pool) => pool.status === PROXY_STATUS.ENABLED
    ).length
    const boundChannels =
      proxies.reduce((sum, p) => sum + p.channel_count, 0) +
      pools.reduce((sum, pool) => sum + pool.channel_count, 0)

    return {
      total: proxies.length,
      enabled,
      healthy,
      alerted,
      avgLatency: latencyCount > 0 ? Math.round(latencySum / latencyCount) : 0,
      activePools,
      totalPools: pools.length,
      boundChannels,
    }
  }, [proxies, pools])

  const delayedRefreshTimerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (delayedRefreshTimerRef.current !== null) {
        window.clearTimeout(delayedRefreshTimerRef.current)
      }
    }
  }, [])

  const scheduleDelayedProbeRefresh = () => {
    if (delayedRefreshTimerRef.current !== null) {
      window.clearTimeout(delayedRefreshTimerRef.current)
    }
    delayedRefreshTimerRef.current = window.setTimeout(() => {
      delayedRefreshTimerRef.current = null
      void queryClient.invalidateQueries({ queryKey: PROXY_QUERY_KEYS.proxies })
      void queryClient.invalidateQueries({ queryKey: PROXY_QUERY_KEYS.pools })
    }, 4500)
  }

  const invalidateAll = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: PROXY_QUERY_KEYS.proxies }),
      queryClient.invalidateQueries({ queryKey: PROXY_QUERY_KEYS.pools }),
      queryClient.invalidateQueries({ queryKey: PROXY_QUERY_KEYS.options }),
    ])
  }

  const saveProxyMutation = useMutation({
    mutationFn: async (vars: {
      payload: ProxyUpsertInput
      editingId: number | null
    }) => {
      if (vars.editingId !== null) {
        return updateProxy(vars.editingId, vars.payload)
      }
      return createProxy(vars.payload)
    },
    onSuccess: async (res, vars) => {
      if (!res.success) return
      toast.success(
        vars.editingId !== null
          ? t('Proxy node updated')
          : t('Proxy node created')
      )
      setProxyEditorOpen(false)
      setEditingProxy(null)
      await invalidateAll()
      scheduleDelayedProbeRefresh()
    },
  })

  const batchImportMutation = useMutation({
    mutationFn: (payload: ProxyBatchImportInput) => batchImportProxies(payload),
    onSuccess: async (res) => {
      if (!res.success || !res.data) return
      setBatchImportResult(res.data)
      toast.success(
        t('Imported {{created}} proxies ({{skipped}} skipped)', {
          created: res.data.created,
          skipped: res.data.skipped,
        })
      )
      await invalidateAll()
      if (res.data.created > 0) {
        scheduleDelayedProbeRefresh()
      }
    },
  })

  const toggleProxyStatusMutation = useMutation({
    mutationFn: (vars: { id: number; status: number }) =>
      updateProxyStatus(vars.id, vars.status),
    onMutate: (vars) => setTogglingProxyId(vars.id),
    onSuccess: async (res, vars) => {
      if (!res.success) return
      toast.success(
        vars.status === PROXY_STATUS.ENABLED
          ? t('Proxy node enabled')
          : t('Proxy node disabled')
      )
      await invalidateAll()
    },
    onSettled: () => setTogglingProxyId(null),
  })

  const deleteProxyMutation = useMutation({
    mutationFn: (id: number) => deleteProxy(id),
    onSuccess: async (res) => {
      if (!res.success) return
      toast.success(t('Proxy node deleted'))
      setPendingDeleteProxy(null)
      await invalidateAll()
    },
  })

  const testProxyMutation = useMutation({
    mutationFn: (id: number) => testProxy(id),
    onMutate: (id) => setTestingProxyId(id),
    onSuccess: async (res) => {
      if (!res.success || !res.data) return
      if (res.data.success) {
        toast.success(
          t('Connected: {{ip}} {{region}} ({{latency}}ms)', {
            ip: res.data.exit_ip,
            region: res.data.country_code ? `[${res.data.country_code}]` : '',
            latency: res.data.latency_ms,
          })
        )
      } else {
        toast.error(res.data.message || t('Proxy connectivity test failed'))
      }
      await invalidateAll()
    },
    onSettled: () => setTestingProxyId(null),
  })

  const qualityCheckMutation = useMutation({
    mutationFn: (id: number) => checkProxyQuality(id),
    onMutate: (id) => setQualityCheckingProxyId(id),
    onSuccess: async (res, id) => {
      if (!res.success || !res.data) return
      if (res.data.success) {
        toast.success(
          t('Quality Check: Grade {{grade}} ({{score}}/100)', {
            grade: res.data.grade,
            score: res.data.score,
          })
        )
      } else {
        toast.error(
          t('Quality check failed: proxy connectivity error (Grade {{grade}})', {
            grade: res.data.grade,
          })
        )
      }
      setQualityDialogProxyId(id)
      await invalidateAll()
    },
    onSettled: () => setQualityCheckingProxyId(null),
  })

  const batchTestMutation = useMutation({
    mutationFn: () => batchTestProxies(),
    onSuccess: async (res) => {
      if (!res.success || !res.data) return
      toast.success(
        t('Batch probe finished: {{ok}}/{{total}} healthy', {
          ok: res.data.succeeded,
          total: res.data.total,
        })
      )
      await invalidateAll()
    },
  })

  const resetProxyCooldownMutation = useMutation({
    mutationFn: (id: number) => resetProxyCooldown(id),
    onSuccess: async (res) => {
      if (!res.success) return
      toast.success(t('Proxy cooldown cleared'))
      await invalidateAll()
    },
  })

  const savePoolMutation = useMutation({
    mutationFn: async (vars: {
      payload: ProxyPoolUpsertInput
      editingId: number | null
    }) => {
      if (vars.editingId !== null) {
        return updateProxyPool(vars.editingId, vars.payload)
      }
      return createProxyPool(vars.payload)
    },
    onSuccess: async (res, vars) => {
      if (!res.success) return
      toast.success(
        vars.editingId !== null
          ? t('Proxy pool updated')
          : t('Proxy pool created')
      )
      setPoolEditorOpen(false)
      setEditingPool(null)
      await invalidateAll()
    },
  })

  const togglePoolStatusMutation = useMutation({
    mutationFn: (vars: { id: number; status: number }) =>
      updateProxyPoolStatus(vars.id, vars.status),
    onMutate: (vars) => setTogglingPoolId(vars.id),
    onSuccess: async (res, vars) => {
      if (!res.success) return
      toast.success(
        vars.status === PROXY_STATUS.ENABLED
          ? t('Proxy pool enabled')
          : t('Proxy pool disabled')
      )
      await invalidateAll()
    },
    onSettled: () => setTogglingPoolId(null),
  })

  const deletePoolMutation = useMutation({
    mutationFn: (id: number) => deleteProxyPool(id),
    onSuccess: async (res) => {
      if (!res.success) return
      toast.success(t('Proxy pool deleted'))
      setPendingDeletePool(null)
      await invalidateAll()
    },
  })

  const resetPoolCooldownMutation = useMutation({
    mutationFn: (id: number) => resetProxyPoolCooldowns(id),
    onSuccess: async (res) => {
      if (!res.success) return
      toast.success(t('All proxy cooldowns in pool cleared'))
      await invalidateAll()
    },
  })

  const isRefreshing = proxiesQuery.isFetching || poolsQuery.isFetching

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Proxy Pool')}</SectionPageLayout.Title>

      <SectionPageLayout.Actions>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={isRefreshing}
          onClick={() => void invalidateAll()}
        >
          <RefreshCw
            className={cn('mr-1.5 size-3.5', isRefreshing && 'animate-spin')}
          />
          {t('Refresh')}
        </Button>

        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={batchTestMutation.isPending || proxies.length === 0}
          onClick={() => batchTestMutation.mutate()}
        >
          <Activity
            className={cn(
              'mr-1.5 size-3.5',
              batchTestMutation.isPending && 'animate-pulse'
            )}
          />
          {t('Probe All')}
        </Button>

        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={() => {
            setBatchImportResult(null)
            setBatchImportOpen(true)
          }}
        >
          <Upload className='mr-1.5 size-3.5' />
          {t('Batch Import')}
        </Button>

        {activeTab === 'nodes' ? (
          <Button
            type='button'
            size='sm'
            onClick={() => {
              setEditingProxy(null)
              setProxyEditorOpen(true)
            }}
          >
            <Plus className='mr-1.5 size-4' />
            {t('Add Proxy')}
          </Button>
        ) : (
          <Button
            type='button'
            size='sm'
            onClick={() => {
              setEditingPool(null)
              setPoolEditorOpen(true)
            }}
          >
            <Plus className='mr-1.5 size-4' />
            {t('Create Pool')}
          </Button>
        )}
      </SectionPageLayout.Actions>

      <SectionPageLayout.Content>
        <div className='space-y-5'>
          {(proxiesQuery.isError || poolsQuery.isError) && (
            <div className='border-destructive/40 bg-destructive/10 text-destructive flex flex-wrap items-center justify-between gap-2 rounded-xl border px-4 py-3 text-sm'>
              <div className='flex items-center gap-2'>
                <AlertTriangle className='size-4 shrink-0' />
                <span>
                  {t('Failed to load proxy data. Please retry.')}
                </span>
              </div>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => void invalidateAll()}
              >
                {t('Retry')}
              </Button>
            </div>
          )}

          <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4'>
            <div className='bg-card flex items-center justify-between rounded-xl border p-4 shadow-xs'>
              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Proxy Nodes')}
                </div>
                <div className='mt-1 text-2xl font-bold tracking-tight'>
                  {stats.total}
                </div>
                <div className='text-muted-foreground mt-0.5 text-xs'>
                  {t('{{count}} enabled', { count: stats.enabled })}
                </div>
              </div>
              <div className='bg-primary/10 text-primary flex size-10 items-center justify-center rounded-lg'>
                <Globe className='size-5' />
              </div>
            </div>

            <div className='bg-card flex items-center justify-between rounded-xl border p-4 shadow-xs'>
              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Healthy Nodes')}
                </div>
                <div className='mt-1 text-2xl font-bold tracking-tight text-emerald-600 dark:text-emerald-400'>
                  {stats.healthy}
                </div>
                <div className='text-muted-foreground mt-0.5 text-xs'>
                  {stats.avgLatency > 0
                    ? t('Avg latency {{ms}} ms', { ms: stats.avgLatency })
                    : t('No latency data yet')}
                </div>
              </div>
              <div className='flex size-10 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'>
                <CheckCircle2 className='size-5' />
              </div>
            </div>

            <div className='bg-card flex items-center justify-between rounded-xl border p-4 shadow-xs'>
              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Cooling / Alerts')}
                </div>
                <div
                  className={cn(
                    'mt-1 text-2xl font-bold tracking-tight',
                    stats.alerted > 0
                      ? 'text-amber-600 dark:text-amber-400'
                      : 'text-foreground'
                  )}
                >
                  {stats.alerted}
                </div>
                <div className='text-muted-foreground mt-0.5 text-xs'>
                  {t('Cooling down, unhealthy, or expired')}
                </div>
              </div>
              <div className='flex size-10 items-center justify-center rounded-lg bg-amber-500/10 text-amber-600 dark:text-amber-400'>
                <AlertTriangle className='size-5' />
              </div>
            </div>

            <div className='bg-card flex items-center justify-between rounded-xl border p-4 shadow-xs'>
              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Proxy Pools')}
                </div>
                <div className='mt-1 text-2xl font-bold tracking-tight'>
                  {stats.activePools} / {stats.totalPools}
                </div>
                <div className='text-muted-foreground mt-0.5 text-xs'>
                  {t('{{count}} bound channels', { count: stats.boundChannels })}
                </div>
              </div>
              <div className='flex size-10 items-center justify-center rounded-lg bg-sky-500/10 text-sky-600 dark:text-sky-400'>
                <Layers className='size-5' />
              </div>
            </div>
          </div>

          <Tabs
            value={activeTab}
            onValueChange={(value) => setActiveTab(value as ActiveTab)}
          >
            <TabsList>
              <TabsTrigger value='nodes' className='gap-1.5'>
                <Globe className='size-3.5' />
                {t('Proxy Nodes')}
                <Badge variant='secondary' className='ml-1 px-1.5 py-0 text-[11px]'>
                  {proxies.length}
                </Badge>
              </TabsTrigger>
              <TabsTrigger value='pools' className='gap-1.5'>
                <Layers className='size-3.5' />
                {t('Proxy Pools')}
                <Badge variant='secondary' className='ml-1 px-1.5 py-0 text-[11px]'>
                  {pools.length}
                </Badge>
              </TabsTrigger>
            </TabsList>

            <TabsContent value='nodes' className='mt-4'>
              <ProxyNodesPanel
                proxies={proxies}
                loading={proxiesQuery.isLoading}
                testingId={testingProxyId}
                qualityCheckingId={qualityCheckingProxyId}
                togglingId={togglingProxyId}
                onEdit={(proxy) => {
                  setEditingProxy(proxy)
                  setProxyEditorOpen(true)
                }}
                onDelete={(proxy) => setPendingDeleteProxy(proxy)}
                onToggleStatus={(proxy, enabled) =>
                  toggleProxyStatusMutation.mutate({
                    id: proxy.id,
                    status: enabled
                      ? PROXY_STATUS.ENABLED
                      : PROXY_STATUS.DISABLED,
                  })
                }
                onTest={(proxy) => testProxyMutation.mutate(proxy.id)}
                onQualityCheck={(proxy) =>
                  qualityCheckMutation.mutate(proxy.id)
                }
                onOpenQualityDetail={(proxy) =>
                  setQualityDialogProxyId(proxy.id)
                }
                onResetCooldown={(proxy) =>
                  resetProxyCooldownMutation.mutate(proxy.id)
                }
                onShowChannels={(target) => setBoundChannelsTarget(target)}
              />
            </TabsContent>

            <TabsContent value='pools' className='mt-4'>
              <ProxyPoolsPanel
                pools={pools}
                loading={poolsQuery.isLoading}
                togglingId={togglingPoolId}
                onEdit={(pool) => {
                  setEditingPool(pool)
                  setPoolEditorOpen(true)
                }}
                onDelete={(pool) => setPendingDeletePool(pool)}
                onToggleStatus={(pool, enabled) =>
                  togglePoolStatusMutation.mutate({
                    id: pool.id,
                    status: enabled
                      ? PROXY_STATUS.ENABLED
                      : PROXY_STATUS.DISABLED,
                  })
                }
                onResetCooldowns={(pool) =>
                  resetPoolCooldownMutation.mutate(pool.id)
                }
                onShowChannels={(target) => setBoundChannelsTarget(target)}
              />
            </TabsContent>
          </Tabs>
        </div>

        <ProxyEditorDialog
          open={proxyEditorOpen}
          editingProxy={editingProxy}
          allProxies={proxies}
          submitting={saveProxyMutation.isPending}
          onOpenChange={(open) => {
            setProxyEditorOpen(open)
            if (!open) setEditingProxy(null)
          }}
          onSubmit={(payload, editingId) =>
            saveProxyMutation.mutate({ payload, editingId })
          }
        />

        <ProxyBatchImportDialog
          open={batchImportOpen}
          submitting={batchImportMutation.isPending}
          result={batchImportResult}
          onOpenChange={setBatchImportOpen}
          onSubmit={(payload) => batchImportMutation.mutate(payload)}
        />

        <ProxyPoolEditorDialog
          open={poolEditorOpen}
          editingPool={editingPool}
          allProxies={proxies}
          submitting={savePoolMutation.isPending}
          onOpenChange={(open) => {
            setPoolEditorOpen(open)
            if (!open) setEditingPool(null)
          }}
          onSubmit={(payload, editingId) =>
            savePoolMutation.mutate({ payload, editingId })
          }
        />

        <ProxyQualityDialog
          proxy={qualityDialogProxy}
          checking={
            qualityDialogProxy !== null &&
            qualityCheckingProxyId === qualityDialogProxy.id
          }
          onClose={() => setQualityDialogProxyId(null)}
          onRecheck={(proxy) => qualityCheckMutation.mutate(proxy.id)}
        />

        <ProxyBoundChannelsDialog
          target={boundChannelsTarget}
          onClose={() => setBoundChannelsTarget(null)}
        />

        <ConfirmDialog
          open={pendingDeleteProxy !== null}
          onOpenChange={(open) => {
            if (!open) setPendingDeleteProxy(null)
          }}
          destructive
          isLoading={deleteProxyMutation.isPending}
          title={t('Delete Proxy Node')}
          desc={t(
            'Are you sure you want to delete proxy "{{name}}"? Proxies still referenced by channels or proxy pools cannot be deleted.',
            { name: pendingDeleteProxy?.name ?? '' }
          )}
          confirmText={t('Delete')}
          handleConfirm={() => {
            if (pendingDeleteProxy) {
              deleteProxyMutation.mutate(pendingDeleteProxy.id)
            }
          }}
        />

        <ConfirmDialog
          open={pendingDeletePool !== null}
          onOpenChange={(open) => {
            if (!open) setPendingDeletePool(null)
          }}
          destructive
          isLoading={deletePoolMutation.isPending}
          title={t('Delete Proxy Pool')}
          desc={t(
            'Are you sure you want to delete proxy pool "{{name}}"? Pools still bound to channels cannot be deleted.',
            { name: pendingDeletePool?.name ?? '' }
          )}
          confirmText={t('Delete')}
          handleConfirm={() => {
            if (pendingDeletePool) {
              deletePoolMutation.mutate(pendingDeletePool.id)
            }
          }}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
