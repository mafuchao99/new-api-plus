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
import { LayoutGrid, List, Plus, RefreshCw, Search, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

import {
  SettingsPageActionsPortal,
  SettingsPageTitleStatusPortal,
} from '../../components/settings-page-context'
import { getApiErrorMessage } from './api'
import { RouteLineDetailSheet } from './components/route-line-detail-sheet'
import {
  ChannelBindingDialog,
  ModelPriceDialog,
  RouteLineFormDialog,
  RouteSlotDialog,
} from './components/route-line-dialogs'
import { RouteLineList } from './components/route-line-list'
import { SlotSidebar } from './components/slot-sidebar'
import type {
  DeleteTarget,
  DetailSheetTab,
  LineStatusFilter,
  LineViewMode,
  RouteLine,
  RouteLineBinding,
  RouteLineModelPrice,
  RouteSlot,
  SlotFilterValue,
} from './types'
import { useRouteLinesData } from './use-route-lines-data'

function matchesSearchQuery(line: RouteLine, query: string): boolean {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  if (terms.length === 0) return true

  const haystack = [
    line.name,
    line.code,
    line.description,
    line.remark,
    line.slot?.name ?? '',
    line.slot?.code ?? '',
    ...line.modelPrices.map((price) => price.modelName),
    ...line.bindings.map(
      (binding) =>
        `${binding.channelName} ${binding.channelType} ${binding.channelModels}`
    ),
  ]
    .join(' ')
    .toLowerCase()

  return terms.every((term) => haystack.includes(term))
}

function matchesStatusFilter(
  line: RouteLine,
  filter: LineStatusFilter
): boolean {
  switch (filter) {
    case 'enabled':
      return line.enabled
    case 'disabled':
      return !line.enabled
    case 'hidden':
      return !line.visible
    default:
      return true
  }
}

export function RouteLinesSection() {
  const { t } = useTranslation()

  const [selectedSlot, setSelectedSlot] = useState<SlotFilterValue>('all')
  const [searchQuery, setSearchQuery] = useState('')
  const [statusFilter, setStatusFilter] = useState<LineStatusFilter>('all')
  const [viewMode, setViewMode] = useState<LineViewMode>('grouped')

  // Detail drawer state
  const [detailLineId, setDetailLineId] = useState<number | null>(null)
  const [detailTab, setDetailTab] = useState<DetailSheetTab>('prices')

  // Dialog states
  const [slotDialogOpen, setSlotDialogOpen] = useState(false)
  const [editingSlot, setEditingSlot] = useState<RouteSlot | null>(null)

  const [lineDialogOpen, setLineDialogOpen] = useState(false)
  const [editingLine, setEditingLine] = useState<RouteLine | null>(null)
  const [presetSlotId, setPresetSlotId] = useState<number | undefined>(
    undefined
  )

  const [modelPriceLineId, setModelPriceLineId] = useState<number | null>(null)
  const [editingModelPrice, setEditingModelPrice] =
    useState<RouteLineModelPrice | null>(null)
  const [presetModelName, setPresetModelName] = useState<string | undefined>(
    undefined
  )

  const [bindingLineId, setBindingLineId] = useState<number | null>(null)
  const [editingBinding, setEditingBinding] = useState<RouteLineBinding | null>(
    null
  )

  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget | null>(null)
  const [deletingPriceId, setDeletingPriceId] = useState<number | null>(null)
  const [deletingBindingId, setDeletingBindingId] = useState<number | null>(
    null
  )

  const data = useRouteLinesData({
    channelsEnabled: bindingLineId !== null,
  })

  const sortedSlots = useMemo(
    () => [...data.slots].sort((a, b) => a.sort - b.sort || a.id - b.id),
    [data.slots]
  )

  const sortedLines = useMemo(
    () => [...data.lines].sort((a, b) => a.sort - b.sort || a.id - b.id),
    [data.lines]
  )

  const lineById = useMemo(
    () => new Map(sortedLines.map((line) => [line.id, line])),
    [sortedLines]
  )

  const slotById = useMemo(
    () => new Map(sortedSlots.map((slot) => [slot.id, slot])),
    [sortedSlots]
  )

  const filteredLines = useMemo(() => {
    return sortedLines.filter((line) => {
      if (selectedSlot === 'unassigned' && line.slotId) return false
      if (typeof selectedSlot === 'number' && line.slotId !== selectedSlot) {
        return false
      }
      if (!matchesStatusFilter(line, statusFilter)) return false
      if (!matchesSearchQuery(line, searchQuery)) return false
      return true
    })
  }, [searchQuery, selectedSlot, sortedLines, statusFilter])

  const detailLine =
    detailLineId !== null ? (lineById.get(detailLineId) ?? null) : null
  const detailSlot = detailLine?.slotId
    ? (slotById.get(detailLine.slotId) ?? null)
    : null
  const modelPriceLine =
    modelPriceLineId !== null ? (lineById.get(modelPriceLineId) ?? null) : null
  const bindingLine =
    bindingLineId !== null ? (lineById.get(bindingLineId) ?? null) : null

  const enabledLineCount = sortedLines.filter((line) => line.enabled).length
  const disabledLineCount = sortedLines.length - enabledLineCount
  const hiddenLineCount = sortedLines.filter((line) => !line.visible).length
  const modelPriceCount = sortedLines.reduce(
    (sum, line) => sum + line.modelPrices.length,
    0
  )
  const boundChannelCount = sortedLines.reduce(
    (sum, line) => sum + line.bindings.length,
    0
  )

  const hasActiveFilters = searchQuery.trim() !== '' || statusFilter !== 'all'

  const handleResetFilters = () => {
    setSearchQuery('')
    setStatusFilter('all')
  }

  const handleOpenCreateSlot = () => {
    setEditingSlot(null)
    setSlotDialogOpen(true)
  }

  const handleOpenEditSlot = (slot: RouteSlot) => {
    setEditingSlot(slot)
    setSlotDialogOpen(true)
  }

  const handleOpenCreateLine = (slotId?: number) => {
    setEditingLine(null)
    setPresetSlotId(
      slotId ?? (typeof selectedSlot === 'number' ? selectedSlot : undefined)
    )
    setLineDialogOpen(true)
  }

  const handleOpenEditLine = (line: RouteLine) => {
    setEditingLine(line)
    setPresetSlotId(undefined)
    setLineDialogOpen(true)
  }

  const handleOpenLineDetail = (line: RouteLine, tab: DetailSheetTab) => {
    setDetailLineId(line.id)
    setDetailTab(tab)
  }

  const handleSetSlotDefault = (slot: RouteSlot, line: RouteLine) => {
    data.saveSlotMutation.mutate({
      id: slot.id,
      payload: {
        code: slot.code,
        name: slot.name,
        icon: slot.icon,
        description: slot.description,
        default_route_line_id: line.id,
        enabled: slot.enabled,
        sort: slot.sort,
        remark: slot.remark,
      },
    })
  }

  const handleQuickToggleEnabled = (line: RouteLine) => {
    data.updateLineMutation.mutate({
      id: line.id,
      payload: {
        slot_id: line.slotId ?? null,
        code: line.code,
        name: line.name,
        description: line.description,
        default_ratio: line.defaultRatio ?? 1,
        visible: line.visible,
        enabled: !line.enabled,
        sort: line.sort,
        remark: line.remark,
      },
    })
  }

  const handleConfirmDelete = () => {
    if (!deleteTarget) return
    if (deleteTarget.type === 'model-price') {
      setDeletingPriceId(deleteTarget.price.id)
      data.deleteModelPriceMutation.mutate(
        {
          routeLineId: deleteTarget.line.id,
          priceId: deleteTarget.price.id,
        },
        {
          onSuccess: () => setDeleteTarget(null),
          onSettled: () => setDeletingPriceId(null),
        }
      )
      return
    }
    setDeletingBindingId(deleteTarget.binding.id)
    data.deleteBindingMutation.mutate(
      {
        routeLineId: deleteTarget.line.id,
        bindingId: deleteTarget.binding.id,
      },
      {
        onSuccess: () => setDeleteTarget(null),
        onSettled: () => setDeletingBindingId(null),
      }
    )
  }

  const deletePending =
    data.deleteModelPriceMutation.isPending ||
    data.deleteBindingMutation.isPending

  const deleteDialogTitle =
    deleteTarget?.type === 'binding'
      ? t('Delete channel binding')
      : t('Delete model price')

  let deleteDialogDescription = ''
  if (deleteTarget?.type === 'binding') {
    deleteDialogDescription = t(
      'Delete the binding between {{line}} and {{channel}}?',
      {
        line: deleteTarget.line.name,
        channel: deleteTarget.binding.channelName,
      }
    )
  } else if (deleteTarget?.type === 'model-price') {
    deleteDialogDescription = t(
      'Delete custom model price {{model}} from {{line}}?',
      {
        model: deleteTarget.price.modelName,
        line: deleteTarget.line.name,
      }
    )
  }

  const statusFilterOptions: {
    value: LineStatusFilter
    label: string
    count: number
  }[] = [
    { value: 'all', label: t('All'), count: sortedLines.length },
    { value: 'enabled', label: t('Enabled'), count: enabledLineCount },
    { value: 'disabled', label: t('Disabled'), count: disabledLineCount },
    { value: 'hidden', label: t('Hidden'), count: hiddenLineCount },
  ]

  return (
    <div className='flex flex-col gap-4'>
      <SettingsPageTitleStatusPortal>
        {data.isFetching && <Badge variant='outline'>{t('Loading')}</Badge>}
      </SettingsPageTitleStatusPortal>

      <SettingsPageActionsPortal>
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={handleOpenCreateSlot}
        >
          <Plus className='size-3.5' />
          {t('Create slot')}
        </Button>
        <Button type='button' size='sm' onClick={() => handleOpenCreateLine()}>
          <Plus className='size-3.5' />
          {t('Create line')}
        </Button>
        <Button
          type='button'
          variant='outline'
          size='icon-sm'
          onClick={data.refresh}
          disabled={data.isFetching}
          aria-label={t('Refresh')}
          title={t('Refresh')}
        >
          <RefreshCw
            className={cn('size-3.5', data.isFetching && 'animate-spin')}
          />
        </Button>
      </SettingsPageActionsPortal>

      {Boolean(data.error) && (
        <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border px-3 py-2 text-xs'>
          {getApiErrorMessage(data.error, t('Request failed'))}
        </div>
      )}
      {Boolean(data.slotsError) && (
        <div className='border-destructive/40 bg-destructive/5 text-destructive rounded-lg border px-3 py-2 text-xs'>
          {getApiErrorMessage(data.slotsError, t('Request failed'))}
        </div>
      )}

      {/* Compact summary + unified filter toolbar */}
      <div className='bg-card/60 border-border/80 flex flex-col gap-3 rounded-xl border p-3'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Organize route lines by slot, set per-model pricing overrides, and bind upstream channels.'
            )}
          </p>
          <div className='text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums'>
            <span>
              {t('Slots')}:{' '}
              <strong className='text-foreground font-semibold'>
                {sortedSlots.length}
              </strong>
            </span>
            <span aria-hidden='true'>·</span>
            <span>
              {t('Lines')}:{' '}
              <strong className='text-foreground font-semibold'>
                {enabledLineCount}/{sortedLines.length}
              </strong>
            </span>
            <span aria-hidden='true'>·</span>
            <span>
              {t('Model prices')}:{' '}
              <strong className='text-foreground font-semibold'>
                {modelPriceCount}
              </strong>
            </span>
            <span aria-hidden='true'>·</span>
            <span>
              {t('Bound channels')}:{' '}
              <strong className='text-foreground font-semibold'>
                {boundChannelCount}
              </strong>
            </span>
          </div>
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <div className='relative min-w-52 flex-1'>
            <Search
              className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
              aria-hidden='true'
            />
            <Input
              value={searchQuery}
              onChange={(event) => setSearchQuery(event.target.value)}
              placeholder={t('Search line name, code, model, or channel...')}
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
            {statusFilterOptions.map((option) => (
              <button
                key={option.value}
                type='button'
                onClick={() => setStatusFilter(option.value)}
                className={cn(
                  'inline-flex h-7 items-center gap-1 rounded-md px-2.5 text-xs font-medium transition-colors',
                  statusFilter === option.value
                    ? 'bg-background text-foreground shadow-xs'
                    : 'text-muted-foreground hover:text-foreground'
                )}
              >
                <span>{option.label}</span>
                <span className='tabular-nums opacity-65'>{option.count}</span>
              </button>
            ))}
          </div>

          <div
            role='group'
            aria-label={t('View mode')}
            className='bg-muted/60 inline-flex items-center rounded-lg p-0.5'
          >
            <button
              type='button'
              onClick={() => setViewMode('grouped')}
              className={cn(
                'inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium transition-colors',
                viewMode === 'grouped'
                  ? 'bg-background text-foreground shadow-xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
              title={t('Grouped by slot')}
            >
              <LayoutGrid className='size-3.5' aria-hidden='true' />
              <span className='hidden sm:inline'>{t('Grouped')}</span>
            </button>
            <button
              type='button'
              onClick={() => setViewMode('table')}
              className={cn(
                'inline-flex h-7 items-center gap-1 rounded-md px-2 text-xs font-medium transition-colors',
                viewMode === 'table'
                  ? 'bg-background text-foreground shadow-xs'
                  : 'text-muted-foreground hover:text-foreground'
              )}
              title={t('Flat table')}
            >
              <List className='size-3.5' aria-hidden='true' />
              <span className='hidden sm:inline'>{t('Table')}</span>
            </button>
          </div>
        </div>
      </div>

      {/* Master-Detail Layout: Left Slot Rail + Right Route Lines Workspace */}
      <div className='flex flex-col gap-4 lg:flex-row lg:items-start'>
        <SlotSidebar
          slots={sortedSlots}
          lines={sortedLines}
          lineById={lineById}
          selectedSlot={selectedSlot}
          onSelectSlot={setSelectedSlot}
          onCreateSlot={handleOpenCreateSlot}
          onEditSlot={handleOpenEditSlot}
        />

        <div className='min-w-0 flex-1'>
          <RouteLineList
            slots={sortedSlots}
            allLines={sortedLines}
            filteredLines={filteredLines}
            lineById={lineById}
            slotById={slotById}
            selectedSlot={selectedSlot}
            viewMode={viewMode}
            isLoading={data.isLoading}
            hasActiveFilters={hasActiveFilters}
            onResetFilters={handleResetFilters}
            onCreateSlot={handleOpenCreateSlot}
            onCreateLineInSlot={handleOpenCreateLine}
            onEditSlot={handleOpenEditSlot}
            onEditLine={handleOpenEditLine}
            onOpenLineDetail={handleOpenLineDetail}
            onSetSlotDefault={handleSetSlotDefault}
            onQuickToggleEnabled={handleQuickToggleEnabled}
            isUpdatingDefault={data.saveSlotMutation.isPending}
            isTogglingLine={data.updateLineMutation.isPending}
          />
        </div>
      </div>

      {/* Slide-over Route Line Detail Sheet */}
      <RouteLineDetailSheet
        line={detailLine}
        slot={detailSlot}
        open={detailLine !== null}
        activeTab={detailTab}
        onTabChange={setDetailTab}
        onOpenChange={(open) => {
          if (!open) setDetailLineId(null)
        }}
        onEditLine={handleOpenEditLine}
        onSetSlotDefault={handleSetSlotDefault}
        onAddModelPrice={(line, modelName) => {
          setEditingModelPrice(null)
          setPresetModelName(modelName)
          setModelPriceLineId(line.id)
        }}
        onEditModelPrice={(line, price) => {
          setEditingModelPrice(price)
          setPresetModelName(undefined)
          setModelPriceLineId(line.id)
        }}
        onDeleteModelPrice={(line, price) =>
          setDeleteTarget({ type: 'model-price', line, price })
        }
        onAddBinding={(line) => {
          setEditingBinding(null)
          setBindingLineId(line.id)
        }}
        onEditBinding={(line, binding) => {
          setEditingBinding(binding)
          setBindingLineId(line.id)
        }}
        onDeleteBinding={(line, binding) =>
          setDeleteTarget({ type: 'binding', line, binding })
        }
        deletingPriceId={deletingPriceId}
        deletingBindingId={deletingBindingId}
        isUpdatingDefault={data.saveSlotMutation.isPending}
      />

      {/* CRUD Dialogs */}
      <RouteSlotDialog
        open={slotDialogOpen}
        editingSlot={editingSlot}
        lines={sortedLines}
        isPending={data.saveSlotMutation.isPending}
        onOpenChange={(open) => {
          setSlotDialogOpen(open)
          if (!open) setEditingSlot(null)
        }}
        onSubmit={({ id, payload }) => {
          data.saveSlotMutation.mutate(
            { id, payload },
            {
              onSuccess: () => {
                setSlotDialogOpen(false)
                setEditingSlot(null)
              },
            }
          )
        }}
      />

      <RouteLineFormDialog
        open={lineDialogOpen}
        editingLine={editingLine}
        presetSlotId={presetSlotId}
        slots={sortedSlots}
        isPending={
          data.createLineMutation.isPending || data.updateLineMutation.isPending
        }
        onOpenChange={(open) => {
          setLineDialogOpen(open)
          if (!open) {
            setEditingLine(null)
            setPresetSlotId(undefined)
          }
        }}
        onSubmit={({ id, payload }) => {
          if (id) {
            data.updateLineMutation.mutate(
              { id, payload },
              {
                onSuccess: () => {
                  setLineDialogOpen(false)
                  setEditingLine(null)
                },
              }
            )
            return
          }
          data.createLineMutation.mutate(payload, {
            onSuccess: () => {
              setLineDialogOpen(false)
              setPresetSlotId(undefined)
            },
          })
        }}
      />

      <ModelPriceDialog
        line={modelPriceLine}
        editingPrice={editingModelPrice}
        presetModelName={presetModelName}
        isPending={data.saveModelPriceMutation.isPending}
        onClose={() => {
          setModelPriceLineId(null)
          setEditingModelPrice(null)
          setPresetModelName(undefined)
        }}
        onSubmit={({ routeLineId, payload }) => {
          data.saveModelPriceMutation.mutate(
            { routeLineId, payload },
            {
              onSuccess: () => {
                setModelPriceLineId(null)
                setEditingModelPrice(null)
                setPresetModelName(undefined)
              },
            }
          )
        }}
      />

      <ChannelBindingDialog
        line={bindingLine}
        editingBinding={editingBinding}
        channels={data.channels}
        isChannelsLoading={data.isChannelsLoading}
        channelsError={data.channelsError}
        isPending={data.saveBindingMutation.isPending}
        onClose={() => {
          setBindingLineId(null)
          setEditingBinding(null)
        }}
        onSubmit={({ routeLineId, payload }) => {
          data.saveBindingMutation.mutate(
            { routeLineId, payload },
            {
              onSuccess: () => {
                setBindingLineId(null)
                setEditingBinding(null)
              },
            }
          )
        }}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open && !deletePending) setDeleteTarget(null)
        }}
        title={deleteDialogTitle}
        desc={deleteDialogDescription}
        destructive
        isLoading={deletePending}
        confirmText={deletePending ? t('Deleting...') : t('Delete')}
        handleConfirm={handleConfirmDelete}
      />
    </div>
  )
}
