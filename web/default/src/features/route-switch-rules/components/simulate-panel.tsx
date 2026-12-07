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
import { useMutation } from '@tanstack/react-query'
import { ArrowRight, Loader2, Play, ShieldAlert } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'

import { simulateRouteSwitchRule } from '../api'
import {
  MODE_OPTIONS,
  REQUEST_TYPE_OPTIONS,
  RESTORE_MINUTES_MAX,
  RESTORE_MINUTES_MIN,
  SIMULATE_REQUEST_TYPE_OPTIONS,
  THRESHOLD_MAX,
  THRESHOLD_MIN,
  WINDOW_SECONDS_MAX,
  WINDOW_SECONDS_MIN,
  getRequestTypeShortLabelKey,
} from '../constants'
import {
  clampNumber,
  createDefaultRuleFormValues,
  getLinesForSlot,
  getSimulationMaxRange,
  ruleToFormValues,
} from '../lib/rule-form'
import type {
  RouteSwitchChannelOption,
  RouteSwitchLineOption,
  RouteSwitchMode,
  RouteSwitchOptions,
  RouteSwitchRequestType,
  RouteSwitchRule,
  RouteSwitchRuleInput,
  RouteSwitchSimulateRequestType,
  RouteSwitchSimulateResult,
  RouteSwitchSlotOption,
} from '../types'
import { SourceLineSelect } from './source-line-select'
import {
  BackendSimulateVerdict,
  ThresholdCountControl,
  ThresholdProgressBar,
} from './threshold-meter'

const EMPTY_CHANNELS: RouteSwitchChannelOption[] = []
const EMPTY_SLOTS: RouteSwitchSlotOption[] = []
const EMPTY_LINES: RouteSwitchLineOption[] = []

type SimulateSourceMode = 'saved' | 'draft'

type SimulatePanelProps = {
  rules: RouteSwitchRule[]
  options: RouteSwitchOptions | undefined
  selectedRuleId: number | null
  initialRequestType: RouteSwitchSimulateRequestType
  initialCount: number
  onSelectRuleId: (ruleId: number) => void
  onCreateRule: () => void
}

