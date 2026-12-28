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
import { Plus, ShieldAlert, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'

import {
  PRESET_FAILOVER_STATUS_CODES,
  PROXY_POOL_STRATEGY_OPTIONS,
  PROXY_STATUS,
} from '../constants'
import type {
  ProxyNode,
  ProxyPool,
  ProxyPoolItemInput,
  ProxyPoolStrategy,
  ProxyPoolUpsertInput,
} from '../types'

interface ProxyPoolEditorDialogProps {
  open: boolean
  editingPool: ProxyPool | null
  allProxies: ProxyNode[]
  submitting: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (payload: ProxyPoolUpsertInput, editingId: number | null) => void
}

function parseStatusCodes(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter((s) => /^\d{3}$/.test(s))
}

export function ProxyPoolEditorDialog(props: ProxyPoolEditorDialogProps) {
  const { t } = useTranslation()
  const isEditing = props.editingPool !== null

  const [name, setName] = useState('')
  const [strategy, setStrategy] = useState<ProxyPoolStrategy>('round_robin')
  const [failoverEnabled, setFailoverEnabled] = useState(true)
  const [retryOnNetworkError, setRetryOnNetworkError] = useState(true)
  const [statusCodes, setStatusCodes] = useState<string[]>(['403', '429'])
  const [customStatusCode, setCustomStatusCode] = useState('')
  const [maxRetries, setMaxRetries] = useState('2')
  const [failureThreshold, setFailureThreshold] = useState('3')
  const [cooldownSeconds, setCooldownSeconds] = useState('60')
  const [remark, setRemark] = useState('')
  const [items, setItems] = useState<ProxyPoolItemInput[]>([])
  const [selectedAddProxyId, setSelectedAddProxyId] = useState<string>('')

  useEffect(() => {
    if (!props.open) return
    setCustomStatusCode('')
    setSelectedAddProxyId('')
    if (props.editingPool) {
      const pool = props.editingPool
      setName(pool.name)
      setStrategy(pool.strategy)
      setFailoverEnabled(pool.failover_enabled)
      setRetryOnNetworkError(pool.retry_on_network_error)
      setStatusCodes(parseStatusCodes(pool.failover_status_codes || ''))
      setMaxRetries(String(pool.max_retries))
      setFailureThreshold(String(pool.failure_threshold))
      setCooldownSeconds(String(pool.cooldown_seconds))
      setRemark(pool.remark || '')
      setItems(
        (pool.items ?? []).map((it) => ({
          proxy_id: it.proxy_id,
          weight: it.weight || 1,
          priority: it.priority || 0,
          enabled: it.enabled,
        }))
      )
    } else {
      setName('')
      setStrategy('round_robin')
      setFailoverEnabled(true)
      setRetryOnNetworkError(true)
      setStatusCodes(['403', '429'])
      setMaxRetries('2')
      setFailureThreshold('3')
      setCooldownSeconds('60')
      setRemark('')
      setItems([])
    }
  }, [props.open, props.editingPool])

  const proxiesById = useMemo(() => {
    const map = new Map<number, ProxyNode>()
    for (const p of props.allProxies) {
      map.set(p.id, p)
    }
    return map
  }, [props.allProxies])

  const selectedIds = useMemo(
    () => new Set(items.map((item) => item.proxy_id)),
    [items]
  )

  const availableProxies = useMemo(
    () => props.allProxies.filter((p) => !selectedIds.has(p.id)),
    [props.allProxies, selectedIds]
  )

  const toggleStatusCode = (code: string) => {
    setStatusCodes((prev) =>
      prev.includes(code)
        ? prev.filter((item) => item !== code)
        : [...prev, code].sort()
    )
  }

  const handleAddCustomStatusCode = () => {
    const trimmed = customStatusCode.trim()
    const num = Number(trimmed)
    if (!Number.isInteger(num) || num < 400 || num > 599) {
      toast.error(t('Enter a valid HTTP error status code (400-599)'))
      return
    }
    const normalized = String(num)
    if (!statusCodes.includes(normalized)) {
      setStatusCodes((prev) => [...prev, normalized].sort())
    }
    setCustomStatusCode('')
  }

  const handleAddMember = () => {
    const id = Number(selectedAddProxyId)
    if (!id) return
    const proxy = proxiesById.get(id)
    setItems((prev) => [
      ...prev,
      {
        proxy_id: id,
        weight: proxy?.weight || 1,
        priority: prev.length === 0 ? 10 : Math.max(0, 10 - prev.length),
        enabled: true,
      },
    ])
    setSelectedAddProxyId('')
  }

  const handleAddAllEnabled = () => {
    const toAdd = availableProxies.filter(
      (p) => p.status === PROXY_STATUS.ENABLED && !p.is_expired
    )
    if (toAdd.length === 0) return
    setItems((prev) => [
      ...prev,
      ...toAdd.map((p) => ({
        proxy_id: p.id,
        weight: p.weight || 1,
        priority: 0,
        enabled: true,
      })),
    ])
  }

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!name.trim()) {
      toast.error(t('Proxy pool name is required'))
      return
    }
    const maxRetriesNum = Number(maxRetries)
    const thresholdNum = Number(failureThreshold)
    const cooldownNum = Number(cooldownSeconds)

    if (!Number.isInteger(maxRetriesNum) || maxRetriesNum < 0 || maxRetriesNum > 5) {
      toast.error(t('Max retries must be between 0 and 5'))
      return
    }
    if (!Number.isInteger(thresholdNum) || thresholdNum < 1 || thresholdNum > 20) {
      toast.error(t('Failure threshold must be between 1 and 20'))
      return
    }
    if (!Number.isInteger(cooldownNum) || cooldownNum < 5 || cooldownNum > 86400) {
      toast.error(t('Cooldown seconds must be between 5 and 86400'))
      return
    }

    props.onSubmit(
      {
        name: name.trim(),
        strategy,
        status: props.editingPool
          ? props.editingPool.status
          : PROXY_STATUS.ENABLED,
        failover_enabled: failoverEnabled,
        retry_on_network_error: retryOnNetworkError,
        failover_status_codes: statusCodes.join(','),
        max_retries: maxRetriesNum,
        failure_threshold: thresholdNum,
        cooldown_seconds: cooldownNum,
        remark: remark.trim(),
        items,
      },
      props.editingPool ? props.editingPool.id : null
    )
  }

  const selectedStrategyMeta = PROXY_POOL_STRATEGY_OPTIONS.find(
    (opt) => opt.value === strategy
  )
  const selectedAddProxy = availableProxies.find(
    (p) => String(p.id) === selectedAddProxyId
  )

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='max-h-[92vh] overflow-y-auto sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>
            {isEditing ? t('Edit Proxy Pool') : t('Create Proxy Pool')}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Group proxy nodes with a load-balancing strategy, automatic failover triggers, and cooldown protection.'
            )}
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className='space-y-5'>
          <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
            <div className='space-y-1.5'>
              <Label htmlFor='pool-name'>{t('Pool Name')}</Label>
              <Input
                id='pool-name'
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('e.g. Gemini Non-US Pool')}
                required
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='pool-strategy'>{t('Routing Strategy')}</Label>
              <Select
                value={strategy}
                onValueChange={(val) => {
                  if (val) setStrategy(val as ProxyPoolStrategy)
                }}
              >
                <SelectTrigger id='pool-strategy' className='w-full'>
                  <span className='truncate'>
                    {selectedStrategyMeta
                      ? t(selectedStrategyMeta.labelKey)
                      : strategy}
                  </span>
                </SelectTrigger>
                <SelectContent>
                  {PROXY_POOL_STRATEGY_OPTIONS.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {t(opt.labelKey)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {selectedStrategyMeta && (
                <p className='text-muted-foreground text-xs'>
                  {t(selectedStrategyMeta.descriptionKey)}
                </p>
              )}
            </div>

            <div className='space-y-1.5 sm:col-span-2'>
              <Label htmlFor='pool-remark'>{t('Remark')}</Label>
              <Input
                id='pool-remark'
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                placeholder={t('Optional description for this proxy pool')}
              />
            </div>
          </div>

          <div className='bg-muted/30 space-y-4 rounded-xl border p-4'>
            <div className='flex items-center justify-between gap-2'>
              <div className='flex items-center gap-2'>
                <ShieldAlert className='text-primary size-4' />
                <div>
                  <div className='text-sm font-medium'>
                    {t('Automatic Failover & Circuit Breaker')}
                  </div>
                  <div className='text-muted-foreground text-xs'>
                    {t(
                      'Automatically switch to the next healthy proxy on failure and temporarily cool down troubled nodes.'
                    )}
                  </div>
                </div>
              </div>
              <Switch
                checked={failoverEnabled}
                onCheckedChange={(checked) =>
                  setFailoverEnabled(Boolean(checked))
                }
              />
            </div>

            {failoverEnabled && (
              <div className='space-y-3.5 border-t pt-3.5'>
                <div className='flex items-center justify-between'>
                  <div>
                    <div className='text-xs font-medium'>
                      {t('Retry on Network / Proxy Connection Error')}
                    </div>
                    <div className='text-muted-foreground text-[11px]'>
                      {t('Switch proxy on timeouts, resets, or proxy dial failures')}
                    </div>
                  </div>
                  <Switch
                    size='sm'
                    checked={retryOnNetworkError}
                    onCheckedChange={(checked) =>
                      setRetryOnNetworkError(Boolean(checked))
                    }
                  />
                </div>

                <div className='space-y-2'>
                  <Label className='text-xs'>
                    {t('Trigger Failover on Upstream HTTP Status Codes')}
                  </Label>
                  <div className='flex flex-wrap gap-1.5'>
                    {PRESET_FAILOVER_STATUS_CODES.map((preset) => {
                      const active = statusCodes.includes(preset.code)
                      return (
                        <button
                          key={preset.code}
                          type='button'
                          onClick={() => toggleStatusCode(preset.code)}
                          className={cn(
                            'rounded-md border px-2.5 py-1 text-xs font-medium transition-colors',
                            active
                              ? 'border-primary bg-primary/10 text-primary'
                              : 'border-border bg-background text-muted-foreground hover:bg-muted'
                          )}
                        >
                          {t(preset.labelKey)}
                        </button>
                      )
                    })}
                  </div>

                  {statusCodes.some(
                    (code) =>
                      !PRESET_FAILOVER_STATUS_CODES.some((p) => p.code === code)
                  ) && (
                    <div className='flex flex-wrap gap-1.5 pt-1'>
                      {statusCodes
                        .filter(
                          (code) =>
                            !PRESET_FAILOVER_STATUS_CODES.some(
                              (p) => p.code === code
                            )
                        )
                        .map((code) => (
                          <Badge
                            key={code}
                            variant='secondary'
                            className='cursor-pointer gap-1 font-mono text-xs'
                            onClick={() => toggleStatusCode(code)}
                          >
                            HTTP {code} ×
                          </Badge>
                        ))}
                    </div>
                  )}

                  <div className='flex max-w-xs gap-2 pt-1'>
                    <Input
                      value={customStatusCode}
                      onChange={(e) => setCustomStatusCode(e.target.value)}
                      placeholder={t('Custom code, e.g. 451')}
                      className='h-8 font-mono text-xs'
                    />
                    <Button
                      type='button'
                      size='sm'
                      variant='outline'
                      onClick={handleAddCustomStatusCode}
                    >
                      {t('Add')}
                    </Button>
                  </div>
                </div>

                <div className='grid grid-cols-1 gap-3 sm:grid-cols-3'>
                  <div className='space-y-1'>
                    <Label htmlFor='pool-max-retries' className='text-xs'>
                      {t('Max Failover Retries')}
                    </Label>
                    <Input
                      id='pool-max-retries'
                      type='number'
                      min={0}
                      max={5}
                      value={maxRetries}
                      onChange={(e) => setMaxRetries(e.target.value)}
                    />
                  </div>
                  <div className='space-y-1'>
                    <Label htmlFor='pool-failure-threshold' className='text-xs'>
                      {t('Cooldown Failure Threshold')}
                    </Label>
                    <Input
                      id='pool-failure-threshold'
                      type='number'
                      min={1}
                      max={20}
                      value={failureThreshold}
                      onChange={(e) => setFailureThreshold(e.target.value)}
                    />
                  </div>
                  <div className='space-y-1'>
                    <Label htmlFor='pool-cooldown-seconds' className='text-xs'>
                      {t('Cooldown Duration (sec)')}
                    </Label>
                    <Input
                      id='pool-cooldown-seconds'
                      type='number'
                      min={5}
                      max={86400}
                      value={cooldownSeconds}
                      onChange={(e) => setCooldownSeconds(e.target.value)}
                    />
                  </div>
                </div>
              </div>
            )}
          </div>

          <div className='space-y-3'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <Label className='text-sm font-medium'>
                {t('Member Proxies')} ({items.length})
              </Label>
              {availableProxies.length > 0 && (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  onClick={handleAddAllEnabled}
                >
                  <Plus className='mr-1 size-3.5' />
                  {t('Add All Enabled')}
                </Button>
              )}
            </div>

            <div className='flex gap-2'>
              <Select
                value={selectedAddProxyId || undefined}
                onValueChange={(val) => {
                  if (val) setSelectedAddProxyId(val)
                }}
              >
                <SelectTrigger className='flex-1'>
                  <span className='truncate'>
                    {selectedAddProxy
                      ? `${selectedAddProxy.name}${selectedAddProxy.country_code ? ` [${selectedAddProxy.country_code}]` : ''}${selectedAddProxy.latency_ms > 0 ? ` · ${selectedAddProxy.latency_ms}ms` : ''}`
                      : t('Select a proxy node to add...')}
                  </span>
                </SelectTrigger>
                <SelectContent>
                  {availableProxies.map((p) => (
                    <SelectItem key={p.id} value={String(p.id)}>
                      {p.name}
                      {p.country_code ? ` [${p.country_code}]` : ''}
                      {p.latency_ms > 0 ? ` · ${p.latency_ms}ms` : ''} ({p.host}:
                      {p.port})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                type='button'
                variant='secondary'
                disabled={!selectedAddProxyId}
                onClick={handleAddMember}
              >
                <Plus className='mr-1 size-4' />
                {t('Add')}
              </Button>
            </div>

            {items.length === 0 ? (
              <div className='text-muted-foreground rounded-lg border border-dashed py-6 text-center text-xs'>
                {t('No proxy nodes added to this pool yet.')}
              </div>
            ) : (
              <div className='divide-y overflow-hidden rounded-lg border'>
                {items.map((item, idx) => {
                  const node = proxiesById.get(item.proxy_id)
                  return (
                    <div
                      key={item.proxy_id}
                      className='flex flex-wrap items-center gap-2.5 px-3 py-2 text-xs'
                    >
                      <Switch
                        size='sm'
                        checked={item.enabled}
                        onCheckedChange={(checked) => {
                          setItems((prev) =>
                            prev.map((row, i) =>
                              i === idx
                                ? { ...row, enabled: Boolean(checked) }
                                : row
                            )
                          )
                        }}
                      />

                      <div className='min-w-[140px] flex-1'>
                        <div className='flex items-center gap-1.5 font-medium'>
                          <span>{node?.name ?? `#${item.proxy_id}`}</span>
                          {node?.country_code && (
                            <Badge
                              variant='secondary'
                              className='px-1 py-0 font-mono text-[10px]'
                            >
                              {node.country_code}
                            </Badge>
                          )}
                          {node && node.latency_ms > 0 && (
                            <span className='text-muted-foreground font-mono text-[10px]'>
                              {node.latency_ms}ms
                            </span>
                          )}
                        </div>
                        {node && (
                          <div className='text-muted-foreground font-mono text-[11px]'>
                            {node.protocol}://{node.host}:{node.port}
                          </div>
                        )}
                      </div>

                      <div className='flex items-center gap-2'>
                        <label className='flex items-center gap-1'>
                          <span className='text-muted-foreground'>
                            {t('Weight')}
                          </span>
                          <Input
                            type='number'
                            min={1}
                            max={1000}
                            value={item.weight}
                            onChange={(e) => {
                              const w = Math.max(1, Number(e.target.value) || 1)
                              setItems((prev) =>
                                prev.map((row, i) =>
                                  i === idx ? { ...row, weight: w } : row
                                )
                              )
                            }}
                            className='h-7 w-16 px-2 text-xs'
                          />
                        </label>

                        <label className='flex items-center gap-1'>
                          <span className='text-muted-foreground'>
                            {t('Priority')}
                          </span>
                          <Input
                            type='number'
                            value={item.priority}
                            onChange={(e) => {
                              const pr = Number(e.target.value) || 0
                              setItems((prev) =>
                                prev.map((row, i) =>
                                  i === idx ? { ...row, priority: pr } : row
                                )
                              )
                            }}
                            className='h-7 w-16 px-2 text-xs'
                          />
                        </label>

                        <Button
                          type='button'
                          variant='ghost'
                          size='icon-xs'
                          className='text-destructive hover:text-destructive'
                          onClick={() =>
                            setItems((prev) => prev.filter((_, i) => i !== idx))
                          }
                        >
                          <Trash2 className='size-3.5' />
                        </Button>
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
          </div>

          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => props.onOpenChange(false)}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' disabled={props.submitting}>
              {isEditing ? t('Save Changes') : t('Create Proxy Pool')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
