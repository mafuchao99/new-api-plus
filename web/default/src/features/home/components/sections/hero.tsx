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
import { Link } from '@tanstack/react-router'
import { ArrowRight, BookOpen, Layers3, Sparkles } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatRatioCompact } from '@/features/pricing-route-preview/lib/model-route-utils'
import type { RoutePricingData } from '@/features/pricing-route-preview/types'
import { useStatus } from '@/hooks/use-status'

import { QuickstartCodeCard } from '../quickstart-code-card'

interface HeroProps {
  isAuthenticated?: boolean
  pricingData?: RoutePricingData
}

function resolveLowestRatio(pricingData?: RoutePricingData): number | null {
  if (!pricingData) return null
  let min: number | null = null
  for (const model of pricingData.models) {
    for (const line of model.lines) {
      if (
        line.billing_mode === 'ratio' &&
        typeof line.ratio === 'number' &&
        line.ratio > 0
      ) {
        if (min === null || line.ratio < min) {
          min = line.ratio
        }
      }
    }
  }
  return min
}

function pickSampleModels(pricingData?: RoutePricingData): {
  sampleModel: string
  claudeModel: string
} {
  const models = pricingData?.models ?? []
  const claude = models.find((m) => m.id.toLowerCase().includes('claude'))
  const openai = models.find(
    (m) =>
      m.id.toLowerCase().includes('gpt') ||
      m.id.toLowerCase().includes('deepseek')
  )
  return {
    sampleModel: openai?.id || models[0]?.id || 'gpt-5',
    claudeModel: claude?.id || 'claude-sonnet-4-6',
  }
}