export function SimulatePanel(props: SimulatePanelProps) {
  const { t } = useTranslation()
  const channels = props.options?.channels ?? EMPTY_CHANNELS
  const slots = props.options?.slots ?? EMPTY_SLOTS
  const allLines = props.options?.lines ?? EMPTY_LINES

  const [sourceMode, setSourceMode] = useState<SimulateSourceMode>(() =>
    props.rules.length > 0 ? 'saved' : 'draft'
  )
  const [reqType, setReqType] = useState<RouteSwitchSimulateRequestType>(
    props.initialRequestType
  )
  const [count, setCount] = useState<number>(props.initialCount)
  const [draft, setDraft] = useState<RouteSwitchRuleInput>(() => {
    const initialRule =
      props.rules.find((r) => r.id === props.selectedRuleId) ?? props.rules[0]
    if (initialRule) {
      return ruleToFormValues(initialRule)
    }
    return {
      ...createDefaultRuleFormValues(props.options),
      name: 'Draft simulation',
      enabled: true,
    }
  })
  const [result, setResult] = useState<RouteSwitchSimulateResult | null>(null)

  // Sync when user clicks "Simulate" on a specific rule card
  useEffect(() => {
    setReqType(props.initialRequestType)
    setCount(props.initialCount)
    setResult(null)
    if (props.selectedRuleId !== null) {
      setSourceMode('saved')
    }
  }, [props.initialCount, props.initialRequestType, props.selectedRuleId])

  // Hydrate draft defaults once options load
  useEffect(() => {
    if (!props.options) return
    setDraft((prev) => {
      if (prev.route_slot_id > 0) return prev
      const defaults = createDefaultRuleFormValues(props.options)
      return {
        ...prev,
        source_line_id: defaults.source_line_id,
        route_slot_id: defaults.route_slot_id,
        target_line_id: defaults.target_line_id,
      }
    })
  }, [props.options])

  const selectedRule = useMemo(() => {
    if (props.rules.length === 0) return null
    return (
      props.rules.find((rule) => rule.id === props.selectedRuleId) ??
      props.rules[0] ??
      null
    )
  }, [props.rules, props.selectedRuleId])

  const draftLines = useMemo(
    () => getLinesForSlot(allLines, draft.route_slot_id),
    [allLines, draft.route_slot_id]
  )

  const draftTargets = draftLines.filter(
    (line) => line.id !== draft.source_line_id
  )

  const effectiveSource: SimulateSourceMode =
    sourceMode === 'saved' && selectedRule ? 'saved' : 'draft'

  const activeConfig = useMemo(() => {
    if (effectiveSource === 'saved' && selectedRule) {
      return {
        name: selectedRule.name,
        sourceName:
          selectedRule.source_line_id > 0
            ? selectedRule.source_line_name || `#${selectedRule.source_line_id}`
            : selectedRule.channel_name || `#${selectedRule.channel_id}`,
        lockOnSwitch: selectedRule.lock_on_switch,
        slotName: selectedRule.slot_name || `#${selectedRule.route_slot_id}`,
        targetLineName:
          selectedRule.target_line_name || `#${selectedRule.target_line_id}`,
        requestType: selectedRule.request_type,
        windowSeconds: selectedRule.window_seconds,
        threshold: selectedRule.threshold,
        mode: selectedRule.mode,
        restoreMinutes: selectedRule.restore_minutes,
        enabled: selectedRule.enabled,
      }
    }
    const sourceName =
      draft.channel_id > 0
        ? channels.find((c) => c.id === draft.channel_id)?.name ||
          `#${draft.channel_id}`
        : draftLines.find((line) => line.id === draft.source_line_id)?.name ||
          t('Not selected')
    const slotName =
      slots.find((s) => s.id === draft.route_slot_id)?.name ??
      (draft.route_slot_id > 0 ? `#${draft.route_slot_id}` : t('Not selected'))
    const targetLineName =
      draftLines.find((l) => l.id === draft.target_line_id)?.name ??
      (draft.target_line_id > 0
        ? `#${draft.target_line_id}`
        : t('Not selected'))
    return {
      name: draft.name || t('Draft rule'),
      sourceName,
      lockOnSwitch: draft.lock_on_switch,
      slotName,
      targetLineName,
      requestType: draft.request_type,
      windowSeconds: clampNumber(
        draft.window_seconds,
        WINDOW_SECONDS_MIN,
        WINDOW_SECONDS_MAX
      ),
      threshold: clampNumber(draft.threshold, THRESHOLD_MIN, THRESHOLD_MAX),
      mode: draft.mode,
      restoreMinutes: clampNumber(
        draft.restore_minutes,
        RESTORE_MINUTES_MIN,
        RESTORE_MINUTES_MAX
      ),
      enabled: draft.enabled,
    }
  }, [channels, draft, draftLines, effectiveSource, selectedRule, slots, t])

  const maxRange = getSimulationMaxRange(activeConfig.threshold)
  const clampedCount = clampNumber(count, 0, maxRange)
  const missCount = Math.max(0, activeConfig.threshold - 1)
  const burstCount = Math.min(maxRange, activeConfig.threshold + 6)

  const simulateMutation = useMutation({
    mutationFn: simulateRouteSwitchRule,
    onSuccess: (res) => {
      if (res.success && res.data) {
        setResult(res.data)
      }
    },
  })

  const clearResult = () => {
    if (result !== null) setResult(null)
  }

  const handleRunSimulation = () => {
    if (effectiveSource === 'saved' && selectedRule) {
      simulateMutation.mutate({
        rule_id: selectedRule.id,
        count: clampedCount,
        request_type: reqType,
      })
      return
    }
    simulateMutation.mutate({
      rule: {
        ...draft,
        name: draft.name.trim() || t('Draft rule'),
        window_seconds: activeConfig.windowSeconds,
        threshold: activeConfig.threshold,
        restore_minutes: activeConfig.restoreMinutes,
      },
      count: clampedCount,
      request_type: reqType,
    })
  }

  const typeMatches =
    activeConfig.requestType === 'all' || activeConfig.requestType === reqType
  const countMatches = clampedCount >= activeConfig.threshold
  const previewMatched = activeConfig.enabled && typeMatches && countMatches

  const canRunBackend =
    effectiveSource === 'saved'
      ? selectedRule !== null
      : (draft.source_line_id > 0 || draft.channel_id > 0) &&
        draft.route_slot_id > 0 &&
        draft.target_line_id > 0 &&
        draft.source_line_id !== draft.target_line_id

  let previewBadgeClass = 'border-border bg-muted text-muted-foreground'
  let previewBadgeLabel = t('Preview: No match')
  if (previewMatched && activeConfig.mode === 'auto') {
    previewBadgeClass = 'border-success/30 bg-success/10 text-success'
    previewBadgeLabel = t('Preview: Would switch')
  } else if (previewMatched) {
    previewBadgeClass = 'border-warning/30 bg-warning/10 text-warning'
    previewBadgeLabel = t('Preview: Observe only')
  }

  let afterLabel = t('Simulated routing for new requests')
  let afterLine = t('Original manual route (unchanged)')
  let afterSub = t('No route slot override occurs')

  if (previewMatched && activeConfig.mode === 'auto') {
    afterLabel = t('Routing after auto-switch (override)')
    afterLine = activeConfig.targetLineName
    afterSub =
      activeConfig.restoreMinutes === 0
        ? t('No automatic restore')
        : t(
            'Applies only to "{{slot}}" · Auto-restores after {{minutes}} min or manually anytime',
            {
              slot: activeConfig.slotName,
              minutes: activeConfig.restoreMinutes,
            }
          )
  } else if (previewMatched && activeConfig.mode === 'observe') {
    afterLabel = t('Routing after match (observe mode)')
    afterLine = t('Original manual route (kept)')
    afterSub = t('Target line "{{line}}" is recorded only and not applied', {
      line: activeConfig.targetLineName,
    })
  }

  return (
    <div className='flex flex-col gap-4'>
      {/* Explicit dry-run notice */}
      <div className='bg-muted/60 text-muted-foreground flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-xs leading-relaxed'>
        <ShieldAlert
          className='text-foreground mt-0.5 size-4 shrink-0'
          aria-hidden='true'
        />
        <span>
          <strong className='text-foreground font-semibold'>
            {t('Pure dry-run simulation:')}
          </strong>{' '}
          {t(
            'Calls the backend rule evaluation engine using a saved rule or custom draft. No production switch records are created and no token routes are changed.'
          )}
        </span>
      </div>

      {/* Source mode toggle */}
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <ToggleGroup
          value={[effectiveSource]}
          variant='outline'
          size='sm'
          onValueChange={(values) => {
            const next = values[0] as SimulateSourceMode | undefined
            if (!next) return
            if (next === 'draft' && selectedRule && sourceMode === 'saved') {
              setDraft(ruleToFormValues(selectedRule))
            }
            setSourceMode(next)
            clearResult()
          }}
        >
          <ToggleGroupItem value='saved' disabled={props.rules.length === 0}>
            {t('Saved rule')}
          </ToggleGroupItem>
          <ToggleGroupItem value='draft'>{t('Custom draft')}</ToggleGroupItem>
        </ToggleGroup>

        {props.rules.length === 0 && (
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={props.onCreateRule}
          >
            {t('Create your first rule')}
          </Button>
        )}
      </div>

      {/* Saved rule selector OR Custom draft form */}
      {effectiveSource === 'saved' && selectedRule ? (
        <div className='grid grid-cols-1 gap-3 md:grid-cols-2'>
          <Field>
            <FieldLabel htmlFor='sim-saved-rule'>
              {t('Rule to simulate')}
            </FieldLabel>
            <Select
              value={String(selectedRule.id)}
              onValueChange={(value) => {
                if (!value) return
                const nextId = Number(value)
                props.onSelectRuleId(nextId)
                const nextRule = props.rules.find((r) => r.id === nextId)
                if (nextRule) {
                  setCount(nextRule.threshold)
                  if (
                    nextRule.request_type === 'stream' ||
                    nextRule.request_type === 'non_stream'
                  ) {
                    setReqType(nextRule.request_type)
                  }
                }
                clearResult()
              }}
            >
              <SelectTrigger id='sim-saved-rule' className='w-full'>
                <span
                  data-slot='select-value'
                  className='flex flex-1 truncate text-left'
                >
                  {selectedRule.name} (
                  {selectedRule.mode === 'auto'
                    ? t('Auto switch')
                    : t('Observe only')}
                  {selectedRule.enabled ? '' : ` · ${t('Disabled')}`})
                </span>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {props.rules.map((rule) => (
                    <SelectItem key={rule.id} value={String(rule.id)}>
                      <span className='truncate'>{rule.name}</span>
                      <span className='text-muted-foreground ml-auto text-xs'>
                        {rule.mode === 'auto'
                          ? t('Auto switch')
                          : t('Observe only')}
                        {rule.enabled ? '' : ` · ${t('Disabled')}`}
                      </span>
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>

          <Field>
            <FieldLabel>{t('Simulated request type')}</FieldLabel>
            <ToggleGroup
              value={[reqType]}
              variant='outline'
              className='w-full'
              onValueChange={(values) => {
                const next = values[0] as
                  | RouteSwitchSimulateRequestType
                  | undefined
                if (next) {
                  setReqType(next)
                  clearResult()
                }
              }}
            >
              {SIMULATE_REQUEST_TYPE_OPTIONS.map((option) => (
                <ToggleGroupItem
                  key={option.value}
                  value={option.value}
                  className='flex-1'
                >
                  {t(option.labelKey)}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </Field>
        </div>
      ) : (
        <div className='bg-card grid grid-cols-1 gap-3 rounded-xl border p-3.5 md:grid-cols-3'>
          <Field>
            <FieldLabel htmlFor='sim-draft-slot'>{t('Route slot')}</FieldLabel>
            <Select
              value={
                draft.route_slot_id > 0
                  ? String(draft.route_slot_id)
                  : undefined
              }
              onValueChange={(value) => {
                if (!value) return
                const nextSlotId = Number(value)
                const nextLines = getLinesForSlot(allLines, nextSlotId)
                setDraft((prev) => ({
                  ...prev,
                  route_slot_id: nextSlotId,
                  channel_id: 0,
                  source_line_id: nextLines[0]?.id ?? 0,
                  target_line_id: nextLines[1]?.id ?? 0,
                }))
                clearResult()
              }}
            >
              <SelectTrigger id='sim-draft-slot' className='w-full'>
                <span
                  data-slot='select-value'
                  className='flex flex-1 truncate text-left'
                >
                  {activeConfig.slotName}
                </span>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {slots.map((slot) => (
                    <SelectItem key={slot.id} value={String(slot.id)}>
                      {slot.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>

          <Field>
            <FieldLabel htmlFor='sim-draft-source-line'>
              {t('Source route line')}
            </FieldLabel>
            <SourceLineSelect
              id='sim-draft-source-line'
              lines={draftLines}
              sourceLineId={draft.source_line_id}
              legacySelected={draft.channel_id > 0}
              legacyChannel={
                draft.channel_id > 0
                  ? { id: draft.channel_id, name: activeConfig.sourceName }
                  : undefined
              }
              onChange={(lineId, channelId) => {
                setDraft((prev) => ({
                  ...prev,
                  channel_id: channelId,
                  source_line_id: lineId,
                  target_line_id:
                    lineId === prev.target_line_id
                      ? (draftLines.find((line) => line.id !== lineId)?.id ?? 0)
                      : prev.target_line_id,
                }))
                clearResult()
              }}
            />
          </Field>

          <Field>
            <FieldLabel htmlFor='sim-draft-line'>
              {t('Target route line')}
            </FieldLabel>
            <Select
              value={
                draft.target_line_id > 0
                  ? String(draft.target_line_id)
                  : undefined
              }
              disabled={draftTargets.length === 0}
              onValueChange={(value) => {
                if (!value) return
                setDraft((prev) => ({ ...prev, target_line_id: Number(value) }))
                clearResult()
              }}
            >
              <SelectTrigger id='sim-draft-line' className='w-full'>
                <span
                  data-slot='select-value'
                  className='flex flex-1 truncate text-left'
                >
                  {draftTargets.length === 0
                    ? t('No alternative route lines in this slot')
                    : activeConfig.targetLineName}
                </span>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {draftTargets.map((line) => (
                    <SelectItem key={line.id} value={String(line.id)}>
                      {line.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>

          <Field>
            <FieldLabel htmlFor='sim-draft-req-type'>
              {t('Rule request type')}
            </FieldLabel>
            <Select
              value={draft.request_type}
              onValueChange={(value) => {
                if (!value) return
                setDraft((prev) => ({
                  ...prev,
                  request_type: value as RouteSwitchRequestType,
                }))
                clearResult()
              }}
            >
              <SelectTrigger id='sim-draft-req-type' className='w-full'>
                <span
                  data-slot='select-value'
                  className='flex flex-1 truncate text-left'
                >
                  {t(getRequestTypeShortLabelKey(draft.request_type))}
                </span>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {REQUEST_TYPE_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {t(option.labelKey)}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>

          <Field>
            <FieldLabel htmlFor='sim-draft-threshold'>
              {t('Trigger threshold')}
            </FieldLabel>
            <Input
              id='sim-draft-threshold'
              type='number'
              min={THRESHOLD_MIN}
              max={THRESHOLD_MAX}
              value={draft.threshold}
              className='tabular-nums'
              onChange={(event) => {
                const next = Number(event.target.value)
                setDraft((prev) => ({
                  ...prev,
                  threshold: Number.isFinite(next) ? next : THRESHOLD_MIN,
                }))
                clearResult()
              }}
            />
          </Field>

          <Field>
            <FieldLabel htmlFor='sim-draft-mode'>
              {t('Execution mode')}
            </FieldLabel>
            <Select
              value={draft.mode}
              onValueChange={(value) => {
                if (!value) return
                setDraft((prev) => ({
                  ...prev,
                  mode: value as RouteSwitchMode,
                }))
                clearResult()
              }}
            >
              <SelectTrigger id='sim-draft-mode' className='w-full'>
                <span
                  data-slot='select-value'
                  className='flex flex-1 truncate text-left'
                >
                  {draft.mode === 'auto' ? t('Auto switch') : t('Observe only')}
                </span>
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {MODE_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {t(option.labelKey)}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>

          <Field>
            <FieldLabel>{t('Simulated request type')}</FieldLabel>
            <ToggleGroup
              value={[reqType]}
              variant='outline'
              className='w-full'
              onValueChange={(values) => {
                const next = values[0] as
                  | RouteSwitchSimulateRequestType
                  | undefined
                if (next) {
                  setReqType(next)
                  clearResult()
                }
              }}
            >
              {SIMULATE_REQUEST_TYPE_OPTIONS.map((option) => (
                <ToggleGroupItem
                  key={option.value}
                  value={option.value}
                  className='flex-1'
                >
                  {t(option.labelKey)}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </Field>

          <Field>
            <FieldLabel htmlFor='sim-draft-window'>
              {t('Time window (sec)')}
            </FieldLabel>
            <Input
              id='sim-draft-window'
              type='number'
              min={WINDOW_SECONDS_MIN}
              max={WINDOW_SECONDS_MAX}
              value={draft.window_seconds}
              className='tabular-nums'
              onChange={(event) => {
                const next = Number(event.target.value)
                setDraft((prev) => ({
                  ...prev,
                  window_seconds: Number.isFinite(next)
                    ? next
                    : WINDOW_SECONDS_MIN,
                }))
                clearResult()
              }}
            />
          </Field>

          <div className='flex items-end pb-1'>
            <label className='inline-flex cursor-pointer items-center gap-2 text-xs font-medium'>
              <Switch
                checked={draft.enabled}
                onCheckedChange={(checked) => {
                  setDraft((prev) => ({ ...prev, enabled: checked }))
                  clearResult()
                }}
              />
              <span>{t('Simulate as enabled')}</span>
            </label>
            {draft.mode === 'auto' && (
              <label className='flex items-center gap-2 text-sm'>
                <Switch
                  checked={draft.lock_on_switch}
                  onCheckedChange={(checked) => {
                    setDraft((prev) => ({ ...prev, lock_on_switch: checked }))
                    clearResult()
                  }}
                />
                <span>{t('Lock route after switching')}</span>
              </label>
            )}
          </div>
        </div>
      )}

      {/* Threshold Preview + Backend Evaluation Card */}
      <div className='bg-muted/40 flex flex-col gap-3 rounded-xl border p-4'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <span className='text-foreground text-xs font-semibold'>
            {t('Per-token request count on "{{source}}" in past {{seconds}}s', {
              source: activeConfig.sourceName,
              seconds: activeConfig.windowSeconds,
            })}
          </span>
          <span className='text-muted-foreground text-xs tabular-nums'>
            {t('Condition: {{requestType}} ≥ {{threshold}} reqs', {
              requestType: t(
                getRequestTypeShortLabelKey(activeConfig.requestType)
              ),
              threshold: activeConfig.threshold,
            })}
          </span>
        </div>

        {/* Quick count presets */}
        <div className='flex flex-wrap items-center gap-1.5'>
          <Button
            type='button'
            size='xs'
            variant={clampedCount === missCount ? 'default' : 'outline'}
            className='rounded-full tabular-nums'
            onClick={() => {
              setCount(missCount)
              clearResult()
            }}
          >
            {t('{{count}} reqs · No match', { count: missCount })}
          </Button>
          <Button
            type='button'
            size='xs'
            variant={
              clampedCount === activeConfig.threshold ? 'default' : 'outline'
            }
            className='rounded-full tabular-nums'
            onClick={() => {
              setCount(activeConfig.threshold)
              clearResult()
            }}
          >
            {t('{{count}} reqs · Match', { count: activeConfig.threshold })}
          </Button>
          <Button
            type='button'
            size='xs'
            variant={clampedCount === burstCount ? 'default' : 'outline'}
            className='rounded-full tabular-nums'
            onClick={() => {
              setCount(burstCount)
              clearResult()
            }}
          >
            {t('{{count}} reqs · Burst', { count: burstCount })}
          </Button>
        </div>

        <ThresholdCountControl
          count={clampedCount}
          maxRange={maxRange}
          ariaLabel={t('Adjust simulated request count')}
          onChange={(next) => {
            setCount(next)
            clearResult()
          }}
        />

        <ThresholdProgressBar
          count={clampedCount}
          threshold={activeConfig.threshold}
          maxRange={maxRange}
          isMatched={previewMatched}
          mode={activeConfig.mode}
        />

        {/* Authoritative backend result OR local pre-check */}
        {result ? (
          <BackendSimulateVerdict
            result={result}
            slotName={activeConfig.slotName}
            targetLineName={activeConfig.targetLineName}
            restoreMinutes={activeConfig.restoreMinutes}
          />
        ) : (
          <div className='bg-card flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 text-xs'>
            <span className='text-muted-foreground'>
              {t(
                'Click "Run simulation" to evaluate this input against the backend rule engine.'
              )}
            </span>
            <Badge variant='outline' className={previewBadgeClass}>
              {previewBadgeLabel}
            </Badge>
          </div>
        )}

        {/* Route Diff Preview */}
        <div
          className='bg-card grid grid-cols-1 items-center gap-2 rounded-lg border p-3 md:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]'
          aria-label={t('Route slot transition preview')}
        >
          <div className='min-w-0'>
            <div className='text-muted-foreground mb-1 flex flex-wrap items-center gap-1.5 text-xs'>
              <span>{t('Original manual config')}</span>
              <span className='bg-muted text-foreground rounded border px-1.5 py-0.5 text-[11px] font-semibold'>
                {activeConfig.slotName}
              </span>
            </div>
            <div className='text-foreground text-xs font-medium'>
              {t("Token's configured route line")}
            </div>
            <div className='text-muted-foreground mt-0.5 text-xs'>
              {t(
                'Administrators can restore the original route from Switch records.'
              )}
            </div>
          </div>

          <div
            className='text-muted-foreground flex items-center justify-start md:justify-center'
            aria-hidden='true'
          >
            <ArrowRight className='size-4 rotate-90 md:rotate-0' />
          </div>

          <div className='min-w-0'>
            <div className='text-muted-foreground mb-1 text-xs'>
              {afterLabel}
            </div>
            <div className='text-foreground text-xs font-semibold'>
              {afterLine}
            </div>
            <div className='text-muted-foreground mt-0.5 text-xs'>
              {afterSub}
              {previewMatched &&
                activeConfig.mode === 'auto' &&
                activeConfig.lockOnSwitch && (
                  <p>
                    {t(
                      'Users cannot change this slot until the original route is restored.'
                    )}
                  </p>
                )}
            </div>
          </div>
        </div>

        {/* Action bar */}
        <div className='flex flex-wrap items-center justify-between gap-2 pt-1'>
          <span className='text-muted-foreground text-xs'>
            {t(
              'Pure simulation: no switch records are generated and no tokens are switched.'
            )}
          </span>
          <Button
            type='button'
            disabled={!canRunBackend || simulateMutation.isPending}
            onClick={handleRunSimulation}
          >
            {simulateMutation.isPending ? (
              <Loader2 className='size-4 animate-spin' aria-hidden='true' />
            ) : (
              <Play className='size-4' aria-hidden='true' />
            )}
            {t('Run simulation')}
          </Button>
        </div>
      </div>
    </div>
  )
}
