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
import { KeyRound, Route, Terminal } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'

export function HowItWorks() {
  const { t } = useTranslation()

  const steps = [
    {
      num: '01',
      title: t('Create your API Key'),
      desc: t(
        'Sign up and generate an API key in seconds—set optional quota limits, expiration, and allowed models.'
      ),
      icon: <KeyRound className='size-5' strokeWidth={1.75} />,
    },
    {
      num: '02',
      title: t('Pick your route line'),
      desc: t(
        'Use the default smart routing or pin specific API keys to economy or enterprise dedicated route pools.'
      ),
      icon: <Route className='size-5' strokeWidth={1.75} />,
    },
    {
      num: '03',
      title: t('Swap Base URL & ship'),
      desc: t(
        'Point Claude Code, Cursor, Cherry Studio, or your existing OpenAI/Anthropic SDK to this gateway and start calling.'
      ),
      icon: <Terminal className='size-5' strokeWidth={1.75} />,
    },
  ]

  return (
    <section className='border-border/50 bg-muted/15 relative z-10 border-t px-4 py-16 sm:px-6 md:py-20'>
      <div className='mx-auto max-w-7xl'>
        <AnimateInView className='mb-10 text-center'>
          <p className='text-primary mb-2 text-xs font-semibold tracking-wider uppercase'>
            {t('Quick Start')}
          </p>
          <h2 className='text-2xl font-bold tracking-tight sm:text-3xl'>
            {t('Three steps from signup to production')}
          </h2>
        </AnimateInView>

        <div className='grid gap-4 md:grid-cols-3'>
          {steps.map((step, i) => (
            <AnimateInView
              key={step.num}
              delay={i * 100}
              animation='fade-up'
              className='bg-card border-border/80 flex flex-col rounded-2xl border p-6'
            >
              <div className='mb-4 flex items-center justify-between'>
                <span className='bg-primary/10 text-primary flex size-10 items-center justify-center rounded-xl'>
                  {step.icon}
                </span>
                <span className='text-muted-foreground/35 font-mono text-2xl font-bold tracking-tight'>
                  {step.num}
                </span>
              </div>
              <h3 className='text-base font-semibold'>{step.title}</h3>
              <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
                {step.desc}
              </p>
            </AnimateInView>
          ))}
        </div>
      </div>
    </section>
  )
}
