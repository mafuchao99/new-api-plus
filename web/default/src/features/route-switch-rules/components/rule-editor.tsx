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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Loader2, Play, ShieldAlert } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from '@/components/ui/input-group'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { cn } from '@/lib/utils'

import { simulateRouteSwitchRule } from '../api'
import {
  MODE_OPTIONS,
  REQUEST_TYPE_OPTIONS,
  RESTORE_MINUTES_DEFAULT,
  RESTORE_MINUTES_MAX,
  RESTORE_MINUTES_MIN,
  RESTORE_PRESET_MINUTES,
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
  formValuesToRuleInput,
  getLinesForSlot,
  getSimulationMaxRange,
  routeSwitchRuleFormSchema,
  ruleToFormValues,
  type RouteSwitchRuleFormValues,
} from '../lib/rule-form'
import type {
  RouteSwitchChannelOption,
  RouteSwitchLineOption,
  RouteSwitchOptions,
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

type RuleEditorProps = {
  editingRule: RouteSwitchRule | null
  options: RouteSwitchOptions | undefined
  optionsLoading: boolean
  isSubmitting: boolean
  onCancel: () => void
  onSubmit: (values: RouteSwitchRuleInput, editingRuleId: number | null) => void
}

export function RuleEditor(props: RuleEditorProps) {
  const { t } = useTranslation()
  const isEditing = props.editingRule !== null
  const channels = props.options?.channels ?? EMPTY_CHANNELS
  const slots = props.options?.slots ?? EMPTY_SLOTS
  const allLines = props.options?.lines ?? EMPTY_LINES

  const form = useForm<RouteSwitchRuleFormValues>({
    resolver: zodResolver(routeSwitchRuleFormSchema),
    defaultValues: props.editingRule
      ? ruleToFormValues(props.editingRule)
      : createDefaultRuleFormValues(props.options),
  })

  const watched = useWatch({ control: form.control })
  const selectedChannelId = watched.channel_id ?? 0
  const selectedSourceLineId = watched.source_line_id ?? 0
  const selectedSlotId = watched.route_slot_id ?? 0
  const selectedLineId = watched.target_line_id ?? 0
  const selectedRequestType = watched.request_type ?? 'non_stream'
  const selectedMode = watched.mode ?? 'observe'
  const selectedEnabled = watched.enabled ?? false
  const safeThreshold = clampNumber(
    Number(watched.threshold ?? 20),
    THRESHOLD_MIN,
    THRESHOLD_MAX
  )
  const safeWindowSec = clampNumber(
    Number(watched.window_seconds ?? 60),
    WINDOW_SECONDS_MIN,
    WINDOW_SECONDS_MAX
  )
  const restoreMinutes = watched.restore_minutes ?? RESTORE_MINUTES_DEFAULT
  const safeRestoreMin = clampNumber(
    Number.isFinite(restoreMinutes) ? restoreMinutes : RESTORE_MINUTES_DEFAULT,
    RESTORE_MINUTES_MIN,
    RESTORE_MINUTES_MAX
  )

  const [previewCount, setPreviewCount] = useState<number>(() =>
    props.editingRule ? props.editingRule.threshold : 20
  )
  const [simReqType, setSimReqType] = useState<RouteSwitchSimulateRequestType>(
    () =>
      props.editingRule?.request_type === 'stream' ? 'stream' : 'non_stream'
  )
  const [simResult, setSimResult] = useState<RouteSwitchSimulateResult | null>(
    null
  )

  const matchingLines = useMemo(
    () => getLinesForSlot(allLines, selectedSlotId),
    [allLines, selectedSlotId]
  )

  // Hydrate initial defaults when options finish loading in create mode
  useEffect(() => {
    if (isEditing || !props.options) return
    if (form.getValues('route_slot_id') > 0) return
    const defaults = createDefaultRuleFormValues(props.options)
    form.setValue('route_slot_id', defaults.route_slot_id)
    form.setValue('source_line_id', defaults.source_line_id)
    form.setValue('target_line_id', defaults.target_line_id)
  }, [form, isEditing, props.options])

  // Close on Escape key
  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !props.isSubmitting) {
        props.onCancel()
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [props])

  const maxRange = getSimulationMaxRange(safeThreshold)
  const clampedPreviewCount = clampNumber(previewCount, 0, maxRange)
  const missCount = Math.max(0, safeThreshold - 1)

  const legacyChannelId = props.editingRule?.channel_id ?? 0
  const legacyChannel =
    legacyChannelId > 0
      ? {
          id: legacyChannelId,
          name:
            channels.find((channel) => channel.id === legacyChannelId)?.name ||
            props.editingRule?.channel_name ||
            `#${legacyChannelId}`,
        }
      : undefined
  const targetLines = matchingLines.filter(
    (line) => line.id !== selectedSourceLineId
  )
  const selectedSlotName =
    slots.find((slot) => slot.id === selectedSlotId)?.name ??
    (props.editingRule && props.editingRule.route_slot_id === selectedSlotId
      ? props.editingRule.slot_name
      : '')
  const selectedLineName =
    matchingLines.find((line) => line.id === selectedLineId)?.name ??
    (props.editingRule && props.editingRule.target_line_id === selectedLineId
      ? props.editingRule.target_line_name
      : '')

  const draftSimulateMutation = useMutation({
    mutationFn: simulateRouteSwitchRule,
    onSuccess: (res) => {
      if (res.success && res.data) {
        setSimResult(res.data)
      }
    },
  })

  const clearSimResult = () => {
    if (simResult !== null) {
      setSimResult(null)
    }
  }

  const handleSlotChange = (nextSlotValue: string | null) => {
    if (!nextSlotValue) return
    const nextSlotId = Number(nextSlotValue)
    form.setValue('route_slot_id', nextSlotId, { shouldValidate: true })
    const nextLines = getLinesForSlot(allLines, nextSlotId)
    const sourceId = selectedChannelId > 0 ? 0 : (nextLines[0]?.id ?? 0)
    form.setValue('source_line_id', sourceId, { shouldValidate: true })
    form.setValue(
      'target_line_id',
      nextLines.find((line) => line.id !== sourceId)?.id ?? 0,
      { shouldValidate: true }
    )
    clearSimResult()
  }

  const handleRunDraftSimulation = () => {
    const current = form.getValues()
    const payload: RouteSwitchRuleInput = {
      name: current.name.trim() || t('Draft rule'),
      channel_id: current.channel_id,
      source_line_id: current.source_line_id,
      request_type: current.request_type,
      window_seconds: safeWindowSec,
      threshold: safeThreshold,
      route_slot_id: current.route_slot_id,
      target_line_id: current.target_line_id,
      mode: current.mode,
      restore_minutes: safeRestoreMin,
      lock_on_switch: current.mode === 'auto' && current.lock_on_switch,
      enabled: current.enabled,
    }
    draftSimulateMutation.mutate({
      rule: payload,
      count: clampedPreviewCount,
      request_type: simReqType,
    })
  }

  const handleFormSubmit = form.handleSubmit((values) => {
    props.onSubmit(
      formValuesToRuleInput(values),
      props.editingRule ? props.editingRule.id : null
    )
  })

  const requestTypeMatches =
    selectedRequestType === 'all' || selectedRequestType === simReqType
  const countMatches = clampedPreviewCount >= safeThreshold
  const previewMatched = selectedEnabled && requestTypeMatches && countMatches

  let previewVerdictClass = 'border-border bg-card'
  let previewBadgeClass = 'border-border bg-muted text-muted-foreground'
  let previewBadgeText = t('No match')
  let previewTitle = t('{{count}} reqs → No match ({{remaining}} below threshold)', {
    count: clampedPreviewCount,
    remaining: Math.max(0, safeThreshold - clampedPreviewCount),
  })
  let previewSub = t(
    'Token stays on its original manual route line for "{{slot}}".',
    { slot: selectedSlotName || t('target route slot') }
  )

  if (!selectedEnabled) {
    previewBadgeText = t('Disabled')
    previewTitle = t('Rule is currently disabled')
    previewSub = t(
      'Disabled rules do not match traffic. Check "Enable rule immediately" below to simulate an active rule.'
    )
  } else if (!requestTypeMatches) {
    previewBadgeText = t('Type mismatch')
    previewTitle = t('No match (request type mismatch)')
    previewSub = t(
      'This rule only counts {{ruleType}} requests; simulated request type is {{simType}}.',
      {
        ruleType: t(getRequestTypeShortLabelKey(selectedRequestType)),
        simType: t(getRequestTypeShortLabelKey(simReqType)),
      }
    )
  } else if (countMatches && selectedMode === 'auto') {
    previewVerdictClass = 'border-success/40 bg-success/10'
    previewBadgeClass = 'border-success/30 bg-success/15 text-success'
    previewBadgeText = t('Auto switch')
    previewTitle = t('{{count}} reqs → Match & auto-switch route slot', {
      count: clampedPreviewCount,
    })
    const slot = selectedSlotName || t('target route slot')
    const line = selectedLineName || t('target route line')
    previewSub =
      safeRestoreMin === 0
        ? t(
            'New requests on "{{slot}}" would use "{{line}}" until an administrator restores the original route.',
            { slot, line }
          )
        : t(
            'New requests on "{{slot}}" switch to "{{line}}", auto-restoring after {{minutes}} min (or manually anytime).',
            { slot, line, minutes: safeRestoreMin }
          )
  } else if (countMatches) {
    previewVerdictClass = 'border-warning/40 bg-warning/10'
    previewBadgeClass = 'border-warning/30 bg-warning/15 text-warning'
    previewBadgeText = t('Observe only')
    previewTitle = t('{{count}} reqs → Match observe rule (no switch)', {
      count: clampedPreviewCount,
    })
    previewSub = t(
      'Records the match for threshold evaluation; "{{slot}}" keeps its original route line.',
      { slot: selectedSlotName || t('target route slot') }
    )
  }

  return (
    <div
      className='bg-card rounded-xl border p-4 sm:p-5'
      aria-label={t('Rule editor form')}
    >
      <div className='mb-4 flex flex-wrap items-center justify-between gap-3 border-b pb-3'>
        <div className='min-w-0'>
          <h3 className='text-foreground text-sm font-semibold'>
            {isEditing
              ? t('Edit Rule · {{name}}', { name: props.editingRule?.name })
              : t('New Route Switch Rule')}
          </h3>
          <p className='text-muted-foreground mt-0.5 text-xs'>
            {t(
              'Configure per-token window threshold and target route slot action, and preview hit boundaries before saving.'
            )}
          </p>
        </div>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={props.isSubmitting}
          onClick={props.onCancel}
        >
          <ArrowLeft className='size-3.5' aria-hidden='true' />
          {t('Back to rules')}
        </Button>
      </div>

      <form onSubmit={handleFormSubmit} noValidate className='flex flex-col gap-5'>
        <div className='grid grid-cols-1 gap-4 md:grid-cols-2'>
          {/* Rule name */}
          <Field
            className='md:col-span-2'
            data-invalid={Boolean(form.formState.errors.name)}
          >
            <FieldLabel htmlFor='rsr-name'>{t('Rule name')}</FieldLabel>
            <Input
              id='rsr-name'
              maxLength={64}
              placeholder={t(
                'e.g., Move non-streaming requests off the primary line'
              )}
              aria-invalid={Boolean(form.formState.errors.name)}
              {...form.register('name', { onChange: clearSimResult })}
            />
            {form.formState.errors.name?.message && (
              <FieldError>{t(form.formState.errors.name.message)}</FieldError>
            )}
          </Field>

          {/* Target Route Slot (Level 1) */}
          <Field
            className='md:col-span-2'
            data-invalid={Boolean(form.formState.errors.route_slot_id)}
          >
            <FieldLabel htmlFor='rsr-slot'>{t('Route slot')}</FieldLabel>
            <Controller
              control={form.control}
              name='route_slot_id'
              render={({ field }) => (
                <Select
                  value={field.value > 0 ? String(field.value) : undefined}
                  disabled={props.optionsLoading || slots.length === 0}
                  onValueChange={handleSlotChange}
                >
                  <SelectTrigger
                    id='rsr-slot'
                    className='w-full'
                    aria-invalid={Boolean(form.formState.errors.route_slot_id)}
                  >
                    <span
                      data-slot='select-value'
                      className={cn(
                        'flex flex-1 truncate text-left',
                        !selectedSlotName && 'text-muted-foreground'
                      )}
                    >
                      {selectedSlotName ||
                        (props.optionsLoading
                          ? t('Loading options...')
                          : t('Select route slot'))}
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
              )}
            />
            <FieldDescription>
              {t('Source and target lines must belong to this slot.')}
            </FieldDescription>
            {form.formState.errors.route_slot_id?.message && (
              <FieldError>
                {t(form.formState.errors.route_slot_id.message)}
              </FieldError>
            )}
          </Field>

          <Field data-invalid={Boolean(form.formState.errors.source_line_id)}>
            <FieldLabel htmlFor='rsr-source-line'>
              {t('Source route line')}
            </FieldLabel>
            <SourceLineSelect
              id='rsr-source-line'
              lines={matchingLines}
              sourceLineId={selectedSourceLineId}
              sourceLineName={
                props.editingRule?.source_line_id === selectedSourceLineId
                  ? props.editingRule.source_line_name
                  : undefined
              }
              legacyChannel={legacyChannel}
              legacySelected={selectedChannelId > 0}
              invalid={Boolean(form.formState.errors.source_line_id)}
              onChange={(lineId, channelId) => {
                form.setValue('channel_id', channelId)
                form.setValue('source_line_id', lineId, {
                  shouldValidate: true,
                })
                if (lineId === selectedLineId) {
                  const targetId =
                    matchingLines.find((line) => line.id !== lineId)?.id ?? 0
                  form.setValue('target_line_id', targetId, {
                    shouldValidate: true,
                  })
                }
                clearSimResult()
              }}
            />
            <FieldDescription>
              {selectedChannelId > 0
                ? t(
                    'Counts each token separately when this slot uses the source channel.'
                  )
                : t(
                    'Counts requests per token across all channels on the source line.'
                  )}
            </FieldDescription>
            {form.formState.errors.source_line_id?.message && (
              <FieldError>
                {t(form.formState.errors.source_line_id.message)}
              </FieldError>
            )}
          </Field>

          {/* Target Route Line (Level 2 cascaded by slot_id) */}
          <Field data-invalid={Boolean(form.formState.errors.target_line_id)}>
            <FieldLabel htmlFor='rsr-target-line'>
              {t('Target route line')}
            </FieldLabel>
            <Controller
              control={form.control}
              name='target_line_id'
              render={({ field }) => (
                <Select
                  value={field.value > 0 ? String(field.value) : undefined}
                  disabled={
                    props.optionsLoading ||
                    selectedSlotId <= 0 ||
                    targetLines.length === 0
                  }
                  onValueChange={(value) => {
                    if (!value) return
                    field.onChange(Number(value))
                    clearSimResult()
                  }}
                >
                  <SelectTrigger
                    id='rsr-target-line'
                    className='w-full'
                    aria-invalid={Boolean(form.formState.errors.target_line_id)}
                  >
                    <span
                      data-slot='select-value'
                      className={cn(
                        'flex flex-1 truncate text-left',
                        !selectedLineName && 'text-muted-foreground'
                      )}
                    >
                      {selectedLineName ||
                        (selectedSlotId > 0 && targetLines.length === 0
                          ? t('No alternative route lines in this slot')
                          : t('Select route line'))}
                    </span>
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {targetLines.map((line) => (
                        <SelectItem key={line.id} value={String(line.id)}>
                          {line.name}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              )}
            />
            <FieldDescription>
              {t(
                'After switching, new requests use the target line and its pricing.'
              )}
            </FieldDescription>
            {form.formState.errors.target_line_id?.message && (
              <FieldError>
                {t(form.formState.errors.target_line_id.message)}
              </FieldError>
            )}
          </Field>

          {/* Request type */}
          <Field data-invalid={Boolean(form.formState.errors.request_type)}>
            <FieldLabel htmlFor='rsr-request-type'>
              {t('Request type')}
            </FieldLabel>
            <Controller
              control={form.control}
              name='request_type'
              render={({ field }) => {
                const currentOption = REQUEST_TYPE_OPTIONS.find(
                  (opt) => opt.value === field.value
                )
                return (
                  <Select
                    value={field.value}
                    onValueChange={(value) => {
                      if (!value) return
                      field.onChange(value)
                      if (value === 'stream' || value === 'non_stream') {
                        setSimReqType(value)
                      }
                      clearSimResult()
                    }}
                  >
                    <SelectTrigger id='rsr-request-type' className='w-full'>
                      <span
                        data-slot='select-value'
                        className='flex flex-1 truncate text-left'
                      >
                        {currentOption
                          ? t(currentOption.labelKey)
                          : field.value}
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
                )
              }}
            />
            <FieldDescription>
              {t(
                'Distinguishes batch synchronous calls from regular streaming chats'
              )}
            </FieldDescription>
          </Field>

          {/* Window seconds */}
          <Field data-invalid={Boolean(form.formState.errors.window_seconds)}>
            <FieldLabel htmlFor='rsr-window'>{t('Time window')}</FieldLabel>
            <InputGroup>
              <InputGroupInput
                id='rsr-window'
                type='number'
                min={WINDOW_SECONDS_MIN}
                max={WINDOW_SECONDS_MAX}
                step={10}
                className='tabular-nums'
                aria-invalid={Boolean(form.formState.errors.window_seconds)}
                {...form.register('window_seconds', {
                  valueAsNumber: true,
                  onChange: clearSimResult,
                })}
              />
              <InputGroupAddon align='inline-end'>
                <InputGroupText>{t('sec')}</InputGroupText>
              </InputGroupAddon>
            </InputGroup>
            <FieldDescription>
              {t('Rolling count of per-token requests in the past 10–600 seconds')}
            </FieldDescription>
            {form.formState.errors.window_seconds?.message && (
              <FieldError>
                {t(form.formState.errors.window_seconds.message)}
              </FieldError>
            )}
          </Field>

          {/* Threshold */}
          <Field data-invalid={Boolean(form.formState.errors.threshold)}>
            <FieldLabel htmlFor='rsr-threshold'>
              {t('Trigger threshold')}
            </FieldLabel>
            <InputGroup>
              <InputGroupInput
                id='rsr-threshold'
                type='number'
                min={THRESHOLD_MIN}
                max={THRESHOLD_MAX}
                step={1}
                className='tabular-nums'
                aria-invalid={Boolean(form.formState.errors.threshold)}
                {...form.register('threshold', {
                  valueAsNumber: true,
                  onChange: clearSimResult,
                })}
              />
              <InputGroupAddon align='inline-end'>
                <InputGroupText>{t('reqs or more')}</InputGroupText>
              </InputGroupAddon>
            </InputGroup>
            <FieldDescription className='tabular-nums'>
              {t('{{miss}} reqs = no match; {{hit}} reqs triggers the rule', {
                miss: missCount,
                hit: safeThreshold,
              })}
            </FieldDescription>
            {form.formState.errors.threshold?.message && (
              <FieldError>
                {t(form.formState.errors.threshold.message)}
              </FieldError>
            )}
          </Field>

          {/* Execution Mode */}
          <Field className='md:col-span-2'>
            <FieldLabel>{t('Execution mode')}</FieldLabel>
            <Controller
              control={form.control}
              name='mode'
              render={({ field }) => (
                <RadioGroup
                  value={field.value}
                  onValueChange={(value) => {
                    field.onChange(value)
                    clearSimResult()
                  }}
                  className='grid grid-cols-1 gap-2.5 sm:grid-cols-2'
                >
                  {MODE_OPTIONS.map((option) => {
                    const checked = field.value === option.value
                    const optionId = `rsr-mode-${option.value}`
                    return (
                      <label
                        key={option.value}
                        htmlFor={optionId}
                        className={cn(
                          'flex cursor-pointer items-start gap-2.5 rounded-lg border p-3 transition-colors',
                          checked
                            ? 'border-primary bg-primary/5'
                            : 'hover:bg-accent/50'
                        )}
                      >
                        <RadioGroupItem
                          id={optionId}
                          value={option.value}
                          className='mt-0.5'
                        />
                        <span className='flex min-w-0 flex-col gap-0.5'>
                          <span className='text-foreground text-xs font-semibold'>
                            {t(option.labelKey)}
                          </span>
                          <span className='text-muted-foreground text-xs leading-relaxed'>
                            {t(option.descKey)}
                          </span>
                        </span>
                      </label>
                    )
                  })}
                </RadioGroup>
              )}
            />
          </Field>

          {selectedMode === 'auto' && (
            <Field className='md:col-span-2'>
              <div className='flex items-center justify-between gap-3'>
                <FieldLabel htmlFor='rsr-lock-on-switch'>
                  {t('Lock route after switching')}
                </FieldLabel>
                <Controller
                  control={form.control}
                  name='lock_on_switch'
                  render={({ field }) => (
                    <Switch
                      id='rsr-lock-on-switch'
                      checked={field.value}
                      onCheckedChange={(checked) => {
                        field.onChange(checked)
                        clearSimResult()
                      }}
                    />
                  )}
                />
              </div>
              <FieldDescription>
                {t(
                  'Users cannot change this slot until the original route is restored.'
                )}
              </FieldDescription>
            </Field>
          )}

          {/* Restore duration */}
          <Field
            className='md:col-span-2'
            data-invalid={Boolean(form.formState.errors.restore_minutes)}
          >
            <FieldLabel htmlFor='rsr-restore'>
              {t('Auto-restore duration')}
            </FieldLabel>
            <InputGroup>
              <InputGroupInput
                id='rsr-restore'
                type='number'
                min={RESTORE_MINUTES_MIN}
                max={RESTORE_MINUTES_MAX}
                step={1}
                className='tabular-nums'
                aria-invalid={Boolean(form.formState.errors.restore_minutes)}
                {...form.register('restore_minutes', {
                  valueAsNumber: true,
                  onChange: clearSimResult,
                })}
              />
              <InputGroupAddon align='inline-end'>
                <InputGroupText>
                  {watched.restore_minutes === 0
                    ? t('No automatic restore')
                    : t('min before restoring original config')}
                </InputGroupText>
              </InputGroupAddon>
            </InputGroup>
            <div className='mt-1.5 flex flex-wrap items-center gap-1.5'>
              {RESTORE_PRESET_MINUTES.map((preset) => (
                <Button
                  key={preset}
                  type='button'
                  size='xs'
                  aria-pressed={watched.restore_minutes === preset}
                  variant={
                    watched.restore_minutes === preset ? 'default' : 'outline'
                  }
                  className='rounded-full tabular-nums'
                  onClick={() => {
                    form.setValue('restore_minutes', preset, {
                      shouldValidate: true,
                    })
                    clearSimResult()
                  }}
                >
                  {preset === 0
                    ? t('No automatic restore')
                    : t('{{minutes}} min', { minutes: preset })}
                </Button>
              ))}
            </div>
            {form.formState.errors.restore_minutes?.message && (
              <FieldError>
                {t(form.formState.errors.restore_minutes.message)}
              </FieldError>
            )}
          </Field>
        </div>

        {/* Interactive Threshold Preview + Backend Draft Simulation */}
        <div
          className='bg-muted/40 flex flex-col gap-3 rounded-xl border p-3.5 sm:p-4'
          aria-label={t('Threshold boundary and draft simulation preview')}
        >
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <span className='text-foreground text-xs font-semibold'>
              {t('Threshold boundary & draft simulation preview')}
            </span>
            <Badge
              variant='outline'
              className='border-border bg-background text-muted-foreground tabular-nums'
            >
              {t('{{seconds}}s · {{requestType}} · Threshold {{threshold}}', {
                seconds: safeWindowSec,
                requestType: t(
                  getRequestTypeShortLabelKey(selectedRequestType)
                ),
                threshold: safeThreshold,
              })}
            </Badge>
          </div>

          <div className='grid grid-cols-1 gap-2 sm:grid-cols-2'>
            <button
              type='button'
              className={cn(
                'bg-card hover:bg-accent/50 rounded-lg border p-2.5 text-left transition-colors',
                clampedPreviewCount === missCount &&
                  'border-primary ring-primary/30 ring-1'
              )}
              onClick={() => {
                setPreviewCount(missCount)
                clearSimResult()
              }}
            >
              <div className='mb-1 flex items-center justify-between gap-2'>
                <span className='text-foreground text-xs font-semibold tabular-nums'>
                  {t('{{count}} reqs', { count: missCount })}
                </span>
                <Badge
                  variant='outline'
                  className='border-border bg-muted text-muted-foreground'
                >
                  {t('No match')}
                </Badge>
              </div>
              <div className='text-muted-foreground text-xs'>
                {t('Below threshold; keeps original manual route line')}
              </div>
            </button>

            <button
              type='button'
              className={cn(
                'bg-card hover:bg-accent/50 rounded-lg border p-2.5 text-left transition-colors',
                clampedPreviewCount === safeThreshold &&
                  'border-primary ring-primary/30 ring-1'
              )}
              onClick={() => {
                setPreviewCount(safeThreshold)
                clearSimResult()
              }}
            >
              <div className='mb-1 flex items-center justify-between gap-2'>
                <span className='text-foreground text-xs font-semibold tabular-nums'>
                  {t('{{count}} reqs', { count: safeThreshold })}
                </span>
                <Badge
                  variant='outline'
                  className={
                    selectedMode === 'auto'
                      ? 'border-success/30 bg-success/10 text-success'
                      : 'border-warning/30 bg-warning/10 text-warning'
                  }
                >
                  {selectedMode === 'auto'
                    ? t('Match · Auto switch')
                    : t('Match · Observe')}
                </Badge>
              </div>
              <div className='text-muted-foreground text-xs'>
                {selectedMode === 'auto'
                  ? t('Reaches threshold; switches slot to target route line')
                  : t('Reaches threshold; records observe event only')}
              </div>
            </button>
          </div>

          <div className='flex flex-wrap items-center justify-between gap-3'>
            <div className='flex flex-wrap items-center gap-2'>
              <span className='text-muted-foreground text-xs'>
                {t('Simulated request type')}
              </span>
              <ToggleGroup
                value={[simReqType]}
                variant='outline'
                size='sm'
                onValueChange={(values) => {
                  const next = values[0] as
                    | RouteSwitchSimulateRequestType
                    | undefined
                  if (next) {
                    setSimReqType(next)
                    clearSimResult()
                  }
                }}
              >
                {SIMULATE_REQUEST_TYPE_OPTIONS.map((option) => (
                  <ToggleGroupItem key={option.value} value={option.value}>
                    {t(option.labelKey)}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
            </div>

            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={
                draftSimulateMutation.isPending ||
                (selectedChannelId <= 0 && selectedSourceLineId <= 0) ||
                selectedSlotId <= 0 ||
                selectedLineId <= 0 ||
                selectedSourceLineId === selectedLineId
              }
              onClick={handleRunDraftSimulation}
            >
              {draftSimulateMutation.isPending ? (
                <Loader2 className='size-3.5 animate-spin' aria-hidden='true' />
              ) : (
                <Play className='size-3.5' aria-hidden='true' />
              )}
              {t('Test draft with backend')}
            </Button>
          </div>

          <ThresholdCountControl
            count={clampedPreviewCount}
            maxRange={maxRange}
            ariaLabel={t('Adjust simulated request count')}
            onChange={(next) => {
              setPreviewCount(next)
              clearSimResult()
            }}
          />

          <ThresholdProgressBar
            count={clampedPreviewCount}
            threshold={safeThreshold}
            maxRange={maxRange}
            isMatched={previewMatched}
            mode={selectedMode}
          />

          {simResult ? (
            <BackendSimulateVerdict
              result={simResult}
              slotName={selectedSlotName || `#${selectedSlotId}`}
              targetLineName={selectedLineName || `#${selectedLineId}`}
              restoreMinutes={safeRestoreMin}
            />
          ) : (
            <div
              className={cn(
                'flex flex-wrap items-start justify-between gap-2.5 rounded-lg border p-3',
                previewVerdictClass
              )}
            >
              <div className='min-w-0 flex-1'>
                <div className='text-foreground text-xs font-semibold'>
                  {previewTitle}
                </div>
                <p className='text-muted-foreground mt-1 text-xs'>
                  {previewSub}
                </p>
              </div>
              <Badge variant='outline' className={previewBadgeClass}>
                {previewBadgeText}
              </Badge>
            </div>
          )}

          <p className='text-muted-foreground flex items-center gap-1.5 text-xs'>
            <ShieldAlert className='size-3.5 shrink-0' aria-hidden='true' />
            <span>
              {t(
                'Dry-run only: backend simulation does not create switch records or modify any token route.'
              )}
            </span>
          </p>
        </div>

        {/* Form Footer */}
        <div className='flex flex-wrap items-center justify-between gap-3 border-t pt-4'>
          <div className='flex flex-col gap-1'>
            <Controller
              control={form.control}
              name='enabled'
              render={({ field }) => (
                <label
                  htmlFor='rsr-enabled'
                  className='inline-flex cursor-pointer items-center gap-2 text-sm'
                >
                  <Checkbox
                    id='rsr-enabled'
                    checked={field.value}
                    onCheckedChange={(checked) => {
                      field.onChange(Boolean(checked))
                      clearSimResult()
                    }}
                  />
                  <span>{t('Enable rule immediately after saving')}</span>
                </label>
              )}
            />
            {!isEditing && (
              <span className='text-muted-foreground text-xs'>
                {t(
                  'Recommended to start disabled or in observe mode to verify thresholds before enabling auto switch.'
                )}
              </span>
            )}
          </div>

          <div className='flex items-center gap-2'>
            <Button
              type='button'
              variant='outline'
              disabled={props.isSubmitting}
              onClick={props.onCancel}
            >
              {t('Cancel')}
            </Button>
            <Button type='submit' disabled={props.isSubmitting}>
              {props.isSubmitting && (
                <Loader2 className='size-4 animate-spin' aria-hidden='true' />
              )}
              {isEditing ? t('Save changes') : t('Create rule')}
            </Button>
          </div>
        </div>
      </form>
    </div>
  )
}
