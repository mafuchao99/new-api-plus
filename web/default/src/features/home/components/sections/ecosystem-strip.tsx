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
import { useTranslation } from 'react-i18next'

import { getLobeIcon } from '@/lib/lobe-icon'

const VENDORS = [
  { name: 'Anthropic', icon: 'Claude.Color' },
  { name: 'OpenAI', icon: 'OpenAI' },
  { name: 'Google Gemini', icon: 'Gemini.Color' },
  { name: 'DeepSeek', icon: 'DeepSeek.Color' },
  { name: 'xAI Grok', icon: 'Grok' },
  { name: 'Qwen', icon: 'Qwen.Color' },
  { name: 'Moonshot Kimi', icon: 'Kimi' },
  { name: 'ByteDance Doubao', icon: 'Doubao.Color' },
]

const CLIENTS = [
  { name: 'Claude Code', icon: 'Claude.Color' },
  { name: 'Cursor', icon: 'Cursor' },
  { name: 'Cherry Studio', icon: 'CherryStudio.Color' },
  { name: 'Cline', icon: 'Cline' },
  { name: 'OpenWebUI', icon: 'OpenWebUI' },
]

export function EcosystemStrip() {
  const { t } = useTranslation()

  return (
    <section className='border-border/50 bg-muted/20 relative z-10 border-y px-4 py-8 sm:px-6'>
      <div className='mx-auto flex max-w-7xl flex-col gap-5'>
        <div className='flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between'>
          <span className='text-muted-foreground shrink-0 text-[11px] font-semibold tracking-wider uppercase'>
            {t('Upstream Model Ecosystems')}
          </span>
          <div className='flex flex-wrap items-center gap-2'>
            {VENDORS.map((vendor) => (
              <div
                key={vendor.name}
                className='bg-card/85 border-border/70 inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs font-medium'
              >
                <span
                  className='flex size-4 shrink-0 items-center justify-center'
                  aria-hidden='true'
                >
                  {getLobeIcon(vendor.icon, 15)}
                </span>
                <span>{vendor.name}</span>
              </div>
            ))}
          </div>
        </div>

        <div className='border-border/40 flex flex-col gap-3 border-t pt-4 lg:flex-row lg:items-center lg:justify-between'>
          <span className='text-muted-foreground shrink-0 text-[11px] font-semibold tracking-wider uppercase'>
            {t('Works Seamlessly With')}
          </span>
          <div className='flex flex-wrap items-center gap-2'>
            {CLIENTS.map((client) => (
              <div
                key={client.name}
                className='bg-background/70 border-border/60 text-muted-foreground inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium'
              >
                <span
                  className='flex size-4 shrink-0 items-center justify-center'
                  aria-hidden='true'
                >
                  {getLobeIcon(client.icon, 14)}
                </span>
                <span>{client.name}</span>
              </div>
            ))}
            <span className='text-muted-foreground/75 px-2 text-xs'>
              + {t('Any OpenAI / Anthropic Compatible SDK')}
            </span>
          </div>
        </div>
      </div>
    </section>
  )
}
