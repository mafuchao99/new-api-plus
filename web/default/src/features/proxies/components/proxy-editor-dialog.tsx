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
import { Link2, Sparkles } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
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

import {
  PROXY_FALLBACK_OPTIONS,
  PROXY_PROTOCOL_OPTIONS,
  PROXY_STATUS,
} from '../constants'
import type {
  ProxyFallbackMode,
  ProxyNode,
  ProxyProtocol,
  ProxyUpsertInput,
} from '../types'

interface ProxyEditorDialogProps {
  open: boolean
  editingProxy: ProxyNode | null
  allProxies: ProxyNode[]
  submitting: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (payload: ProxyUpsertInput, editingId: number | null) => void
}

function parseQuickProxyUrl(raw: string): {
  protocol: ProxyProtocol
  host: string
  port: number
  username: string
  password: string
} | null {
  const trimmed = raw.trim()
  if (!trimmed) return null
  const normalized = trimmed.includes('://') ? trimmed : `http://${trimmed}`
  try {
    const parsed = new URL(normalized)
    const scheme = parsed.protocol.replace(':', '').toLowerCase()
    if (
      scheme !== 'http' &&
      scheme !== 'https' &&
      scheme !== 'socks5' &&
      scheme !== 'socks5h'
    ) {
      return null
    }
    let port = Number(parsed.port)
    if (!parsed.port) {
      if (scheme === 'http') port = 80
      else if (scheme === 'https') port = 443
    }
    const host = parsed.hostname.replaceAll(/^\[|\]$/g, '')
    if (!host || !Number.isInteger(port) || port < 1 || port > 65535) {
      return null
    }
    return {
      protocol: scheme,
      host,
      port,
      username: decodeURIComponent(parsed.username || ''),
      password: decodeURIComponent(parsed.password || ''),
    }
  } catch {
    return null
  }
}

