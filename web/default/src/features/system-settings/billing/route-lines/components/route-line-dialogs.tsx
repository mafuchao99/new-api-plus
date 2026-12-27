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
import { ChevronsUpDown } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { getLobeIcon } from '@/lib/lobe-icon'

import { getApiErrorMessage } from '../api'
import {
  bindingSchema,
  getRouteLineModelSuggestions,
  modelPriceSchema,
  parseDefaultRatio,
  parseNullableId,
  routeLineSchema,
  routeSlotSchema,
  type BindingFormValues,
  type ChannelOption,
  type ModelPriceFormValues,
  type RouteLine,
  type RouteLineBinding,
  type RouteLineFormValues,
  type RouteLineModelPrice,
  type RouteLinePayload,
  type RouteSlot,
  type RouteSlotFormValues,
  type RouteSlotPayload,
  type SaveBindingPayload,
  type SaveModelPricePayload,
} from '../types'

const SLOT_FORM_ID = 'route-slot-form'
const LINE_FORM_ID = 'route-line-form'
const MODEL_PRICE_FORM_ID = 'route-line-model-price-form'
const BINDING_FORM_ID = 'route-line-binding-form'

function ChannelCombobox(props: {
  channels: ChannelOption[]
  value: number
  onValueChange: (value: number) => void
  disabled?: boolean
  isLoading?: boolean
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [searchValue, setSearchValue] = useState('')
  const selectedChannel = props.channels.find(
    (channel) => channel.id === props.value
  )
  const filteredChannels = useMemo(() => {
    const searchTerms = searchValue
      .trim()
      .toLowerCase()
      .split(/\s+/)
      .filter(Boolean)

    if (searchTerms.length === 0) return props.channels

    return props.channels.filter((channel) => {
      const haystack = [
        channel.name,
        `#${channel.id}`,
        String(channel.id),
        `t${channel.type}`,
        String(channel.type),
        channel.models,
        String(channel.status),
      ]
        .join(' ')
        .toLowerCase()

      return searchTerms.every((term) => haystack.includes(term))
    })
  }, [props.channels, searchValue])

  const handleSelect = (channelId: number) => {
    props.onValueChange(channelId)
    setOpen(false)
    setSearchValue('')
  }

  let selectedChannelLabel = t('Select channel')
  if (props.isLoading) selectedChannelLabel = t('Loading...')
  if (props.value > 0) selectedChannelLabel = `#${props.value}`
  if (selectedChannel?.name) selectedChannelLabel = selectedChannel.name

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type='button'
            variant='outline'
            role='combobox'
            aria-expanded={open}
            disabled={props.disabled}
            className='h-auto min-h-10 w-full justify-between gap-2 px-3 py-2 text-left font-normal'
          />
        }
      >
        <span className='flex min-w-0 flex-1 flex-col items-start'>
          <span className='w-full truncate'>{selectedChannelLabel}</span>
          {selectedChannel && (
            <span className='text-muted-foreground font-mono text-xs'>
              #{selectedChannel.id} T{selectedChannel.type}
            </span>
          )}
        </span>
        <ChevronsUpDown className='size-4 shrink-0 opacity-50' />
      </PopoverTrigger>
      <PopoverContent
        className='w-[var(--anchor-width)] overflow-hidden p-0'
        onWheel={(event) => event.stopPropagation()}
        onTouchMove={(event) => event.stopPropagation()}
        onPointerDown={(event) => event.stopPropagation()}
      >
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={t('Search...')}
            value={searchValue}
            onValueChange={setSearchValue}
          />
          <CommandList className='max-h-80'>
            <CommandEmpty>{t('No channels found')}</CommandEmpty>
            <CommandGroup>
              {filteredChannels.map((channel) => (
                <CommandItem
                  key={channel.id}
                  value={String(channel.id)}
                  data-checked={props.value === channel.id}
                  onSelect={() => handleSelect(channel.id)}
                  className='items-start gap-3 px-3 py-3'
                >
                  <span className='min-w-0 flex-1'>
                    <span className='flex min-w-0 flex-wrap items-center gap-2'>
                      <span className='max-w-full truncate font-medium'>
                        {channel.name || `#${channel.id}`}
                      </span>
                      <Badge variant='outline' className='font-mono'>
                        #{channel.id}
                      </Badge>
                      <Badge variant='outline' className='font-mono'>
                        T{channel.type}
                      </Badge>
                    </span>
                    {channel.models && (
                      <span className='text-muted-foreground mt-1 block truncate font-mono text-xs'>
                        {channel.models}
                      </span>
                    )}
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}

export function RouteSlotDialog(props: {
  open: boolean
  editingSlot: RouteSlot | null
  lines: RouteLine[]
  isPending: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (data: { id?: number; payload: RouteSlotPayload }) => void
}) {
  const { t } = useTranslation()
  const form = useForm<RouteSlotFormValues>({
    resolver: zodResolver(routeSlotSchema),
    defaultValues: {
      code: '',
      name: '',
      icon: '',
      description: '',
      defaultRouteLineId: '',
      remark: '',
      sort: 0,
      enabled: true,
    },
  })

  useEffect(() => {
    if (!props.open) return
    if (props.editingSlot) {
      form.reset({
        code: props.editingSlot.code,
        name: props.editingSlot.name,
        icon: props.editingSlot.icon,
        description: props.editingSlot.description,
        defaultRouteLineId: props.editingSlot.defaultRouteLineId
          ? String(props.editingSlot.defaultRouteLineId)
          : '',
        remark: props.editingSlot.remark,
        sort: props.editingSlot.sort,
        enabled: props.editingSlot.enabled,
      })
      return
    }
    form.reset({
      code: '',
      name: '',
      icon: '',
      description: '',
      defaultRouteLineId: '',
      remark: '',
      sort: 0,
      enabled: true,
    })
  }, [form, props.editingSlot, props.open])

  const editableDefaultLines = useMemo(
    () =>
      props.editingSlot
        ? props.lines.filter((line) => line.slotId === props.editingSlot?.id)
        : [],
    [props.editingSlot, props.lines]
  )

  const handleSubmit = form.handleSubmit((values) => {
    props.onSubmit({
      id: props.editingSlot?.id,
      payload: {
        code: values.code.trim(),
        name: values.name.trim(),
        icon: values.icon.trim(),
        description: values.description.trim(),
        default_route_line_id: parseNullableId(values.defaultRouteLineId),
        remark: values.remark.trim(),
        sort: values.sort,
        enabled: values.enabled,
      },
    })
  })

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={props.editingSlot ? t('Edit route slot') : t('Create route slot')}
      description={t(
        'Route slots group replaceable default lines, such as GPT chat or GPT image.'
      )}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={props.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form={SLOT_FORM_ID} disabled={props.isPending}>
            {props.isPending ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form id={SLOT_FORM_ID} className='grid gap-4' onSubmit={handleSubmit}>
          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Slot name')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('GPT chat')}
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='code'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Slot code')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='gpt_chat'
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='icon'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Icon')}</FormLabel>
                <div className='flex items-center gap-2'>
                  <div className='bg-muted flex size-9 shrink-0 items-center justify-center rounded-md'>
                    {getLobeIcon(field.value || '?', 20)}
                  </div>
                  <FormControl>
                    <Input
                      placeholder={t('OpenAI, Anthropic, Google, etc.')}
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                </div>
                <FormDescription>
                  {t('@lobehub/icons key name')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='description'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Description')}</FormLabel>
                <FormControl>
                  <Textarea rows={2} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='defaultRouteLineId'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default route line')}</FormLabel>
                <Select
                  items={[
                    { value: 'none', label: t('No default line') },
                    ...editableDefaultLines.map((line) => ({
                      value: String(line.id),
                      label: line.name,
                    })),
                  ]}
                  value={field.value || 'none'}
                  onValueChange={(value) =>
                    field.onChange(value === 'none' ? '' : value)
                  }
                  disabled={!props.editingSlot}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value='none'>
                        {t('No default line')}
                      </SelectItem>
                      {editableDefaultLines.map((line) => (
                        <SelectItem key={line.id} value={String(line.id)}>
                          <span className='truncate'>{line.name}</span>
                          <span className='text-muted-foreground font-mono text-xs'>
                            {line.code}
                          </span>
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {props.editingSlot
                    ? t(
                        'Keys that follow this slot use the current default line.'
                      )
                    : t(
                        'Create the slot first, then assign lines and choose a default.'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='sort'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Sort')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      inputMode='numeric'
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 0))
                      }
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='remark'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Remark')}</FormLabel>
                  <FormControl>
                    <Input autoComplete='off' {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between gap-3 rounded-lg border p-3'>
                <FormLabel>{t('Enabled')}</FormLabel>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </form>
      </Form>
    </Dialog>
  )
}

export function RouteLineFormDialog(props: {
  open: boolean
  editingLine: RouteLine | null
  presetSlotId?: number
  slots: RouteSlot[]
  isPending: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (data: { id?: number; payload: RouteLinePayload }) => void
}) {
  const { t } = useTranslation()
  const isEditing = props.editingLine !== null
  const form = useForm<RouteLineFormValues>({
    resolver: zodResolver(routeLineSchema),
    defaultValues: {
      slotId: '',
      code: '',
      name: '',
      description: '',
      defaultRatio: '1',
      remark: '',
      sort: 0,
      accessMode: 'public',
      visible: true,
      enabled: true,
    },
  })

  useEffect(() => {
    if (!props.open) return
    if (props.editingLine) {
      form.reset({
        slotId: props.editingLine.slotId
          ? String(props.editingLine.slotId)
          : '',
        code: props.editingLine.code,
        name: props.editingLine.name,
        description: props.editingLine.description,
        defaultRatio:
          typeof props.editingLine.defaultRatio === 'number'
            ? String(props.editingLine.defaultRatio)
            : '',
        remark: props.editingLine.remark,
        sort: props.editingLine.sort,
        accessMode: props.editingLine.accessMode,
        visible: props.editingLine.visible,
        enabled: props.editingLine.enabled,
      })
      return
    }
    form.reset({
      slotId: props.presetSlotId ? String(props.presetSlotId) : '',
      code: '',
      name: '',
      description: '',
      defaultRatio: '1',
      remark: '',
      sort: 0,
      accessMode: 'public',
      visible: true,
      enabled: true,
    })
  }, [form, props.editingLine, props.open, props.presetSlotId])

  const handleSubmit = form.handleSubmit((values) => {
    props.onSubmit({
      id: props.editingLine?.id,
      payload: {
        slot_id: parseNullableId(values.slotId),
        code: values.code.trim(),
        name: values.name.trim(),
        description: values.description.trim(),
        default_ratio: parseDefaultRatio(values.defaultRatio),
        remark: values.remark.trim(),
        sort: values.sort,
        access_mode: values.accessMode,
        visible: values.visible,
        enabled: values.enabled,
      },
    })
  })

  let submitLabel = isEditing ? t('Save') : t('Create')
  if (props.isPending) {
    submitLabel = isEditing ? t('Saving...') : t('Creating...')
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={isEditing ? t('Edit route line') : t('Create route line')}
      description={
        isEditing
          ? props.editingLine?.name
          : t(
              'Create the line label first. Model prices and channel bindings can be configured after the line exists.'
            )
      }
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={props.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form={LINE_FORM_ID} disabled={props.isPending}>
            {submitLabel}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form id={LINE_FORM_ID} className='grid gap-4' onSubmit={handleSubmit}>
          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='name'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Line name')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('Stable Pro')}
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='code'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Line code')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='stable-pro'
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  {!isEditing && (
                    <FormDescription>
                      {t(
                        'Used as a stable identifier for API and billing rules.'
                      )}
                    </FormDescription>
                  )}
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='slotId'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Route slot')}</FormLabel>
                <Select
                  items={[
                    { value: 'none', label: t('No slot') },
                    ...props.slots.map((slot) => ({
                      value: String(slot.id),
                      label: slot.name,
                    })),
                  ]}
                  value={field.value || 'none'}
                  onValueChange={(value) =>
                    field.onChange(value === 'none' ? '' : value)
                  }
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value='none'>{t('No slot')}</SelectItem>
                      {props.slots.map((slot) => (
                        <SelectItem key={slot.id} value={String(slot.id)}>
                          <span className='truncate'>{slot.name}</span>
                          <span className='text-muted-foreground font-mono text-xs'>
                            {slot.code}
                          </span>
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {isEditing
                    ? t(
                        'Moving a line out of a slot clears stale slot defaults automatically.'
                      )
                    : t(
                        'API keys can follow the default route line of this slot.'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='description'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Description')}</FormLabel>
                <FormControl>
                  <Textarea
                    placeholder={t(
                      'Shown to admins when choosing this route line.'
                    )}
                    rows={2}
                    {...field}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='defaultRatio'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Default route ratio')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    inputMode='decimal'
                    step='0.01'
                    placeholder='1'
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Used when a bound model has no custom model price. Default is 1, meaning official price.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='sort'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Sort')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      inputMode='numeric'
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 0))
                      }
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Lower numbers appear earlier in lists.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='remark'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Remark')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('Internal note')}
                      autoComplete='off'
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='accessMode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Access scope')}</FormLabel>
                <Select
                  value={field.value}
                  onValueChange={(value) => {
                    if (value === 'public' || value === 'exclusive') {
                      field.onChange(value)
                    }
                  }}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value='public'>
                        {t('Public line')}
                      </SelectItem>
                      <SelectItem value='exclusive'>
                        {t('Exclusive line')}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {field.value === 'exclusive'
                    ? t(
                        'Only admins and allowlisted users can see and use this route line. Configure allowed users in the Access Control tab.'
                      )
                    : t(
                        'All users can see and use this route line unless explicitly hidden for specific users in the Access Control tab.'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='grid gap-3 rounded-lg border p-3'>
            <FormField
              control={form.control}
              name='enabled'
              render={({ field }) => (
                <FormItem className='flex items-center justify-between gap-3'>
                  <div className='grid gap-0.5'>
                    <FormLabel>{t('Enabled')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Disabled lines stay saved but cannot be selected later.'
                      )}
                    </FormDescription>
                  </div>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='visible'
              render={({ field }) => (
                <FormItem className='flex items-center justify-between gap-3'>
                  <div className='grid gap-0.5'>
                    <FormLabel>{t('Visible')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Visible lines can be shown on pricing and selection pages.'
                      )}
                    </FormDescription>
                  </div>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </FormItem>
              )}
            />
          </div>
        </form>
      </Form>
    </Dialog>
  )
}

export function ModelPriceDialog(props: {
  line: RouteLine | null
  editingPrice: RouteLineModelPrice | null
  presetModelName?: string
  isPending: boolean
  onClose: () => void
  onSubmit: (data: {
    routeLineId: number
    payload: SaveModelPricePayload
  }) => void
}) {
  const { t } = useTranslation()
  const form = useForm<ModelPriceFormValues>({
    resolver: zodResolver(modelPriceSchema),
    defaultValues: {
      modelName: '',
      billingMode: 'ratio',
      ratio: 1,
      perRequestPrice: 0,
      priceExpression: '',
      description: '',
      enabled: true,
    },
  })

  useEffect(() => {
    if (!props.line) return
    if (props.editingPrice) {
      form.reset({
        modelName: props.editingPrice.modelName,
        billingMode: props.editingPrice
          .billingMode as ModelPriceFormValues['billingMode'],
        ratio: props.editingPrice.ratio ?? 1,
        perRequestPrice: props.editingPrice.perRequestPrice ?? 0,
        priceExpression: props.editingPrice.priceExpression ?? '',
        description: props.editingPrice.description,
        enabled: props.editingPrice.enabled,
      })
      return
    }
    form.reset({
      modelName: props.presetModelName ?? '',
      billingMode: 'ratio',
      ratio: 1,
      perRequestPrice: 0,
      priceExpression: '',
      description: '',
      enabled: true,
    })
  }, [form, props.editingPrice, props.line, props.presetModelName])

  const selectedBillingMode = form.watch('billingMode')
  const modelSuggestions = useMemo(
    () => getRouteLineModelSuggestions(props.line),
    [props.line]
  )

  const handleSubmit = form.handleSubmit((values) => {
    if (!props.line) return
    const payload: SaveModelPricePayload = {
      model_name: values.modelName.trim(),
      billing_mode: values.billingMode,
      description: values.description.trim(),
      enabled: values.enabled,
    }
    if (values.billingMode === 'ratio') payload.ratio = values.ratio
    if (values.billingMode === 'per_request') {
      payload.per_request_price = values.perRequestPrice
    }
    if (values.billingMode === 'expression') {
      payload.price_expression = values.priceExpression.trim()
    }
    props.onSubmit({
      routeLineId: props.line.id,
      payload,
    })
  })

  return (
    <Dialog
      open={props.line !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={props.editingPrice ? t('Edit model price') : t('Add model price')}
      description={props.line?.name}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={props.onClose}
            disabled={props.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form={MODEL_PRICE_FORM_ID}
            disabled={props.isPending}
          >
            {props.isPending ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form
          id={MODEL_PRICE_FORM_ID}
          className='grid gap-4'
          onSubmit={handleSubmit}
        >
          {props.line && props.line.bindings.length === 0 && (
            <div className='border-border/70 bg-muted/30 text-muted-foreground rounded-lg border border-dashed p-3 text-sm'>
              {t(
                'Bind a channel first to collect model suggestions. You can still enter a model name manually.'
              )}
            </div>
          )}
          {modelSuggestions.length > 0 && !props.editingPrice && (
            <div className='grid gap-2 rounded-lg border p-3'>
              <div className='text-muted-foreground text-xs font-medium'>
                {t('Model suggestions from bound channels')}
              </div>
              <div className='flex max-h-28 flex-wrap gap-1 overflow-y-auto'>
                {modelSuggestions.map((model) => (
                  <Button
                    key={model}
                    type='button'
                    variant='outline'
                    size='sm'
                    className='h-6 px-2 font-mono text-xs'
                    onClick={() =>
                      form.setValue('modelName', model, {
                        shouldDirty: true,
                        shouldValidate: true,
                      })
                    }
                  >
                    {model}
                  </Button>
                ))}
              </div>
            </div>
          )}

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='modelName'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Model name')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='gpt-4.1'
                      autoComplete='off'
                      disabled={props.editingPrice !== null}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {props.editingPrice
                      ? t('Delete and recreate this price to rename the model.')
                      : t('Submitting the same model name updates its rule.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='billingMode'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Billing mode')}</FormLabel>
                  <Select
                    items={[
                      { value: 'ratio', label: t('Official price ratio') },
                      { value: 'per_request', label: t('Per request') },
                      { value: 'expression', label: t('Expression') },
                    ]}
                    value={field.value}
                    onValueChange={field.onChange}
                  >
                    <FormControl>
                      <SelectTrigger className='w-full'>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        <SelectItem value='ratio'>
                          {t('Official price ratio')}
                        </SelectItem>
                        <SelectItem value='per_request'>
                          {t('Per request')}
                        </SelectItem>
                        <SelectItem value='expression'>
                          {t('Expression')}
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          {selectedBillingMode === 'ratio' && (
            <FormField
              control={form.control}
              name='ratio'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Ratio')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      inputMode='decimal'
                      step='0.01'
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 0))
                      }
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Example: 0.25 means 25% of the official price.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          )}

          {selectedBillingMode === 'per_request' && (
            <FormField
              control={form.control}
              name='perRequestPrice'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Per-request price')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      inputMode='decimal'
                      step='0.001'
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 0))
                      }
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('One request consumes this fixed price.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          )}

          {selectedBillingMode === 'expression' && (
            <FormField
              control={form.control}
              name='priceExpression'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Price expression')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Reserved for image size, count, quality, or other dynamic billing rules.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          )}

          <FormField
            control={form.control}
            name='description'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Description')}</FormLabel>
                <FormControl>
                  <Textarea rows={2} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between gap-3 rounded-lg border p-3'>
                <FormLabel>{t('Enabled')}</FormLabel>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </form>
      </Form>
    </Dialog>
  )
}

export function ChannelBindingDialog(props: {
  line: RouteLine | null
  editingBinding: RouteLineBinding | null
  channels: ChannelOption[]
  isChannelsLoading: boolean
  channelsError?: unknown
  isPending: boolean
  onClose: () => void
  onSubmit: (data: { routeLineId: number; payload: SaveBindingPayload }) => void
}) {
  const { t } = useTranslation()
  const form = useForm<BindingFormValues>({
    resolver: zodResolver(bindingSchema),
    defaultValues: {
      channelId: 0,
      priority: 0,
      nonStreamPriority: '',
      weight: 100,
      description: '',
      isDefault: false,
      enabled: true,
    },
  })

  useEffect(() => {
    if (!props.line) return
    if (props.editingBinding) {
      form.reset({
        channelId: props.editingBinding.channelId,
        priority: props.editingBinding.priority,
        nonStreamPriority:
          props.editingBinding.nonStreamPriority === null
            ? ''
            : String(props.editingBinding.nonStreamPriority),
        weight: props.editingBinding.weight,
        description: props.editingBinding.description,
        isDefault: props.editingBinding.isDefault,
        enabled: props.editingBinding.enabled,
      })
      return
    }
    form.reset({
      channelId: 0,
      priority: 0,
      nonStreamPriority: '',
      weight: 100,
      description: '',
      isDefault: false,
      enabled: true,
    })
  }, [form, props.editingBinding, props.line])

  const selectedChannelId = form.watch('channelId')
  useEffect(() => {
    if (!props.line || props.editingBinding || selectedChannelId <= 0) return
    const existing = props.line.bindings.find(
      (binding) => binding.channelId === selectedChannelId
    )
    form.setValue('priority', existing?.priority ?? 0)
    form.setValue(
      'nonStreamPriority',
      existing?.nonStreamPriority != null
        ? String(existing.nonStreamPriority)
        : ''
    )
    form.setValue('weight', existing?.weight ?? 100)
    form.setValue('description', existing?.description ?? '')
    form.setValue('isDefault', existing?.isDefault ?? false)
    form.setValue('enabled', existing?.enabled ?? true)
  }, [form, props.editingBinding, props.line, selectedChannelId])

  const handleSubmit = form.handleSubmit((values) => {
    if (!props.line) return
    const nonStreamPriorityText = values.nonStreamPriority.trim()
    props.onSubmit({
      routeLineId: props.line.id,
      payload: {
        channel_id: values.channelId,
        is_default: values.isDefault,
        enabled: values.enabled,
        priority: values.priority,
        non_stream_priority:
          nonStreamPriorityText === '' ? null : Number(nonStreamPriorityText),
        weight: values.weight,
        description: values.description.trim(),
      },
    })
  })

  return (
    <Dialog
      open={props.line !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={
        props.editingBinding ? t('Edit channel binding') : t('Bind channel')
      }
      description={props.line?.name}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={props.onClose}
            disabled={props.isPending}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form={BINDING_FORM_ID}
            disabled={props.isPending}
          >
            {props.isPending ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form
          id={BINDING_FORM_ID}
          className='grid gap-4'
          onSubmit={handleSubmit}
        >
          {Boolean(props.channelsError) && (
            <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border px-3 py-2 text-xs'>
              {getApiErrorMessage(props.channelsError, t('Request failed'))}
            </div>
          )}
          <FormField
            control={form.control}
            name='channelId'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Channel')}</FormLabel>
                <FormControl>
                  <ChannelCombobox
                    channels={props.channels}
                    value={field.value}
                    onValueChange={field.onChange}
                    disabled={props.editingBinding !== null}
                    isLoading={props.isChannelsLoading}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Submitting an already bound channel updates its binding.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='priority'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Priority')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      inputMode='numeric'
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 0))
                      }
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='weight'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Weight')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      inputMode='numeric'
                      value={field.value}
                      onChange={(event) =>
                        field.onChange(Number(event.target.value || 0))
                      }
                      onBlur={field.onBlur}
                      name={field.name}
                      ref={field.ref}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='nonStreamPriority'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Non-streaming priority')}</FormLabel>
                <FormControl>
                  <Input
                    {...field}
                    type='text'
                    inputMode='numeric'
                  />
                </FormControl>
                <FormDescription>
                  {t('Leave blank to use the default priority.')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='description'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Description')}</FormLabel>
                <FormControl>
                  <Textarea rows={2} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='isDefault'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between gap-3 rounded-lg border p-3'>
                <div className='grid gap-0.5'>
                  <FormLabel>{t('Default for this channel')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Only one route line can be the default for the same channel. Enabling this clears other defaults for that channel.'
                    )}
                  </FormDescription>
                </div>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <FormItem className='flex items-center justify-between gap-3 rounded-lg border p-3'>
                <FormLabel>{t('Enabled')}</FormLabel>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </FormItem>
            )}
          />
        </form>
      </Form>
    </Dialog>
  )
}
