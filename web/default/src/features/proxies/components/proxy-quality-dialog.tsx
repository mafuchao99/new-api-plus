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
import dayjs from 'dayjs'
import {
  AlertTriangle,
  CheckCircle2,
  Globe,
  RefreshCw,
  ShieldAlert,
  XCircle,
} from 'lucide-react'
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
import { cn } from '@/lib/utils'

import { getLatencyColorClass, getQualityGradeClass } from '../constants'
import type { ProxyNode, ProxyQualityItem } from '../types'

interface ProxyQualityDialogProps {
  proxy: ProxyNode | null
  checking: boolean
  onClose: () => void
  onRecheck: (proxy: ProxyNode) => void
}

function getTargetDisplayName(target: string): string {
  switch (target) {
    case 'base_connectivity':
      return 'Exit Connectivity'
    case 'gemini':
      return 'Google Gemini API'
    case 'openai':
      return 'OpenAI API'
    case 'anthropic':
      return 'Anthropic Claude API'
    case 'grok':
      return 'xAI Grok API'
    default:
      return target
  }
}

function renderStatusBadge(status: ProxyQualityItem['status']) {
  switch (status) {
    case 'pass':
      return (
        <Badge
          variant='outline'
          className='gap-1 border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
        >
          <CheckCircle2 className='size-3' />
          PASS
        </Badge>
      )
    case 'warn':
      return (
        <Badge
          variant='outline'
          className='gap-1 border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'
        >
          <AlertTriangle className='size-3' />
          WARN
        </Badge>
      )
    case 'challenge':
      return (
        <Badge
          variant='outline'
          className='gap-1 border-orange-500/30 bg-orange-500/10 text-orange-700 dark:text-orange-300'
        >
          <ShieldAlert className='size-3' />
          CHALLENGE
        </Badge>
      )
    default:
      return (
        <Badge
          variant='outline'
          className='gap-1 border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'
        >
          <XCircle className='size-3' />
          FAIL
        </Badge>
      )
  }
}

export function ProxyQualityDialog(props: ProxyQualityDialogProps) {
  const { t } = useTranslation()
  const proxy = props.proxy

  return (
    <Dialog
      open={proxy !== null}
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
    >
      <DialogContent className='max-h-[88vh] overflow-y-auto sm:max-w-2xl'>
        {proxy && (
          <>
            <DialogHeader>
              <DialogTitle className='flex flex-wrap items-center gap-2'>
                <span>{proxy.name}</span>
                {proxy.quality_grade && (
                  <Badge
                    variant='outline'
                    className={cn(
                      'font-semibold',
                      getQualityGradeClass(proxy.quality_grade)
                    )}
                  >
                    {t('Grade {{grade}}', { grade: proxy.quality_grade })} ·{' '}
                    {proxy.quality_score}/100
                  </Badge>
                )}
              </DialogTitle>
              <DialogDescription className='font-mono text-xs'>
                {proxy.masked_url}
              </DialogDescription>
            </DialogHeader>

            <div className='bg-muted/35 grid grid-cols-1 gap-3 rounded-lg border p-3.5 sm:grid-cols-3'>
              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Exit IP & Region')}
                </div>
                <div className='mt-1 flex items-center gap-1.5 font-mono text-xs font-medium'>
                  <Globe className='text-muted-foreground size-3.5 shrink-0' />
                  <span>{proxy.exit_ip || '-'}</span>
                  {proxy.country_code && (
                    <Badge variant='secondary' className='px-1.5 py-0 text-[10px]'>
                      {proxy.country_code}
                    </Badge>
                  )}
                </div>
                {(proxy.country || proxy.city) && (
                  <div className='text-muted-foreground mt-0.5 text-[11px]'>
                    {[proxy.country, proxy.region, proxy.city]
                      .filter(Boolean)
                      .join(' · ')}
                  </div>
                )}
              </div>

              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Base Latency')}
                </div>
                <div
                  className={cn(
                    'mt-1 font-mono text-sm font-semibold',
                    getLatencyColorClass(proxy.latency_ms)
                  )}
                >
                  {proxy.latency_ms > 0 ? `${proxy.latency_ms} ms` : '-'}
                </div>
              </div>

              <div>
                <div className='text-muted-foreground text-xs'>
                  {t('Last Checked')}
                </div>
                <div className='mt-1 text-xs font-medium'>
                  {proxy.last_checked_at > 0
                    ? dayjs.unix(proxy.last_checked_at).format('YYYY-MM-DD HH:mm:ss')
                    : t('Never')}
                </div>
              </div>
            </div>

            {proxy.quality_detail_list.length === 0 ? (
              <div className='text-muted-foreground rounded-lg border border-dashed py-8 text-center text-sm'>
                {t(
                  'No AI upstream quality check report yet. Click Re-run Quality Check to probe Gemini, OpenAI, Anthropic, and Grok.'
                )}
              </div>
            ) : (
              <div className='divide-y overflow-hidden rounded-lg border'>
                {proxy.quality_detail_list.map((item) => (
                  <div
                    key={item.target}
                    className='flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-sm'
                  >
                    <div className='min-w-0 flex-1'>
                      <div className='flex items-center gap-2 font-medium'>
                        <span>{getTargetDisplayName(item.target)}</span>
                        {renderStatusBadge(item.status)}
                      </div>
                      <div className='text-muted-foreground mt-0.5 text-xs'>
                        {item.message}
                        {item.cf_ray ? ` (CF-Ray: ${item.cf_ray})` : ''}
                      </div>
                    </div>
                    <div className='flex items-center gap-3 font-mono text-xs'>
                      {item.http_status > 0 && (
                        <Badge variant='secondary'>HTTP {item.http_status}</Badge>
                      )}
                      <span
                        className={cn(
                          'w-16 text-right',
                          getLatencyColorClass(item.latency_ms)
                        )}
                      >
                        {item.latency_ms > 0 ? `${item.latency_ms} ms` : '-'}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            )}

            <DialogFooter>
              <Button variant='outline' onClick={props.onClose}>
                {t('Close')}
              </Button>
              <Button
                disabled={props.checking}
                onClick={() => props.onRecheck(proxy)}
              >
                <RefreshCw
                  className={cn(
                    'mr-1.5 size-3.5',
                    props.checking && 'animate-spin'
                  )}
                />
                {t('Re-run Quality Check')}
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