export function ProxyEditorDialog(props: ProxyEditorDialogProps) {
  const { t } = useTranslation()
  const isEditing = props.editingProxy !== null

  const [quickUrl, setQuickUrl] = useState('')
  const [name, setName] = useState('')
  const [protocol, setProtocol] = useState<ProxyProtocol>('socks5')
  const [host, setHost] = useState('')
  const [port, setPort] = useState('1080')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [clearPassword, setClearPassword] = useState(false)
  const [keepPasswordOnHostChange, setKeepPasswordOnHostChange] =
    useState(false)
  const [weight, setWeight] = useState('1')
  const [tags, setTags] = useState('')
  const [remark, setRemark] = useState('')
  const [expiresAtDate, setExpiresAtDate] = useState('')
  const [fallbackMode, setFallbackMode] = useState<ProxyFallbackMode>('none')
  const [backupProxyId, setBackupProxyId] = useState<number>(0)

  useEffect(() => {
    if (!props.open) return
    setQuickUrl('')
    setClearPassword(false)
    setKeepPasswordOnHostChange(false)
    setPassword('')
    if (props.editingProxy) {
      const p = props.editingProxy
      setName(p.name)
      setProtocol(p.protocol)
      setHost(p.host)
      setPort(String(p.port))
      setUsername(p.username || '')
      setWeight(String(p.weight || 1))
      setTags(p.tags || '')
      setRemark(p.remark || '')
      setExpiresAtDate(
        p.expires_at > 0
          ? dayjs.unix(p.expires_at).format('YYYY-MM-DDTHH:mm')
          : ''
      )
      setFallbackMode(p.fallback_mode || 'none')
      setBackupProxyId(p.backup_proxy_id || 0)
    } else {
      setName('')
      setProtocol('socks5')
      setHost('')
      setPort('1080')
      setUsername('')
      setWeight('1')
      setTags('')
      setRemark('')
      setExpiresAtDate('')
      setFallbackMode('none')
      setBackupProxyId(0)
    }
  }, [props.open, props.editingProxy])

  const backupCandidates = props.allProxies.filter(
    (item) => !props.editingProxy || item.id !== props.editingProxy.id
  )

  const handleQuickParse = () => {
    const parsed = parseQuickProxyUrl(quickUrl)
    if (!parsed) {
      toast.error(
        t('Invalid proxy URL format. Example: socks5://user:pass@host:port')
      )
      return
    }
    setProtocol(parsed.protocol)
    setHost(parsed.host)
    setPort(String(parsed.port))
    setUsername(parsed.username)
    setPassword(parsed.password)
    // Only auto-set clearPassword when editing an existing node that actually has a saved password.
    setClearPassword(
      Boolean(
        isEditing &&
          props.editingProxy?.has_password &&
          parsed.password === ''
      )
    )
    setKeepPasswordOnHostChange(false)
    if (!name.trim()) {
      setName(`${parsed.host}:${parsed.port}`)
    }
    toast.success(t('Proxy URL parsed'))
  }

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    const portNum = Number(port)
    const weightNum = Number(weight) || 1
    if (!name.trim()) {
      toast.error(t('Proxy name is required'))
      return
    }
    if (!host.trim()) {
      toast.error(t('Proxy host is required'))
      return
    }
    if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      toast.error(t('Port must be between 1 and 65535'))
      return
    }
    if (fallbackMode === 'proxy' && backupProxyId <= 0) {
      toast.error(t('Please select a backup proxy'))
      return
    }
    let expiresAt = 0
    if (expiresAtDate.trim()) {
      const parsedDate = dayjs(expiresAtDate)
      if (!parsedDate.isValid()) {
        toast.error(t('Invalid expiration date'))
        return
      }
      expiresAt = parsedDate.unix()
    }

    const payload: ProxyUpsertInput = {
      name: name.trim(),
      protocol,
      host: host.trim(),
      port: portNum,
      username: username.trim(),
      status: props.editingProxy
        ? props.editingProxy.status
        : PROXY_STATUS.ENABLED,
      weight: Math.min(1000, Math.max(1, weightNum)),
      tags: tags.trim(),
      remark: remark.trim(),
      expires_at: expiresAt,
      fallback_mode: fallbackMode,
      backup_proxy_id: fallbackMode === 'proxy' ? backupProxyId : 0,
    }
    if (clearPassword) {
      payload.clear_password = true
    } else if (password !== '') {
      payload.password = password
    } else if (keepPasswordOnHostChange) {
      payload.keep_password = true
    }

    props.onSubmit(payload, props.editingProxy ? props.editingProxy.id : null)
  }

  const identityChanged =
    isEditing &&
    props.editingProxy !== null &&
    (protocol !== props.editingProxy.protocol ||
      host.trim().toLowerCase() !== props.editingProxy.host.toLowerCase() ||
      Number(port) !== props.editingProxy.port ||
      username.trim() !== (props.editingProxy.username || ''))

  const selectedFallbackOption = PROXY_FALLBACK_OPTIONS.find(
    (opt) => opt.value === fallbackMode
  )
  const selectedBackupProxy = backupCandidates.find(
    (item) => item.id === backupProxyId
  )

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>
            {isEditing ? t('Edit Proxy Node') : t('Add Proxy Node')}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Configure an upstream network proxy for channels and proxy pools.'
            )}
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className='space-y-4'>
          <div className='bg-muted/40 rounded-lg border p-3'>
            <Label
              htmlFor='proxy-quick-url'
              className='text-muted-foreground mb-1.5 flex items-center gap-1.5 text-xs font-medium'
            >
              <Link2 className='size-3.5' />
              {t('Quick Paste Proxy URL')}
            </Label>
            <div className='flex gap-2'>
              <Input
                id='proxy-quick-url'
                value={quickUrl}
                onChange={(e) => setQuickUrl(e.target.value)}
                placeholder='socks5://user:pass@1.2.3.4:1080'
                className='font-mono text-xs'
              />
              <Button
                type='button'
                variant='secondary'
                size='sm'
                onClick={handleQuickParse}
              >
                <Sparkles className='mr-1.5 size-3.5' />
                {t('Parse')}
              </Button>
            </div>
          </div>

          <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
            <div className='space-y-1.5 sm:col-span-2'>
              <Label htmlFor='proxy-name'>{t('Name')}</Label>
              <Input
                id='proxy-name'
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('e.g. Tokyo Residential #1')}
                required
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-protocol'>{t('Protocol')}</Label>
              <Select
                value={protocol}
                onValueChange={(val) => {
                  if (val) setProtocol(val as ProxyProtocol)
                }}
              >
                <SelectTrigger id='proxy-protocol' className='w-full'>
                  <span className='truncate uppercase'>{protocol}</span>
                </SelectTrigger>
                <SelectContent>
                  {PROXY_PROTOCOL_OPTIONS.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-weight'>{t('Default Weight')}</Label>
              <Input
                id='proxy-weight'
                type='number'
                min={1}
                max={1000}
                value={weight}
                onChange={(e) => setWeight(e.target.value)}
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-host'>{t('Host / IP')}</Label>
              <Input
                id='proxy-host'
                value={host}
                onChange={(e) => setHost(e.target.value)}
                placeholder='proxy.example.com'
                className='font-mono'
                required
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-port'>{t('Port')}</Label>
              <Input
                id='proxy-port'
                type='number'
                min={1}
                max={65535}
                value={port}
                onChange={(e) => setPort(e.target.value)}
                className='font-mono'
                required
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-username'>{t('Username (Optional)')}</Label>
              <Input
                id='proxy-username'
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete='off'
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-password'>{t('Password (Optional)')}</Label>
              <Input
                id='proxy-password'
                type='password'
                value={password}
                onChange={(e) => {
                  const val = e.target.value
                  setPassword(val)
                  if (val !== '') {
                    setClearPassword(false)
                  }
                }}
                placeholder={
                  isEditing && props.editingProxy?.has_password
                    ? t('Leave blank to keep existing password')
                    : ''
                }
                autoComplete='new-password'
              />
              {isEditing && props.editingProxy?.has_password && (
                <div className='space-y-1 pt-0.5'>
                  {identityChanged ? (
                    <label className='flex items-center gap-2 text-xs text-amber-600 dark:text-amber-400'>
                      <Checkbox
                        checked={keepPasswordOnHostChange}
                        onCheckedChange={(checked) => {
                          const next = Boolean(checked)
                          setKeepPasswordOnHostChange(next)
                          if (next) setClearPassword(false)
                        }}
                      />
                      {t('Reuse saved password for new host/port')}
                    </label>
                  ) : (
                    <label className='text-muted-foreground flex items-center gap-2 text-xs'>
                      <Checkbox
                        checked={clearPassword}
                        onCheckedChange={(checked) => {
                          const next = Boolean(checked)
                          setClearPassword(next)
                          if (next) setPassword('')
                        }}
                      />
                      {t('Clear saved password')}
                    </label>
                  )}
                </div>
              )}
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-tags'>{t('Tags (comma separated)')}</Label>
              <Input
                id='proxy-tags'
                value={tags}
                onChange={(e) => setTags(e.target.value)}
                placeholder={t('e.g. jp, residential, gemini')}
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-expires'>
                {t('Expiration Time (Optional)')}
              </Label>
              <Input
                id='proxy-expires'
                type='datetime-local'
                value={expiresAtDate}
                onChange={(e) => setExpiresAtDate(e.target.value)}
              />
            </div>

            <div className='space-y-1.5'>
              <Label htmlFor='proxy-fallback'>{t('Expiry Fallback')}</Label>
              <Select
                value={fallbackMode}
                onValueChange={(val) => {
                  if (val) setFallbackMode(val as ProxyFallbackMode)
                }}
              >
                <SelectTrigger id='proxy-fallback' className='w-full'>
                  <span className='truncate'>
                    {selectedFallbackOption
                      ? t(selectedFallbackOption.labelKey)
                      : fallbackMode}
                  </span>
                </SelectTrigger>
                <SelectContent>
                  {PROXY_FALLBACK_OPTIONS.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {t(opt.labelKey)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            {fallbackMode === 'proxy' && (
              <div className='space-y-1.5'>
                <Label htmlFor='proxy-backup'>{t('Backup Proxy')}</Label>
                <Select
                  value={backupProxyId > 0 ? String(backupProxyId) : undefined}
                  onValueChange={(val) => {
                    if (val) setBackupProxyId(Number(val))
                  }}
                >
                  <SelectTrigger id='proxy-backup' className='w-full'>
                    <span className='truncate'>
                      {selectedBackupProxy
                        ? `${selectedBackupProxy.name}${selectedBackupProxy.country_code ? ` [${selectedBackupProxy.country_code}]` : ''}`
                        : t('Select backup proxy')}
                    </span>
                  </SelectTrigger>
                  <SelectContent>
                    {backupCandidates.map((item) => (
                      <SelectItem key={item.id} value={String(item.id)}>
                        {item.name}
                        {item.country_code ? ` [${item.country_code}]` : ''} (
                        {item.host}:{item.port})
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}

            <div className='space-y-1.5 sm:col-span-2'>
              <Label htmlFor='proxy-remark'>{t('Remark')}</Label>
              <Input
                id='proxy-remark'
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                placeholder={t('Optional provider or billing notes')}
              />
            </div>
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
              {isEditing ? t('Save Changes') : t('Create Proxy')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
