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
import { useEffect, useMemo } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { ExternalLink, ShieldCheck, Trash2 } from 'lucide-react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
import { Switch } from '@/components/ui/switch'
import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

type Sub2HubSectionProps = {
  enabled: boolean
  url: string
  secretConfigured: boolean
}

const createSub2HubSchema = (t: (key: string) => string) =>
  z
    .object({
      enabled: z.boolean(),
      url: z
        .string()
        .trim()
        .refine(
          (val) => {
            if (!val) return true
            try {
              const parsed = new URL(val)
              return parsed.protocol === 'http:' || parsed.protocol === 'https:'
            } catch {
              return false
            }
          },
          { error: t('Must be a valid http:// or https:// URL') }
        ),
      embedSecret: z.string().trim(),
    })
    .superRefine((values, ctx) => {
      if (values.enabled && !values.url) {
        ctx.addIssue({
          code: 'custom',
          path: ['url'],
          message: t('Please enter the sub2-hub URL before enabling'),
        })
      }
    })

type Sub2HubFormValues = z.infer<ReturnType<typeof createSub2HubSchema>>

export function Sub2HubSection(props: Sub2HubSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const schema = useMemo(() => createSub2HubSchema(t), [t])

  const form = useForm<Sub2HubFormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      enabled: props.enabled,
      url: props.url,
      embedSecret: '',
    },
  })

  useEffect(() => {
    form.reset({
      enabled: props.enabled,
      url: props.url,
      embedSecret: '',
    })
  }, [props.enabled, props.url, props.secretConfigured, form])

  const watchedUrl = form.watch('url')
  const trimmedUrl = watchedUrl.trim()

  const adminConsoleUrl = useMemo(() => {
    if (!trimmedUrl) return ''
    try {
      const parsed = new URL(trimmedUrl)
      if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
        return ''
      }
      return `${parsed.origin}/admin`
    } catch {
      return ''
    }
  }, [trimmedUrl])

  const currentOrigin =
    typeof window !== 'undefined' ? window.location.origin : ''

  const onSubmit = async (values: Sub2HubFormValues) => {
    const nextUrl = values.url.trim()
    const nextSecret = values.embedSecret.trim()

    if (nextUrl !== props.url) {
      await updateOption.mutateAsync({
        key: 'console_setting.sub2_hub_url',
        value: nextUrl,
      })
    }

    if (nextSecret !== '') {
      await updateOption.mutateAsync({
        key: 'console_setting.sub2_hub_embed_secret',
        value: nextSecret,
      })
    }

    if (values.enabled !== props.enabled) {
      await updateOption.mutateAsync({
        key: 'console_setting.sub2_hub_enabled',
        value: values.enabled,
      })
    }

    form.setValue('embedSecret', '')
  }

  const handleClearSecret = async () => {
    await updateOption.mutateAsync({
      key: 'console_setting.sub2_hub_embed_secret',
      value: '',
    })
    form.setValue('embedSecret', '')
  }

  return (
    <SettingsSection title={t('Line Quality')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />

          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable Line Quality Embed')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Show the Line Quality sidebar entry and embed the sub2-hub anti-degradation dashboard inside the console'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <FormField
            control={form.control}
            name='url'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('sub2-hub URL')}</FormLabel>
                <div className='flex flex-wrap items-center gap-2'>
                  <FormControl>
                    <Input
                      className='flex-1 font-mono'
                      placeholder='https://hub.juaihub.cn'
                      {...field}
                    />
                  </FormControl>
                  {adminConsoleUrl && (
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      render={
                        <a
                          href={adminConsoleUrl}
                          target='_blank'
                          rel='noopener noreferrer'
                        />
                      }
                    >
                      <ExternalLink className='mr-1.5 h-3.5 w-3.5' />
                      {t('Open sub2-hub Admin')}
                    </Button>
                  )}
                </div>
                <FormDescription>
                  {t(
                    'Base URL of your sub2-hub instance. Make sure FRAME_ANCESTORS in sub2-hub includes this site origin.'
                  )}
                  {currentOrigin && (
                    <span className='bg-muted text-foreground mt-1.5 block rounded-md px-2.5 py-1.5 font-mono text-xs'>
                      {`FRAME_ANCESTORS="'self' ${currentOrigin}"`}
                    </span>
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='embedSecret'
            render={({ field }) => (
              <FormItem>
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <div className='flex items-center gap-2'>
                    <FormLabel>{t('Embed Secret (Optional)')}</FormLabel>
                    {props.secretConfigured && (
                      <Badge variant='secondary' className='gap-1 font-normal'>
                        <ShieldCheck className='h-3 w-3 text-emerald-600 dark:text-emerald-400' />
                        {t('Configured')}
                      </Badge>
                    )}
                  </div>
                  {props.secretConfigured && (
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      className='text-destructive hover:text-destructive h-7 px-2 text-xs'
                      disabled={updateOption.isPending}
                      onClick={handleClearSecret}
                    >
                      <Trash2 className='mr-1 h-3.5 w-3.5' />
                      {t('Clear Secret')}
                    </Button>
                  )}
                </div>
                <FormControl>
                  <Input
                    type='password'
                    autoComplete='new-password'
                    className='font-mono'
                    placeholder={
                      props.secretConfigured
                        ? t('Leave blank to keep existing secret')
                        : t(
                            'Optional: matches EMBED_SECRET in sub2-hub for HMAC auth'
                          )
                    }
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'When configured, the backend signs a short-lived HMAC embed_token for each user (requires REQUIRE_EMBED_TOKEN=true in sub2-hub). Leave blank to embed in public mode.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
