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
import {
  ArrowRight,
  Building2,
  FileBarChart2,
  GitBranch,
  KeyRound,
  Percent,
  ShieldCheck,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { Badge } from '@/components/ui/badge'

export function EnterpriseBento() {
  const { t } = useTranslation()

  return (
    <section className='border-border/50 relative z-10 border-t px-4 py-16 sm:px-6 md:py-24'>
      <div className='mx-auto max-w-7xl'>
        <AnimateInView className='mb-10 max-w-2xl'>
          <div className='text-primary mb-2 inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase'>
            <Building2 className='size-3.5' aria-hidden='true' />
            <span>{t('Enterprise & Custom Routing')}</span>
          </div>
          <h2 className='text-2xl font-bold tracking-tight sm:text-3xl'>
            {t('Engineered for production workloads & key accounts')}
          </h2>
          <p className='text-muted-foreground mt-2 text-sm leading-relaxed sm:text-base'>
            {t(
              'Go beyond simple API forwarding with dedicated route pools, per-account pricing contracts, key-level route isolation, and full billing audit trails.'
            )}
          </p>
        </AnimateInView>

        {/* Bento Grid */}
        <div className='grid gap-4 lg:grid-cols-12'>
          {/* Card 1: Multi-Line Routing Architecture (7 cols) */}
          <AnimateInView className='bg-card border-border/80 flex flex-col justify-between rounded-2xl border p-6 lg:col-span-7'>
            <div>
              <div className='bg-primary/10 text-primary mb-4 inline-flex size-10 items-center justify-center rounded-xl'>
                <GitBranch className='size-5' aria-hidden='true' />
              </div>
              <h3 className='text-lg font-semibold tracking-tight'>
                {t('Multi-Line Route Pools & Automatic Failover')}
              </h3>
              <p className='text-muted-foreground mt-1.5 text-sm leading-relaxed'>
                {t(
                  'Assign every model family to independent route lines—balance cost with economy pools or lock mission-critical traffic to dedicated enterprise channels with automatic failover.'
                )}
              </p>
            </div>

            {/* Mini visual routing diagram */}
            <div className='bg-muted/35 border-border/60 mt-6 rounded-xl border p-4'>
              <div className='grid gap-2.5 sm:grid-cols-2'>
                <div className='bg-background/90 border-border/70 rounded-xl border p-3'>
                  <div className='flex items-center justify-between gap-2'>
                    <span className='text-xs font-semibold'>
                      {t('Economy High-Value Route')}
                    </span>
                    <Badge
                      variant='secondary'
                      className='h-5 bg-emerald-500/12 px-1.5 font-mono text-[11px] text-emerald-700 dark:text-emerald-300'
                    >
                      0.3x
                    </Badge>
                  </div>
                  <p className='text-muted-foreground mt-1 text-[11px]'>
                    {t(
                      'Optimized for daily coding, batch tasks, and high cost efficiency.'
                    )}
                  </p>
                </div>

                <div className='bg-background/90 border-primary/35 rounded-xl border p-3'>
                  <div className='flex items-center justify-between gap-2'>
                    <span className='text-xs font-semibold'>
                      {t('Enterprise Dedicated Route')}
                    </span>
                    <Badge
                      variant='secondary'
                      className='bg-primary/10 text-primary h-5 px-1.5 font-mono text-[11px]'
                    >
                      SLA
                    </Badge>
                  </div>
                  <p className='text-muted-foreground mt-1 text-[11px]'>
                    {t(
                      'High concurrency, zero throttling, isolated upstream pools.'
                    )}
                  </p>
                </div>
              </div>
              <div className='text-muted-foreground mt-3 flex items-center justify-between text-[11px]'>
                <span className='inline-flex items-center gap-1.5'>
                  <ShieldCheck
                    className='size-3.5 text-emerald-500'
                    aria-hidden='true'
                  />
                  {t('Health-checked failover & weight balancing')}
                </span>
                <span className='font-mono'>99.9%+</span>
              </div>
            </div>
          </AnimateInView>

          {/* Card 2: Key-Account Exclusive Route Ratios (5 cols) */}
          <AnimateInView
            delay={80}
            className='bg-card border-border/80 flex flex-col justify-between rounded-2xl border p-6 lg:col-span-5'
          >
            <div>
              <div className='mb-4 inline-flex size-10 items-center justify-center rounded-xl bg-emerald-500/12 text-emerald-600 dark:text-emerald-400'>
                <Percent className='size-5' aria-hidden='true' />
              </div>
              <h3 className='text-lg font-semibold tracking-tight'>
                {t('Key-Account Exclusive Route Discounts')}
              </h3>
              <p className='text-muted-foreground mt-1.5 text-sm leading-relaxed'>
                {t(
                  'Tailored multipliers per account across all routes or individual lines—reflected automatically in billing, logs, and your personalized Model Square.'
                )}
              </p>
            </div>

            <div className='bg-muted/35 border-border/60 mt-6 space-y-2 rounded-xl border p-3.5 font-mono text-xs'>
              <div className='flex items-center justify-between'>
                <span className='text-muted-foreground'>
                  {t('All-routes contract')}
                </span>
                <Badge
                  variant='secondary'
                  className='h-5 bg-sky-500/12 px-1.5 text-[11px] text-sky-700 dark:text-sky-300'
                >
                  0.8x
                </Badge>
              </div>
              <div className='border-border/50 flex items-center justify-between border-t pt-2'>
                <span className='text-foreground font-medium'>
                  {t('Claude Dedicated Line')}
                </span>
                <span className='inline-flex items-center gap-1 text-emerald-600 dark:text-emerald-400'>
                  <span className='text-muted-foreground/60 line-through'>
                    0.8x
                  </span>
                  <ArrowRight className='size-3' aria-hidden='true' />
                  <strong className='font-semibold'>0.6x</strong>
                </span>
              </div>
              <div className='border-border/50 flex items-center gap-1.5 border-t pt-2 font-sans text-[11px] text-emerald-700 dark:text-emerald-300'>
                <Sparkles className='size-3 shrink-0' aria-hidden='true' />
                <span>
                  {t('Applies across ratio, per-request & expression billing')}
                </span>
              </div>
            </div>
          </AnimateInView>

          {/* Card 3: Per-Key Route Isolation (5 cols) */}
          <AnimateInView
            delay={120}
            className='bg-card border-border/80 flex flex-col justify-between rounded-2xl border p-6 lg:col-span-5'
          >
            <div>
              <div className='mb-4 inline-flex size-10 items-center justify-center rounded-xl bg-amber-500/12 text-amber-600 dark:text-amber-400'>
                <KeyRound className='size-5' aria-hidden='true' />
              </div>
              <h3 className='text-lg font-semibold tracking-tight'>
                {t('Per-Key Route Binding & Access Control')}
              </h3>
              <p className='text-muted-foreground mt-1.5 text-sm leading-relaxed'>
                {t(
                  'Issue separate API keys for production, testing, or team members—each with independent quotas, model allowlists, and pinned route lines.'
                )}
              </p>
            </div>

            <div className='mt-6 flex flex-wrap gap-1.5'>
              <Badge variant='outline' className='h-6 px-2.5 text-xs'>
                {t('Key-level route pinning')}
              </Badge>
              <Badge variant='outline' className='h-6 px-2.5 text-xs'>
                {t('Per-key quota & expiry')}
              </Badge>
              <Badge variant='outline' className='h-6 px-2.5 text-xs'>
                {t('Model allowlists')}
              </Badge>
            </div>
          </AnimateInView>

          {/* Card 4: Full Billing Transparency & Observability (7 cols) */}
          <AnimateInView
            delay={160}
            className='bg-card border-border/80 flex flex-col justify-between rounded-2xl border p-6 lg:col-span-7'
          >
            <div>
              <div className='mb-4 inline-flex size-10 items-center justify-center rounded-xl bg-violet-500/12 text-violet-600 dark:text-violet-400'>
                <FileBarChart2 className='size-5' aria-hidden='true' />
              </div>
              <h3 className='text-lg font-semibold tracking-tight'>
                {t('Granular Usage Logs & Flexible Billing Modes')}
              </h3>
              <p className='text-muted-foreground mt-1.5 text-sm leading-relaxed'>
                {t(
                  'Every request records exact input, output, prompt cache read/write tokens, matched route line, and effective multiplier. Supports token ratios, fixed per-request pricing, and tiered context expressions.'
                )}
              </p>
            </div>

            <div className='bg-muted/35 border-border/60 mt-6 grid grid-cols-3 gap-2 rounded-xl border p-3 text-center'>
              <div className='bg-background/80 rounded-lg px-2 py-2'>
                <div className='text-xs font-semibold'>{t('Token Ratio')}</div>
                <div className='text-muted-foreground mt-0.5 text-[11px]'>
                  {t('With Prompt Cache')}
                </div>
              </div>
              <div className='bg-background/80 rounded-lg px-2 py-2'>
                <div className='text-xs font-semibold'>{t('Per Request')}</div>
                <div className='text-muted-foreground mt-0.5 text-[11px]'>
                  {t('Fixed image / task rate')}
                </div>
              </div>
              <div className='bg-background/80 rounded-lg px-2 py-2'>
                <div className='text-xs font-semibold'>
                  {t('Tiered Expression')}
                </div>
                <div className='text-muted-foreground mt-0.5 text-[11px]'>
                  {t('Long-context tiers')}
                </div>
              </div>
            </div>
          </AnimateInView>
        </div>
      </div>
    </section>
  )
}
