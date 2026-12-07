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
import { ArrowRight, Layers3 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from '@/components/ui/accordion'
import { Button } from '@/components/ui/button'

interface FaqAndCtaProps {
  isAuthenticated?: boolean
}

export function FaqAndCta(props: FaqAndCtaProps) {
  const { t } = useTranslation()

  const faqs = [
    {
      id: 'routes',
      q: t('What is the difference between route lines for the same model?'),
      a: t(
        'Different route lines connect to distinct upstream capacity pools (such as cost-optimized pools or dedicated enterprise cloud channels) with independent pricing ratios and concurrency guarantees. You can compare every line in the Model Square.'
      ),
    },
    {
      id: 'enterprise',
      q: t(
        'How do enterprise or high-volume accounts get custom route ratios?'
      ),
      a: t(
        'Contact the site administrator to configure a custom all-routes multiplier or per-line dedicated discount for your account. Once enabled, discounted rates apply immediately across API billing, usage logs, and the Model Square.'
      ),
    },
    {
      id: 'protocols',
      q: t('Are Claude Code, Cursor, and Prompt Cache supported?'),
      a: t(
        'Yes. Native OpenAI, Anthropic Messages, and Gemini protocols are supported out of the box, including streaming responses, tool calling, and full Prompt Cache read/write accounting.'
      ),
    },
    {
      id: 'key-routing',
      q: t('Can different API keys use different route lines?'),
      a: t(
        'Yes. Each API key can follow the default route or be pinned to specific route lines, allowing you to separate development, production, and team workloads cleanly.'
      ),
    },
  ]

  return (
    <section className='border-border/50 relative z-10 border-t px-4 py-16 sm:px-6 md:py-24'>
      <div className='mx-auto flex max-w-7xl flex-col gap-16'>
        {/* FAQ Grid */}
        <div className='grid gap-8 lg:grid-cols-12'>
          <AnimateInView className='lg:col-span-4'>
            <p className='text-primary mb-2 text-xs font-semibold tracking-wider uppercase'>
              {t('FAQ')}
            </p>
            <h2 className='text-2xl font-bold tracking-tight sm:text-3xl'>
              {t('Common questions')}
            </h2>
            <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
              {t(
                'Everything you need to know about model routing, billing transparency, and custom enterprise accounts.'
              )}
            </p>
          </AnimateInView>

          <AnimateInView delay={80} className='lg:col-span-8'>
            <div className='bg-card border-border/80 rounded-2xl border px-5 py-2'>
              <Accordion>
                {faqs.map((item) => (
                  <AccordionItem key={item.id} value={item.id}>
                    <AccordionTrigger className='py-4 text-sm font-medium hover:no-underline'>
                      {item.q}
                    </AccordionTrigger>
                    <AccordionContent className='text-muted-foreground text-sm leading-relaxed'>
                      {item.a}
                    </AccordionContent>
                  </AccordionItem>
                ))}
              </Accordion>
            </div>
          </AnimateInView>
        </div>

        {/* Bottom CTA Banner */}
        <AnimateInView animation='scale-in'>
          <div className='bg-card border-border/80 relative overflow-hidden rounded-3xl border px-6 py-12 text-center sm:px-12 md:py-16'>
            <div
              aria-hidden
              className='pointer-events-none absolute inset-0 -z-10 opacity-25 dark:opacity-[0.12]'
              style={{
                background: [
                  'radial-gradient(ellipse 50% 60% at 20% 50%, oklch(0.68 0.16 250 / 65%) 0%, transparent 70%)',
                  'radial-gradient(ellipse 45% 60% at 80% 50%, oklch(0.68 0.14 175 / 55%) 0%, transparent 70%)',
                ].join(', '),
              }}
            />

            <h2 className='mx-auto max-w-2xl text-2xl font-bold tracking-tight sm:text-3xl'>
              {t('Ready to route all your AI workloads through one gateway?')}
            </h2>
            <p className='text-muted-foreground mx-auto mt-3 max-w-xl text-sm leading-relaxed sm:text-base'>
              {t(
                'Start with pay-as-you-go access across every flagship model, or reach out for dedicated enterprise routes and volume discounts.'
              )}
            </p>

            <div className='mt-7 flex flex-wrap items-center justify-center gap-3'>
              {props.isAuthenticated ? (
                <Button
                  className='group h-11 rounded-xl px-6 text-sm font-medium'
                  render={<Link to='/dashboard' />}
                >
                  {t('Go to Dashboard')}
                  <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                </Button>
              ) : (
                <Button
                  className='group h-11 rounded-xl px-6 text-sm font-medium'
                  render={<Link to='/sign-up' />}
                >
                  {t('Get Started')}
                  <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                </Button>
              )}

              <Button
                variant='outline'
                className='border-border/80 bg-background/70 hover:bg-muted/60 h-11 gap-1.5 rounded-xl px-6 text-sm font-medium'
                render={<Link to='/pricing' />}
              >
                <Layers3 className='size-4' aria-hidden='true' />
                {t('View Model Square')}
              </Button>
            </div>
          </div>
        </AnimateInView>
      </div>
    </section>
  )
}