export function Hero(props: HeroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()

  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'
  const baseUrl = useMemo(() => {
    const serverAddr = status?.server_address as string | undefined
    if (serverAddr && serverAddr.startsWith('http')) {
      return serverAddr
    }
    if (typeof window !== 'undefined' && window.location.origin) {
      return window.location.origin
    }
    return 'https://api.example.com'
  }, [status?.server_address])

  const modelCount = props.pricingData?.models.length ?? 0
  const routeCount = props.pricingData?.total_routes ?? 0
  const lowestRatio = useMemo(
    () => resolveLowestRatio(props.pricingData),
    [props.pricingData]
  )
  const { sampleModel, claudeModel } = useMemo(
    () => pickSampleModels(props.pricingData),
    [props.pricingData]
  )
  const hasUserDiscount = Boolean(props.pricingData?.user_discount_summary)

  const renderDocsButton = () => {
    const isExternal = docsUrl.startsWith('http')
    if (isExternal) {
      return (
        <Button
          variant='ghost'
          className='text-muted-foreground hover:text-foreground h-11 gap-1.5 rounded-xl px-4 text-sm font-medium'
          render={
            <a href={docsUrl} target='_blank' rel='noopener noreferrer' />
          }
        >
          <BookOpen className='size-4' aria-hidden='true' />
          <span>{t('Docs')}</span>
        </Button>
      )
    }
    return (
      <Button
        variant='ghost'
        className='text-muted-foreground hover:text-foreground h-11 gap-1.5 rounded-xl px-4 text-sm font-medium'
        render={<Link to={docsUrl} />}
      >
        <BookOpen className='size-4' aria-hidden='true' />
        <span>{t('Docs')}</span>
      </Button>
    )
  }

  return (
    <section className='relative z-10 overflow-hidden px-4 pt-24 pb-16 sm:px-6 md:pt-28 md:pb-20 lg:pt-32 lg:pb-24'>
      {/* Subtle architectural gradient backdrop */}
      <div
        aria-hidden
        className='pointer-events-none absolute inset-0 -z-10 opacity-30 dark:opacity-[0.14]'
        style={{
          background: [
            'radial-gradient(ellipse 55% 45% at 15% 15%, oklch(0.68 0.16 250 / 75%) 0%, transparent 70%)',
            'radial-gradient(ellipse 45% 40% at 85% 20%, oklch(0.68 0.14 175 / 55%) 0%, transparent 70%)',
          ].join(', '),
        }}
      />
      <div
        aria-hidden
        className='pointer-events-none absolute inset-0 -z-10 bg-[linear-gradient(to_right,var(--border)_1px,transparent_1px),linear-gradient(to_bottom,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_65%_55%_at_50%_25%,black_15%,transparent_100%)] bg-[size:3.5rem_3.5rem] opacity-[0.1]'
      />

      <div className='mx-auto grid max-w-7xl grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-10'>
        {/* Left Column */}
        <div className='flex flex-col items-start text-left lg:col-span-7'>
          <div className='landing-animate-fade-up mb-5 flex flex-wrap items-center gap-2 opacity-0'>
            <div className='border-primary/25 bg-primary/[0.06] text-primary inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium'>
              <span className='relative flex size-1.5'>
                <span className='bg-primary absolute inline-flex h-full w-full animate-ping rounded-full opacity-75' />
                <span className='bg-primary relative inline-flex size-1.5 rounded-full' />
              </span>
              <span>
                {t('All-Model Aggregation · Enterprise Custom Routing')}
              </span>
            </div>

            {hasUserDiscount && (
              <Badge
                variant='secondary'
                className='h-6 gap-1 rounded-full bg-emerald-500/12 px-2.5 text-xs font-medium text-emerald-700 dark:text-emerald-300'
              >
                <Sparkles className='size-3' aria-hidden='true' />
                {t('Exclusive discount active')}
              </Badge>
            )}
          </div>

          <h1
            className='landing-animate-fade-up text-[clamp(2.15rem,4.4vw,3.35rem)] leading-[1.12] font-bold tracking-tight opacity-0'
            style={{ animationDelay: '60ms' }}
          >
            {t('One Unified AI Gateway for')}
            <br />
            <span className='bg-gradient-to-r from-blue-500 via-indigo-500 to-emerald-500 bg-clip-text text-transparent dark:from-blue-400 dark:via-indigo-400 dark:to-emerald-400'>
              {t('Every Model & Dedicated Route')}
            </span>
          </h1>

          <p
            className='landing-animate-fade-up text-muted-foreground mt-5 max-w-xl text-base leading-relaxed opacity-0'
            style={{ animationDelay: '120ms' }}
          >
            {t(
              'Access Claude, OpenAI, Gemini, DeepSeek, and multimodal models through one API. Combine multi-line routing, per-key route isolation, automatic failover, and tailored enterprise pricing.'
            )}
          </p>

          {/* CTA Buttons */}
          <div
            className='landing-animate-fade-up mt-7 flex flex-wrap items-center gap-3 opacity-0'
            style={{ animationDelay: '180ms' }}
          >
            {props.isAuthenticated ? (
              <>
                <Button
                  className='group h-11 rounded-xl px-5 text-sm font-medium'
                  render={<Link to='/dashboard' />}
                >
                  {t('Go to Dashboard')}
                  <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                </Button>
                <Button
                  variant='outline'
                  className='border-border/80 bg-card/60 hover:bg-muted/60 h-11 gap-1.5 rounded-xl px-5 text-sm font-medium'
                  render={<Link to='/pricing' />}
                >
                  <Layers3 className='size-4' aria-hidden='true' />
                  {t('Model Square')}
                </Button>
                {renderDocsButton()}
              </>
            ) : (
              <>
                <Button
                  className='group h-11 rounded-xl px-5 text-sm font-medium'
                  render={<Link to='/sign-up' />}
                >
                  {t('Get Started')}
                  <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                </Button>
                <Button
                  variant='outline'
                  className='border-border/80 bg-card/60 hover:bg-muted/60 h-11 gap-1.5 rounded-xl px-5 text-sm font-medium'
                  render={<Link to='/pricing' />}
                >
                  <Layers3 className='size-4' aria-hidden='true' />
                  {t('Model Square')}
                </Button>
                {renderDocsButton()}
              </>
            )}
          </div>

          {/* Real-time gateway KPI strip */}
          <div
            className='landing-animate-fade-up border-border/70 bg-card/60 mt-9 grid w-full max-w-xl grid-cols-3 divide-x rounded-2xl border opacity-0 backdrop-blur-xs'
            style={{ animationDelay: '240ms' }}
          >
            <div className='px-4 py-3'>
              <div className='font-mono text-lg font-bold tracking-tight tabular-nums sm:text-xl'>
                {modelCount > 0 ? `${modelCount}+` : '40+'}
              </div>
              <div className='text-muted-foreground mt-0.5 text-[11px]'>
                {t('Aggregated Models')}
              </div>
            </div>
            <div className='px-4 py-3'>
              <div className='font-mono text-lg font-bold tracking-tight tabular-nums sm:text-xl'>
                {routeCount > 0 ? routeCount : t('Multi')}
              </div>
              <div className='text-muted-foreground mt-0.5 text-[11px]'>
                {t('Dedicated Routes')}
              </div>
            </div>
            <div className='px-4 py-3'>
              <div className='font-mono text-lg font-bold tracking-tight text-emerald-600 tabular-nums sm:text-xl dark:text-emerald-400'>
                {lowestRatio != null ? formatRatioCompact(lowestRatio) : '100%'}
              </div>
              <div className='text-muted-foreground mt-0.5 text-[11px]'>
                {lowestRatio != null
                  ? t('Starting Route Rate')
                  : t('Transparent Billing')}
              </div>
            </div>
          </div>
        </div>

        {/* Right Column: Interactive Quickstart Card */}
        <div
          className='landing-animate-fade-up flex w-full justify-center opacity-0 lg:col-span-5'
          style={{ animationDelay: '260ms' }}
        >
          <QuickstartCodeCard
            baseUrl={baseUrl}
            sampleModel={sampleModel}
            claudeModel={claudeModel}
          />
        </div>
      </div>
    </section>
  )
}
