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
import { useQuery } from '@tanstack/react-query'
import { Radio } from 'lucide-react'
import { useTranslation } from 'react-i18next'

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
import { Skeleton } from '@/components/ui/skeleton'

import { getProxyBoundChannels, getProxyPoolBoundChannels } from '../api'

export interface BoundChannelsTarget {
  kind: 'proxy' | 'pool'
  id: number
  name: string
}

interface ProxyBoundChannelsDialogProps {
  target: BoundChannelsTarget | null
  onClose: () => void
}

export function ProxyBoundChannelsDialog(props: ProxyBoundChannelsDialogProps) {
  const { t } = useTranslation()
  const target = props.target

  const channelsQuery = useQuery({
    queryKey: ['proxy-bound-channels', target?.kind, target?.id],
    enabled: target !== null,
    queryFn: ({ signal }) => {
      if (!target) return Promise.resolve([])
      if (target.kind === 'proxy') {
        return getProxyBoundChannels(target.id, signal)
      }
      return getProxyPoolBoundChannels(target.id, signal)
    },
  })

  const channels = channelsQuery.data ?? []

  let bodyContent: React.ReactNode
  if (channelsQuery.isLoading) {
    bodyContent = (
      <div className='space-y-2'>
        <Skeleton className='h-10 w-full' />
        <Skeleton className='h-10 w-full' />
      </div>
    )
  } else if (channels.length === 0) {
    bodyContent = (
      <div className='text-muted-foreground rounded-lg border border-dashed py-6 text-center text-sm'>
        {t('No channels bound yet')}
      </div>
    )
  } else {
    bodyContent = (
      <div className='max-h-72 divide-y overflow-y-auto rounded-lg border'>
        {channels.map((ch) => (
          <div
            key={ch.id}
            className='flex items-center justify-between gap-2 px-3 py-2 text-sm'
          >
            <div className='min-w-0 flex-1'>
              <div className='truncate font-medium'>{ch.name}</div>
              <div className='text-muted-foreground font-mono text-xs'>
                #{ch.id}
              </div>
            </div>
            <Badge
              variant={ch.status === 1 ? 'outline' : 'secondary'}
              className={
                ch.status === 1
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                  : ''
              }
            >
              {ch.status === 1 ? t('Enabled') : t('Disabled')}
            </Badge>
          </div>
        ))}
      </div>
    )
  }

  return (
    <Dialog
      open={target !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle className='flex items-center gap-2'>
            <Radio className='size-4' />
            {t('Bound Channels')}
          </DialogTitle>
          <DialogDescription>
            {target
              ? t('Channels currently routed through {{name}}', {
                  name: target.name,
                })
              : ''}
          </DialogDescription>
        </DialogHeader>

        {bodyContent}

        <DialogFooter>
          <Button variant='outline' onClick={props.onClose}>
            {t('Close')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
