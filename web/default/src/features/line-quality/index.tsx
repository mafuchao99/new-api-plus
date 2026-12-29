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
import { useCallback, useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { AlertCircle, Loader2, RefreshCw, Settings } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useTheme } from '@/context/theme-provider'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import { getSub2HubEmbedUrl } from './api'

const EMBED_URL_STALE_MS = 60 * 60 * 1000

export function LineQualityPage() {
  const { t } = useTranslation()
  const { resolvedTheme } = useTheme()
  const userRole = useAuthStore((s) => s.auth.user?.role)
  const isAdmin = (userRole ?? ROLE.GUEST) >= ROLE.ADMIN

  const initialThemeRef = useRef<'light' | 'dark'>(resolvedTheme)
  const iframeRef = useRef<HTMLIFrameElement | null>(null)
  const [loadedUrl, setLoadedUrl] = useState<string>('')

  const embedQuery = useQuery({
    queryKey: ['sub2-hub', 'embed-url'],
    queryFn: () => getSub2HubEmbedUrl(initialThemeRef.current),
    staleTime: EMBED_URL_STALE_MS,
    refetchOnWindowFocus: false,
    retry: false,
  })

  const embedData = embedQuery.data?.success ? embedQuery.data.data : undefined
  const embedOrigin = embedData?.origin ?? ''
  const embedUrl = embedData?.url ?? ''
  const iframeLoaded = Boolean(embedUrl && loadedUrl === embedUrl)

  const syncThemeToIframe = useCallback(() => {
    if (!embedOrigin || !iframeRef.current?.contentWindow) return
    iframeRef.current.contentWindow.postMessage(
      { type: 'sub2hub:theme', theme: resolvedTheme },
      embedOrigin
    )
  }, [embedOrigin, resolvedTheme])

  useEffect(() => {
    if (!iframeLoaded) return
    syncThemeToIframe()
  }, [iframeLoaded, syncThemeToIframe])

  const handleIframeLoad = useCallback(() => {
    setLoadedUrl(embedUrl)
    syncThemeToIframe()
  }, [embedUrl, syncThemeToIframe])

  if (embedQuery.isPending) {
    return (
      <div className='flex h-full flex-col items-center justify-center gap-3'>
        <Loader2 className='text-muted-foreground h-7 w-7 animate-spin' />
        <p className='text-muted-foreground text-sm'>
          {t('Loading line quality dashboard...')}
        </p>
      </div>
    )
  }

  if (embedQuery.isError || !embedData?.url) {
    const errorMessage =
      embedQuery.data?.message ||
      (embedQuery.error instanceof Error
        ? embedQuery.error.message
        : t('Unable to load the line quality dashboard'))

    return (
      <div className='flex h-full flex-col items-center justify-center p-6'>
        <div className='w-full max-w-lg space-y-4'>
          <Alert variant='destructive'>
            <AlertCircle className='h-4 w-4' />
            <AlertTitle>{t('Line Quality Unavailable')}</AlertTitle>
            <AlertDescription>{errorMessage}</AlertDescription>
          </Alert>
          <div className='flex flex-wrap items-center justify-end gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={() => void embedQuery.refetch()}
              disabled={embedQuery.isFetching}
            >
              <RefreshCw
                className={`mr-1.5 h-3.5 w-3.5 ${embedQuery.isFetching ? 'animate-spin' : ''}`}
              />
              {t('Retry')}
            </Button>
            {isAdmin && (
              <Button
                type='button'
                size='sm'
                render={
                  <Link
                    to='/system-settings/content/$section'
                    params={{ section: 'sub2-hub' }}
                  />
                }
              >
                <Settings className='mr-1.5 h-3.5 w-3.5' />
                {t('Configure in System Settings')}
              </Button>
            )}
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className='relative h-full w-full'>
      {!iframeLoaded && (
        <div className='bg-background/80 absolute inset-0 z-10 flex flex-col items-center justify-center gap-3 backdrop-blur-xs'>
          <Loader2 className='text-muted-foreground h-7 w-7 animate-spin' />
          <p className='text-muted-foreground text-sm'>
            {t('Loading line quality dashboard...')}
          </p>
        </div>
      )}
      {/* Cross-origin sub2-hub SPA needs its own origin for /api/public fetches and postMessage targetOrigin verification */}
      {/* oxlint-disable-next-line react/iframe-missing-sandbox */}
      <iframe
        ref={iframeRef}
        src={embedData.url}
        key={embedData.url}
        onLoad={handleIframeLoad}
        className='h-full w-full border-0'
        title={t('Line Quality')}
      />
    </div>
  )
}
