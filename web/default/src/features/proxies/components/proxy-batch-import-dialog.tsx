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
import { CheckCircle2, Upload } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'

import type { ProxyBatchImportInput, ProxyBatchImportResult } from '../types'

interface ProxyBatchImportDialogProps {
  open: boolean
  submitting: boolean
  result: ProxyBatchImportResult | null
  onOpenChange: (open: boolean) => void
  onSubmit: (payload: ProxyBatchImportInput) => void
}

export function ProxyBatchImportDialog(props: ProxyBatchImportDialogProps) {
  const { t } = useTranslation()
  const [rawText, setRawText] = useState('')
  const [tags, setTags] = useState('')
  const [weight, setWeight] = useState('1')
  const [remark, setRemark] = useState('')

  useEffect(() => {
    if (!props.open) {
      setRawText('')
      setTags('')
      setWeight('1')
      setRemark('')
    }
  }, [props.open])

  const lineCount = useMemo(
    () =>
      rawText
        .split('\n')
        .map((line) => line.trim())
        .filter((line) => line.length > 0 && !line.startsWith('#')).length,
    [rawText]
  )

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (lineCount === 0) return
    props.onSubmit({
      raw_text: rawText,
      tags: tags.trim(),
      weight: Math.min(1000, Math.max(1, Number(weight) || 1)),
      remark: remark.trim(),
    })
  }

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle className='flex items-center gap-2'>
            <Upload className='size-4' />
            {t('Batch Import Proxies')}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Paste one proxy URL per line. Duplicates are skipped automatically and newly imported nodes will be probed in the background.'
            )}
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className='space-y-4'>
          <div className='space-y-1.5'>
            <div className='flex items-center justify-between'>
              <Label htmlFor='batch-proxy-lines'>{t('Proxy List')}</Label>
              <Badge variant='secondary' className='text-xs'>
                {t('{{count}} lines detected', { count: lineCount })}
              </Badge>
            </div>
            <Textarea
              id='batch-proxy-lines'
              rows={7}
              value={rawText}
              onChange={(e) => setRawText(e.target.value)}
              className='font-mono text-xs'
              placeholder={`socks5://user:pass@jp1.example.com:1080\nhttp://sg1.example.com:8080\nsocks5h://user:pass@eu1.example.com:1080`}
            />
            <p className='text-muted-foreground text-xs'>
              {t(
                'Supported protocols: http, https, socks5, socks5h. Lines starting with # are ignored.'
              )}
            </p>
          </div>

          <div className='grid grid-cols-1 gap-3 sm:grid-cols-3'>
            <div className='space-y-1.5 sm:col-span-2'>
              <Label htmlFor='batch-proxy-tags'>
                {t('Default Tags (Optional)')}
              </Label>
              <Input
                id='batch-proxy-tags'
                value={tags}
                onChange={(e) => setTags(e.target.value)}
                placeholder={t('e.g. jp, residential')}
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='batch-proxy-weight'>{t('Default Weight')}</Label>
              <Input
                id='batch-proxy-weight'
                type='number'
                min={1}
                max={1000}
                value={weight}
                onChange={(e) => setWeight(e.target.value)}
              />
            </div>

            <div className='space-y-1.5 sm:col-span-3'>
              <Label htmlFor='batch-proxy-remark'>
                {t('Default Remark (Optional)')}
              </Label>
              <Input
                id='batch-proxy-remark'
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                placeholder={t('Optional batch note')}
              />
            </div>
          </div>

          {props.result && (
            <div className='bg-muted/40 space-y-2 rounded-lg border p-3 text-xs'>
              <div className='flex flex-wrap items-center gap-2 font-medium'>
                <CheckCircle2 className='size-4 text-emerald-500' />
                <span>{t('Import Completed')}</span>
                <Badge variant='outline' className='text-emerald-600'>
                  {t('Created: {{count}}', { count: props.result.created })}
                </Badge>
                <Badge variant='outline'>
                  {t('Skipped: {{count}}', { count: props.result.skipped })}
                </Badge>
                {props.result.invalid > 0 && (
                  <Badge variant='outline' className='text-rose-600'>
                    {t('Invalid: {{count}}', { count: props.result.invalid })}
                  </Badge>
                )}
              </div>
              {props.result.errors && props.result.errors.length > 0 && (
                <ul className='text-destructive list-disc space-y-0.5 pl-5 font-mono'>
                  {props.result.errors.map((errMsg) => (
                    <li key={errMsg}>{errMsg}</li>
                  ))}
                </ul>
              )}
            </div>
          )}

          <DialogFooter>
            <Button
              type='button'
              variant='outline'
              onClick={() => props.onOpenChange(false)}
            >
              {t('Close')}
            </Button>
            <Button
              type='submit'
              disabled={props.submitting || lineCount === 0}
            >
              {t('Import Proxies')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
