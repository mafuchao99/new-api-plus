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
import { AlertTriangle, KeyRound, Loader2, RefreshCw } from 'lucide-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { useAccessToken } from '../../hooks'

// ============================================================================
// Access Token Dialog Component
// ============================================================================

interface AccessTokenDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function AccessTokenDialog(props: AccessTokenDialogProps) {
  const { t } = useTranslation()
  const { token, generating, generate, reset } = useAccessToken()

  useEffect(() => {
    if (!props.open) {
      reset()
    }
  }, [props.open, reset])

  const hasToken = Boolean(token)

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && generating) return
    props.onOpenChange(nextOpen)
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={handleOpenChange}
      title={t('Access Token')}
      description={t(
        "Your system access token for API authentication. Keep it secure and don't share it with others."
      )}
      contentClassName='sm:max-w-md'
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        hasToken ? (
          <>
            <Button
              type='button'
              variant='outline'
              onClick={generate}
              disabled={generating}
              className='gap-2'
            >
              {generating ? (
                <Loader2 className='h-4 w-4 animate-spin' />
              ) : (
                <RefreshCw className='h-4 w-4' />
              )}
              {generating ? t('Generating...') : t('Regenerate')}
            </Button>
            <Button
              type='button'
              onClick={() => handleOpenChange(false)}
              disabled={generating}
            >
              {t('Close')}
            </Button>
          </>
        ) : (
          <>
            <Button
              type='button'
              variant='outline'
              onClick={() => handleOpenChange(false)}
              disabled={generating}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='button'
              variant='destructive'
              onClick={generate}
              disabled={generating}
              className='gap-2'
            >
              {generating ? (
                <Loader2 className='h-4 w-4 animate-spin' />
              ) : (
                <KeyRound className='h-4 w-4' />
              )}
              {generating ? t('Generating...') : t('Generate New Token')}
            </Button>
          </>
        )
      }
    >
      {hasToken ? (
        <div className='my-2 space-y-4'>
          <div className='space-y-2'>
            <Label htmlFor='token'>{t('Token')}</Label>
            <div className='flex gap-2'>
              <Input
                id='token'
                type='text'
                value={token}
                readOnly
                className='font-mono text-xs'
              />
              <CopyButton
                value={token}
                variant='outline'
                className='size-9'
                iconClassName='size-4'
                tooltip={t('Copy token')}
                aria-label={t('Copy token')}
              />
            </div>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Save this token now. For security reasons, it will not be shown again after closing this dialog.'
              )}
            </p>
          </div>
        </div>
      ) : (
        <div className='my-2 space-y-3'>
          <Alert className='border-amber-500/40 bg-amber-500/5 text-amber-800 dark:text-amber-200'>
            <AlertTriangle className='h-4 w-4' aria-hidden='true' />
            <AlertTitle>{t('Existing tokens cannot be viewed')}</AlertTitle>
            <AlertDescription className='text-amber-700/90 dark:text-amber-200/80'>
              {t(
                'Generating a new access token will immediately invalidate your previous token. Close this dialog if you want to keep using your existing token.'
              )}
            </AlertDescription>
          </Alert>
        </div>
      )}
    </Dialog>
  )
}
