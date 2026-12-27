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
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  createRouteLine,
  createRouteSlot,
  deleteBinding,
  deleteModelPrice,
  fetchChannels,
  fetchRouteLines,
  fetchRouteSlots,
  getApiErrorMessage,
  saveBinding,
  saveModelPrice,
  setRouteLineEnabled,
  setRouteSlotDefaultLine,
  updateRouteLine,
  updateRouteSlot,
} from './api'
import type {
  RouteLinePayload,
  RouteSlotPayload,
  SaveBindingPayload,
  SaveModelPricePayload,
} from './types'

const ROUTE_LINES_QUERY_KEY = ['route-lines'] as const
const ROUTE_SLOTS_QUERY_KEY = ['route-slots'] as const
const ROUTE_LINE_CHANNELS_QUERY_KEY = ['route-line-channels'] as const

export function useRouteLinesData(options: { channelsEnabled: boolean }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const linesQuery = useQuery({
    queryKey: ROUTE_LINES_QUERY_KEY,
    queryFn: ({ signal }) => fetchRouteLines(signal),
  })

  const slotsQuery = useQuery({
    queryKey: ROUTE_SLOTS_QUERY_KEY,
    queryFn: ({ signal }) => fetchRouteSlots(signal),
  })

  const channelsQuery = useQuery({
    queryKey: ROUTE_LINE_CHANNELS_QUERY_KEY,
    queryFn: ({ signal }) => fetchChannels(signal),
    enabled: options.channelsEnabled,
  })

  const invalidateLines = useCallback(
    () => queryClient.invalidateQueries({ queryKey: ROUTE_LINES_QUERY_KEY }),
    [queryClient]
  )

  const invalidateSlotsAndLines = useCallback(
    () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: ROUTE_SLOTS_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: ROUTE_LINES_QUERY_KEY }),
      ]),
    [queryClient]
  )

  const saveSlotMutation = useMutation({
    mutationFn: ({ id, payload }: { id?: number; payload: RouteSlotPayload }) =>
      id ? updateRouteSlot(id, payload) : createRouteSlot(payload),
    onSuccess: async (_data, variables) => {
      toast.success(
        variables.id
          ? t('Route slot updated successfully')
          : t('Route slot created successfully')
      )
      await invalidateSlotsAndLines()
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to save route slot')))
    },
  })

  const createLineMutation = useMutation({
    mutationFn: (payload: RouteLinePayload) => createRouteLine(payload),
    onSuccess: async () => {
      toast.success(t('Route line created successfully'))
      await Promise.all([
        invalidateLines(),
        queryClient.invalidateQueries({ queryKey: ['user-route-access'] }),
      ])
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to create route line')))
    },
  })

  const updateLineMutation = useMutation({
    mutationFn: ({ id, payload }: { id: number; payload: RouteLinePayload }) =>
      updateRouteLine(id, payload),
    onSuccess: async () => {
      toast.success(t('Route line updated successfully'))
      await Promise.all([
        invalidateSlotsAndLines(),
        queryClient.invalidateQueries({ queryKey: ['route-line-access'] }),
        queryClient.invalidateQueries({ queryKey: ['user-route-access'] }),
      ])
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to update route line')))
    },
  })

  const setSlotDefaultLineMutation = useMutation({
    mutationFn: ({
      slotId,
      defaultRouteLineId,
    }: {
      slotId: number
      defaultRouteLineId: number | null
    }) => setRouteSlotDefaultLine(slotId, defaultRouteLineId),
    onSuccess: async () => {
      toast.success(t('Route slot updated successfully'))
      await invalidateSlotsAndLines()
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to save route slot')))
    },
  })

  const toggleLineEnabledMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: number; enabled: boolean }) =>
      setRouteLineEnabled(id, enabled),
    onSuccess: async () => {
      toast.success(t('Route line updated successfully'))
      await invalidateSlotsAndLines()
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to update route line')))
    },
  })

  const saveModelPriceMutation = useMutation({
    mutationFn: ({
      routeLineId,
      payload,
    }: {
      routeLineId: number
      payload: SaveModelPricePayload
    }) => saveModelPrice(routeLineId, payload),
    onSuccess: async () => {
      toast.success(t('Model price saved successfully'))
      await invalidateLines()
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to save model price')))
    },
  })

  const deleteModelPriceMutation = useMutation({
    mutationFn: ({
      routeLineId,
      priceId,
    }: {
      routeLineId: number
      priceId: number
    }) => deleteModelPrice(routeLineId, priceId),
    onSuccess: async () => {
      toast.success(t('Model price deleted successfully'))
      await invalidateLines()
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to delete model price')))
    },
  })

  const saveBindingMutation = useMutation({
    mutationFn: ({
      routeLineId,
      payload,
    }: {
      routeLineId: number
      payload: SaveBindingPayload
    }) => saveBinding(routeLineId, payload),
    onSuccess: async () => {
      toast.success(t('Channel binding saved successfully'))
      await invalidateLines()
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, t('Failed to save channel binding')))
    },
  })

  const deleteBindingMutation = useMutation({
    mutationFn: ({
      routeLineId,
      bindingId,
    }: {
      routeLineId: number
      bindingId: number
    }) => deleteBinding(routeLineId, bindingId),
    onSuccess: async () => {
      toast.success(t('Channel binding deleted successfully'))
      await invalidateLines()
    },
    onError: (err: unknown) => {
      toast.error(
        getApiErrorMessage(err, t('Failed to delete channel binding'))
      )
    },
  })

  const refresh = useCallback(() => {
    void Promise.all([linesQuery.refetch(), slotsQuery.refetch()])
  }, [linesQuery, slotsQuery])

  return {
    slots: slotsQuery.data ?? [],
    lines: linesQuery.data ?? [],
    channels: channelsQuery.data ?? [],
    isLoading: linesQuery.isLoading || slotsQuery.isLoading,
    isFetching: linesQuery.isFetching || slotsQuery.isFetching,
    isChannelsLoading: channelsQuery.isLoading,
    error: linesQuery.error,
    slotsError: slotsQuery.error,
    channelsError: channelsQuery.error,
    refresh,
    saveSlotMutation,
    setSlotDefaultLineMutation,
    createLineMutation,
    updateLineMutation,
    toggleLineEnabledMutation,
    saveModelPriceMutation,
    deleteModelPriceMutation,
    saveBindingMutation,
    deleteBindingMutation,
  }
}
